package term

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Composite places fg on top of bg at position (x, y), measured in visible cells.
// The bg lines outside the Composite rectangle show through unchanged.
// ANSI-aware: styling state is closed at each Composite boundary so bg colours
// downstream of the cut are not clobbered.
func Composite(bg, fg string, x, y int) string {
	if fg == "" {
		return bg
	}

	bgLines := strings.Split(bg, "\n")
	fgLines := strings.Split(fg, "\n")

	fgWidth := 0
	for _, line := range fgLines {
		if w := ansi.StringWidth(line); w > fgWidth {
			fgWidth = w
		}
	}

	out := make([]string, len(bgLines))
	copy(out, bgLines)

	for i, fgLine := range fgLines {
		row := y + i
		if row < 0 || row >= len(bgLines) {
			continue
		}
		bgLine := bgLines[row]

		left := BlankGlyphAtEnd(ansi.Truncate(bgLine, x, ""))
		right := ansi.TruncateLeft(bgLine, x+fgWidth, "")

		// Pad fg line out to fgWidth so short lines don't let bg bleed through.
		if w := ansi.StringWidth(fgLine); w < fgWidth {
			fgLine += strings.Repeat(" ", fgWidth-w)
		}

		// Reset SGR at the boundary so bg cells downstream recover their colour.
		// Skip the reset when neither fg nor the underlying bg line carries
		// ANSI state — the marker just clutters accessible-mode goldens.
		sep := SGRReset
		if !strings.ContainsRune(fgLine, EscapeByte) && !strings.ContainsRune(bgLine, EscapeByte) {
			sep = ""
		}
		out[row] = left + fgLine + sep + right
	}

	return strings.Join(out, "\n")
}

// Centered overlays fg at the centre of a bg of given width/height.
func Centered(bg, fg string, bgWidth, bgHeight int) string {
	x, y, _, _ := CenteredAt(fg, bgWidth, bgHeight)
	return Composite(bg, fg, x, y)
}

// CenteredAt is where Centered lays fg: its first cell and row, its width
// and height.
func CenteredAt(fg string, bgWidth, bgHeight int) (x, y, w, h int) {
	for _, line := range strings.Split(fg, "\n") {
		if lw := ansi.StringWidth(line); lw > w {
			w = lw
		}
		h++
	}
	return max((bgWidth-w)/2, 0), max((bgHeight-h)/2, 0), w, h
}
