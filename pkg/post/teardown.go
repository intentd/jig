// Package post tears a jig run down: what it applied and installed, removed
// in reverse once its checks and imports have run.
package post

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/intentd/jig/pkg/kubectl"
	"github.com/intentd/tools/cluster"
	"gopkg.in/yaml.v3"
	"k8s.io/utils/ptr"
)

// teardownTimeout bounds every delete in teardown. A delete that outlasts it
// is almost always a finalizer whose controller is already gone.
const teardownTimeout = "60s"

// Undo is one thing a run did, to undo at teardown, as data: what jig up
// records is what jig down reads back. One of: a manifest it applied
// (Path), a Helm release it installed (Release), an operator manifest
// applied server-side (Manifest, a file or a URL), or an object it made
// (Object: a Secret it wrote, a namespace it created).
type Undo struct {
	// Label names it in the output, such as "steps order.yaml".
	Label string `json:"label"`
	Path  string `json:"path,omitempty"`
	// Namespace is where Path's objects that name none were applied.
	Namespace string               `json:"namespace,omitempty"`
	Release   *cluster.HelmRelease `json:"release,omitempty"`
	Manifest  string               `json:"manifest,omitempty"`
	Object    *Object              `json:"object,omitempty"`
	// Keep leaves it in place: a release a parent run owns, which it removes
	// after its last import.
	Keep bool `json:"keep,omitempty"`
	// File is a generated manifest to remove from disk once deleted.
	File bool `json:"file,omitempty"`
	// Volume marks a named volume's claim: jig down keeps it, with the
	// namespace it is in, unless --volumes. A run's teardown deletes it.
	Volume bool `json:"volume,omitempty"`
	// Data marks a part of the data services (their operators,
	// namespaces, Secrets and instances): jig down keeps them, data and
	// passwords included, unless --volumes. A run's teardown removes them.
	Data bool `json:"data,omitempty"`
}

// Object is one object to delete, by kind and name.
type Object struct {
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Namespace string `json:"namespace,omitempty"`
}
type Undos []Undo

// Teardown undoes what a run did. Custom resources in every applied
// manifest go first, newest first, while the operators that finalize them
// still run; then each Undo in reverse: manifests deleted, releases
// uninstalled.
func Teardown(ctx context.Context, undos Undos) {
	if len(undos) == 0 {
		return
	}
	fmt.Printf("\n→ Cleaning up resources...\n")
	// Objects already deleted: applying a manifest again doesn't make a
	// second object, so it is deleted once.
	gone := map[objectKey]bool{}

	for i := len(undos) - 1; i >= 0; i-- {
		if u := undos[i]; u.Path != "" && !u.Keep {
			deleteCustomResources(ctx, u.Path, u.Namespace, gone)
		}
	}
	for i := len(undos) - 1; i >= 0; i-- {
		u := undos[i]
		switch {
		case u.Keep:
		case u.Release != nil:
			sp := startSpinner(fmt.Sprintf("Uninstalling %s...", u.Label))
			if err := cluster.HelmUninstall(ctx, *u.Release); err != nil {
				sp.Failure()
				fmt.Printf("    %v\n", err)
			} else {
				sp.Success()
			}
		case u.Manifest != "":
			deleteNow(ctx, u.Label, kubectl.DeleteOptions{File: u.Manifest})
		case u.Object != nil:
			deleteNow(ctx, u.Label, kubectl.DeleteOptions{Kind: u.Object.Kind, Name: u.Object.Name, Namespace: u.Object.Namespace})
		case u.Path != "":
			deleteOnce(ctx, u, gone)
		}
		if u.File && u.Path != "" {
			os.Remove(u.Path)
		}
	}
	fmt.Printf("  %s Cleanup complete\n", successMark())
}

