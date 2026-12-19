package astrolog

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// A host astrolog.as with `-0~` locks Astrolog's expressions off, and no
// switch on the command line turns them on again. A guarded event filter
// (`-~d`) then rejects every event, and an aspect hook (`-~A`) is not run.
// Each test below first shows that silent result on a plain run (its
// control), then requires the call Sextile makes to refuse with
// ErrExpressionsOff instead.

// lockedOffHost is the line that locks expressions off; switchedOffHost
// turns them off in a way `_~0` undoes.
const (
	lockedOffHost   = "-0~"
	switchedOffHost = "=~0"
)

// testMoon is the Moon in Astrolog 8.00's object list.
const testMoon = 2

// moonFilterSearch is a plain month search under the Moon filter, outside
// Sextile's band, and the number of events it prints.
func moonFilterSearch(t *testing.T, dir string) int {
	t.Helper()
	argv := append(append([]string(nil), probeMonth...), moonEventFilter(testMoon)...)
	return len(probeEventLine.FindAllString(plainAstrologOutput(t, dir, argv...), -1))
}

// lockedMoonControl shows that under the locked host the Moon filter rejects
// every event of a month in which the stock host finds some.
func lockedMoonControl(t *testing.T) string {
	t.Helper()
	stock, locked := linkedDataDir(t, ""), linkedDataDir(t, lockedOffHost)
	if n := moonFilterSearch(t, stock); n == 0 {
		t.Fatal("the stock host finds no Moon event in the month: the control cannot see the filter")
	}
	if n := moonFilterSearch(t, locked); n != 0 {
		t.Fatalf("the locked host still finds %d Moon events: the control cannot see the lock", n)
	}
	return locked
}

// A host's own object restriction never reaches a call: under a host
// `-RO 11`, which leaves only events with Chiron, the month's void search
// gives the stock host's answer (the call head's objectBand).
func TestAHostObjectRestrictionNeverReachesACall(t *testing.T) {
	needAstrolog(t)
	req := VoidRequest{Clock: testClock, Year: 2026, Month: time.October, Registry: testRegistry(t), AspectRegistry: testAspects(t)}
	useDataDir(t, linkedDataDir(t, ""))
	want, err := RunVoidSearch(context.Background(), req, nil)
	if err != nil || len(want.Rows) == 0 {
		t.Fatalf("the stock host's void month: %v, %d rows", err, len(want.Rows))
	}
	const restricted = "-RO 11"
	useDataDir(t, linkedDataDir(t, restricted))
	got, err := RunVoidSearch(context.Background(), req, nil)
	if err != nil {
		t.Fatalf("the void month under a host %q: %v", restricted, err)
	}
	want.Command, got.Command = "", ""
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the void month under a host %q: %d rows, want the stock host's %d", restricted, len(got.Rows), len(want.Rows))
	}
	if h := CallHead(); !slices.Equal(h[len(h)-2:], []string{"-RO", "-1"}) {
		t.Errorf("the call head ends %q, want the object reset -RO -1", h[len(h)-2:])
	}
}

func TestALockedOffHostRefusesTheVoidSearch(t *testing.T) {
	needAstrolog(t)
	useDataDir(t, lockedMoonControl(t))
	res, err := RunVoidSearch(context.Background(), VoidRequest{Clock: testClock, Year: 2026, Month: time.October, Registry: testRegistry(t), AspectRegistry: testAspects(t)}, nil)
	if !errors.Is(err, ErrExpressionsOff) {
		t.Errorf("the void search under a locked host: err %v, %d rows; want ErrExpressionsOff", err, len(res.Rows))
	}
}

func TestALockedOffHostRefusesTheMoonList(t *testing.T) {
	needAstrolog(t)
	useDataDir(t, lockedMoonControl(t))
	rows, _, err := computeTimeline(context.Background(),
		TimelineRequest{Clock: testClock, Year: 2026, Month: time.October, Zone: tlAmsterdam(t), Registry: testRegistry(t), AspectRegistry: testAspects(t), Moon: true},
		[]TimelineSource{TimelineSky}, nil)
	if !errors.Is(err, ErrExpressionsOff) {
		t.Errorf("the Moon list under a locked host: err %v, %d rows; want ErrExpressionsOff", err, len(rows))
	}
}

