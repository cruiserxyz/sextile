package state

import "time"

// Instant is a moment in a form that can be compared and holds every year
// Astrolog casts; the zero Instant is no moment. Nanoseconds in one number
// hold 1677 to 2262 only.
type Instant struct {
	set  bool
	sec  int64
	nsec int
}

// InstantOf is the instant t.
func InstantOf(t time.Time) Instant { return Instant{set: true, sec: t.Unix(), nsec: t.Nanosecond()} }

// IsSet says there is a moment.
func (i Instant) IsSet() bool { return i.set }

// Time is the instant in UTC; the zero time when there is none.
func (i Instant) Time() time.Time {
	if !i.set {
		return time.Time{}
	}
	return time.Unix(i.sec, int64(i.nsec)).UTC()
}
