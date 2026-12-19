package screen

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/store"
)

// namedSession makes a session called name and holds it for the test.
func namedSession(t *testing.T, name string) *store.SessionHandle {
	t.Helper()
	h, err := store.NewSession(store.ChartsDir())
	if err != nil {
		t.Fatal(err)
	}
	h.SetClock(testClock)
	if err := h.Rename(name); err != nil {
		t.Fatal(err)
	}
	return h
}

// A, then B, each restored, then no quit (a kill): `last` names B, and B's
// index is as its start left it.
func TestTheLastSessionIsTheOneLastStarted(t *testing.T) {
	sessionSandbox(t)
	a := namedSession(t, "A")
	startOn(t, a, nil).settle()
	if got, _ := store.ReadLast(); got != a.Identity() {
		t.Fatalf("after A's start last names %q, want A", got)
	}
	a.Close()
	b := namedSession(t, "B")
	t.Cleanup(b.Close)
	index := filepath.Join(store.SessionsDir(), b.Identity(), "index")
	before, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	startOn(t, b, nil).settle()
	if got, _ := store.ReadLast(); got != b.Identity() {
		t.Errorf("after B's start last names %q, want B", got)
	}
	if after, _ := os.ReadFile(index); string(after) != string(before) {
		t.Errorf("B's start changed its index:\n%s\n--- was ---\n%s", after, before)
	}
}

// Scratch alone never writes `last`: with none, the start opens scratch.
func TestScratchAloneWritesNoLast(t *testing.T) {
	sessionSandbox(t)
	startRestored(t)
	if _, err := os.Stat(filepath.Join(store.SessionsDir(), "last")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("scratch wrote last: %v", err)
	}
}

// A `last` that could not be written is said on the screen and in the Log.
func TestALastNotWrittenIsSaid(t *testing.T) {
	sessionSandbox(t)
	was := writeLast
	writeLast = func(string) error { return errors.New("disk full") }
	t.Cleanup(func() { writeLast = was })
	h := namedSession(t, "A")
	t.Cleanup(h.Close)
	d := startOn(t, h, nil).settle()
	const want = "The next start may not open this session: disk full."
	if v := ansi.Strip(d.m.View()); !strings.Contains(v, want) {
		t.Errorf("the screen lacks %q:\n%s", want, v)
	}
	if r := strings.Join(d.m.Reports(), "\n"); !strings.Contains(r, want) {
		t.Errorf("the Log lacks it: %s", r)
	}
}

// The start's note is said on the screen and in the Log.
func TestTheStartNoteIsSaid(t *testing.T) {
	sessionSandbox(t)
	h := open(t)
	m := New(offline(Options{Session: h, StartNote: "Session “Nobody” was not found."}))
	m.width, m.height = 132, 40
	d := &driver{t: t, m: m}
	for _, c := range m.startCmds() {
		if c == nil {
			continue
		}
		if msg, ok := c().(startNoticeMsg); ok {
			d.send(msg)
		}
	}
	if v := ansi.Strip(d.m.View()); !strings.Contains(v, "Session “Nobody” was not found.") {
		t.Errorf("the screen lacks the note:\n%s", v)
	}
	if r := strings.Join(d.m.Reports(), "\n"); !strings.Contains(r, "Session “Nobody” was not found.") {
		t.Errorf("the Log lacks it: %s", r)
	}
}
