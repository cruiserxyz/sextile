package panel

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/astrologstyle"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/ui/term"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

const (
	AspectColWidth = 15
	// Columns abut directly: each entry is right-padded to aspectColWidth, so a
	// zero gutter still leaves the short entries' trailing pad as visual
	// separation while packing one more column into the same width.
	aspectGutter = 0
)

// renderAspectWaterfall is the chart's own aspects, power-sorted, in the
// waterfall grid; the entered row's cell, if the list holds it, bold and kept
// in view.
func renderAspectWaterfall(aspects []aspect.Aspect, styles astrologstyle.Aspects, signs map[string]string, innerWidth, innerHeight int, cfg term.Style, mark EnteredMark, listed *[]AspectCell) string {
	if len(aspects) == 0 {
		return ""
	}
	sorted := append([]aspect.Aspect(nil), aspects...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].Power > sorted[j].Power
	})
	cells, room := 1, 0
	for _, a := range sorted {
		cells = max(cells, sideCells(a.AObject, cfg), sideCells(a.BObject, cfg))
		room = max(room, orbRoom(a.BObject, a.Orb, cfg))
	}
	entries := make([]AspectCell, len(sorted))
	for i, a := range sorted {
		var style astrologstyle.AspectStyle
		if a.AObject != (aspect.Object{}) && a.BObject != (aspect.Object{}) {
			// A side the registry could not resolve (the zero Object) is not a
			// style key. Earth, object 0, is a resolved side with its own name.
			style = styles[astrologstyle.AspectIdentity{First: a.AObject, Second: a.BObject, Kind: a.Kind}]
		}
		e := AspectCell{Rank: i, First: a.AObject, Second: a.BObject, Kind: a.Kind, Lit: mark.ownCell(a)}
		if e.Lit {
			e.Text = BoldCell(formatAspectEntryCells(a, style, signs, cfg, cells, room, mark.Colour))
		} else {
			e.Text = formatAspectEntryCells(a, style, signs, cfg, cells, room, "")
		}
		entries[i] = e
	}
	return layoutWaterfallGrid(entries, entryWidth(cells, cfg)+room, innerWidth, innerHeight, listed)
}

// renderCrossAspectWaterfall is a pair's cross list in the waterfall grid.
// phase=true is a pair with Now (each cell ends A or S, Astrolog's verdict
// with the natal chart held still); phase=false is a pair of two open charts,
// whose Astrolog verdict is a synthetic one and is never displayed.
func renderCrossAspectWaterfall(aspects []question.OverlayAspect, styles astrologstyle.Aspects, signs map[string]string, innerWidth, innerHeight int, cfg term.Style, phase bool, mark EnteredMark, listed *[]AspectCell) string {
	if len(aspects) == 0 {
		return ""
	}
	sorted := append([]question.OverlayAspect(nil), aspects...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].Power > sorted[j].Power
	})
	cells, room := 1, 0
	for _, a := range sorted {
		cells = max(cells, sideCells(a.NatalObject, cfg), sideCells(a.TransitObject, cfg))
		room = max(room, orbRoom(a.NatalObject, a.Orb, cfg))
	}
	entries := make([]AspectCell, len(sorted))
	for i, a := range sorted {
		// Astrolog emits primary/natal first and secondary/transit second; the
		// style key keeps that order, the cell prints the transit side first.
		var style astrologstyle.AspectStyle
		if a.NatalObject != (aspect.Object{}) && a.TransitObject != (aspect.Object{}) {
			style = styles[astrologstyle.AspectIdentity{First: a.NatalObject, Second: a.TransitObject, Kind: a.Kind}]
		}
		e := AspectCell{Rank: i, First: a.TransitObject, Second: a.NatalObject, Kind: a.Kind, Lit: mark.crossCell(a)}
		if e.Lit {
			e.Text = BoldCell(formatCrossAspectEntryCells(a, style, signs, cfg, phase, cells, room, mark.Colour))
		} else {
			e.Text = formatCrossAspectEntryCells(a, style, signs, cfg, phase, cells, room, "")
		}
		entries[i] = e
	}
	return layoutWaterfallGrid(entries, entryWidth(cells, cfg)+room, innerWidth, innerHeight, listed)
}

