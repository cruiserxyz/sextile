package screen

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/sitting"
)

// pairWorld is Anna, Bob and Now compared, the cursor on Anna and the chart's
// answer in; keys presses, and run fires what is held, each job by the step
// job, until the chart's own answer is in.
func pairWorld(t *testing.T) (w *seqWorld, keys func(...string), run func(job string)) {
	needAstrologForScreen(t)
	w = newSeqWorld(t, t, seqBases(t), "restored")
	t.Cleanup(w.close)
	run = func(job string) {
		for range 400 {
			if k := w.m.st.Surfaces()[surfaceText].Content.Kind; w.m.textAsked && k != state.Waiting {
				return
			}
			if w.apply(job) != nil && (len(w.cmds) == 0 || w.apply("cmd 0") != nil) && w.apply("rest 0") != nil {
				break
			}
		}
		t.Fatal("the chart's answer never came")
	}
	keys = func(names ...string) {
		for _, k := range names {
			if err := w.apply("key " + k); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := w.apply("resize 200 60"); err != nil {
		t.Fatal(err)
	}
	keys("2", "home", "down", "space", "home") // Bob joins Anna and Now
	run("job 0")
	return w, keys, run
}

// Another pair that Astrolog fails on keeps no rows of the pair before it: its
// name stands over why it was not cast. The same pair that fails again keeps
// its own rows, dimmed.
func TestAFailedPairKeepsNoRowsOfAnotherPair(t *testing.T) {
	w, keys, run := pairWorld(t)
	keys("]")
	run("job 0")
	const bobs = "☉ □ ☉ (0°03')"
	if s := ansi.Strip(w.m.View()); !strings.Contains(s, bobs) {
		t.Fatalf("fixture: the first pair does not draw %q:\n%s", bobs, s)
	}
	// the same pair at another day fails: its rows stay, dimmed
	keys("d")
	run("fail 0 timeout")
	if look := state.LookOf(w.m.st, surfaceText); look != state.LookError || w.m.drawnFrame() == nil {
		t.Errorf("the pair failed again: look %v, its own rows drawn %v", look, w.m.drawnFrame() != nil)
	}
	if s := ansi.Strip(w.m.View()); !strings.Contains(s, bobs) {
		t.Errorf("the pair failed again and its own %q is gone:\n%s", bobs, s)
	}
	keys("]")
	run("fail 0 timeout")
	if k := w.m.st.Surfaces()[surfaceText].Content.Kind; k != state.Failed {
		t.Fatalf("fixture: the second pair is %v, want failed", k)
	}
	s := ansi.Strip(w.m.View())
	if strings.Contains(s, bobs) {
		t.Errorf("the second pair failed, the first pair's %q is still drawn:\n%s", bobs, s)
	}
	if n := strings.Count(s, "Couldn't cast"); n < 2 || w.m.drawnFrame() != nil {
		t.Errorf("Bodies and Aspects do not both say the cast failed (%d do):\n%s", n, s)
	}
	for _, b := range w.broken {
		t.Error(b)
	}
}

// What a frame is of follows the chart under the cursor too, whose column
// Bodies draws in focus; a chart file that cannot be read is of itself alone.
func TestWhatAComparisonIsOf(t *testing.T) {
	w, keys, run := pairWorld(t)
	keys("]")
	run("job 0")
	onAnna, _, _ := w.m.textWanted()
	keys("down")
	onBob, _, _ := w.m.textWanted()
	if onAnna.pair == "" || onAnna.pair != onBob.pair || onAnna.chart == onBob.chart {
		t.Fatalf("fixture: two charts under the cursor and one pair, got %q %q and %q %q", onAnna.chart, onAnna.pair, onBob.chart, onBob.pair)
	}
	if onAnna.of == onBob.of {
		t.Errorf("the frames of two charts under the cursor are of the same: %q", onAnna.of)
	}
	unread := w.m
	unread.sit = sitting.Apply(unread.sit, sitting.FileUnreadable{File: sitting.SlotFile(unread.sit.Scene().Shown[0]), Why: "refused", Sitting: unread.sit.ID()})
	q, _, _ := unread.textWanted()
	if q.unresolved == "" {
		t.Fatal("fixture: the base chart's file is not unresolved")
	}
	if q.of != q.unresolved {
		t.Errorf("a comparison that a chart file stops is of %q, want %q", q.of, q.unresolved)
	}
}
