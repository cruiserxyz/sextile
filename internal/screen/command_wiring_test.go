package screen

import (
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
)

// The wiring every feature of Sprint I stands on: a command's Ctrl key runs
// it by its id behind its gate, a feature's own key is gated as its row is,
// and a popup gets its style, its blocked commands and its key bar through
// the door's interfaces, whatever its type.

const kindProbe state.PopupKind = "probe"

// probe is a popup a feature pushes: it draws what it was lent.
type probe struct{ lent door.Lent }

func (probe) Kind() state.PopupKind { return kindProbe }
func (probe) Over() bool            { return false }
func (probe) Listed() bool          { return true }
func (p probe) Update(_ door.Facts, inv uint64, k tea.KeyMsg, t *door.Act) door.Popup {
	if k.Type == tea.KeyEsc {
		t.Close(inv)
	}
	return p
}

func (p probe) Box(door.Facts, int, int) string {
	var b strings.Builder
	b.WriteString("PROBE")
	if p.lent.Style != nil {
		b.WriteString(" styled")
	}
	if p.lent.Blocked != nil {
		b.WriteString(" save:" + p.lent.Blocked(keys.BindingSaveChart))
	}
	return b.String()
}

func (p probe) Lend(l door.Lent) door.Popup {
	p.lent = l
	return p
}

func (probe) KeyBar(main keys.Context) keys.Context {
	return keys.Context{Owner: keys.OwnerKeybindings, Style: main.Style, Leader: main.Leader, Table: keys.TitledLocal([]keys.BindingEntry{
		{ID: keys.BindingClose, Binding: key.NewBinding(key.WithKeys("esc")), Title: "Probe done", BarKey: "esc", Bar: true, Pinned: true},
	})}
}

// commandFeature is a feature with one command: id, reached by key when key
// is not "", that pushes the probe. It takes the place of Save, whose id the
// tests give it.
func commandFeature(id keys.BindingID, key string) door.Feature {
	return door.Feature{Name: "save", Commands: []door.Command{{Key: key, ID: id, Run: func(_ door.Facts, t *door.Act) {
		t.Push(probe{})
	}}}, Popups: []door.PopupDecl{{Kind: kindProbe, Leave: door.Close}}}
}

func probeOpen(m Model) bool {
	top, ok := m.topPopup()
	return ok && top.p.Kind() == kindProbe
}

func TestACommandsCtrlKeyRunsItBehindItsGate(t *testing.T) {
	sessionSandbox(t)
	m := New(offline(Options{Unlisted: []door.Feature{commandFeature(keys.BindingSaveChart, "")}}))
	m.width, m.height = 132, 40

	// No city yet: Save is blocked, and its Ctrl key does nothing.
	m, _ = keysIn(t, m, "ctrl+s")
	if probeOpen(m) {
		t.Fatal("ctrl+s ran Save while it is blocked (no city)")
	}

	m = setUp(t, m)
	if why := m.blocked(keys.BindingSaveChart); why != "" {
		t.Fatalf("Save is blocked on Now: %q", why)
	}
	m, _ = keysIn(t, m, "ctrl+s")
	if !probeOpen(m) {
		t.Fatal("ctrl+s did not run Save's command by its id")
	}
}

func TestAFeaturesOwnKeyIsGatedAsItsRow(t *testing.T) {
	sessionSandbox(t)
	m := New(offline(Options{Unlisted: []door.Feature{commandFeature(keys.BindingSaveChart, "!")}}))
	m.width, m.height = 132, 40
	m, _ = keysIn(t, m, "!")
	if probeOpen(m) {
		t.Fatal("the feature's own key ran Save while its row is blocked (no city)")
	}
	m = setUp(t, m)
	m, _ = keysIn(t, m, "!")
	if !probeOpen(m) {
		t.Fatal("the feature's own key did not run its command once nothing blocks it")
	}
}

func TestAPopupIsLentItsStyleAndKeyBarThroughTheDoor(t *testing.T) {
	sessionSandbox(t)
	m := New(offline(Options{Unlisted: []door.Feature{commandFeature(keys.BindingSaveChart, "")}}))
	m.width, m.height = 132, 40
	m = setUp(t, m)
	m, _ = keysIn(t, m, "ctrl+s")
	if !probeOpen(m) {
		t.Fatal("the probe did not open")
	}
	box := m.overlay(strings.TrimSuffix(strings.Repeat(strings.Repeat(" ", m.width)+"\n", m.height), "\n"))
	if !strings.Contains(box, "PROBE styled save:") {
		t.Errorf("the probe was not lent the screen's style and gate: %q", box)
	}
	if bar := m.keyBar(); !strings.Contains(bar, "Probe done") {
		t.Errorf("the key bar is not the probe's own: %q", bar)
	}
	// Keybindings opened over it lists the probe's keys first.
	m, _ = keysIn(t, m, "?")
	top, _ := m.topPopup()
	kb, ok := top.p.(kbPopup)
	if !ok {
		t.Fatalf("? over the probe opened %v", top.p.Kind())
	}
	if len(kb.st.Matches) == 0 || kb.st.Matches[0].Desc != "Probe done" {
		t.Errorf("Keybindings over the probe does not list its keys first: %+v", kb.st.Matches[:min(3, len(kb.st.Matches))])
	}
}
