package kubectl

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/intentd/jig/pkg/spec"
	"github.com/intentd/tools/assert"
	"github.com/intentd/tools/resolver/env"
)

// An exec's stdin file is sent to the command as it is, with -i, from the
// check's directory, and again on each attempt.
func TestExecStdin(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell script")
	}
	bin, dir := t.TempDir(), t.TempDir()
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// A kubectl that prints its arguments, then what it was sent.
	write(filepath.Join(bin, "kubectl"), "#!/bin/sh\necho \"$@\"\ncat\n")
	write(filepath.Join(dir, "signin.py"), "print('${{ env.X }} $HOME')\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	entry := spec.KubectlExec{
		Name: "api-0", Command: []string{"python", "-"}, Stdin: "signin.py", Capture: "OUT",
		TextAssertion: assert.TextAssertion{Contains: "print('${{ env.X }} $HOME')"},
	}
	for range 2 {
		var got map[string]string
		err := Assert(context.Background(), BlockOptions{
			Kubectl: &spec.Kubectl{Exec: []spec.KubectlExec{entry}}, Env: env.New(nil), WorkDir: dir,
			Capture: func(v map[string]string) { got = v },
		})
		want := "exec -n default api-0 -i -- python -\nprint('${{ env.X }} $HOME')"
		if err != nil || got["OUT"] != want {
			t.Fatalf("got %q, %v", got["OUT"], err)
		}
	}

	if errs := ValidateBlock("c", &spec.Kubectl{Exec: []spec.KubectlExec{entry}}, dir, false); len(errs) > 0 {
		t.Fatalf("a file that is there: %v", errs)
	}
	entry.Stdin = "missing.py"
	if errs := ValidateBlock("c", &spec.Kubectl{Exec: []spec.KubectlExec{entry}}, dir, false); len(errs) != 1 {
		t.Fatalf("a missing file: %v", errs)
	}
}
