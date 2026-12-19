package question

import (
	"testing"

	"github.com/cruiserxyz/sextile/internal/recipe"
)

// An offset's tag is the offset as cast, signed and unrounded: two offsets
// never share a tag, and a named ayanamsa keeps its two letters.
func TestAnOffsetsTagIsTheOffsetAsCast(t *testing.T) {
	for _, c := range []struct {
		z    recipe.Zodiac
		want string
	}{
		{recipe.SiderealAt(2.5), "+2.5"},
		{recipe.SiderealAt(2.50004), "+2.50004"},
		{recipe.SiderealAt(-1.25), "-1.25"},
		{recipe.SiderealAt(0.883208), "La"},
		{recipe.Tropical, "Tr"},
	} {
		if got := ZodiacCode(c.z); got != c.want {
			t.Errorf("ZodiacCode(%v) = %q, want %q", c.z, got, c.want)
		}
	}
}
