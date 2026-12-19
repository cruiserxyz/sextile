package screen

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/screen/features/timeline"
	"github.com/cruiserxyz/sextile/internal/screen/state"
)

// detailsLines is the inside of the Details panel as drawn, without colours.
func detailsLines(m Model) []string {
	r := m.layout().rects[PanelDetails]
	lines := strings.Split(m.View(), "\n")
	var out []string
	for y := r.y + 1; y < r.y+r.h-1 && y < len(lines); y++ {
		out = append(out, ansi.Strip(ansi.Cut(lines[y], r.x+1, r.x+r.w-1)))
	}
	return out
}

// wheelOver is a turn of the wheel over the Details panel, down or up.
func wheelOver(m Model, down bool) tea.MouseMsg {
	r := m.layout().rects[PanelDetails]
	b := tea.MouseButtonWheelUp
	if down {
		b = tea.MouseButtonWheelDown
	}
	return tea.MouseMsg{X: r.x + 2, Y: r.y + 3, Button: b, Action: tea.MouseActionPress}
}

// The wheel over a waiting Timeline that still shows rows: a month step
// leaves November's rows drawn, dimmed, while December's are asked. Right
// after each turn of the wheel nothing drawn changes and the cursor's row
// stays; yet the turn moves the window: once December lands, the cursor's
// event is drawn on line 30 after any turn, on line 15 after none.
func TestTheWheelOverAWaitingTimeline(t *testing.T) {
	zone := berlinZone(t)
	for _, c := range []struct {
		name  string
		turns []bool // down or up
		line  int    // the cursor's line once December lands
	}{
		{"no turn", nil, 15},
		{"one turn down", []bool{true}, 30},
		{"three turns down", []bool{true, true, true}, 30},
		{"three turns up", []bool{false, false, false}, 30},
	} {
		t.Run(c.name, func(t *testing.T) {
			d, _ := timelineOn(t, time.Date(2026, 11, 14, 10, 0, 0, 0, zone))
			d.send(keyMsg("o"))
			if k := d.m.st.Surfaces()[timeline.Surface].Content.Kind; k != state.Waiting || state.LookOf(d.m.st, timeline.Surface) != state.LookDimmed {
				t.Fatalf("fixture: after a month step the Timeline is %v, drawn %v; want waiting, dimmed", k, state.LookOf(d.m.st, timeline.Surface))
			}
			waiting := detailsLines(d.m)
			if !strings.Contains(strings.Join(waiting, "\n"), "11/17/2026") {
				t.Fatalf("fixture: the waiting Timeline shows no November rows:\n%s", strings.Join(waiting, "\n"))
			}
			row := d.m.st.Surfaces()[timeline.Surface].Cursor.Row
			for i, down := range c.turns {
				d.send(wheelOver(d.m, down))
				if got := detailsLines(d.m); !slices.Equal(got, waiting) {
					t.Errorf("turn %d: the waiting Timeline is drawn otherwise:\n%s", i+1, strings.Join(got, "\n"))
				}
				if got := d.m.st.Surfaces()[timeline.Surface].Cursor.Row; got != row {
					t.Errorf("turn %d: the cursor moved from row %d to %d while the Timeline waits", i+1, row, got)
				}
			}
			d.settle()
			p := paintTimeline(t, d.m)
			if got := rowText(p.row); got != "Sun (Sag) Sex" {
				t.Errorf("once December lands the cursor is on %q, want the event Sun (Sag) Sex", got)
			}
			if p.line != c.line {
				t.Errorf("once December lands the cursor is drawn on line %d, want %d", p.line, c.line)
			}
		})
	}
}
