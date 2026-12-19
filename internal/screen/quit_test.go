package screen

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/screen/ask"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/store"
)

// holdRunner starts the engine's work at once, as the program's runner does,
// except while held: then each run waits until the test releases it.
type holdRunner struct {
	mu      sync.Mutex
	holding bool
	held    []func()
}

func (r *holdRunner) Go(_ ask.Key, job func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.holding {
		r.held = append(r.held, job)
		return
	}
	go job()
}

func (r *holdRunner) After(_ ask.Key, d time.Duration, fire func()) func() bool {
	return time.AfterFunc(d, fire).Stop
}

func (r *holdRunner) Closing() { r.release() }

func (r *holdRunner) hold() {
	r.mu.Lock()
	r.holding = true
	r.mu.Unlock()
}

// release runs every held run, in the order asked, and holds no more.
func (r *holdRunner) release() {
	r.mu.Lock()
	jobs := r.held
	r.held, r.holding = nil, false
	r.mu.Unlock()
	for _, j := range jobs {
		j()
	}
}

func (r *holdRunner) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.held)
}

// Yes to the changed-charts question, then q before the refresh it asked has
// begun: the old screen ended at the key and never ran the refresh, so nothing
// is taken. The copy keeps its version, no revision is kept, the chart and its
// mark stay, the Log says nothing of a new version, and the quit writes the
// session as it was shown (judge recording 35-changed-at-start~race).
func TestAQuitBeforeTheRefreshBeginsTakesNothing(t *testing.T) {
	dir := openCopies(t, [2]string{"anna.as", annaPool})
	pool(t, "anna.as", annaMoved)
	r := &holdRunner{}
	d := startRestoredWith(t, r)
	if _, ok := d.question(); !ok {
		t.Fatalf("no question at the start (popups %v, reports %q)", d.popupKinds(), d.m.Reports())
	}
	h := d.m.opt.Session
	cp, _ := h.CopyOf("anna.as")
	r.hold()
	d.send(keyMsg("y"))
	if r.count() == 0 {
		t.Fatal("Yes asked no work")
	}
	d.send(keyMsg("q"))
	// the refresh's job starts now, after the quit key, as the judge's race
	// order has it
	r.release()
	m := d.quit()
	if err := m.WriteErr(); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(dir, cp.File)); got != annaPool {
		t.Errorf("the copy was refreshed after the quit: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, ".revisions")); err == nil {
		if got := folder(t, filepath.Join(dir, ".revisions")); got != "" {
			t.Errorf("a revision was kept after the quit: %q", got)
		}
	}
	if d.reported("Anna changed in its file, the new version is shown") {
		t.Errorf("the Log said the new version after the quit: %q", d.m.Reports())
	}
	if got := d.slots().All()[0].Chart.Place.Name; got != "Munich, Germany" {
		t.Errorf("the chart shows %q after the quit", got)
	}
	if !differs(d, 0) {
		t.Error("the chart's changed mark went though nothing was taken")
	}
	h = open(t)
	defer h.Close()
	if got := h.Session().Slots; len(got) != 1 || got[0].Chart.Place.Name != "Munich, Germany" || !got[0].Selected {
		t.Errorf("the quit wrote %+v", got)
	}
}

