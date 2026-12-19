package astrolog

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// laneInputFiles are the files whose bytes the lane's verdicts depend on,
// besides the recordings and the engine: the pool's code, its test helpers
// (the time a question may take), and the code that asks, compares and writes
// the file (not the file check or the controls, which may change without the
// verdicts changing).
var laneInputFiles = []string{"pool.go", "poolgate.go", "pool_test.go", "pool_lane_run_test.go"}

// laneInputs names the repository files the verdicts were made from: the
// recordings and laneInputFiles, each by its bytes.
func laneInputs(t *testing.T) string {
	t.Helper()
	recs, err := filepath.Glob(filepath.Join(laneRecordings, "*.rec.gz"))
	if err != nil || len(recs) == 0 {
		t.Fatalf("no recordings at %s (%v)", laneRecordings, err)
	}
	sort.Strings(recs)
	h := sha256.New()
	for _, p := range append(recs, laneInputFiles...) {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(h, "%s %d\n", filepath.Base(p), len(b))
		h.Write(b)
	}
	return fmt.Sprintf("inputs %s", hex.EncodeToString(h.Sum(nil))[:16])
}

// laneFileProblems reads a stored verdict file and says everything wrong
// with it against what it must describe: the engine and inputs lines must be
// these, every verdict line well formed and its call listed once, and the
// calls listed must be exactly the ones the recordings ask.
func laneFileProblems(text, engine, inputs string, recs []laneRecording) []string {
	var problems []string
	var storedEngine, storedInputs string
	kinds := map[string]string{}
	for n, l := range strings.Split(text, "\n") {
		f := strings.Fields(l)
		switch {
		case len(f) == 0 || strings.HasPrefix(f[0], "#"):
		case f[0] == "engine" && storedEngine == "":
			storedEngine = l
		case f[0] == "inputs" && storedInputs == "":
			storedInputs = l
		default:
			_, known := worse[f[0]]
			if !known || len(f) < 2 || !laneKeyShape.MatchString(f[1]) {
				problems = append(problems, fmt.Sprintf("line %d is not a verdict: %q", n+1, trimTo(l, 80)))
				continue
			}
			if _, twice := kinds[f[1]]; twice {
				problems = append(problems, fmt.Sprintf("line %d lists %s a second time", n+1, f[1]))
			}
			kinds[f[1]] = f[0]
		}
	}
	rerun := "run the lane again: POOL_LANE_RUN=1 go test ./internal/astrolog -run '^TestPoolLane$' -timeout 90m"
	if storedEngine != engine {
		problems = append(problems, fmt.Sprintf("the verdicts were made under %q, and this is %q: %s", storedEngine, engine, rerun))
	}
	if storedInputs != inputs {
		problems = append(problems, fmt.Sprintf("the verdicts were made from %q, and the recordings or the pool's or lane's code are now %q: %s", storedInputs, inputs, rerun))
	}
	asked := map[string]bool{}
	for _, rec := range recs {
		for _, c := range rec.calls {
			if asked[c.key] {
				continue
			}
			asked[c.key] = true
			if _, ok := kinds[c.key]; !ok {
				problems = append(problems, fmt.Sprintf("%s asks a call with no verdict: %s", rec.name, trimTo(strings.Join(c.argv, " "), 100)))
			}
		}
	}
	for k := range kinds {
		if !asked[k] {
			problems = append(problems, "a verdict for a call no recording asks: "+k)
		}
	}
	sort.Strings(problems)
	return problems
}

var laneKeyShape = regexp.MustCompile(`^[0-9a-f]{16}$`)

// laneFileKinds is the verdict of each call a stored file lists, by key.
func laneFileKinds(text string) map[string]string {
	kinds := map[string]string{}
	for _, l := range strings.Split(text, "\n") {
		f := strings.Fields(l)
		if len(f) >= 2 && laneKeyShape.MatchString(f[1]) {
			if _, ok := worse[f[0]]; ok {
				kinds[f[1]] = f[0]
			}
		}
	}
	return kinds
}

