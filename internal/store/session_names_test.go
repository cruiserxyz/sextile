package store

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestASessionNameIsOneToSixtyCharactersWithNoControls(t *testing.T) {
	for _, c := range []struct {
		in, want string
		ok       bool
	}{
		{"Anna 2026", "Anna 2026", true},
		{"A", "A", true},
		{"  Anna  ", "Anna", true},
		{strings.Repeat("é", 60), strings.Repeat("é", 60), true},
		{strings.Repeat("é", 61), "", false},
		{strings.Repeat("日", 60), strings.Repeat("日", 60), true}, // 180 bytes
		{"", "", false},
		{" \t ", "", false},
		{"An\nna", "", false},
		{"An\x1bna", "", false},
		{"An\u0085na", "", false},
		{"An\xffna", "", false},
	} {
		got, err := CleanName(c.in)
		if (err == nil) != c.ok || got != c.want {
			t.Errorf("CleanName(%q) = %q, %v; want %q, ok %v", c.in, got, err, c.want, c.ok)
		}
		if err != nil && !errors.Is(err, ErrNameInvalid) {
			t.Errorf("CleanName(%q) refused with %v, want ErrNameInvalid", c.in, err)
		}
	}
}

// A name is unique among sessions ignoring case; a session may keep, or
// recase, its own.
func TestASessionNameIsUniqueIgnoringCase(t *testing.T) {
	sessionSandbox(t)
	anna, bert := newOrFatal(t), newOrFatal(t)
	defer anna.Close()
	defer bert.Close()
	if err := anna.Rename(" Anna "); err != nil {
		t.Fatal(err)
	}
	if got := anna.Session().Name; got != "Anna" {
		t.Errorf("named \" Anna \" the session keeps %q, want it trimmed", got)
	}
	if err := bert.Rename("ANNA"); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("a second session named ANNA answered %v, want ErrNameTaken", err)
	}
	if err := anna.Rename("ANNA"); err != nil {
		t.Errorf("recasing a session's own name answered %v", err)
	}
	if err := bert.Rename("Bert"); err != nil {
		t.Fatal(err)
	}
	carol := newOrFatal(t)
	defer carol.Close()
	if err := carol.Rename("ς"); err != nil {
		t.Fatal(err)
	}
	if err := anna.Rename("Σ"); !errors.Is(err, ErrNameTaken) {
		t.Errorf("Σ beside ς answered %v, want ErrNameTaken", err)
	}
	if err := carol.Rename("Scratch"); !errors.Is(err, ErrNameTaken) {
		t.Errorf("a session named Scratch before scratch was made answered %v, want ErrNameTaken", err)
	}
	list, err := ListSessions()
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]string{}
	for _, row := range list {
		names[row.Identity] = row.Name
	}
	if names[anna.Identity()] != "ANNA" || names[bert.Identity()] != "Bert" {
		t.Errorf("the list names %v", names)
	}
}

// A write keeps the session's name: only a rename, under the names lock,
// changes it.
func TestAWriteKeepsTheSessionsName(t *testing.T) {
	sessionSandbox(t)
	h := newOrFatal(t)
	defer h.Close()
	if err := h.Rename("Anna"); err != nil {
		t.Fatal(err)
	}
	s := fullIndexSession()
	s.Name = "Bert"
	if err := h.Write(s); err != nil {
		t.Fatal(err)
	}
	if got := h.Session().Name; got != "Anna" {
		t.Errorf("after a write naming Bert the session is named %q", got)
	}
	id := h.Identity()
	h.Close()
	again, err := OpenExisting(ChartsDir(), id)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if got := again.Session().Name; got != "Anna" {
		t.Errorf("after a write naming Bert the session on disk is named %q", got)
	}
}

// An index being replaced as the names are read is read again: a session
// whose index failed once still keeps its name.
func TestANameCheckRereadsAnIndexThatFailedOnce(t *testing.T) {
	sessionSandbox(t)
	anna, bert := newOrFatal(t), newOrFatal(t)
	defer bert.Close()
	if err := anna.Rename("Anna"); err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(SessionsDir(), anna.Identity(), indexFile)
	anna.Close()
	reread := 0
	openHook = func(name string) {
		switch name {
		case "name-check":
			if err := os.Rename(index, index+".moving"); err != nil {
				t.Error(err)
			}
		case "name-reread":
			reread++
			if err := os.Rename(index+".moving", index); err != nil {
				t.Error(err)
			}
		}
	}
	t.Cleanup(func() { openHook = nil })
	if err := bert.Rename("anna"); !errors.Is(err, ErrNameTaken) || reread != 1 {
		t.Errorf("a name check with Anna's index away once answered %v (read again %d times), want ErrNameTaken", err, reread)
	}
}