// AspectCell is one cell of an Aspects list: the objects in the order the cell
// prints them, their aspect, whether it is the entered row's, its place in the
// list by power, from 0, and its text. A
// cell the grid drew has its line and cell in the body, and its text without
// colour or the padding after it.
type AspectCell struct {
	Line, Col     int
	First, Second aspect.Object
	Kind          aspect.AspectKind
	Lit           bool
	Rank          int
	Text          string
}

// layoutWaterfallGrid arranges pre-formatted, already-power-sorted entries into
// the column-major waterfall grid: cols = (innerWidth+gutter)/(colWidth+gutter)
// (min 1), filled column-major so the highest-power entries fill column 0
// top-down. On overflow the lowest-power entries fall off (the grid holds only
// cols×rows). Shared by the single-chart and cross-aspect renderers. Every
// cell drawn is added to listed, when it is asked.
func layoutWaterfallGrid(entries []AspectCell, colWidth, innerWidth, innerHeight int, listed *[]AspectCell) string {
	if len(entries) == 0 || innerWidth <= 0 || innerHeight <= 0 {
		return ""
	}
	cols := (innerWidth + aspectGutter) / (colWidth + aspectGutter)
	if cols < 1 {
		cols = 1
	}
	rows := innerHeight
	// The lit cell stays in view: when it would fall off the grid it takes the
	// last visible cell, the cells above it in their power order.
	keep := slices.IndexFunc(entries, func(e AspectCell) bool { return e.Lit })
	if capacity := cols * rows; keep >= capacity {
		kept := append([]AspectCell(nil), entries[:capacity-1]...)
		entries = append(kept, entries[keep])
	}
	gutter := strings.Repeat(" ", aspectGutter)
	blank := strings.Repeat(" ", colWidth)

	lines := make([]string, 0, rows)
	for r := 0; r < rows; r++ {
		cells := make([]string, 0, cols)
		for c := 0; c < cols; c++ {
			idx := c*rows + r // column-major: highest power fills column 0 first
			if idx < len(entries) {
				e := entries[idx]
				cells = append(cells, e.Text)
				if listed != nil {
					e.Line, e.Col, e.Text = r, c*(colWidth+aspectGutter), strings.TrimRight(ansi.Strip(e.Text), " ")
					*listed = append(*listed, e)
				}
			} else {
				cells = append(cells, blank)
			}
		}
		lines = append(lines, strings.TrimRight(strings.Join(cells, gutter), " "))
	}
	return strings.Join(lines, "\n")
}

// orbFigure is an orb as a cell ends with it: the whole degrees and minutes
// Astrolog printed, which orb holds as a fraction of a degree, then dir.
func orbFigure(orb aspect.Orb, dir string) string {
	minutes := int(math.Round(float64(orb) * 60))
	return fmt.Sprintf("(%d°%02d'%s)", minutes/60, minutes%60, dir)
}

// formatAspectEntryCells is the entry with each side's glyph in `cells`
// cells: 1 as always, 2 when a cusp 11 or 12 is in the list; room is the
// list's orbRoom.
func formatAspectEntryCells(a aspect.Aspect, style astrologstyle.AspectStyle, signs map[string]string, cfg term.Style, cells, room int, orb astrologstyle.SGR) string {
	sep := " "
	if a.Orb >= 10 && orbRoom(a.BObject, a.Orb, cfg) == 0 {
		sep = ""
	}
	dir := "S"
	if a.Applying {
		dir = "A"
	}
	orbText := orbFigure(a.Orb, dir)
	if cfg.UseColor() {
		orbText = RenderSGR(orb, orbText)
	}
	first, kind, second := aspectSide(a.AObject, cfg), aspectMark(a.Kind, signs, cfg), aspectSide(a.BObject, cfg)
	if cfg.UseColor() {
		first = RenderSGR(style.First, first)
		kind = RenderSGR(style.Kind, kind)
		second = RenderSGR(style.Second, second)
	}
	first, second = alignSides(first, second, cells)
	entry := aspectCell(first, kind, second, spaced(a.Kind, signs, cfg)) + sep + orbText
	colWidth := entryWidth(cells, cfg) + room
	switch w := ansi.StringWidth(entry); {
	case w < colWidth:
		entry += strings.Repeat(" ", colWidth-w)
	case w > colWidth: // guard: never overflow the column / break alignment
		entry = term.CutRight(entry, colWidth, cfg)
	}
	return entry
}

