package validate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Only an entry marked generated may name a file that does not exist yet.
func TestGeneratedApplyNeedNotExist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jig.yaml")
	write := func(entry string) {
		jig := "name: t\nsteps:\n  - name: apply\n    apply:\n      - " + entry + "\n"
		if err := os.WriteFile(path, []byte(jig), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	write("{ path: ./made.yaml, generated: true }")
	if _, err := FromFile(path); err != nil {
		t.Fatalf("generated: %v", err)
	}
	write("{ path: ./made.yaml }")
	if _, err := FromFile(path); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("not generated: %v", err)
	}
}
