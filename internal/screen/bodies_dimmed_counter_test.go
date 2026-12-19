package screen

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/screen/state"
)

// bodiesEdge is the Bodies panel's bottom edge as drawn, colours stripped.
func bodiesEdge(t *testing.T, m Model) string {
	t.Helper()
	r, ok := m.layout().rects[PanelBodies]
	if !ok {
		t.Fatal("no Bodies panel on screen")
	}
	lines := strings.Split(ansi.Strip(m.View()), "\n")
	if r.y+r.h-1 >= len(lines) {
		t.Fatalf("the Bodies panel ends at line %d of %d", r.y+r.h, len(lines))
	}
	edge := []rune(lines[r.y+r.h-1])
	return string(edge[r.x:min(r.x+r.w, len(edge))])
}

// A dimmed Bodies shows rows that are not the chart's now: it has no cursor,
// so its edge says no "1 of N"; bright again, the counter returns.
func TestADimmedBodiesDrawsNoPositionCounter(t *testing.T) {
	d := selectAnnaThenNow(t)
	if look := state.LookOf(d.m.st, surfaceText); look != state.LookBright {
		t.Fatalf("fixture: the chart text is %v, want bright", look)
	}
	if edge := bodiesEdge(t, d.m); !strings.Contains(edge, " of ") {
		t.Fatalf("fixture: a bright Bodies draws no counter: %q", edge)
	}
	d.m.mem = textMemory{} // the next frame must be on its way
	d.send(keyMsg(" "))
	if look := state.LookOf(d.m.st, surfaceText); look != state.LookDimmed {
		t.Fatalf("fixture: while the next frame waits the chart text is %v, want dimmed", look)
	}
	if edge := bodiesEdge(t, d.m); strings.Contains(edge, " of ") {
		t.Errorf("a dimmed Bodies draws a counter: %q", edge)
	}
	d.settle()
	if edge := bodiesEdge(t, d.m); !strings.Contains(edge, " of ") {
		t.Errorf("bright again, the Bodies draws no counter: %q", edge)
	}
}