// Details' pair reports under a locked host are refused as the rows are:
// the whole list and one body's report (the cursor chart's Sun, -RO 1).
func TestALockedOffHostRefusesThePairsReports(t *testing.T) {
	needAstrolog(t)
	sets := PairSets{First: []int{1, 2, 3}, Second: []int{4, 5}}
	spec := pairSpec(t, recipe.Synastry, pairChartA, pairChartB, sets)
	spec.Pair = &sets
	for _, p := range []recipe.RawReport{recipe.AspectsRawReport(), recipe.BodyRawReport(aspect.Object{Number: 1, Name: "Sun"})} {
		useDataDir(t, linkedDataDir(t, ""))
		if _, _, err := computeRawText(context.Background(), spec, p); err != nil {
			t.Fatalf("%s under the stock host: %v", p.Label(), err)
		}
		useDataDir(t, linkedDataDir(t, lockedOffHost))
		if text, _, err := computeRawText(context.Background(), spec, p); !errors.Is(err, ErrExpressionsOff) {
			t.Errorf("%s under a locked host: %v, want ErrExpressionsOff; text:\n%.600s", p.Label(), err, text)
		}
	}
}

// A body's report lists only that body's rows: its own -RO comes after the
// head's -RO -1, which would otherwise undo it.
func TestABodysReportListsOnlyItsRows(t *testing.T) {
	sets := PairSets{First: pairBodiesOne, Second: pairBodiesTwo}
	spec := pairSpec(t, recipe.Synastry, pairChartA, pairChartB, sets)
	spec.Pair = &sets
	useDataDir(t, linkedDataDir(t, ""))
	read := func(p recipe.RawReport) []aspect.CrossAspect {
		t.Helper()
		text, _, err := computeRawText(context.Background(), spec, p)
		if err != nil {
			t.Fatalf("%s on the stock host: %v", p.Label(), err)
		}
		rows, err := parseCrossAspects(text, spec.Registry, spec.AspectRegistry)
		if err != nil {
			t.Fatalf("%s: %v", p.Label(), err)
		}
		return rows
	}
	sun := aspect.Object{Number: pairSun, Name: "Sun"}
	has := func(r aspect.CrossAspect) bool {
		return r.PrimaryObject.Number == pairSun || r.SecondaryObject.Number == pairSun
	}
	other := 0
	for _, r := range read(recipe.AspectsRawReport()) {
		if !has(r) {
			other++
		}
	}
	if other == 0 {
		t.Fatal("every row of the pair involves the Sun: the test shows nothing")
	}
	rows := read(recipe.BodyRawReport(sun))
	if len(rows) == 0 {
		t.Fatal("the Sun's report has no row")
	}
	for _, r := range rows {
		if !has(r) {
			t.Errorf("the Sun's report lists %s %s %s", r.PrimaryObject.Name, r.Kind.Abbrev, r.SecondaryObject.Name)
		}
	}
}

// A pair report the reader cannot read is refused, not passed on as text:
// here a printed aspect the aspect registry does not hold.
func TestAnUnreadablePairReportIsRefused(t *testing.T) {
	sets := PairSets{First: pairBodiesOne, Second: pairBodiesTwo}
	spec := pairSpec(t, recipe.Synastry, pairChartA, pairChartB, sets)
	spec.Pair = &sets
	useDataDir(t, linkedDataDir(t, ""))
	text, _, err := computeRawText(context.Background(), spec, recipe.AspectsRawReport())
	m := crossAspectLinePat.FindStringSubmatch(text)
	if err != nil || m == nil {
		t.Fatalf("the stock report: %v; it needs a row whose aspect to drop from the registry:\n%.300s", err, text)
	}
	var rows []aspect.RegistryAspect
	for _, r := range spec.AspectRegistry.Rows() {
		if r.Kind.Abbrev != m[2] {
			rows = append(rows, r)
		}
	}
	spec.AspectRegistry = aspect.NewAspectRegistry(rows)
	if text, _, err := computeRawText(context.Background(), spec, recipe.AspectsRawReport()); err == nil {
		t.Errorf("a report with an aspect the registry does not hold was passed on:\n%.300s", text)
	}
}

