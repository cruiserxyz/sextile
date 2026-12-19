package screen

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// Two or more selected charts make a comparison, ported from the old screen's
// base_stays_test.go, selected_pairs_test.go, columns_test.go,
// bodies_columns_test.go and pair_bodies_test.go: the screen is started on a
// real session and driven by its keys, and every chart is cast by the real
// Astrolog.

// compareScreen is removeScreen with Now selected or not in the session.
func compareScreen(t *testing.T, nowSelected bool, charts ...openChart) *driver {
	t.Helper()
	return compareStart(t, nowSelected, charts...).settle()
}

// compareStart is compareScreen before anything the start asked has landed.
func compareStart(t *testing.T, nowSelected bool, charts ...openChart) *driver {
	t.Helper()
	sessionSandbox(t)
	h := open(t)
	s := h.Session()
	for _, c := range charts {
		pool(t, c.file, c.text)
		s.Slots = append(s.Slots, store.SessionSlot{Chart: copyIn(t, h, c.file), Usable: true, Selected: c.selected, Bodies: c.bodies})
	}
	s.FloatingSelected = nowSelected
	writeSession(t, h, s)
	m := New(offline(Options{Session: open(t), Now: func() time.Time { return restoreNow }}))
	m.width, m.height = 132, 40
	d := &driver{t: t, m: m}
	_, aspects := registries()
	for _, msg := range []tea.Msg{probedMsg{}, ephemerisMsg{}, prefsMsg{candidate: &berlinCity},
		atlasMsg{index: []location.Indexed{}}, objectsMsg{rows: restoreRegistry()}, aspectsMsg{rows: aspects}} {
		d.send(msg)
	}
	return d
}

var (
	annaSelected = openChart{file: "anna.as", text: annaPool, selected: true}
	bobSelected  = openChart{file: "bob.as", text: bobPool, selected: true}
	cleoSelected = openChart{file: "cleo.as", text: cleoPool, selected: true}
)

// selectAnnaThenNow is recording 04's keys: up onto Anna, select her, down
// onto Now, select it.
func selectAnnaThenNow(t *testing.T) *driver {
	t.Helper()
	d, _ := removeScreen(t, annaPlain)
	d.key("up").key(" ").key("down").key(" ")
	if f := d.m.textFrame; f == nil || !f.cast.comparing || !bright(d) {
		t.Fatal("fixture: selecting Anna and Now made no comparison")
	}
	return d
}

// baseOf is the name of the comparison's base (①), "" for none.
func baseOf(d *driver) string {
	if b := d.m.sit.Scene().Baseline; b != nil {
		return b.Chart.Name
	}
	return ""
}

// bodiesTitleOnScreen is the Bodies panel's title as drawn.
func bodiesTitleOnScreen(d *driver) string {
	for _, line := range strings.Split(ansi.Strip(d.m.View()), "\n") {
		if i := strings.Index(line, "[3] "); i >= 0 {
			title := line[i+4:]
			return strings.TrimSpace(strings.TrimRight(title[:strings.IndexAny(title+"─", "─")], " "))
		}
	}
	return ""
}

// bodiesRow is the Bodies row naming the object as drawn, colours stripped;
// "" when no row names it.
func bodiesRow(m Model, name string) string {
	r, ok := m.layout().rects[PanelBodies]
	if !ok {
		return ""
	}
	lines := strings.Split(ansi.Strip(m.View()), "\n")
	for _, line := range lines[r.y:min(r.y+r.h, len(lines))] {
		if strings.Contains(line, name) {
			return line
		}
	}
	return ""
}

// frameCommandWith is the frame's command that holds part, "" for none.
func frameCommandWith(d *driver, part string) string {
	for _, c := range d.m.textFrame.Commands {
		if strings.Contains(c, part) {
			return c
		}
	}
	return ""
}

