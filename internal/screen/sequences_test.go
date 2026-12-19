package screen

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"pgregory.net/rapid"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/screen/ask"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	settingspopup "github.com/cruiserxyz/sextile/internal/screen/features/settings"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/testenv"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
)

// The generated sequences: a start, then steps drawn from every binding,
// typing, paste, mouse, resizes, the clock and the engine's own work, each
// answer and timer released when the sequence says so; after every Update
// the screen's rules (BrokenRules) must hold. A broken rule shrinks to its
// shortest sequence, written in words, which TestEveryRecordedSequence then
// replays from testdata/sequences.

// seqShort is the run every landing makes: fixed seeds, measured to fit the
// gate's budget of 90 s (1500: 56 s alone at GOMAXPROCS=4, 2026-12-10).
// SEXTILE_SEQ=long is the nightly run: new seeds until
// SEXTILE_SEQ_FOR (default 1h) is spent.
const (
	seqShortSeed   = 20261209
	seqShortChecks = 1500
	seqMaxSteps    = 60
)

// seqStarts are the ways a sequence begins.
var seqStarts = []string{"restored", "nocity", "unknowncity", "noastrolog", "empty", "dst"}

func TestGeneratedSequences(t *testing.T) {
	needAstrologForScreen(t)
	bases := seqBases(t)
	long := os.Getenv("SEXTILE_SEQ") == "long"
	checks, seed := seqShortChecks, int64(seqShortSeed)
	if v, err := strconv.Atoi(os.Getenv("SEXTILE_SEQ_CHECKS")); err == nil && v > 0 {
		checks = v
	}
	if long {
		seed = time.Now().UnixNano()
	}
	deadline := time.Now()
	if long {
		d := time.Hour
		if v := os.Getenv("SEXTILE_SEQ_FOR"); v != "" {
			if p, err := time.ParseDuration(v); err == nil {
				d = p
			}
		}
		deadline = deadline.Add(d)
	}
	seqReach = map[string]int{}
	defer func() {
		keys := slices.Sorted(maps.Keys(seqReach))
		var b strings.Builder
		for _, k := range keys {
			fmt.Fprintf(&b, " %s=%d", k, seqReach[k])
		}
		t.Logf("reach:%s", b.String())
	}()
	for round := 0; ; round++ {
		setRapid(t, seed+int64(round), checks)
		var last []string
		ok := t.Run(fmt.Sprintf("seed-%d", seed+int64(round)), func(t *testing.T) {
			rapid.Check(t, func(rt *rapid.T) {
				w := newSeqWorld(t, rt, bases, rapid.SampledFrom(seqStarts).Draw(rt, "start"))
				defer w.close()
				for _, step := range seqSteps(rt) {
					if w.quit {
						break
					}
					word := w.resolve(step)
					if word == "" {
						continue
					}
					if err := w.apply(word); err != nil {
						rt.Fatalf("the generator made %q: %v", word, err)
					}
					if len(w.broken) > 0 {
						last = w.words
						rt.Fatalf("%s\n\nthe sequence:\n%s", w.broken[0], strings.Join(w.words, "\n"))
					}
				}
			})
		})
		if !ok {
			writeSeqFailure(t, last)
		}
		if !long || time.Now().After(deadline) {
			return
		}
	}
}

// TestEveryRecordedSequence replays each shrunk failure kept in
// testdata/sequences: the rules hold through it.
func TestEveryRecordedSequence(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("testdata", "sequences", "*.seq"))
	if len(files) == 0 {
		t.Skip("no recorded sequence")
	}
	needAstrologForScreen(t)
	bases := seqBases(t)
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			text, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			replaySeq(t, bases, string(text))
		})
	}
}

// seqReach counts what the generated sequences did: each kind of step
// applied, and each answer delivered while the screen ran.
var seqReach map[string]int

// replaySeq runs the sequence text, a start line and one step a line, and
// fails at the first broken rule.
func replaySeq(t testing.TB, bases map[string]seqBase, text string) {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(text), "\n")
	start, ok := strings.CutPrefix(lines[0], "start ")
	if !ok {
		t.Fatalf("the first line %q is not a start", lines[0])
	}
	w := newSeqWorld(t, t, bases, start)
	defer w.close()
	for i, l := range lines[1:] {
		if strings.HasPrefix(l, "#") || strings.TrimSpace(l) == "" {
			continue
		}
		if err := w.apply(l); err != nil {
			t.Fatalf("line %d %q: %v", i+2, l, err)
		}
		if len(w.broken) > 0 {
			t.Fatalf("line %d %q: %s", i+2, l, w.broken[0])
		}
		if w.quit {
			return
		}
	}
}