// The Moon list's day reader names a lock itself: with the month's void
// search already passed (held from before), a day row without the Moon under
// a locked host is refused as expressions off.
func TestALockedOffHostRefusesTheMoonListsDay(t *testing.T) {
	needAstrolog(t)
	useDataDir(t, lockedMoonControl(t))
	withClock(t, Clock{Hours: Hours12, Dates: MonthFirst})
	req := moonListRequest(t)
	req.Zone = time.UTC
	req.Voids = func(context.Context, VoidRequest) (VoidResult, bool, error) { return VoidResult{}, false, nil }
	search := func(_ context.Context, call BodyCall) (string, string, error) {
		return "Sat 10/ 3/2026  8:15am   Venus <Sco> S/R\n", "astrolog day", nil
	}
	_, _, err := computeTimeline(context.Background(), req, []TimelineSource{TimelineSky}, search)
	if !errors.Is(err, ErrExpressionsOff) {
		t.Errorf("a day's row without the Moon under a locked host: %v, want ErrExpressionsOff", err)
	}
}

func TestALockedOffHostRefusesThePair(t *testing.T) {
	// two sets with no body in common: without the hook, a body of the first
	// chart forms aspects with the same body of the second (Sun with Sun)
	sets := PairSets{First: []int{1, 2, 3}, Second: []int{4, 5}}
	spec := pairSpec(t, recipe.Synastry, pairChartA, pairChartB, sets)
	spec.Pair = &sets
	useDataDir(t, linkedDataDir(t, ""))
	if out, err := ComputeCrossAspects(context.Background(), spec); err != nil || len(out.Aspects) == 0 {
		t.Fatalf("the pair under the stock host: err %v, %d rows; the control needs its rows", err, len(out.Aspects))
	}
	useDataDir(t, linkedDataDir(t, lockedOffHost))
	out, err := ComputeCrossAspects(context.Background(), spec)
	if !errors.Is(err, ErrExpressionsOff) {
		t.Errorf("the pair under a locked host: err %v, %d rows; want ErrExpressionsOff", err, len(out.Aspects))
	}
}

// The probe tells the three states apart, and a host that draws no aspects
// or restricts its own search is still on: the probe draws its own.
func TestTheProbeTellsTheHostsApart(t *testing.T) {
	needAstrolog(t)
	for _, c := range []struct {
		name, line string
		want       exprState
	}{
		{"stock", "", exprOn},
		{"no aspects, no stations", "-A 0\n-YR0 1 1", exprOn},
		{"Moon only", "-RO 2", exprOn},
		{"switched off", switchedOffHost, exprSwitchedOff},
		{"locked", lockedOffHost, exprLocked},
		{"locked and switched off", lockedOffHost + "\n" + switchedOffHost, exprLocked},
		{"locked, every event on Chiron", lockedOffHost + "\n-RO 11", exprLocked},
	} {
		t.Run(c.name, func(t *testing.T) {
			useDataDir(t, linkedDataDir(t, c.line))
			got, err := probeExpressions(context.Background())
			if err != nil || got != c.want {
				t.Errorf("the probe says %v, %v; want %v", got, err, c.want)
			}
		})
	}
}

