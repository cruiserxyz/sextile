package timeline

import (
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
)

// A chart whose file could not be read has no house system: with the cursor on
// it the Timeline asks nothing in a guessed one; on Now it asks.
func TestTheTimelineRefusesAnUnresolvedCursorChart(t *testing.T) {
	berlin := location.PlaceInfo{Name: "Berlin", Lat: 52.52, Lon: 13.4, TZ: "Europe/Berlin"}
	slots, err := store.NewSlots(time.Date(2026, 11, 20, 2, 45, 0, 0, time.UTC), berlin)
	if err != nil {
		t.Fatal(err)
	}
	when := time.Date(1995, 9, 23, 16, 0, 0, 0, time.UTC)
	chart := store.SessionChart{ID: "anna", Name: "Anna", When: when, Place: berlin, Source: store.ChartSource{Kind: store.ChartKindFile, File: "anna.as"}}
	if err := slots.AddAnchored(chart, when, berlin); err != nil {
		t.Fatal(err)
	}
	s := sitting.Apply(sitting.New(), sitting.ChartsSetUp{Slots: slots, Lens: question.Hellenistic})
	s = sitting.Apply(s, sitting.FileUnreadable{File: "anna.as", Why: "refused", Sitting: s.ID()})
	asks := func(cursor int) bool {
		s := sitting.Apply(s, sitting.CursorTo{Index: cursor})
		_, ok := Feature(Config{}).Tab.Ask(door.NewFacts(s, state.State{}, nil, 132, 40))
		return ok
	}
	if asks(0) {
		t.Error("the Timeline asked for a chart with no house system")
	}
	if !asks(1) {
		t.Error("the Timeline did not ask on Now")
	}
}

// The list is asked for the month Now is wanted in, on the place's wall clock,
// whatever moment of it: a step inside the month is the same question, a step
// into the next month another, and the month turns at local midnight.
func TestTheTimelineAsksByTheTargetsMonth(t *testing.T) {
	berlin := location.PlaceInfo{Name: "Berlin", Lat: 52.52, Lon: 13.4, TZ: "Europe/Berlin"}
	start := time.Date(2026, 11, 20, 2, 45, 0, 0, time.UTC)
	slots, err := store.NewSlots(start, berlin)
	if err != nil {
		t.Fatal(err)
	}
	s := sitting.Apply(sitting.New(), sitting.ChartsSetUp{Slots: slots, Lens: question.Hellenistic})
	key := func(at time.Time) any {
		s := sitting.Apply(s, sitting.StepTime{Unit: sitting.Day, By: 1, To: at})
		q, ok := Feature(Config{}).Tab.Ask(door.NewFacts(s, state.State{}, nil, 132, 40))
		if !ok {
			t.Fatalf("no question at %v", at)
		}
		return q.Key
	}
	nov := key(start)
	if got := key(start.AddDate(0, 0, 7)); got != nov {
		t.Errorf("a week inside November asks again: %+v, was %+v", got, nov)
	}
	// 30 November 23:30 UTC is 1 December 00:30 in Berlin.
	if got := key(time.Date(2026, 11, 30, 23, 30, 0, 0, time.UTC)); got == nov {
		t.Error("the first hour of December in Berlin asks November's list")
	}
	if got := key(start.AddDate(0, 1, 0)); got == nov {
		t.Error("a month step asks nothing")
	}
	// The question reads the target, not the committed moment.
	stepped := sitting.Apply(s, sitting.StepTime{Unit: sitting.Month, By: 1, To: start.AddDate(0, 1, 0)})
	q, _ := Feature(Config{}).Tab.Ask(door.NewFacts(stepped, state.State{}, nil, 132, 40))
	if q.Key == nov || !stepped.Moment().Equal(start) {
		t.Errorf("the list is not asked for the target: key %+v, moment %v", q.Key, stepped.Moment())
	}
}
