package kubectl

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/intentd/tools/condition"

	"github.com/intentd/jig/pkg/spec"
	"github.com/intentd/tools/assert"
	"github.com/intentd/tools/command"
	"github.com/intentd/tools/resolver/env"
)

// exitErrorWithCode runs a trivial shell command that exits with code, and
// returns the resulting *command.ExitError — a real one, not a hand-built
// stand-in, so assertWriteOutput's errors.As branch is exercised
// exactly as it would be against a real kubectl failure.
func exitErrorWithCode(t *testing.T, code int) error {
	t.Helper()
	r, err := command.Run(context.Background(), command.Shell("exit "+strconv.Itoa(code)))
	if err != nil {
		t.Fatalf("running: %v", err)
	}
	if r.Err() == nil {
		t.Fatalf("command unexpectedly exited 0")
	}
	return r.Err()
}

// applyOutput checks an apply's output against e's exitCode and assertions.
func applyOutput(label string, out []byte, runErr error, e spec.KubectlApply) error {
	return assertWriteOutput(label, out, runErr, e.ExitCode, e.TextAssertion, e.Assert)
}

func TestAssertKubectlApplyOutput_ExpectedSuccess(t *testing.T) {
	err := applyOutput("kubectl apply -f x.yaml", []byte("website.testground.inrun.dev/site-a created"), nil, spec.KubectlApply{})
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestAssertKubectlApplyOutput_UnexpectedFailure(t *testing.T) {
	runErr := exitErrorWithCode(t, 1)
	err := applyOutput("kubectl apply -f x.yaml", []byte("Error from server (Forbidden): admission webhook denied the request"), runErr, spec.KubectlApply{})
	if err == nil {
		t.Fatal("expected error — apply failed but ExitCode: 0 (default) means success was expected")
	}
}

func TestAssertKubectlApplyOutput_ExpectedRejection(t *testing.T) {
	runErr := exitErrorWithCode(t, 1)
	e := spec.KubectlApply{
		ExitCode: 1,
		Assert:   &assert.Assertions{TextAssertion: assert.TextAssertion{Compare: condition.Compare{Contains: "denied the request"}}},
	}
	err := applyOutput("kubectl apply -f x.yaml", []byte("Error from server (Forbidden): admission webhook denied the request"), runErr, e)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestAssertKubectlApplyOutput_ExpectedRejectionButSucceeded(t *testing.T) {
	e := spec.KubectlApply{ExitCode: 1}
	err := applyOutput("kubectl apply -f x.yaml", []byte("website.testground.inrun.dev/site-b created"), nil, e)
	if err == nil {
		t.Fatal("expected error — apply succeeded but ExitCode: 1 means rejection was expected")
	}
}

func TestAssertKubectlApplyOutput_WrongExitCode(t *testing.T) {
	runErr := exitErrorWithCode(t, 2)
	e := spec.KubectlApply{ExitCode: 1}
	err := applyOutput("kubectl apply -f x.yaml", []byte("some other failure"), runErr, e)
	if err == nil {
		t.Fatal("expected error — got exit code 2, wanted 1")
	}
}

func TestAssertKubectlApplyOutput_RejectionMessageMismatch(t *testing.T) {
	runErr := exitErrorWithCode(t, 1)
	e := spec.KubectlApply{
		ExitCode: 1,
		Assert:   &assert.Assertions{TextAssertion: assert.TextAssertion{Compare: condition.Compare{Contains: "spec.domain must be unique"}}},
	}
	err := applyOutput("kubectl apply -f x.yaml", []byte("Error from server (Forbidden): some unrelated rule denied the request"), runErr, e)
	if err == nil {
		t.Fatal("expected error — output doesn't contain the expected substring")
	}
}

func TestAssertKubectlApplyOutput_NonExitError(t *testing.T) {
	// A non-ExitError failure (e.g. "kubectl: command not found") should
	// always propagate, regardless of e.ExitCode — there's no exit code to
	// compare against.
	err := applyOutput("kubectl apply -f x.yaml", nil, exec.ErrNotFound, spec.KubectlApply{ExitCode: 1})
	if err == nil {
		t.Fatal("expected error to propagate for a non-ExitError failure")
	}
}

// stubKubectl puts a kubectl on PATH that prints its arguments and exits
// with code.
func stubKubectl(t *testing.T, code int) {
	t.Helper()
	dir := t.TempDir()
	stub := "#!/bin/sh\necho \"$@\"\nexit " + strconv.Itoa(code) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "kubectl"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestWriteDelete_DryRunReachesKubectl(t *testing.T) {
	stubKubectl(t, 0)
	out, err := writeDelete(context.Background(), nil, spec.KubectlDelete{Kind: "namespace", Name: "web", DryRun: true}, env.Resolver{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if want := "delete namespace web -n default --dry-run=server"; strings.TrimSpace(out) != want {
		t.Fatalf("kubectl got %q, want %q", out, want)
	}
}

func TestWriteDelete_GlobalDryRunAddsTheFlagOnce(t *testing.T) {
	stubKubectl(t, 0)
	SetDryRun(true)
	t.Cleanup(func() { SetDryRun(false) })
	out, err := writeDelete(context.Background(), nil, spec.KubectlDelete{Kind: "namespace", Name: "web", DryRun: true}, env.Resolver{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(out, "--dry-run=server"); n != 1 {
		t.Fatalf("kubectl got %q: the flag %d times, want once", out, n)
	}
}

func TestWriteDelete_ExpectedRefusal(t *testing.T) {
	stubKubectl(t, 1)
	e := spec.KubectlDelete{Kind: "namespace", Name: "web", ExitCode: 1, TextAssertion: assert.TextAssertion{Compare: condition.Compare{Contains: "delete namespace web"}}}
	if _, err := writeDelete(context.Background(), nil, e, env.Resolver{}, ""); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestWriteDelete_RefusedButSuccessExpected(t *testing.T) {
	stubKubectl(t, 1)
	_, err := writeDelete(context.Background(), nil, spec.KubectlDelete{Kind: "namespace", Name: "web"}, env.Resolver{}, "")
	if err == nil || !strings.Contains(err.Error(), "kubectl delete namespace/web: expected exit code 0, got 1") {
		t.Fatalf("got %v, want the exit code mismatch", err)
	}
}

func TestWriteDelete_RefusalOutputMismatch(t *testing.T) {
	stubKubectl(t, 1)
	e := spec.KubectlDelete{Kind: "namespace", Name: "web", ExitCode: 1, Assert: &assert.Assertions{TextAssertion: assert.TextAssertion{Compare: condition.Compare{Contains: "protected"}}}}
	if _, err := writeDelete(context.Background(), nil, e, env.Resolver{}, ""); err == nil {
		t.Fatal("expected error: the output doesn't contain the expected substring")
	}
}

func TestWriteDelete_TimeoutAndWaitReachKubectl(t *testing.T) {
	stubKubectl(t, 0)
	wait := false
	out, err := writeDelete(context.Background(), nil, spec.KubectlDelete{Kind: "namespace", Name: "web", Timeout: "30s", Wait: &wait}, env.Resolver{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if want := "delete namespace web -n default --timeout=30s --wait=false"; strings.TrimSpace(out) != want {
		t.Fatalf("kubectl got %q, want %q", out, want)
	}
}

func TestWriteDelete_UndeclaredLeavesKubectlDefaults(t *testing.T) {
	stubKubectl(t, 0)
	out, err := writeDelete(context.Background(), nil, spec.KubectlDelete{Kind: "namespace", Name: "web"}, env.Resolver{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if want := "delete namespace web -n default"; strings.TrimSpace(out) != want {
		t.Fatalf("kubectl got %q, want %q", out, want)
	}
}
