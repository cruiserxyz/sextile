package screen

import (
	"math"
	"testing"

	"github.com/cruiserxyz/sextile/internal/store"
)

// TestAPairFollowsItsBaseFilesUnnamedOffset holds that a pair "X in Y" whose
// Y file sets a sidereal offset no ayanamsa has (`=s 2.5`) casts X and Now at
// that offset too, as Y itself is cast. The oracle is the same pair with Y in
// Lahiri: an offset differs from Lahiri by one constant, the shift of Y's own
// Sun, so every chart in the pair must move from its Lahiri place by it.
func TestAPairFollowsItsBaseFilesUnnamedOffset(t *testing.T) {
	pair := func(anna string) (bob, now, ann float64) {
		d := framedScreen(t, true, []openChart{
			{file: "anna.as", text: annaPool + anna, selected: true},
			{file: "bob.as", text: bobPool + "_s\n", selected: true},
		}, func(int, *store.FrameRecord) {})
		d.key("up").key("up").key("down").key("down").settle()
		d.key("]").key("up").settle()
		if sc := d.m.sit.Scene(); sc.Pair == nil || sc.Pair.Right.Chart.Name != "Bob" || sc.Pair.Left.Chart.Name != "Anna" {
			t.Fatalf("anna %q: not the pair Bob in Anna: %+v", anna, sc.Pair)
		}
		return sunOfColumn(t, d, "Bob"), sunOfColumn(t, d, "now"), sunOfColumn(t, d, "Anna")
	}
	lb, ln, la := pair("=s Lahiri\n")
	ob, on, oa := pair("=s 2.5\n")
	step := oa - la // the offset less Lahiri, on Anna's own Sun
	if math.Abs(step) < 0.5 {
		t.Fatalf("Anna's Sun at =s 2.5 %.3f and in Lahiri %.3f: the file's offset was not cast", oa, la)
	}
	if got := ob - lb; math.Abs(got-step) > 0.01 {
		t.Errorf("Bob's column Sun in Anna's offset pair %.3f, in her Lahiri pair %.3f: moved %.3f, Anna's own moved %.3f", ob, lb, got, step)
	}
	if got := on - ln; math.Abs(got-step) > 0.01 {
		t.Errorf("Now's column Sun in Anna's offset pair %.3f, in her Lahiri pair %.3f: moved %.3f, Anna's own moved %.3f", on, ln, got, step)
	}
}
