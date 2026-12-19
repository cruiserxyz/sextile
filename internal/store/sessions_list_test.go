package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Opening a session that is not there makes nothing: no folder, no lock file
// left, and the refusal says the session is gone.
func TestOpenExistingNeverMakesASession(t *testing.T) {
	dir := sessionSandbox(t)
	data := filepath.Dir(dir) // every folder the sandbox gives the program
	// On a data folder with no sessions folder yet, and on one with scratch.
	for _, first := range []bool{false, true} {
		if first {
			openOrFatal(t).Close()
		}
		before := treeSnapshot(t, data)
		h, err := OpenExisting(ChartsDir(), "s_0123abcd")
		var oe *OpenError
		if h != nil || !errors.As(err, &oe) || oe.Kind != OpenGone || oe.Changed {
			t.Fatalf("OpenExisting of a session that is not there = %v, %v; want OpenGone, nothing changed", h, err)
		}
		if after := treeSnapshot(t, data); after != before {
			t.Errorf("the data folder changed:\n%s\nwant\n%s", after, before)
		}
	}
}

// A folder with no index is no session to open: a new session always writes
// its index before it is handed out.
func TestOpenExistingRefusesAFolderWithoutAnIndex(t *testing.T) {
	sessionSandbox(t)
	openOrFatal(t).Close()
	if err := os.Mkdir(filepath.Join(SessionsDir(), "s_0123abcd"), 0o700); err != nil {
		t.Fatal(err)
	}
	before := treeSnapshot(t, SessionsDir())
	var oe *OpenError
	if _, err := OpenExisting(ChartsDir(), "s_0123abcd"); !errors.As(err, &oe) || oe.Kind != OpenGone {
		t.Fatalf("a folder without an index answered %v, want OpenGone", err)
	}
	if after := treeSnapshot(t, SessionsDir()); after != before {
		t.Errorf("the refused open wrote:\n%s\nwant\n%s", after, before)
	}
}

// A new session has an identity of its own and no name, and opens again as
// itself.
func TestANewSessionIsUnnamedAndOpensAgain(t *testing.T) {
	sessionSandbox(t)
	h, err := NewSession(ChartsDir())
	if err != nil {
		t.Fatal(err)
	}
	id := h.Identity()
	if id == ScratchIdentity || !validIdentity(id) || h.Session().Name != "" {
		t.Fatalf("new session %q named %q", id, h.Session().Name)
	}
	// Its first index is written before it is handed out; while this window
	// holds it, no other may open it.
	var oe *OpenError
	if _, err := OpenExisting(ChartsDir(), id); !errors.As(err, &oe) || oe.Kind != OpenHeld {
		t.Fatalf("a second window opening the held session answered %v, want OpenHeld", err)
	}
	h.Close()
	if h, err = OpenExisting(ChartsDir(), id); err != nil {
		t.Fatalf("the new session, never written, does not open: %v", err)
	}
	s := fullIndexSession()
	s.Name = ""
	if err := h.Write(s); err != nil {
		t.Fatal(err)
	}
	h.Close()
	h, err = OpenExisting(ChartsDir(), id)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	if got := h.Session(); len(got.Slots) != len(s.Slots) || got.Name != "" {
		t.Errorf("reopened with %d charts named %q", len(got.Slots), got.Name)
	}
}

// A new session never takes a folder that is there: an identity already used
// is passed over for the next.
func TestANewSessionNeverOpensAFolderThatIsThere(t *testing.T) {
	sessionSandbox(t)
	taken, err := NewSession(ChartsDir())
	if err != nil {
		t.Fatal(err)
	}
	takenID := taken.Identity()
	if err := taken.Write(fullIndexSession()); err != nil {
		t.Fatal(err)
	}
	// One taken identity held by a window, one closed: both passed over.
	closed, err := NewSession(ChartsDir())
	if err != nil {
		t.Fatal(err)
	}
	closedID := closed.Identity()
	closed.Close()
	defer taken.Close()
	before := treeSnapshot(t, filepath.Join(SessionsDir(), takenID))
	ids := []string{takenID, closedID, "s_00ff"}
	old := newSessionID
	newSessionID = func() string { id := ids[0]; ids = ids[1:]; return id }
	t.Cleanup(func() { newSessionID = old })
	h, err := NewSession(ChartsDir())
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	if h.Identity() != "s_00ff" {
		t.Errorf("the new session is %q, want s_00ff", h.Identity())
	}
	if after := treeSnapshot(t, filepath.Join(SessionsDir(), takenID)); after != before {
		t.Error("the held session's folder changed")
	}
}

