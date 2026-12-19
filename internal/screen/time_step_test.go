package screen

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/features/timeline"
	"github.com/cruiserxyz/sextile/internal/screen/state"
)

// The time keys, ported from the old screen's time_step_test.go,
// minute_step_test.go and live_now_test.go: the screen is started on a real
// session, driven by its keys, and every chart is cast by the real Astrolog.

// clockScreen is the screen started on the scratch session at the clock now,
// with Default city Berlin, every answer of the start in.
func clockScreen(t *testing.T, now time.Time, o Options) *driver {
	t.Helper()
	sessionSandbox(t)
	o.Session, o.Now = open(t), func() time.Time { return now }
	m := New(o)
	m.width, m.height = 132, 40
	d := &driver{t: t, m: m}
	_, aspects := registries()
	for _, msg := range []tea.Msg{probedMsg{}, ephemerisMsg{}, prefsMsg{candidate: &berlinCity},
		atlasMsg{index: []location.Indexed{}}, objectsMsg{rows: restoreRegistry()}, aspectsMsg{rows: aspects}} {
		d.send(msg)
	}
	if !d.m.sit.HasCharts() {
		t.Fatalf("no charts were set up (reports %q)", d.m.Reports())
	}
	return d.settle()
}

func berlinZone(t *testing.T) *time.Location {
	t.Helper()
	z, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	return z
}

// floatingChartRow is the floating chart's row as the Chart panel draws it,
// without its border: the panel's last row.
func floatingChartRow(t *testing.T, m Model) string {
	t.Helper()
	var rows []string
	in := false
	for _, line := range strings.Split(ansi.Strip(m.View()), "\n") {
		switch {
		case strings.Contains(line, "[2] Chart"):
			in = true
		case in && strings.HasPrefix(line, "╰"):
			if len(rows) == 0 {
				t.Fatal("the Chart panel has no rows")
			}
			return rows[len(rows)-1]
		case in:
			cell := strings.TrimPrefix(line, "│")
			if i := strings.Index(cell, "│"); i >= 0 {
				cell = cell[:i]
			}
			rows = append(rows, cell)
		}
	}
	t.Fatal("no Chart panel on screen")
	return ""
}

// rowShows says the row spells the moment at as Berlin's wall clock.
func rowShows(m Model, row string, at time.Time) bool {
	c := placeCells(m.clock(), at, m.sit.Place(), nil)
	return c.ok && strings.Contains(row, c.date) && strings.Contains(row, c.clock)
}

// attachedTitle says the row opens with one of the titles of a chart that
// follows the clock; movedTitle with `~` alone.
// The title is read after the row's cursor and selection marks.
func attachedTitle(row string) bool {
	row = rowTitle(row)
	return strings.HasPrefix(row, "~ Now") || strings.HasPrefix(row, "~Now") || strings.HasPrefix(row, "Now")
}

func movedTitle(row string) bool {
	return strings.HasPrefix(rowTitle(row), "~ ") && !attachedTitle(row)
}

// rowTitle is the row from its title on: past the marks before it.
func rowTitle(row string) string {
	if i := strings.IndexAny(row, "~N"); i >= 0 {
		return row[i:]
	}
	return row
}

