package screen

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// A resize while comparing: Bodies' first column right after each resize,
// read from the Sun row's hints as drawn. Six charts at 80 by 24, the
// cursor's chart at the left end, at the right end, and walked back inside a
// window held at column 3; the screen widened to 132, narrowed by steps, and
// back at 80. The way back starts from the window the last width left: a
// window held at 3 comes back at 1, the cursor's column still shown.
func TestBodiesFirstColumnThroughAResize(t *testing.T) {
	type at struct{ lo, hiddenR int }
	for _, c := range []struct {
		name   string
		keys   []string
		start  at
		widths []int
		after  []at // right after each width
	}{
		{
			name:   "the cursor on the first chart",
			start:  at{0, 3},
			widths: []int{132, 100, 90, 80},
			after:  []at{{0, 0}, {0, 1}, {0, 2}, {0, 3}},
		},
		{
			name:   "the cursor on the last chart",
			keys:   []string{"down", "down", "down", "down", "down"},
			start:  at{3, 0},
			widths: []int{132, 100, 90, 80},
			after:  []at{{0, 0}, {1, 0}, {2, 0}, {3, 0}},
		},
		{
			name:   "the cursor walked back inside a held window",
			keys:   []string{"down", "down", "down", "down", "down", "up", "up"},
			start:  at{3, 0},
			widths: []int{132, 100, 90, 80},
			after:  []at{{0, 0}, {0, 1}, {0, 2}, {1, 2}},
		},
		{
			name:   "straight back from 132",
			keys:   []string{"down", "down", "down", "down", "down", "up", "up"},
			start:  at{3, 0},
			widths: []int{132, 80},
			after:  []at{{0, 0}, {1, 2}},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := sixCharts(t)
			for _, k := range c.keys {
				d.key(k)
			}
			if lo, hr := shownWindow(t, d); (at{lo, hr}) != c.start {
				t.Fatalf("fixture: at 80 the first column is %d with %d hidden right, want %+v", lo, hr, c.start)
			}
			focus := d.m.sit.Scene().Focus
			for i, w := range c.widths {
				d.send(tea.WindowSizeMsg{Width: w, Height: 24})
				if lo, hr := shownWindow(t, d); (at{lo, hr}) != c.after[i] {
					t.Errorf("right after width %d: first column %d with %d hidden right, want %+v", w, lo, hr, c.after[i])
				}
			}
			if got := d.m.sit.Scene().Focus; got != focus {
				t.Errorf("the resizes moved the cursor's chart from %d to %d", focus, got)
			}
		})
	}
}
