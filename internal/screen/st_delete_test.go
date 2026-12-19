package screen

import (
	"io"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// st sends Delete as `ESC [P`. The message is captured from Bubble Tea's own
// input reader, not built by hand, so the test sees exactly what the program
// receives in that terminal; Delete must remove the chart under the cursor
// from it (old slot_list_test.go TestDelFromStRemovesTheFocusedSlot).
func TestDeleteFromStRemovesTheChart(t *testing.T) {
	msg := readOneInputMsg(t, "\x1b[P")
	d, _ := removeScreen(t, annaPlain)
	d.cursorOn("Anna")
	d.send(msg).settle()
	if top, ok := d.m.topPopup(); ok {
		t.Fatalf("a question opened for a chart with nothing set up: %v", top.p.Kind())
	}
	if chartAt(d, "Anna") >= 0 {
		t.Fatalf("after st's Delete (%T %v) the chart is still on the panel", msg, msg)
	}
}

// readOneInputMsg runs a throwaway Bubble Tea program on the given input bytes
// and returns the first message its input reader produced.
func readOneInputMsg(t *testing.T, input string) tea.Msg {
	t.Helper()
	rec := &firstMsg{}
	p := tea.NewProgram(rec, tea.WithInput(strings.NewReader(input)),
		tea.WithOutput(io.Discard), tea.WithoutRenderer(), tea.WithoutSignals())
	if _, err := p.Run(); err != nil {
		t.Fatalf("reading %q: %v", input, err)
	}
	if rec.msg == nil {
		t.Fatalf("Bubble Tea produced no message for %q", input)
	}
	return rec.msg
}

type firstMsg struct{ msg tea.Msg }

func (f *firstMsg) Init() tea.Cmd { return nil }
func (f *firstMsg) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg.(type) {
	case tea.WindowSizeMsg:
		return f, nil
	}
	if f.msg == nil {
		f.msg = msg
	}
	return f, tea.Quit
}
func (f *firstMsg) View() string { return "" }
