package runner

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/intentd/jig/pkg/post"
	"github.com/intentd/jig/pkg/spec"
	"github.com/intentd/tools/resolver/env"
)

// fakeKubectl logs each call with the contents of the file it was given.
func fakeKubectl(t *testing.T) (log string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell script")
	}
	bin := t.TempDir()
	log = filepath.Join(bin, "log")
	script := "#!/bin/sh\necho \"$@\" >> " + log + "\nprev=\nfor a in \"$@\"; do [ \"$prev\" = -f ] && [ -f \"$a\" ] && cat \"$a\" >> " + log + "; prev=$a; done\n"
	if err := os.WriteFile(filepath.Join(bin, "kubectl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

// A generated manifest is deleted at cleanup even when its file is gone by
// then, and the copy is removed afterwards, kept releases included.
func TestApplyGenerated(t *testing.T) {
	for _, keep := range []bool{false, true} {
		log := fakeKubectl(t)
		dir := t.TempDir()
		manifest := filepath.Join(dir, "made.yaml")
		r := &runner{spec: &spec.Declaration{Dir: dir}}
		var parent []post.Undo
		r.o.parentUndos = &parent
		e := spec.ApplyEntry{Path: "made.yaml", Namespace: "shop", Generated: true}

		err := r.applyKept(context.Background(), "install", e, env.New(nil), keep)
		if err == nil || !strings.Contains(err.Error(), "marked generated") {
			t.Fatalf("a file nothing wrote: %v", err)
		}
		if err := os.WriteFile(manifest, []byte("kind: ConfigMap\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := r.applyKept(context.Background(), "install", e, env.New(nil), keep); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(manifest); err != nil {
			t.Fatal(err)
		}

		undos := r.undos
		if keep {
			post.Teardown(context.Background(), undos) // the import's own: leaves it
			undos = parent
		}
		saved := undos[0].Path
		if _, err := os.Stat(saved); err != nil {
			t.Fatalf("keep=%v: the copy is gone before cleanup used it: %v", keep, err)
		}
		if err := os.Truncate(log, 0); err != nil {
			t.Fatal(err)
		}
		post.Teardown(context.Background(), undos)

		calls, err := os.ReadFile(log)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(calls), "delete") || !strings.Contains(string(calls), "kind: ConfigMap") {
			t.Fatalf("keep=%v: cleanup did not delete what was applied:\n%s", keep, calls)
		}
		for _, call := range strings.Split(string(calls), "\n") {
			if strings.HasPrefix(call, "delete") && !strings.Contains(call, "-n shop") {
				t.Fatalf("keep=%v: cleanup deleted outside the namespace: %s", keep, call)
			}
		}
		if _, err := os.Stat(saved); !os.IsNotExist(err) {
			t.Fatalf("keep=%v: the copy was left behind", keep)
		}
	}
}
