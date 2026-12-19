package astrolog

import (
	"bufio"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// The pool lane: every Astrolog call in the judge's stored recordings, asked
// of an instance and compared byte for byte (stdout and warnings) with a fresh
// spawn of the same call. Its verdicts are kept in laneFile, under the
// identity of what answered; a later piece admits to the pool only calls the
// file calls same, and only under that identity. Plan: sextile-control
// workbench/rebuild/step-0p.md, "The lane, as built".

const (
	laneFile         = "testdata/pool-lane.txt"
	laneRecordings   = "../judge/testdata/recordings"
	laneSeed         = 20261126
	lanePredecessors = 3
	laneWorkers      = 4
)

// laneCall is one distinct call, CallHead taken off.
type laneCall struct {
	argv []string
	key  string // its digest: what the file and admission name it by
}

// parseRan reads a recording's ran line: `ran cwd="…" "arg" "arg" …`, each
// word Go-quoted.
func parseRan(line string) ([]string, error) {
	s := strings.TrimPrefix(line, "ran ")
	var argv []string
	for {
		s = strings.TrimLeft(s, " ")
		if s == "" {
			return argv, nil
		}
		cwd := strings.HasPrefix(s, "cwd=")
		if cwd {
			s = s[len("cwd="):]
		}
		q, err := strconv.QuotedPrefix(s)
		if err != nil {
			return nil, fmt.Errorf("%q: %w", trimTo(s, 40), err)
		}
		s = s[len(q):]
		if cwd {
			continue
		}
		w, err := strconv.Unquote(q)
		if err != nil {
			return nil, err
		}
		argv = append(argv, w)
	}
}

// laneRecording is one recording's calls in the order it ran them.
type laneRecording struct {
	name  string
	calls []laneCall
}

// readLaneRecordings reads every stored recording's calls. Each must start
// with CallHead less its objectBand, which the recordings predate and the
// judge sets aside (decision 0126): a recording made under another head is
// not a question this screen sends.
func readLaneRecordings(t *testing.T) []laneRecording {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(laneRecordings, "*.rec.gz"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no recordings at %s (%v)", laneRecordings, err)
	}
	sort.Strings(paths)
	head := CallHead()
	head = head[:len(head)-len(objectBand)]
	var out []laneRecording
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		zr, err := gzip.NewReader(f)
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		rec := laneRecording{name: strings.TrimSuffix(filepath.Base(p), ".rec.gz")}
		sc := bufio.NewScanner(zr)
		sc.Buffer(make([]byte, 1<<20), 1<<24)
		for sc.Scan() {
			if !strings.HasPrefix(sc.Text(), "ran ") {
				continue
			}
			argv, err := parseRan(sc.Text())
			if err != nil {
				t.Fatalf("%s: %v", rec.name, err)
			}
			if len(argv) < len(head) || strings.Join(argv[:len(head)], "\x00") != strings.Join(head, "\x00") {
				t.Fatalf("%s: a call without the recorded head in front: %q", rec.name, trimTo(strings.Join(argv, " "), 120))
			}
			q := argv[len(head):]
			rec.calls = append(rec.calls, laneCall{argv: q, key: laneKey(q)})
		}
		if err := sc.Err(); err != nil {
			t.Fatalf("%s: %v", rec.name, err)
		}
		f.Close()
		out = append(out, rec)
	}
	return out
}

// laneVerdict is what the lane found for one call: same in every history it
// was asked in, or the first way it was not.
type laneVerdict struct {
	kind    string // same, differs, unstable, refused, discarded
	why     string
	history string
	argv    []string
}

// worse orders the kinds: one history that is not same decides the call.
// An unstable call ranks last: when two spawns disagree, no comparison with
// either means anything.
var worse = map[string]int{"same": 0, "incomplete": 1, "refused": 2, "differs": 3, "discarded": 4, "unstable": 5}

// laneSpawned is one fresh spawn's answer to a call.
type laneSpawned struct {
	stdout, stderr string
	err            error
}

type laneResults struct {
	mu     sync.Mutex
	v      map[string]*laneVerdict
	spawns map[string]laneSpawned // the first spawn of each call; a spawn does not depend on history
}

func newLaneResults() *laneResults {
	return &laneResults{v: map[string]*laneVerdict{}, spawns: map[string]laneSpawned{}}
}

// spawned is c's first spawn. Two workers may both make it; when their
// answers disagree, the call is unstable.
func (r *laneResults) spawned(ctx context.Context, c laneCall, history string) laneSpawned {
	r.mu.Lock()
	s, ok := r.spawns[c.key]
	r.mu.Unlock()
	if ok {
		return s
	}
	o, e, err := spawnPlain(ctx, c.argv)
	return r.keep(c, laneSpawned{o, e, err}, history)
}