// deleteNow deletes what o names without waiting on it: missing is done.
// A namespace is waited on, up to teardownTimeout, so that what comes
// next (jig up on the cluster kept) doesn't write into one being deleted.
func deleteNow(ctx context.Context, label string, o kubectl.DeleteOptions) {
	sp := startSpinner(fmt.Sprintf("Deleting %s...", label))
	o.IgnoreNotFound, o.Wait = true, ptr.To(false)
	if o.Kind == "Namespace" {
		o.Wait, o.Timeout = ptr.To(true), teardownTimeout
	}
	if out, err := kubectl.Delete(ctx, o); err != nil {
		sp.Failure()
		fmt.Printf("    %v\n%s\n", err, out)
		return
	}
	sp.Success()
}

// objectKey names one object in the cluster, whatever version names it.
type objectKey struct{ group, kind, namespace, name string }

func keyOf(d manifestDoc, namespace string) objectKey {
	group, _, ok := strings.Cut(d.apiVersion, "/")
	if !ok {
		group = ""
	}
	if d.namespace != "" {
		namespace = d.namespace
	}
	return objectKey{group, d.kind, namespace, d.name}
}

// deleteOnce deletes the manifest of u, less the objects already in gone. A
// manifest it can't read, such as a directory, is deleted as it is.
func deleteOnce(ctx context.Context, u Undo, gone map[objectKey]bool) {
	msg := fmt.Sprintf("Deleting %s...", u.Label)
	docs, err := manifestDocs(u.Path)
	if err != nil || len(docs) == 0 {
		deleteStep(ctx, msg, u.Path, u.Namespace)
		return
	}
	var left []manifestDoc
	for _, d := range docs {
		// Without a name (a List, generateName) there is no telling.
		if d.name == "" || !gone[keyOf(d, u.Namespace)] {
			left = append(left, d)
		}
	}
	if len(left) == 0 {
		fmt.Printf("  %s %s: already deleted\n", successMark(), u.Label)
		return
	}
	path := u.Path
	if len(left) < len(docs) {
		tmp, err := writeDocs(left)
		if err == nil {
			defer os.Remove(tmp)
			path = tmp
		}
	}
	if deleteStep(ctx, msg, path, u.Namespace) {
		for _, d := range left {
			gone[keyOf(d, u.Namespace)] = true
		}
	}
}

// writeDocs writes docs to a temporary manifest and returns its name.
func writeDocs(docs []manifestDoc) (string, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	for _, d := range docs {
		if err := enc.Encode(d.node); err != nil {
			return "", err
		}
	}
	if err := enc.Close(); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp("", "jig-delete-*.yaml")
	if err != nil {
		return "", err
	}
	_, err = tmp.Write(buf.Bytes())
	if err := errors.Join(err, tmp.Close()); err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	return tmp.Name(), nil
}

// deleteStep deletes path and reports whether it did.
func deleteStep(ctx context.Context, msg, path, namespace string) bool {
	sp := startSpinner(msg)
	onTimeout := func() { sp.Update(strings.TrimSuffix(msg, "...") + " (finalizers cleared)") }
	if err := deleteManifest(ctx, path, namespace, onTimeout); err != nil {
		sp.Failure()
		fmt.Printf("    %v\n", err)
		return false
	}
	sp.Success()
	return true
}

// deleteCustomResources deletes the custom resources in path and leaves
// everything else for the later teardown steps.
func deleteCustomResources(ctx context.Context, path, namespace string, gone map[objectKey]bool) {
	docs, err := manifestDocs(path)
	if err != nil {
		return
	}
	var custom []manifestDoc
	for _, d := range docs {
		if isCustomGroup(d.apiVersion) && (d.name == "" || !gone[keyOf(d, namespace)]) {
			custom = append(custom, d)
		}
	}
	if len(custom) == 0 {
		return
	}
	tmp, err := writeDocs(custom)
	if err != nil {
		return
	}
	defer os.Remove(tmp)

	if deleteStep(ctx, fmt.Sprintf("Deleting custom resources from %s...", filepath.Base(path)), tmp, namespace) {
		for _, d := range custom {
			gone[keyOf(d, namespace)] = true
		}
	}
}

