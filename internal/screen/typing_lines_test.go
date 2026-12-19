package screen

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// The two `/` lines that take the keys, the Timeline's filter and the
// report's search, each open in turn, and what an input does there: the frame
// right after it. These hold today's routing while the mode comes to name its
// line (root it deep, Thread 5).

// typingWorld is a screen with one line open and the one way a message
// reaches it.
type typingWorld struct {
	model func() Model
	send  func(tea.Msg)
}

// typingLine is one of the two lines, opened with a query typed.
type typingLine struct {
	name string
	open func(t *testing.T) typingWorld
}

var typingLines = []typingLine{
	{"the Timeline's filter", func(t *testing.T) typingWorld {
		probeStub(t, nil)
		d := clockScreen(t, berlinAt(t, 2026, time.October, 25, 9, 0), Options{NoLane: true, Reports: fromText(fakeReport)})
		d.key("enter") // Details on the Timeline, attached
		for _, k := range []string{"/", "m", "o"} {
			d.key(k)
		}
		return typingWorld{model: func() Model { return d.m }, send: func(msg tea.Msg) { d.send(msg).settle() }}
	}},
	{"the report's search", func(t *testing.T) typingWorld {
		m := detailsScreen(t, &asked{text: ownList(6)})
		at := m.sit.Target()
		m.opt.Now = func() time.Time { return at } // the minute tick finds Now where it is
		m = pressAll(t, settle(t, m), "3", "enter")
		for _, k := range []tea.KeyMsg{keyMsg("/"), runes("m"), runes("o")} {
			m = deliver(t, m, k)
		}
		return typingWorld{model: func() Model { return m }, send: func(msg tea.Msg) { m = deliver(t, m, msg) }}
	}},
}

// typingLook is the frame in one line: the open line as drawn ("/mo█"), or
// "no line"; what the key bar offers (the line's Apply and Back, the comma
// menu, or the screen's own keys); and the moment Now is wanted at.
func typingLook(m Model) string {
	drawn := "no line"
	for _, l := range strings.Split(ansi.Strip(m.View()), "\n") {
		if j := strings.Index(l, "█"); j >= 0 {
			if i := strings.LastIndex(l[:j], "/"); i >= 0 {
				drawn = l[i : j+len("█")]
				break
			}
		}
	}
	bar := ansi.Strip(m.keyBar())
	switch {
	case strings.Contains(bar, "Apply: <enter>"):
		bar = "the line's bar"
	case strings.HasPrefix(strings.TrimSpace(bar), "o open"):
		bar = "the comma menu"
	default:
		bar = "the screen's bar"
	}
	return drawn + ", " + bar + ", Now at " + m.sit.Target().Format("Jan 2 15:04")
}

// step is one input and the look right after it, per line, in typingLines'
// order.
type step struct {
	msg  tea.Msg
	look [2]string
}

// runSteps opens each line and sends the steps, checking the frame after each.
func runSteps(t *testing.T, steps func(m Model) []step) {
	for i, l := range typingLines {
		t.Run(l.name, func(t *testing.T) {
			w := l.open(t)
			for j, s := range steps(w.model()) {
				w.send(s.msg)
				if got := typingLook(w.model()); got != s.look[i] {
					t.Errorf("input %d (%v): %s, want %s", j+1, s.msg, got, s.look[i])
				}
			}
		})
	}
}

const (
	tlNow  = "Now at Oct 25 09:00"
	repNow = "Now at Nov 20 02:45"
)

// 1. The leader key arms the comma menu over the Timeline's line and does
// nothing over the report's; Esc then shuts the menu and leaves the
// Timeline's line open, and closes the report's.
func TestTheLeaderKeyWithEachLineOpen(t *testing.T) {
	runSteps(t, func(Model) []step {
		return []step{
			{keyMsg(","), [2]string{"/mo█, the comma menu, " + tlNow, "/mo█, the line's bar, " + repNow}},
			{keyMsg("esc"), [2]string{"/mo█, the line's bar, " + tlNow, "no line, the screen's bar, " + repNow}},
		}
	})
}

