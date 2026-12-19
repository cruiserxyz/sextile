package screen

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/testenv"
)

// The session a quit writes is the one it read: these tests hold the screen
// to that, on a session from a real walk, on one with every field the index
// carries, on an index changed by someone else in between, and on one that
// cannot be read whole.

func sessionSandbox(t *testing.T) string {
	t.Helper()
	dir := testenv.Dir(t)
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "data"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "state"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv("HOME", filepath.Join(dir, "home"))
	t.Setenv("SEXTILE_CHARTS_DIR", filepath.Join(dir, "charts"))
	if err := os.MkdirAll(filepath.Join(dir, "charts"), 0o700); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(store.SessionsDir(), store.ScratchIdentity)
}

// folder is every file in dir with its bytes, the lock's sibling excluded.
func folder(t *testing.T, dir string) string {
	t.Helper()
	var out []string
	err := filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if fi.Mode().IsRegular() {
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(dir, p)
			out = append(out, rel+"\n"+string(b))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return strings.Join(out, "\n--\n")
}

func open(t *testing.T) *store.SessionHandle {
	t.Helper()
	h, err := store.OpenScratch(store.ChartsDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	h.SetClock(testClock)
	return h
}

// testClock is the time of every session a test writes before a screen has it:
// a list shows when a session was left, not the minute the test runs in.
func testClock() time.Time { return restoreNow }

// started is m after the start's answers have come in: Astrolog, the
// ephemeris, the preferences (no city, so no chart is asked), the atlas and
// both registries, and the popups a start with no city opens left by Esc.
// fail, when set, is Astrolog not found.
func started(m Model, fail error) Model {
	for _, msg := range []tea.Msg{probedMsg{fail}, ephemerisMsg{}, prefsMsg{}, atlasMsg{index: nil}, objectsMsg{}, aspectsMsg{}} {
		next, _ := m.Update(msg)
		m = next.(Model)
	}
	for range len(m.st.Popups()) {
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
		m = next.(Model)
	}
	return m
}

func quit(t *testing.T, m Model) Model {
	return quitWith(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
}

func quitWith(t *testing.T, m Model, key tea.KeyMsg) Model {
	t.Helper()
	next, cmd := m.Update(key)
	if cmd == nil {
		t.Fatal("q did not quit")
	}
	return untilQuit(t, next.(Model), cmd)
}

// untilQuit runs cmd and each command that follows, feeding their messages to
// the model, until the program quits; it fails if it never does.
func untilQuit(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	for range 100 {
		if cmd == nil {
			t.Fatal("the quit stopped before the program ended")
		}
		msg := cmd()
		if _, ok := msg.(tea.QuitMsg); ok {
			return m
		}
		next, c := m.Update(msg)
		m, cmd = next.(Model), c
	}
	t.Fatal("the quit never ended")
	return m
}

// The maintainer's walk of 2026-11-26 (Adverserial
// evidence/2026-11-26-walk-compare-two): two copied charts, both selected.
const walkIndex = `version: 1
name: scratch
copies:
  - file: c_a4dcb4c4deb674ec8de2896640106917.as
    origin: synthetic-a.as
    origin-sum: 3dee50db5a177a5db64d57950525c5f760b19fa3b24bf4a89ac99173894ad79e
  - file: c_3baa94e4e939a4283350477a10edea11.as
    origin: synthetic-b.as
    origin-sum: b8c69a005c3832c349e09800746e4884a1f9e60498488d0e8465bb67c16aef3b
charts:
  - id: synthetic-b
    kind: file
    file: c_3baa94e4e939a4283350477a10edea11.as
    name: Synthetic B
    when: "1985-06-21T13:15:00Z"
    place: Utrecht
    country: ""
    lat: 52.083333333333336
    lon: 5.116666666666666
    tz: ""
    selected: true
    bodies: ""
  - id: synthetic-a
    kind: file
    file: c_a4dcb4c4deb674ec8de2896640106917.as
    name: Synthetic Test
    when: "1990-03-14T08:30:00Z"
    place: Amsterdam
    country: ""
    lat: 52.36666666666667
    lon: 4.9
    tz: ""
    selected: true
    bodies: ""
floating:
  selected: false
`

func TestQuitWritesTheWalkSessionBackByteForByte(t *testing.T) {
	dir := sessionSandbox(t)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"index": walkIndex}
	for _, c := range []string{"c_a4dcb4c4deb674ec8de2896640106917.as", "c_3baa94e4e939a4283350477a10edea11.as"} {
		files[c] = "@AO800  ; a copy, its bytes kept as they are\n"
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// a body mark on a chart, written by the store itself
	h := open(t)
	s := h.Session()
	s.Slots[0].Bodies = []string{"Sun", "Moon"}
	s.Drawn = []string{"Sun", "Moon", "Fortune"}
	s.Actions = []string{"Choose zodiac", `Say "now": here`}
	s.FloatingSelected = true
	s.FloatingBodies = []string{"North Node", "Nadir"}
	s.Frames = []store.FrameRecord{{Floating: true, Zodiac: "sidereal Lahiri", HasZodiac: true}}
	if err := h.Write(s); err != nil {
		t.Fatal(err)
	}
	h.Close()
	before := folder(t, dir)
	for _, want := range []string{"Sun,Moon", "drawn:", "actions:", "North Node", "frames:", "Lahiri"} {
		if !strings.Contains(before, want) {
			t.Fatalf("the session written for the test lacks %q:\n%s", want, before)
		}
	}
	for name, run := range map[string]func(Model) Model{
		"q before the start's answers": func(m Model) Model { return quit(t, m) },
		"q after them":                 func(m Model) Model { return quit(t, started(m, nil)) },
		"ctrl+c after them":            func(m Model) Model { return quitWith(t, started(m, nil), tea.KeyMsg{Type: tea.KeyCtrlC}) },
	} {
		t.Run(name, func(t *testing.T) {
			h := open(t)
			m := run(New(Options{Session: h}))
			h.Close()
			if err := m.WriteErr(); err != nil {
				t.Fatalf("the write: %v", err)
			}
			if after := folder(t, dir); after != before {
				t.Errorf("quit changed the session:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}

// A write made through the same handle after the screen started is kept: the
// quit writes the session as the handle holds it, not as the screen first read it.
func TestQuitKeepsAWriteMadeThroughTheSameHandle(t *testing.T) {
	dir := sessionSandbox(t)
	h := open(t)
	m := started(New(Options{Session: h}), nil)
	s := h.Session()
	s.FloatingSelected = true
	if err := h.Write(s); err != nil {
		t.Fatal(err)
	}
	m = quit(t, m)
	if err := m.WriteErr(); err != nil {
		t.Fatalf("the write: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "index")); !strings.Contains(string(b), "selected: true") {
		t.Errorf("the write made through the same handle was undone:\n%s", b)
	}
}

func TestQuitWritesEveryFieldBack(t *testing.T) {
	dir := sessionSandbox(t)
	h := open(t)
	full := h.Session()
	full.Drawn = []string{"Sun", "Moon", "Fortune"}
	full.Actions = []string{"Choose zodiac", `Say "now": here`, "a: b", "it's"}
	full.FloatingSelected = true
	full.FloatingBodies = []string{"North Node", "Nadir"}
	full.Frames = []store.FrameRecord{{Floating: true, Zodiac: "sidereal Lahiri", HasZodiac: true}}
	if err := h.Write(full); err != nil {
		t.Fatal(err)
	}
	h.Close()
	h = open(t)
	before := folder(t, dir)
	for _, want := range []string{"drawn:", "actions:", "Fortune", "North Node", "frames:", "Lahiri", "selected: true"} {
		if !strings.Contains(before, want) {
			t.Fatalf("the session written for the test lacks %q:\n%s", want, before)
		}
	}
	m := quit(t, started(New(Options{Session: h}), nil))
	if err := m.WriteErr(); err != nil {
		t.Fatalf("the write: %v", err)
	}
	if after := folder(t, dir); after != before {
		t.Errorf("quit changed the session:\nbefore %s\nafter  %s", before, after)
	}
}

// The same with the charts set up, so the sitting writes what it holds: the
// frame records, the drawn set, the aspects and the view come back as read,
// and every field the screen does not use is kept.
func TestQuitWithChartsSetUpWritesEveryFieldBack(t *testing.T) {
	dir := sessionSandbox(t)
	h := open(t)
	_, aspects := registries()
	full := h.Session()
	full.Drawn = []string{"Sun", "Moon", "Fortune", "Zork"}
	full.Aspects = []string{aspects[0].Kind.Name, aspects[2].Kind.Name, "Quux"}
	full.View = "Second"
	full.Actions = []string{"Choose zodiac", `Say "now": here`, "a: b", "it's"}
	full.FloatingBodies = []string{"Sun", "North Node", "Nadir-ish"}
	full.Frames = []store.FrameRecord{{Floating: true, Zodiac: "sidereal Lahiri", HasZodiac: true, Nodes: recipe.NodesTrueNatural, HasNodes: true}}
	if err := h.Write(full); err != nil {
		t.Fatal(err)
	}
	h.Close()
	before := folder(t, dir)
	for _, want := range []string{"drawn: Sun,Moon,Fortune,Zork", "aspects: ", "view: Second", "actions:", "frames:", "Lahiri"} {
		if !strings.Contains(before, want) {
			t.Fatalf("the session written for the test lacks %q:\n%s", want, before)
		}
	}
	d := startRestored(t)
	if !d.m.sit.HasCharts() {
		t.Fatal("the charts are not set up")
	}
	m := d.quit()
	if err := m.WriteErr(); err != nil {
		t.Fatalf("the write: %v", err)
	}
	if after := folder(t, dir); after != before {
		t.Errorf("quit changed the session:\nbefore %s\nafter  %s", before, after)
	}
}

// D14: an index changed by someone else after it was read is replaced at quit
// and kept; the Log says so at the next start, once (decision 0115).
func TestQuitKeepsAnIndexChangedOutsideAndTheNextStartSaysIt(t *testing.T) {
	dir := sessionSandbox(t)
	h := open(t)
	m := New(Options{Session: h})
	outside := "version: 1\nname: scratch\ndrawn: Sun\nfloating:\n  selected: false\n"
	if err := os.WriteFile(filepath.Join(dir, "index"), []byte(outside), 0o600); err != nil {
		t.Fatal(err)
	}
	m = quit(t, m)
	if m.WriteErr() != nil {
		t.Errorf("the write at quit: %v", m.WriteErr())
	}
	if said(m, keptLine) != 0 {
		t.Error("the quitting window said the line; it is for the next start")
	}
	if kept := keptIndexes(t, dir); len(kept) != 1 || kept[0] != outside {
		t.Errorf("kept %q, want the outside index", kept)
	}
	h.Close()
	h2 := open(t)
	next := New(Options{Session: h2})
	var cmds []tea.Cmd
	for range 2 {
		nm, cmd := next.Update(tea.WindowSizeMsg{Width: 132, Height: 40})
		next, cmds = nm.(Model), append(cmds, cmd)
	}
	if n := said(next, keptLine); n != 1 {
		t.Errorf("the next start said the line %d times, want once: %q", n, next.Reports())
	}
	// The said file is marked on disk by the screen's command, so a third
	// start says nothing.
	for _, c := range cmds {
		runAll(c)
	}
	h2.Close()
	if got := open(t).Unseen(); len(got) != 0 {
		t.Errorf("a third start would say it again: %v", got)
	}
}

// runAll runs cmd and, for a batch, each command in it, dropping their messages.
func runAll(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	if b, ok := cmd().(tea.BatchMsg); ok {
		for _, c := range b {
			runAll(c)
		}
	}
}

// keptIndexes are the texts of the indexes kept in the session folder dir.
func keptIndexes(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(filepath.Join(dir, ".revisions", "replaced"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		b, err := os.ReadFile(filepath.Join(dir, ".revisions", "replaced", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, string(b))
	}
	return out
}

// An index that cannot be read whole opens nothing: the start says why, and
// the session folder is as it was.
func TestAnUnreadableSessionIsSaidAndLeftAlone(t *testing.T) {
	dir := sessionSandbox(t)
	open(t).Close()
	if err := os.WriteFile(filepath.Join(dir, "index"), []byte("version: 1\nname: scratch\nlater: 1\nfloating:\n  selected: false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := folder(t, dir)
	_, err := store.OpenScratch(store.ChartsDir())
	if err == nil {
		t.Fatal("an index with an unknown key was opened")
	}
	if said := SessionRefusal(err); !strings.HasPrefix(said, "Sextile can't start: The session in ") || !strings.Contains(said, "cannot be read whole") || !strings.Contains(said, "Your session was not changed.") {
		t.Errorf("the refusal is not said:\n%s", said)
	}
	if after := folder(t, dir); after != before {
		t.Errorf("a refused session changed:\nbefore %s\nafter  %s", before, after)
	}
}

// The view is finished only once the start is in and nothing asked is still
// out (decision 0046).
func TestTheViewIsFinishedOnlyWhenNothingIsOut(t *testing.T) {
	m := New(Options{})
	if m.Settled() {
		t.Fatal("finished before the start")
	}
	if m = started(m, nil); !m.Settled() {
		t.Fatal("not finished after a start with nothing asked")
	}
	gate := make(chan struct{})
	m.acts.writers.Want("write", func(context.Context) (landing, error) {
		<-gate
		return nil, nil
	})
	if m.Settled() {
		t.Fatal("finished while a writer runs")
	}
	close(gate)
}
