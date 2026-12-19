package screen

import "testing"

// What the colour rule calls a colour: a foreground or background escape in
// any form the styles write, never bold, faint, reverse or a reset.
func TestTheColourRuleReadsColourCodes(t *testing.T) {
	for s, want := range map[string]bool{
		"\x1b[31mx":            true,
		"\x1b[1;32mx":          true,
		"\x1b[38;5;12mx":       true,
		"\x1b[48;2;10;20;30mx": true,
		"\x1b[97mx":            true,
		"\x1b[1mx":             false,
		"\x1b[2mx":             false,
		"\x1b[1;7mx\x1b[0m":    false,
		"\x1b[mx":              false,
		"31m":                  false,
	} {
		if got := colourCode.MatchString(s); got != want {
			t.Errorf("%q: a colour %v, want %v", s, got, want)
		}
	}
}
