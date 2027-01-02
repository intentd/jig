package spec

import (
	"os"
	"path/filepath"
	"testing"
)

// An alias works in an entry that decodes its own node, whose anchor is
// elsewhere in the file.
func TestAliasAcrossEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jig.yaml")
	jig := "name: &ns shop\nsteps:\n  - name: apply\n    apply:\n      - { path: a.yaml, namespace: *ns, generated: true }\n"
	if err := os.WriteFile(path, []byte(jig), 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := d.Steps[0].Apply[0].Namespace; got != "shop" {
		t.Fatalf("namespace = %q", got)
	}
}
