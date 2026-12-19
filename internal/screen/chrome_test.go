package screen

import (
	"context"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"strings"
	"testing"
	"testing/synctest"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func press(m Model, k string) Model {
	var msg tea.KeyMsg
	switch k {
	case "tab":
		msg = tea.KeyMsg{Type: tea.KeyTab}
	case "shift+tab":
		msg = tea.KeyMsg{Type: tea.KeyShiftTab}
	case "right":
		msg = tea.KeyMsg{Type: tea.KeyRight}
	case "left":
		msg = tea.KeyMsg{Type: tea.KeyLeft}
	default:
		msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
	}
	next, _ := m.Update(msg)
	return next.(Model)
}

// Focus moves by digit, by Tab and the arrows both ways round the ring.
func TestFocusKeys(t *testing.T) {
	m := textScreen()
	for _, c := range []struct {
		key  string
		want PanelID
	}{
		{"3", PanelBodies}, {"3", PanelBodies}, {"1", PanelStatus}, {"4", PanelAspects}, {"2", PanelChart},
		{"tab", PanelBodies}, {"right", PanelAspects}, {"tab", PanelStatus},
		{"shift+tab", PanelAspects}, {"left", PanelBodies}, {"left", PanelChart},
	} {
		m = press(m, c.key)
		if got := m.focused(); got != c.want {
			t.Fatalf("after %s focus is on %s, want %s", c.key, got, c.want)
		}
	}
}

// A popup on top takes every key: focus keys move nothing under it.
func TestFocusKeysGoNowhereUnderAPopup(t *testing.T) {
	m := textScreen()
	next, _ := m.openKeybindings(false)
	m = next.(Model)
	if m = press(m, "3"); m.focused() != PanelChart {
		t.Fatal("a focus key moved focus under a popup")
	}
	next, _ = m.Update(tea.MouseMsg{X: 1, Y: 1, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if next.(Model).focused() != PanelChart {
		t.Fatal("a click moved focus under a popup")
	}
}

// A left click on a ring panel focuses it; a click elsewhere, another button
// or a release moves nothing. In a stacked layout focus moves the open pair.
func TestClickFocuses(t *testing.T) {
	m := textScreen()
	m.width, m.height = 80, 24
	click := func(m Model, id PanelID, b tea.MouseButton, a tea.MouseAction) Model {
		r := m.layout().rects[id]
		next, _ := m.Update(tea.MouseMsg{X: r.x + 1, Y: r.y, Action: a, Button: b})
		return next.(Model)
	}
	if got := click(m, PanelBodies, tea.MouseButtonLeft, tea.MouseActionRelease).focused(); got != PanelChart {
		t.Fatal("a release focused a panel")
	}
	if got := click(m, PanelBodies, tea.MouseButtonRight, tea.MouseActionPress).focused(); got != PanelChart {
		t.Fatal("the right button focused a panel")
	}
	m = click(m, PanelBodies, tea.MouseButtonLeft, tea.MouseActionPress)
	if m.focused() != PanelBodies {
		t.Fatal("a click on Bodies did not focus it")
	}
	if lay := m.layout(); lay.folded[PanelAspects] || !lay.folded[PanelChart] {
		t.Fatal("focus on Bodies did not open Bodies and Aspects at 80x24")
	}
	m = click(m, PanelStatus, tea.MouseButtonLeft, tea.MouseActionPress)
	if m.focused() != PanelStatus {
		t.Fatal("a click on the folded Status line did not focus it")
	}
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "[1] Status") || !strings.Contains(view, m.sessionLine()) {
		t.Fatalf("the Status panel does not show its line:\n%s", view)
	}
}

// The folded Status line ends in the session line; the folded Chart line
// names the chart under the cursor and its position.
func TestFoldedLines(t *testing.T) {
	m := press(textScreen(), "3")
	m.width, m.height = 80, 24
	lines := strings.Split(ansi.Strip(m.View()), "\n")
	if !strings.HasPrefix(lines[0], "╶─[1] Status") || !strings.HasSuffix(strings.TrimRight(lines[0], " "), m.sessionLine()+"─╴") {
		t.Fatalf("the folded Status line: %q", lines[0])
	}
	if !strings.HasPrefix(lines[1], "╶─[2] Chart · Now") || !strings.Contains(lines[1], "1 of 1─╴") {
		t.Fatalf("the folded Chart line: %q", lines[1])
	}
}

// The key bar is the old screen's, less the content keys while the focused
// panel's surface waits (decision 0035): Enter stays on the Chart panel,
// which waits for nothing, and leaves Bodies while it waits.
func TestKeyBarDropsContentKeysWhileWaiting(t *testing.T) {
	bar := func(m Model) string {
		lines := strings.Split(ansi.Strip(m.View()), "\n")
		return lines[len(lines)-1]
	}
	m := wantText(textScreen(), 1)
	if b := bar(m); !strings.Contains(b, "<enter>") || !strings.Contains(b, "Quit: q") {
		t.Fatalf("the Chart panel's bar: %q", b)
	}
	m = press(m, "3")
	if b := bar(m); strings.Contains(b, "<enter>") || !strings.Contains(b, "Focus panel: 1-4") {
		t.Fatalf("Bodies waiting: %q", b)
	}
	m = answer(m, 1, false, chartOf(sun, moon))
	if b := bar(m); !strings.Contains(b, "<enter>") {
		t.Fatalf("Bodies landed: %q", b)
	}
}

// The window is titled "Sextile" first thing.
func TestWindowTitle(t *testing.T) {
	if first := New(Options{}).startCmds()[0](); first != tea.SetWindowTitle("Sextile")() {
		t.Fatalf("the start's first command gives %#v, not the title", first)
	}
}

// The settings file's colours: a palette number or #rrggbb is taken, anything
// else is one note and the default kept.
func TestDisplayColours(t *testing.T) {
	m := New(Options{Settings: settingsOf(t, "[colours]\nfocus = 10\ncursor_row = \"#1f6f6f\"\n")})
	m = m.applySettings(m.opt.Settings)
	if m.style().FocusColourName != "10" || m.style().CursorRowColourName != "#1f6f6f" || len(m.Reports()) != 0 {
		t.Fatalf("good colours: %+v %q", m.style(), m.Reports())
	}
	m = New(Options{Settings: settingsOf(t, "[colours]\nfocus = 256\ncursor_row = \"teal\"\n")})
	m = m.applySettings(m.opt.Settings)
	if m.style().FocusColourName != "" || m.style().CursorRowColourName != "" || len(m.Reports()) != 2 {
		t.Fatalf("bad colours: %+v %q", m.style(), m.Reports())
	}
}

// q is a global command, routed: under a popup or in a line being typed it is
// not a quit. Ctrl+C quits from anywhere.
func TestQIsRoutedCtrlCIsNot(t *testing.T) {
	saveForm := press(press(textScreen(), ","), "s")
	if len(saveForm.st.Popups()) != 1 || saveForm.st.Popups()[0].Kind != "save" {
		t.Fatalf("the save form did not open: %+v", saveForm.st.Popups())
	}
	under := map[string]Model{"the save form": saveForm}
	for _, l := range typingLines {
		under[l.name] = l.open(t).model()
	}
	for under, m := range under {
		next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
		if cmd != nil {
			t.Fatalf("q under %s started a command (a quit)", under)
		}
		if _, cmd = next.(Model).Update(tea.KeyMsg{Type: tea.KeyCtrlC}); cmd == nil {
			t.Fatalf("ctrl+c under %s did not quit", under)
		}
	}
	if _, cmd := textScreen().Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")}); cmd == nil {
		t.Fatal("q on the main screen did not quit")
	}
}

// Quit takes in what the engine still holds. A reader may have taken an
// answer and not delivered it: the quit, driven as far as it goes, must stall
// and not end the program until that answer is applied. And an answer queued
// with no reader out is drained and applied before the program ends.
func TestQuitTakesInQueuedAnswers(t *testing.T) {
	answer := func(context.Context) (chartFrame, error) { return chartFrame{Result: chartOf(sun, moon)}, nil }

	m := textScreen()
	m = wantText(m, m.text.Want(textQuestion{at: 1}, answer))
	m, reader := m.listen()
	held := reader() // taken from the queue, not yet delivered
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	m = next.(Model)
	for range 20 {
		if cmd == nil {
			break
		}
		msg := cmd()
		if _, quit := msg.(tea.QuitMsg); quit {
			t.Fatal("the program ended with an answer still out")
		}
		next, cmd = m.Update(msg)
		m = next.(Model)
	}
	next, cmd = m.Update(held)
	if m = untilQuit(t, next.(Model), cmd); m.st.Start() != state.Ready {
		t.Fatal("an answer out at quit was not applied")
	}

	synctest.Test(t, func(t *testing.T) {
		m := textScreen()
		m = wantText(m, m.text.Want(textQuestion{at: 1}, answer))
		synctest.Wait() // the run has ended: its answer is queued, no reader out
		if m = quit(t, m); m.st.Start() != state.Ready {
			t.Fatal("an answer queued at quit was not applied")
		}
	})
}