// With two charts selected the base is the upper one and stays while the
// cursor moves (UI rule B5, decision 0064); `[` and `]` choose the pair tab and
// never the base; only a reorder changes it.
func TestTheBaseIsTheUpperChartAndStays(t *testing.T) {
	d, _ := removeScreen(t, annaSelected, bobSelected)
	d.key("up") // Bob
	if !d.m.textFrame.cast.comparing || baseOf(d) != "Anna" {
		t.Fatalf("on Bob: comparing %v, base %q", d.m.textFrame.cast.comparing, baseOf(d))
	}
	for i, k := range []string{"]", "]", "[", "up", "]", "down", "[", "]"} {
		d.key(k)
		if baseOf(d) != "Anna" || !bright(d) {
			t.Fatalf("key %d %q: the base is %q, want Anna", i, k, baseOf(d))
		}
		if frameCommandWith(d, " -r0 ") != "" && !strings.Contains(d.m.textFrame.cross.Report, "Chart #2 comparison for Anna") {
			t.Fatalf("key %d %q: the pair is not read in Anna:\n%s", i, k, d.m.textFrame.cross.Report)
		}
	}
	// On Bob's row the keys walked own, pair, own, pair: the pair is on.
	d.key("down")
	if got := bodiesTitleOnScreen(d); got != "Positions" {
		t.Fatalf("on Now, outside the comparison, Bodies is titled %q", got)
	}
	d.key("up")
	if got := bodiesTitleOnScreen(d); got != "② in ①" || d.m.textFrame.cross.Report == "" {
		t.Fatalf("back on Bob with the pair chosen: title %q, cross list %v", got, d.m.textFrame.cross.Report != "")
	}
	d.key("]")
	if got := bodiesTitleOnScreen(d); got != "Positions" || d.m.textFrame.cross.Report != "" || baseOf(d) != "Anna" {
		t.Fatalf("after `]` on Bob: title %q, a cross list %v, base %q", got, d.m.textFrame.cross.Report != "", baseOf(d))
	}
	// A reorder is what changes the base: Bob moved above Anna is ①.
	d.key("K")
	if baseOf(d) != "Bob" || !d.m.sit.Scene().OnBaseRow() {
		t.Errorf("after K the base is %q, want Bob", baseOf(d))
	}
}

// On ①'s own row Bodies lists ①'s own bodies under its own title, whichever
// pair `]` picks; the pick is a pair with ① (old onBaseRow).
func TestBodiesOnTheBaseRowKeepTheirTitle(t *testing.T) {
	d, _ := removeScreen(t, annaSelected, bobSelected)
	d.key("up").key("up") // Anna, ①
	d.key("]")
	if p := d.m.sit.Scene().Pair; p == nil || p.Right.Chart.Name != "Bob" {
		t.Fatalf("`]` on ①'s row picked %+v, want Bob in Anna", p)
	}
	if got := bodiesTitleOnScreen(d); got != "Positions" {
		t.Errorf("Bodies on ①'s row is titled %q, want Positions", got)
	}
	if d.m.textFrame.natalPositions != nil {
		t.Error("Bodies on ①'s row carries the base's houses beside its own")
	}
	if frameCommandWith(d, " -r0 ") == "" && d.m.textFrame.cross.Report == "" {
		t.Error("the pair picked on ①'s row was not cast")
	}
}

// The first row of a pair's cross list names the cursor chart's body in the
// TransitObject and the base's in the NatalObject.
var firstLeft = regexp.MustCompile(`^\s*\d+:\s+(.+?)\s+[(\[][A-Z][a-z]{2}[)\]]\s+\S+\s+with\s+[(\[][A-Z][a-z]{2}[)\]]\s+(.+?)\s*-\s+orb:`)