// Each of the fourteen keys, with the cursor on an open chart compared with
// Now on its pair tab, moves Now only: the target steps by the key's unit in
// Berlin's wall clock, the frame lands at it, and the cursor, the selection,
// the pair, the Details tab and the open chart's moment stay.
func TestEveryStepKeyMovesNowOnly(t *testing.T) {
	t.Logf("holds the recording %q (decision 0106)", "22-save-prompt~race-start")
	d := selectAnnaThenNow(t)
	d.key("up").key("]")
	sc := d.m.sit.Scene()
	if !sc.Comparing || sc.Cursor.Floating || sc.Pair == nil {
		t.Fatal("fixture: the cursor is not on Anna's pair with Now")
	}
	zone := berlinZone(t)
	cursor, pair, tab, focus := d.m.sit.Cursor(), sc.PairIndex(), d.m.detailsActive(), d.m.focused()
	selected := d.slots().SelectedInOrder()
	anna := d.slots().All()[cursor].Time
	steps := []struct {
		key                 string
		years, months, days int
		dur                 time.Duration
	}{
		{"y", 1, 0, 0, 0}, {"Y", -1, 0, 0, 0},
		{"o", 0, 1, 0, 0}, {"O", 0, -1, 0, 0},
		{"w", 0, 0, 7, 0}, {"W", 0, 0, -7, 0},
		{"d", 0, 0, 1, 0}, {"D", 0, 0, -1, 0},
		{"h", 0, 0, 0, time.Hour}, {"H", 0, 0, 0, -time.Hour},
		{"m", 0, 0, 0, time.Minute}, {"M", 0, 0, 0, -time.Minute},
		{"s", 0, 0, 0, time.Second}, {"S", 0, 0, 0, -time.Second},
	}
	for _, s := range steps {
		before := d.m.sit.Target()
		d.key(s.key)
		want := before.In(zone).AddDate(s.years, s.months, s.days).Add(s.dur)
		if got := d.m.sit.Target(); !got.Equal(want) {
			t.Errorf("%s: Now is wanted at %v, want %v", s.key, got, want)
		}
		if got := d.m.sit.Moment(); !got.Equal(want) {
			t.Errorf("%s: Now's frame landed at %v, want %v", s.key, got, want)
		}
		sc := d.m.sit.Scene()
		all := d.slots().All()
		if d.m.sit.Cursor() != cursor || sc.PairIndex() != pair || d.m.detailsActive() != tab || d.m.focused() != focus {
			t.Errorf("%s moved the cursor %d, the pair %d, the Details tab %v or the focus %v", s.key, d.m.sit.Cursor(), sc.PairIndex(), d.m.detailsActive(), d.m.focused())
		}
		if got := d.slots().SelectedInOrder(); len(got) != len(selected) || got[0].Chart.Name != selected[0].Chart.Name || !got[1].Floating {
			t.Errorf("%s changed the selection", s.key)
		}
		if !all[cursor].Time.Equal(anna) {
			t.Errorf("%s moved Anna to %v", s.key, all[cursor].Time)
		}
		if row := floatingChartRow(t, d.m); !movedTitle(row) || !rowShows(d.m, row, want) {
			t.Errorf("%s: Now's row is %q", s.key, row)
		}
	}
}

// With the cursor on an open chart alone, a step moves Now and asks nothing:
// Bodies shows the open chart, whose cast does not read Now, so no frame of
// Now is drawn and its moment commits at once (Sprint IIa item 3). Now's row
// shows the new time, titled `~`, and the Timeline's day and nearest event
// move with it; back on Now the frame is asked at the same moment.
func TestAStepOnAnOpenChartAloneAsksNothing(t *testing.T) {
	d, _ := removeScreen(t, annaPlain)
	d.cursorOn("Anna")
	start, want := d.m.sit.Moment(), textWant(d)
	d.key("d")
	target := start.AddDate(0, 0, 1)
	if !d.m.sit.Target().Equal(target) || textWant(d) != want {
		t.Fatalf("a step on Anna: target %v, text asked again %v", d.m.sit.Target(), textWant(d) != want)
	}
	if !d.m.sit.Moment().Equal(target) {
		t.Errorf("a step on Anna: Now's moment stays %v, want %v; the Timeline reads its day from it", d.m.sit.Moment(), target)
	}
	if row := floatingChartRow(t, d.m); !movedTitle(row) || !rowShows(d.m, row, target) {
		t.Errorf("Now's row after a step on Anna is %q, want %v", row, target)
	}
	d.key("down")
	if !d.m.sit.Moment().Equal(target) || !rowShows(d.m, floatingChartRow(t, d.m), target) {
		t.Errorf("on Now the frame landed at %v, want %v", d.m.sit.Moment(), target)
	}
}

// Five quick steps, pressed before any answer, land five steps on, and every
// frame drawn on the way shows a moment whose frame has landed (old
// TestAdvanceTime_LeadingThenCoalesce).
func TestFiveQuickStepsLandFiveOn(t *testing.T) {
	d := clockScreen(t, restoreNow, offline(Options{}))
	start := d.m.sit.Moment()
	landed := []time.Time{start}
	shownLanded := func(when string) {
		row := floatingChartRow(t, d.m)
		for _, at := range landed {
			if rowShows(d.m, row, at) && d.m.sit.Moment().Equal(at) {
				return
			}
		}
		t.Fatalf("%s: Now's row %q shows no landed moment (landed %v, moment %v)", when, row, landed, d.m.sit.Moment())
	}
	for range 5 {
		d.send(keyMsg("d"))
		shownLanded("after a key")
	}
	for d.m.eng.Pending() > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		msg, ok := d.m.eng.Next(ctx)
		cancel()
		if !ok {
			t.Fatal("an answer owed never came")
		}
		if tm, ok := unacted(msg).(textMsg); ok && tm.q.readsNow() {
			landed = append(landed, tm.q.nowAt.Time())
		}
		d.send(msg)
		shownLanded("after an answer")
	}
	want := start.AddDate(0, 0, 5)
	if !d.m.sit.Target().Equal(want) || !d.m.sit.Moment().Equal(want) || !rowShows(d.m, floatingChartRow(t, d.m), want) {
		t.Fatalf("five steps: target %v, moment %v, want %v", d.m.sit.Target(), d.m.sit.Moment(), want)
	}
}

