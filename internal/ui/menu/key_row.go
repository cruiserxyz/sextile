package menu

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// KeyRow is the left cell of a row whose first column is right-aligned in the
// key colour: a key and what it does (Keybindings), a setting's name and its
// value (Settings, decision 0083). keyW is the column's width; on the cursor
// row the key takes the bright form that reads on the band. With plain set,
// or colours off, the key is drawn as it is.
func KeyRow(key, text string, keyW int, cursor, plain bool, cfg term.Style) string {
	pad := strings.Repeat(" ", max(keyW-ansi.StringWidth(key), 0))
	switch {
	case plain || !cfg.UseColor():
	case cursor:
		key = lipgloss.NewStyle().Foreground(term.KeyOnBandColour).Render(key)
	default:
		key = term.KeyText(key, cfg)
	}
	return " " + pad + key + " " + text
}

// KeyHeading is a group's heading over KeyRow rows: its words in the column
// where the rows' text starts, bold, in the green of the frame.
func KeyHeading(text string, keyW int, cfg term.Style, width int) string {
	lead := strings.Repeat(" ", keyW+2)
	if !cfg.UseColor() {
		return Heading(lead+text, width, cfg)
	}
	words := lipgloss.NewStyle().Foreground(cfg.FocusColour()).Bold(true).Render(text)
	return term.FitLine(lead+words, width, cfg)
}

// GroupRule is the rule that leads a group's heading.
const GroupRule = "─── "