// writeSeqFailure puts the shortest failing sequence where its reader looks:
// SEXTILE_SEQ_OUT for the nightly run, the log otherwise.
func writeSeqFailure(t *testing.T, words []string) {
	if len(words) == 0 {
		return
	}
	text := strings.Join(words, "\n") + "\n"
	dir := os.Getenv("SEXTILE_SEQ_OUT")
	if dir == "" {
		t.Logf("to keep it, save as internal/screen/testdata/sequences/<rule>-<n>.seq:\n%s", text)
		return
	}
	name := filepath.Join(dir, fmt.Sprintf("%s.seq", time.Now().UTC().Format("20060102T150405.000000000")))
	if err := os.MkdirAll(dir, 0o755); err == nil {
		_ = os.WriteFile(name, []byte(text), 0o644)
	}
}

// setRapid sets rapid's seed and number of checks, as its flags do.
func setRapid(t *testing.T, seed int64, checks int) {
	t.Helper()
	for name, v := range map[string]string{"rapid.seed": strconv.FormatInt(seed, 10), "rapid.checks": strconv.Itoa(checks),
		"rapid.nofailfile": "true"} {
		f := flag.Lookup(name)
		if f == nil {
			t.Fatalf("rapid has no flag %s", name)
		}
		old := f.Value.String()
		if err := f.Value.Set(v); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = f.Value.Set(old) })
	}
}

// needAstrologForScreen skips where the restore fixtures cannot be read.
func needAstrologForScreen(t testing.TB) {
	t.Helper()
	if _, _, err := func() (a, b any, err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("%v", r)
			}
		}()
		registries()
		return nil, nil, nil
	}(); err != nil {
		t.Skipf("no Astrolog: %v", err)
	}
}

// A seqBase is a start's folders, made once and copied for every sequence.
type seqBase struct {
	dir   string // holds data, state, config, home and charts
	clock time.Time
}

// seqEnv are the variables that place the screen's folders.
var seqEnv = []string{"XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CONFIG_HOME", "HOME", "SEXTILE_CHARTS_DIR"}

func pointEnv(dir string) {
	for _, v := range seqEnv {
		sub := map[string]string{"XDG_DATA_HOME": "data", "XDG_STATE_HOME": "state", "XDG_CONFIG_HOME": "config", "HOME": "home", "SEXTILE_CHARTS_DIR": "charts"}[v]
		_ = os.Setenv(v, filepath.Join(dir, sub))
	}
}

// dstChart is a chart in the hour Berlin's clocks repeat in autumn.
const dstChart = "@AI780\n-qb Oct 25 2026 2:30am ST -1E 13:24E 52:31N\n-zi \"Dora\" \"Berlin, Germany\"\n"

// seqBases makes every start's folders: a session of two charts; one of a
// chart in a repeated hour, opened a minute before the spring change; the
// rest empty.
func seqBases(t testing.TB) map[string]seqBase {
	t.Helper()
	for _, v := range seqEnv {
		if tt, ok := t.(*testing.T); ok {
			tt.Setenv(v, os.Getenv(v))
		}
	}
	root := testenv.Dir(t)
	out := map[string]seqBase{}
	for _, kind := range seqStarts {
		dir := filepath.Join(root, kind)
		pointEnv(dir)
		if err := os.MkdirAll(filepath.Join(dir, "charts"), 0o700); err != nil {
			t.Fatal(err)
		}
		clock := restoreNow
		switch kind {
		case "restored":
			pool(t.(*testing.T), "anna.as", annaPool)
			pool(t.(*testing.T), "bob.as", bobPool)
			h := openSeq(t)
			anna, bob := copyIn(t.(*testing.T), h, "anna.as"), copyIn(t.(*testing.T), h, "bob.as")
			s := h.Session()
			s.Slots = []store.SessionSlot{{Chart: anna, Usable: true, Selected: true}, {Chart: bob, Usable: true}}
			s.FloatingSelected = true
			writeSession(t.(*testing.T), h, s)
		case "dst":
			pool(t.(*testing.T), "dora.as", dstChart)
			h := openSeq(t)
			dora := copyIn(t.(*testing.T), h, "dora.as")
			s := h.Session()
			s.Slots = []store.SessionSlot{{Chart: dora, Usable: true, Selected: true}}
			s.FloatingSelected = true
			writeSession(t.(*testing.T), h, s)
			clock = time.Date(2026, 3, 29, 0, 59, 0, 0, time.UTC)
		}
		out[kind] = seqBase{dir: dir, clock: clock}
	}
	return out
}

