package screen

import (
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
	"github.com/cruiserxyz/sextile/internal/ui/menu"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
	"github.com/cruiserxyz/sextile/internal/ui/window"
)

// The Bodies cursor: up and down move it a row, stopping at both
// ends; the page keys page the list as it is drawn, the row at the window's
// edge kept as the one row of context. The row is the statechart's cursor of
// the text surface; the line it is drawn on is the statechart's too
// (bodiesLine, decision 0109), so rows that come and go around it leave it on its line.

// bodiesFirst is the Bodies window's first display row (the rule counts as
// one): the cursor on its line.
func (m Model) bodiesFirst() int {
	planets, under, height := m.bodiesRows()
	return bodiesFirstOf(m.bodiesLine(), planets, under, height, m.bodiesCursor())
}

// bodiesFirstOf is the first display row of a window w over planets rows,
// the rule and under rows, height high, with the cursor on row.
func bodiesFirstOf(w window.Window, planets, under, height, row int) int {
	n := planets + under
	if n == 0 || height < 1 {
		return 0
	}
	row = min(max(row, 0), n-1)
	display := n
	if panel.BodyRuled(planets, under, height) {
		display++
	}
	return w.First(panel.BodyDisplayRow(planets, under, height, row), display, height)
}

// bodiesRows is the Bodies list's shape and room as the panel draws it: the
// rows above the rule, the rows under it, and the body's height.
func (m Model) bodiesRows() (planets, under, height int) {
	f := m.textFrame
	if f == nil {
		return 0, 0, 0
	}
	planets, under = panel.BodyRowSplit(f.Positions, f.Cusps)
	r, ok := m.layout().rects[PanelBodies]
	if !ok {
		return planets, under, 0
	}
	return planets, under, r.h - 2
}

// bodiesCursor is the Bodies cursor's row.
func (m Model) bodiesCursor() int { return m.st.Surfaces()[surfaceText].Cursor.Row }

// bodiesKey is a key of the Bodies rows; false for a key that is not one, or
// with Bodies not in focus.
func (m Model) bodiesKey(id keys.BindingID, t *door.Act) (Model, bool) {
	if m.focused() != PanelBodies || m.textFrame == nil {
		return m, false
	}
	planets, under, height := m.bodiesRows()
	n := planets + under
	row := min(max(m.bodiesCursor(), 0), max(n-1, 0))
	first := bodiesFirstOf(m.bodiesLine(), planets, under, height, row)
	switch id {
	case keys.BindingSlotCycleUp:
		row = max(row-1, 0)
	case keys.BindingSlotCycleDown:
		row = min(row+1, max(n-1, 0))
	case keys.BindingPageUp, keys.BindingPageDown, keys.BindingPageHome, keys.BindingPageEnd:
		if n < 1 {
			return m, true
		}
		first, row = pageBodies(planets, under, max(height, 1), row, first, pageOpOf[id])
	default:
		return m, false
	}
	if height >= 1 {
		first = panel.BodyWindowStart(planets, under, row, first, height)
		m = m.setBodiesLine(m.bodiesLine().At(panel.BodyDisplayRow(planets, under, height, row), first))
	}
	if row != m.bodiesCursor() {
		t.Point(surfaceText, row, "")
	}
	return m, true
}

var pageOpOf = map[keys.BindingID]menu.PageOp{
	keys.BindingPageUp: menu.PageUp, keys.BindingPageDown: menu.PageDown,
	keys.BindingPageHome: menu.PageHome, keys.BindingPageEnd: menu.PageEnd,
}

// pageBodies is the window's top and the cursor's row after op (old
// pageBodies): counted on the rows the window draws now.
func pageBodies(planets, under, height, row, top int, op menu.PageOp) (int, int) {
	n := planets + under
	start := panel.BodyWindowStart(planets, under, row, top, height)
	first, last := panel.BodyDrawnRows(planets, under, height, start)
	display := n
	if panel.BodyRuled(planets, under, height) {
		display++
	}
	switch op {
	case menu.PageDown:
		if row < last {
			return start, last
		}
		top = panel.BodyWindowStart(planets, under, last, panel.BodyDisplayRow(planets, under, height, last), height)
		_, row = panel.BodyDrawnRows(planets, under, height, top)
		return top, row
	case menu.PageUp:
		if row > first {
			return start, first
		}
		top = panel.BodyWindowStart(planets, under, first, panel.BodyDisplayRow(planets, under, height, first)-height+1, height)
		row, _ = panel.BodyDrawnRows(planets, under, height, top)
		return top, row
	case menu.PageHome:
		return panel.BodyWindowStart(planets, under, 0, 0, height), 0
	case menu.PageEnd:
		return panel.BodyWindowStart(planets, under, n-1, display, height), n - 1
	}
	return top, row
}
