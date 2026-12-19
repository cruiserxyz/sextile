package screen

import (
	"context"
	"github.com/cruiserxyz/sextile/internal/screen/ask"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/screen/yesno"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// The restore's tests start the screen over a real session folder and charts
// folder, with a city, and drive it by its messages: the start's answers, then
// every answer the engine gives, delivered one at a time, as the reader the
// screen keeps out would. Every chart is a constructed synthetic input, read by
// the real Astrolog.

const (
	annaMoved = "@AI780\n-qb Sep 23 1995 6:00pm DT 1E 13:24E 52:31N\n-zi \"Anna\" \"Berlin, Germany\"\n"
	bobPool   = "@AI780\n-qb Jun 21 1985 3:15pm DT 1E 5:07E 52:05N\n-zi \"Bob\" \"Utrecht, Netherlands\"\n"
)

// restoreNow is the clock of every restore test.
var restoreNow = time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

var berlinCity = location.Candidate{Source: "preferences", Place: location.RawPlace{
	Name: "Berlin", Country: "DE", Lat: 52.52, Lon: 13.405, LatPresent: true, LonPresent: true, TZ: "Europe/Berlin"}}

// The registries are Astrolog's own, read once for the package's tests.
var (
	registriesOnce sync.Once
	objectRows     []aspect.RegistryObject
	aspectRows     []aspect.RegistryAspect
)

func registries() ([]aspect.RegistryObject, []aspect.RegistryAspect) {
	registriesOnce.Do(func() {
		_, _ = question.ProbeEphemeris(context.Background()) // what the start's probe leaves behind
		objectRows, _ = question.ObjectRegistry(context.Background())
		aspectRows, _ = question.AspectRegistry(context.Background())
	})
	return objectRows, aspectRows
}

// restoreRegistry is the object list the restore resolves names in.
func restoreRegistry() []aspect.RegistryObject {
	o, _ := registries()
	return o
}

// object is the registry's object called name.
func object(name string) aspect.Object {
	o, _ := aspect.Registry(restoreRegistry()).ByName(name)
	return o
}

func objSun() aspect.Object  { return object("Sun") }
func objMoon() aspect.Object { return object("Moon") }
func objMars() aspect.Object { return object("Mars") }
func objNode() aspect.Object { return object("North Node") }

// pool writes a chart file into the charts folder.
func pool(t *testing.T, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(store.ChartsDir(), name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// copyIn takes a copy of the pool file name into the session and returns the
// record a quit would have written for it: what Astrolog reads in the copy.
func copyIn(t *testing.T, h *store.SessionHandle, name string) store.SessionChart {
	t.Helper()
	cp, err := h.Admit(name, func(path string) error { return question.CheckStaged(context.Background(), path) })
	if err != nil {
		t.Fatal(err)
	}
	return readCopy(t, h, cp.File)
}

// readCopy is the record of the copy file as Astrolog reads it.
func readCopy(t *testing.T, h *store.SessionHandle, file string) store.SessionChart {
	t.Helper()
	src := store.ChartSource{Kind: store.ChartKindFile, File: file}
	p, err := question.ResolvePickedChartIn(context.Background(), h.Dir(), store.NamedChart{Source: src})
	if err != nil {
		t.Fatal(err)
	}
	return store.SessionChart{ID: store.Slugify(p.Label.Name), Name: p.Label.Name, When: p.When, Place: p.Place, Source: src}
}

// writeSession writes s through h and closes h, so the screen opens it anew.
func writeSession(t *testing.T, h *store.SessionHandle, s store.Session) {
	t.Helper()
	if err := h.Write(s); err != nil {
		t.Fatal(err)
	}
	h.Close()
}

// driver is a screen under test and the way its answers reach it.
type driver struct {
	t *testing.T
	m Model
}

// startRestored is the screen started on the scratch session with a city:
// the start's answers in, the charts restored, and everything they asked
// answered.
func startRestored(t *testing.T) *driver {
	t.Helper()
	return startRestoredWith(t, nil)
}

// inOrder starts the engine's work one piece at a time, in the order it was
// asked, so the answers land in that order and two runs of a test draw the
// same frames.
type inOrder struct{ last chan struct{} }

func (r *inOrder) Go(_ ask.Key, job func()) {
	before, done := r.last, make(chan struct{})
	r.last = done
	go func() {
		defer close(done)
		if before != nil {
			<-before
		}
		job()
	}()
}

func (r *inOrder) After(_ ask.Key, d time.Duration, fire func()) func() bool {
	return time.AfterFunc(d, fire).Stop
}

func (r *inOrder) Closing() {}

// startRestoredWith is startRestored with the engine's work started by run
// (nil: inOrder).
func startRestoredWith(t *testing.T, run ask.Runner) *driver {
	t.Helper()
	return startOn(t, open(t), run)
}

// startOn is startRestoredWith on the session h holds.
func startOn(t *testing.T, h *store.SessionHandle, run ask.Runner) *driver {
	t.Helper()
	if run == nil {
		run = &inOrder{}
	}
	m := New(offline(Options{Session: h, Now: func() time.Time { return restoreNow }, AskRunner: run}))
	m.width, m.height = 132, 40
	d := &driver{t: t, m: m}
	for _, msg := range []tea.Msg{probedMsg{}, ephemerisMsg{}, prefsMsg{candidate: &berlinCity},
		atlasMsg{index: []location.Indexed{}}, objectsMsg{rows: restoreRegistry()}, aspectsMsg{rows: func() []aspect.RegistryAspect { _, a := registries(); return a }()}} {
		d.send(msg)
	}
	if !d.m.sit.HasCharts() {
		t.Fatalf("no charts were set up (reports %q)", d.m.Reports())
	}
	return d.settle()
}

func (d *driver) send(msg tea.Msg) *driver {
	d.t.Helper()
	next, _ := d.m.Update(msg)
	d.m = next.(Model)
	return d
}

// settle delivers every answer the engine owes, and those they ask, until
// nothing is owed.
func (d *driver) settle() *driver {
	d.t.Helper()
	for d.m.eng.Pending() > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		msg, ok := d.m.eng.Next(ctx)
		cancel()
		if !ok {
			d.t.Fatal("an answer owed never came")
		}
		d.send(msg)
	}
	d.parityDraw()
	return d
}

// key presses k and delivers what it asks.
func (d *driver) key(k string) *driver {
	d.t.Helper()
	return d.send(keyMsg(k)).settle()
}

// quit presses q and ends the program as its reader would: the engine closes,
// every answer still coming lands, then the session is written.
func (d *driver) quit() Model {
	d.t.Helper()
	return d.quitBy(keyMsg("q"))
}

// quitBy is quit begun by msg instead of q.
func (d *driver) quitBy(msg tea.Msg) Model {
	d.t.Helper()
	already := d.m.isQuitting()
	next, cmd := d.m.Update(msg)
	d.m = next.(Model)
	if !d.m.isQuitting() || (!already && cmd == nil) {
		d.t.Fatalf("%T did not quit, or gave the loop no command to close the engine", msg)
	}
	d.m.eng.Close()
	d.send(engineClosedMsg{})
	for {
		msg, ok := d.m.eng.Next(context.Background())
		if !ok {
			break
		}
		d.send(msg)
	}
	next, cmd = d.m.Update(engineEndMsg{})
	d.m = next.(Model)
	if cmd == nil {
		d.t.Fatal("the quit did not end the program")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		d.t.Fatal("the quit did not end the program")
	}
	d.m.opt.Session.Close() // as main does once the program has returned
	return d.m
}

func (d *driver) slots() *store.Slots { return d.m.sit.Slots() }

// question is the changed-charts question on top, if it is.
func (d *driver) question() (yesno.Question, bool) {
	top, ok := d.m.topPopup()
	if !ok || top.p.Kind() != kindPoolChanged {
		return yesno.Question{}, false
	}
	q, ok := top.p.(yesno.Question)
	return q, ok
}

// questionText is the question as drawn, "" when it is not open.
func (d *driver) questionText() string {
	q, ok := d.question()
	if !ok {
		return ""
	}
	return ansi.Strip(d.m.live(q).Box(d.m.facts(), d.m.width, d.m.height))
}

// reported says whether a line holding part was reported.
func (d *driver) reported(part string) bool { return said(d.m, part) > 0 }

// popupKinds are the open popups' kinds.
func (d *driver) popupKinds() []state.PopupKind { return kinds(d.m) }

// readFile is a file's text.
func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
