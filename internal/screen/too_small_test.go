package screen

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/screen/state"
)

// Below the minimum the screen draws the old notice and nothing else, and no
// key or mouse event reaches anything: not q, not ctrl+c, not a focus key, not
// a key a popup on top would take. A larger window shows the state as it was.
func TestTooSmallDropsEveryKeyAndClick(t *testing.T) {
	m := textScreen()
	m.st, _ = state.Step(m.st, state.StartDone{OK: true})
	next, _ := m.Update(tea.WindowSizeMsg{Width: 60, Height: 12})
	m = next.(Model)
	view := ansi.Strip(m.View())
	for _, want := range []string{"The window is too small", "now:      60×12", "needed:   66×15 or more", "Make it larger, and Sextile goes on."} {
		if !strings.Contains(view, want) {
			t.Fatalf("the too-small frame lacks %q:\n%s", want, view)
		}
	}
	for _, k := range []tea.KeyMsg{
		{Type: tea.KeyCtrlC},
		{Type: tea.KeyRunes, Runes: []rune("q")},
		{Type: tea.KeyRunes, Runes: []rune("3")},
		{Type: tea.KeyTab},
	} {
		next, cmd := m.Update(k)
		if cmd != nil {
			t.Fatalf("%s below the minimum started a command (a quit?)", k)
		}
		if m = next.(Model); m.isQuitting() || m.focused() != PanelChart {
			t.Fatalf("%s below the minimum reached the screen", k)
		}
	}
	next, cmd := m.Update(tea.MouseMsg{X: 1, Y: 1, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if m = next.(Model); cmd != nil || m.focused() != PanelChart {
		t.Fatal("a click below the minimum reached the screen")
	}
	// A popup's keys are dropped too: the gate comes before the stack.
	next, _ = m.openKeybindings(false)
	m = next.(Model)
	if next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc}); cmd != nil || len(next.(Model).st.Popups()) != 1 {
		t.Fatal("esc below the minimum reached the popup")
	}
	next, _ = m.Update(tea.WindowSizeMsg{Width: 132, Height: 40})
	m = next.(Model)
	if strings.Contains(ansi.Strip(m.View()), "too small") {
		t.Fatal("the notice stays at a large window")
	}
	if m = press(m, "3"); m.focused() != PanelChart {
		t.Fatal("a focus key moved focus under the popup once the window was large again")
	}
}

// The too-small notice is drawn whole or not at all: a window smaller than
// its box prints nothing, and from the box's size up the notice is whole.
func TestTheTooSmallNoticeIsWholeOrNothing(t *testing.T) {
	box := ansi.Strip(tooSmallView(MinPanelWidth-1, MinTerminalHeight-1, Config{}))
	boxW, boxH := 0, 0
	for _, l := range strings.Split(strings.TrimRight(box, "\n"), "\n") {
		if strings.TrimSpace(l) != "" {
			boxH++
			boxW = max(boxW, len([]rune(strings.TrimSpace(l))))
		}
	}
	for w := 1; w <= 60; w++ {
		for h := 1; h <= 20; h++ {
			frame := ansi.Strip(tooSmallView(w, h, Config{}))
			if said := frameOutsideWindow(frame, w, h); said != "" {
				t.Fatalf("%dx%d: %s:\n%s", w, h, said, frame)
			}
			whole := strings.Contains(frame, "The window is too small") && strings.Contains(frame, "Make it larger, and Sextile goes on.")
			switch fits := w >= boxW && h >= boxH; {
			case fits && !whole:
				t.Fatalf("%dx%d: the box (%dx%d) fits, and the notice is not whole:\n%s", w, h, boxW, boxH, frame)
			case !fits && frame != "":
				t.Fatalf("%dx%d: smaller than the box (%dx%d), and something is printed:\n%s", w, h, boxW, boxH, frame)
			}
		}
	}
}