func openSeq(t testing.TB) *store.SessionHandle {
	t.Helper()
	h, err := store.OpenScratch(store.ChartsDir())
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// seqRunner holds every run and rest the engine starts until the sequence
// releases it.
type seqRunner struct {
	mu      sync.Mutex
	jobs    []seqHeld
	rests   []seqHeld
	failing map[ask.Key]error
}

type seqHeld struct {
	k    ask.Key
	fire func()
}

func (r *seqRunner) Go(k ask.Key, job func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.jobs = append(r.jobs, seqHeld{k, job})
}

func (r *seqRunner) After(k ask.Key, _ time.Duration, fire func()) func() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rests = append(r.rests, seqHeld{k, fire})
	return func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		for i, h := range r.rests {
			if h.k == k {
				r.rests = slices.Delete(r.rests, i, i+1)
				return true
			}
		}
		return false
	}
}

// Fails is the error a "fail" step chose for the run k, once.
func (r *seqRunner) Fails(k ask.Key) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	err := r.failing[k]
	delete(r.failing, k)
	return err
}

// fail makes the run k end with err when it is let go.
func (r *seqRunner) fail(k ask.Key, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.failing == nil {
		r.failing = map[ask.Key]error{}
	}
	r.failing[k] = err
}

// Closing lets every held run go, so Close can wait for them.
func (r *seqRunner) Closing() {
	r.mu.Lock()
	jobs := r.jobs
	r.jobs = nil
	r.mu.Unlock()
	for _, j := range jobs {
		go j.fire()
	}
}

// take removes and returns the held piece at i, from jobs or rests.
func (r *seqRunner) take(rests bool, i int) (seqHeld, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	list := &r.jobs
	if rests {
		list = &r.rests
	}
	if i < 0 || i >= len(*list) {
		return seqHeld{}, false
	}
	h := (*list)[i]
	*list = slices.Delete(*list, i, i+1)
	return h, true
}

func (r *seqRunner) counts() (jobs, rests int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.jobs), len(r.rests)
}

// seqWorld is one sequence: the screen, its held work and the words that
// replay it.
type seqWorld struct {
	m     Model
	run   *seqRunner
	h     *store.SessionHandle
	clock time.Time
	cmds  []tea.Cmd
	// mail is what the screen's readers of the engine returned, out the
	// number still reading, as the program keeps them.
	mail   chan tea.Msg
	out    int
	words  []string
	broken []string
	quit   bool
	// minted is the last action each step left in force, the start's
	// included, and top the newest id: an answer may land only under an
	// action of this run (a burst mints one per key; only its last is seen).
	minted map[uint64]string
	top    uint64
}

// seqFail is where a sequence's own failures go: rapid's T while drawing,
// the test's while replaying.
type seqFail interface {
	Helper()
	Fatalf(format string, args ...any)
}

