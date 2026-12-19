package screen

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// Bodies' speed lane, cursor and the phase jump (item B6), by keys typed
// into the screen.

// berlinAt is a minute of Berlin's wall clock.
func berlinAt(t *testing.T, y int, mo time.Month, d, h, mi int) time.Time {
	t.Helper()
	z, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip("tzdata unavailable")
	}
	return time.Date(y, mo, d, h, mi, 0, 0, z)
}

// probeStub puts a station probe in place for the test: it counts its calls
// and answers marks for every position it is handed.
func probeStub(t *testing.T, marks map[int]question.Station) *int {
	t.Helper()
	calls := 0
	was := stationProbe
	stationProbe = func(_ context.Context, _ *question.Probers, _ []aspect.Position, _ time.Time, _ location.PlaceInfo, _ question.Lens) (map[int]question.Station, []string, error) {
		calls++
		return marks, []string{"astrolog probe"}, nil
	}
	wasCandidates := stationCandidates
	stationCandidates = func([]aspect.Position, aspect.Registry) bool { return true }
	t.Cleanup(func() { stationProbe, stationCandidates = was, wasCandidates })
	return &calls
}

// laneOf is the Bodies panel's row of body, as drawn.
func laneOf(m Model, body string) string { return bodiesRow(m, body) }

// A landed frame asks one probe; its mark is drawn on its body's row. A frame
// from memory brings its marks and asks no probe again.
func TestAFrameIsProbedOnceAndItsMarkDrawn(t *testing.T) {
	t.Logf("holds the recording %q (decision 0105)", "31-chart-batch~race")
	calls := probeStub(t, map[int]question.Station{3: question.StationRetro})
	d := clockScreen(t, berlinAt(t, 2026, time.October, 24, 9, 0), withLane(offline(Options{})))
	if *calls != 1 {
		t.Fatalf("the start's frame asked %d probes, want 1", *calls)
	}
	if line := laneOf(d.m, "Mercury"); !strings.Contains(line, "S/R") {
		t.Errorf("Mercury's row draws no S/R: %q", line)
	}
	if line := laneOf(d.m, "Venus"); strings.Contains(line, "S/R") || strings.Contains(line, "S/D") {
		t.Errorf("Venus's row draws a mark it was not given: %q", line)
	}
	d.key("d").key("D")
	if *calls != 2 {
		t.Errorf("a day on and back asked %d probes, want 2 (the day back is in memory)", *calls)
	}
	if line := laneOf(d.m, "Mercury"); !strings.Contains(line, "S/R") {
		t.Errorf("back from memory, Mercury's row lost its mark: %q", line)
	}
}

// A probe's answer marks only the frame it was asked for: one for another
// question, answered late or out of order, is dropped.
func TestAProbeForAnotherFrameMarksNothing(t *testing.T) {
	probeStub(t, nil)
	d := clockScreen(t, berlinAt(t, 2026, time.October, 24, 9, 0), withLane(offline(Options{})))
	current := d.m.textAsk
	other := current
	other.nowAt = state.InstantOf(current.nowAt.Time().Add(time.Hour))
	d.send(stationsMsg{ask: stationAsk{q: current}, marks: map[int]question.Station{3: question.StationDirect}})
	d.send(stationsMsg{ask: stationAsk{q: other}, marks: map[int]question.Station{3: question.StationRetro}})
	if line := laneOf(d.m, "Mercury"); !strings.Contains(line, "S/D") || strings.Contains(line, "S/R") {
		t.Errorf("Mercury's row after a late probe of another frame: %q, want S/D", line)
	}
	if got := d.m.stationsNow()[3]; got != question.StationDirect {
		t.Errorf("the marks now say %v", got)
	}
}