// A comparison of two open charts asks Astrolog's -r0 list with the cursor's
// chart first and its rows turned back; Bodies lists the cursor's chart.
func TestTwoOpenChartsAskSynastryCursorFirst(t *testing.T) {
	d, _ := removeScreen(t, annaSelected, bobSelected)
	d.key("up").key("]") // Bob, his pair with Anna
	f := d.m.textFrame
	if frameCommandWith(d, " -r0 ") == "" || frameCommandWith(d, " -rt ") != "" || !f.crossSynastry {
		t.Fatalf("the pair of two charts was not asked as -r0: %q", f.Commands)
	}
	if !strings.HasPrefix(f.cross.Report, "Astrolog 8.00 chart for Bob") || !strings.Contains(f.cross.Report, "Chart #2 comparison for Anna") {
		t.Fatalf("the cursor's chart is not chart 1:\n%s", f.cross.Report)
	}
	// Every row: Astrolog prints Bob's body left and Anna's right; the row
	// holds Bob's as the cursor chart's (TransitObject).
	var rows [][]string
	for _, ln := range strings.Split(f.cross.Report, "\n") {
		if row := firstLeft.FindStringSubmatch(ln); row != nil {
			rows = append(rows, row)
		}
	}
	if len(rows) == 0 || len(rows) != len(f.cross.Aspects) {
		t.Fatalf("%d rows in the pair's list, %d aspects:\n%s", len(rows), len(f.cross.Aspects), f.cross.Report)
	}
	turned := false
	for i, row := range rows {
		a := f.cross.Aspects[i]
		if !strings.EqualFold(row[1], a.TransitObject.Cut(7)) || !strings.EqualFold(row[2], a.NatalObject.Cut(10)) {
			t.Errorf("row %d %q / %q was not turned back: transit %q, natal %q", i+1, row[1], row[2], a.TransitObject.Name, a.NatalObject.Name)
		}
		turned = turned || a.TransitObject != a.NatalObject
	}
	if !turned {
		t.Fatal("every row pairs a body with itself: the test cannot see the roles")
	}
	// Both charts were cast on Bob's own tab: the pair casts its list alone.
	for _, c := range f.Commands {
		if !strings.Contains(c, " -r0 ") {
			t.Errorf("a chart already cast was cast again: %q", c)
		}
	}
	if !slices.Equal(f.Positions, bobAlone(t, d).Positions) {
		t.Error("Bodies does not list Bob's own chart")
	}
}

