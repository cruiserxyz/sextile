package screen

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// The end of the run: what the screen draws while the engine drains after a
// quit, and what a start the screen cannot make says (root it deep,
// Thread 6). Each frame is the one right after the message that decides it.

// frame is the screen as drawn, without colours.
func frame(m Model) string { return ansi.Strip(m.View()) }

// endFrame is one message of the quit and the frame right after it.
type endFrame struct {
	after string // the message, in words
	frame string
}

// quitAndDrain presses q and ends the program as its loop does: the engine
// closes, every answer still coming is delivered, then the engine's end. It
// returns the frame after each message, and fails unless the end is the
// program's quit.
func quitAndDrain(t *testing.T, m Model) (Model, []endFrame) {
	t.Helper()
	var frames []endFrame
	send := func(msg tea.Msg, words string) tea.Cmd {
		next, cmd := m.Update(msg)
		m = next.(Model)
		frames = append(frames, endFrame{words, frame(m)})
		return cmd
	}
	if send(keyMsg("q"), "q") == nil {
		t.Fatal("q gave the loop no command to close the engine")
	}
	m.eng.Close()
	send(engineClosedMsg{}, "the engine closed")
	for {
		msg, ok := m.eng.Next(context.Background())
		if !ok {
			break
		}
		send(msg, "an answer drained")
	}
	cmd := send(engineEndMsg{}, "the engine's end")
	if cmd == nil {
		t.Fatal("the engine's end did not end the program")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("the engine's end did not end the program")
	}
	return m, frames
}

// joining is the scratch session's start with every answer of the start in
// but the first chart's, whose run r holds.
func joining(t *testing.T, r *holdRunner) Model {
	t.Helper()
	h := open(t)
	m := New(offline(Options{Session: h, Now: func() time.Time { return restoreNow }, AskRunner: r}))
	m.width, m.height = 132, 40
	r.hold()
	for _, msg := range []tea.Msg{probedMsg{}, ephemerisMsg{}, prefsMsg{candidate: &berlinCity},
		atlasMsg{index: []location.Indexed{}}, objectsMsg{rows: restoreRegistry()}, aspectsMsg{rows: func() []aspect.RegistryAspect { _, a := registries(); return a }()}} {
		next, _ := m.Update(msg)
		m = next.(Model)
	}
	if m.st.Start() != state.Joining || r.count() != 1 {
		t.Fatalf("fixture: the start is %v with %d runs held, want joining with the first chart's", m.st.Start(), r.count())
	}
	return m
}

const nowRow = "~ Now  Sun Nov 29, 2026 13:00:00 +1 Berlin, DE"

// 1. A quit during the join. The first chart's run not begun: every frame
// to the end is the joining frame, the Chart panel's row empty. The run ended
// before the quit, its answer still to be taken: the joining frame until
// the answer is drained, then the chart drawn (the start ends with it), and
// that frame to the end.
func TestTheFramesWhileTheEngineDrainsAfterAQuitDuringTheJoin(t *testing.T) {
	t.Run("the first chart's run not begun", func(t *testing.T) {
		r := &holdRunner{}
		m := joining(t, r)
		before := frame(m)
		if strings.Contains(before, nowRow) {
			t.Fatal("fixture: the joining frame draws the chart")
		}
		m, frames := quitAndDrain(t, m)
		for _, f := range frames {
			if f.after == "an answer drained" {
				t.Errorf("an answer was drained: the run that never began answered")
			}
			if f.frame != before {
				t.Errorf("after %s the frame is not the joining frame:\n%s", f.after, f.frame)
			}
		}
		if m.st.Start() != state.Joining {
			t.Errorf("at the end the start is %v, want still joining", m.st.Start())
		}
	})
	t.Run("the first chart's run ended before the quit", func(t *testing.T) {
		r := &holdRunner{}
		m := joining(t, r)
		before := frame(m)
		r.release() // the run ends; its answer waits to be taken
		m, frames := quitAndDrain(t, m)
		var words []string
		for _, f := range frames {
			words = append(words, f.after)
		}
		if got := strings.Join(words, ", "); got != "q, the engine closed, an answer drained, the engine's end" {
			t.Fatalf("the quit went %s", got)
		}
		for i, f := range frames {
			drawn := strings.Contains(f.frame, nowRow)
			switch {
			case i < 2 && f.frame != before:
				t.Errorf("after %s the frame is not the joining frame:\n%s", f.after, f.frame)
			case i >= 2 && !drawn:
				t.Errorf("after %s the chart is not drawn:\n%s", f.after, f.frame)
			}
		}
		if frames[3].frame != frames[2].frame {
			t.Errorf("the engine's end changed the frame:\n%s", frames[3].frame)
		}
		if m.st.Start() != state.Ready {
			t.Errorf("at the end the start is %v, want ready", m.st.Start())
		}
	})
}
