package screen

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/features/timeline"
)

// ctrl+pgup and ctrl+pgdown from the Chart panel scroll the Timeline that
// Details shows, by its own window (old scrollDetailsTab): the tab's Scroll
// is handed the step.
func TestTheScrollKeysReachTheTimelineFromOutside(t *testing.T) {
	var got []int
	tl := timeline.Feature(timeline.Config{})
	tl.Tab.Ask = func(door.Facts) (door.SurfaceAsk, bool) { return door.SurfaceAsk{}, false }
	tl.Tab.Scroll = func(_ door.Facts, delta int, _ *door.Act) { got = append(got, delta) }
	o := Options{Unlisted: []door.Feature{tl}, Reports: fromText(fakeReport), NoLane: true}
	d := clockScreen(t, berlinAt(t, 2026, time.October, 24, 9, 0), o)
	d.key("2")
	if d.m.detailsActive() != TabDetailsTimeline || d.m.st.Focus().Details.Attached {
		t.Fatalf("fixture: Details shows %v, attached %v; want the Timeline, not attached", d.m.detailsActive(), d.m.st.Focus().Details.Attached)
	}
	d.send(tea.KeyMsg{Type: tea.KeyCtrlPgUp}).settle()
	d.send(tea.KeyMsg{Type: tea.KeyCtrlPgDown}).settle()
	if len(got) != 2 || got[0] != -detailsScrollStep || got[1] != detailsScrollStep {
		t.Errorf("the Timeline's Scroll was handed %v, want [%d %d]", got, -detailsScrollStep, detailsScrollStep)
	}
}

// Enter in Details on a tab other than the Timeline leads no body: the
// Bodies cursor stays where it was, though the Timeline's cursor stands on
// an event of Venus (old jumpToTimelineRow, which only the Timeline's tab
// reaches). 28-details at 80x24: 0, 0, Enter.
func TestEnterOnTheReportTabLeadsNoBody(t *testing.T) {
	probeStub(t, nil)
	d := clockScreen(t, berlinAt(t, 2026, time.October, 25, 9, 0), Options{NoLane: true, Reports: fromText(fakeReport)})
	d.send(tea.WindowSizeMsg{Width: 80, Height: 24}).settle()
	d.key("0").key("0")
	if d.m.detailsActive() == TabDetailsTimeline {
		t.Fatal("fixture: after 0 0 Details still shows the Timeline")
	}
	if pressed, onRow := timeline.CursorRow(d.m.facts()); !onRow || pressed.Group != nil {
		t.Fatalf("fixture: the Timeline's cursor is on no event (%v)", onRow)
	}
	before := d.m.bodiesCursor()
	d.key("enter")
	if got := d.m.bodiesCursor(); got != before {
		t.Errorf("Enter on the report tab moved the Bodies cursor from %d to %d", before, got)
	}
}

// While the Timeline's filter line is open the bar is the line's own: Apply
// and Back, and nothing of Details' (old timelineSearchBindings).
func TestTheTimelineFilterLineHasItsOwnBar(t *testing.T) {
	probeStub(t, nil)
	d := clockScreen(t, berlinAt(t, 2026, time.October, 25, 9, 0), Options{NoLane: true, Reports: fromText(fakeReport)})
	d.key("enter")
	if d.m.detailsActive() != TabDetailsTimeline || !d.m.st.Focus().Details.Attached {
		t.Fatalf("fixture: Details shows %v, attached %v", d.m.detailsActive(), d.m.st.Focus().Details.Attached)
	}
	d.key("/")
	if !timeline.Typing(d.m.facts()) {
		t.Fatal("fixture: / did not open the Timeline's line")
	}
	bar := ansi.Strip(d.m.keyBar())
	if !strings.Contains(bar, "Apply: <enter>") || !strings.Contains(bar, "Back: <esc>") || strings.Contains(bar, "Jump") {
		t.Errorf("the bar with the line open: %q", bar)
	}
}