// The steps follow Astrolog's calendar at Berlin's wall clock: a month from
// the 31st carries into the next month as Astrolog's date does, a year from
// 29 February likewise, a day from Julian 4 October 1582 is Gregorian 15
// October, and a day back over the end of summer time keeps the clock.
func TestStepsFollowAstrologsCalendar(t *testing.T) {
	zone := berlinZone(t)
	for _, c := range []struct {
		name     string
		start    time.Time
		key      string
		want     time.Time
		wantDate string // the row's date after the step
	}{
		{"a month from 31 January", time.Date(2026, 1, 31, 12, 0, 0, 0, zone), "o", time.Date(2026, 3, 3, 12, 0, 0, 0, zone), "Mar  3, 2026"},
		{"a year from 29 February", time.Date(2024, 2, 29, 12, 0, 0, 0, zone), "y", time.Date(2025, 3, 1, 12, 0, 0, 0, zone), "Mar  1, 2025"},
		// Julian 4 October 1582 is Gregorian 14 October: one day on is 15
		// October, which Astrolog's own header labels Julian 5 October (its
		// label turns to Gregorian ten days late, astrolog.jdWindow): the row
		// shows Astrolog's label.
		{"a day across the reform", time.Date(1582, 10, 14, 11, 0, 0, 0, time.UTC), "d", time.Date(1582, 10, 15, 11, 0, 0, 0, time.UTC), ""},
		// Before the reform a month is Astrolog's Julian month: Julian 25
		// January 1572 is Gregorian 4 February, Julian 25 February Gregorian
		// 6 March, where Go's calendar would land two days short.
		{"a month before the reform", time.Date(1572, 2, 4, 11, 0, 0, 0, time.UTC), "o", time.Date(1572, 3, 6, 11, 0, 0, 0, time.UTC), "Feb 25, 1572 Jul"},
		// Summer time ends at 03:00 on 25 October 2026: a day back is 25 hours.
		{"a day back over the end of summer time", time.Date(2026, 10, 25, 9, 0, 0, 0, zone), "D", time.Date(2026, 10, 24, 9, 0, 0, 0, zone), "Oct 24, 2026"},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := clockScreen(t, c.start, offline(Options{}))
			d.key(c.key)
			if got := d.m.sit.Target(); !got.Equal(c.want) {
				t.Fatalf("Now is wanted at %v, want %v", got, c.want)
			}
			row := floatingChartRow(t, d.m)
			if !d.m.sit.Moment().Equal(c.want) || !rowShows(d.m, row, c.want) || !strings.Contains(row, c.wantDate) {
				t.Errorf("Now's row is %q (moment %v), want %s", row, d.m.sit.Moment(), c.wantDate)
			}
		})
	}
	t.Run("the clock kept, read on the row", func(t *testing.T) {
		d := clockScreen(t, time.Date(2026, 10, 25, 9, 0, 0, 0, zone), offline(Options{}))
		d.key("D")
		if row := floatingChartRow(t, d.m); !strings.Contains(row, " 9:00:00 +2 DT") {
			t.Errorf("a day back over the end of summer time shows %q, want 9:00 summer time", row)
		}
	})
	t.Run("Julian before the step", func(t *testing.T) {
		d := clockScreen(t, time.Date(1582, 10, 14, 11, 0, 0, 0, time.UTC), offline(Options{}))
		if row := floatingChartRow(t, d.m); !strings.Contains(row, "Oct  4, 1582 Jul") {
			t.Fatalf("fixture: the start shows %q, not Julian 4 October", row)
		}
		d.key("d").key("D")
		if row := floatingChartRow(t, d.m); !strings.Contains(row, "Oct  4, 1582 Jul") {
			t.Errorf("a day on and back shows %q, want Julian 4 October", row)
		}
	})
}