func bobAlone(t *testing.T, d *driver) question.Result {
	t.Helper()
	r, err := question.FirstCallNatalPositions(context.Background(), nil, anchorOf(d.slots().All()[chartAt(d, "Bob")]), d.m.sit.Lens())
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// A comparison of an open chart and Now asks Astrolog's -rt list, the chart as
// chart 1 and Now moving; Bodies lists Now (recording 04).
func TestAChartAndNowAskTransits(t *testing.T) {
	d := selectAnnaThenNow(t)
	f := d.m.textFrame
	if frameCommandWith(d, " -rt ") == "" || frameCommandWith(d, " -r0 ") != "" || f.crossSynastry {
		t.Fatalf("the pair of Anna and Now was not asked as -rt: %q", f.Commands)
	}
	if !strings.HasPrefix(f.cross.Report, "Astrolog 8.00 chart for Anna") || len(f.cross.Aspects) == 0 {
		t.Fatalf("the chart is not chart 1, or no rows:\n%s", f.cross.Report)
	}
	if got := bodiesTitleOnScreen(d); got != "② in ①" {
		t.Errorf("Bodies is titled %q, want ② in ①", got)
	}
	now, err := question.FirstCallTransits(context.Background(), nil, d.m.sit.Moment(), d.m.sit.Place(), d.m.sit.Lens())
	if err != nil {
		t.Fatal(err)
	}
	if f.Positions[0] != now.Positions[0] || f.natalPositions == nil {
		t.Error("Bodies does not list Now read in Anna's houses")
	}
}

// Moving the cursor back onto a chart already cast in this comparison casts
// nothing (recording 04 at "up", 0 calls): back on Anna and back on Now the
// frames come from memory, Now's with the pair's cross list it was cast with.
func TestBackOnAChartAlreadyCastAsksNothing(t *testing.T) {
	d := selectAnnaThenNow(t)
	w := textWant(d)
	before := astrologAsked()
	d.key("up")
	if textWant(d) == w || !bright(d) || !d.m.textFrame.cast.comparing {
		t.Fatal("up onto Anna was not asked, or did not land")
	}
	if n := astrologAsked() - before; n != 0 {
		t.Errorf("back on Anna %d calls were made", n)
	}
	before = astrologAsked()
	d.key("down")
	if n := astrologAsked() - before; n != 0 {
		t.Errorf("back on Now %d calls were made", n)
	}
	if frameCommandWith(d, " -rt ") == "" {
		t.Error("back on Now the frame has no pair's list")
	}
}

// A restored session with two selected charts opens with the comparison, on
// the chart's own tab: its first frame is the comparison, and Bodies draws one
// column per chart.
func TestARestoredSessionOpensOnTheComparison(t *testing.T) {
	d := compareStart(t, true, annaSelected)
	for {
		if d.m.eng.Pending() == 0 {
			t.Fatal("the first frame was never asked")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		msg, ok := d.m.eng.Next(ctx)
		cancel()
		if !ok {
			t.Fatal("an answer owed never came")
		}
		d.send(msg)
		if _, text := unacted(msg).(textMsg); text {
			break // the first frame the screen got
		}
	}
	f := d.m.textFrame
	if f == nil || !f.cast.comparing || len(f.columns) != 2 || !bright(d) {
		t.Fatalf("the first frame is not the comparison: %+v", f)
	}
	if d.m.sit.Scene().Pair != nil || f.cross.Report != "" {
		t.Error("the restored comparison opened on a pair, not the chart's own tab")
	}
	if d.m.st.Start() != state.Ready {
		t.Fatal("Now's chart did not land")
	}
	line := bodiesRow(d.m, "☉ Sun")
	if strings.Count(line, "°") != 2 {
		t.Errorf("Bodies does not draw two columns: %q", line)
	}
	d.settle()
	if f := d.m.textFrame; !f.cast.comparing || !bright(d) {
		t.Error("once the restored charts are read the comparison is gone")
	}
}

// Each column is that chart alone: the same positions its own cast gives
// (old columns_test.go TestBodiesColumnEqualsThatChartAlone).
func TestBodiesColumnEqualsThatChartAlone(t *testing.T) {
	d := compareScreen(t, true, annaSelected, bobSelected)
	cols := d.m.textFrame.columns
	if len(cols) != 3 {
		t.Fatalf("%d columns, want 3", len(cols))
	}
	now, err := question.FirstCallTransits(context.Background(), nil, d.m.sit.Moment(), d.m.sit.Place(), d.m.sit.Lens())
	if err != nil {
		t.Fatal(err)
	}
	alone := []question.Result{bobAlone(t, d), now}
	anna, err := question.FirstCallNatalPositions(context.Background(), nil, anchorOf(d.slots().All()[chartAt(d, "Anna")]), d.m.sit.Lens())
	if err != nil {
		t.Fatal(err)
	}
	alone = append([]question.Result{anna}, alone...)
	for i, c := range cols {
		if c.Err != nil || !slices.Equal(c.Positions, alone[i].Positions) || c.Cusps != alone[i].Cusps {
			t.Errorf("column %d (%s) is not that chart alone", i, c.Label)
		}
	}
	if got := []string{cols[0].Label, cols[1].Label, cols[2].Label}; got[0] != "① Anna" || got[1] != "② Bob" || got[2] != "③ now" {
		t.Errorf("columns %q", got)
	}
}

// Now moved casts only Now again; a frame whose chart fails leaves only its
// column blank and is said (old columns_test.go
// TestColumnsRecomputeOnlyWhatMoved, TestOneFailedChartLeavesItsColumnBlank).
func TestColumnsCastOnlyWhatMoved(t *testing.T) {
	d := compareScreen(t, true, annaSelected)
	sc := d.m.sit.Scene()
	frame, focus, plan := d.m.overlayInputs(sc, d.m.sit.Moment())
	plan.cache = d.m.results
	later := d.m.sit.Moment().Add(time.Hour)
	plan.shown = d.m.shownColumns(sc, later)
	f := &resultFetcher{cache: plan.cache}
	fr, err := overlayFrame(f, context.Background(), frame, focus, later, d.m.sit.Place(), false, d.m.sit.Lens(), plan)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range fr.Commands {
		if !strings.Contains(c, "-qj") {
			t.Errorf("a chart that did not move was cast again: %q", c)
		}
	}
	if len(fr.Commands) == 0 || len(f.fresh) != 1 || !f.fresh[0].key.floating {
		t.Fatalf("Now moved was not cast: %d commands, %d fresh", len(fr.Commands), len(f.fresh))
	}

	bad := plan.shown
	broken := bad[0]
	broken.key.place.TZ, broken.key.record = "Nowhere/Zone", ""
	bad = columnsFor{broken, bad[1]}
	cols, _, _ := (&resultFetcher{cache: d.m.results}).columns(context.Background(), bad, d.m.sit.Place(), d.m.sit.Lens())
	if cols[0].Err == nil || cols[0].Positions != nil || cols[1].Err != nil || len(cols[1].Positions) == 0 {
		t.Fatalf("a failed chart did not leave only its own column blank: %+v", cols)
	}
	if m := d.m.landColumns(chartFrame{columns: cols, columnsFor: bad}); said(m, "① Anna was not cast, ") != 1 {
		t.Errorf("the failed column is not said once: %q", m.Reports())
	}
}

// While the next frame is on its way Bodies draws the frame it has as it was
// cast, dimmed: its own columns at its own width, never the new scene's (old
// columns_test.go TestBodiesNeverShowsAnotherScenesColumns, shown.go).
func TestBodiesNeverShowsAnotherScenesColumns(t *testing.T) {
	d := selectAnnaThenNow(t)
	d.m.mem = textMemory{} // Now alone was cast at the start: its frame must be on its way
	d.send(keyMsg(" "))    // Now deselected: the scene is Now alone
	if state.LookOf(d.m.st, surfaceText) != state.LookDimmed || len(d.m.sit.Scene().Shown) != 1 {
		t.Fatal("fixture: the deselect did not wait for its frame")
	}
	if d.m.shownCount() != 2 {
		t.Errorf("Bodies is %d charts wide while the comparison waits, want 2", d.m.shownCount())
	}
	if line := bodiesRow(d.m, "☉ Sun"); strings.Count(line, "°") != 2 {
		t.Errorf("the waiting frame is not drawn with its own two columns: %q", line)
	}
	d.settle()
	if d.m.shownCount() != 1 || strings.Count(bodiesRow(d.m, "☉ Sun"), "°") != 1 {
		t.Error("the frame of Now alone did not replace the comparison")
	}
}

// pairRegistry is the objects the pair tests name, as Astrolog numbers them.
var pairRegistry = aspect.Registry{{Object: sun}, {Object: moon}, {Object: mars}, {Object: aspect.Object{Number: 11, Name: "Chiron"}}}

// A chart with no mark shows every body of the lens that has data; a chart
// with marks those of them that have data; a chart whose marks have no data
// shows no body, which is not "nothing marked" (old pair_bodies_test.go
// TestPairSetsThreeCases).
func TestPairSetsThreeCases(t *testing.T) {
	visible := []int{1, 2, 5, 11}
	chiron := []string{"Chiron"}
	for name, tc := range map[string]struct {
		ask          pairAsk
		gone1, gone2 []string
		want1, want2 []int
		narrowed     bool
	}{
		"no mark, every body has data":    {pairAsk{visible, nil, nil}, nil, nil, nil, nil, false},
		"no mark, one chart lacks Chiron": {pairAsk{visible, nil, nil}, chiron, nil, []int{1, 2, 5}, []int{1, 2, 5, 11}, true},
		"marks with data":                 {pairAsk{visible, []int{1, 11}, []int{2}}, nil, nil, []int{1, 11}, []int{2}, true},
		"marks without data":              {pairAsk{visible, []int{11}, []int{1, 11}}, chiron, nil, []int{}, []int{1, 11}, true},
		"a mark outside the lens":         {pairAsk{visible, []int{1, 99}, nil}, nil, nil, []int{1}, []int{1, 2, 5, 11}, true},
	} {
		t.Run(name, func(t *testing.T) {
			b := tc.ask.resolve(pairRegistry, tc.gone1, tc.gone2)
			if b.set != tc.narrowed {
				t.Fatalf("narrowed %v, want %v (%+v)", b.set, tc.narrowed, b)
			}
			if tc.narrowed && (!slices.Equal(b.first, tc.want1) || !slices.Equal(b.second, tc.want2)) {
				t.Errorf("sets %v and %v, want %v and %v", b.first, b.second, tc.want1, tc.want2)
			}
		})
	}
	empty := pairAsk{visible, []int{11}, nil}.resolve(pairRegistry, chiron, nil)
	none := pairAsk{visible, nil, nil}.resolve(pairRegistry, nil, nil)
	if empty.key() == none.key() {
		t.Errorf("marks with no data have the key of nothing marked: %q", empty.key())
	}
}

// Each chart of the pair shows its own marks, learns from its own cast which
// bodies it has no data for, and the cross list is cast under both sets; the
// text row's question holds them (old pair_bodies_test.go
// TestPairBodiesAreEachChartsOwnSelection, TestPairLearnsNoDataFromEachChartsOwnLookup,
// TestTextKeyHoldsTheOtherChartsSelection).
func TestThePairShowsEachChartsOwnMarks(t *testing.T) {
	d, _ := removeScreen(t, openChart{file: "anna.as", text: annaPool, selected: true, bodies: []string{"Sun", "Moon"}},
		openChart{file: "bob.as", text: bobPool, selected: true, bodies: []string{"Mars"}})
	d.key("up").key("]") // Bob in Anna
	sc := d.m.sit.Scene()
	b := d.m.pairBodiesOf(sc)
	if !b.set || !slices.Equal(b.first, []int{sun.Number, moon.Number}) || !slices.Equal(b.second, []int{mars.Number}) {
		t.Fatalf("pair value %+v, want Anna {Sun, Moon} and Bob {Mars}", b)
	}
	if d.m.textAsk.pairSets != b.key() {
		t.Errorf("the text row was asked for %q, the pair's sets are %q", d.m.textAsk.pairSets, b.key())
	}
	for _, r := range d.m.textFrame.cross.Aspects {
		if (r.NatalObject != objSun() && r.NatalObject != objMoon()) || r.TransitObject != objMars() {
			t.Errorf("a row outside the sets: %s %s", r.NatalObject.Name, r.TransitObject.Name)
		}
	}
	// Anna's own cast says it has no data for the Moon: her set loses it, and
	// so does the question.
	before := d.m.textAsk.pairSets
	for i, e := range d.m.results {
		if !e.key.floating && e.key.label.Name == "Anna" {
			d.m.results = slices.Clone(d.m.results)
			d.m.results[i].res.Unavailable = []string{"Moon"}
		}
	}
	after := d.m.pairBodiesOf(d.m.sit.Scene())
	if !slices.Equal(after.first, []int{sun.Number}) || after.key() == before {
		t.Errorf("after Anna lost the Moon the sets are %+v", after)
	}
	if q, _, _ := d.m.textWanted(); q.pairSets == before {
		t.Error("the text row's question does not follow Anna's set")
	}
}

// A pair with a mark whose sets cannot be made is not cast: the cross list is
// not asked and the frame fails (old TestPairRowsWaitWhenTheSetsCannotBeMade).
func TestThePairWaitsWhenItsSetsCannotBeMade(t *testing.T) {
	d, _ := removeScreen(t, annaSelected, bobSelected)
	d.key("up").key("]")
	sc := d.m.sit.Scene()
	frame, focus, plan := d.m.overlayInputs(sc, d.m.sit.Moment())
	plan.pair = &pairAsk{second: []int{sun.Number}} // no visible bodies known, Anna has no mark
	fr, err := overlayFrame(&resultFetcher{cache: d.m.results}, context.Background(), frame, focus, d.m.sit.Moment(), d.m.sit.Place(), true, d.m.sit.Lens(), plan)
	if err != errPairBodiesUnknown || fr.cross.Report != "" {
		t.Errorf("the frame is %v with a list %v, want the pair's bodies unknown", err, fr.cross.Report != "")
	}
}

// Any member's selection is in the text row's question, not only the
// cursor's (old scene_surfaces_test.go TestTextKeyCoversTheShownSet).
func TestTheQuestionCoversTheShownSet(t *testing.T) {
	d, _ := removeScreen(t, annaSelected, bobSelected, cleoSelected)
	d.cursorOn("Bob")
	w := textWant(d)
	m, _ := d.m.apply(door.ActOf(func(t *door.Act) { t.Sitting(sitting.SelectionToggled{Index: chartAt(d, "Cleo")}) }))
	if m.st.Surfaces()[surfaceText].Content.Want == w || !m.textAsk.comparing || strings.Count(m.textAsk.set, ";") != 1 {
		t.Errorf("deselecting Cleo with the cursor on Bob asked nothing new: set %q", m.textAsk.set)
	}
}

// Details on Bodies follows the pair: the caption names it and the report is
// the pair's, kept to the rows of the cursor chart's body (old
// selected_pairs_test.go TestDetailsFollowsThePair).
func TestDetailsFollowsThePair(t *testing.T) {
	d, _ := removeScreen(t, annaSelected, bobSelected)
	d.m.width, d.m.height = 220, 50
	d.key("up").key("]").key("3") // Bob in Anna, Bodies
	if !d.m.detailsShown() {
		t.Fatal("fixture: Details is not on screen")
	}
	d.settle()
	if got := d.m.detailsCaption(); got != "Sun ② in ①" {
		t.Errorf("the caption is %q, want \"Sun ② in ①\"", got)
	}
	q := d.m.reportAsked
	if !q.cross || !q.synastry || d.m.st.Surfaces()[surfaceReport].Content.Kind != state.Landed {
		t.Fatalf("the report is not the pair's: %+v", q)
	}
	a, _ := d.m.answered[surfaceReport].value.(reportAnswer)
	if i, j := strings.Index(a.body.Text, "for Bob"), strings.Index(a.body.Text, "comparison for Anna"); i < 0 || j < i {
		t.Errorf("the pair's report does not name the cursor's chart first:\n%s", a.body.Text)
	}
	for _, ln := range strings.Split(a.body.Text, "\n") {
		if m := firstLeft.FindStringSubmatch(ln); m != nil && m[1] != "Sun" {
			t.Errorf("a row whose cursor-side body is not the Sun: %q", ln)
		}
	}
	d.key("]") // the chart's own tab
	if q := d.m.reportAsked; q.cross || d.m.detailsCaption() != "Sun" {
		t.Errorf("on the own tab the report is still the pair's: %+v", q)
	}
}

// The left column grows by twelve for every further chart shown (old
// bodies_columns_test.go TestLeftColumnGrowsByTwelve).
func TestLeftColumnGrowsByTwelve(t *testing.T) {
	d := compareScreen(t, true, annaSelected, bobSelected)
	d.send(tea.WindowSizeMsg{Width: 260, Height: 50})
	if got := d.m.layout().rects[PanelBodies].w; got != leftColumnWidth(3) || got != leftBaseWidth+2*leftColumnStep {
		t.Errorf("three charts shown: the left column is %d wide, want %d", got, leftBaseWidth+2*leftColumnStep)
	}
	d.key(" ").settle() // Now deselected: Now alone
	if got := d.m.layout().rects[PanelBodies].w; got != leftBaseWidth {
		t.Errorf("one chart shown: the left column is %d wide, want %d", got, leftBaseWidth)
	}
}

// shownWindow is the Bodies window as drawn: the first column and the hidden
// count to the right, read from the Sun row's hints.
func shownWindow(t *testing.T, d *driver) (lo, hiddenR int) {
	t.Helper()
	l := bodiesRow(d.m, "Sun")
	if l == "" {
		t.Fatalf("no Sun row:\n%s", ansi.Strip(d.m.View()))
	}
	if i := strings.Index(l, "‹"); i >= 0 {
		fmt.Sscanf(l[i+len("‹"):], "%d", &lo)
	}
	if i := strings.Index(l, "›"); i >= 0 {
		j := i
		for j > 0 && l[j-1] >= '0' && l[j-1] <= '9' {
			j--
		}
		fmt.Sscanf(l[j:i], "%d", &hiddenR)
	}
	return lo, hiddenR
}

// sixCharts is five charts and Now, every one selected, at 80 by 24 with
// colours off, the cursor on ①.
func sixCharts(t *testing.T) *driver {
	t.Helper()
	d := compareScreen(t, true, annaSelected, bobSelected, cleoSelected,
		openChart{file: "bruno.as", text: brunoPool, selected: true}, openChart{file: "berlin.as", text: annaMoved, selected: true})
	d.m.opt.Config = Config{Color: ColorNever}
	d.send(tea.WindowSizeMsg{Width: 80, Height: 24})
	for d.m.sit.Cursor() > 0 {
		d.key("up")
	}
	return d
}

// Six charts at 80 by 24: the window of columns holds while the cursor moves
// inside it, moves one column past its edge, and is held from there on the way
// back (old bodies_columns_test.go TestBodiesColumnsHoldUntilTheEdge).
func TestBodiesColumnsHoldUntilTheEdge(t *testing.T) {
	d := sixCharts(t)
	lo0, hr0 := shownWindow(t, d)
	if lo0 != 0 || hr0 == 0 {
		t.Fatalf("fixture: at chart 1 the window starts at %d with %d hidden right, want 0 and some", lo0, hr0)
	}
	shown := 6 - hr0
	for f := 1; f < shown; f++ {
		d.key("down")
		if lo, _ := shownWindow(t, d); lo != 0 {
			t.Fatalf("focus %d (inside the window): first column %d, want 0", f, lo)
		}
	}
	d.key("down")
	lo, hr := shownWindow(t, d)
	if lo != 1 || hr != hr0-1 {
		t.Fatalf("one step past the right edge: first column %d, %d hidden right, want 1 and %d", lo, hr, hr0-1)
	}
	for f := shown - 1; f >= 1; f-- {
		d.key("up")
		if lo, _ := shownWindow(t, d); lo != 1 {
			t.Fatalf("walking back to focus %d: first column %d, want it held at 1", f, lo)
		}
	}
	d.key("up")
	if lo, _ := shownWindow(t, d); lo != 0 {
		t.Fatalf("past the left edge: first column %d, want 0", lo)
	}
}

// The window keeps the cursor's column through a resize and back (old
// bodies_columns_test.go TestBodiesColumnStartSurvivesResize).
func TestBodiesColumnStartSurvivesResize(t *testing.T) {
	d := sixCharts(t)
	for range 5 {
		d.key("down")
	}
	d.send(tea.WindowSizeMsg{Width: 132, Height: 40})
	d.send(tea.WindowSizeMsg{Width: 80, Height: 24})
	lo, hr := shownWindow(t, d)
	shown := 6 - hr - lo
	if focus := d.m.sit.Scene().Focus; focus < lo || focus >= lo+shown || hr+lo == 0 {
		t.Fatalf("after 132 and back to 80: focus %d outside the columns shown, %d..%d", focus, lo, lo+shown)
	}
}

// `/` in Details finds the list a comparison's report holds: an Aspects pair
// tab and Bodies on a chosen pair declare the comparison grammar, the Aspects
// panel's own tab and Bodies with no pair the chart's own (old
// details_filter.go:23-40).
func TestTheComparisonsReportsDeclareTheirGrammar(t *testing.T) {
	d := compareScreen(t, false, annaSelected, bobSelected)
	d.cursorOn("Bob")
	for _, step := range []struct {
		key  string
		want question.ReportGrammar
		what string
	}{
		{"3", question.GrammarAspects, "Bodies, no pair chosen"},
		{"4", question.GrammarAspects, "the Aspects panel's own tab"},
		{"]", question.GrammarCrossAspects, "an Aspects pair tab"},
		{"3", question.GrammarCrossAspects, "Bodies on the chosen pair"},
	} {
		d.key(step.key)
		if g := d.m.detailsGrammar(); g != step.want {
			t.Errorf("%s (after %q): grammar %v, want %v", step.what, step.key, g, step.want)
		}
	}
}
