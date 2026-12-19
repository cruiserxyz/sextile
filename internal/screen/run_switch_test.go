package screen

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/store"
)

// heldWriter starts a restored screen whose Yes asks a writer that the runner
// holds, and presses Yes.
func heldWriter(t *testing.T) (*driver, *holdRunner) {
	t.Helper()
	openCopies(t, [2]string{"anna.as", annaPool})
	pool(t, "anna.as", annaMoved)
	r := &holdRunner{}
	d := startRestoredWith(t, r)
	if _, ok := d.question(); !ok {
		t.Fatalf("no question at the start (popups %v)", d.popupKinds())
	}
	r.hold()
	d.send(keyMsg("y"))
	if r.count() == 0 {
		t.Fatal("Yes asked no work")
	}
	return d, r
}

// cmdMsgs runs cmd as the program would, batches and sequences opened, and
// returns the messages that came within the wait; a command still blocked
// then is left.
func cmdMsgs(cmd tea.Cmd, within time.Duration) []tea.Msg {
	got := make(chan tea.Msg, 64)
	var run func(tea.Cmd)
	run = func(c tea.Cmd) {
		if c == nil {
			return
		}
		go func() {
			msg := c()
			if v := reflect.ValueOf(msg); v.Kind() == reflect.Slice && v.Type().Elem() == reflect.TypeFor[tea.Cmd]() {
				for i := range v.Len() {
					run(v.Index(i).Interface().(tea.Cmd))
				}
				return
			}
			got <- msg
		}()
	}
	run(cmd)
	var msgs []tea.Msg
	end := time.After(within)
	for {
		select {
		case m := <-got:
			msgs = append(msgs, m)
		case <-end:
			return msgs
		}
	}
}

// readersStop delivers the end of every reader out, as their commands would
// once stopped.
func (d *driver) readersStop() *driver {
	for d.m.readers > 0 {
		d.send(readerStoppedMsg{})
	}
	return d
}

// A switch waits for a writer that had begun and applies its answer before
// the session is written; meanwhile no key does work. Only then does the run
// end for the switch.
func TestASwitchWaitsForAWriterAndAppliesItFirst(t *testing.T) {
	d, r := heldWriter(t)
	h := d.m.opt.Session
	cp, _ := h.CopyOf("anna.as")
	d.send(SwitchMsg{Identity: "s_other"})
	if d.m.st.End() != state.Leaving {
		t.Fatalf("after a switch the end is %v", d.m.st.End())
	}
	if d.m.readers == 0 || d.m.stopReader == nil {
		t.Fatal("no reader out for the writer owed")
	}
	stopped := 0
	d.m.stopReader = func() { stopped++ }
	d.send(noticeOverMsg{gen: d.m.st.Notice().Gen + 1}) // any update runs the leave again
	if stopped != 0 {
		t.Fatal("the leave stopped the reader while a writer was still owed")
	}
	cursor := d.m.sit.Cursor()
	for _, k := range []tea.Msg{keyMsg("q"), keyMsg("j"), tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 3, Y: 3}} {
		d.send(k)
	}
	if d.m.st.End() != state.Leaving || d.m.SwitchTo() != "" || d.m.sit.Cursor() != cursor {
		t.Fatalf("input while leaving did work: end %v (to %q), cursor %v from %v", d.m.st.End(), d.m.SwitchTo(), d.m.sit.Cursor(), cursor)
	}
	d.send(readerStoppedMsg{}) // the reader out ends: the writer is still held
	if d.m.st.End() != state.Leaving {
		t.Fatalf("with a writer still held the switch moved the end to %v", d.m.st.End())
	}
	owed := d.m.eng.Pending()
	r.release()
	answers := 0
	for d.m.eng.Pending() > 0 {
		msg, ok := d.m.eng.Next(t.Context())
		if !ok {
			t.Fatal("an answer owed never came")
		}
		d.send(msg)
		answers++
	}
	if answers > owed {
		t.Errorf("leaving asked new work: %d answers came for %d owed", answers, owed)
	}
	d.readersStop()
	if d.m.st.End() != state.Ended || d.m.SwitchTo() != "s_other" {
		t.Fatalf("once the writer answered: end %v, to %q", d.m.st.End(), d.m.SwitchTo())
	}
	if differs(d, 0) {
		t.Error("the writer's answer was not applied before the switch wrote the session")
	}
	if got := readFile(t, h.CopyPath(cp.File)); got != annaMoved {
		t.Errorf("the copy holds %q", got)
	}
	if s := h.Session(); len(s.Revisions) != 1 {
		t.Errorf("the session written holds revisions %+v, want the one Yes made", s.Revisions)
	}
}

