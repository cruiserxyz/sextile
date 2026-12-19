package screen

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/pkg/aspect"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/features/timeline"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
)

// enteredScreen is the restored screen with the real Timeline: Now alone with Details attached on the Timeline, its list
// landed, the cursor on the first resolved sky aspect row whose led body
// Bodies lists.
func enteredScreen(t *testing.T) (*driver, question.TimelineRow) {
	t.Helper()
	h := open(t)
	m := New(Options{Session: h, Now: func() time.Time { return restoreNow }, Reports: fromText(fakeReport)})
	m.width, m.height = 132, 40
	d := &driver{t: t, m: m}
	for _, msg := range []tea.Msg{probedMsg{}, ephemerisMsg{}, prefsMsg{candidate: &berlinCity},
		atlasMsg{index: []location.Indexed{}}, objectsMsg{rows: restoreRegistry()}, aspectsMsg{rows: func() []aspect.RegistryAspect { _, a := registries(); return a }()}} {
		d.send(msg)
	}
	d.settle()
	d.m.opt.Config = Config{Color: ColorAlways}
	d.m = d.m.attachDetails().reask()
	d.settle()
	if !d.m.st.Focus().Details.Attached || d.m.detailsActive() != TabDetailsTimeline {
		t.Fatalf("Details is not on the Timeline: attached %v, tab %v", d.m.st.Focus().Details.Attached, d.m.detailsActive())
	}
	for range 80 {
		r, ok := timeline.CursorRow(d.m.facts())
		if !ok {
			t.Fatal("the Timeline has no rows")
		}
		if r.Group == nil && r.Kind == question.TimelineKindAspect && r.Resolved && r.Numeral == 0 && r.Station == "" {
			if o, ok := question.LeadObject(r); ok && o.Number < 10 {
				return d, r
			}
		}
		d.key("down")
	}
	t.Fatal("no resolved sky aspect row of a planet in the list")
	return nil, question.TimelineRow{}
}

// Enter on a sky aspect row keeps Details open, lands Now on the row's
// minute, walks the Bodies cursor to the row's led body, marks the row's
// cell on `Aspects` in the aspect's colour and lights that body's row in it;
// the marks end when the moment moves.
func TestEnterOnAnAspectMarksItsCellAndItsBody(t *testing.T) {
	d, r := enteredScreen(t)
	d.key("enter")
	if !d.m.st.Focus().Details.Attached {
		t.Fatal("Enter closed Details")
	}
	if want := r.Instant.Add(59e9); !d.m.sit.Moment().Equal(want) {
		t.Fatalf("Now is at %v, want %v", d.m.sit.Moment(), want)
	}
	o, _ := question.LeadObject(r)
	if got, ok := panel.ObjectAtCursor(d.m.textFrame.Positions, d.m.textFrame.Cusps, d.m.bodiesCursor()); !ok || got != o {
		t.Errorf("the Bodies cursor is on %v, want the row's led body %v", got, o)
	}
	mk := d.m.enteredMark(true)
	if mk.Tab != string(TabAspects) || mk.Kind != r.AspectID || mk.Colour == "" {
		t.Errorf("the mark is %+v, want the row's aspect on Aspects in its colour", mk)
	}
	if lit, lm := d.m.enteredLit(true); lit != o || lm.Colour != mk.Colour {
		t.Errorf("Bodies lights %v in %q, want %v in the cell's colour %q", lit, lm.Colour, o, mk.Colour)
	}
	if r, ok := d.m.layout().rects[PanelBodies]; !ok || r.h < 3 {
		t.Error("Bodies is not open beside Details")
	} else {
		var drawn []string
		for _, ln := range strings.Split(d.m.View(), "\n")[r.y+1 : r.y+r.h-1] {
			drawn = append(drawn, ansi.Cut(ln, r.x+1, r.x+r.w-1))
		}
		// a lit row starts its name in the colour; an unlit one colours from the glyph
		// (the cursor row's bold, re-applied after each code, is left out)
		body := strings.ReplaceAll(strings.Join(drawn, "\n"), "\x1b[1m", "")
		if lit := string(panel.NormalWeightSGR(mk.Colour)); lit == "" || !strings.Contains(body, lit+o.Name) {
			t.Errorf("Bodies draws no row in the cell's colour %q (%q)", mk.Colour, lit)
		}
	}
	d.key("h") // an hour on: the moment is not the row's any more
	if mk := d.m.enteredMark(true); mk.Tab != "" {
		t.Errorf("after the moment moved the mark is %+v", mk)
	}
}

