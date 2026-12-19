package panel

import (
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// DrawnCell is one astrological value as a panel drew it, for the judge's
// provenance check: where it stands in the panel body, the text and the row's
// heading as drawn, the object and column it was drawn for, and the command
// its value was read from. Only a value drawn whole is listed; a cell the
// window cut is not a drawn value.
type DrawnCell struct {
	// Line is the body's row, Col the cell the value starts at.
	Line, Col int
	// Text is the value as drawn ("Pis 28°16'"), Heading the row's name
	// cell, trimmed ("Moon").
	Text, Heading string
	Object        aspect.Object
	// Column is the comparing column the value stands in, -1 alone.
	Column int
	Source string
	// A Timeline row's: At its instant, Search the search that printed it
	// ("sky", "transit", "return", each "moon-" first for the Moon list's),
	// Numeral its natal slot's numeral, 0 for none. Kind is "" for a value
	// with provenance, "none-yet: <why>" for one drawn from no command yet.
	At      time.Time
	Search  string
	Numeral int
	Kind    string
}

// drawnCells lists the values of one laid-out row: line is the row as drawn,
// its prefix prefixW cells wide, its content cut to contentW. win is the
// comparing frame's column window, nil alone.
func (b BodiesBag) drawnCells(row BodyRenderRow, line string, at, prefixW, contentW int, win *colWindow) {
	if row.Object == (aspect.Object{}) {
		return
	}
	glyph := glyphWidth(b.Style)
	if row.house != 0 && !b.Style.UseASCII() {
		glyph = len(strconv.Itoa(row.house)) + 1 // a cusp's number
	}
	plain := ansi.Strip(line)
	cut := func(off, w int) (string, bool) {
		if off+w > contentW {
			return "", false
		}
		return ansi.Cut(plain, prefixW+off, prefixW+off+w), true
	}
	name := row.lead + glyph
	valueWidth := ansi.StringWidth(positionText(0, b.Style))
	heading, ok := cut(name, bodyNameWidth)
	if !ok {
		return
	}
	heading = strings.TrimSpace(heading)
	add := func(off, column int, source string) {
		if text, ok := cut(off, valueWidth); ok {
			*b.Evidence = append(*b.Evidence, DrawnCell{Line: at, Col: prefixW + off, Text: text, Heading: heading, Object: row.Object, Column: column, Source: source})
		}
	}
	first := name + bodyNameWidth
	if win == nil {
		add(first+1, -1, b.Source)
		return
	}
	first += ansi.StringWidth(nameRoom(b.Style)) + ansi.StringWidth(ansi.Strip(win.leftHint(b.Style)))
	for i := win.lo; i < win.hi; i++ {
		c := b.Columns[i]
		if c.Err != nil || !c.draws(row) {
			continue
		}
		add(first+(i-win.lo)*BodiesColumnWidth+1, i, c.Source)
	}
}

// draws is whether a column holds row's value: a cusp by its house frame, any
// other object by its position.
func (c BodyColumn) draws(row BodyRenderRow) bool {
	if row.pos == nil {
		return c.Cusps.Valid()
	}
	return hasPosition(c.Positions, *row.pos)
}

// RowName is the name a Bodies row is headed with: a cusp's ordinal, else the
// body's name.
func RowName(o aspect.Object) string {
	if h, ok := aspect.CuspHouse(o); ok && !isAngleHouse(h) {
		return ordinalLabel(h)
	}
	return BodyName(o)
}

func hasPosition(ps []aspect.Position, p aspect.Position) bool {
	for _, q := range ps {
		if samePosition(q, p) {
			return true
		}
	}
	return false
}