// What the run found is what the file says: each verdict reads back as the
// one written.
func TestALaneFileSaysWhatTheRunFound(t *testing.T) {
	v := map[string]*laneVerdict{}
	var recs []laneRecording
	for i, kind := range []string{"same", "incomplete", "refused", "differs", "discarded", "unstable"} {
		c := laneCall{argv: []string{"-qa", strconv.Itoa(i)}, key: laneKey([]string{"-qa", strconv.Itoa(i)})}
		v[c.key] = &laneVerdict{kind: kind, why: "w", history: "h", argv: c.argv}
		recs = append(recs, laneRecording{name: kind, calls: []laneCall{c}})
	}
	path := filepath.Join(t.TempDir(), "lane.txt")
	writeLaneFile(t, path, "engine E", "inputs I", v)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if p := laneFileProblems(string(b), "engine E", "inputs I", recs); len(p) != 0 {
		t.Fatalf("%q", p)
	}
	read := laneFileKinds(string(b))
	for k, x := range v {
		if read[k] != x.kind {
			t.Errorf("%s was written and reads back as %q", x.kind, read[k])
		}
	}
}

// Each way a stored file can fail to describe its run is found.
func TestALaneFileIsHeldToItsRun(t *testing.T) {
	a := laneCall{argv: []string{"-qa", "1"}, key: laneKey([]string{"-qa", "1"})}
	b := laneCall{argv: []string{"-qa", "2"}, key: laneKey([]string{"-qa", "2"})}
	recs := []laneRecording{{name: "r", calls: []laneCall{a, b, a}}}
	good := "engine E\ninputs I\nsame " + a.key + " -qa 1\ndiffers " + b.key + " -qa 2\n  # why\n"
	if p := laneFileProblems(good, "engine E", "inputs I", recs); len(p) != 0 {
		t.Fatalf("a good file: %q", p)
	}
	for _, tc := range []struct {
		name, text, engine, inputs, says string
	}{
		{"another engine", good, "engine F", "inputs I", "were made under"},
		{"other inputs", good, "engine E", "inputs J", "were made from"},
		{"a call without a verdict", "engine E\ninputs I\nsame " + a.key + " x\n", "engine E", "inputs I", "asks a call with no verdict"},
		{"a verdict for no call", good + "same 0123456789abcdef x\n", "engine E", "inputs I", "no recording asks"},
		{"a call listed twice", good + "differs " + a.key + " x\n", "engine E", "inputs I", "a second time"},
		{"an unknown verdict", good + "maybe " + a.key + " x\n", "engine E", "inputs I", "is not a verdict"},
		{"a malformed key", good + "same 0123 x\n", "engine E", "inputs I", "is not a verdict"},
	} {
		p := laneFileProblems(tc.text, tc.engine, tc.inputs, recs)
		if !strings.Contains(strings.Join(p, "\n"), tc.says) {
			t.Errorf("%s: %q, want a problem saying %q", tc.name, p, tc.says)
		}
	}
}

// The lane's controls on Astrolog: a plain chart comes out same; a call a
// line cannot carry, a help listing among them, comes out refused. What
// comes out differs: TestTheLaneCallsAnAnswerUnlikeTheSpawnDiffers.
func TestTheLaneFindsWhatTheLoopKeeps(t *testing.T) {
	needLoop(t)
	type tc struct {
		q          []string
		want, says string
	}
	cases := []tc{
		{[]string{"-qa", "3", "14", "1990", "8:30", "0", "4E54", "52N22", "-v"}, "same", ""},
		{[]string{"-qa", "3", "14", "1990", "8:30", "0", "4E54", "52N22", "-v", "-i", "x.as"}, "refused", ""},
		{[]string{"-HO"}, "refused", ""},
	}
	for _, c := range cases {
		lc := laneCall{argv: c.q, key: laneKey(c.q)}
		r := newLaneResults()
		runLane(t, []laneHistory{{label: "control", calls: []laneCall{lc}}}, r)
		if got := r.v[lc.key]; got == nil || got.kind != c.want || !strings.HasPrefix(got.why, c.says) {
			t.Errorf("%q: %+v, want %s %s", c.q, got, c.want, c.says)
		}
	}
}

// An instance that answers a call unlike its spawn makes it differs, by its
// stdout: a stand-in whose instance answers one call otherwise. Astrolog's
// one such call, the aspect summary, is put back by loopResets.
func TestTheLaneCallsAnAnswerUnlikeTheSpawnDiffers(t *testing.T) {
	useFakeLoop(t, "")
	q := append(append([]string{}, fakeQuestion...), "DIFFER")
	recs := []laneRecording{{name: "r", calls: []laneCall{{argv: q, key: laneKey(q)}}}}
	v := runFullLane(t, recs)
	if got := v[laneKey(q)]; got == nil || got.kind != "differs" || !strings.HasPrefix(got.why, "stdout: ") {
		t.Errorf("%+v, want differs by its stdout", got)
	}
}