// formatCrossAspectEntryCells is a pair's cell with its A/S suffix on (a pair
// with Now) or off (a pair of two open charts: "(1°23')"), each side's glyph
// in `cells` cells and the list's room (formatAspectEntryCells).
func formatCrossAspectEntryCells(a question.OverlayAspect, style astrologstyle.AspectStyle, signs map[string]string, cfg term.Style, phase bool, cells, room int, orb astrologstyle.SGR) string {
	sep := " "
	if a.Orb >= 10 && orbRoom(a.NatalObject, a.Orb, cfg) == 0 {
		sep = ""
	}
	dir := "S"
	if a.Applying {
		dir = "A"
	}
	if !phase {
		dir = ""
	}
	orbText := orbFigure(a.Orb, dir)
	if cfg.UseColor() {
		orbText = RenderSGR(orb, orbText)
	}
	natal, kind, transit := aspectSide(a.NatalObject, cfg), aspectMark(a.Kind, signs, cfg), aspectSide(a.TransitObject, cfg)
	if cfg.UseColor() {
		// Style.First belongs to Astrolog's primary/natal body; Style.Second
		// to its secondary/transit body, wherever the cell prints them.
		natal = RenderSGR(style.First, natal)
		kind = RenderSGR(style.Kind, kind)
		transit = RenderSGR(style.Second, transit)
	}
	// The chart under the cursor (the transit side, the right of "② in ①")
	// reads first, as the tab names it and the Timeline's transit row prints
	// it, `trans Sun Tri natal Pollux`; each side keeps its own colour.
	transit, natal = alignSides(transit, natal, cells)
	entry := aspectCell(transit, kind, natal, spaced(a.Kind, signs, cfg)) + sep + orbText
	colWidth := entryWidth(cells, cfg) + room
	switch w := ansi.StringWidth(entry); {
	case w < colWidth:
		entry += strings.Repeat(" ", colWidth-w)
	case w > colWidth:
		entry = term.CutRight(entry, colWidth, cfg)
	}
	return entry
}

// aspectCell joins the two sides and the mark (AspectGlyph). A glyph's cell is
// `a ⚹ b`. An aspect without a glyph, drawn by its letters, is `aSepb`: the
// sides and the three letters with no space, the same five cells, so no column
// depends on which aspects are shown (term.IsAspectLettersCell is the one form
// the glyph-room rule lets stand without a space after the first glyph).
func aspectCell(first, mark, second string, spaced bool) string {
	if !spaced {
		return first + mark + second
	}
	return first + " " + mark + " " + second
}

// aspectMark is the aspect's mark: the user's own sign where the settings
// give one, else AspectGlyph; under --accessible Astrolog's three letters.
func aspectMark(k aspect.AspectKind, signs map[string]string, cfg term.Style) string {
	if cfg.UseASCII() {
		return fmt.Sprintf("%-3.3s", cmp.Or(k.Abbrev, "?"))
	}
	if s, ok := signs[k.Name]; ok && k.Known() {
		return s
	}
	return AspectGlyph(k)
}

// spaced says the mark stands between spaces: a glyph, or a user's sign
// narrower than three cells; three letters fill the cell without them, but for --accessible, where every
// part is letters.
func spaced(k aspect.AspectKind, signs map[string]string, cfg term.Style) bool {
	if cfg.UseASCII() {
		return true
	}
	if s, ok := signs[k.Name]; ok && k.Known() {
		return ansi.StringWidth(s) < 3
	}
	return !k.Known() || HasGlyph(k)
}

