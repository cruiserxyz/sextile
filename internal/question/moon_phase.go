package question

import (
	"time"

	"github.com/cruiserxyz/sextile/internal/astrolog"
)

// The Moon phase jump: p and P put Now on
// the next or the previous Sun-Moon phase, where Enter on that phase's row of
// the Timeline would, read from the void searches already held, never asked.

// phaseLanding is where Enter puts the moment on a phase row: the last second
// of its printed minute (a phase is not an S/R station).
func phaseLanding(r astrolog.TimelineRow) time.Time { return r.Instant.Add(59 * time.Second) }

// NextPhase is where a jump from t lands: the first phase landing after t
// (dir > 0) or the last one before it (dir < 0), from held months of frame:
// t's month in zone and, past its last or before its first phase, the month
// beside it. false when t's month is not held, or the phase is in a month not
// held: nothing is guessed.
func NextPhase(t time.Time, dir int, zone *time.Location, frame VoidFrame, held []VoidMonth) (time.Time, bool) {
	local := t.In(zone)
	month := time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, zone)
	side := month.AddDate(0, dir, 0)
	pick := func(m time.Time) (time.Time, bool, bool) {
		var best time.Time
		found, any := false, false
		for _, h := range held {
			if !sameFrame(h.Key, frame) || h.Key.Year != m.Year() || h.Key.Month != m.Month() {
				continue
			}
			any = true
			for _, r := range h.Rows {
				if !astrolog.IsPhaseRow(r) {
					continue
				}
				at := phaseLanding(r)
				switch {
				case dir > 0 && at.After(t) && (!found || at.Before(best)):
					best, found = at, true
				case dir < 0 && at.Before(t) && (!found || at.After(best)):
					best, found = at, true
				}
			}
		}
		return best, found, any
	}
	at, found, held0 := pick(month)
	if !held0 {
		return time.Time{}, false
	}
	if found {
		return at, true
	}
	at, found, _ = pick(side)
	return at, found
}

// sameFrame says a held month was searched under frame.
func sameFrame(k VoidKey, frame VoidFrame) bool {
	f := VoidKeyFor(frame.request(k.Year, k.Month, k.Offset))
	return f == k
}
