package question

import (
	"testing"
	"time"
)

// Finding 4: a row on both lists is one row, whatever zone value each carries. A
// time.Time compared with == also compares its *Location, and two FixedZone
// values of the same offset are two locations.
func TestARowOnBothListsIsOneRowInAnyZoneValue(t *testing.T) {
	at := time.Date(2026, 10, 17, 12, 0, 0, 0, time.UTC)
	row := func(zone *time.Location) TimelineRow {
		return TimelineRow{Instant: at.In(zone), Line: "Moon (Sco) --> Sagittarius", Kind: TimelineKindIngress, Date: "10/17/2026", Weekday: "Sat", Time: "12:00"}
	}
	rows := []TimelineRow{row(time.FixedZone("a", 19800))}
	moon := []TimelineRow{row(time.FixedZone("b", 19800))}
	got := GroupRows(rows, moon, fixtureVoids(moon), func(string) bool { return true })
	if len(got) != 1 || got[0].Group != nil {
		t.Errorf("the row on both lists shows %d rows (day row %v), want the one", len(got), got[0].Group != nil)
	}
}

// Finding 6: the day row carries the Julian mark its rows carry.
func TestADayRowCarriesTheJulianMarkOfItsRows(t *testing.T) {
	at := time.Date(1500, 2, 10, 12, 0, 0, 0, time.UTC)
	moon := []TimelineRow{{Instant: at, Line: "Moon (Sco) --> Sagittarius", Kind: TimelineKindIngress, Date: "02/10/1500", Weekday: "Sun", Time: "12:00", Julian: true}}
	rows := []TimelineRow{{Instant: at.Add(time.Hour), Line: "x", Date: "02/10/1500", Julian: true}}
	got := GroupRows(rows, moon, fixtureVoids(moon), func(string) bool { return false })
	if len(got) == 0 || got[0].Group == nil || !got[0].Julian {
		t.Fatalf("day row Julian = %v, want true (rows %+v)", len(got) > 0 && got[0].Julian, got)
	}
}
