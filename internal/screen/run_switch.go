package screen

import (
	"errors"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/store"
)

// A switch to another session is a quit and a start (sextile-control
// workbench/sprints/sessions.md § 2): the screen leaves its session and ends,
// and the launcher starts a new screen on the chosen one. While Leaving no
// input does work; what is owed (a writer's run, an answer not yet applied)
// still comes in and is applied; then the session is written, and only a
// committed write ends the run. Anything else cancels the switch and the
// screen runs on, saying why.

// SwitchMsg asks the screen to leave its session for another, by identity.
type SwitchMsg struct{ Identity string }

// startNoticeMsg gives the start's notice (Options.SwitchRefused, or
// Options.StartNote, which the Log holds too).
type startNoticeMsg struct {
	text string
	log  bool
}

// switchWait is how long leaving waits for what is owed before it gives up.
const switchWait = 5 * time.Second

// switchOverMsg is the end of switch gen's wait.
type switchOverMsg struct{ gen uint64 }

// SwitchTo is the session the run ended to switch to: "" when it did not end
// for a switch.
func (m Model) SwitchTo() string {
	if m.st.End() != state.Ended {
		return ""
	}
	return m.st.SwitchTo()
}

// inputClosed says no input does work: a quit or a switch began.
func (m Model) inputClosed() bool { return m.st.End() != state.Running }

// isLeaving says a switch is waiting for what is owed, or writing.
func (m Model) isLeaving() bool { return m.st.End() == state.Leaving }

// beginSwitch starts leaving for identity, with its wait's timer.
func (m Model) beginSwitch(identity string) (tea.Model, tea.Cmd) {
	if m.st.End() != state.Running {
		return m, nil // a second switch, or one after a quit, changes nothing
	}
	following := state.WheelPublishes(m.st)
	m.st, _ = state.Step(m.st, state.Switch{Identity: identity})
	if !m.isLeaving() {
		return m, nil
	}
	if following {
		m = m.closePreview() // the statechart closed the wheel with the switch
	}
	m.switchGen++
	gen := m.switchGen
	return m, longTimer(m.opt.Wait, switchWait, func(time.Time) tea.Msg { return switchOverMsg{gen: gen} })
}

// onSwitchOver cancels a switch whose wait ended with something still owed.
func (m Model) onSwitchOver(msg switchOverMsg) (Model, tea.Cmd) {
	if !m.isLeaving() || msg.gen != m.switchGen {
		return m, nil
	}
	return m.switchCancelled("Not switched: work on this session did not finish in time.")
}

// switchCancelled cancels the switch with a notice, and has Now catch up
// with the clock at once: a minute that turned while leaving moved nothing.
func (m Model) switchCancelled(notice string) (Model, tea.Cmd) {
	m.st, _ = state.Step(m.st, state.SwitchCancelled{})
	gen := m.nowTickGen
	return m.notify(notice), func() tea.Msg { return nowTickMsg{gen: gen} }
}

// rootCause is the innermost error of err: the cause in the system's words.
func rootCause(err error) error {
	for {
		next := errors.Unwrap(err)
		if next == nil {
			return err
		}
		err = next
	}
}

// cancelSwitch ends a switch still leaving, without a word: a quit from
// outside takes over.
func (m Model) cancelSwitch() Model {
	if m.isLeaving() {
		m.st, _ = state.Step(m.st, state.SwitchCancelled{})
	}
	return m
}

// leave finishes a switch once nothing is owed: no run, no answer waiting, no
// reader out. Then the session is written; a committed write ends the run and
// closes the engine, a failed one cancels the switch.
func (m Model) leave() (Model, tea.Cmd) {
	if !m.isLeaving() {
		return m, nil
	}
	if m.eng.Pending() > 0 {
		return m, nil // keepListening keeps a reader out for it
	}
	if m.readers > 0 {
		// The reader out waits for nothing now: stopped, it says so, and the
		// leave goes on from there.
		if m.stopReader != nil {
			m.stopReader()
		}
		return m, nil
	}
	if m.opt.Session != nil {
		if err := writeSessionAtQuit(m.opt.Session, m.sessionToWrite()); err != nil {
			return m.switchCancelled("Not switched: this session could not be written (" + cleanControls(rootCause(err).Error()) + ").")
		}
	}
	m.st, _ = state.Step(m.st, state.SwitchWritten{})
	e := m.eng
	return m, func() tea.Msg {
		e.Close()
		return tea.QuitMsg{}
	}
}

// switchRefusedWords is the notice of a switch whose chosen session could not
// be opened: short, so the footer shows the cause whole.
func switchRefusedWords(err error) string {
	var oe *store.OpenError
	if errors.As(err, &oe) {
		switch oe.Kind {
		case store.OpenHeld:
			return "Not switched: another Sextile window holds that session."
		case store.OpenGone:
			return "Not switched: that session is no longer there."
		}
	}
	return "Not switched: that session cannot be opened (" + cleanControls(rootCause(err).Error()) + ")."
}
