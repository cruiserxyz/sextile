package screen

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// chartRowsDrawn are the Chart panel's body rows as drawn, stripped.
func chartRowsDrawn(m Model) []string {
	r := m.layout().rects[PanelChart]
	lines := strings.Split(ansi.Strip(m.View()), "\n")
	var out []string
	for y := r.y + 1; y < r.y+r.h-1; y++ {
		out = append(out, string([]rune(lines[y])[r.x+1:r.x+r.w-1]))
	}
	return out
}

// cursorDrawn says the chart under the cursor is one of the rows drawn.
func cursorDrawn(m Model) bool {
	name := m.sit.Slots().All()[m.sit.Cursor()].Chart.Name
	if m.sit.Slots().All()[m.sit.Cursor()].Floating {
		return true // Now's row is the list's last: drawn with the tail
	}
	for _, l := range chartRowsDrawn(m) {
		if strings.Contains(l, name) {
			return true
		}
	}
	return false
}

// With more charts than the Chart panel shows, the row under the cursor is
// always drawn: walking up the list, paging it, and going to its first and
// last row (old chartWindow and pageChart).
func TestTheChartCursorIsAlwaysInView(t *testing.T) {
	d := startRestored(t)
	d.m = withCharts(t, d.m, manyCharts...)
	d.key("2")
	if vis := d.m.chartVisible(); vis >= len(manyCharts) {
		t.Fatalf("fixture: the Chart panel shows %d rows, all %d charts", vis, len(manyCharts))
	}
	for i := range 25 {
		d.key("up")
		if !cursorDrawn(d.m) {
			t.Fatalf("after %d up: the cursor's chart (row %d) is not drawn: %q", i+1, d.m.sit.Cursor(), chartRowsDrawn(d.m))
		}
	}
	for _, k := range []string{"pgup", "pgup", "pgdown", "home", "end", "pgup"} {
		was := d.m.sit.Cursor()
		d.key(k)
		if !cursorDrawn(d.m) {
			t.Errorf("after %s: the cursor's chart (row %d) is not drawn: %q", k, d.m.sit.Cursor(), chartRowsDrawn(d.m))
		}
		if k == "home" && d.m.sit.Cursor() != 0 {
			t.Errorf("home left the cursor on %d", d.m.sit.Cursor())
		}
		if k == "end" && d.m.sit.Cursor() != len(d.m.sit.Slots().All())-1 {
			t.Errorf("end left the cursor on %d", d.m.sit.Cursor())
		}
		if k == "pgup" && was > 0 && d.m.sit.Cursor() == was {
			t.Errorf("pgup from row %d did not move", was)
		}
	}
}
