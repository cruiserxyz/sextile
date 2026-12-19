package main

import (
	"errors"
	"os"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/screen"
	"github.com/cruiserxyz/sextile/internal/settings"
	"github.com/cruiserxyz/sextile/internal/store"
)

// endedFor is a final model that ended to switch to a session.
type endedFor string

func (endedFor) Init() tea.Cmd                         { return nil }
func (e endedFor) Update(tea.Msg) (tea.Model, tea.Cmd) { return e, nil }
func (endedFor) View() string                          { return "" }
func (e endedFor) SwitchTo() string                    { return string(e) }

// opened opens the scratch session and one more, closed, for a switch test.
func opened(t *testing.T) (l *launch, other string) {
	t.Helper()
	inHome(t, t.TempDir())
	h, err := store.OpenScratch(store.ChartsDir())
	if err != nil {
		t.Fatal(err)
	}
	n, err := store.NewSession(store.ChartsDir())
	if err != nil {
		t.Fatal(err)
	}
	other = n.Identity()
	n.Close()
	l = &launch{session: h}
	t.Cleanup(func() { l.session.Close() })
	return l, other
}

// heldElsewhere says whether identity is held, as another window finds it.
func heldElsewhere(t *testing.T, identity string) bool {
	t.Helper()
	h, err := store.OpenExisting(store.ChartsDir(), identity)
	if err == nil {
		h.Close()
		return false
	}
	var oe *store.OpenError
	if !errors.As(err, &oe) || oe.Kind != store.OpenHeld {
		t.Fatalf("opening %s: %v", identity, err)
	}
	return true
}

// A run ends for a switch only when it ended well and no signal came.
func TestOnlyAWellEndedRunSwitches(t *testing.T) {
	for _, c := range []struct {
		name      string
		status    int
		final     tea.Model
		signalled bool
		want      string
	}{
		{"a switch", 0, endedFor("s_b"), false, "s_b"},
		{"a signal during the switch", 0, endedFor("s_b"), true, ""},
		{"a failed run", 1, endedFor("s_b"), false, ""},
		{"no switch", 0, endedFor(""), false, ""},
		{"a model without a switch", 0, nil, false, ""},
	} {
		if got := ranFrom(c.status, c.final, c.signalled).switchTo; got != c.want {
			t.Errorf("%s: switches to %q, want %q", c.name, got, c.want)
		}
	}
}

// A → B → A: each switch starts a screen on the chosen session, the left one
// let go; the last run's status is the program's.
func TestSwitchesRunEachChosenSessionInTurn(t *testing.T) {
	l, other := opened(t)
	scratch := l.session.Identity()
	ends := []ran{{switchTo: other}, {switchTo: scratch}, {status: 3}}
	var held []string
	status := runScreens(screen.Model{}, l, screen.Config{}, settings.Flags{}, func(tea.Model) ran {
		held = append(held, l.session.Identity())
		r := ends[0]
		ends = ends[1:]
		return r
	})
	if want := []string{scratch, other, scratch}; len(held) != 3 || held[0] != want[0] || held[1] != want[1] || held[2] != want[2] {
		t.Fatalf("the runs held %v, want %v", held, want)
	}
	if status != 3 {
		t.Errorf("the program's status is %d, want the last run's 3", status)
	}
	if heldElsewhere(t, other) {
		t.Error("the session left last is still held")
	}
}

// The chosen session is opened while the left one is still held.
func TestASwitchOpensTheChosenBeforeLettingTheLeftGo(t *testing.T) {
	l, other := opened(t)
	left := l.session.Identity()
	opener := openChosen
	t.Cleanup(func() { openChosen = opener })
	leftHeld := false
	openChosen = func(dir, identity string) (*store.SessionHandle, error) {
		leftHeld = heldElsewhere(t, left)
		return opener(dir, identity)
	}
	opt := nextOptions(other, l, settings.Flags{})
	if !leftHeld {
		t.Error("the left session was let go before the chosen one was opened")
	}
	if opt.Session != l.session || l.session.Identity() != other || opt.SwitchRefused != nil {
		t.Fatalf("after the switch the screen gets %v, refused %v", l.session.Identity(), opt.SwitchRefused)
	}
	if heldElsewhere(t, left) {
		t.Error("the left session is still held after the switch")
	}
	if !heldElsewhere(t, other) {
		t.Error("the chosen session is not held after the switch")
	}
}

// A chosen session that cannot be opened starts the left one again, on the
// handle never let go, and the screen is told why.
func TestAChosenSessionThatCannotOpenStartsTheLeftOneAgain(t *testing.T) {
	l, other := opened(t)
	elsewhere, err := store.OpenExisting(store.ChartsDir(), other) // another window holds it
	if err != nil {
		t.Fatal(err)
	}
	defer elsewhere.Close()
	left := l.session
	opt := nextOptions(other, l, settings.Flags{})
	if l.session != left || opt.Session != left {
		t.Fatalf("a refused switch gave the screen %v", opt.Session)
	}
	var oe *store.OpenError
	if !errors.As(opt.SwitchRefused, &oe) || oe.Kind != store.OpenHeld {
		t.Errorf("the screen is told %v, want the chosen session held", opt.SwitchRefused)
	}
	if !heldElsewhere(t, left.Identity()) {
		t.Error("the left session was let go during a refused switch")
	}
}

// A real signal is counted: a run it came during never switches.
func TestTheSignalWatchCountsASignal(t *testing.T) {
	var got atomic.Bool
	stop := endOnSignal(tea.NewProgram(endedFor("")), func(int) {}, &got)
	if err := syscall.Kill(os.Getpid(), syscall.SIGHUP); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	stop()
	if !got.Load() {
		t.Error("a signal during the run was not counted")
	}
}

// Unusable settings stop the switch before the chosen session is locked.
func TestUnusableSettingsTakeNoLockOnTheChosen(t *testing.T) {
	l, other := opened(t)
	left := l.session
	if err := os.MkdirAll(settings.Path(), 0o700); err != nil { // a folder where the file is
		t.Fatal(err)
	}
	_, _ = nextScreen(other, l, screen.Config{}, settings.Flags{})
	if l.session != left {
		t.Error("the switch went ahead with unusable settings")
	}
	if heldElsewhere(t, other) {
		t.Error("unusable settings left the chosen session locked")
	}
}
