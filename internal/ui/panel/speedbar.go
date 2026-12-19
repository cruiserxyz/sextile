package panel

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"

	"github.com/cruiserxyz/sextile/internal/ui/term"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// Velocity-bar rendering ported from legacy gui/views/velocity_bar.go. The bar
// visualises a body's speed as a fraction of its own average daily motion (the
// astrolog -v0 ratio): 1.0 = average, <0.05 ≈ stationary, capped at 2.5. The
// sign of the speed encodes direction (negative = retrograde). Angles get no bar.
const (
	barCells            = 3
	barSubLevels        = 8
	barRatioCap         = 2.5
	stationaryThreshold = 0.05
)

// barRamp is the 9-level partial-block ramp (index 0..8 = empty..full).
var barRamp = [9]string{" ", "▏", "▎", "▍", "▌", "▋", "▊", "▉", "█"}

// VelocityBar is a speed's 3-cell magnitude bar, tinted with the direction
// gradient when useColor.
func VelocityBar(speed float64, useColor bool) string {
	retro := math.Signbit(speed) // Astrolog's R, including -0.000 (C12)
	ratio := math.Abs(speed)

	t := (ratio - stationaryThreshold) / (barRatioCap - stationaryThreshold)
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	// sqrt scaling expands low speeds; legacy drives BOTH the fill AND the
	// gradient index off `normalized` (not raw t), which reaches the more
	// saturated gradient stops — matching legacy's colour intensity.
	normalized := math.Sqrt(t)
	fillUnits := 1 + int(math.Round(normalized*float64(barCells*barSubLevels-1)))

	bar := RenderBarCells(fillUnits)
	if useColor {
		bar = lipgloss.NewStyle().Foreground(BarColor(retro, normalized)).Render(bar)
	}
	return bar
}

// RenderBarCells fills barCells cells (barSubLevels sublevels each) up to
// fillUnits, picking the partial-block glyph for each cell's remaining level.
func RenderBarCells(fillUnits int) string {
	out := make([]rune, 0, barCells)
	for c := 0; c < barCells; c++ {
		level := fillUnits - c*barSubLevels
		if level < 0 {
			level = 0
		}
		if level > barSubLevels {
			level = barSubLevels
		}
		out = append(out, []rune(barRamp[level])[0])
	}
	return string(out)
}

// BarColor picks the gradient stop for the already-sqrt-normalised magnitude
// (0..1), matching legacy pickColor(normalized, gradient).
func BarColor(retro bool, normalized float64) lipgloss.Color {
	grad := term.SpeedDirectGradient
	if retro {
		grad = term.SpeedRetroGradient
	}
	idx := int(normalized * float64(len(grad)-1))
	if idx < 0 {
		idx = 0
	}
	if idx > len(grad)-1 {
		idx = len(grad) - 1
	}
	return term.SpeedGradientColour(grad[idx])
}

// StationMarkCells is a station mark's three cells in place of the bar: "S/R"
// or "S/D", red like the retrograde gradient and deepest at a speed of exactly
// zero (stop round((1 - speed/0.05) * 6), clamped to the gradient's seven
// stops), or the faint question mark of a failed search. With colours off it is
// plain text (the specification C8).
func StationMarkCells(mark Station, speed float64, useColor bool) string {
	text := mark.String()
	if mark == StationUnknown {
		return faintCells(text, useColor)
	}
	if !useColor {
		return text
	}
	idx := int(math.Round((1 - speed/stationaryThreshold) * float64(len(term.SpeedRetroGradient)-1)))
	idx = max(0, min(idx, len(term.SpeedRetroGradient)-1))
	return lipgloss.NewStyle().Foreground(term.SpeedGradientColour(term.SpeedRetroGradient[idx])).Render(text)
}

// The Moon's lane values (HouseOverlay.MoonLane).
const (
	MoonLaneVoid    = "v/c"
	MoonLaneNone    = ""
	MoonLanePending = "·"
	MoonLaneFailed  = "?"
)

// moonLaneCells is the Moon's three cells in place of the bar: the void mark
// plain, nothing, or a faint dot or question mark. Colours off: the same text.
func moonLaneCells(word string, useColor bool) string {
	return faintCells(word, useColor && (word == MoonLanePending || word == MoonLaneFailed))
}

// faintCells is word in the lane's three cells, faint when faint is set.
func faintCells(word string, faint bool) string {
	cells := word + strings.Repeat(" ", max(0, 3-utf8.RuneCountInString(word)))
	if faint {
		return term.SGRFaint + cells + term.SGRReset
	}
	return cells
}

// SpeedFigure is a speed as Astrolog's listing prints it: the sign and the
// first five characters of its size, "-0.026" or "+13.18", six in all.
func SpeedFigure(speed float64) string {
	sign := "+"
	if math.Signbit(speed) {
		sign = "-"
	}
	return sign + fmt.Sprintf("%.7f", math.Abs(speed))[:5]
}

// speedField is one Bodies row's ℞ cell and its speed lane: the bar, or
// Astrolog's figure under --accessible; else the Moon's lane word or the
// station mark in their place, the ℞ cell then blank. An entered station row's
// word (ov.Forced) outranks the rule's mark and is drawn at the deepest red. An
// angle has neither: its -v0 ratio means nothing.
func speedField(p aspect.Position, ov HouseOverlay, cfg term.Style) (rx, lane string) {
	const blank = "   "
	if IsAngle(p.Object) {
		return " ", blank
	}
	rx = " "
	if math.Signbit(p.Speed) {
		rx = "℞"
	}
	if ov.NoSpeedLane { // the ℞ cell is Astrolog's own R; only the lane goes blank
		return rx, blank
	}
	if word, ok := ov.MoonLane[p.Object.Number]; ok {
		return " ", moonLaneCells(word, cfg.UseColor())
	}
	if word := ov.Forced[p.Object.Number]; word != StationNone {
		return " ", StationMarkCells(word, 0, cfg.UseColor())
	}
	if mark := ov.Stations[p.Object.Number]; mark != StationNone {
		return " ", StationMarkCells(mark, p.Speed, cfg.UseColor())
	}
	if cfg.UseASCII() {
		return rx, SpeedFigure(p.Speed)
	}
	return rx, VelocityBar(p.Speed, cfg.UseColor())
}
