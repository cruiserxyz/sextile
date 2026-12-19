package screen

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/features/timeline"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
)

// The Timeline's lists on screen (item 7a).

// Rows that arrive above the cursor keep it on its row: the cursor follows the
// event, known by its identity, not its index (rules B2, B9). The month moves
// as the minute tick moves it, not by a key: a key that moves Now sends the
// cursor to Now (decision 0109, TestANowKeyBringsTheCursorToNowOnItsLine).
func TestRowsArrivingAboveTheCursorKeepItsRow(t *testing.T) {
	start := time.Date(2026, 11, 20, 2, 45, 0, 0, time.UTC)
	list := []question.TimelineRow{
		{Instant: start.Add(time.Hour), Line: "Sun Tri Jupiter"},
		{Instant: start.Add(2 * time.Hour), Line: "Moon Squ Mars"},
		{Instant: start.Add(3 * time.Hour), Line: "Moon Squ Mars"}, // printed alike, another event
	}
	extra := false
	search := func(context.Context, time.Time, location.PlaceInfo, question.Lens) ([]question.TimelineRow, error) {
		if extra {
			return append([]question.TimelineRow{{Instant: start.Add(-time.Hour), Line: "Venus Sex Mars"}}, list...), nil
		}
		return list, nil
	}
	m := New(Options{Unlisted: []door.Feature{timeline.Feature(timeline.Config{Search: listSearch(search)})}})
	m.width, m.height = 132, 40
	m.st, _ = state.Step(m.st, state.StartDone{OK: true})
	m = setUp(t, m).attachDetails()
	m, reader := m.reask().keepListening()
	m = deliver(t, m, reader())
	m, _ = keysIn(t, m, "down", "down")
	if row, _ := m.facts().Cursor(timeline.Surface); row != 2 {
		t.Fatalf("fixture: the cursor is on row %d, want 2", row)
	}
	extra = true
	// another month, as no key moves it: the list is asked again
	to := question.StepMoment(m.sit.Target(), m.sit.Place(), 0, 1, 0, 0)
	next, reader := m.timeMoved(sitting.StepTime{Unit: sitting.Month, By: 1, To: to}, true, false)
	m = next.(Model)
	if reader == nil {
		t.Fatal("the month step asked nothing")
	}
	// the engine's answers in the order they come, until the list's
	for range 20 {
		if m.st.Surfaces()[timeline.Surface].Content.Kind == state.Landed {
			break
		}
		m = deliver(t, m, nextAnswer(m.eng)())
	}
	if c := m.st.Surfaces()[timeline.Surface].Content; c.Kind != state.Landed {
		t.Fatalf("the list asked again did not land: %+v", c)
	}
	row, _ := m.facts().Cursor(timeline.Surface)
	rows, _ := door.Answer[timeline.Rows](m.facts(), timeline.Surface)
	if row != 3 || !rows.At(row).Instant.Equal(start.Add(3*time.Hour)) {
		t.Errorf("after a row arrived above, the cursor is on row %d (%v), want 3, the same event", row, rows.At(row).Instant)
	}
}

// The agreement of item V0, on screen: Bodies' Moon lane and the Timeline's
// day row read the one void owner. On 20 November 2026 in Berlin the void
// starts at 02:46: at 02:45 the lane says nothing and the 20th's day row says
// "v/c from 2:46" (the 24-hour clock); at 02:46 the lane says v/c, from the same start.
func TestTheMoonsLaneAndTheDayRowAgree(t *testing.T) {
	for _, c := range []struct {
		mi   int
		lane string
	}{{45, panel.MoonLaneNone}, {46, panel.MoonLaneVoid}} {
		d := clockScreen(t, berlinAt(t, 2026, time.November, 20, 2, c.mi), Options{Reports: fromText(fakeReport)})
		moon, _ := d.m.sit.Lens().Registry.ByName("Moon")
		if got := d.m.moonLane()[moon.Number]; got != c.lane {
			t.Errorf("02:%d: the Moon's lane says %q, want %q", c.mi, got, c.lane)
		}
		d.m = d.m.attachDetails()
		d.m = d.m.reask()
		d.settle()
		rows, ok := door.Answer[timeline.Rows](d.m.facts(), timeline.Surface)
		if !ok {
			t.Fatalf("02:%d: the Timeline did not land", c.mi)
		}
		var day *question.RowGroup
		for i := range rows.Len() {
			if r := rows.At(i); r.Group != nil && strings.Contains(r.Date, "11/20/2026") {
				day = r.Group
			}
		}
		if day == nil || day.VoidFrom != "2:46" {
			t.Errorf("02:%d: the 20th's day row is %+v, want v/c from 2:46", c.mi, day)
		}
	}
}

// The Timeline's list lands with its cursor on the nearest event while no key
// placed it (old nearestTimelineRow on landing), and a list that lands after a
// key keeps the row the key put it on (decision 0036's now, then same).
func TestTheTimelineLandsOnTheNearestEvent(t *testing.T) {
	st := newStatechart(listed(Options{}, newVoidHold(), newCycleHold()))
	items := []string{"a", "b", "c", "d", "e"}
	st, _ = state.Step(st, state.Want{Surface: timeline.Surface, W: 1})
	st, _ = state.Step(st, state.Answer{Surface: timeline.Surface, W: 1, OK: true, Items: items, NowRow: 3})
	if c := st.Surfaces()[timeline.Surface].Cursor; c.Row != 3 {
		t.Fatalf("the list landed with its cursor on row %d, want the nearest event's row 3", c.Row)
	}
	// a key places the cursor: it moves only once the start is over
	st, _ = state.Step(st, state.StartDone{OK: true})
	st, _ = state.Step(st, state.MoveCursor{Surface: timeline.Surface, Row: 1, Item: "b"})
	st, _ = state.Step(st, state.Want{Surface: timeline.Surface, W: 2})
	st, _ = state.Step(st, state.Answer{Surface: timeline.Surface, W: 2, OK: true, Items: items, NowRow: 3})
	if c := st.Surfaces()[timeline.Surface].Cursor; c.Row != 1 {
		t.Errorf("a list after a key landed with its cursor on row %d, want row 1, where the key put it", c.Row)
	}
}
