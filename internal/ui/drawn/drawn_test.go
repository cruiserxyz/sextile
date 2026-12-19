package drawn

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/ui/term"
)

type colours struct{ term.Style }

func (colours) UseColor() bool { return true }
func (colours) UseASCII() bool { return false }

// Every constructor declares what it draws: each mark's text stands at its
// line and cell of the body it came with.
func TestAMarkStandsInItsBody(t *testing.T) {
	for name, b := range map[string]Body{
		"waits":   Waits(Waiting, colours{}),
		"reason":  Says(Reason, "No city is chosen.\n  Choose one in Settings.", colours{}),
		"old":     IsOld("\n  \x1b[33mSun\x1b[0m  1Ari00\nMoon", colours{}),
		"old, no": IsOld("", colours{}),
	} {
		if len(b.Marks) == 0 {
			t.Errorf("%s declares nothing", name)
		}
		lines := strings.Split(ansi.Strip(b.Text), "\n")
		for _, m := range b.Marks {
			if got := ansi.Cut(lines[m.Line], m.Col, m.Col+ansi.StringWidth(m.Text)); got != m.Text {
				t.Errorf("%s: %q at line %d cell %d, declared %q", name, got, m.Line, m.Col, m.Text)
			}
		}
	}
}
