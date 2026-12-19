package term

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// Every symbol's plain form is ASCII and as wide as the symbol, so the last
// step moves no cell; a typed name's letters stay.
func TestAPlainFormIsASCIIAndAsWide(t *testing.T) {
	for i := 0; i < len(plainPairs); i += 2 {
		from, to := plainPairs[i], plainPairs[i+1]
		if ansi.StringWidth(from) != ansi.StringWidth(to) {
			t.Errorf("%q is %d cells, its plain form %q %d", from, ansi.StringWidth(from), to, ansi.StringWidth(to))
		}
		for _, r := range to {
			if r >= 0x80 {
				t.Errorf("the plain form of %q is %q, not ASCII", from, to)
			}
		}
	}
	if got := Plain("╭─▸ Şanlıurfa 5°00'"); got != "+-> Şanlıurfa 5:00'" {
		t.Errorf("got %q", got)
	}
}