// A switched-off host refuses the Moon's calls, which send no `_~0`; the
// pair's call turns expressions on itself (TestAHostThatTurnsExpressionsOffDoesNotWidenThePair).
func TestASwitchedOffHostRefusesTheVoidSearch(t *testing.T) {
	needAstrolog(t)
	stock, off := linkedDataDir(t, ""), linkedDataDir(t, switchedOffHost)
	if s, o := moonFilterSearch(t, stock), moonFilterSearch(t, off); o <= s {
		t.Fatalf("the switched-off host finds %d events under the Moon filter to the stock host's %d: the control cannot see the filter skipped", o, s)
	}
	useDataDir(t, off)
	res, err := RunVoidSearch(context.Background(), VoidRequest{Clock: testClock, Year: 2026, Month: time.October, Registry: testRegistry(t), AspectRegistry: testAspects(t)}, nil)
	if !errors.Is(err, ErrExpressionsOff) {
		t.Errorf("the void search under a switched-off host: err %v, %d rows; want ErrExpressionsOff", err, len(res.Rows))
	}
}

// The sky without the Moon list needs the void search only for its marks: a
// locked host leaves it its rows.
func TestALockedOffHostKeepsTheSky(t *testing.T) {
	needAstrolog(t)
	useDataDir(t, lockedMoonControl(t))
	rows, _, err := computeTimeline(context.Background(),
		TimelineRequest{Clock: testClock, Year: 2026, Month: time.October, Zone: tlAmsterdam(t), Registry: testRegistry(t), AspectRegistry: testAspects(t)},
		[]TimelineSource{TimelineSky}, nil)
	if err != nil || len(rows) == 0 {
		t.Errorf("the sky under a locked host: err %v, %d rows; want its rows", err, len(rows))
	}
}

// On a stock host, whose hooks work, a pair answer with a row outside its
// sets is still refused: the reader never passes on an answer the hook
// should have shaped, whatever the probe says. Rows inside the sets pass.
func TestAPairRowOutsideItsSetsIsRefused(t *testing.T) {
	needAstrolog(t)
	reg := testRegistry(t)
	obj := func(name string) aspect.Object {
		o, ok := reg.ByName(name)
		if !ok {
			t.Fatalf("no %s in the registry", name)
		}
		return o
	}
	spec := recipe.ChartSpec{Pair: &PairSets{First: []int{obj("Sun").Number, obj("Moon").Number}, Second: []int{obj("Mars").Number}}}
	inside := aspect.CrossAspect{PrimaryObject: obj("Moon"), SecondaryObject: obj("Mars")}
	if err := pairRowsInSets(context.Background(), spec, printedRows(1), []aspect.CrossAspect{inside}); err != nil {
		t.Fatalf("a row inside the sets: %v", err)
	}
	if err := pairRowsInSets(context.Background(), spec, printedRows(2), []aspect.CrossAspect{inside}); err == nil || errors.Is(err, ErrExpressionsOff) {
		t.Errorf("a printed row the reader did not read: %v, want refused, not as expressions off", err)
	}
	for _, row := range []aspect.CrossAspect{
		{PrimaryObject: obj("Venus"), SecondaryObject: obj("Mars")},
		{PrimaryObject: obj("Sun"), SecondaryObject: obj("Moon")},
		// Earth is number 0 and is a body like the others
		{PrimaryObject: obj("Earth"), SecondaryObject: obj("Mars")},
		{PrimaryObject: obj("Sun"), SecondaryObject: obj("Earth")},
	} {
		err := pairRowsInSets(context.Background(), spec, printedRows(2), []aspect.CrossAspect{inside, row})
		// the stock host's probe answers, so the refusal is the suspicion alone
		want := fmt.Sprintf("astrolog: a pair's row outside its chosen bodies: %s with %s", row.PrimaryObject.Name, row.SecondaryObject.Name)
		if err == nil || err.Error() != want {
			t.Errorf("%s with %s, outside the sets: %v, want %q", row.PrimaryObject.Name, row.SecondaryObject.Name, err, want)
		}
	}
}