// With nothing owed, the leave writes the session at once, ends the run for
// the switch, and its command closes the engine and quits the program.
func TestASwitchsLastCommandClosesTheEngineAndQuits(t *testing.T) {
	sessionSandbox(t)
	d := startRestored(t)
	d.readersStop()
	next, cmd := d.m.Update(SwitchMsg{Identity: "s_other"})
	m := next.(Model)
	if m.st.End() != state.Ended {
		t.Fatalf("with nothing owed the switch did not end the run: %v", m.st.End())
	}
	quits := slices.ContainsFunc(cmdMsgs(cmd, 5*time.Second), func(msg tea.Msg) bool { _, ok := msg.(tea.QuitMsg); return ok })
	if !quits {
		t.Fatal("the switch's commands never quit the program")
	}
	if _, ok := m.eng.Next(t.Context()); ok {
		t.Error("the engine still answers after the leave closed it")
	}
}

// A writer that never answers cancels the switch at the wait's end: the
// screen runs on, keys work again, and the notice says why.
func TestAWriterThatNeverAnswersCancelsTheSwitch(t *testing.T) {
	d, r := heldWriter(t)
	defer r.release()
	var waited []time.Duration
	d.m.opt.Wait = func(w time.Duration) <-chan time.Time {
		waited = append(waited, w)
		c := make(chan time.Time, 1)
		c <- time.Time{}
		return c
	}
	next, cmd := d.m.Update(SwitchMsg{Identity: "s_other"})
	d.m = next.(Model)
	over := slices.ContainsFunc(cmdMsgs(cmd, time.Second), func(msg tea.Msg) bool { o, ok := msg.(switchOverMsg); return ok && o.gen == d.m.switchGen })
	if !over || !slices.Contains(waited, 5*time.Second) {
		t.Fatalf("the switch set no five-second wait (waits %v)", waited)
	}
	d.send(switchOverMsg{gen: d.m.switchGen - 1}) // an older wait's end changes nothing
	if d.m.st.End() != state.Leaving {
		t.Fatalf("an older wait's end moved the end to %v", d.m.st.End())
	}
	d.send(switchOverMsg{gen: d.m.switchGen})
	if d.m.st.End() != state.Running || d.m.SwitchTo() != "" {
		t.Fatalf("after the wait: end %v, to %q", d.m.st.End(), d.m.SwitchTo())
	}
	if n := d.m.st.Notice().Text; n != "Not switched: work on this session did not finish in time." {
		t.Errorf("the notice is %q", n)
	}
	if d.m.inputClosed() {
		t.Error("keys still do nothing after the switch was cancelled")
	}
	if d.m.eng.Pending() == 0 {
		t.Error("the cancel dropped the work still owed")
	}
}

// A session that cannot be written is not left: the switch is cancelled, the
// screen runs on, and the notice says the write failed.
func TestASwitchThatCannotWriteIsCancelled(t *testing.T) {
	twoCharts(t)
	d := startRestored(t)
	d.key(" ") // Now selected: the session to write is not the one read
	var dirs []string
	_ = filepath.WalkDir(store.SessionsDir(), func(p string, e fs.DirEntry, err error) error {
		if err == nil && e.IsDir() {
			dirs = append(dirs, p)
		}
		return nil
	})
	for _, p := range dirs {
		if err := os.Chmod(p, 0o500); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		for _, p := range dirs {
			_ = os.Chmod(p, 0o700)
		}
	})
	edited, floating := d.m.sessionToWrite().Slots, d.m.sessionToWrite().FloatingSelected
	d.send(SwitchMsg{Identity: "s_other"})
	d.readersStop()
	if d.m.st.End() != state.Running || d.m.SwitchTo() != "" {
		t.Fatalf("after a failed write: end %v, to %q", d.m.st.End(), d.m.SwitchTo())
	}
	if n := d.m.st.Notice().Text; n != "Not switched: this session could not be written (permission denied)." {
		t.Errorf("the notice is %q", n)
	}
	if !reflect.DeepEqual(d.m.sessionToWrite().Slots, edited) || d.m.sessionToWrite().FloatingSelected != floating {
		t.Fatal("the failed switch lost the edit")
	}
	for _, p := range dirs {
		_ = os.Chmod(p, 0o700)
	}
	d.send(SwitchMsg{Identity: "s_other"})
	d.readersStop()
	if w := d.m.opt.Session.Session(); d.m.st.End() != state.Ended || !reflect.DeepEqual(w.Slots, edited) || w.FloatingSelected != floating {
		t.Errorf("a switch once the folder can be written: end %v, written slots %+v", d.m.st.End(), d.m.opt.Session.Session().Slots)
	}
}

// A quit from outside while leaving takes over: the switch is dropped and
// the run ends as a quit.
func TestAQuitFromOutsideWhileLeavingEndsAsAQuit(t *testing.T) {
	for name, quit := range map[string]tea.Msg{"a signal": EndMsg{}, "ctrl+c": tea.KeyMsg{Type: tea.KeyCtrlC}} {
		t.Run(name, func(t *testing.T) {
			d, r := heldWriter(t)
			defer r.release()
			d.send(SwitchMsg{Identity: "s_other"})
			next, cmd := d.m.Update(quit)
			d.m = next.(Model)
			if cmd == nil { // the quit's own path, held by the end-of-run tests
				t.Errorf("%s while leaving started no quit", name)
			}
			if d.m.st.End() != state.Ending || d.m.st.SwitchTo() != "" {
				t.Errorf("after %s while leaving: end %v, to %q", name, d.m.st.End(), d.m.st.SwitchTo())
			}
		})
	}
}

