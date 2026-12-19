package screen

import (
	"slices"
	"strings"
	"testing"

	"github.com/cruiserxyz/sextile/internal/screen/features/timeline"
)

// heldWords are the large Log's held lines in words.
func heldWords(d *driver) []string {
	var out []string
	for _, l := range d.m.LogLines() {
		if l.Lane == LaneAsk && l.Held && l.Words {
			out = append(out, l.Text)
		}
	}
	return out
}

// The Timeline drawn in Details is in the large Log as its words, one held
// line a kind of search on screen, under an action, never a command.
func TestTheTimelineIsListedInWords(t *testing.T) {
	d, _ := enteredScreen(t)
	rows, ok := d.m.answered[timeline.Surface].value.(timeline.Rows)
	if !ok {
		t.Fatal("fixture: no Timeline answer")
	}
	want := timeline.Words(d.m.facts(), rows, rows.Name)
	if len(want) == 0 || !strings.HasPrefix(want[0], "The sky, ") {
		t.Fatalf("fixture: the Timeline's words are %q", want)
	}
	got := heldWords(d)
	for _, w := range want {
		if !slices.Contains(got, w) {
			t.Errorf("the Timeline is drawn, the large Log does not hold %q: %q", w, got)
		}
	}
	for _, l := range d.m.LogLines() {
		if l.Lane == LaneAsk && l.Words && (strings.HasPrefix(l.Text, "astrolog") || l.Action == 0) {
			t.Errorf("a line in words is a command or under no action: %+v", l)
		}
	}
}

// A comparison's list on a pair tab is in the large Log as words, the base's
// name first; none of its calls is listed.
func TestAComparisonIsListedInWords(t *testing.T) {
	d, _ := removeScreen(t, annaSelected, bobSelected)
	d.key("up").key("]").key("4") // Bob in Anna, Aspects focused
	if !isAspectsPairTab(d.m.aspectsStrip().activeID()) {
		t.Fatal("fixture: Aspects is not on a pair tab")
	}
	const want = "Anna with Bob, comparison"
	if got := heldWords(d); !slices.Contains(got, want) {
		t.Errorf("the pair tab is drawn, the large Log holds %q, want %q", got, want)
	}
}