// The quit key's own command ends the engine: run on a settled screen with no
// reader out, it returns the engine's end, and the quit goes on from it.
func TestTheQuitKeysCommandEndsTheEngine(t *testing.T) {
	sessionSandbox(t)
	d := startRestored(t)
	next, cmd := d.m.Update(keyMsg("q"))
	d.m = next.(Model)
	if cmd == nil {
		t.Fatal("the quit key returned no command")
	}
	got := make(chan any, 1)
	go func() { got <- cmd() }()
	select {
	case msg := <-got:
		if _, ok := msg.(engineClosedMsg); !ok {
			t.Fatalf("the quit key's command returned %T", msg)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the quit key's command did not end the engine")
	}
}

// A title write that began before the quit and ended after it is not applied,
// its failure included: the old screen never saw it.
func TestATitleWrittenAfterTheQuitIsNotApplied(t *testing.T) {
	sessionSandbox(t)
	d := startRestored(t)
	d.send(keyMsg("q"))
	d.m.readers++
	d.send(titleWrittenMsg{l: ask.Landing[uint64, titleWritten]{Current: false, Err: errors.New("the disk is full")}})
	if d.reported("the disk is full") {
		t.Errorf("a title write that ended after the quit was applied: %q", d.m.Reports())
	}
}

// A restore's admit that ended after the quit is still applied: the store
// holds what it did, and the session the quit writes must agree with it.
func TestAnAdmitEndingAfterTheQuitIsApplied(t *testing.T) {
	openCopies(t, [2]string{"anna.as", annaPool})
	d := startRestored(t)
	slot := d.slots().All()[0]
	d.send(keyMsg("q"))
	d.m.readers++
	d.send(admittedMsg{l: ask.Landing[string, admitted]{Current: false,
		Value: admitted{rec: slot.Chart, sit: d.m.sit.ID(), err: errors.New("no room")}}})
	if !d.reported("could not be copied") {
		t.Errorf("an admit that ended after the quit was not applied: %q", d.m.Reports())
	}
}

// After the quit key, an answer asked before it and ending after it lands
// fenced and is not applied: the old screen ended at the key and never saw
// it. One that landed before the key still is.
func TestAnActEndingAfterTheQuitIsNotApplied(t *testing.T) {
	sessionSandbox(t)
	d := startRestored(t)
	late := func(t *door.Act) { t.Say(door.GroupSextile, "late") }
	d.send(keyMsg("q"))
	d.m.readers++ // the reader the landing came by
	d.send(landingMsg{l: ask.Landing[any, landing]{Current: false, Value: late}})
	if d.reported("late") {
		t.Errorf("an act that ended after the quit was applied: %q", d.m.Reports())
	}
	d.m.readers++
	d.send(landingMsg{l: ask.Landing[any, landing]{Current: true, Value: func(t *door.Act) { t.Say(door.GroupSextile, "before") }}})
	if !d.reported("before") {
		t.Errorf("an act that landed before the quit was not applied: %q", d.m.Reports())
	}
}

// A restore's admit that took a copy and ended after the quit is applied: the
// chart names the copy the store holds, so the session the quit writes does.
func TestASuccessfulAdmitEndingAfterTheQuitNamesTheCopy(t *testing.T) {
	openCopies(t, [2]string{"anna.as", annaPool})
	d := startRestored(t)
	slot := d.slots().All()[0]
	d.send(keyMsg("q"))
	d.m.readers++
	copied := store.CopyEntry{File: "c_0123456789abcdef.as", OriginFile: "anna.as"}
	d.send(admittedMsg{l: ask.Landing[string, admitted]{Current: false,
		Value: admitted{rec: slot.Chart, sit: d.m.sit.ID(), copy: copied}}})
	if got := d.slots().All()[0].Chart.Source.File; got != copied.File {
		t.Errorf("after an admit that ended after the quit the chart names %q, want the copy %q", got, copied.File)
	}
}

// The quit key's own command hands the work still held to the runner and ends
// the engine: nothing is left held, and the command returns the engine's end.
func TestTheQuitKeysCommandHandsHeldWorkToTheRunner(t *testing.T) {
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
	next, cmd := d.m.Update(keyMsg("q"))
	d.m = next.(Model)
	if cmd == nil {
		t.Fatal("the quit key returned no command")
	}
	got := make(chan any, 1)
	go func() { got <- cmd() }()
	select {
	case msg := <-got:
		if _, ok := msg.(engineClosedMsg); !ok {
			t.Fatalf("the quit key's command returned %T", msg)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the quit key's command did not end the engine")
	}
	if n := r.count(); n != 0 {
		t.Errorf("%d piece(s) of work still held after the quit key's command", n)
	}
}
