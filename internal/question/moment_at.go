package question

import (
	"slices"
	"time"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/location"
)

// MomentFault is why a date and a clock time are no moment at a place.
type MomentFault int

const (
	MomentOK MomentFault = iota
	// MomentNoYear: no four digits hold the year.
	MomentNoYear
	MomentNoMonth
	// MomentNoDay: the month has fewer days; Days says how many.
	MomentNoDay
	MomentNoHour
	MomentNoMinute
	// MomentReformed: one of the ten days that October 1582 left out.
	MomentReformed
	// MomentSkipped: the place's clock went past it; Before and After are the
	// last clock time before the jump and the first after it.
	MomentSkipped
	// MomentTooEarly: not after Julian Day 0 (TooEarly).
	MomentTooEarly
	// MomentUnheld: the one instant Go reads as no time at all, 3 January of
	// year 1 at 0:00 UT.
	MomentUnheld
	// MomentNoZone: the place's zone does not load, so its clock is not known.
	MomentNoZone
)

// WallMoment is what a date and a clock time are at a place.
type WallMoment struct {
	Fault MomentFault
	// At is the moment; Twice says the place's clock showed this time twice,
	// and At is the first.
	At    time.Time
	Twice bool
	// Days is MomentNoDay's length of the month.
	Days int
	// Before and After are MomentSkipped's two sides, as clock times; Before
	// is the last whole second.
	Before, After WallClock
}

// WallClock is a date and a clock time to the second, as a place shows it.
type WallClock struct {
	astrolog.Fields
	Second int
}

// MomentAt is the moment of the clock time f, at its first second, at place:
// the date in Astrolog's calendar (Julian before 15 October 1582), the clock
// in the zone a moment there is shown in (PlaceZone). It is the one reading of
// a typed date: what it refuses is never cast.
//
// Every offset the place's clock has within two days of f is tried, and one
// counts when it is in force at the moment it gives. So a jump of any size is
// met, a whole day (Samoa, 2011) and a quarter of an hour (Nepal, 1986) too.
// derivation: question.moment-at
func MomentAt(f astrolog.Fields, place location.PlaceInfo) WallMoment {
	cal := astrolog.AstrologCalendar{}
	switch {
	case f.Year < -9999 || f.Year > 9999:
		return WallMoment{Fault: MomentNoYear}
	case f.Month < 1 || f.Month > 12:
		return WallMoment{Fault: MomentNoMonth}
	case f.Day < 1 || f.Day > cal.DaysInMonth(f.Year, f.Month):
		return WallMoment{Fault: MomentNoDay, Days: cal.DaysInMonth(f.Year, f.Month)}
	case cal.ReformGap(f):
		return WallMoment{Fault: MomentReformed}
	case f.Hour < 0 || f.Hour > 23:
		return WallMoment{Fault: MomentNoHour}
	case f.Minute < 0 || f.Minute > 59:
		return WallMoment{Fault: MomentNoMinute}
	}
	loc, err := time.LoadLocation(place.TZ)
	if err != nil {
		return WallMoment{Fault: MomentNoZone}
	}
	parsed, err := cal.Parse(f, 0)
	if err != nil { // the checks above are Parse's own
		return WallMoment{Fault: MomentNoDay, Days: cal.DaysInMonth(f.Year, f.Month)}
	}
	wall := parsed.Instant // the clock time as if the place were at UT
	var found []time.Time
	periods := clockPeriods(wall, place, loc)
	for _, p := range periods {
		at := wall.Add(-time.Duration(p.offset) * time.Second)
		if offsetAt(at, place) == p.offset && !slices.ContainsFunc(found, at.Equal) {
			found = append(found, at)
		}
	}
	if len(found) == 0 {
		return skippedAt(wall, periods)
	}
	at := found[0]
	for _, t := range found[1:] {
		if t.Before(at) {
			at = t
		}
	}
	switch {
	case TooEarly(at):
		return WallMoment{Fault: MomentTooEarly}
	case at.IsZero():
		return WallMoment{Fault: MomentUnheld}
	}
	return WallMoment{At: at, Twice: len(found) > 1}
}

// WallAt is the clock time place shows at t: what MomentAt reads back as t,
// unless the place's clock showed it twice.
func WallAt(t time.Time, place location.PlaceInfo) WallClock {
	return wallClock(t.Add(time.Duration(offsetAt(t, place)) * time.Second))
}

// EarliestMoment is why a moment that is TooEarly is refused, as the Log
// and a typed date say it.
const EarliestMoment = "the earliest moment Astrolog can cast is in 4713 BC"

// clockPeriod is a stretch of one offset of a place's clock, from its start.
type clockPeriod struct {
	start  time.Time
	offset int
}

// clockPeriods are the stretches of place's clock that touch the two days
// either side of wall, in order.
func clockPeriods(wall time.Time, place location.PlaceInfo, loc *time.Location) []clockPeriod {
	const reach = 48 * time.Hour
	from, to := wall.Add(-reach), wall.Add(reach)
	periods := []clockPeriod{{start: from, offset: offsetAt(from, place)}}
	for at := from; ; {
		// Past the zone file's table Go counts every year as 365 days: on 31
		// December of a leap year the end it gives is behind, and the offset
		// holds to the year's end.
		_, end := at.In(loc).ZoneBounds()
		if end.IsZero() || !end.After(at) || end.After(to) {
			return periods
		}
		periods = append(periods, clockPeriod{start: end, offset: offsetAt(end, place)})
		at = end
	}
}

// offsetAt is the offset, in seconds east, of the zone place is shown in at t.
func offsetAt(t time.Time, place location.PlaceInfo) int {
	zone, _ := PlaceZone(t, place) // UT when the zone does not load, as Now is shown
	_, off := t.In(zone).Zone()
	return off
}

// skippedAt names the jump that went past wall.
func skippedAt(wall time.Time, periods []clockPeriod) WallMoment {
	m := WallMoment{Fault: MomentSkipped}
	for i := 1; i < len(periods); i++ {
		p := periods[i]
		before := p.start.Add(time.Duration(periods[i-1].offset) * time.Second)
		after := p.start.Add(time.Duration(p.offset) * time.Second)
		if !wall.Before(before) && wall.Before(after) {
			m.Before, m.After = wallClock(before.Add(-time.Second)), wallClock(after)
			return m
		}
	}
	return m
}

// wallClock is a clock time held as if at UT, in Astrolog's calendar.
func wallClock(t time.Time) WallClock {
	y, mo, d := astrolog.AstrologCalendar{}.DateOf(t, 0)
	return WallClock{Fields: astrolog.Fields{Year: y, Month: int(mo), Day: d, Hour: t.UTC().Hour(), Minute: t.UTC().Minute()}, Second: t.UTC().Second()}
}
