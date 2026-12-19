package store

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// probeOpenFails makes the open that proves a session's lock is enforced fail
// with "too many open files": the first open after one that succeeded.
// It returns how many opens it failed.
func probeOpenFails(t *testing.T) *int {
	t.Helper()
	old := sessionLockOpener
	failed := new(int)
	opened := map[string]bool{} // by lock file, across the openers made for it
	sessionLockOpener = func(root *os.Root, name string) lockOpener {
		open := old(root, name)
		return func(flag int, perm os.FileMode) (*os.File, error) {
			if opened[name] {
				*failed++
				return nil, &os.PathError{Op: "open", Path: name, Err: syscall.EMFILE}
			}
			f, err := open(flag, perm)
			opened[name] = err == nil
			return f, err
		}
	}
	t.Cleanup(func() { sessionLockOpener = old })
	return failed
}

// heldAtGiveBack fails the test when a lock file is taken away while no
// window holds its lock: just before the removal the file must be held, and
// just after it the file removed must still be held. It counts the
// give-backs it saw whole.
func heldAtGiveBack(t *testing.T, lock string) *int {
	t.Helper()
	seen := new(int)
	var g *os.File // the file being given back, as another window would see it
	openHook = func(name string) {
		switch name {
		case "lock-give-back":
			f, err := os.OpenFile(lock, os.O_RDWR, 0)
			if err != nil {
				t.Errorf("at the give-back the lock file is not there: %v", err)
				return
			}
			g = f
			if err := lockFile(g); !errors.Is(err, syscall.EWOULDBLOCK) {
				t.Errorf("the lock file is taken away while nobody holds it (a fresh lock answered %v)", err)
			}
		case "lock-given-back":
			if g == nil {
				t.Error("a give-back ended that never began")
				return
			}
			if err := lockFile(g); !errors.Is(err, syscall.EWOULDBLOCK) {
				t.Errorf("the lock was let go before its file was taken away (a lock on it answered %v)", err)
			}
			if _, err := os.Lstat(lock); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("the give-back left the lock file: %v", err)
			}
			g.Close()
			g = nil
			*seen++
		}
	}
	t.Cleanup(func() {
		openHook = nil
		if g != nil {
			g.Close()
		}
	})
	return seen
}

// A probe that cannot open is an error, never "this place cannot lock": the
// lock file this start made is given back while it is still held.
func TestAProbeThatCannotOpenGivesTheLockBackHeld(t *testing.T) {
	sessionSandbox(t)
	probeOpenFails(t)
	lock := filepath.Join(SessionsDir(), ScratchIdentity+sessionLockExt)
	seen := heldAtGiveBack(t, lock)
	_, err := OpenScratch(ChartsDir())
	var oe *OpenError
	if !errors.As(err, &oe) || oe.Kind != OpenLock {
		t.Fatalf("a probe that could not open answered %v, want OpenLock", err)
	}
	if *seen != 1 {
		t.Errorf("the lock file was given back %d times, want once", *seen)
	}
	if _, err := os.Lstat(lock); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the lock file this start made stays: %v", err)
	}
}

// A lock file that was there is never taken away, whatever the probe says.
func TestAProbeThatCannotOpenLeavesASessionsLockFile(t *testing.T) {
	sessionSandbox(t)
	h := newOrFatal(t)
	id := h.Identity()
	h.Close()
	lock := filepath.Join(SessionsDir(), id+sessionLockExt)
	before, err := os.Lstat(lock)
	if err != nil {
		t.Fatal(err)
	}
	failed := probeOpenFails(t)
	seen := heldAtGiveBack(t, lock)
	var oe *OpenError
	if _, err := OpenExisting(ChartsDir(), id); !errors.As(err, &oe) || oe.Kind != OpenLock || *failed != 1 {
		t.Fatalf("a probe that could not open (%d failed) answered %v, want OpenLock", *failed, err)
	}
	if after, err := os.Lstat(lock); err != nil || !os.SameFile(before, after) || *seen != 0 {
		t.Errorf("the session's lock file was taken away or replaced (%v, %d give-backs)", err, *seen)
	}
}

// A start refused after its lock was taken gives back the lock file it made
// before it lets the lock go.
func TestARefusedStartGivesTheLockBackHeld(t *testing.T) {
	sessionSandbox(t)
	openOrFatal(t).Close()
	lock := filepath.Join(SessionsDir(), ScratchIdentity+sessionLockExt)
	index := filepath.Join(SessionsDir(), ScratchIdentity, indexFile)
	if err := os.WriteFile(index, []byte("version: 9\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The lock file is moved aside, so this start makes its own.
	if err := os.Rename(lock, lock+".aside"); err != nil {
		t.Fatal(err)
	}
	seen := heldAtGiveBack(t, lock)
	if _, err := OpenScratch(ChartsDir()); err == nil {
		t.Fatal("an index of version 9 opened")
	}
	if *seen != 1 {
		t.Errorf("the lock file was given back %d times, want once", *seen)
	}
	if _, err := os.Lstat(lock); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the refused start left the lock file it made: %v", err)
	}
}

// A lock taken on a file that a holder gave back between the open and the
// lock is let go, and the lock is taken on the file at the name now: never
// two holders, one on a file nobody can open any more.
func TestALockOnAReplacedFileIsTakenAgain(t *testing.T) {
	sessionSandbox(t)
	h := newOrFatal(t)
	id := h.Identity()
	h.Close()
	lock := filepath.Join(SessionsDir(), id+sessionLockExt)
	replaced := 0
	openHook = func(name string) {
		if name != "lock-opened" || replaced > 0 {
			return
		}
		replaced++
		// Another window gives the file back, and a third makes a new one.
		if err := os.Rename(lock, lock+".gone"); err != nil {
			t.Error(err)
		}
		if err := os.WriteFile(lock, nil, 0o600); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(func() { openHook = nil })
	root, err := os.OpenRoot(SessionsDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	f, _, err := lockSessionFolder(root, id)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	held, _ := f.Stat()
	now, err := os.Lstat(lock)
	if replaced != 1 || err != nil || !os.SameFile(held, now) {
		t.Errorf("the lock is held on a file no longer at its name (replaced %d times, %v)", replaced, err)
	}
}

// A lock refused as "this file system cannot lock" took no lock, and that can
// be a passing fault of one that does: the session's lock file stays.
func TestACannotLockRefusalLeavesTheLockFile(t *testing.T) {
	sessionSandbox(t)
	h := newOrFatal(t)
	id := h.Identity()
	h.Close()
	lock := filepath.Join(SessionsDir(), id+sessionLockExt)
	if err := os.Rename(lock, lock+".aside"); err != nil {
		t.Fatal(err)
	}
	old := sessionLockFault
	sessionLockFault = "ENOTSUP"
	t.Cleanup(func() { sessionLockFault = old })
	root, err := os.OpenRoot(SessionsDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if _, created, err := lockSessionFolder(root, id); !errors.Is(err, ErrCannotLock) || !created {
		t.Fatalf("lockSessionFolder = created %v, %v; want ErrCannotLock with the file it made", created, err)
	}
	if _, err := os.Lstat(lock); err != nil {
		t.Errorf("the lock file was taken away with no lock held: %v", err)
	}
}