// The check and the write happen under the names lock: while another window
// holds it, a rename waits and then refuses, writing nothing.
func TestARenameWaitsForTheNamesLock(t *testing.T) {
	sessionSandbox(t)
	h := newOrFatal(t)
	defer h.Close()
	other, err := os.OpenFile(filepath.Join(SessionsDir(), namesLockFile), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := lockFile(other); err != nil {
		t.Fatal(err)
	}
	var held *LockHeldError
	start := time.Now()
	if err := h.Rename("Anna"); !errors.As(err, &held) {
		t.Fatalf("a rename while another window names a session answered %v, want LockHeldError", err)
	}
	if waited := time.Since(start); waited < namesLockWait {
		t.Errorf("the rename gave up after %v, not waiting %v for the other window", waited, namesLockWait)
	}
	if h.Session().Name != "" {
		t.Errorf("the refused rename named the session %q", h.Session().Name)
	}
	other.Close()
	if err := h.Rename("Anna"); err != nil {
		t.Errorf("once the names lock is free the rename answered %v", err)
	}
	if _, err := os.Lstat(filepath.Join(SessionsDir(), namesLockFile)); err != nil {
		t.Errorf("the names lock file is gone: %v", err)
	}
}

// Every rename holds the names lock from its check through its write, and
// takes it before the session's own lock, so two windows cannot both pass the
// check.
func TestEveryRenameHoldsTheNamesLockFromCheckToWrite(t *testing.T) {
	sessionSandbox(t)
	h := newOrFatal(t)
	defer h.Close()
	held := func(at string) {
		f, err := os.OpenFile(filepath.Join(SessionsDir(), namesLockFile), os.O_RDWR, 0)
		if err != nil {
			t.Errorf("at %s there is no names lock: %v", at, err)
			return
		}
		defer f.Close()
		if err := lockFile(f); !errors.Is(err, syscall.EWOULDBLOCK) {
			t.Errorf("at %s nobody holds the names lock (a lock answered %v)", at, err)
		}
	}
	seen := map[string]int{}
	locks, renaming := 0, true // lock files opened in a rename; the first is the names lock
	target := ""               // the closed session being renamed
	openHook = func(name string) {
		switch name {
		case "lock-opened":
			if !renaming {
				return
			}
			if locks++; locks > 1 {
				held("a session's lock")
			}
		case "name-check", "name-written":
			seen[name]++
			held(name)
			if name == "name-written" && target != "" {
				f, err := os.OpenFile(filepath.Join(SessionsDir(), target+sessionLockExt), os.O_RDWR, 0)
				if err != nil {
					t.Errorf("at the write the session's lock file is not there: %v", err)
					return
				}
				defer f.Close()
				if err := lockFile(f); !errors.Is(err, syscall.EWOULDBLOCK) {
					t.Errorf("the session is written while nobody holds its lock (a lock answered %v)", err)
				}
			}
		}
	}
	t.Cleanup(func() { openHook = nil })
	if err := h.Rename("Anna"); err != nil {
		t.Fatal(err)
	}
	renaming = false
	other := newOrFatal(t)
	id := other.Identity()
	other.Close()
	locks, renaming, target = 0, true, id
	if err := RenameSession(ChartsDir(), id, "Bert"); err != nil {
		t.Fatal(err)
	}
	if seen["name-check"] < 2 || seen["name-written"] != 2 || locks < 2 {
		t.Errorf("seen %v and %d lock files opened in the second rename; want both renames checked and written, the session's lock taken", seen, locks)
	}
}

// A session open in another window has no rename; one open nowhere is renamed
// through its own lock, and keeps its charts.
func TestRenameSessionRefusesASessionHeldElsewhere(t *testing.T) {
	sessionSandbox(t)
	h := newOrFatal(t)
	s := fullIndexSession()
	if err := h.Write(s); err != nil {
		t.Fatal(err)
	}
	before := h.Session()
	id := h.Identity()
	var oe *OpenError
	if err := RenameSession(ChartsDir(), id, "Anna"); !errors.As(err, &oe) || oe.Kind != OpenHeld {
		t.Fatalf("renaming a session open elsewhere answered %v, want OpenHeld", err)
	}
	h.Close()
	if err := RenameSession(ChartsDir(), id, "Anna"); err != nil {
		t.Fatal(err)
	}
	again, err := OpenExisting(ChartsDir(), id)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	got := again.Session()
	if got.Name != "Anna" {
		t.Errorf("reopened as %q, want Anna", got.Name)
	}
	got.Name, got.Left, got.Copies, got.Revisions, got.Trash = before.Name, before.Left, before.Copies, before.Revisions, before.Trash
	if !reflect.DeepEqual(got, before) {
		t.Errorf("the rename changed more than the name:\n%+v\nwant\n%+v", got, before)
	}
	if err := RenameSession(ChartsDir(), "s_0nothere", "Bert"); err == nil {
		t.Error("renaming a session that is not there made it")
	}
	for _, p := range []string{"s_0nothere", "s_0nothere" + sessionLockExt} {
		if _, err := os.Lstat(filepath.Join(SessionsDir(), p)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("a rename of a session that is not there left %s: %v", p, err)
		}
	}
}

// What Session hands out is a copy: changing it changes nothing a later
// rename writes.
func TestARenameWritesNoChangeMadeToACopy(t *testing.T) {
	sessionSandbox(t)
	h := newOrFatal(t)
	defer h.Close()
	s := fullIndexSession()
	if err := h.Write(s); err != nil {
		t.Fatal(err)
	}
	cp := h.Session()
	if len(cp.Slots) == 0 || len(cp.Slots[0].Bodies) == 0 {
		t.Fatal("the fixture has no chart with bodies")
	}
	was, wasFloating := cp.Slots[0].Bodies[0], cp.FloatingBodies[0]
	cp.Slots[0].Bodies[0], cp.FloatingBodies[0] = "Changed", "Changed"
	if err := h.Rename("Anna"); err != nil {
		t.Fatal(err)
	}
	id := h.Identity()
	h.Close()
	again, err := OpenExisting(ChartsDir(), id)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if got := again.Session(); got.Slots[0].Bodies[0] != was || got.FloatingBodies[0] != wasFloating {
		t.Errorf("a rename wrote %q and %q, changes made only to a copy (want %q and %q)",
			got.Slots[0].Bodies[0], got.FloatingBodies[0], was, wasFloating)
	}
}

// A rename refused for its name opens nothing of the session it names.
func TestARefusedRenameOpensNothing(t *testing.T) {
	sessionSandbox(t)
	anna, other := newOrFatal(t), newOrFatal(t)
	defer anna.Close()
	if err := anna.Rename("Anna"); err != nil {
		t.Fatal(err)
	}
	id := other.Identity()
	other.Close()
	locks := 0
	openHook = func(name string) {
		if name == "lock-opened" {
			locks++
		}
	}
	t.Cleanup(func() { openHook = nil })
	if err := RenameSession(ChartsDir(), id, "ANNA"); !errors.Is(err, ErrNameTaken) || locks != 1 {
		t.Errorf("a refused rename answered %v having opened %d lock files, want ErrNameTaken and only the names lock", err, locks)
	}
}

// Scratch's word is no other session's to take: before scratch is made,
// while it has no name of its own, and once the user has named it (--session
// scratch still opens scratch).
func TestScratchsWordIsNoOtherSessionsName(t *testing.T) {
	sessionSandbox(t)
	h := newOrFatal(t)
	defer h.Close()
	if err := h.Rename("Scratch"); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("Scratch before scratch is made answered %v, want ErrNameTaken", err)
	}
	sc, err := OpenScratch(ChartsDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Rename("Scratch"); !errors.Is(err, ErrNameTaken) {
		t.Errorf("Scratch while scratch has no name of its own answered %v, want ErrNameTaken", err)
	}
	if sc.Name() != "" {
		t.Errorf("scratch, made, has the name %q of its own", sc.Name())
	}
	if err := sc.Rename("Inbox"); err != nil {
		t.Fatal(err)
	}
	sc.Close()
	if err := h.Rename("Scratch"); !errors.Is(err, ErrNameTaken) {
		t.Errorf("Scratch once scratch is named Inbox answered %v, want ErrNameTaken", err)
	}
}