// A step that would land before Julian Day 0 changes nothing and says why in
// the old screen's words; a step that lands after it is taken.
func TestAStepBeforeJulianDayZeroIsRefused(t *testing.T) {
	start := time.Date(-4713, 11, 24, 18, 0, 0, 0, time.UTC) // Julian Day 0 and six hours
	if question.TooEarly(start) || !question.TooEarly(start.AddDate(0, 0, -1)) {
		t.Fatal("fixture: the start is not within a day after Julian Day 0")
	}
	d := clockScreen(t, start, offline(Options{}))
	moment := d.m.sit.Moment()
	for _, k := range []string{"D", "Y", "O", "W"} {
		d.key(k)
		if !d.m.sit.Target().Equal(start) || !d.m.sit.Moment().Equal(moment) || !d.m.sit.FollowsClock() {
			t.Errorf("%s before Julian Day 0: target %v, moment %v, follows %v", k, d.m.sit.Target(), d.m.sit.Moment(), d.m.sit.FollowsClock())
		}
	}
	if n := said(d.m, "the earliest moment Astrolog can cast is in 4713 BC"); n != 4 {
		t.Errorf("the refusal was said %d times, want 4: %q", n, d.m.Reports())
	}
	d.key("H")
	if want := start.Add(-time.Hour); !d.m.sit.Target().Equal(want) {
		t.Errorf("an hour back is wanted at %v, want %v", d.m.sit.Target(), want)
	}
	// Julian Day 0 itself is no moment a chart can be cast for
	for range 5 {
		d.key("H")
	}
	if want := start.Add(-5 * time.Hour); !d.m.sit.Target().Equal(want) {
		t.Errorf("hours back ended at %v, want %v, an hour past Julian Day 0", d.m.sit.Target(), want)
	}
}

// `n` after steps returns Now to the clock: its target, its frame and its
// title `~ Now`; every step titles it `~`.
func TestNowReturnsToTheClock(t *testing.T) {
	d := clockScreen(t, restoreNow, offline(Options{}))
	if row := floatingChartRow(t, d.m); !attachedTitle(row) || !d.m.sit.FollowsClock() {
		t.Fatalf("at the start Now's row is %q", row)
	}
	for _, k := range []string{"d", "h", "Y"} {
		d.key(k)
		if row := floatingChartRow(t, d.m); !movedTitle(row) || d.m.sit.FollowsClock() {
			t.Errorf("after %s Now's row is %q", k, row)
		}
	}
	d.key("n")
	row := floatingChartRow(t, d.m)
	if !d.m.sit.Target().Equal(restoreNow) || !d.m.sit.Moment().Equal(restoreNow) || !d.m.sit.FollowsClock() {
		t.Errorf("after n: target %v, moment %v, follows %v", d.m.sit.Target(), d.m.sit.Moment(), d.m.sit.FollowsClock())
	}
	if !attachedTitle(row) || !rowShows(d.m, row, restoreNow) {
		t.Errorf("after n Now's row is %q", row)
	}
}

// A step ends the report's `/` query, as the old screen's clearDetailsFilters
// does; `n` keeps it, as the old jumpFloatingToNow does.
func TestAStepEndsTheReportQuery(t *testing.T) {
	d := clockScreen(t, restoreNow, offline(Options{}))
	d.m = d.m.withReportSearch(detailsSearch{query: "Sun"})
	d.key("n")
	if d.m.reportSearch().query != "Sun" {
		t.Fatal("n ended the report's query")
	}
	d.key("d")
	if d.m.reportSearch() != (detailsSearch{}) {
		t.Errorf("a step kept the report's query %+v", d.m.reportSearch())
	}
}

// A step makes the report Details shows wait for the chart text, then reads
// it at the moment the frame landed (old waitDetailsForText).
func TestAStepMakesTheReportWait(t *testing.T) {
	var mu sync.Mutex
	var whens []time.Time
	o := offline(Options{})
	o.Reports = fromText(func(_ context.Context, when time.Time, _ location.PlaceInfo, _ question.Lens, req question.RawReportRequest) (string, string, error) {
		mu.Lock()
		defer mu.Unlock()
		whens = append(whens, when)
		return "Astrolog 8.00 chart for the chart\nits second line\n", "astrolog -fake", nil
	})
	d := clockScreen(t, restoreNow, o)
	d.key("enter").key("]")
	if d.m.detailsSurface() != surfaceReport || d.m.st.Surfaces()[surfaceReport].Content.Kind != state.Landed {
		t.Fatalf("fixture: Details shows %v, its report %+v", d.m.detailsSurface(), d.m.st.Surfaces()[surfaceReport].Content)
	}
	d.send(keyMsg("d"))
	if c := d.m.st.Surfaces()[surfaceReport].Content; c.Kind != state.Waiting {
		t.Errorf("after a step the report does not wait: %+v", c)
	}
	d.settle()
	mu.Lock()
	defer mu.Unlock()
	if want := restoreNow.AddDate(0, 0, 1); len(whens) != 2 || !whens[1].Equal(want) {
		t.Errorf("the reports were read at %v, want the start and then %v", whens, want)
	}
}

