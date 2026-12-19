package sitting

import (
	"testing"

	"github.com/cruiserxyz/sextile/internal/location"
)

var lisbon = location.PlaceInfo{Name: "Lisbon", Country: "PT", Lat: 38.72, Lon: -9.14, TZ: "Europe/Lisbon"}

// A city chosen moves Now alone: every open chart keeps its own place, and
// the sitting, its cursor and its moment are the same.
func TestAChosenCityMovesNowAlone(t *testing.T) {
	s := defaultsWorld(t)
	before := s.Slots().All()
	id, cursor, target := s.ID(), s.Cursor(), s.Target()
	s = Apply(s, PlaceChosen{Place: lisbon})
	if s.Place() != lisbon {
		t.Fatalf("Now's place is %+v, want Lisbon", s.Place())
	}
	after := s.Slots().All()
	if len(after) != len(before) {
		t.Fatalf("%d charts after, %d before", len(after), len(before))
	}
	for i, a := range after {
		if a.Floating {
			continue
		}
		if a.Location != before[i].Location || a.Chart.Name != before[i].Chart.Name {
			t.Errorf("%s moved to %+v", a.Chart.Name, a.Location)
		}
	}
	if s.ID() != id || s.Cursor() != cursor || !s.Target().Equal(target) {
		t.Errorf("the sitting changed: id %d→%d, cursor %d→%d, target %v→%v", id, s.ID(), cursor, s.Cursor(), target, s.Target())
	}
	if before[len(before)-1].Location == lisbon {
		t.Error("the sitting before the choice was changed in place")
	}
}

// A place with no time zone, or a sitting with no charts, changes nothing.
func TestACityWithNoZoneMovesNothing(t *testing.T) {
	s := defaultsWorld(t)
	was := s.Place()
	s = Apply(s, PlaceChosen{Place: location.PlaceInfo{Name: "Nowhere"}})
	if s.Place() != was {
		t.Errorf("a place with no zone moved Now to %+v", s.Place())
	}
	if n := Apply(New(), PlaceChosen{Place: lisbon}); n.HasCharts() {
		t.Error("a city chosen with no charts set them up")
	}
}
