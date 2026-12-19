package screen

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/ui/term"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// manyBodies is a chart of n bodies named Body01 on, more than Bodies shows
// at once, so its list has a window.
func manyBodies(n int) question.Result {
	objs := make([]aspect.Object, n)
	for i := range objs {
		objs[i] = aspect.Object{Number: 100 + i, Name: fmt.Sprintf("Body%02d", i+1)}
	}
	return chartOf(objs...)
}

var bodyName = regexp.MustCompile(`Body\d\d`)

// bodiesWindow is the Bodies list as drawn, in one line: the first and last
// body shown, the body on the bold cursor line ("no cursor" when none), and
// dimmed or bright.
func bodiesWindow(m Model) string {
	lines := strings.Split(m.View(), "\n")
	var names []string
	cursor, look := "no cursor", "bright"
	in := false
	for _, line := range lines {
		plain := ansi.Strip(line)
		if strings.Contains(plain, "[3] Positions") {
			in = true
			continue
		}
		if !in {
			continue
		}
		if strings.HasPrefix(plain, "╰") {
			break
		}
		at := strings.Index(line, "│")
		cell := line[at:]
		if end := strings.Index(cell[len("│"):], "│"); end >= 0 {
			cell = cell[:len("│")+end] // Bodies' own cell, not the panel beside it
		}
		name := bodyName.FindString(ansi.Strip(cell))
		if name == "" {
			continue
		}
		names = append(names, name)
		if strings.Contains(cell, term.SGRBold) {
			cursor = name
		}
		if strings.Contains(cell, term.SGRFaint) {
			look = "dimmed"
		}
	}
	if len(names) == 0 {
		return "no rows"
	}
	return names[0] + " to " + names[len(names)-1] + ", cursor " + cursor + ", " + look
}

// A Bodies key while its chart text waits: the frame right after each
// message. The list scrolled down to Body26, a new chart text is wanted: the
// frame waits, dimmed, drawn from the top with its first row bold; a key
// while it waits changes nothing drawn and never moves the cursor, yet the
// answer then draws the window the key left: up, page up and home move it
// with the cursor still on Body26.
func TestABodiesKeyWhileItsTextWaits(t *testing.T) {
	const (
		scrolled = "Body02 to Body26, cursor Body26, bright"
		waiting  = "Body01 to Body25, cursor Body01, dimmed"
	)
	for _, c := range []struct{ key, landed string }{
		{"down", "Body02 to Body26, cursor Body26, bright"},
		{"up", "Body03 to Body27, cursor Body26, bright"},
		{"pgdown", "Body02 to Body26, cursor Body26, bright"},
		{"pgup", "Body16 to Body40, cursor Body26, bright"},
		{"end", "Body02 to Body26, cursor Body26, bright"},
		{"home", "Body16 to Body40, cursor Body26, bright"},
	} {
		t.Run(c.key, func(t *testing.T) {
			m := answer(wantText(textScreen(), 1), 1, false, manyBodies(40))
			m = deliver(t, m, keyMsg("3"))
			if m.focused() != PanelBodies {
				t.Fatal("fixture: Bodies is not in focus")
			}
			for range 25 {
				m = deliver(t, m, keyMsg("down"))
			}
			if got := bodiesWindow(m); got != scrolled {
				t.Fatalf("fixture: Bodies shows %s, want %s", got, scrolled)
			}
			m = wantText(m, 2)
			if got := bodiesWindow(m); got != waiting {
				t.Errorf("with the text wanted again Bodies shows %s, want %s", got, waiting)
			}
			m = deliver(t, m, keyMsg(c.key))
			if got := bodiesWindow(m); got != waiting {
				t.Errorf("right after the key Bodies shows %s, want %s", got, waiting)
			}
			if row := m.st.Surfaces()[surfaceText].Cursor.Row; row != 25 {
				t.Errorf("right after the key the cursor is on row %d, want 25", row)
			}
			if k := m.st.Surfaces()[surfaceText].Content.Kind; k != state.Waiting {
				t.Fatalf("fixture: the text does not wait: %v", k)
			}
			m = answer(m, 2, false, manyBodies(40))
			if got := bodiesWindow(m); got != c.landed {
				t.Errorf("after the answer Bodies shows %s, want %s", got, c.landed)
			}
		})
	}
}
