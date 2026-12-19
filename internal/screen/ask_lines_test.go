package screen

import (
	"fmt"
	"math"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/features/templatetab"
	"github.com/cruiserxyz/sextile/internal/testenv"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// A cast the memory answers names the calls it was made from: what ran this
// run is cleared, what it was made from is kept.
func TestACastFromTheMemoryKeepsItsCalls(t *testing.T) {
	f := &resultFetcher{}
	key := floatingKey(time.Date(2026, 10, 25, 8, 0, 0, 0, time.UTC), location.PlaceInfo{})
	f.keep(key, question.Lens{}, question.Result{Commands: []string{"astrolog -qj 1"}, Calls: []string{"astrolog -qj 1"}})
	got, ok := f.hit(key, question.Lens{})
	if !ok || got.Commands != nil || !slices.Equal(got.Calls, []string{"astrolog -qj 1"}) {
		t.Fatalf("from the memory: hit %v, commands %q, calls %q", ok, got.Commands, got.Calls)
	}
	// The next frame reads the memory merged at the end of this one.
	next := &resultFetcher{cache: resultCache(nil).merged(f.fresh)}
	got, ok = next.hit(key, question.Lens{})
	if !ok || got.Commands != nil || !slices.Equal(got.Calls, []string{"astrolog -qj 1"}) {
		t.Fatalf("from the merged memory: hit %v, commands %q, calls %q", ok, got.Commands, got.Calls)
	}
}

// A step back draws the first frame from the memory: the large Log lists its
// calls again, under the step back's own action, and they are the calls the
// first frame was made from.
func TestAStepBackListsTheFirstFramesCalls(t *testing.T) {
	d := clockScreen(t, restoreNow, offline(Options{}))
	// The first frame is cast fresh: what ran for it is the oracle for the
	// calls it names, every one of them.
	first := slices.Clone(d.m.textFrame.Calls)
	if ran := d.m.textFrame.Commands; len(ran) < 2 || !slices.Equal(first, ran) {
		t.Fatalf("fixture: the first frame ran %q, names the calls %q", ran, first)
	}
	d.key("d")
	d.send(keyMsg("D"))
	act := d.m.eng.Acting()
	var listed []string
	for _, l := range d.m.LogLines() {
		if l.Lane == LaneAsk && l.Action == act.ID {
			if !l.Held {
				t.Errorf("the drawn frame's line %q is not held", l.Text)
			}
			listed = append(listed, l.Text)
		}
	}
	if !slices.Equal(listed, first) {
		t.Errorf("after a step back (%q) the large Log lists %q, want the first frame's calls %q", act.Title, listed, first)
	}
}

// The stations' marks are drawn in Bodies: their probe's call is listed with
// the frame's, held while the marks are drawn.
func TestTheStationsProbeIsListedWithItsFrame(t *testing.T) {
	probeStub(t, nil)
	d := clockScreen(t, berlinAt(t, 2026, time.October, 24, 9, 0), withLane(offline(Options{})))
	d.send(stationsMsg{ask: stationAsk{q: d.m.textAsk}, marks: map[int]question.Station{3: question.StationDirect}, commands: []string{"astrolog -qj stations"}})
	if !slices.ContainsFunc(d.m.LogLines(), func(l LogLine) bool {
		return l.Lane == LaneAsk && l.Held && l.Text == "astrolog -qj stations" && l.Action != 0
	}) {
		t.Errorf("the stations' marks are drawn, their call is not listed: %+v", d.m.LogLines())
	}
}

// The Moon's void word is drawn in Bodies: the searches it was decided from,
// the held month's among them, are listed with the frame, held while drawn.
func TestTheMoonsVoidSearchesAreListed(t *testing.T) {
	probeStub(t, nil)
	d := clockScreen(t, berlinAt(t, 2026, time.November, 20, 2, 46), withLane(offline(Options{})))
	if !d.m.voidDecided() || d.m.void.ans.State != question.VoidYes {
		t.Fatalf("fixture: the Moon is not drawn void: %+v", d.m.void)
	}
	var months []string
	d.m.voids.mu.Lock()
	for _, mo := range d.m.voids.months {
		months = append(months, mo.Command)
	}
	d.m.voids.mu.Unlock()
	calls := d.m.void.ans.Calls
	if !slices.ContainsFunc(calls, func(c string) bool { return slices.Contains(months, c) }) {
		t.Fatalf("the void's calls %q name no held month's search %q", calls, months)
	}
	for _, c := range calls {
		if !slices.ContainsFunc(d.m.LogLines(), func(l LogLine) bool {
			return l.Lane == LaneAsk && l.Held && l.Text == c && l.Action != 0
		}) {
			t.Errorf("the void is drawn, its search %q is not listed", c)
		}
	}
}

// The template's tab draws Venus's facts: the searches they were made from,
// the cycle's and the Sun pair's, are listed under an action and held while
// the tab draws them.
func TestTheTemplateTabsSearchesAreListed(t *testing.T) {
	d := onVenus(t)
	l, _ := door.Answer[templatetab.Lines](d.m.facts(), templatetab.Surface)
	calls := l.Calls()
	if len(slices.Compact(slices.Sorted(slices.Values(calls)))) < 2 {
		t.Fatalf("fixture: Venus's facts name the calls %q, want the cycle's and the Sun pair's", calls)
	}
	held := func() []string {
		var out []string
		for _, ln := range d.m.LogLines() {
			if ln.Lane == LaneAsk && ln.Held && ln.Action != 0 && slices.Contains(calls, ln.Text) {
				out = append(out, ln.Text)
			}
		}
		return out
	}
	for _, c := range calls {
		if !slices.Contains(held(), c) {
			t.Errorf("the tab draws Venus's facts, the search %q is not listed and held", c)
		}
	}
}

// A position line copied from the large Log, run in an empty folder, prints
// the places Bodies draws: each body's row in Astrolog's own listing holds
// the frame's longitude, in sign, degree and minute.
func TestACopiedLineRunInAnEmptyFolderPrintsWhatBodiesShows(t *testing.T) {
	d := clockScreen(t, restoreNow, offline(Options{}))
	f := d.m.textFrame
	i := slices.IndexFunc(d.m.LogLines(), func(l LogLine) bool {
		return l.Lane == LaneAsk && l.Held && len(f.Calls) > 0 && l.Text == f.Calls[0]
	})
	if i < 0 {
		t.Fatalf("fixture: the frame's first call %q has no held line", f.Calls)
	}
	var copied string
	d.m.opt.Clipboard = func(s string) error { copied = s; return nil }
	d.m.copyLogLines([]LogLine{d.m.LogLines()[i]}, false)
	cmd := exec.Command("sh", "-c", copied)
	cmd.Dir = testenv.Dir(t)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("the copied line %q: %v", copied, err)
	}
	rows := map[string]string{}
	for _, line := range strings.Split(ansi.Strip(string(out)), "\n") {
		if name, rest, ok := strings.Cut(strings.TrimSpace(line), ":"); ok && len(name) == 4 {
			rows[strings.TrimSpace(name)] = rest
		}
	}
	signs := []string{"Ari", "Tau", "Gem", "Can", "Leo", "Vir", "Lib", "Sco", "Sag", "Cap", "Aqu", "Pis"}
	checked := 0
	for _, p := range f.Positions {
		rest, ok := rows[p.Object.Name[:min(4, len(p.Object.Name))]]
		if !ok {
			t.Errorf("%s: Bodies draws it, the copied line's listing has no row for it", p.Object.Name)
			continue
		}
		checked++
		in := math.Mod(p.Longitude, 30)
		deg, mins := int(in), (in-math.Floor(in))*60
		floor := fmt.Sprintf("%2d%s%02d", deg, signs[int(p.Longitude/30)%12], int(mins))
		round := fmt.Sprintf("%2d%s%02d", deg, signs[int(p.Longitude/30)%12], int(math.Round(mins))%60)
		if !strings.Contains(rest, floor) && !strings.Contains(rest, round) {
			t.Errorf("%s: Bodies draws %s, the copied line prints %q", p.Object.Name, floor, rest)
		}
	}
	if checked < 14 {
		t.Errorf("only %d of the frame's bodies found in the copied line's listing", checked)
	}
}

// A frame without the Moon's row draws no void word: its searches are not
// among the answers drawn.
func TestNoMoonRowListsNoVoid(t *testing.T) {
	probeStub(t, nil)
	d := clockScreen(t, berlinAt(t, 2026, time.November, 20, 2, 46), withLane(offline(Options{})))
	moon, _ := d.m.sit.Lens().Registry.ByName("Moon")
	f := *d.m.textFrame
	f.Positions = slices.DeleteFunc(slices.Clone(f.Positions), func(p aspect.Position) bool { return p.Object.Number == moon.Number })
	d.m.textFrame = &f
	for _, a := range d.m.drawnAnswers() {
		if strings.HasPrefix(a.key, "void#") {
			t.Errorf("Bodies draws no Moon row, the void's searches %q are drawn", a.calls)
		}
	}
}
