package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newOrFatal(t *testing.T) *SessionHandle {
	t.Helper()
	h, err := NewSession(ChartsDir())
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// A new identity is 26 lower-case base-32 characters after the prefix, and
// two are never the same.
func TestANewIdentityIsTwentySixBase32Characters(t *testing.T) {
	a, b := newSessionID(), newSessionID()
	for _, id := range []string{a, b} {
		rest, ok := strings.CutPrefix(id, identityPrefix)
		if !ok || len(rest) != 26 || strings.Trim(rest, "0123456789abcdefghjkmnpqrstvwxyz") != "" || !validIdentity(id) {
			t.Errorf("identity %q", id)
		}
	}
	if a == b {
		t.Error("two new identities are the same")
	}
}

// `last` names the session written to it, survives as a plain file, and
// leaves nothing beside it; absent, it names none.
func TestLastNamesTheSessionWrittenToIt(t *testing.T) {
	sessionSandbox(t)
	if id, err := ReadLast(); err != nil || id != "" {
		t.Fatalf("with no last: %q, %v", id, err)
	}
	h := newOrFatal(t)
	h.Close()
	if err := WriteLast(ScratchIdentity); err == nil {
		t.Error("last names scratch before scratch is there")
	}
	if err := WriteLast("s_0123abcd"); err == nil {
		t.Error("last names a session that is not there")
	}
	// A link to a session is no session folder.
	if err := os.Symlink(h.Identity(), filepath.Join(SessionsDir(), "s_0a1b2c")); err != nil {
		t.Fatal(err)
	}
	if err := WriteLast("s_0a1b2c"); err == nil {
		t.Error("last names a link to a session")
	}
	openOrFatal(t).Close()
	for _, id := range []string{h.Identity(), ScratchIdentity} {
		if err := WriteLast(id); err != nil {
			t.Fatal(err)
		}
		if got, err := ReadLast(); err != nil || got != id {
			t.Errorf("last = %q, %v; want %q", got, err, id)
		}
	}
	entries, _ := os.ReadDir(SessionsDir())
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".last") {
			t.Errorf("%s was left beside last", e.Name())
		}
	}
}

// A last that does not name an identity is an error, never a session.
func TestALastThatNamesNoIdentityIsRefused(t *testing.T) {
	sessionSandbox(t)
	openOrFatal(t).Close()
	long := "s_" + strings.Repeat("a", 253) + "\n"
	// A session folder there, index and all, whose name is too long to read
	// back from last.
	tooLong := "s_" + strings.Repeat("a", maxIdentity)
	if err := os.Mkdir(filepath.Join(SessionsDir(), tooLong), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(SessionsDir(), tooLong, indexFile), []byte("version: 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteLast(tooLong); err == nil {
		t.Error("last names an identity it cannot read back")
	}
	for _, text := range []string{"", "anna\n", "s_scratch", "../s_scratch\n", "s_scratch\ns_other\n", long, long + "more\n"} {
		if err := os.WriteFile(filepath.Join(SessionsDir(), lastFile), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if id, err := ReadLast(); err == nil {
			t.Errorf("last %q read as %q", text, id)
		}
	}
}

// Delete moves the whole session folder into the trash under a dated name,
// bytes and all, and it is no longer listed; 0.1.4's trash entries stay.
func TestDeleteMovesTheSessionIntoTheTrash(t *testing.T) {
	sessionSandbox(t)
	at := time.Date(2026, 12, 10, 7, 45, 9, 0, time.UTC)
	old := trashNow
	trashNow = func() time.Time { return at }
	t.Cleanup(func() { trashNow = old })
	writePool(t, "anna.as", poolA)
	t.Setenv("SEXTILE_TEST_POOL", "anna.as")
	h := newOrFatal(t)
	id := h.Identity()
	admitOrFatal(t, h, "anna.as")
	if err := h.Write(fullIndexSession()); err != nil {
		t.Fatal(err)
	}
	h.Close()
	lock := filepath.Join(SessionsDir(), id+sessionLockExt)
	lockBefore, err := os.Lstat(lock)
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(SessionsDir(), id)
	before := treeSnapshot(t, folder)
	old014 := filepath.Join(SessionsDir(), ".trash", "anna-20260101T000000Z.yaml")
	if err := os.MkdirAll(filepath.Dir(old014), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old014, []byte("0.1.4"), 0o600); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(SessionsDir(), ".trash", id+"-20261210T074509Z")
	// A trash entry already under that name is never replaced, empty or not.
	if err := os.Mkdir(want, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := DeleteSession(id); err == nil {
		t.Fatal("delete replaced a trash entry of the same name")
	}
	if after := treeSnapshot(t, folder); after != before {
		t.Fatal("the refused delete changed the session")
	}
	if err := os.Rename(want, want+"-aside"); err != nil {
		t.Fatal(err)
	}
	where, err := DeleteSession(id)
	if err != nil {
		t.Fatal(err)
	}
	if where != want {
		t.Errorf("deleted to %q, want %q", where, want)
	}
	if _, err := os.Lstat(folder); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the session folder is still there: %v", err)
	}
	if after := treeSnapshot(t, want); after != before {
		t.Errorf("the trashed folder is not the session as it was:\n%s\nwant\n%s", after, before)
	}
	if b, err := os.ReadFile(old014); err != nil || string(b) != "0.1.4" {
		t.Errorf("0.1.4's trash entry changed: %q, %v", b, err)
	}
	list, _ := ListSessions()
	for _, row := range list {
		if row.Identity == id {
			t.Error("the deleted session is still listed")
		}
	}
	if lockAfter, err := os.Lstat(lock); err != nil || !os.SameFile(lockBefore, lockAfter) {
		t.Errorf("the lock file was taken away or replaced: %v", err)
	}
	// A stale list row cannot bring it back empty.
	var oe *OpenError
	if _, err := OpenExisting(ChartsDir(), id); !errors.As(err, &oe) || oe.Kind != OpenGone {
		t.Errorf("opening the deleted session answered %v, want OpenGone", err)
	}
	if _, err := os.Lstat(folder); !errors.Is(err, os.ErrNotExist) {
		t.Error("the open made the deleted session's folder again")
	}
}

// Delete refuses a session open in a window, scratch, and one that is not
// there, and changes nothing.
func TestDeleteRefusesWhatItMayNotMove(t *testing.T) {
	sessionSandbox(t)
	openOrFatal(t).Close()
	held := newOrFatal(t)
	defer held.Close()
	before := treeSnapshot(t, SessionsDir())
	for name, id := range map[string]string{"open in a window": held.Identity(), "scratch": ScratchIdentity, "not there": "s_0123abcd", "no identity": "../x"} {
		if _, err := DeleteSession(id); err == nil {
			t.Errorf("%s: deleted", name)
		}
	}
	if after := treeSnapshot(t, SessionsDir()); after != before {
		t.Errorf("a refused delete changed the sessions folder:\n%s\nwant\n%s", after, before)
	}
}
