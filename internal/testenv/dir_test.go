package testenv

import (
	"os"
	"strings"
	"testing"
)

// Two folders' paths have one length and are one text once steadied, whole or
// cut on either side; a character beside the random part stays as it is.
func TestATestsFolderDrawsTheSameEveryRun(t *testing.T) {
	a, b := Dir(t), Dir(t)
	if a == b || len(a) != len(b) {
		t.Fatalf("two folders: %s and %s", a, b)
	}
	if fi, err := os.Stat(a); err != nil || !fi.IsDir() {
		t.Fatalf("no folder %s: %v", a, err)
	}
	const below = "/config/sextile/settings.toml │"
	for cut := range len(a) {
		x, y := "…"+a[cut:]+below, "…"+b[cut:]+below
		if Steady(x) != Steady(y) {
			t.Errorf("cut on the left: %q and %q", Steady(x), Steady(y))
		}
	}
	for end := len(a); end > len(a)-8; end-- {
		if x, y := a[:end]+"…│", b[:end]+"…│"; Steady(x) != Steady(y) {
			t.Errorf("cut on the right: %q and %q", Steady(x), Steady(y))
		}
	}
	whole := "│scratch → " + a + below
	for _, c := range []string{"scratch", "→", "/sextile/", "toml", "│"} {
		if Steady(strings.Replace(whole, c, "?", 1)) == Steady(whole) {
			t.Errorf("%q changed beside the folder's name is not seen", c)
		}
	}
	if len(Steady(whole)) != len(whole) {
		t.Errorf("%q steadied is another length", whole)
	}
}
