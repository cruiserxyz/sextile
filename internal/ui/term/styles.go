package term

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Styles built from the theme's roles (theme.go).
var (
	KeyBarStyle = lipgloss.NewStyle().
		Foreground(mutedColour)
)

// KeyStyle is the one style of a key.
var KeyStyle = lipgloss.NewStyle().Foreground(KeyColour)

// KeyText is a key as the screen draws it: in KeyStyle with colours on, as it
// is with colours off. Every key on screen goes through it (the rule is held
// by TestEveryKeyOnScreenIsDrawnInTheKeyStyle).
func KeyText(key string, cfg Style) string {
	if !cfg.UseColor() {
		return key
	}
	return KeyStyle.Render(key)
}

// MenuKeyText is a key of the comma menu: bold in both looks, and with
// colours on in MenuColour, the menu's own neon, instead of KeyColour.
func MenuKeyText(key string, cfg Style) string {
	if !cfg.UseColor() {
		return lipgloss.NewStyle().Bold(true).Render(key)
	}
	return lipgloss.NewStyle().Foreground(MenuColour).Bold(true).Render(key)
}

// KeyTextIn is KeyText inside a styled run: restore is the SGR that run was in
// (a button's reverse video, the footer's blue), written again after the key's
// own reset so the rest of the run keeps its look.
func KeyTextIn(key string, cfg Style, restore string) string {
	if !cfg.UseColor() {
		return key
	}
	return KeyStyle.Render(key) + restore
}

// SGROf is the sequence that starts st, for KeyTextIn's restore.
func SGROf(st lipgloss.Style) string {
	const probe = "\x00"
	start, _, _ := strings.Cut(st.Render(probe), probe)
	return start
}

// ChartDropStyle greys the chart picker's unreadable-file rows: dimmer than a
// chart row because they cannot be picked, but present because a client file
// that failed to parse is exactly what the astrologer needs to know about.
var ChartDropStyle = lipgloss.NewStyle().Foreground(mutedColour)

// TemplateAsideStyle dims a body template line's aside — the criterion of a
// verdict or a qualifier — in the key bar's grey, the tab body's only second
// intensity (the specification R8).
var TemplateAsideStyle = lipgloss.NewStyle().Foreground(mutedColour)
