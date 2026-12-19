package screen

import (
	"strings"
	"testing"

	"github.com/cruiserxyz/sextile/internal/screen/state"
)

// Space on a Bodies row marks that planet for the chart under the Chart
// cursor, and again unmarks it; the mark is that chart's alone.
func TestSpaceOnBodiesMarksThePlanetOfTheChartUnderTheCursor(t *testing.T) {
	d := startRestored(t)
	d.m = withCharts(t, d.m, "Alpha")
	cur := d.m.sit.Cursor()
	d = d.key("3")
	o, ok := d.m.bodyAtCursor()
	if !ok {
		t.Fatal("no planet under Bodies' cursor")
	}
	d = d.key(" ")
	slots := d.m.sit.Slots()
	if !slots.ObjectSelected(cur, o.Number) {
		t.Fatalf("Space on Bodies did not mark %s on chart %d", o.Name, cur)
	}
	for i := range slots.All() {
		if i != cur && slots.HasMarks(i) {
			t.Errorf("chart %d holds a mark it was not given", i)
		}
	}
	if d = d.key(" "); d.m.sit.Slots().HasMarks(cur) {
		t.Errorf("a second Space left %s marked", o.Name)
	}
}

// Marks typed while the mark before them is still being drawn all land:
// Space, down, Space with no answer between them marks both planets, as
// the old screen does (judge 40-bodies-marks~race). A mark asks only for
// the Aspects list it narrows, so Bodies keeps its rows meanwhile.
func TestMarksTypedWhileOneIsDrawnAllLand(t *testing.T) {
	d := startRestored(t)
	d.m = withCharts(t, d.m, "Alpha")
	cur := d.m.sit.Cursor()
	d = d.key("3")
	first, ok := d.m.bodyAtCursor()
	if !ok {
		t.Fatal("no planet under Bodies' cursor")
	}
	d.send(keyMsg(" ")).send(keyMsg("down"))
	second, ok := d.m.bodyAtCursor()
	if !ok || second.Number == first.Number {
		t.Fatalf("down while the mark is drawn did not move Bodies' cursor (on %s)", second.Name)
	}
	d.send(keyMsg(" ")).settle()
	for _, o := range []string{first.Name, second.Name} {
		n := first.Number
		if o == second.Name {
			n = second.Number
		}
		if !d.m.sit.Slots().ObjectSelected(cur, n) {
			t.Errorf("%s is not marked: a key typed while a mark was drawn was lost", o)
		}
	}
}

// The narrowed Aspects list is remembered by all it depends on: the same
// marks again at another moment cast the list anew, never the one remembered
// from the moment before (the memory keys by the chart text's question).
func TestTheSameMarksAtAnotherMomentAskTheirListAgain(t *testing.T) {
	d := clockScreen(t, restoreNow, offline(Options{}))
	d.key("3")
	d.key(" ")
	first, ok := d.m.answered[surfaceAspects].value.(shownAspectsAnswer)
	if !ok || first.report == "" {
		t.Fatal("fixture: a mark on the floating chart drew no narrowed list")
	}
	d.key(" ")
	d.key("d")
	if n := d.callsOf(" "); n == 0 {
		t.Error("the same marks a day on made no Astrolog call")
	}
	again, _ := d.m.answered[surfaceAspects].value.(shownAspectsAnswer)
	if again.report == first.report {
		t.Error("the same marks a day on drew the list of the day before")
	}
}