// The list is every session of this generation, newest left first, with its
// name and number of charts; one that cannot be read is listed as such, never
// left out; 0.1.4's files and the trash are not sessions.
func TestTheListIsEverySessionNewestFirst(t *testing.T) {
	sessionSandbox(t)
	clock := time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)
	old := leftNow
	leftNow = func() time.Time { return clock }
	t.Cleanup(func() { leftNow = old })
	openOrFatal(t).Close()
	// Bert is made first and Anna second; Bert is written last, and Anna is
	// held open by a window while the list is read.
	var hs []*SessionHandle
	for range 2 {
		h, err := NewSession(ChartsDir())
		if err != nil {
			t.Fatal(err)
		}
		hs = append(hs, h)
	}
	bert, anna := hs[0], hs[1]
	ids := []string{anna.Identity(), bert.Identity()}
	for i, h := range []*SessionHandle{anna, bert} {
		clock = clock.Add(time.Hour)
		s := fullIndexSession()
		s.Slots = s.Slots[:i+1]
		if err := h.Rename([]string{"Anna", "Bert"}[i]); err != nil {
			t.Fatal(err)
		}
		if err := h.Write(s); err != nil {
			t.Fatal(err)
		}
	}
	bert.Close()
	defer anna.Close()
	broken := filepath.Join(SessionsDir(), "s_0badbad")
	if err := os.Mkdir(broken, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(broken, indexFile), []byte("version: 9\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"old-name.yaml", "old-name.lock"} {
		if err := os.WriteFile(filepath.Join(SessionsDir(), p), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(SessionsDir(), ".trash"), 0o700); err != nil {
		t.Fatal(err)
	}
	list, err := ListSessions()
	if err != nil {
		t.Fatal(err)
	}
	want := []SessionInfo{
		{Identity: ids[1], Name: "Bert", Left: clock, Charts: 2},
		{Identity: ids[0], Name: "Anna", Left: clock.Add(-time.Hour), Charts: 1},
		{Identity: ScratchIdentity}, // made, never left, no name of its own
		{Identity: "s_0badbad", Unreadable: true},
	}
	if len(list) != len(want) {
		t.Fatalf("the list is %+v, want %+v", list, want)
	}
	for i := range want {
		g, w := list[i], want[i]
		if g.Identity != w.Identity || g.Name != w.Name || !g.Left.Equal(w.Left) || g.Charts != w.Charts || g.Unreadable != w.Unreadable {
			t.Errorf("row %d = %+v, want %+v", i, g, w)
		}
	}
}

// A refused open of a session takes no lock file away, not even one it made:
// another window may hold the session through it by now.
func TestARefusedOpenKeepsTheLockFileItMade(t *testing.T) {
	sessionSandbox(t)
	openOrFatal(t).Close()
	folder := filepath.Join(SessionsDir(), "s_0123abcd")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, indexFile), []byte("version: 9\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var oe *OpenError
	if _, err := OpenExisting(ChartsDir(), "s_0123abcd"); !errors.As(err, &oe) || !oe.Changed {
		t.Fatalf("an index of version 9 answered %v, want a refusal that says it left something", err)
	}
	if _, err := os.Lstat(filepath.Join(SessionsDir(), "s_0123abcd"+sessionLockExt)); err != nil {
		t.Errorf("the refused open took its lock file away: %v", err)
	}
}