// keep stores s as c's first spawn, unless another worker stored one first:
// then the two are compared, and the first is returned.
func (r *laneResults) keep(c laneCall, s laneSpawned, history string) laneSpawned {
	r.mu.Lock()
	old, raced := r.spawns[c.key]
	if !raced {
		r.spawns[c.key] = s
	}
	r.mu.Unlock()
	if raced {
		if !sameSpawn(old, s) {
			r.note(c, "unstable", "two spawns answer it differently", history)
		}
		return old
	}
	return s
}

func sameSpawn(a, b laneSpawned) bool {
	return a.stdout == b.stdout && a.stderr == b.stderr && (a.err == nil) == (b.err == nil)
}

func (r *laneResults) note(c laneCall, kind, why, history string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	old := r.v[c.key]
	// of two equal verdicts the one from the history named first is kept, so
	// the file does not depend on which worker came first
	if old == nil || worse[kind] > worse[old.kind] || worse[kind] == worse[old.kind] && kind != "same" && history < old.history {
		r.v[c.key] = &laneVerdict{kind: kind, why: why, history: history, argv: c.argv}
	}
}

// laneAsker holds one worker's instance, started again after a discard.
type laneAsker struct {
	in *instance
}

func (a *laneAsker) instance(ctx context.Context) (*instance, error) {
	if a.in == nil || a.in.dead {
		in, err := startInstance(ctx, askTimeout)
		if err != nil {
			return nil, err
		}
		a.in = in
	}
	return a.in, nil
}

func (a *laneAsker) close() {
	if a.in != nil {
		a.in.kill()
	}
}

// askAndCompare asks c of the worker's instance and holds the answer to c's
// spawn. It reports whether the instance answered: a refused or discarded
// call leaves the history it was in broken from there on.
func (a *laneAsker) askAndCompare(ctx context.Context, c laneCall, history string, r *laneResults) (answered bool, err error) {
	in, err := a.instance(ctx)
	if err != nil {
		return false, err
	}
	// a call no line carries is refused without a spawn (the tokens are as
	// long as the instance's own)
	if _, err := encodeLine(c.argv, "Q000000000000", "Q000000000001"); errors.Is(err, errNotCarried) {
		r.note(c, "refused", err.Error(), history)
		return false, nil
	}
	// the first spawn comes before the first answer, and runFullLane's last
	// spawn after the last: together they bracket every answer
	sp := r.spawned(ctx, c, history)
	got, warn, err := in.ask(ctx, c.argv, askTimeout)
	if errors.Is(err, errNotCarried) {
		r.note(c, "refused", err.Error(), history)
		return false, nil
	}
	if err != nil {
		r.note(c, "discarded", err.Error(), history)
		return false, nil
	}
	switch {
	case sp.err != nil:
		// an instance has no exit status to give: a call whose spawn
		// fails is not the pool's
		r.note(c, "differs", "the spawn fails: "+sp.err.Error(), history)
	case got != sp.stdout:
		r.note(c, "differs", "stdout: "+laneDifference(got, sp.stdout), history)
	case warn != sp.stderr:
		r.note(c, "differs", fmt.Sprintf("warnings: %q, spawn %q", trimTo(warn, 60), trimTo(sp.stderr, 60)), history)
	default:
		r.note(c, "same", "", history)
	}
	return true, nil
}

func laneDifference(got, want string) string {
	i := 0
	for i < len(got) && i < len(want) && got[i] == want[i] {
		i++
	}
	line := strings.Count(want[:i], "\n") + 1
	return fmt.Sprintf("from byte %d (line %d): %q, spawn %q", i, line, trimTo(got[i:], 40), trimTo(want[i:], 40))
}

// laneHistory is one sequence of calls asked of one instance, in order. A
// drawn history's last call is its target: it counts as asked after its
// predecessors only when every one of them was answered on the same instance.
type laneHistory struct {
	label string
	calls []laneCall
	drawn bool
}

// laneRecorded are the recordings' histories, in their order.
func laneRecorded(recs []laneRecording) []laneHistory {
	var hs []laneHistory
	for _, rec := range recs {
		hs = append(hs, laneHistory{label: "recording " + rec.name, calls: rec.calls})
	}
	return hs
}

// laneDrawn is, with the seed, each distinct call after lanePredecessors
// calls drawn from those answered as a spawn answers them so far: a
// predecessor the instance would refuse or discard tests nothing.
func laneDrawn(recs []laneRecording, r *laneResults) []laneHistory {
	var distinct, answered []laneCall
	seen := map[string]bool{}
	for _, rec := range recs {
		for _, c := range rec.calls {
			if seen[c.key] {
				continue
			}
			seen[c.key] = true
			distinct = append(distinct, c)
			if v := r.v[c.key]; v != nil && v.kind == "same" {
				answered = append(answered, c)
			}
		}
	}
	if len(answered) == 0 {
		return nil
	}
	rng := rand.New(rand.NewSource(laneSeed))
	var hs []laneHistory
	for i, c := range distinct {
		h := laneHistory{label: fmt.Sprintf("drawn %d (seed %d)", i, laneSeed), drawn: true}
		for range lanePredecessors {
			h.calls = append(h.calls, answered[rng.Intn(len(answered))])
		}
		hs = append(hs, laneHistory{label: h.label, drawn: true, calls: append(h.calls, c)})
	}
	return hs
}

