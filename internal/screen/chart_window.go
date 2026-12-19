package screen

import (
	"strings"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
	"github.com/cruiserxyz/sextile/internal/ui/menu"
	"github.com/cruiserxyz/sextile/internal/ui/window"
)

// The Chart panel's window (decision 0109, as every list keeps one): the
// statechart holds the line the cursor is drawn on, and each frame derives
// the first chart row drawn from it and the cursor, so the cursor's row is
// always in view. A key that moves the cursor or pages the list sets the
// line.

// chartVisible is how many rows the Chart panel's body draws.
func (m Model) chartVisible() int {
	if lay := m.layout(); lay != nil {
		if r, ok := lay.rects[PanelChart]; ok {
			return max(r.h-2, 0)
		}
	}
	return 0
}

// chartTotal is how many rows the Chart list draws: one per chart, or the
// place row when there are none.
func (m Model) chartTotal() int {
	if s := m.sit.Slots(); s != nil {
		return max(len(s.All()), 1)
	}
	return 1
}

// chartFirst is the first chart row drawn with the cursor on row cur.
func (m Model) chartFirst(cur int) int {
	return m.st.Focus().Chart.First(max(cur, 0), m.chartTotal(), m.chartVisible())
}

// chartWindowTo is the window after a key moves the cursor to next: the one
// drawn now, moved the least that shows next.
func (m Model) chartWindowTo(next int) window.Window {
	first := m.chartFirst(m.sit.Cursor())
	first = min(first, next)
	first = max(first, next-max(m.chartVisible(), 1)+1)
	return m.st.Focus().Chart.At(next, first)
}

// chartPage pages the Chart list's cursor when the Chart panel has the focus:
// false for any other key or panel.
func (m Model) chartPage(id keys.BindingID, t *door.Act) bool {
	op, ok := pageOpOf[id]
	slots := m.sit.Slots()
	if !ok || m.focused() != PanelChart || slots == nil {
		return false
	}
	total := len(slots.All())
	if total < 1 {
		return true
	}
	cur := m.sit.Cursor()
	next, first := menu.PageCursor(cur, m.chartFirst(cur), total, m.chartVisible(), op)
	if next != cur {
		t.Sitting(sitting.CursorTo{Index: next})
	}
	t.ChartLine(m.st.Focus().Chart.At(next, first))
	return true
}

// chartWindowed is the Chart list's body cut to its window of visible rows,
// and the window's first row.
func (m Model) chartWindowed(body string, visible int) (string, int) {
	lines := strings.Split(body, "\n")
	if visible <= 0 || len(lines) <= visible {
		return body, 0
	}
	first := min(m.chartFirst(m.sit.Cursor()), len(lines)-visible)
	return strings.Join(lines[first:first+visible], "\n"), first
}