// The Moon's lane is the void owner's: on 20 November 2026 in Berlin the
// Moon is void from 02:46 until the sign change at 06:52, so v/c at 02:46 and
// nothing at 02:45.
func TestTheMoonsLaneIsTheVoidOwners(t *testing.T) {
	probeStub(t, nil)
	for _, c := range []struct {
		h, mi int
		want  string
	}{{2, 45, panel.MoonLaneNone}, {2, 46, panel.MoonLaneVoid}, {6, 51, panel.MoonLaneVoid}, {6, 52, panel.MoonLaneNone}} {
		d := clockScreen(t, berlinAt(t, 2026, time.November, 20, c.h, c.mi), withLane(offline(Options{})))
		moon, _ := d.m.sit.Lens().Registry.ByName("Moon")
		if got := d.m.moonLane()[moon.Number]; got != c.want {
			t.Errorf("%02d:%02d: the Moon's lane says %q, want %q", c.h, c.mi, got, c.want)
		}
		if c.want == panel.MoonLaneVoid && !strings.Contains(laneOf(d.m, "Moon"), "v/c") {
			t.Errorf("%02d:%02d: the Moon's row draws no v/c: %q", c.h, c.mi, laneOf(d.m, "Moon"))
		}
	}
}

// p and P jump Now to the next and previous phase where Enter on its row
// would: the Half Moon of 30 December 2026, 19:59. With its month not held,
// p does nothing.
func TestPAndPJumpToTheMoonsPhases(t *testing.T) {
	probeStub(t, nil)
	d := clockScreen(t, berlinAt(t, 2026, time.December, 30, 12, 0), withLane(offline(Options{})))
	half := berlinAt(t, 2026, time.December, 30, 19, 59).Add(59 * time.Second)
	d.key("p")
	if got := d.m.sit.Target(); !got.Equal(half) {
		t.Fatalf("p from noon: Now's target %v, want %v", got, half)
	}
	d.key("n").key("P")
	if got := d.m.sit.Target(); !got.Before(berlinAt(t, 2026, time.December, 30, 12, 0)) {
		t.Errorf("P from noon: Now's target %v, want a phase before", got)
	}
	d.m.voids = newVoidHold() // a screen that holds no month
	before := d.m.sit.Target()
	d.send(keyMsg("p"))
	if got := d.m.sit.Target(); !got.Equal(before) {
		t.Errorf("p with no month held moved Now to %v", got)
	}
}

// With Bodies in focus up and down move its cursor a row, stopping at both
// ends; Home and End go to the first and the last row.
func TestTheBodiesCursorMoves(t *testing.T) {
	probeStub(t, nil)
	d := clockScreen(t, berlinAt(t, 2026, time.October, 24, 9, 0), withLane(offline(Options{})))
	d.key("3")
	if d.m.focused() != PanelBodies {
		t.Fatal("3 did not focus Bodies")
	}
	row := func() int { return d.m.bodiesCursor() }
	d.key("up")
	if row() != 0 {
		t.Errorf("up on the first row moved to %d", row())
	}
	d.key("down").key("down")
	if row() != 2 {
		t.Errorf("two downs: row %d", row())
	}
	planets, under, _ := d.m.bodiesRows()
	d.send(tea.KeyMsg{Type: tea.KeyEnd}).settle()
	if row() != planets+under-1 {
		t.Errorf("End: row %d, want %d", row(), planets+under-1)
	}
	d.key("down")
	if row() != planets+under-1 {
		t.Errorf("down on the last row moved to %d", row())
	}
	d.send(tea.KeyMsg{Type: tea.KeyHome}).settle()
	if row() != 0 {
		t.Errorf("Home: row %d", row())
	}
	if !strings.Contains(ansi.Strip(d.m.View()), "1 of ") {
		t.Error("the Bodies counter does not show the first row")
	}
}

// The key bar offers p/P only where it has a phase to go to: with no month
// held, p does nothing, and the bar does not name it.
func TestTheMoonPhaseKeyIsOnTheBarOnlyWhereItActs(t *testing.T) {
	probeStub(t, nil)
	d := clockScreen(t, berlinAt(t, 2026, time.December, 30, 12, 0), withLane(offline(Options{})))
	if bar := ansi.Strip(d.m.keyBar()); !strings.Contains(bar, "Moon phase: p/P") {
		t.Fatalf("with its month held the bar does not offer the Moon phase: %q", bar)
	}
	d.m.voids = newVoidHold() // a screen that holds no month
	if bar := ansi.Strip(d.m.keyBar()); strings.Contains(bar, "Moon phase") {
		t.Errorf("with no phase to go to the bar offers the Moon phase: %q", bar)
	}
}
