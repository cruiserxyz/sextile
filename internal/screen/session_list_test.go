package screen

import (
	tea "github.com/charmbracelet/bubbletea"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/screen/features/sessions"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/store"
)

// otherSession makes a session beside scratch, named name, and lets it go.
func otherSession(t *testing.T, name string) string {
	t.Helper()
	h, err := store.NewSession(store.ChartsDir())
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	h.SetClock(testClock)
	if err := h.Rename(name); err != nil {
		t.Fatal(err)
	}
	return h.Identity()
}

// listOpen is the restored screen with the sessions list open over it.
func listOpen(t *testing.T) (*driver, string) {
	t.Helper()
	twoCharts(t)
	anna := otherSession(t, "Anna 2026")
	d := startRestored(t).settle()
	d.send(runes(",")).send(runes("e")).settle()
	if top := d.m.st.Popups(); len(top) != 1 || top[0].Kind != sessions.KindList {
		t.Fatalf("<leader> e opened %+v", top)
	}
	return d, anna
}

// beside is scratch with one session beside it, Anna's, and the sessions
// list open: the world the popup rules open it in.
func beside(t *testing.T) *driver {
	t.Helper()
	sessionSandbox(t)
	otherSession(t, "Anna 2026")
	d := startRestored(t)
	d.send(runes(",")).send(runes("e")).settle()
	if top := d.m.st.Popups(); len(top) != 1 || top[0].Kind != sessions.KindList {
		t.Fatalf("<leader> e opened %+v", top)
	}
	return d
}

// Another session's `left:` is the screen's frozen time, not the real clock's:
// two screens built a minute apart list it alike (the popup register's q and
// Esc compare two).
func TestAnotherSessionIsLeftAtTheScreensTime(t *testing.T) {
	sessionSandbox(t)
	otherSession(t, "Anna 2026")
	infos, err := store.ListSessions()
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range infos {
		if in.Name == "Anna 2026" {
			if !in.Left.Equal(restoreNow) {
				t.Errorf("Anna 2026 left at %v, the screen's time is %v", in.Left, restoreNow)
			}
			return
		}
	}
	t.Fatalf("Anna 2026 is not listed among %d sessions", len(infos))
}

// <leader> e shows the sessions: a new one first, the open one saved under a
// name (scratch has none of its own), then every session, the open one
// marked; on the screen.
func TestTheSessionsListIsOnTheScreen(t *testing.T) {
	d, _ := listOpen(t)
	v := ansi.Strip(d.m.View())
	for _, want := range []string{sessions.TitleList, sessions.RowNew, sessions.RowSaveAs, "scratch (this window)", "Anna 2026"} {
		if !strings.Contains(v, want) {
			t.Errorf("the list lacks %q:\n%s", want, v)
		}
	}
}

// Enter on another session begins the switch to it, as S2's switch; on the
// open one it closes the list.
func TestEnterOnASessionSwitchesToIt(t *testing.T) {
	d, anna := listOpen(t)
	// the new session's row, scratch's save row, then the sessions as the
	// clock ordered them
	d.send(keyMsg("down")).send(keyMsg("down")).send(keyMsg("enter"))
	if d.m.st.End() == state.Running {
		if len(d.m.st.Popups()) != 0 {
			t.Fatal("enter on the open session did not close the list")
		}
		d.send(runes(",")).send(runes("e")).settle()
		d.send(keyMsg("down")).send(keyMsg("down")).send(keyMsg("down")).send(keyMsg("enter"))
	}
	if d.m.st.End() == state.Running || d.m.st.SwitchTo() != anna {
		t.Fatalf("enter on Anna: end %v, to %q, want %q", d.m.st.End(), d.m.st.SwitchTo(), anna)
	}
}

