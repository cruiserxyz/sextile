package moment

import (
	"fmt"
	"strings"

	"github.com/cruiserxyz/sextile/internal/astrolog"
)

// part is one part of the date and time, in the order they are typed.
type part int

const (
	year part = iota
	month
	day
	hour
	minute
	lastPart = minute
)

// names are the parts as a refusal says them.
var names = [...]string{"year", "month", "day", "hour", "minute"}

// width is how many digits p holds.
func (p part) width() int {
	if p == year {
		return 4
	}
	return 2
}

// parts are the date and time as typed: each part its digits, the year its
// minus too; "" for an empty part. The separators are drawn, never held.
type parts [5]string

// partsOf are the parts of f, every one full.
func partsOf(f astrolog.Fields) parts {
	return parts{spell(year, f.Year), spell(month, f.Month), spell(day, f.Day), spell(hour, f.Hour), spell(minute, f.Minute)}
}

// spell is n as part p shows it: leading zeros, and a minus before them.
func spell(p part, n int) string {
	sign := ""
	if n < 0 {
		sign, n = "-", -n
	}
	return fmt.Sprintf("%s%0*d", sign, p.width(), n)
}

// digits are p's digits without its sign.
func (v parts) digits(p part) string { return strings.TrimPrefix(v[p], "-") }

// number is p's number; ok is false while no digit stands in it.
func (v parts) number(p part) (n int, ok bool) {
	d := v.digits(p)
	for _, r := range d {
		n = n*10 + int(r-'0')
	}
	if strings.HasPrefix(v[p], "-") {
		n = -n
	}
	return n, d != ""
}

// empty is the first part with no digit.
func (v parts) empty() (part, bool) {
	for p := year; p <= lastPart; p++ {
		if _, ok := v.number(p); !ok {
			return p, true
		}
	}
	return 0, false
}

// fields are the parts' numbers, 0 for an empty part.
func (v parts) fields() astrolog.Fields {
	var n [5]int
	for p := range v {
		n[p], _ = v.number(part(p))
	}
	return astrolog.Fields{Year: n[year], Month: n[month], Day: n[day], Hour: n[hour], Minute: n[minute]}
}

// shown is p as drawn: its digits, `_` for each one still to type.
func (v parts) shown(p part) string {
	return v[p] + strings.Repeat("_", max(0, p.width()-len(v.digits(p))))
}

// field is the date and time being typed: the parts, the one under the cursor,
// and whether a key has changed it since the cursor came. Until one has, the
// first digit replaces the part.
type field struct {
	parts  parts
	at     part
	opened bool
}

// to puts the cursor on p, the part it leaves spelled out (`3` is `03`).
func (f field) to(p part) field {
	if n, ok := f.parts.number(f.at); ok {
		f.parts[f.at] = spell(f.at, n)
	}
	f.at, f.opened = min(max(p, year), lastPart), false
	return f
}

// typed is f after the character r: a digit adds to the part and a full part
// passes the cursor on; the last part, once full, takes no more. A minus typed
// first in the year is its sign. A separator goes to the next part once a
// digit was typed here, so a date typed or pasted as written fills every part.
func (f field) typed(r rune) field {
	switch {
	case r >= '0' && r <= '9':
		if !f.opened {
			f.parts[f.at], f.opened = "", true
		}
		if len(f.parts.digits(f.at)) >= f.at.width() {
			return f
		}
		f.parts[f.at] += string(r)
		if len(f.parts.digits(f.at)) == f.at.width() && f.at != lastPart {
			return f.to(f.at + 1)
		}
	case r == '-' && f.at == year && (!f.opened || f.parts[year] == ""):
		f.parts[year], f.opened = "-", true
	case r == '-' || r == ':' || r == ' ':
		if _, ok := f.parts.number(f.at); ok && f.opened && f.at != lastPart {
			return f.to(f.at + 1)
		}
	}
	return f
}

// erased is Backspace: it empties the part, and from an empty one goes back.
func (f field) erased() field {
	if f.parts[f.at] == "" {
		return f.to(f.at - 1)
	}
	f.parts[f.at], f.opened = "", true
	return f
}

// changed is the part under the cursor moved by one, held within its range; an
// empty part takes the value it had in was.
func (f field) changed(by int, was parts) field {
	n, ok := f.parts.number(f.at)
	if !ok {
		n, _ = was.number(f.at)
		by = 0
	}
	low, high := 0, 59
	switch f.at {
	case year:
		low, high = -4712, 9999
	case month:
		low, high = 1, 12
	case day:
		low, high = 1, 31
		d := f.parts.fields()
		if _, ok := f.parts.number(year); ok && d.Month >= 1 && d.Month <= 12 {
			high = astrolog.AstrologCalendar{}.DaysInMonth(d.Year, d.Month)
		}
	case hour:
		high = 23
	}
	f.parts[f.at] = spell(f.at, min(max(n+by, low), high))
	f.opened = false
	return f
}
