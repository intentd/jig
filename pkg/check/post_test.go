package check

import (
	"context"
	"github.com/intentd/tools/condition"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/intentd/jig/pkg/spec"
	"github.com/intentd/tools/assert"
	"github.com/intentd/tools/resolver/env"
)

// cmd is a post-block command that runs s.
func cmd(s string) spec.Command { return spec.Command{Run: s} }

func TestRunPost_CarriesOnAndWarns(t *testing.T) {
	dir := t.TempDir()
	missed := cmd("echo hello")
	missed.Assert = &assert.Assertions{Equals: "goodbye"}
	block := &spec.SideEffects{Commands: []spec.Command{
		cmd("exit 3"),
		cmd("touch ran"),
		missed,
	}}

	warnings := runPost(context.Background(), "finally", block,
		spec.CheckScope{WorkDir: dir}, testResolver())

	if _, err := os.Stat(filepath.Join(dir, "ran")); err != nil {
		t.Fatal("the command after a failed one did not run")
	}
	if len(warnings) != 2 {
		t.Fatalf("warnings = %q, want 2: the failed command and the missed assertion", warnings)
	}
	if !strings.HasPrefix(warnings[0], "finally commands[0]: ") || !strings.HasPrefix(warnings[1], "finally commands[2]: ") {
		t.Errorf("warnings = %q, want each named by its block and position", warnings)
	}
}

func TestRunPost_CommandsSeeTheCheckEnv(t *testing.T) {
	dir := t.TempDir()
	env := spec.Check{Env: map[string]string{"WHO": "from-expect"}}.ResolveEnv(map[string]string{"SPEC_TOKEN": "from-spec"})
	block := &spec.SideEffects{Commands: []spec.Command{
		cmd(`test "$SPEC_TOKEN $WHO" = "from-spec from-expect"`),
	}}

	if w := runPost(context.Background(), "onFailure", block,
		spec.CheckScope{WorkDir: dir, Env: env}, testResolver()); len(w) != 0 {
		t.Fatalf("warnings = %q, want none: the command should see both env values", w)
	}
}

func TestRunPost_SurvivesACancelledRun(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	block := &spec.SideEffects{Commands: []spec.Command{cmd("touch cleaned")}}

	runPost(ctx, "finally", block, spec.CheckScope{WorkDir: dir}, testResolver())

	if _, err := os.Stat(filepath.Join(dir, "cleaned")); err != nil {
		t.Fatal("finally did not run after the run was cancelled")
	}
}

func TestSuitePost_UnknownEnvIsAWarning(t *testing.T) {
	dir := t.TempDir()
	block := &spec.SideEffects{
		Commands: []spec.Command{cmd("touch ran")},
		External: []spec.ExternalCheck{Call("probe", "http://${INRUN_TEST_UNDECLARED}/x")},
	}

	w := SuitePost(context.Background(), "onFailure", block, SuitePostOptions{WorkDir: dir})

	if len(w) != 1 || !strings.Contains(w[0], "${INRUN_TEST_UNDECLARED}") {
		t.Fatalf("warnings = %q, want one naming the unknown env", w)
	}
	if _, err := os.Stat(filepath.Join(dir, "ran")); err == nil {
		t.Error("the block ran with an unresolved env reference")
	}
}

func TestSuitePost_NoBlock(t *testing.T) {
	if w := SuitePost(context.Background(), "onFailure", nil, SuitePostOptions{}); w != nil {
		t.Fatalf("warnings = %q, want none without a block", w)
	}
}

// A check that reads JSON reads stdout only: a warning on stderr, as
// client-go prints one, doesn't break it. A text check still sees both.
func TestRunCommand_StructuredReadsStdoutOnly(t *testing.T) {
	run := `echo 'W1206 a warning' >&2; echo '{"totals":{"pruned":1}}'`
	for _, c := range []spec.Command{
		{Run: run, JSON: assert.JSONAssertions{{Path: ".totals.pruned", TextAssertion: assert.TextAssertion{Compare: condition.Compare{Equals: "1"}}}}},
		{Run: run, Extractor: assert.Extractor{JSONPath: ".totals.pruned"}, TextAssertion: assert.TextAssertion{Compare: condition.Compare{Equals: "1"}}},
		{Run: run, TextAssertion: assert.TextAssertion{Compare: condition.Compare{Contains: "a warning"}}},
	} {
		if _, err := runCommand(context.Background(), c, t.TempDir(), env.New(nil)); err != nil {
			t.Errorf("%+v: %v", c, err)
		}
	}
}
