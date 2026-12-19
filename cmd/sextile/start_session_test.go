package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cruiserxyz/sextile/internal/store"
)

// startHome is an empty home for the store, with Anna's session beside
// scratch, let go; it answers Anna's identity.
func startHome(t *testing.T) string {
	t.Helper()
	inHome(t, t.TempDir())
	t.Setenv("SEXTILE_CHARTS_DIR", "")
	h, err := store.NewSession(store.ChartsDir())
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	if err := h.Rename("Anna 2026"); err != nil {
		t.Fatal(err)
	}
	return h.Identity()
}

// started opens the start's session for named, and lets it go at the end.
func started(t *testing.T, named string) (string, string) {
	t.Helper()
	h, note, err := openStart(named)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	return h.Identity(), note
}

// With no `last`, a start opens scratch and says nothing.
func TestAStartWithNoLastOpensScratch(t *testing.T) {
	startHome(t)
	if id, note := started(t, ""); id != store.ScratchIdentity || note != "" {
		t.Errorf("opened %q, said %q", id, note)
	}
}

// A start opens the session `last` names.
func TestAStartOpensTheLastSession(t *testing.T) {
	anna := startHome(t)
	if err := store.WriteLast(anna); err != nil {
		t.Fatal(err)
	}
	if id, note := started(t, ""); id != anna || note != "" {
		t.Errorf("opened %q, said %q; want Anna %q", id, note, anna)
	}
}

// A `last` held by another window gives a new session, and the start says so
// by the held session's name.
func TestALastHeldElsewhereGivesANewSession(t *testing.T) {
	anna := startHome(t)
	if err := store.WriteLast(anna); err != nil {
		t.Fatal(err)
	}
	other, err := store.OpenExisting(store.ChartsDir(), anna)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	id, note := started(t, "")
	if id == anna || id == store.ScratchIdentity {
		t.Errorf("opened %q", id)
	}
	if want := "Session “Anna 2026” is open in another window; a new session was opened."; note != want {
		t.Errorf("said %q, want %q", note, want)
	}
}

// A `last` that names no session is read as none: scratch, and said.
func TestAnUnreadableLastOpensScratch(t *testing.T) {
	startHome(t)
	h, err := store.OpenScratch(store.ChartsDir()) // makes the sessions folder's scratch
	if err != nil {
		t.Fatal(err)
	}
	h.Close()
	if err := os.WriteFile(filepath.Join(store.SessionsDir(), "last"), []byte("nonsense"), 0o600); err != nil {
		t.Fatal(err)
	}
	if id, note := started(t, ""); id != store.ScratchIdentity || note != "The last session could not be read; scratch was opened." {
		t.Errorf("opened %q, said %q", id, note)
	}
}

// --session NAME opens the session called NAME, case ignored; a name nobody
// has is said, and the start goes on as usual.
func TestSessionNameOpensItOrSaysWhy(t *testing.T) {
	anna := startHome(t)
	if id, note := started(t, "anna 2026"); id != anna || note != "" {
		t.Errorf("--session anna 2026 opened %q, said %q", id, note)
	}
	if id, note := started(t, "Nobody"); id != store.ScratchIdentity || note != "Session “Nobody” was not found." {
		t.Errorf("--session Nobody opened %q, said %q", id, note)
	}
}
