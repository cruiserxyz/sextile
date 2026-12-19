package recipe

import (
	"math"
	"strconv"
	"strings"
)

// Zodiac is the zodiac a chart is cast in: tropical, one of Astrolog's ten
// named ayanamsas (the specification C2), or sidereal at an offset from
// Fagan-Bradley that no ayanamsa has, as a chart file may set (`=s 2.5`).
// It is one comparable value: two charts in the same zodiac compare equal,
// because an offset that is a named ayanamsa's is that ayanamsa (SiderealAt).
// The zero value is Tropical. Nothing persists it: a record stores RecordName,
// and only the named forms have one.
type Zodiac struct {
	id     zodiacID
	offset float64 // degrees from Fagan-Bradley: the offset form's only
}

type zodiacID int8

// atOffset is the id of the offset form; the named ones are 0..ZodiacCount-1.
const atOffset zodiacID = -1

// The order is C2's: Tropical, then the ten ayanamsas as Astrolog 8.00 lists
// them.
var (
	Tropical       = Zodiac{id: 0}
	FaganBradley   = Zodiac{id: 1}
	Lahiri         = Zodiac{id: 2}
	Deluce         = Zodiac{id: 3}
	Raman          = Zodiac{id: 4}
	UshaShasi      = Zodiac{id: 5}
	Krishnamurti   = Zodiac{id: 6}
	DjwhalKhul     = Zodiac{id: 7}
	Yukteshwar     = Zodiac{id: 8}
	JNBhasin       = Zodiac{id: 9}
	GalacticCenter = Zodiac{id: 10}
)

// ZodiacCount is the number of named zodiacs, Tropical included.
const ZodiacCount = 11

// Sidereal is Fagan-Bradley, Astrolog's own default ayanamsa and the zero point
// every other offset is measured from. It keeps the name callers had before the
// ten were offered.
var Sidereal = FaganBradley

// NamedZodiacs is the eleven named zodiacs in C2's order: every one a chooser
// offers and a record can store.
func NamedZodiacs() []Zodiac {
	out := make([]Zodiac, ZodiacCount)
	for i := range out {
		out[i] = Zodiac{id: zodiacID(i)}
	}
	return out
}

// ayanamsaOffsets is the ONE table of Astrolog 8.00's ten named ayanamsas:
// each one's offset, in degrees, from Fagan-Bradley, the zero point `=s 0`
// selects (the specification C2), in id order from Fagan-Bradley. It is a copy
// of an Astrolog fact, and TestAyanamsaTableMatchesAstrolog (internal/astrolog)
// is what keeps it Astrolog's: it casts one chart under `=s <name>` and under
// `=s <offset>` to the millisecond of arc and requires them equal.
//
// Six decimals are what Astrolog's table carries and what reproduces its
// named casts to the millisecond of arc over the forty dates the offsets were
// measured on.
var ayanamsaOffsets = [ZodiacCount - 1]float64{
	0,         // Fagan-Bradley
	0.883208,  // Lahiri
	-3.075453, // Deluce
	2.329509,  // Raman
	4.682759,  // Usha-Shasi
	0.98006,   // Krishnamurti
	-3.619379, // Djwhal Khul
	2.261497,  // Yukteshwar
	1.978163,  // J.N. Bhasin
	-2.105736, // Galactic Center
}

// SiderealAt is the sidereal zodiac at off degrees from Fagan-Bradley: the
// named ayanamsa with exactly that offset, else the offset form: a nearer
// offset is cast as written, so it is its own zodiac.
func SiderealAt(off float64) Zodiac {
	for i, o := range ayanamsaOffsets {
		if o == off {
			return Zodiac{id: zodiacID(i + 1)}
		}
	}
	return Zodiac{id: atOffset, offset: off}
}

func (z Zodiac) valid() bool {
	if z.id == atOffset {
		// Astrolog takes an offset within a circle either way.
		return math.Abs(z.offset) <= 360
	}
	return z.id >= 0 && int(z.id) < ZodiacCount && z.offset == 0
}

// Valid reports whether z is a zodiac: one of the eleven or an offset.
func (z Zodiac) Valid() bool { return z.valid() }

// Named reports whether z is one of the eleven named zodiacs.
func (z Zodiac) Named() bool { return z.valid() && z.id != atOffset }

// Index is z's place among NamedZodiacs; ok is false for the offset form.
func (z Zodiac) Index() (int, bool) {
	if !z.Named() {
		return 0, false
	}
	return int(z.id), true
}

// IsSidereal reports whether z is sidereal: an ayanamsa or an offset.
func (z Zodiac) IsSidereal() bool { return z.valid() && z.id != 0 }

// Offset is a sidereal zodiac's offset from Fagan-Bradley, in degrees; ok is
// false for Tropical and for a value that is no zodiac.
func (z Zodiac) Offset() (float64, bool) {
	switch {
	case !z.valid() || z.id == 0:
		return 0, false
	case z.id == atOffset:
		return z.offset, true
	}
	return ayanamsaOffsets[z.id-1], true
}

// zodiacNames are Astrolog's own spellings, in the order of the ids
// (verified against `=s <name>` by the live test in internal/astrolog).
var zodiacNames = [ZodiacCount]string{
	"Tropical", "Fagan-Bradley", "Lahiri", "Deluce", "Raman", "Usha-Shasi",
	"Krishnamurti", "Djwhal Khul", "Yukteshwar", "J.N. Bhasin", "Galactic Center",
}

// Name is the zodiac's display name: "Tropical", the ayanamsa's name, or for
// an offset "Sidereal, Fagan-Bradley + 2.5°".
func (z Zodiac) Name() string {
	switch {
	case !z.valid():
		return ""
	case z.id == atOffset:
		return "Sidereal, " + OffsetFromFaganBradley(z.offset)
	}
	return zodiacNames[z.id]
}

// OffsetFromFaganBradley says an offset the way the screen does: "Fagan-Bradley
// + 2.5°", "Fagan-Bradley − 3.075453°".
func OffsetFromFaganBradley(off float64) string {
	if off < 0 {
		return "Fagan-Bradley − " + offsetDegrees(-off) + "°"
	}
	return "Fagan-Bradley + " + offsetDegrees(off) + "°"
}

func offsetDegrees(off float64) string {
	return strings.TrimSuffix(strconv.FormatFloat(off, 'f', -1, 64), ".0")
}

// RecordName is the form a session record and the preferences carry
// (the specification C6): "tropical" or "sidereal <name>". The offset form has
// none: it comes from a chart's file, and is read from it again.
func (z Zodiac) RecordName() string {
	switch {
	case z == Tropical:
		return "tropical"
	case z.Named():
		return "sidereal " + zodiacNames[z.id]
	}
	return ""
}

// String is the zodiac's name, for messages.
func (z Zodiac) String() string {
	if n := z.Name(); n != "" {
		return n
	}
	return "an unknown zodiac"
}

// ParseZodiacRecord reads RecordName's form back, exactly: the name's case and
// spelling are C2's, and anything else is not a zodiac.
func ParseZodiacRecord(v string) (Zodiac, bool) {
	for _, z := range NamedZodiacs() {
		if z.RecordName() == v {
			return z, true
		}
	}
	return Zodiac{}, false
}
