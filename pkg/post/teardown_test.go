package post

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestIsCustomGroup(t *testing.T) {
	cases := map[string]bool{
		"v1":                           false,
		"apps/v1":                      false,
		"rbac.authorization.k8s.io/v1": false,
		"apiextensions.k8s.io/v1":      false,
		"demo.inrun.dev/v1alpha1":      true,
		"cert-manager.io/v1":           true,
	}
	for apiVersion, want := range cases {
		if got := isCustomGroup(apiVersion); got != want {
			t.Errorf("isCustomGroup(%q) = %v, want %v", apiVersion, got, want)
		}
	}
}

func TestManifestDocs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.yaml")
	manifest := `apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata:
  name: websites.demo.inrun.dev
---
# comment only
---
apiVersion: demo.inrun.dev/v1alpha1
kind: Website
metadata:
  name: hello
`
	if err := os.WriteFile(path, []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	docs, err := manifestDocs(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) != 2 {
		t.Fatalf("got %d docs, want 2", len(docs))
	}
	if docs[0].kind != "CustomResourceDefinition" || docs[0].name != "websites.demo.inrun.dev" {
		t.Errorf("doc 0 = %s %s", docs[0].kind, docs[0].name)
	}
	if docs[1].apiVersion != "demo.inrun.dev/v1alpha1" || docs[1].name != "hello" {
		t.Errorf("doc 1 = %s %s", docs[1].apiVersion, docs[1].name)
	}
}

// An object applied several times is deleted once; a failed delete is tried
// again by the next manifest that has it.
func TestTeardownDeletesEachObjectOnce(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell script")
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "log")
	script := "#!/bin/sh\necho CALL >> " + log + "\ncat \"$3\" >> " + log + "\n[ ! -f " + dir + "/fail ] || { rm " + dir + "/fail; exit 1; }\n"
	write := func(name, body string, mode os.FileMode) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
		return p
	}
	write("kubectl", script, 0o755)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	cm := func(name string) string { return "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: " + name + "\n" }
	first := write("first.yaml", cm("a"), 0o600)
	both := write("both.yaml", cm("a")+"---\n"+cm("b"), 0o600)
	calls := func() []string {
		data, err := os.ReadFile(log)
		if err != nil {
			t.Fatal(err)
		}
		_ = os.Remove(log)
		return strings.Split(string(data), "CALL\n")[1:]
	}

	ctx := context.Background()
	// Newest first: both.yaml has b too, then first.yaml has nothing new.
	Teardown(ctx, Undos{{Label: "1", Path: first}, {Label: "2", Path: first}, {Label: "3", Path: both}})
	if got := calls(); len(got) != 1 {
		t.Fatalf("%d deletes: %q", len(got), got)
	}

	// Only what is left is deleted.
	Teardown(ctx, Undos{{Label: "1", Path: both}, {Label: "2", Path: first}})
	got := calls()
	if len(got) != 2 || strings.Contains(got[1], "name: a") || !strings.Contains(got[1], "name: b") {
		t.Fatalf("%q", got)
	}

	// The same name in another namespace is another object.
	Teardown(ctx, Undos{{Label: "1", Path: first, Namespace: "x"}, {Label: "2", Path: first, Namespace: "y"}})
	if got := calls(); len(got) != 2 {
		t.Fatalf("%d deletes", len(got))
	}

	write("fail", "", 0o600)
	Teardown(ctx, Undos{{Label: "1", Path: first}, {Label: "2", Path: first}})
	if got := calls(); len(got) != 2 {
		t.Fatalf("after a failure: %d deletes", len(got))
	}
}
