package menu

import (
	"fmt"
	"testing"
)

// The margin of a window is a quarter of its rows, at most 8: 34 rows keep 8, 21
// keep 5, 13 keep 3, under 5 keep none; and no window centres its cursor.
func TestMarginForTheWindow(t *testing.T) {
	for visible, want := range map[int]int{1: 0, 3: 0, 4: 0, 5: 1, 7: 1, 8: 2, 9: 2, 12: 3, 13: 3, 20: 5, 21: 5, 34: 8, 40: 8, 100: 8} {
		if got := MarginFor(visible); got != want {
			t.Errorf("MarginFor(%d) = %d, want %d", visible, got, want)
		}
	}
}

// TestScrollToShowKeepsTheMarginAtEverySize walks a cursor down a long list and
// back at each window size: the cursor row is always in the window, the window
// moves only when the cursor would come within the margin of an edge, and then
// by the least that restores the margin.
func TestScrollToShowKeepsTheMarginAtEverySize(t *testing.T) {
	const total = 60
	for _, visible := range []int{3, 5, 7, 9, 13, 20} {
		t.Run(fmt.Sprintf("window-%d", visible), func(t *testing.T) {
			margin := MarginFor(visible)
			offset := 0
			walk := func(from, to, step int, dir string) {
				for c := from; c != to+step; c += step {
					before := offset
					offset = ScrollToShow(offset, c, total, visible)
					above, below := c-offset, offset+visible-1-c
					if above < 0 || below < 0 {
						t.Fatalf("%s: cursor %d outside the window at offset %d", dir, c, offset)
					}
					if offset > 0 && above < margin || offset+visible < total && below < margin {
						t.Fatalf("%s: cursor %d has %d above and %d below, want %d at least (offset %d)", dir, c, above, below, margin, offset)
					}
					inside := c-before >= margin && before+visible-1-c >= margin
					if inside && offset != before {
						t.Fatalf("%s: cursor %d moved the window from %d to %d inside the margins", dir, c, before, offset)
					}
					if !inside && offset != before && (above != margin && below != margin) {
						t.Fatalf("%s: cursor %d scrolled to offset %d by more than it had to (%d above, %d below)", dir, c, offset, above, below)
					}
				}
			}
			walk(0, total-1, 1, "down")
			walk(total-2, 0, -1, "up")
		})
	}
}

// TestNoWindowCentresItsCursor: a window of 5 to 8 rows used to centre; now the
// cursor leaves the middle row and walks to the margin.
func TestNoWindowCentresItsCursor(t *testing.T) {
	for _, visible := range []int{3, 4, 5, 6, 7} {
		offset := 0
		for c := 0; c < 30; c++ {
			offset = ScrollToShow(offset, c, 100, visible)
		}
		// Having walked down, the cursor sits margin rows from the bottom edge.
		if got, want := 29-offset, visible-1-MarginFor(visible); got != want {
			t.Errorf("window %d: cursor on row %d of the window, want %d (the bottom margin), not the middle %d", visible, got, want, visible/2)
		}
	}
}

// A 13-row popup list still keeps 3 rows of context on each side.
func TestAThirteenRowPopupKeepsThree(t *testing.T) {
	const visible, total = 13, 50
	offset := 0
	for c := 0; c < total; c++ {
		offset = ScrollToShow(offset, c, total, visible)
		if below := offset + visible - 1 - c; below < 3 && offset+visible < total {
			t.Fatalf("cursor %d: %d rows below it, want 3", c, below)
		}
	}
	for c := total - 1; c >= 0; c-- {
		offset = ScrollToShow(offset, c, total, visible)
		if above := c - offset; above < 3 && offset > 0 {
			t.Fatalf("cursor %d: %d rows above it, want 3", c, above)
		}
	}
}