// runFullLane is the lane: the recorded histories, then the drawn ones, then
// each answered call spawned once more, so a call whose spawns disagree (a
// chart of now, a minute apart) is unstable, never same.
func runFullLane(t *testing.T, recs []laneRecording) map[string]*laneVerdict {
	t.Helper()
	r := newLaneResults()
	runLane(t, laneRecorded(recs), r)
	runLane(t, laneDrawn(recs, r), r)
	ctx := context.Background()
	for k, first := range r.spawns {
		o, e, err := spawnPlain(ctx, r.v[k].argv)
		if !sameSpawn(first, laneSpawned{o, e, err}) {
			r.note(laneCall{argv: r.v[k].argv, key: k}, "unstable", "two spawns answer it differently", "the spawn again, at the end")
		}
	}
	return r.v
}

// runLane asks every history, laneWorkers at a time, each history whole on
// a fresh instance of its own, so the histories do not run into each other.
func runLane(t *testing.T, hs []laneHistory, r *laneResults) {
	t.Helper()
	ctx := context.Background()
	jobs := make(chan laneHistory)
	var wg sync.WaitGroup
	var failed error
	var once sync.Once
	for range laneWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			a := &laneAsker{}
			defer a.close()
			for h := range jobs {
				a.close()
				a.in = nil
				broken := false
				for i, c := range h.calls {
					if h.drawn && i == len(h.calls)-1 && broken {
						r.note(c, "incomplete", "a predecessor was not answered", h.label)
						break
					}
					ok, err := a.askAndCompare(ctx, c, h.label, r)
					if err != nil {
						once.Do(func() { failed = fmt.Errorf("%s: %w", h.label, err) })
						break
					}
					broken = broken || !ok
				}
			}
		}()
	}
	for _, h := range hs {
		jobs <- h
	}
	close(jobs)
	wg.Wait()
	if failed != nil {
		t.Fatal(failed)
	}
}

// laneEngine names what answered: the binary's digest and the settings file
// every line reads (the user's settings as Astrolog dumps them, then the
// reset). Any change sends every call back to spawn until the lane runs again.
func laneEngine(t *testing.T) string {
	t.Helper()
	bin, err := exec.LookPath(binary)
	if err != nil {
		t.Skip("astrolog not on PATH")
	}
	if bin, err = filepath.EvalSymlinks(bin); err != nil {
		t.Fatal(err)
	}
	in, err := startInstance(context.Background(), askTimeout)
	if err != nil {
		t.Fatal(err)
	}
	defer in.kill()
	s, err := os.ReadFile(in.settings)
	if err != nil {
		t.Fatal(err)
	}
	b, data, err := engineParts(bin, os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	return engineLine(b, settingsDigest(s), data)
}

// writeLaneFile writes the verdicts to path, under the engine and inputs.
func writeLaneFile(t *testing.T, path, engine, inputs string, v map[string]*laneVerdict) {
	t.Helper()
	keys := make([]string, 0, len(v))
	count := map[string]int{}
	for k, x := range v {
		keys = append(keys, k)
		count[x.kind]++
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := v[keys[i]], v[keys[j]]
		if a.kind != b.kind {
			return worse[a.kind] < worse[b.kind]
		}
		return keys[i] < keys[j]
	})
	var b strings.Builder
	fmt.Fprintf(&b, "# The pool lane (pool_lane_test.go): every call in the judge's recordings, asked of one\n")
	fmt.Fprintf(&b, "# instance after its recorded predecessors and after %d drawn ones (seed %d), against\n", lanePredecessors, laneSeed)
	fmt.Fprintf(&b, "# fresh spawns. The pool runs only under this engine, and takes a call only when the pool rule (poolrule.go) admits it and it is marked same here.\n")
	fmt.Fprintf(&b, "%s\n%s\n", engine, inputs)
	fmt.Fprintf(&b, "# calls %d: same %d, refused %d, unstable %d, differs %d, discarded %d\n",
		len(v), count["same"], count["refused"], count["unstable"], count["differs"], count["discarded"])
	for _, k := range keys {
		x := v[k]
		fmt.Fprintf(&b, "%s %s %s\n", x.kind, k, trimTo(switchesOf(x.argv), 100))
		if x.kind != "same" {
			fmt.Fprintf(&b, "  # %s; %s\n", x.why, x.history)
		}
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

// switchesOf is a call's switches without their values: enough for a reader
// of the file to see what kind of call a line is, and no clock or date (the
// fixtures hold Astrolog's default forms only, clock_fixtures_test.go).
func switchesOf(argv []string) string {
	var w []string
	for _, a := range argv {
		if isSwitch(a) && !number.MatchString(a) {
			w = append(w, a)
		}
	}
	return strings.Join(w, " ")
}
