package keys

import (
	"testing"

	"github.com/charmbracelet/lipgloss"

	"github.com/cruiserxyz/sextile/internal/ui/term"
)

type fitStyle struct{}

func (fitStyle) UseColor() bool                  { return false }
func (fitStyle) UseASCII() bool                  { return false }
func (fitStyle) FocusColour() lipgloss.Color     { return term.DefaultFocusColour }
func (fitStyle) CursorRowColour() lipgloss.Color { return term.DefaultCursorRowColour }

// When even the pinned entries do not fit, they give way whole from the
// start, and the last one stays: with the `…` while it fits beside it, alone
// when only it fits. A kept entry never takes a pinned entry's place.
func TestTheLastPinnedEntryStaysWhenThePinnedOnesDoNotFit(t *testing.T) {
	entries := []BindingEntry{
		{Word: "Details", Bar: true},
		{Word: "Moon phase", Bar: true, Kept: true},
		{Word: "Commands", Bar: true, Pinned: true},
		{Word: "Keybindings", Bar: true, Pinned: true},
		{Word: "Quit", Bar: true, Pinned: true},
		{Word: "Settings", Bar: true, Pinned: true},
	}
	spell := func(e BindingEntry) string { return e.Word }
	var cfg term.Style = fitStyle{}
	for _, c := range []struct {
		width int
		want  string
	}{
		{57, "Moon phase | … | Commands | Keybindings | Quit | Settings"},
		{44, "… | Commands | Keybindings | Quit | Settings"},
		{33, "… | Keybindings | Quit | Settings"},
		{20, "… | Quit | Settings"},
		{14, "… | Settings"},
		{8, "Settings"},
	} {
		if got := fitLine(c.width, entries, cfg, spell, BarSep); got != c.want {
			t.Errorf("width %d: %q, want %q", c.width, got, c.want)
		}
	}
}
