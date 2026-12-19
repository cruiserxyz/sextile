package screen

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/features/timeline"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// What Astrolog could not answer is never drawn as nothing to see.

// A failed search for stations marks its body's row "?", says why in the large
// Log, and is asked again when the frame comes back.
func TestAFailedStationSearchIsMarked(t *testing.T) {
	calls := probeStub(t, nil)
	fails := true
	ok := stationProbe
	stationProbe = func(ctx context.Context, p *question.Probers, pos []aspect.Position, at time.Time, place location.PlaceInfo, l question.Lens) (map[int]question.Station, []string, error) {
		marks, cmds, err := ok(ctx, p, pos, at, place, l)
		if fails {
			return map[int]question.Station{3: question.StationUnknown}, cmds, errors.New("boom")
		}
		return marks, cmds, err
	}
	d := clockScreen(t, berlinAt(t, 2026, time.October, 24, 9, 0), withLane(offline(Options{})))
	if line := laneOf(d.m, "Mercury"); !strings.Contains(line, "?") {
		t.Errorf("Mercury's row after a failed search: %q, want a ?", line)
	}
	if line := laneOf(d.m, "Venus"); strings.Contains(line, "?") {
		t.Errorf("Venus's row is marked too: %q", line)
	}
	if want := "The search for stations failed, " + answerFallback; !slices.Contains(heldWords(d), want) {
		t.Errorf("the large Log holds %q, want %q", heldWords(d), want)
	}
	fails = false
	before := *calls
	d.key("d").key("D")
	if *calls != before+2 {
		t.Errorf("a day on and back asked %d searches, want 2: a failed one is not kept", *calls-before)
	}
	if line := laneOf(d.m, "Mercury"); strings.Contains(line, "?") {
		t.Errorf("Mercury's row keeps the ? of a search that has since succeeded: %q", line)
	}
}

// The Moon's void search that failed says why in the large Log, while the "?"
// of its row is drawn.
func TestAFailedVoidSearchSaysWhy(t *testing.T) {
	probeStub(t, nil)
	d := clockScreen(t, berlinAt(t, 2026, time.October, 24, 9, 0), withLane(offline(Options{})))
	want := "The Moon's void time was not read, " + answerFallback
	if slices.Contains(heldWords(d), want) {
		t.Fatal("fixture: the search has not failed yet")
	}
	d.send(voidMsg{ask: d.m.void.asked, err: errors.New("boom")})
	if !slices.Contains(heldWords(d), want) {
		t.Errorf("the large Log holds %q, want %q", heldWords(d), want)
	}
}

// Details' title ends in " ?" while the Timeline lacks a part that could not be
// read, and rule I13 names a title that says otherwise.
func TestATimelineNotReadWholeIsMarkedInItsTitle(t *testing.T) {
	var failures []question.TimelineFailure
	search := func(_ context.Context, req question.TimelineRequest) (question.TimelineResult, error) {
		if req.Moon {
			return question.TimelineResult{}, nil
		}
		return question.TimelineResult{Failures: failures}, nil
	}
	screen := func() Model {
		o := offline(Options{Unlisted: []door.Feature{timeline.Feature(timeline.Config{Search: search})}})
		return clockScreen(t, berlinAt(t, 2026, time.October, 24, 9, 0), o).m
	}
	top := func(m Model) string {
		r := m.layout().rects[PanelDetails]
		return ansi.Cut(strings.Split(ansi.Strip(m.View()), "\n")[r.y], r.x, r.x+r.w)
	}
	i12 := func(m Model, frame string) string { return m.unreadUnsaid(frame) }
	whole := screen()
	if got := top(whole); strings.Contains(got, unreadMark) {
		t.Errorf("the whole list read, Details' title is marked: %q", got)
	}
	failures = []question.TimelineFailure{{Search: "-d", Err: errors.New("boom")}}
	part := screen()
	if got := top(part); !strings.Contains(got, unreadMark) {
		t.Errorf("a part not read, Details' title is not marked: %q", got)
	}
	if a, b := i12(whole, whole.View()), i12(part, part.View()); a != "" || b != "" {
		t.Errorf("I13 names a title that is right: %q, %q", a, b)
	}
	if i12(part, whole.View()) == "" || i12(whole, part.View()) == "" {
		t.Error("I13 passes a title that says otherwise than the answer")
	}
}

// A chart report whose chart shows fixed stars says in the large Log that it is
// without them; with none chosen it says nothing.
func TestAReportWithoutItsStarsSaysSo(t *testing.T) {
	for _, stars := range []bool{false, true} {
		d := clockScreen(t, berlinAt(t, 2026, time.October, 24, 9, 0), Options{NoLane: true, Reports: fromText(fakeReport)})
		lens := d.m.sit.Lens()
		pick := []int{0, 1, 2}
		if stars {
			i := slices.IndexFunc(lens.Registry, func(o aspect.RegistryObject) bool { return o.Star })
			if i < 0 {
				t.Fatal("fixture: no fixed star in the registry")
			}
			pick = append(pick, lens.Registry[i].Number)
		}
		lens.Objects = recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: pick}
		d.m, _ = d.m.apply(actOf(func(a *door.Act) { a.Sitting(sitting.ChartsSetUp{Slots: d.m.sit.Slots(), Lens: lens}) }))
		d.key("d")
		d.m = d.m.withDetailsTab(d.m.focused(), TabDetailsReport)
		d.key("d")
		if d.m.detailsSurface() != surfaceReport {
			t.Fatal("fixture: Details does not show the report")
		}
		if got := slices.Contains(heldWords(d), noStarsLine); got != stars {
			t.Errorf("stars chosen: %v, the large Log holds %q", stars, heldWords(d))
		}
	}
}

// The shipped Timeline says a failed search in the Log's words, never in the
// error's own.
func TestAFailedTimelineIsSaidInTheLogsWords(t *testing.T) {
	m := clockScreen(t, berlinAt(t, 2026, time.October, 24, 9, 0), Options{NoLane: true}).m
	fs := listed(Options{}, newVoidHold(), newCycleHold())
	tl := fs[slices.IndexFunc(fs, func(f door.Feature) bool { return f.Name == "timeline" })]
	a, ok := tl.Tab.Ask(m.facts())
	if !ok {
		t.Fatal("fixture: the Timeline asks nothing")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	act := actOf(a.Run(ctx))
	var said []string
	for _, op := range act.Ops() {
		if o, ok := op.(door.SayOp); ok {
			said = append(said, o.Say.Line)
		}
	}
	if want := []string{"the events could not be read, Astrolog took too long"}; !slices.Equal(said, want) {
		t.Errorf("the Log says %q, want %q", said, want)
	}
}
