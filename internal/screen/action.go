package screen

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/screen/ask"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
)

// An action is one input, minted where it enters Update (sextile-control
// workbench/sprints/the-large-log.md § 1): every ask it causes carries it,
// and so does an ask made while one of its answers is handled. The ask
// engine holds the action in force; the screen mints it and puts an answer's
// back.

// actedMsg is an answer as the engine hands it over: the row's message and
// the action of the want it answers.
// answerDroppedMsg is an answer fenced after it was decided: its reader came
// back with nothing to show.
type answerDroppedMsg struct{}

type actedMsg struct {
	msg    tea.Msg
	act    ask.Action
	ticket uint64 // the engine's hand-in (ask.Engine.HandIn)
}

// The titles of inputs that are not keys.
const (
	startTitle  = "Start"
	clickTitle  = "Click"
	pasteTitle  = "Paste"
	resizeTitle = "Window resized"
	clockTitle  = "Now moved"
	switchTitle = "Switch session"
	noKeyTitle  = "A key with no command"
)

// enter is msg as Update handles it: an answer puts its action back in
// force and is handled as its row's message; an input mints a new action.
func (m Model) enter(msg tea.Msg) tea.Msg {
	if a, ok := msg.(actedMsg); ok {
		m.eng.Act(a.act)
		// the answer as it stands now: one fenced since it was decided lands
		// not current, or not at all
		in, ok := m.eng.HandIn(a.ticket, a.msg)
		if !ok {
			return answerDroppedMsg{}
		}
		return in
	}
	if title, ok := m.inputTitle(msg); ok {
		m.eng.Mint(title)
	}
	return msg
}

// inputTitle is the plain title of an input, and false for a message that is
// not one (an answer, a timer that is the screen's own).
func (m Model) inputTitle(msg tea.Msg) (string, bool) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if msg.Paste {
			return pasteTitle, true
		}
		return m.keyTitle(msg), true
	case tea.MouseMsg:
		if msg.Action == tea.MouseActionPress {
			return clickTitle, true
		}
	case tea.WindowSizeMsg:
		return resizeTitle, true
	case nowTickMsg:
		return clockTitle, true
	case SwitchMsg:
		return switchTitle, true
	}
	return "", false
}

// keyTitle is what a key does where it is pressed, by the table in force: the
// binding's title, never the key itself. A key that completes a comma
// sequence is its command's title; the comma itself opens Commands.
func (m Model) keyTitle(k tea.KeyMsg) string {
	c, menu := m.barContext()
	if menu || k.String() == m.leader() {
		if !menu {
			return "Commands"
		}
		seq := append(append([]string(nil), m.st.Leader().Seq...), k.String())
		if out, id := c.Leader.Tree.Resolve(seq); out == keys.ResolveAction {
			if t := commandTitle(id); t != "" {
				return t
			}
		}
		return "Commands"
	}
	id := keys.MatchBinding(k, c.Table)
	for _, e := range c.Table {
		if e.ID == id && id != keys.BindingNone {
			if t := e.TitleFor(c); t != "" {
				return t
			}
		}
	}
	if top, ok := m.topPopup(); ok && id == keys.BindingNone {
		if d, ok := m.declared(top.p.Kind()); ok && d.Title != "" {
			return "Typing in " + d.Title
		}
		return "Typing"
	}
	return noKeyTitle
}

// commandTitle is the title of the command bound to id, "" for none.
func commandTitle(id keys.BindingID) string {
	for _, c := range keys.Commands() {
		if c.ID == id {
			return c.Title
		}
	}
	return ""
}
