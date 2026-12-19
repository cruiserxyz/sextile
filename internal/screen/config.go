package screen

import (
	"github.com/charmbracelet/lipgloss"

	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// ColorMode is the resolved colour policy for a run. The zero value
// (ColorAuto) preserves the historical behaviour: colour follows Accessible,
// so an accessible run is colourless and a normal run is coloured.
type ColorMode int

const (
	// ColorAuto emits colour unless Accessible is set. Default.
	ColorAuto ColorMode = iota
	// ColorAlways forces explicit colour even in accessible (ASCII) mode.
	ColorAlways
	// ColorNever suppresses all explicit colour, independent of glyph mode.
	ColorNever
)

// Config holds cross-cutting presentation concerns that affect every render.
// Constructed at program start (from CLI flags and environment) and carried
// by the screen. Never mutated, with one exception: the two display colours
// are filled once from the settings file when it is read at start.
type Config struct {
	// Accessible substitutes ASCII glyphs for Unicode box-drawing chars.
	// Triggered by `--accessible`. Colour is a separate axis (Color) so a
	// run can be ASCII-with-colour or Unicode-without-colour.
	Accessible bool

	// Color is the resolved colour policy. Constructed at startup from the
	// `--color` flag, the SEXTILE_COLOR / NO_COLOR environment variables.
	Color ColorMode

	// FocusColourName and CursorRowColour override the two colours the operator
	// may change ([colours] focus and cursor_row of the settings file): a
	// 256-colour number or #rrggbb, already validated. Empty means the
	// theme's default (the specification C8, C9).
	FocusColourName     string
	CursorRowColourName string

	// Session is the session this window runs, opened by main before the
	// program starts: its lock held, its index read whole. Nil runs no session:
	// nothing is restored and nothing is written.
	Session *store.SessionHandle

	// Version is Sextile's own version, as `sextile --version` prints it. The
	// Status panel's Details names it.
	Version string

	// Copyright is the copyright line of the LICENSE file, as the program is
	// started with it; the Credits tab shows it. Empty shows no line.
	Copyright string

	// Launch is what the launcher says about how it started this copy: the
	// value of SEXTILE_LAUNCH, `docker <image>` or `no-docker <describe>`.
	// The Log's first line names it. Any other shape, and empty, says nothing.
	Launch string
}

// UseColor reports whether explicit colours should be emitted for this render.
// ColorAuto defers to Accessible so existing callers (and golden fixtures that
// build Config{Accessible: ...} directly) keep their current behaviour.
func (c Config) UseColor() bool {
	switch c.Color {
	case ColorAlways:
		return true
	case ColorNever:
		return false
	default: // ColorAuto
		return !c.Accessible
	}
}

// UseASCII reports whether ASCII glyphs should replace Unicode box-drawing.
func (c Config) UseASCII() bool {
	return c.Accessible
}

// FocusColour is the focus colour this run draws: the operator's
// [colours] focus, or the default.
func (c Config) FocusColour() lipgloss.Color {
	if c.FocusColourName != "" {
		return lipgloss.Color(c.FocusColourName)
	}
	return term.DefaultFocusColour
}

// CursorRowColour is the cursor-row background this run draws: the
// operator's [colours] cursor_row, or the default.
func (c Config) CursorRowColour() lipgloss.Color {
	if c.CursorRowColourName != "" {
		return lipgloss.Color(c.CursorRowColourName)
	}
	return term.DefaultCursorRowColour
}