// Spawns that answer one call differently from each other make it unstable,
// whatever else was found: a stand-in whose spawn prints the time for it.
func TestTheLaneCallsAVaryingSpawnUnstable(t *testing.T) {
	useFakeLoop(t, "")
	q := append(append([]string{}, fakeQuestion...), "VARY")
	recs := []laneRecording{{name: "r", calls: []laneCall{{argv: q, key: laneKey(q)}}}}
	v := runFullLane(t, recs)
	if got := v[laneKey(q)]; got == nil || got.kind != "unstable" {
		t.Errorf("%+v, want unstable", got)
	}
}

// A drawn history whose predecessor was not answered does not count for its
// target: the target is incomplete, not same.
func TestABrokenHistoryLeavesItsTargetIncomplete(t *testing.T) {
	useFakeLoop(t, "")
	broke := append(append([]string{}, fakeQuestion...), "BREAK")
	pre, target := laneCall{argv: broke, key: laneKey(broke)}, laneCall{argv: fakeQuestion, key: laneKey(fakeQuestion)}
	r := newLaneResults()
	runLane(t, []laneHistory{{label: "drawn", drawn: true, calls: []laneCall{pre, target}}}, r)
	if got := r.v[target.key]; got == nil || got.kind != "incomplete" {
		t.Errorf("%+v, want incomplete", got)
	}
}

// Predecessors are drawn only from calls the instance answered as a spawn.
func TestPredecessorsAreDrawnFromAnsweredCalls(t *testing.T) {
	a, b := laneCall{argv: []string{"a"}, key: laneKey([]string{"a"})}, laneCall{argv: []string{"b"}, key: laneKey([]string{"b"})}
	r := newLaneResults()
	r.v[a.key] = &laneVerdict{kind: "same"}
	r.v[b.key] = &laneVerdict{kind: "refused"}
	hs := laneDrawn([]laneRecording{{name: "r", calls: []laneCall{a, b}}}, r)
	if len(hs) != 2 {
		t.Fatalf("%d histories, want one per call", len(hs))
	}
	for _, h := range hs {
		for _, c := range h.calls[:len(h.calls)-1] {
			if c.key != a.key {
				t.Errorf("%s: a predecessor %q, which was not answered", h.label, c.argv)
			}
		}
	}
}

// A ran line is read word by word, its folder left out.
func TestParseRanReadsEachWord(t *testing.T) {
	got, err := parseRan(`ran cwd="/" "-YQ" "0" "a b" "\"q\"" "é"`)
	want := []string{"-YQ", "0", "a b", `"q"`, "é"}
	if err != nil || strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("%q, %v; want %q", got, err, want)
	}
}

// Two spawns of one call made by two workers at once are compared too: when
// they disagree, the call is unstable, and the first is kept.
func TestARacedSpawnThatDisagreesIsUnstable(t *testing.T) {
	c := laneCall{argv: []string{"-qa", "1"}, key: laneKey([]string{"-qa", "1"})}
	r := newLaneResults()
	r.keep(c, laneSpawned{stdout: "A"}, "first")
	if got := r.keep(c, laneSpawned{stdout: "B"}, "second"); got.stdout != "A" {
		t.Errorf("kept %q, want the first", got.stdout)
	}
	if got := r.v[c.key]; got == nil || got.kind != "unstable" {
		t.Errorf("%+v, want unstable", got)
	}
}

// A data folder the environment points Astrolog at is keyed by its files'
// bytes, not its name.
func TestTheEngineKeyReadsTheFoldersTheEnvironmentNames(t *testing.T) {
	needLoop(t)
	d := t.TempDir()
	f := filepath.Join(d, "se00010s.se1") // an asteroid's: the pool's start reads no Hygiea
	if err := os.WriteFile(f, []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SE_EPHE_PATH", d)
	before := laneEngine(t)
	if err := os.WriteFile(f, []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	if after := laneEngine(t); after == before {
		t.Errorf("a changed file under SE_EPHE_PATH left the engine key %q", after)
	}
}

// The time a question may take is among the inputs: the file that declares
// it is keyed.
func TestTheInputsKeyHoldsTheQuestionTimeLimit(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if regexp.MustCompile(`(?m)^const askTimeout\b`).Match(b) && !slices.Contains(laneInputFiles, f) {
			t.Errorf("%s declares askTimeout and is not among the lane's inputs %q", f, laneInputFiles)
		}
	}
}