// aspectSide is one side of an aspect cell: its glyph, or under --accessible
// the first three letters of its name, as Astrolog's aspect list has them.
func aspectSide(o aspect.Object, cfg term.Style) string {
	if cfg.UseASCII() {
		return fmt.Sprintf("%-3.3s", cmp.Or(o.Name, "?"))
	}
	return aspectSideGlyph(o)
}

// aspectSideGlyph is one side of an aspect cell. A plain cusp point Astrolog
// names (not one of the four angles) shows its house number; any other object
// Sextile has no glyph for keeps the placeholder.
func aspectSideGlyph(o aspect.Object) string {
	if h, ok := aspect.CuspHouse(o); ok && !isAngleHouse(h) {
		return strconv.Itoa(h)
	}
	return BodyGlyph(o)
}

// orbRoom is 1 when an orb of 10° or more would sit flush on a right-hand glyph
// a terminal may draw wide (term.EndsWithRoomyGlyph, ♀ and ♂ among them): that
// entry keeps its space before "(", the glyph's room (glyph_room.go), and its
// list's columns are one cell wider. A 10° orb sits flush on any other glyph.
func orbRoom(right aspect.Object, orb aspect.Orb, cfg term.Style) int {
	if orb >= 10 && !cfg.UseASCII() && term.EndsWithRoomyGlyph(aspectSideGlyph(right)) {
		return 1
	}
	return 0
}

// sideCells is how many cells a side needs: two for the number of cusp 11 or
// 12, three for letters.
func sideCells(o aspect.Object, cfg term.Style) int {
	if cfg.UseASCII() {
		return 3
	}
	if n, err := strconv.Atoi(aspectSideGlyph(o)); err == nil && n >= 10 {
		return 2
	}
	return 1
}

// entryWidth is the width of one cell of the waterfall: each side's glyph
// grows by one cell when the list holds a two-digit cusp. Under --accessible
// the mark is three letters, not one cell.
func entryWidth(cells int, cfg term.Style) int {
	w := AspectColWidth + 2*(cells-1)
	if cfg.UseASCII() {
		w += 2
	}
	return w
}

// alignSides puts each side's glyph in `cells` cells: the left one
// right-aligned and the right one left-aligned, so the aspect symbol between
// them stays in one column.
func alignSides(left, right string, cells int) (string, string) {
	if pad := cells - ansi.StringWidth(left); pad > 0 {
		left = strings.Repeat(" ", pad) + left
	}
	if pad := cells - ansi.StringWidth(right); pad > 0 {
		right += strings.Repeat(" ", pad)
	}
	return left, right
}

// AspectRowsHeld is how many rows the waterfall needs to show every entry of
// the bag's own list (cross false) or its pair list (cross true) at innerWidth:
// the panel's scroll bar compares it with the rows the panel shows.
func AspectRowsHeld(bag AspectsBag, cross bool, innerWidth int, cfg term.Style) int {
	cells, room, n := 1, 0, 0
	if cross {
		n = len(bag.Cross)
		for _, a := range bag.Cross {
			cells = max(cells, sideCells(a.NatalObject, cfg), sideCells(a.TransitObject, cfg))
			room = max(room, orbRoom(a.NatalObject, a.Orb, cfg))
		}
	} else {
		n = len(bag.Rows)
		for _, a := range bag.Rows {
			cells = max(cells, sideCells(a.AObject, cfg), sideCells(a.BObject, cfg))
			room = max(room, orbRoom(a.BObject, a.Orb, cfg))
		}
	}
	if n == 0 || innerWidth <= 0 {
		return 0
	}
	cols := max((innerWidth+aspectGutter)/(entryWidth(cells, cfg)+room+aspectGutter), 1)
	return (n + cols - 1) / cols
}
