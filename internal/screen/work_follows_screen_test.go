package screen

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/state"
)

// Decision 0122 on the screen's side: an input asks Astrolog only for what it
// changes on screen. The judge's check (internal/judge work_test.go) holds the
// calls of its scripts; these hold the cases its frozen clock cannot reach.

// A comparison of two open charts, Now not among them, reads no moment of
// Now: a day, a day and an hour ask nothing, and Now's row moves with each.
func TestAComparisonWithoutNowAsksNothingOfAStep(t *testing.T) {
	d := compareScreen(t, false, annaSelected, bobSelected)
	d.cursorOn("Bob")
	if !d.m.sit.Scene().Comparing {
		t.Fatal("fixture: Bob is not in a comparison")
	}
	for _, k := range []string{"d", "d", "h"} {
		want := textWant(d)
		if n := d.callsOf(k); n != 0 || textWant(d) != want {
			t.Errorf("%s in a comparison without Now made %d calls, the chart text asked again %v; want neither", k, n, textWant(d) != want)
		}
		if row := floatingChartRow(t, d.m); !rowShows(d.m, row, d.m.sit.Target()) {
			t.Errorf("after %s Now's row is %q, want %v", k, row, d.m.sit.Target())
		}
	}
}

// With Now among the compared charts a step asks the comparison again.
func TestAComparisonWithNowAsksAgainAtAStep(t *testing.T) {
	d := compareScreen(t, true, annaSelected)
	d.cursorOn("Anna")
	if sc := d.m.sit.Scene(); !sc.Comparing || !sc.ShowsNow() {
		t.Fatal("fixture: Anna is not compared with Now")
	}
	if want := textWant(d); d.key("d") != nil && textWant(d) == want {
		t.Error("a step in a comparison with Now did not ask the chart text again")
	}
}

// The minute tick in a comparison without Now asks nothing and moves Now's
// row to the new minute.
func TestTheMinuteTickInAComparisonWithoutNowAsksNothing(t *testing.T) {
	d := compareScreen(t, false, annaSelected, bobSelected)
	clk := restoreNow
	d.m.opt.Now = func() time.Time { return clk }
	d.cursorOn("Bob")
	if !d.m.sit.FollowsClock() || d.m.nowTickGen == 0 {
		t.Fatal("fixture: Now does not follow the clock")
	}
	clk = restoreNow.Add(time.Minute)
	before, want := astrologAsked(), textWant(d)
	d.tick()
	if n := astrologAsked() - before; n != 0 || textWant(d) != want {
		t.Errorf("the tick made %d calls, the chart text asked again %v; want neither", n, textWant(d) != want)
	}
	if row := floatingChartRow(t, d.m); !rowShows(d.m, row, clk) || !d.m.sit.Moment().Equal(clk) {
		t.Errorf("after the tick Now's row is %q, moment %v, want %v", row, d.m.sit.Moment(), clk)
	}
}

// A step marks the report stale only when its own question moved: Anna's
// chart report, compared with Now, is the same question after a day, so it
// stays as it is and is not read again, though the comparison is asked again.
// Now's own report waits (TestAStepMakesTheReportWait).
func TestAStepMakesOnlyAMovedReportWait(t *testing.T) {
	var mu sync.Mutex
	var whens []time.Time
	o := func(_ context.Context, when time.Time, _ location.PlaceInfo, _ question.Lens, req question.RawReportRequest) (string, string, error) {
		mu.Lock()
		defer mu.Unlock()
		whens = append(whens, when)
		return "Astrolog 8.00 chart for the chart\nits second line\n", "astrolog -fake", nil
	}
	read := func() []time.Time {
		mu.Lock()
		defer mu.Unlock()
		return append([]time.Time(nil), whens...)
	}
	d := compareStart(t, true, annaSelected)
	d.m.opt.Reports = fromText(o)
	d.settle()
	d.cursorOn("Anna")
	d.key("enter").key("]")
	if d.m.detailsSurface() != surfaceReport || d.m.st.Surfaces()[surfaceReport].Content.Kind != state.Landed {
		t.Fatalf("fixture: Details shows %v, its report %+v", d.m.detailsSurface(), d.m.st.Surfaces()[surfaceReport].Content)
	}
	n := len(read())
	d.send(keyMsg("d"))
	if c := d.m.st.Surfaces()[surfaceReport].Content; c.Kind != state.Landed {
		t.Errorf("after a step Anna's report does not stay: %+v", c)
	}
	d.settle()
	if got := read(); len(got) != n {
		t.Errorf("Anna's report was read again after a step: %v", got[n:])
	}
}

// The console covers Details (0122): the minute tick under it reads no report
// for a Details nobody sees, and closing it reads the report once, at the
// new minute.
func TestTheConsoleCoversDetailsSoATickAsksNothing(t *testing.T) {
	var mu sync.Mutex
	var whens []time.Time
	o := offline(Options{})
	o.Reports = fromText(func(_ context.Context, when time.Time, _ location.PlaceInfo, _ question.Lens, req question.RawReportRequest) (string, string, error) {
		mu.Lock()
		defer mu.Unlock()
		whens = append(whens, when)
		return "Astrolog 8.00 chart for the chart\nits second line\n", "astrolog -fake", nil
	})
	read := func() []time.Time {
		mu.Lock()
		defer mu.Unlock()
		return append([]time.Time(nil), whens...)
	}
	clk := restoreNow
	d := clockScreen(t, restoreNow, o)
	d.m.opt.Now = func() time.Time { return clk }
	d.key("enter").key("]")
	if d.m.detailsSurface() != surfaceReport || d.m.st.Surfaces()[surfaceReport].Content.Kind != state.Landed {
		t.Fatalf("fixture: Details shows %v, its report %+v", d.m.detailsSurface(), d.m.st.Surfaces()[surfaceReport].Content)
	}
	d.m = d.m.openConsole()
	if !d.m.consoleHasKeys() {
		t.Fatal("fixture: the console did not open")
	}
	n := len(read())
	clk = restoreNow.Add(time.Minute)
	d.tick()
	if got := read(); len(got) != n {
		t.Errorf("the tick under the console read the report: %v", got[n:])
	}
	d.key("esc").settle()
	if got := read(); len(got) != n+1 || !got[n].Equal(clk) {
		t.Errorf("closing the console read the report at %v, want once at %v", got[n:], clk)
	}
}