// deleteManifest deletes everything in path. If the delete times out, it
// calls onTimeout, clears the finalizers on what is left, including custom
// resources of any CRD in path, and deletes again without waiting.
func deleteManifest(ctx context.Context, path, namespace string, onTimeout func()) error {
	out, err := kubectl.Delete(ctx, kubectl.DeleteOptions{
		File:           path,
		Namespace:      namespace,
		IgnoreNotFound: true,
		Timeout:        teardownTimeout,
	})
	if err == nil {
		return nil
	}
	if !strings.Contains(out, "timed out") {
		return fmt.Errorf("%w\n%s", err, out)
	}

	onTimeout()
	_, _ = kubectl.PatchFile(ctx, kubectl.PatchFileOptions{
		File:      path,
		Namespace: namespace,
		Type:      "merge",
		Patch:     `{"metadata":{"finalizers":null}}`,
	})
	if docs, err := manifestDocs(path); err == nil {
		for _, d := range docs {
			if d.kind == "CustomResourceDefinition" && d.name != "" {
				clearCustomResourceFinalizers(ctx, d.name)
			}
		}
	}

	if out, err := kubectl.Delete(ctx, kubectl.DeleteOptions{
		File:           path,
		Namespace:      namespace,
		IgnoreNotFound: true,
		Wait:           ptr.To(false),
	}); err != nil {
		return fmt.Errorf("%w\n%s", err, out)
	}
	return nil
}

// clearCustomResourceFinalizers clears the finalizers on every resource of
// crd (plural.group), so a CRD stuck deleting can finish.
func clearCustomResourceFinalizers(ctx context.Context, crd string) {
	out, err := kubectl.Get(ctx, kubectl.GetOptions{
		Kind:          crd,
		AllNamespaces: true,
		Format:        `jsonpath={range .items[*]}{.metadata.namespace}{"/"}{.metadata.name}{"\n"}{end}`,
	})
	if err != nil {
		return
	}
	for _, line := range strings.Split(out, "\n") {
		ns, name, ok := strings.Cut(strings.TrimSpace(line), "/")
		if !ok || name == "" {
			continue
		}
		_, _ = kubectl.Patch(ctx, kubectl.PatchOptions{
			Kind:      crd,
			Name:      name,
			Namespace: ns,
			Type:      "merge",
			Patch:     `{"metadata":{"finalizers":null}}`,
		})
	}
}

// manifestDoc is one YAML document of a manifest file.
type manifestDoc struct {
	node       *yaml.Node
	apiVersion string
	kind       string
	name       string
	namespace  string
}

// manifestDocs splits the manifest at path into its documents.
func manifestDocs(path string) ([]manifestDoc, error) {
	data, err := readLocal(path)
	if err != nil {
		return nil, err
	}
	var docs []manifestDoc
	dec := yaml.NewDecoder(bytes.NewReader(data))
	for {
		var node yaml.Node
		if err := dec.Decode(&node); err != nil {
			if errors.Is(err, io.EOF) {
				return docs, nil
			}
			return nil, err
		}
		var meta struct {
			APIVersion string `yaml:"apiVersion"`
			Kind       string `yaml:"kind"`
			Metadata   struct {
				Name      string `yaml:"name"`
				Namespace string `yaml:"namespace"`
			} `yaml:"metadata"`
		}
		if err := node.Decode(&meta); err != nil || meta.Kind == "" {
			continue
		}
		docs = append(docs, manifestDoc{node: &node, apiVersion: meta.APIVersion, kind: meta.Kind, name: meta.Metadata.Name, namespace: meta.Metadata.Namespace})
	}
}

// isCustomGroup reports whether apiVersion belongs to a custom resource.
// Built-in groups are either undotted (apps, batch) or end in .k8s.io.
func isCustomGroup(apiVersion string) bool {
	group, _, ok := strings.Cut(apiVersion, "/")
	return ok && strings.Contains(group, ".") && !strings.HasSuffix(group, ".k8s.io")
}
