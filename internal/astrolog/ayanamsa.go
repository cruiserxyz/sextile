package astrolog

import (
	"strconv"

	"github.com/cruiserxyz/sextile/internal/recipe"
)

// AyanamsaOffset is a sidereal zodiac's offset from Fagan-Bradley, in
// degrees (recipe.Zodiac.Offset, whose table TestAyanamsaTableMatchesAstrolog
// holds to Astrolog's); ok is false for Tropical and for a value that is no
// zodiac.
// derivation: zodiac.ayanamsa
func AyanamsaOffset(z recipe.Zodiac) (float64, bool) { return z.Offset() }

// OffsetArg spells an offset the way `=s` is given it: the shortest decimal
// that reads back to the same number, so "0.883208" and "-3.075453", never an
// exponent and never a padded zero. It is the only spelling of an offset on an
// argv or in a staged chart file.
func OffsetArg(off float64) string { return strconv.FormatFloat(off, 'f', -1, 64) }

// zodiacPin is the zodiac switch of the frame band and of a staged chart file:
// `_s` for tropical, `=s <offset>` for a sidereal zodiac. It is numeric, never
// the ayanamsa's name (a name would leave the table, and a typo, to Astrolog),
// and never a bare `-s`, which toggles against whatever the host left. A value
// that is no zodiac has no pin.
// ZodiacSwitches is the switches a call casts in zodiac z, as Compile writes
// them: what the judge's provenance check looks for in a drawn value's
// command.
func ZodiacSwitches(z recipe.Zodiac) ([]string, bool) { return zodiacPin(z) }

func zodiacPin(z recipe.Zodiac) ([]string, bool) {
	if z == recipe.Tropical {
		return []string{"_s"}, true
	}
	off, ok := AyanamsaOffset(z)
	if !ok {
		return nil, false
	}
	return []string{"=s", OffsetArg(off)}, true
}
