package check

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func dump(token string) string {
	rows := strings.Repeat("row\n", 200)
	quoted := fmt.Sprintf("%q", rows+token)
	return "kubectl exec: output " + quoted + " fails notContains \"x\"\noutput: " + rows + token
}

func TestBrief(t *testing.T) {
	got := Brief(dump("abc"))
	assert.Less(t, len(strings.Split(got, "\n")), 20)
	assert.Less(t, len(got), 1000)
	assert.Contains(t, got, `fails notContains "x"`, "the reason stays")
	assert.Contains(t, got, "lines hidden")
	assert.Contains(t, got, "--verbose")

	assert.Equal(t, "exit code 1, want 0\nrefused", Brief("exit code 1, want 0\nrefused"), "a short one is left alone")

	SetVerbose(true)
	t.Cleanup(func() { SetVerbose(false) })
	assert.Equal(t, dump("abc"), Brief(dump("abc")))
}

func TestPollKey(t *testing.T) {
	assert.Equal(t, pollKey(dump("abc")), pollKey(dump("xyz")), "only the long output differs")
	assert.NotEqual(t, pollKey("want 2\noutput: 0"), pollKey("want 2\noutput: 1"), "short output still counts")
}
