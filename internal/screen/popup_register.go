package screen

import (
	tea "github.com/charmbracelet/bubbletea"
	"maps"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
)

// The register of popups: every popup the screen can show is declared, by
// its feature (door.Feature.Popups) or here for the core's own, and install
// is the one way a popup's value reaches the stack. What a declaration says
// decides what `q` does (decisions 0084, 0085) and holds UI rule B4.

// corePopups are the popups the core opens itself.
var corePopups = []door.PopupDecl{
	{Kind: kindKeybindings, Title: dialog.TitleKeybindings, Input: door.FilterInput, Leave: door.Close},
	{Kind: kindOpenChart, Title: dialog.TitleOpenChart, Input: door.FilterInput, Leave: door.Cancel},
	{Kind: kindChartTitle, Title: dialog.TitleNameChart, Input: door.TextInput, Leave: door.Cancel},
	{Kind: kindPoolChanged, Leave: door.Cancel},
}

// register is every declared popup: the core's, then each feature's.
func (m Model) register() []door.PopupDecl {
	out := append([]door.PopupDecl{}, corePopups...)
	for _, f := range m.features() {
		out = append(out, f.Popups...)
	}
	return out
}

// declared is the declaration of kind k, false when nothing declared it.
func (m Model) declared(k state.PopupKind) (door.PopupDecl, bool) {
	for _, d := range m.register() {
		if d.Kind == k {
			return d, true
		}
	}
	return door.PopupDecl{}, false
}

// onTop is install's invocation for a popup opened anew.
const onTop = ^uint64(0)

// install puts p on the stack: on top as a new invocation when inv is onTop,
// else in place of the open popup inv (nothing when inv is closed). A value
// of another kind than the one it replaces is a Replace in the statechart; a
// popup's next value of its own kind changes nothing there. A popup nothing
// declared is refused: the stack stays as it is.
func (m Model) install(inv uint64, p door.Popup) Model {
	if _, ok := m.declared(p.Kind()); !ok {
		return m
	}
	if inv == onTop {
		m.st, _ = state.Step(m.st, state.Open{Kind: p.Kind()})
		inv = m.st.Popups()[len(m.st.Popups())-1].Invocation
	} else if old, ok := m.popups[inv]; !ok {
		return m
	} else if old.Kind() != p.Kind() {
		m.st, _ = state.Step(m.st, state.Replace{Invocation: inv, Kind: p.Kind()})
	}
	m.popups = maps.Clone(m.popups)
	if m.popups == nil {
		m.popups = map[uint64]door.Popup{}
	}
	m.popups[inv] = p
	return m
}

// popupKeyFor is the key the popup on top is handed: `q` is Esc where
// letters type nothing (decision 0084); anywhere else it is the key itself.
func (m Model) popupKeyFor(top openPopup, msg tea.KeyMsg) tea.KeyMsg {
	if d, ok := m.declared(top.p.Kind()); ok && d.Input == door.NoInput && msg.String() == "q" {
		return tea.KeyMsg{Type: tea.KeyEsc}
	}
	return msg
}
