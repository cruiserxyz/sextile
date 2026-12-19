package moment

import (
	"fmt"
	"strings"
	"time"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
)

// reason is why the parts are no moment: what was typed, and the fact about
// it. The popup's title is the subject. open says a digit of the object is
// still to type, so it is not wrong yet.
type reason struct {
	object, fact string
	open         bool
}

// typedOf is the reason about object, parts as drawn.
func typedOf(object, fact string) reason {
	return reason{object: object, fact: fact, open: strings.Contains(object, "_")}
}

// dateOf, timeOf and wholeOf are the parts as a reason names them.
func dateOf(v parts) string  { return v.shown(year) + "-" + v.shown(month) + "-" + v.shown(day) }
func timeOf(v parts) string  { return v.shown(hour) + ":" + v.shown(minute) }
func wholeOf(v parts) string { return dateOf(v) + " " + timeOf(v) }

// emptyPart is the reason while part p holds no digit.
func emptyPart(v parts, p part) reason {
	object := dateOf(v)
	if p >= hour {
		object = timeOf(v)
	}
	return typedOf(object, "The "+names[p]+" is empty")
}

// cameTwice says the place's clock showed the time twice.
func cameTwice(v parts) reason {
	return typedOf(timeOf(v), "This time came twice; this is the first")
}

// reasonOf words the fault of m, read from v at place.
func reasonOf(v parts, m question.WallMoment, place location.PlaceInfo) reason {
	d := v.fields()
	switch m.Fault {
	case question.MomentNoYear:
		return typedOf(dateOf(v), "The year has four digits")
	case question.MomentNoMonth:
		return typedOf(dateOf(v), "The months are 01 to 12")
	case question.MomentNoDay:
		return typedOf(dateOf(v), fmt.Sprintf("%s %d has %d days", time.Month(d.Month), d.Year, m.Days))
	case question.MomentNoHour:
		return typedOf(timeOf(v), "The hours are 00 to 23")
	case question.MomentNoMinute:
		return typedOf(timeOf(v), "The minutes are 00 to 59")
	case question.MomentReformed:
		return typedOf(dateOf(v), "In 1582, 4 October was followed by 15 October")
	case question.MomentNoZone:
		return reason{object: place.TZ, fact: "Sextile does not know this time zone"}
	case question.MomentSkipped:
		return skipped(v, m)
	case question.MomentTooEarly:
		return typedOf(dateOf(v), strings.ToUpper(question.EarliestMoment[:1])+question.EarliestMoment[1:])
	}
	return typedOf(wholeOf(v), "Sextile cannot go to this one minute")
}

// skipped names the two sides of the jump the place's clock made.
func skipped(v parts, m question.WallMoment) reason {
	b, a := m.Before, m.After
	seconds := b.Second != 59 || a.Second != 0
	days := b.Year != a.Year || b.Month != a.Month || b.Day != a.Day
	spell := func(c question.WallClock) string {
		s := fmt.Sprintf("%02d:%02d", c.Hour, c.Minute)
		if seconds {
			s += fmt.Sprintf(":%02d", c.Second)
		}
		if days {
			p := partsOf(c.Fields)
			s = dateOf(p) + " " + s
		}
		return s
	}
	return typedOf(wholeOf(v), "The clock went from "+spell(b)+" to "+spell(a))
}