// Before the charts are set up the keys do nothing.
func TestTimeKeysWithoutChartsDoNothing(t *testing.T) {
	m := started(New(Options{}), nil)
	m.width, m.height = 132, 40
	for _, k := range []string{"d", "Y", "s", "n"} {
		next, cmd := m.Update(keyMsg(k))
		if got := next.(Model); got.sit.HasCharts() || !got.sit.Target().IsZero() || cmd != nil || len(got.Reports()) != len(m.Reports()) {
			t.Errorf("%s without charts did something", k)
		}
	}
}

// The rough Timeline is asked by the month Now is wanted in: a step inside the
// month asks nothing, a month step asks once.
func TestTheTimelineAsksOncePerMonth(t *testing.T) {
	var asked atomic.Int32
	search := func(_ context.Context, moment time.Time, _ location.PlaceInfo, _ question.Lens) ([]question.TimelineRow, error) {
		asked.Add(1)
		return []question.TimelineRow{{Instant: moment.Add(time.Hour), Line: "Sun Tri Jupiter"}}, nil
	}
	d := clockScreen(t, restoreNow, Options{Unlisted: []door.Feature{timeline.Feature(timeline.Config{Search: listSearch(search)})}, Reports: fromText(fakeReport)})
	d.key("enter")
	if d.m.detailsActive() != TabDetailsTimeline || asked.Load() != 1 {
		t.Fatalf("fixture: Details shows %v, the Timeline was asked %d times", d.m.detailsActive(), asked.Load())
	}
	d.key("d") // 29 to 30 November
	if n := asked.Load(); n != 1 {
		t.Errorf("a step inside the month asked the Timeline: %d asks", n)
	}
	d.key("o") // to December
	if n := asked.Load(); n != 2 {
		t.Errorf("a month step asked the Timeline %d times, want once", n-1)
	}
}

// A Now stepped to a moment outside 1678 to 2262, where a moment kept as Unix
// nanoseconds overflows, is read at its own date everywhere: the chart text
// lands there, the Timeline is asked for that month and the report for that
// moment.
func TestAStepFarFromTodayIsReadAtItsOwnDate(t *testing.T) {
	for _, start := range []time.Time{
		time.Date(1600, 3, 1, 11, 0, 0, 0, time.UTC),
		time.Date(2300, 3, 1, 11, 0, 0, 0, time.UTC),
	} {
		t.Run(start.Format("2006"), func(t *testing.T) {
			var mu sync.Mutex
			var listed, reported []time.Time
			search := func(_ context.Context, moment time.Time, _ location.PlaceInfo, _ question.Lens) ([]question.TimelineRow, error) {
				mu.Lock()
				defer mu.Unlock()
				listed = append(listed, moment)
				return []question.TimelineRow{{Instant: moment.Add(time.Hour), Line: "Sun Tri Jupiter"}}, nil
			}
			report := func(ctx context.Context, when time.Time, p location.PlaceInfo, l question.Lens, req question.RawReportRequest) (string, string, error) {
				mu.Lock()
				reported = append(reported, when)
				mu.Unlock()
				return fakeReport(ctx, when, p, l, req)
			}
			d := clockScreen(t, start, Options{Unlisted: []door.Feature{timeline.Feature(timeline.Config{Search: listSearch(search)})}, Reports: fromText(report)})
			d.key("enter") // Details on the Timeline
			d.key("o")     // a month on: the Timeline is asked again
			d.key("]")     // the report
			d.key("d")
			d.settle()
			want := start.In(berlinZone(t)).AddDate(0, 1, 1) // a calendar step keeps Berlin's wall clock
			if got := d.m.sit.Moment(); !got.Equal(want) {
				t.Errorf("the chart text landed at %v, want %v", got, want)
			}
			mu.Lock()
			defer mu.Unlock()
			if n := len(listed); n == 0 || listed[n-1].Year() != start.Year() || listed[n-1].Month() != want.Month() {
				t.Errorf("the Timeline was asked for %v, want %s %d", listed, want.Month(), want.Year())
			}
			if n := len(reported); n == 0 || !reported[n-1].Equal(want) {
				t.Errorf("the report was read at %v, want %v last", reported, want)
			}
		})
	}
}
