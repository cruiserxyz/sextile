package screen

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/screen/features/timeline"
	"github.com/cruiserxyz/sextile/internal/screen/state"
)

// TestTheModeNamesALineExactlyWhenAKeyIsTypedIntoIt holds the Input region
// as the owner of which `/` line has the keys (root it deep, Thread 5): after
// every input of a run, with each line open, the statechart's mode names a
// line exactly when a letter pressed next is typed into it, no popup open
// and the leader not armed (those take a key before any line, and the run
// opens neither: the leader's overlaps are Thread 7's table). The letter is
// read by its effect: the screen put back to its size, the line drawn ends
// in it. The run goes below the screen's least size and back, where Details,
// and every line on it, leaves the screen.
//
// CheckRooted is off here: it compares the same two answers inside the
// program and panics, and this test reads them from the screen instead.
func TestTheModeNamesALineExactlyWhenAKeyIsTypedIntoIt(t *testing.T) {
	was := CheckRooted
	CheckRooted = false
	t.Cleanup(func() { CheckRooted = was })

	size := func(w, h int) tea.Msg { return tea.WindowSizeMsg{Width: w, Height: h} }
	full, small := size(132, 40), size(60, 20)
	run := []struct {
		name string
		msg  tea.Msg
	}{
		{"a resize below the least size", small},
		{"a letter while too small", runes("p")},
		{"the size back", full},
		{"a letter", runes("p")},
		{"a resize below the least size", small},
		{"esc while too small", keyMsg("esc")},
		{"the size back", full},
		{"esc", keyMsg("esc")},
	}
	surfaces := []state.Surface{timeline.Surface, surfaceReport}
	for i, l := range typingLines {
		t.Run(l.name, func(t *testing.T) {
			seen := map[bool]bool{}
			for k := 0; k <= len(run); k++ {
				after := "the line opened"
				if k > 0 {
					after = fmt.Sprintf("input %d, %s", k, run[k-1].name)
				}
				w := l.open(t)
				for _, in := range run[:k] {
					w.send(in.msg)
				}
				m := w.model()
				named := state.Surface("")
				if m.st.Mode() == state.Typing {
					named = m.st.Line()
				}
				w.send(runes("z"))
				w.send(full)
				typed := state.Surface("")
				if strings.HasSuffix(drawnLine(w.model()), "z█") {
					typed = surfaces[i]
				}
				if named != typed {
					t.Errorf("after %s: the mode names %q, a letter is typed into %q", after, named, typed)
				}
				seen[typed != ""] = true
			}
			if !seen[true] || !seen[false] {
				t.Errorf("the run never had the line taking a letter and not taking one: %v", seen)
			}
		})
	}
}

// drawnLine is the open `/` line as drawn, up to its cursor, or "".
func drawnLine(m Model) string {
	for _, row := range strings.Split(ansi.Strip(m.View()), "\n") {
		if j := strings.Index(row, "█"); j >= 0 {
			if i := strings.LastIndex(row[:j], "/"); i >= 0 {
				return row[i : j+len("█")]
			}
		}
	}
	return ""
}