// On a stock host a void search answered with no row at all, or with a row
// without the Moon, is refused, and not as expressions off.
func TestAMoonlessVoidAnswerIsRefused(t *testing.T) {
	needAstrolog(t)
	for name, out := range map[string]string{
		"no row":                 "",
		"a row without the Moon": "Thu 10/ 1/2026  8:41     Sun (Lib) Squ (Cap) Pluto\n",
	} {
		search := func(ctx context.Context, c BodyCall) (string, string, error) { return out, "astrolog", nil }
		_, err := RunVoidSearch(context.Background(), VoidRequest{Clock: testClock, Year: 2026, Month: time.October, Registry: testRegistry(t), AspectRegistry: testAspects(t)}, search)
		if !errors.Is(err, errMoonFilter) || errors.Is(err, ErrExpressionsOff) {
			t.Errorf("%s: %v, want the Moon filter's refusal", name, err)
		}
	}
}

// printedRows is a cross list's text with n aspect rows.
func printedRows(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "%3d:     Sun (Cap) Sex with [Sco] Saturn    - orb: a0°54' - power: 10.44\n", i)
	}
	return b.String()
}

// An answer a locked host gives that passes the pair's checks is the answer
// the hook gives, on everything the screen draws from it: its rows, their
// styles and the report with its totals. Where the two differ, the locked
// host's answer is refused.
func TestAPairAnswerThatPassesIsTheFilteredOne(t *testing.T) {
	needAstrolog(t)
	stock, locked := linkedDataDir(t, ""), linkedDataDir(t, lockedOffHost)
	passed := 0
	for _, sets := range []PairSets{
		{First: pairBodiesOne, Second: pairBodiesTwo},
		{First: []int{1, 2, 3}, Second: []int{4, 5}},
		{First: []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, Second: []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}},
		{First: []int{1, 2}, Second: []int{1, 2}},
	} {
		spec := pairSpec(t, recipe.Synastry, pairChartA, pairChartB, sets)
		spec.Pair = &sets
		useDataDir(t, stock)
		want, err := ComputeCrossAspects(context.Background(), spec)
		if err != nil {
			t.Fatalf("%v under the stock host: %v", sets, err)
		}
		useDataDir(t, locked)
		got, err := ComputeCrossAspects(context.Background(), spec)
		if err != nil {
			if !errors.Is(err, ErrExpressionsOff) {
				t.Errorf("%v under a locked host: %v, want passed or ErrExpressionsOff", sets, err)
			}
			continue
		}
		passed++
		want.Commands, got.Commands, want.Command, got.Command = nil, nil, "", ""
		if !reflect.DeepEqual(want, got) {
			t.Errorf("%v: the locked host's answer passed and differs from the filtered one:\n%s\nwant\n%s", sets, got.Report, want.Report)
		}
	}
	if passed == 0 {
		t.Error("no locked answer passed: nothing showed the passing answers are the filtered ones")
	}
}

// A call given its own environment is probed in it: a stock answer kept for
// the process's environment never stands for a locked call's.
func TestACallsOwnEnvironmentIsProbedInIt(t *testing.T) {
	needAstrolog(t)
	useDataDir(t, linkedDataDir(t, ""))
	if _, named := currentWho(); !named {
		t.Fatal("the process's environment cannot be named: nothing here is cached, and the test shows nothing")
	}
	suspicion := errors.New("a suspicion")
	if err := refuseSuspect(context.Background(), needSwitchable, suspicion); err != suspicion {
		t.Fatalf("under the stock host: %v, want the suspicion alone", err)
	}
	locked := withDataDir(context.Background(), linkedDataDir(t, lockedOffHost))
	if err := refuseSuspect(locked, needSwitchable, suspicion); !errors.Is(err, ErrExpressionsOff) {
		t.Errorf("a call with a locked host of its own: %v, want ErrExpressionsOff", err)
	}
}

