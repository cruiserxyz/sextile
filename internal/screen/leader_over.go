package screen

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
)

// popupTwins are the leader's letters over popup top, as the old screen's
// twinsOver (play c4607bad leader.go): each entry of its key bar that acts now
// and has a Ctrl+letter key is run by the leader then that letter, and the
// comma menu names it with the entry's own word (`, r` renames in the chart
// list). A popup that types text takes the leader key as text and has none.
func (m Model) popupTwins(top openPopup) []keys.Twin {
	if d, ok := m.declared(top.p.Kind()); ok && d.Input == door.TextInput {
		return nil
	}
	b, ok := m.live(top.p).(door.Barred)
	if !ok {
		return nil
	}
	c := b.KeyBar(keys.Context{Owner: keys.OwnerMain, Style: m.style()})
	var out []keys.Twin
	for _, e := range c.Table {
		if e.When != nil && !e.When(c) {
			continue
		}
		for _, k := range e.Binding.Keys() {
			if letter, ok := keys.CtrlLetter(k); ok {
				out = append(out, keys.Twin{Letter: letter, Key: k, Word: strings.ToLower(e.TitleFor(c))})
			}
		}
	}
	return out
}

// leaderOverPopup is the key after the leader pressed over a popup
// (state.Leader.Over): the leader ends; a letter of the popup's twins runs its
// Ctrl key in the popup, and any other key, Esc included, does nothing.
func (m Model) leaderOverPopup(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	over := m.st.Leader().Over
	m.st, _ = state.Step(m.st, state.LeaderClear{})
	top, ok := m.topPopup()
	if !ok || top.inv != over {
		return m, nil
	}
	for _, tw := range m.popupTwins(top) {
		if tw.Letter == msg.String() {
			return m.popupKey(top, ctrlKey(tw.Letter))
		}
	}
	return m, nil
}

// ctrlKey is the key message of Ctrl and letter, a to z.
func ctrlKey(letter string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyCtrlA + tea.KeyType(letter[0]-'a')}
}