// unnamedOpen is the screen on a new, unnamed session, Anna's beside it,
// with the sessions list open.
func unnamedOpen(t *testing.T) *driver {
	t.Helper()
	sessionSandbox(t)
	otherSession(t, "Anna 2026")
	h, err := store.NewSession(store.ChartsDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	h.SetClock(testClock)
	d := startOn(t, h, nil)
	d.send(runes(",")).send(runes("e")).settle()
	if v := ansi.Strip(d.m.View()); !strings.Contains(v, sessions.RowSaveAs) || !strings.Contains(v, "unnamed session (this window)") {
		t.Fatalf("the list on an unnamed session:\n%s", v)
	}
	return d
}

// "Save this session as…" names the open session at once: Status says the
// name, the store holds it, and the list no longer offers to save it.
func TestSaveThisSessionAsNamesIt(t *testing.T) {
	d := unnamedOpen(t)
	d.send(keyMsg("down")).send(keyMsg("enter"))
	for _, r := range "Work" {
		d.send(runes(string(r)))
	}
	d.send(keyMsg("enter")).settle()
	if got := d.m.opt.Session.Name(); got != "Work" {
		t.Fatalf("the session is named %q", got)
	}
	v := ansi.Strip(d.m.View())
	if !strings.Contains(v, "Work → ") || !strings.Contains(v, "Work (this window)") || strings.Contains(v, sessions.RowSaveAs) {
		t.Errorf("the screen after naming:\n%s", v)
	}
}

// Scratch, where every user starts, has no name of its own until the user
// gives it one: the list offers to save it, saving names scratch itself (no
// other session is made), and Status then says the name, not "scratch".
func TestScratchIsSavedUnderAName(t *testing.T) {
	sessionSandbox(t)
	h, err := store.OpenScratch(store.ChartsDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	h.SetClock(testClock)
	d := startOn(t, h, nil)
	if v := ansi.Strip(d.m.View()); !strings.Contains(v, "scratch → ") {
		t.Fatalf("Status before naming:\n%s", v)
	}
	d.send(runes(",")).send(runes("e")).settle()
	if v := ansi.Strip(d.m.View()); !strings.Contains(v, sessions.RowSaveAs) || !strings.Contains(v, "scratch (this window)") {
		t.Fatalf("the list on scratch:\n%s", v)
	}
	d.send(keyMsg("down")).send(keyMsg("enter"))
	for _, r := range "Work" {
		d.send(runes(string(r)))
	}
	d.send(keyMsg("enter")).settle()
	if got, id := d.m.opt.Session.Name(), d.m.opt.Session.Identity(); got != "Work" || id != store.ScratchIdentity {
		t.Fatalf("the session is %s named %q", id, got)
	}
	v := ansi.Strip(d.m.View())
	if !strings.Contains(v, "Work → ") || !strings.Contains(v, "Work (this window)") || strings.Contains(v, sessions.RowSaveAs) || strings.Contains(v, "scratch →") || strings.Contains(v, "scratch (this window)") {
		t.Errorf("the screen after naming scratch:\n%s", v)
	}
	infos, err := store.ListSessions()
	if err != nil || len(infos) != 1 || infos[0].Identity != store.ScratchIdentity || infos[0].Name != "Work" {
		t.Errorf("the sessions after naming scratch: %+v, %v", infos, err)
	}
}

// A name another session has is refused in the line and nothing is named.
func TestANameInUseIsRefused(t *testing.T) {
	d := unnamedOpen(t)
	d.send(keyMsg("down")).send(keyMsg("enter"))
	for _, r := range "anna 2026" {
		d.send(runes(string(r)))
	}
	d.send(keyMsg("enter")).settle()
	if got := d.m.opt.Session.Name(); got != "" {
		t.Fatalf("the session was named %q", got)
	}
	if v := ansi.Strip(d.m.View()); !strings.Contains(v, "Another session has that name.") {
		t.Errorf("no refusal on the screen:\n%s", v)
	}
}

// Details' Session tab lists the other sessions under the open one.
func TestTheSessionTabListsTheSessions(t *testing.T) {
	twoCharts(t)
	otherSession(t, "Anna 2026")
	d := startRestored(t).settle()
	d.send(runes("1")).settle().send(keyMsg("enter")).settle()
	d.m = d.m.withDetailsTab(PanelStatus, TabStatusSession)
	d.m = d.m.refreshSessionPos()
	v := ansi.Strip(d.m.View())
	if !strings.Contains(v, "scratch (this window)") || !strings.Contains(v, "    Anna 2026") || strings.Contains(v, "later version") {
		t.Errorf("the Session tab:\n%s", v)
	}
}

// Ctrl+E opens the sessions list as `<leader> e` does.
func TestCtrlEOpensTheSessionsList(t *testing.T) {
	sessionSandbox(t)
	otherSession(t, "Anna 2026")
	d := startRestored(t).settle()
	d.send(tea.KeyMsg{Type: tea.KeyCtrlE}).settle()
	if top := d.m.st.Popups(); len(top) != 1 || top[0].Kind != sessions.KindList {
		t.Fatalf("ctrl+e opened %+v", top)
	}
}