// A pair's true answer on a stock host is passed on, whatever its rows look
// like: a Krusinski cusp has no speed, which Astrolog prints as `<Lib>`.
func TestAKrusinskiCuspRowIsReadAndPassed(t *testing.T) {
	sets := PairSets{First: []int{1, 23}, Second: []int{23}}
	munich := recipe.MomentAtPlace{JD: SlotJD(time.Date(2026, 3, 20, 14, 46, 0, 0, time.UTC)), Lon: 11.5667, Lat: 48.1333}
	spec := pairSpec(t, recipe.Synastry, munich, munich, sets)
	spec.Houses = recipe.Krusinski
	spec.Pair = &sets
	useDataDir(t, linkedDataDir(t, ""))
	out, err := ComputeCrossAspects(context.Background(), spec)
	if err != nil {
		t.Fatalf("a Krusinski pair on the stock host: %v", err)
	}
	if !strings.Contains(out.Report, "<") || len(out.Aspects) == 0 {
		t.Fatalf("no row without speed to read (%d rows): the test shows nothing\n%s", len(out.Aspects), out.Report)
	}
}

// The printed rows are the aspect rows alone: a chart's place line that
// reads like one is not counted, and a row with a body the registry cannot
// name is refused.
func TestAPairsRowCountIsItsAspectRows(t *testing.T) {
	reg := testRegistry(t)
	sun, _ := reg.ByName("Sun")
	spec := recipe.ChartSpec{Pair: &PairSets{First: []int{sun.Number}, Second: []int{sun.Number}}}
	row := aspect.CrossAspect{PrimaryObject: sun, SecondaryObject: sun}
	text := "  1: Lunch with Ada\n" + printedRows(1)
	if err := pairRowsInSets(context.Background(), spec, text, []aspect.CrossAspect{row}); err != nil {
		t.Errorf("a place line counted as a row: %v", err)
	}
	unnamed := aspect.CrossAspect{PrimaryObject: aspect.Object{}, SecondaryObject: sun}
	if err := pairRowsInSets(context.Background(), spec, printedRows(1), []aspect.CrossAspect{unnamed}); err == nil {
		t.Error("a row with a body the registry cannot name was passed on")
	}
}

// The settings file is edited while the Moon list is searched, the month's void
// search already in: each later day's search under the Moon filter prints
// nothing. The list is refused as expressions off, never shown with days that
// look empty, the month's last day among them.
func TestAHostLockedDuringTheMoonListsSearchesRefusesIt(t *testing.T) {
	needAstrolog(t)
	locked := lockedMoonControl(t)
	req := TimelineRequest{Clock: testClock, Year: 2026, Month: time.October, Zone: time.UTC, Defaults: measuredSets, Registry: testRegistry(t), AspectRegistry: testAspects(t), Moon: true}
	for _, after := range []int{0, 20, 30} {
		useDataDir(t, linkedDataDir(t, ""))
		days := 0
		search := func(ctx context.Context, call BodyCall) (string, string, error) {
			if slices.Contains(call.Argv(), "-d") {
				if days == after {
					useDataDir(t, locked)
				}
				days++
			}
			return RunTimelineSearch(ctx, call)
		}
		rows, _, err := computeTimeline(context.Background(), req, []TimelineSource{TimelineSky}, search)
		if !errors.Is(err, ErrExpressionsOff) {
			t.Errorf("locked after %d days: err %v, %d rows; want ErrExpressionsOff", after, err, len(rows))
		}
	}
}

// A file written among Astrolog's own during the searches, its settings as
// they were, leaves the Moon list whole.
func TestAFileWrittenDuringTheSearchesKeepsTheMoonList(t *testing.T) {
	needAstrolog(t)
	dir := linkedDataDir(t, "")
	useDataDir(t, dir)
	req := TimelineRequest{Clock: testClock, Year: 2026, Month: time.October, Zone: time.UTC, Defaults: measuredSets, Registry: testRegistry(t), AspectRegistry: testAspects(t), Moon: true}
	want, _, err := computeTimeline(context.Background(), req, []TimelineSource{TimelineSky}, nil)
	if err != nil || len(want) == 0 {
		t.Fatalf("the Moon list: %v, %d rows", err, len(want))
	}
	before, n := EngineNow(), 0
	search := func(ctx context.Context, call BodyCall) (string, string, error) {
		n++
		if err := os.WriteFile(filepath.Join(dir, "last-chart.as"), []byte(strings.Repeat("\n", n)), 0o644); err != nil {
			t.Fatal(err)
		}
		return RunTimelineSearch(ctx, call)
	}
	got, _, err := computeTimeline(context.Background(), req, []TimelineSource{TimelineSky}, search)
	if err != nil || len(got) != len(want) {
		t.Errorf("with a file written at every search: %v, %d rows; want %d", err, len(got), len(want))
	}
	if EngineNow() == before {
		t.Error("the write did not change the engine: the test shows nothing")
	}
}