// A mark asks only for what it changes on screen (decision 0122): the
// narrowed Aspects list, never the chart text, whose frame stays the one
// drawn; the old screen cast the whole chart again (judge decided line
// calls marks-text-recast).
func TestAMarkRecastsNoChartText(t *testing.T) {
	d := clockScreen(t, restoreNow, offline(Options{}))
	d.key("3")
	text := d.m.answered[surfaceText].want
	d.key(" ")
	if got := d.m.answered[surfaceText].want; got != text {
		t.Errorf("%s: a mark asked the chart text again (want %d, then %d)", "marks-text-recast", text, got)
	}
	a, ok := d.m.answered[surfaceAspects].value.(shownAspectsAnswer)
	if !ok || len(a.calls) == 0 {
		t.Fatal("a mark drew no narrowed Aspects list")
	}
	for _, c := range a.calls {
		if !strings.Contains(c, "-R0") {
			t.Errorf("the narrowed list's call holds every planet: %s", c)
		}
	}
}

// The marked planets' list is the chart's own: another pair tab leaves it
// alone, asked nothing (decision 0122); the old screen cast it again at every
// tab (judge decided line calls marks-list-recast).
func TestAnotherPairTabAsksTheMarkedListNothing(t *testing.T) {
	d, _ := removeScreen(t, annaSelected, bobSelected)
	d.key("up").key("3").key(" ")
	if _, ok := d.m.answered[surfaceAspects].value.(shownAspectsAnswer); !ok || !d.m.shownAspectsAsked {
		t.Fatal("fixture: a mark on Bob in the comparison drew no narrowed list")
	}
	list := d.m.answered[surfaceAspects].want
	d.key("4")
	for _, k := range []string{"]", "[", "]"} {
		d.key(k)
		if got := d.m.answered[surfaceAspects].want; got != list {
			t.Errorf("%s: %q asked the marked list again (want %d, then %d)", "marks-list-recast", k, list, got)
		}
	}
	if !d.m.aspectsBright() {
		t.Error("the marked list is not drawn bright on the pair tab")
	}
}

// Details over the Aspects panel draws the marked planets' list as the panel
// does: dimmed while the list of other marks is on its way, the chart text
// landed and bright beside it (a mark recasts no chart text).
func TestDetailsDimsTheMarkedListWhileOtherMarksAreOnTheirWay(t *testing.T) {
	d := clockScreen(t, restoreNow, offline(Options{}))
	d.key("3").key(" ").key("down")
	d.send(keyMsg(" "))
	if d.m.eng.Pending() == 0 || state.LookOf(d.m.st, surfaceText) != state.LookBright || state.LookOf(d.m.st, surfaceAspects) == state.LookBright {
		t.Fatalf("fixture: a second mark is not on its way beside a bright chart text (pending %d)", d.m.eng.Pending())
	}
	d.send(keyMsg("4"))
	if !d.m.detailsShown() || d.m.focused() != PanelAspects {
		t.Fatal("fixture: Details is not beside the marked chart's Aspects")
	}
	if _, dim, _, _ := d.m.detailsTextBody(); !dim {
		t.Error("Details draws the marked list of the marks before bright while the new one is on its way")
	}
	d.settle()
	if body, dim, blank, _ := d.m.detailsTextBody(); dim || blank || body.Text == "" {
		t.Errorf("the new marked list landed and Details is dimmed %v, blank %v", dim, blank)
	}
}

// The marked planets' list keeps Astrolog's colours as the full list does:
// the answer carries the coloured report beside the plain one, and the frame
// Details draws from hands both on, so Details over a marked list is in colour.
func TestTheMarkedListKeepsItsColours(t *testing.T) {
	d, _ := removeScreen(t, annaSelected, bobSelected)
	d.key("up").key("3").key(" ")
	a, ok := d.m.answered[surfaceAspects].value.(shownAspectsAnswer)
	if !ok || a.report == "" {
		t.Fatal("fixture: a mark on Bob in the comparison drew no narrowed list")
	}
	if a.colour == "" || !strings.Contains(a.colour, "\x1b[") {
		t.Fatalf("the narrowed list lost its colours: %q", a.colour)
	}
	if f := d.m.aspectsFrame(); f == nil || f.AspectsColour != a.colour || f.AspectsReport != a.report {
		t.Error("the frame Details draws from does not carry the narrowed list's colours")
	}
}
