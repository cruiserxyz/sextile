package choosers

import (
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// testStyle is a terminal style for the choosers' own tests: colours on or
// off, Unicode or ASCII.
type testStyle struct{ color, ascii bool }

func (s testStyle) UseColor() bool                { return s.color }
func (s testStyle) UseASCII() bool                { return s.ascii }
func (testStyle) FocusColour() lipgloss.Color     { return term.DefaultFocusColour }
func (testStyle) CursorRowColour() lipgloss.Color { return term.DefaultCursorRowColour }

var (
	plainCfg = testStyle{}
	asciiCfg = testStyle{ascii: true}
	colorCfg = testStyle{color: true}
)

// testChrome draws a box's top edge plainly, its title after the corner.
var testChrome = dialog.Chrome{
	TopEdge: func(width int, title string, _ lipgloss.Color, left, right, dash string) string {
		return left + dash + title + strings.Repeat(dash, max(width-3-len([]rune(title)), 0)) + right
	},
	Dim: func(s string) string { return s },
}

// renderBodyModal is the bodies chooser drawn as the screen draws it.
func renderBodyModal(st Body, cfg term.Style, w, h int) string {
	return bodiesPopup{Body: st}.Lend(door.Lent{Style: cfg, Chrome: testChrome}).Box(door.Facts{}, w, h)
}

var sgrSeq = regexp.MustCompile("\x1b\\[([0-9;]*)m")

func forceColor(t *testing.T) {
	t.Helper()
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(prev) })
}