// The marked cell keeps its place in view and is drawn bold, however weak
// its power ranks (old layoutWaterfallGridKeeping).
func TestTheMarkedCellStaysInView(t *testing.T) {
	d, r := enteredScreen(t)
	d.key("enter")
	f := *d.m.textFrame
	mk := d.m.enteredMark(false)
	if mk.Tab == "" {
		t.Fatal("no mark after Enter")
	}
	var own []aspect.Aspect
	for _, a := range f.Aspects {
		if a.Kind == mk.Kind && (a.AObject == mk.First && a.BObject == mk.Other || a.AObject == mk.Other && a.BObject == mk.First) {
			own = append(own, a)
		}
	}
	if len(own) != 1 || len(f.Aspects) < 2 {
		t.Fatalf("fixture: %d cells are the row's of %d", len(own), len(f.Aspects))
	}
	plain := Config{Color: ColorNever}
	bag := aspectsBag(f, true, nil)
	bag.Entered = mk
	shown := ansi.Strip(panel.RenderAspectsTabRows(bag, 1, 1, plain))
	alone := aspectsBag(f, true, nil)
	alone.Rows = own
	if want := ansi.Strip(panel.RenderAspectsTabRows(alone, 1, 1, plain)); shown != want {
		t.Errorf("in a one-cell window %q is shown, want the row's cell %q (%s)", shown, want, r.Line)
	}
	if !strings.Contains(panel.RenderAspectsTabRows(bag, 1, 1, plain), "\x1b[1m") {
		t.Error("the marked cell is not bold")
	}
}

// An entered station row's word is its body's in the speed lane: S/R
// retrograde, S/D direct; an aspect row forces nothing.
func TestAnEnteredStationForcesItsWord(t *testing.T) {
	saturn := aspect.Object{Number: 6, Name: "Saturn"}
	for _, c := range []struct {
		word string
		want panel.Station
	}{{"S/R", panel.StationRetro}, {"S/D", panel.StationDirect}} {
		r := question.TimelineRow{Kind: question.TimelineKindStation, Station: c.word, Object: saturn, Resolved: true}
		if got := stationOf(r); got[6] != c.want || len(got) != 1 {
			t.Errorf("%s forces %v", c.word, got)
		}
	}
	if got := stationOf(question.TimelineRow{Kind: question.TimelineKindAspect, Object: saturn}); got != nil {
		t.Errorf("an aspect row forces %v", got)
	}
}

// Rule B6: Enter keeps Details open on every row kind: an event (above) and
// a day row, which only opens or closes.
func TestEnterOnADayRowKeepsDetails(t *testing.T) {
	d, _ := enteredScreen(t)
	for range 200 {
		if r, _ := timeline.CursorRow(d.m.facts()); r.Group != nil {
			open := r.Group.Open
			moment := d.m.sit.Moment()
			d.key("enter")
			got, _ := timeline.CursorRow(d.m.facts())
			if !d.m.st.Focus().Details.Attached || got.Group == nil || got.Group.Open == open || !d.m.sit.Moment().Equal(moment) {
				t.Errorf("Enter on a day row: attached %v, row %+v, moment moved %v", d.m.st.Focus().Details.Attached, got, !d.m.sit.Moment().Equal(moment))
			}
			return
		}
		d.key("up")
	}
	t.Fatal("no day row above the cursor")
}

// Rule B7: leaving Details and coming back keeps the Timeline's cursor and
// its window.
func TestLeavingDetailsKeepsTheTimelinesCursor(t *testing.T) {
	d, _ := enteredScreen(t)
	for range 5 {
		d.key("down")
	}
	before, _ := timeline.CursorRow(d.m.facts())
	view := d.m.View()
	d.key("esc")
	if d.m.st.Focus().Details.Attached {
		t.Fatal("Esc did not leave Details")
	}
	d.m = d.m.attachDetails()
	d.settle()
	after, _ := timeline.CursorRow(d.m.facts())
	if after.Line != before.Line || !after.Instant.Equal(before.Instant) {
		t.Errorf("the cursor came back on %q, was on %q", after.Line, before.Line)
	}
	if d.m.View() != view {
		t.Error("the screen on return is not the screen left")
	}
}

// A step of Now ends the Timeline's filter (old clearDetailsFilters); the
// clock's own tick does not move Now by a key and is not tested here.
func TestAStepEndsTheTimelinesFilter(t *testing.T) {
	d, _ := enteredScreen(t)
	d.key("/").key("T").key("r").key("i").key("enter")
	if q := timeline.Query(d.m.facts()); q != "Tri" {
		t.Fatalf("the filter is %q, want Tri", q)
	}
	d.key("d")
	if q := timeline.Query(d.m.facts()); q != "" {
		t.Errorf("after a step the filter is still %q", q)
	}
}

// The filter is the Timeline's: a body marked in Bodies asks another list,
// and the filter typed before it stands over that list, as it does when the
// mark is taken off. A step of Now ends it while the list is still on its way.
func TestAMarkKeepsTheTimelinesFilter(t *testing.T) {
	d, _ := enteredScreen(t)
	d.key("/").key("T").key("r").key("i").key("enter")
	d.key("esc")
	for _, what := range []string{"marked", "unmarked"} {
		d.key("3").key(" ")
		d.settle()
		d.key("2")
		d.settle()
		if q := timeline.Query(d.m.facts()); q != "Tri" {
			t.Errorf("a body %s: the filter is %q, want Tri", what, q)
		}
	}
	d.key("3").key(" ").key("2").key("d")
	d.settle()
	if q := timeline.Query(d.m.facts()); q != "" {
		t.Errorf("after a mark and a step the filter is still %q", q)
	}
}
