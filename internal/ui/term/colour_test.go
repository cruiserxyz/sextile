package term

import "testing"

// Astrolog's bright colours are bold with one of the eight; a row's colour must
// not carry the bold, which says where the cursor is.
func TestColourOnlyTakesTheBoldOutOfABrightColour(t *testing.T) {
	for in, want := range map[string]string{
		"\x1b[1;34m":   "\x1b[94m",
		"\x1b[1;30m":   "\x1b[90m",
		"\x1b[1;37m":   "\x1b[97m",
		"\x1b[34m":     "\x1b[34m",
		"\x1b[1;38m":   "\x1b[1;38m",
		"\x1b[1;5;34m": "\x1b[1;5;34m",
		"34":           "34",
		"":             "",
	} {
		if got := ColourOnly(in); got != want {
			t.Errorf("ColourOnly(%q) = %q, want %q", in, got, want)
		}
	}
}