func newSeqWorld(dirs testing.TB, t seqFail, bases map[string]seqBase, start string) *seqWorld {
	t.Helper()
	base, ok := bases[start]
	if !ok {
		t.Fatalf("no start %q", start)
	}
	dir := testenv.Dir(dirs)
	if err := os.CopyFS(dir, os.DirFS(base.dir)); err != nil {
		t.Fatalf("%v", err)
	}
	pointEnv(dir)
	w := &seqWorld{mail: make(chan tea.Msg, 16), run: &seqRunner{}, clock: base.clock, words: []string{"start " + start}}
	h, err := store.OpenScratch(store.ChartsDir())
	if err != nil {
		t.Fatalf("%v", err)
	}
	w.h = h
	// Settings as listed, the computer's zone fixed so a sequence replays
	// alike on every machine: a start with no city finds Lisbon typed.
	settings := settingspopup.Feature(settingspopup.Config{
		Write: func(sit sitting.Sitting) error { return writeSitting(h, sit) },
		Zone:  func() string { return "Europe/Lisbon" },
	})
	w.m = New(offline(Options{Session: h, AskRunner: w.run, Unlisted: []door.Feature{settings},
		Now:  func() time.Time { return w.clock },
		Wait: func(time.Duration) <-chan time.Time { c := make(chan time.Time, 1); c <- w.clock; return c }}))
	objs, asps := registries()
	var probe error
	prefs := prefsMsg{candidate: &berlinCity}
	switch start {
	case "nocity":
		prefs = prefsMsg{}
	case "unknowncity":
		prefs = prefsMsg{candidate: &location.Candidate{Source: "preferences", Place: location.RawPlace{Name: "Atlantis"}}}
	case "noastrolog":
		probe = errors.New("astrolog: not found")
	}
	w.send(tea.WindowSizeMsg{Width: 132, Height: 40}, "")
	for _, msg := range []tea.Msg{probedMsg{probe}, ephemerisMsg{}, prefs, atlasMsg{index: testAtlas},
		objectsMsg{rows: objs}, aspectsMsg{rows: slices.Clone(asps)}} {
		w.send(msg, "")
		w.deliver()
	}
	return w
}

func (w *seqWorld) close() {
	if w.m.stopReader != nil {
		w.m.stopReader()
	}
	if w.h != nil {
		w.h.Close()
	}
}

// send gives msg to the screen, keeps its command and checks the rules.
func (w *seqWorld) send(msg tea.Msg, word string) {
	if word != "" {
		w.words = append(w.words, word)
	}
	before := w.m
	if w.minted == nil {
		w.minted = map[uint64]string{}
		start := w.m.eng.Acting()
		w.minted[start.ID], w.top = start.Title, start.ID
	}
	acted, isAnswer := msg.(actedMsg)
	if title, seen := w.minted[acted.act.ID]; isAnswer && (acted.act.Title == "" || acted.act.ID == 0 || acted.act.ID > w.top || seen && title != acted.act.Title) {
		w.broken = append(w.broken, fmt.Sprintf("action: an answer %T landed under %+v, which no input of this run minted", acted.msg, acted.act))
	}
	var next tea.Model
	var cmd tea.Cmd
	func() {
		defer func() {
			if r := recover(); r != nil {
				w.broken = append(w.broken, fmt.Sprintf("update: %T panicked: %v", msg, r))
			}
		}()
		next, cmd = w.m.Update(msg)
	}()
	if next == nil {
		return
	}
	w.m = next.(Model)
	switch now := w.m.eng.Acting(); {
	case isAnswer && now != acted.act:
		w.broken = append(w.broken, fmt.Sprintf("action: after an answer of %+v, %+v was in force: an ask it made would not be its", acted.act, now))
	case !isAnswer:
		w.minted[now.ID], w.top = now.Title, max(w.top, now.ID)
	}
	for _, b := range w.m.BrokenRules(before, msg) {
		w.broken = append(w.broken, b.Rule+": "+b.Said)
	}
	if w.m.isQuitting() {
		w.quit = true
	}
	w.keep(cmd)
}

// keep takes a command the screen gave as the program's loop would: a batch
// is opened, a reader of the engine starts at once, and any other command
// (a timer, a file read) waits until the sequence runs it.
func (w *seqWorld) keep(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	name := runtime.FuncForPC(reflect.ValueOf(cmd).Pointer()).Name()
	switch {
	case strings.Contains(name, "nextAnswerUntil"):
		w.out++
		go func() { w.mail <- cmd() }()
	case strings.Contains(name, "bubbletea.Batch"):
		if b, ok := cmd().(tea.BatchMsg); ok {
			for _, c := range b {
				w.keep(c)
			}
		}
	default:
		w.cmds = append(w.cmds, cmd)
	}
}

