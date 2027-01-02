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

// An exec's capture saves its output once the assertions pass, and nothing
// when they fail.
func TestExecCapture(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell script")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "kubectl"), []byte("#!/bin/sh\necho ' 20261210_0038 '\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	run := func(want string) (map[string]string, error) {
		var got map[string]string
		block := &spec.Kubectl{Exec: []spec.KubectlExec{{
			Name: "db-0", Command: []string{"psql"}, Capture: "SCHEMA",
			TextAssertion: assert.TextAssertion{Contains: want},
		}}}
		err := Assert(context.Background(), BlockOptions{
			Kubectl: block, Env: env.New(nil), Capture: func(v map[string]string) { got = v },
		})
		return got, err
	}

	got, err := run("2026")
	if err != nil || got["SCHEMA"] != "20261210_0038" {
		t.Fatalf("captured %q, %v", got, err)
	}
	// capture: alone needs no assertion, to validate or to run.
	if got, err := run(""); err != nil || got["SCHEMA"] != "20261210_0038" {
		t.Fatalf("capture alone: %q, %v", got, err)
	}
	if errs := validateKubectlExec("exec", spec.KubectlExec{Name: "db-0", Command: []string{"psql"}, Capture: "SCHEMA"}); len(errs) > 0 {
		t.Fatalf("capture alone: %v", errs)
	}
	if got, err := run("nope"); err == nil || got != nil {
		t.Fatalf("a failing entry captured %q, %v", got, err)
	}
}

// What a port-forward captures is the extracted value, from a success only.
func TestPortForwardCapture(t *testing.T) {
	e := spec.KubectlPortForward{
		Service: "api", Port: 80, Path: "/login", Capture: "TOKEN",
		Extractor: assert.Extractor{JSONPath: ".access_token"},
	}
	got, err := portForwardValue(context.Background(), "", `{"access_token":"abc"}`, e, "pod/api")
	if err != nil || got != "abc" {
		t.Fatalf("got %q, %v", got, err)
	}
	if err := captureStatus(e, 200); err != nil {
		t.Fatal(err)
	}
	if err := captureStatus(e, 401); err == nil {
		t.Fatal("captured from a 401")
	}
	if errs := validateKubectlPortForward("pf", e, ""); len(errs) > 0 {
		t.Fatalf("capture alone: %v", errs)
	}
	e.StatusCode = 200
	if errs := validateKubectlPortForward("pf", e, ""); len(errs) == 0 {
		t.Fatal("capture with statusCode was accepted")
	}
}
