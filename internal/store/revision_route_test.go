package store

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The manual route back for a revision: the commands docs/REFERENCE.md gives,
// run as they stand (only the two names are filled in) while Sextile is closed.
func TestAManualRouteBringsARevisionBack(t *testing.T) {
	home := t.TempDir()
	sessionSandbox(t)
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	writePool(t, "anna.as", poolA)
	h := openOrFatal(t)
	c := admitOrFatal(t, h, "anna.as")
	writePool(t, "anna.as", poolB)
	ch := h.PoolChanges()[0]
	if err := h.Refresh([]PoolVersion{{File: "anna.as", Bytes: ch.Pool.Bytes, Sum: ch.Pool.Sum}}, testCheck); err != nil {
		t.Fatal(err)
	}
	rev := h.Session().Revisions[0]
	h.Close()

	page, err := os.ReadFile("../../docs/REFERENCE.md")
	if err != nil {
		t.Fatal(err)
	}
	_, after, ok := strings.Cut(string(page), "**An earlier version of a chart.**")
	if !ok {
		t.Fatal("the reference page has no paragraph about an earlier version of a chart")
	}
	_, block, ok := strings.Cut(after, "```\n")
	if !ok {
		t.Fatal("the paragraph has no commands")
	}
	block, _, _ = strings.Cut(block, "```")
	block = strings.NewReplacer("<id>", rev.ID, "<of>", rev.Of).Replace(block)
	if strings.Contains(block, "<") {
		t.Fatalf("the commands hold a name this test does not fill in:\n%s", block)
	}
	out, err := exec.Command("sh", "-ec", block).CombinedOutput()
	if err != nil {
		t.Fatalf("the commands failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), rev.ID) || !strings.Contains(string(out), rev.Of) {
		t.Errorf("the listing does not show the version and its chart:\n%s", out)
	}
	if got := readCopy(t, c); got != poolA {
		t.Errorf("the chart file holds %q after the route back", got)
	}
	// Sextile opens it again, and sees a copy that differs from its origin only
	// by the pool's change.
	h2 := openOrFatal(t)
	// The copy now differs from the pool, which did not move since the copy was taken.
	if ch := h2.PoolChanges(); len(ch) != 1 || ch[0].Moved {
		t.Errorf("changes = %+v, want the copy listed as not moved", ch)
	}
}