// A settings file that hides sign changes leaves the Moon list its other rows.
func TestAHostWithoutSignChangesKeepsTheMoonList(t *testing.T) {
	needAstrolog(t)
	useDataDir(t, linkedDataDir(t, "-YR0 1 0"))
	req := TimelineRequest{Clock: testClock, Year: 2026, Month: time.October, Zone: time.UTC, Defaults: measuredSets, Registry: testRegistry(t), AspectRegistry: testAspects(t), Moon: true}
	if rows, _, err := computeTimeline(context.Background(), req, []TimelineSource{TimelineSky}, nil); err != nil || len(rows) == 0 {
		t.Errorf("the Moon list under -YR0 1 0: %v, %d rows", err, len(rows))
	}
}

// A void mark is the month's search's alone. A day's search prints one of its
// own, from the bodies chosen, and only when the Moon changes sign that day:
// without the month's it is not shown, and beside the month's it adds none.
// January 2026 with the Sun and the Moon alone marks the new Moon of the 18th,
// which the month's search does not.
func TestAVoidMarkIsTheMonthsAlone(t *testing.T) {
	needAstrolog(t)
	for name, dir := range map[string]string{"a locked host": lockedMoonControl(t), "a stock host": linkedDataDir(t, "")} {
		t.Run(name, func(t *testing.T) {
			useDataDir(t, dir)
			req := TimelineRequest{Clock: testClock, Year: 2026, Month: time.January, Zone: time.UTC, Registry: testRegistry(t), AspectRegistry: testAspects(t)}
			req.Objects = recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{1, testMoon}}
			day := TimelineSegment{Start: time.Date(2026, 1, 18, 0, 0, 0, 0, time.UTC), End: time.Date(2026, 1, 19, 0, 0, 0, 0, time.UTC)}
			call, err := TimelineCall(TimelineSky, day, req)
			if err != nil {
				t.Fatal(err)
			}
			if out, _, err := RunTimelineSearch(context.Background(), call); err != nil || !strings.Contains(out, "(v/c ") {
				t.Fatalf("the day's search marks no void: %v\n%s", err, out)
			}
			rows, _, err := computeTimeline(context.Background(), req, []TimelineSource{TimelineSky}, nil)
			if err != nil {
				t.Fatal(err)
			}
			months := map[string]bool{}
			res, err := RunVoidSearch(context.Background(), VoidRequest{Clock: testClock, Year: 2026, Month: time.January, Registry: req.Registry, AspectRegistry: req.AspectRegistry}, nil)
			if locked := name == "a locked host"; errors.Is(err, ErrExpressionsOff) != locked || !locked && err != nil {
				t.Fatalf("the month's search: %v", err)
			}
			for _, r := range res.Rows {
				if r.Void && r.Phase != PhaseNone {
					months[r.Line] = true
				}
			}
			for _, r := range rows {
				if r.Void != months[r.Line] {
					t.Errorf("%q is marked %v, by the month %v", r.Line, r.Void, months[r.Line])
				}
				delete(months, r.Line)
			}
			if len(months) > 0 {
				t.Errorf("the month's marks %v are not on the rows", months)
			}
			found := false
			for _, r := range rows {
				if r.Phase == PhaseNew {
					found = true
					if r.Void || r.VoidFor != 0 || strings.Contains(r.Line+r.Rest, "v/c") || r.Line != r.Bare {
						t.Errorf("the new Moon has a mark the month does not give it: %+v", r)
					}
				}
			}
			if !found {
				t.Errorf("no new Moon in\n%s", dumpRows(rows))
			}
		})
	}
}
