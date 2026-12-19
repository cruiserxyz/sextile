package sessions

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/store"
)

var (
	enter = tea.KeyMsg{Type: tea.KeyEnter}
	down  = tea.KeyMsg{Type: tea.KeyDown}
	ctrlD = tea.KeyMsg{Type: tea.KeyCtrlD}
	ctrlR = tea.KeyMsg{Type: tea.KeyCtrlR}
)

func runes(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

// fake is the store's calls as a test holds them.
type fake struct {
	infos   []store.SessionInfo
	listErr error
	deleted []string
	renamed []string
	rename  error
}

func (f *fake) config() Config {
	return Config{
		Ident: func(s string) string { return "“" + s + "”" },
		List:  func() ([]store.SessionInfo, error) { return slices.Clone(f.infos), f.listErr },
		Delete: func(id string) (string, error) {
			f.deleted = append(f.deleted, id)
			return "~/.local/share/sextile/sessions/.trash/" + id, nil
		},
		Rename: func(id, name string) error {
			if f.rename != nil {
				return f.rename
			}
			f.renamed = append(f.renamed, id+"="+name)
			return nil
		},
	}
}

func twoSessions() *fake {
	left := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	return &fake{infos: []store.SessionInfo{
		{Identity: "s_anna", Name: "Anna 2026", Left: left, Charts: 2},
		{Identity: store.ScratchIdentity, Left: left.Add(-time.Hour), Charts: 1},
		{Identity: "s_broken", Unreadable: true},
	}}
}

// opened is the list as <leader> e pushes it.
func opened(t *testing.T, c Config) list {
	t.Helper()
	a := &door.Act{}
	c.open(door.Facts{}, a)
	ops := a.Ops()
	if len(ops) != 1 {
		t.Fatalf("open did %v", ops)
	}
	return ops[0].(door.PushOp).Popup.(list)
}

// press is one key to p, with what it asked of the screen.
func press(p door.Popup, k tea.KeyMsg) (door.Popup, []door.Op) {
	a := &door.Act{}
	p = p.Update(door.Facts{}, 7, k, a)
	return p, a.Ops()
}

// The list's first row is a new session; the sessions follow as the store
// orders them, one that cannot be read included.
func TestTheListStartsWithANewSession(t *testing.T) {
	l := opened(t, twoSessions().config())
	var got []string
	for _, r := range l.rows {
		n, _ := l.rowText(r)
		got = append(got, n)
	}
	if want := []string{RowNew, "Anna 2026", "scratch", "s_broken"}; !slices.Equal(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
	if _, f := l.rowText(l.rows[3]); f != "could not be read" {
		t.Errorf("the unreadable row says %q", f)
	}
}

// Enter on the new row switches to a fresh session; on a session, to it; on
// one that cannot be read, nothing.
func TestEnterSwitches(t *testing.T) {
	l := opened(t, twoSessions().config())
	if _, ops := press(l, enter); !slices.Equal(ops, []door.Op{door.SwitchOp{Identity: door.NewSession}}) {
		t.Errorf("enter on the new row did %v", ops)
	}
	p, _ := press(l, down)
	if _, ops := press(p, enter); !slices.Equal(ops, []door.Op{door.SwitchOp{Identity: "s_anna"}}) {
		t.Errorf("enter on Anna did %v", ops)
	}
	p, _ = press(p, down)
	p, _ = press(p, down)
	if _, ops := press(p, enter); len(ops) != 0 {
		t.Errorf("enter on an unreadable session did %v", ops)
	}
}

// Delete asks first; Yes moves the session to the trash, says where, and
// reads the list again. Scratch has no delete, and the foot says why.
func TestDeleteAsksThenMovesToTheTrash(t *testing.T) {
	f := twoSessions()
	l := opened(t, f.config())
	p, _ := press(l, down)
	p, ops := press(p, ctrlD)
	if len(ops) != 1 || len(f.deleted) != 0 {
		t.Fatalf("ctrl+d did %v, deleted %v", ops, f.deleted)
	}
	q := ops[0].(door.PushOp).Popup
	if q.Kind() != KindDelete {
		t.Fatalf("ctrl+d pushed %s", q.Kind())
	}
	_, ops = press(q, runes("y"))
	if !slices.Equal(f.deleted, []string{"s_anna"}) {
		t.Fatalf("deleted %v", f.deleted)
	}
	var said []string
	replaced := false
	for _, o := range ops {
		switch o := o.(type) {
		case door.SayOp:
			said = append(said, o.Say.Line)
		case door.ReplaceOp:
			replaced = o.Invocation == 7
		}
	}
	if len(said) != 2 || said[0] != "session “Anna 2026” was moved to the trash" || !strings.Contains(said[1], ".trash/s_anna") {
		t.Errorf("said %q", said)
	}
	if !replaced {
		t.Errorf("the list was not read again: %v", ops)
	}
	p, _ = press(p, down)
	p, ops = press(p, ctrlD)
	if len(ops) != 0 || p.(list).foot != "Scratch is not deleted." {
		t.Errorf("ctrl+d on scratch did %v, foot %q", ops, p.(list).foot)
	}
}

// No on the question deletes nothing.
func TestDeleteNoKeepsTheSession(t *testing.T) {
	f := twoSessions()
	p, _ := press(opened(t, f.config()), down)
	_, ops := press(p, ctrlD)
	press(ops[0].(door.PushOp).Popup, runes("n"))
	if len(f.deleted) != 0 {
		t.Errorf("No deleted %v", f.deleted)
	}
}

// Rename names another session through the store; a name in use is refused
// in the line, which stays open, and nothing is written.
func TestRenameRefusesANameInUse(t *testing.T) {
	f := twoSessions()
	p, _ := press(opened(t, f.config()), down)
	_, ops := press(p, ctrlR)
	n := ops[0].(door.PushOp).Popup
	if n.Kind() != KindName || n.(name).typed() != "Anna 2026" {
		t.Fatalf("ctrl+r pushed %s holding %q", n.Kind(), n.(name).typed())
	}
	f.rename = store.ErrNameTaken
	n, ops = press(n, enter)
	if len(ops) != 0 || n.(name).refusal != "Another session has that name." {
		t.Fatalf("a taken name did %v, refusal %q", ops, n.(name).refusal)
	}
	f.rename = nil
	n, _ = press(n, runes("!"))
	if n.(name).refusal != "" {
		t.Error("typing kept the refusal")
	}
	_, ops = press(n, enter)
	if !slices.Equal(f.renamed, []string{"s_anna=Anna 2026!"}) {
		t.Errorf("renamed %v", f.renamed)
	}
	closed := slices.ContainsFunc(ops, func(o door.Op) bool { c, ok := o.(door.CloseOp); return ok && c.Invocation == 7 })
	listed := slices.ContainsFunc(ops, func(o door.Op) bool { r, ok := o.(door.ReplaceOp); return ok && r.Invocation == 7 })
	if !closed || !listed {
		t.Errorf("the line did not close and read the list again: %v", ops)
	}
	if !slices.ContainsFunc(ops, func(o door.Op) bool {
		s, ok := o.(door.SayOp)
		return ok && s.Say.Line == "session named “Anna 2026!”"
	}) {
		t.Errorf("the rename was not said: %v", ops)
	}
}

// A list that cannot be read keeps the new session's row and says why.
func TestAListNotReadSaysWhy(t *testing.T) {
	f := &fake{listErr: errors.New("permission denied")}
	l := opened(t, f.config())
	if len(l.rows) != 1 || l.rows[0].kind != rowNew || !strings.Contains(l.foot, "permission denied") {
		t.Errorf("rows %v, foot %q", l.rows, l.foot)
	}
}

// A session open in another window is not deleted, and the Log says so in
// plain words.
func TestADeleteRefusedByAnotherWindowSaysSo(t *testing.T) {
	f := twoSessions()
	c := f.config()
	c.Delete = func(string) (string, error) { return "", &store.LockHeldError{PID: 4242} }
	p, _ := press(opened(t, c), down)
	_, ops := press(p, ctrlD)
	_, ops = press(ops[0].(door.PushOp).Popup, runes("y"))
	if !slices.ContainsFunc(ops, func(o door.Op) bool {
		s, ok := o.(door.SayOp)
		return ok && s.Say.Error && s.Say.Line == "session “Anna 2026” was not deleted, it is open in another window"
	}) {
		t.Errorf("the refusal was not said plainly: %v", ops)
	}
}