// 2. A letter that is a feature command's key (p, the Moon phase; d, a day
// step) is typed into the open line; Now does not move.
func TestAFeatureLetterWithEachLineOpen(t *testing.T) {
	runSteps(t, func(Model) []step {
		return []step{
			{runes("p"), [2]string{"/mop█, the line's bar, " + tlNow, "/mop█, the line's bar, " + repNow}},
			{runes("d"), [2]string{"/mopd█, the line's bar, " + tlNow, "/mopd█, the line's bar, " + repNow}},
		}
	})
}

// 3. The wheel over Details: the line stays open with its bar; under the
// Timeline's line the list scrolls a turn down and back a turn up, under the
// report's nothing moves.
func TestTheWheelWithEachLineOpen(t *testing.T) {
	moves := [2]bool{true, false}
	for i, l := range typingLines {
		t.Run(l.name, func(t *testing.T) {
			w := l.open(t)
			look, before := typingLook(w.model()), ansi.Strip(w.model().View())
			r := w.model().layout().rects[PanelDetails]
			wheel := func(b tea.MouseButton) {
				w.send(tea.MouseMsg{X: r.x + 2, Y: r.y + 3, Button: b, Action: tea.MouseActionPress})
			}
			wheel(tea.MouseButtonWheelDown)
			if got := typingLook(w.model()); got != look {
				t.Errorf("after a turn down: %s, want %s", got, look)
			}
			if moved := ansi.Strip(w.model().View()) != before; moved != moves[i] {
				t.Errorf("after a turn down the list moved: %v, want %v", moved, moves[i])
			}
			wheel(tea.MouseButtonWheelUp)
			if after := ansi.Strip(w.model().View()); after != before {
				t.Errorf("a turn down and one up do not draw the screen as before:\n%s", after)
			}
		})
	}
}

// 4. A resize below the smallest screen draws no line, and the screen's bar;
// back at the size it had, the line is drawn again with its query.
func TestAResizeOutAndBackWithEachLineOpen(t *testing.T) {
	runSteps(t, func(m Model) []step {
		return []step{
			{tea.WindowSizeMsg{Width: 60, Height: 20}, [2]string{"no line, the screen's bar, " + tlNow, "no line, the screen's bar, " + repNow}},
			{tea.WindowSizeMsg{Width: m.width, Height: m.height}, [2]string{"/mo█, the line's bar, " + tlNow, "/mo█, the line's bar, " + repNow}},
		}
	})
}

// 5. Other inputs, and back: a focus number and Tab are typed (Tab as the
// three letters of its name, typed at once), ctrl+pgdown, a click on the Chart panel and the
// minute tick change nothing; Enter closes the line keeping the query, and
// `/` opens it again.
func TestOtherInputsAndBackWithEachLineOpen(t *testing.T) {
	runSteps(t, func(m Model) []step {
		chart := m.layout().rects[PanelChart]
		return []step{
			{tea.KeyMsg{Type: tea.KeyCtrlPgDown}, [2]string{"/mo█, the line's bar, " + tlNow, "/mo█, the line's bar, " + repNow}},
			{tea.MouseMsg{X: chart.x + 2, Y: chart.y + 1, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress}, [2]string{"/mo█, the line's bar, " + tlNow, "/mo█, the line's bar, " + repNow}},
			{nowTickMsg{gen: m.nowTickGen}, [2]string{"/mo█, the line's bar, " + tlNow, "/mo█, the line's bar, " + repNow}},
			{runes("2"), [2]string{"/mo2█, the line's bar, " + tlNow, "/mo2█, the line's bar, " + repNow}},
			{runes("tab"), [2]string{"/mo2tab█, the line's bar, " + tlNow, "/mo2tab█, the line's bar, " + repNow}},
			{keyMsg("enter"), [2]string{"no line, the screen's bar, " + tlNow, "no line, the screen's bar, " + repNow}},
			{keyMsg("/"), [2]string{"/mo2tab█, the line's bar, " + tlNow, "/mo2tab█, the line's bar, " + repNow}},
		}
	})
}