// A screen started again after a refused switch says why as it starts.
func TestAStartNoticeIsGivenAsTheScreenStarts(t *testing.T) {
	m := New(Options{SwitchRefused: &store.OpenError{Kind: store.OpenHeld, Folder: "/s/s_other", Err: errors.New("held")}})
	msgs := cmdMsgs(m.Init(), 5*time.Second)
	i := slices.IndexFunc(msgs, func(msg tea.Msg) bool { _, ok := msg.(startNoticeMsg); return ok })
	if i < 0 {
		t.Fatal("the screen's start gives no notice")
	}
	next, _ := m.Update(msgs[i])
	if got := next.(Model).st.Notice().Text; got != "Not switched: another Sextile window holds that session." {
		t.Errorf("the start's notice is %q", got)
	}
	if cmds := New(Options{}).startCmds(); cmds[len(cmds)-1] != nil {
		t.Error("a screen with no start notice gives one")
	}
}

// A minute tick while leaving keeps the clock armed, so a cancelled switch
// finds Now still following it; no prefetch rest is armed while leaving.
func TestLeavingKeepsTheClockAndArmsNoPrefetch(t *testing.T) {
	d, r := heldWriter(t)
	defer r.release()
	if !d.m.sit.FollowsClock() {
		t.Skip("the restored screen's Now does not follow the clock")
	}
	d.send(SwitchMsg{Identity: "s_other"})
	d.m.opt.Wait = func(time.Duration) <-chan time.Time {
		c := make(chan time.Time, 1)
		c <- time.Time{}
		return c
	}
	d.m.pre.resting = false
	d.send(keyMsg("j"))
	d.send(prefetchIdleMsg{seq: d.m.pre.seq - 1})
	if d.m.pre.resting {
		t.Error("leaving armed the prefetch's rest")
	}
	gen := d.m.nowTickGen
	next, cmd := d.m.Update(nowTickMsg{gen: gen})
	d.m = next.(Model)
	armed := slices.ContainsFunc(cmdMsgs(cmd, time.Second), func(msg tea.Msg) bool {
		n, ok := msg.(nowTickMsg)
		return ok && n.gen == d.m.nowTickGen && n.gen != gen
	})
	if !armed {
		t.Error("a minute tick while leaving armed no next tick")
	}
	next, cmd = d.m.Update(switchOverMsg{gen: d.m.switchGen})
	d.m = next.(Model)
	now := slices.ContainsFunc(cmdMsgs(cmd, time.Second), func(msg tea.Msg) bool { n, ok := msg.(nowTickMsg); return ok && n.gen == d.m.nowTickGen })
	if d.m.st.End() != state.Running || !now {
		t.Error("a cancelled switch does not have Now catch up with the clock at once")
	}
}

// Status names the session open in this window, never scratch for another.
func TestStatusNamesTheOpenSession(t *testing.T) {
	sessionSandbox(t)
	for _, c := range []struct {
		scratch    bool
		name, want string
	}{{false, "Anna's readings", "Anna's readings"}, {false, "", "unnamed session"}, {true, "", "scratch"}, {true, "Client readings", "Client readings"}} {
		open := store.NewSession
		if c.scratch {
			open = store.OpenScratch
		}
		h, err := open(store.ChartsDir())
		if err != nil {
			t.Fatal(err)
		}
		if c.name != "" {
			if err := h.Rename(c.name); err != nil {
				t.Fatal(err)
			}
		}
		m := New(Options{Session: h})
		line, details := m.sessionLine(), m.sessionDetails()
		if !strings.HasPrefix(line, c.want+" ") || !strings.Contains(line, h.Identity()) {
			t.Errorf("Status's line for %q is %q", c.want, line)
		}
		if !strings.Contains(details, c.want+" (this window)") || (c.want != "scratch" && strings.Contains(details, "scratch (this window)")) {
			t.Errorf("Status's Session tab for %q is %q", c.want, details)
		}
		h.Close()
	}
}

// A refused session's notice keeps its cause, however long the path before it.
func TestARefusedSwitchKeepsItsCause(t *testing.T) {
	err := &store.OpenError{Kind: store.OpenIndex, Folder: "/srv/lee/" + strings.Repeat("Client Work/", 8) + "s_b", Err: fmt.Errorf("index: %w", errors.New("bad header"))}
	if got := switchRefusedWords(err); got != "Not switched: that session cannot be opened (bad header)." {
		t.Errorf("the notice is %q", got)
	}
}