// deliver gives the screen every answer its readers return, until each
// reader still out waits inside the engine (ask.Engine.Waiting): only then is
// the next step's order the sequence's own.
func (w *seqWorld) deliver() {
	give := time.Now().Add(5 * time.Second)
	for {
		select {
		case msg := <-w.mail:
			w.out--
			if seqReach != nil && !w.m.isQuitting() {
				seqReach[fmt.Sprintf("answer %T", unacted(msg))]++
			}
			w.send(msg, "")
			continue
		default:
		}
		if w.out == 0 || w.m.eng.Waiting() >= w.out {
			return
		}
		if time.Now().After(give) {
			w.broken = append(w.broken, "reader: the screen's reader neither returned nor waited")
			return
		}
		time.Sleep(50 * time.Microsecond)
	}
}

// seqKeys is every key a binding names, the main table's and the map's,
// with the keys every popup and form reads.
var seqKeys = func() []string {
	// c after the leader reaches Settings (`, c s`), where Default city is chosen
	set := map[string]bool{"enter": true, "esc": true, "tab": true, "shift+tab": true, "backspace": true, " ": true, "c": true,
		"up": true, "down": true, "left": true, "right": true, "home": true, "end": true, "pgup": true, "pgdown": true}
	km := keys.DefaultKeys()
	for _, e := range mainBindings(km) {
		for _, k := range e.Binding.Keys() {
			set[k] = true
		}
	}
	out := make([]string, 0, len(set))
	for k := range set {
		if k != "ctrl+c" { // the forced quit ends the program, not the sequence's interest
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}()

var seqSizes = [][2]int{{132, 40}, {80, 24}, {200, 60}, {1, 1}, {300, 100}, {60, 20}, {59, 19}, {100, 30}}

// seqStep draws one step as words. A step on the engine's work names a
// number, which resolve reads against what is held when it is applied, so a
// sequence shrinks by dropping steps.
var seqStep = rapid.Custom(func(rt *rapid.T) string {
	switch k := rapid.IntRange(0, 11).Draw(rt, "kind"); {
	case k <= 2:
		return "key " + strings.ReplaceAll(rapid.SampledFrom(seqKeys).Draw(rt, "key"), " ", "space")
	case k == 3:
		return "type " + rapid.StringOfN(rapid.RuneFrom([]rune("abqAZ09 äé-")), 1, 6, -1).Draw(rt, "text")
	case k == 4:
		return "paste " + rapid.StringOfN(rapid.RuneFrom([]rune("Berlin 12:30äé")), 1, 12, -1).Draw(rt, "paste")
	case k == 5:
		return fmt.Sprintf("mouse %d %d %s", rapid.IntRange(-1, 140).Draw(rt, "x"), rapid.IntRange(-1, 45).Draw(rt, "y"),
			rapid.SampledFrom([]string{"left", "wheelup", "wheeldown", "release"}).Draw(rt, "button"))
	case k == 6:
		sz := rapid.SampledFrom(seqSizes).Draw(rt, "size")
		return fmt.Sprintf("resize %d %d", sz[0], sz[1])
	case k == 7:
		return "clock " + rapid.SampledFrom([]string{"1s", "59s", "1m", "1h", "25h", "48h"}).Draw(rt, "clock")
	}
	work := rapid.SampledFrom([]string{"job", "rest", "cmd", "fail"}).Draw(rt, "work")
	step := fmt.Sprintf("%s %d", work, rapid.IntRange(0, 30).Draw(rt, "n"))
	if work == "fail" {
		step += " " + rapid.SampledFrom(slices.Sorted(maps.Keys(seqFailures))).Draw(rt, "why")
	}
	return step
})

// seqFailures are the errors a "fail" step ends a held run with, as a host
// that fails gives them.
var seqFailures = map[string]error{
	"missing": fmt.Errorf("astrolog: %w", exec.ErrNotFound),
	"refused": errors.New("astrolog: the call was refused (exit status 1)"),
	"timeout": context.DeadlineExceeded,
}

// seqSteps draws a sequence's steps as a few runs of them, each a list
// rapid shrinks by dropping steps, so sequences are long and a failure still
// shrinks to the steps it needs.
func seqSteps(rt *rapid.T) []string {
	var out []string
	for range rapid.IntRange(1, seqMaxSteps/seqRun).Draw(rt, "runs") {
		out = append(out, rapid.SliceOfN(seqStep, 0, seqRun).Draw(rt, "run")...)
	}
	return out
}

// seqRun is the most steps one run of a sequence holds.
const seqRun = 15

// resolve is a drawn step as it applies now: an engine step's number taken
// within what is held, "" when nothing of that kind is held.
func (w *seqWorld) resolve(step string) string {
	verb, arg, _ := strings.Cut(step, " ")
	arg, why, _ := strings.Cut(arg, " ")
	held := 0
	jobs, rests := w.run.counts()
	switch verb {
	case "job", "fail":
		held = jobs
	case "rest":
		held = rests
	case "cmd":
		held = len(w.cmds)
	default:
		return step
	}
	n, _ := strconv.Atoi(arg)
	if held == 0 {
		return ""
	}
	if verb == "fail" {
		return fmt.Sprintf("fail %d %s", n%held, why)
	}
	return fmt.Sprintf("%s %d", verb, n%held)
}

// apply does one step, as written in a sequence.
func (w *seqWorld) apply(word string) error {
	verb, arg, _ := strings.Cut(word, " ")
	if seqReach != nil {
		seqReach["step "+verb]++
	}
	switch verb {
	case "key":
		w.send(keyMsg(strings.ReplaceAll(arg, "space", " ")), word)
	case "type":
		w.words = append(w.words, word)
		for _, r := range arg {
			w.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}, "")
		}
	case "paste":
		w.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(arg), Paste: true}, word)
	case "mouse":
		var x, y int
		var b string
		if _, err := fmt.Sscanf(arg, "%d %d %s", &x, &y, &b); err != nil {
			return err
		}
		ev := tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionPress}
		switch b {
		case "left":
			ev.Button = tea.MouseButtonLeft
		case "wheelup":
			ev.Button = tea.MouseButtonWheelUp
		case "wheeldown":
			ev.Button = tea.MouseButtonWheelDown
		case "release":
			ev.Action, ev.Button = tea.MouseActionRelease, tea.MouseButtonLeft
		default:
			return fmt.Errorf("no button %q", b)
		}
		w.send(ev, word)
	case "resize":
		var x, y int
		if _, err := fmt.Sscanf(arg, "%d %d", &x, &y); err != nil {
			return err
		}
		w.send(tea.WindowSizeMsg{Width: x, Height: y}, word)
	case "clock":
		d, err := time.ParseDuration(arg)
		if err != nil {
			return err
		}
		w.words = append(w.words, word)
		w.clock = w.clock.Add(d)
	case "job", "rest":
		i, err := strconv.Atoi(arg)
		if err != nil {
			return err
		}
		h, ok := w.run.take(verb == "rest", i)
		if !ok {
			return fmt.Errorf("no %s %d held", verb, i)
		}
		w.words = append(w.words, word)
		h.fire()
		w.deliver()
	case "fail":
		n, why, _ := strings.Cut(arg, " ")
		i, err := strconv.Atoi(n)
		if err != nil || seqFailures[why] == nil {
			return fmt.Errorf("no failure %q", arg)
		}
		h, ok := w.run.take(false, i)
		if !ok {
			return fmt.Errorf("no job %d held", i)
		}
		w.words = append(w.words, word)
		w.run.fail(h.k, seqFailures[why])
		h.fire()
		w.deliver()
	case "cmd":
		i, err := strconv.Atoi(arg)
		if err != nil || i < 0 || i >= len(w.cmds) {
			return fmt.Errorf("no command %s", arg)
		}
		cmd := w.cmds[i]
		w.cmds = slices.Delete(w.cmds, i, i+1)
		w.words = append(w.words, word)
		w.runCmd(cmd)
	default:
		return fmt.Errorf("no step %q", verb)
	}
	w.deliver()
	return nil
}

// runCmd runs a command the screen gave, as the program's loop would, and
// gives it what it returns; a batch's commands are kept to run later.
func (w *seqWorld) runCmd(cmd tea.Cmd) {
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	var msg tea.Msg
	select {
	case msg = <-done:
	case <-time.After(5 * time.Second):
		w.broken = append(w.broken, "cmd: a command the screen gave never returned: "+runtime.FuncForPC(reflect.ValueOf(cmd).Pointer()).Name())
		return
	}
	switch m := msg.(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range m {
			w.keep(c)
		}
	case tea.QuitMsg:
		w.quit = true
	default:
		w.send(m, "")
	}
	w.deliver()
}
