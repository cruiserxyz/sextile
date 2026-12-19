package screen

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// No popup replaces itself with a value of another kind: a popup's own next
// value (its key's answer, popupKey; a landing for it, setPopup) is always of
// the kind it was opened as, so the statechart, told only of an Open, a
// Replace and a Close, names every open popup's kind. Every declared popup is
// opened by its opener and handed the keys a user would press in it; after
// each key, every popup on the stack is the statechart's, at the same place,
// of the same kind, and the popup opened keeps its kind while it is open.
func TestNoPopupReplacesItselfWithAnotherKind(t *testing.T) {
	keysPressed := []tea.KeyMsg{
		keyMsg("down"), keyMsg("up"), keyMsg("right"), keyMsg("left"), keyMsg("tab"),
		keyMsg(" "), runes("a"), keyMsg("backspace"), enterKey, escKey,
	}
	for _, d := range production() {
		t.Run(string(d.Kind), func(t *testing.T) {
			w := openerOf(t, d.Kind)
			top, ok := w.model().topPopup()
			if !ok || top.p.Kind() != d.Kind {
				t.Fatalf("the opener of %q leaves %v open", d.Kind, kinds(w.model()))
			}
			for _, k := range keysPressed {
				w.press(k)
				m := w.model()
				if len(m.popups) != len(m.st.Popups()) {
					t.Fatalf("after %q the screen holds %d popups, the statechart %v", k.String(), len(m.popups), kinds(m))
				}
				for i, p := range m.stack() {
					if s := m.st.Popups()[i]; p.p == nil || p.p.Kind() != s.Kind {
						t.Fatalf("after %q popup %d (invocation %d) holds %v, the statechart's %q", k.String(), i, s.Invocation, p.p, s.Kind)
					}
				}
				if !m.isOpen(top.inv) {
					break // the key closed it
				}
				if got := m.popups[top.inv].Kind(); got != d.Kind {
					t.Fatalf("after %q the popup opened as %q is %q", k.String(), d.Kind, got)
				}
			}
		})
	}
}
