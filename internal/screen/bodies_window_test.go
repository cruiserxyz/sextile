package screen

import (
	"testing"

	"github.com/cruiserxyz/sextile/internal/ui/panel"
	"github.com/cruiserxyz/sextile/internal/ui/window"
)

// The Bodies cursor keeps its line (decision 0109): rows that come and go
// around it, and the rule appearing above it, leave it on the line it was
// drawn on; at the list's ends it is drawn nearer the edge.
func TestTheBodiesCursorKeepsItsLine(t *testing.T) {
	line := func(w window.Window, planets, under, height, row int) int {
		return panel.BodyDisplayRow(planets, under, height, row) - bodiesFirstOf(w, planets, under, height, row)
	}
	// the cursor walked down to row 14 of 30 planets in a 10-row window
	planets, height := 30, 10
	w := window.TopWindow()
	row, first := 14, 9
	w = w.At(row, first)
	if got := line(w, planets, 0, height, row); got != 5 {
		t.Fatalf("fixture: the cursor is drawn on line %d, want 5", got)
	}
	for _, c := range []struct {
		name                string
		planets, under, row int
	}{
		{"three rows arrive above, the cursor on its object", planets + 3, 0, row + 3},
		{"two rows go above", planets - 2, 0, row - 2},
		{"rows arrive under the rule, below", planets, 4, row},
		{"rows arrive under the rule, the cursor under it", 10, 24, 14},
	} {
		if got := line(w, c.planets, c.under, height, c.row); got != 5 {
			t.Errorf("%s: the cursor is drawn on line %d, want 5", c.name, got)
		}
	}
	// at the list's start there are no rows to keep the line: drawn nearer
	if got := line(w, planets, 0, height, 2); got != 2 {
		t.Errorf("near the start: line %d, want 2", got)
	}
	// at its end: the list ends at its last row
	if got := line(w, planets, 0, height, 28); got != 8 {
		t.Errorf("near the end: line %d, want 8", got)
	}
	// a new window starts at the list's top
	if got := line(window.TopWindow(), planets, 0, height, 3); got != 3 {
		t.Errorf("a new window: the cursor on row 3 is drawn on line %d, want 3", got)
	}
	if got := line(window.TopWindow(), planets, 0, height, 20); got != height-1 {
		t.Errorf("a new window: the cursor on row 20 is drawn on line %d, want the last, %d", got, height-1)
	}
}

// The Bodies keys set the line the window shows: a row down inside the
// window keeps the window, and the cursor goes one line down.
func TestTheBodiesKeysSetTheLine(t *testing.T) {
	d := clockScreen(t, restoreNow, offline(Options{}))
	d.key("3") // Bodies takes the keys
	planets, under, height := d.m.bodiesRows()
	if planets+under < 3 || height < 3 {
		t.Fatalf("fixture: %d rows in %d lines", planets+under, height)
	}
	before := panel.BodyDisplayRow(planets, under, height, d.m.bodiesCursor()) - d.m.bodiesFirst()
	d.key("down")
	after := panel.BodyDisplayRow(planets, under, height, d.m.bodiesCursor()) - d.m.bodiesFirst()
	if d.m.bodiesCursor() != 1 || after != before+1 {
		t.Errorf("down: row %d on line %d, was line %d", d.m.bodiesCursor(), after, before)
	}
}
