package screen

import (
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/store"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/features/timeline"
)

// Enter stores what it shows (old S4a A19): with Now selected beside a
// chart, Enter on the chart's aspect row shows that chart's pair with Now on
// Aspects, and then Enter on a sky row shows Now's own tab; after each, the
// tab the screen shows is the one the lit cell is on, so the cell is in view.
func TestEnterShowsTheTabOfItsRow(t *testing.T) {
	d := timelineCompare(t)
	d.m = d.m.attachDetails().reask()
	d.settle()
	if d.m.detailsActive() != TabDetailsTimeline {
		t.Fatalf("fixture: Details is on %v", d.m.detailsActive())
	}
	for _, c := range []struct {
		name    string
		numeral func(int) bool
	}{
		{"a chart row", func(n int) bool { return n > 0 }},
		{"then a sky row", func(n int) bool { return n == 0 }},
	} {
		found := false
		for range 200 {
			r, ok := timeline.CursorRow(d.m.facts())
			if !ok {
				t.Fatal("fixture: the Timeline has no rows")
			}
			if r.Group == nil && r.Kind == question.TimelineKindAspect && r.Resolved && r.Station == "" && c.numeral(r.Numeral) {
				found = true
				break
			}
			d.key("down")
		}
		if !found {
			t.Fatalf("fixture: no resolved aspect row for %s", c.name)
		}
		d.key("enter")
		d.settle()
		mk := d.m.enteredMark(false)
		if mk.Tab == "" {
			t.Fatalf("%s: no lit cell after Enter", c.name)
		}
		if shown := string(d.m.aspectsStrip().activeID()); shown != mk.Tab {
			t.Errorf("%s: Aspects shows %q, the lit cell is on %q", c.name, shown, mk.Tab)
		}
	}
}

// timelineCompare is Anna and Now selected, Anna's pair with Now on Aspects,
// with the real Timeline (compareScreen's start without its quiet one).
func timelineCompare(t *testing.T) *driver {
	t.Helper()
	sessionSandbox(t)
	h := open(t)
	s := h.Session()
	pool(t, annaSelected.file, annaSelected.text)
	s.Slots = append(s.Slots, store.SessionSlot{Chart: copyIn(t, h, annaSelected.file), Usable: true, Selected: true})
	s.FloatingSelected = true
	writeSession(t, h, s)
	m := New(Options{Session: open(t), Now: func() time.Time { return restoreNow }, Reports: fromText(fakeReport), NoLane: true})
	m.width, m.height = 132, 40
	d := &driver{t: t, m: m}
	_, aspects := registries()
	for _, msg := range []tea.Msg{probedMsg{}, ephemerisMsg{}, prefsMsg{candidate: &berlinCity},
		atlasMsg{index: []location.Indexed{}}, objectsMsg{rows: restoreRegistry()}, aspectsMsg{rows: aspects}} {
		d.send(msg)
	}
	d.settle()
	if f := d.m.textFrame; f == nil || !f.cast.comparing {
		t.Fatal("fixture: Anna and Now made no comparison")
	}
	return d
}
