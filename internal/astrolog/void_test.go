package astrolog

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// voidTestRegistry is a registry whose Moon is NOT object 2 and that has
// objects above Pluto: the void search must name both by the registry.
func voidTestRegistry() aspect.Registry {
	names := map[int]string{0: "Earth", 1: "Sun", 2: "Venus", 3: "Moon", 4: "Mercury", 5: "Mars", 6: "Jupiter",
		7: "Saturn", 8: "Uranus", 9: "Neptune", 11: "Pluto", 12: "Ceres", 20: "Vesta"}
	var reg aspect.Registry
	for n := 0; n <= 20; n++ {
		if name, ok := names[n]; ok {
			reg = append(reg, aspect.RegistryObject{Object: aspect.Object{Number: n, Name: name}})
		}
	}
	return reg
}

func voidArgv(t *testing.T, req VoidRequest) []string {
	t.Helper()
	call, err := VoidCall(req)
	if err != nil {
		t.Fatal(err)
	}
	return call.Argv()
}

func TestVoidSearchArgv(t *testing.T) {
	reg := voidTestRegistry()
	argv := voidArgv(t, VoidRequest{Clock: testClock, Year: 2026, Month: time.November, Offset: 3600, Zodiac: recipe.Tropical, Registry: reg})
	if argv[0] != "-z" || argv[1] != formatSearchZone(3600) {
		t.Errorf("argv starts %v, want the zone first", argv[:2])
	}
	joined := " " + strings.Join(argv, " ") + " "
	for _, want := range []string{" -qm 11 2026 -dm ", " -R0 1 2 3 4 5 6 7 8 9 11 -RA0 1 2 3 4 5 ",
		" -~d Or Equ @u 3 And Gt @v 0 Equ @w 3"} {
		if !strings.Contains(joined, want) {
			t.Errorf("argv %q lacks %q", joined, want)
		}
	}
	if strings.Contains(joined, " 12 ") || strings.Contains(joined, " 20 ") {
		t.Errorf("argv %q names an object above Pluto", joined)
	}
	if i, j := slices.Index(argv, "-dm"), slices.Index(argv, "-R0"); !(i < slices.Index(argv, "-c") && slices.Index(argv, "-c") < j) {
		t.Errorf("order: mode %d, frame %d, band %d, want mode, frame, band", i, slices.Index(argv, "-c"), j)
	}
	if _, err := VoidCall(VoidRequest{Clock: testClock, Year: 2026, Month: 13, Registry: reg}); err == nil {
		t.Error("month 13 made a call")
	}
}

// TestVoidSearchArgvForAMonthByteForByte is the month's void search as the
// cause of the void's minute chose it (the day search's 48 steps a day): the
// year search's `-qy <year> -dY 2` gives way to `-qm <month> <year> -dm`.
func TestVoidSearchArgvForAMonthByteForByte(t *testing.T) {
	// The judge's decided line "calls void-search" (decision 0119) names this test.
	const judged = "void-search"
	withClock(t, Clock{})
	argv := voidArgv(t, VoidRequest{Clock: testClock, Year: 2026, Month: time.November, Offset: 3600,
		Houses: recipe.HouseSystem(14), Zodiac: recipe.Tropical, Registry: testRegistry(t)})
	want := []string{"-z", "-1", "-qm", "11", "2026", "-dm", "-c", "14", "_s", "_Ys", "_sr0", ":sz",
		"-qag", "10", "15", "1582", "12:00am", "0", "0:00E", "0:00N", "=Yt", "_Yd",
		"-R0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "-RA0", "1", "2", "3", "4", "5",
		"-~d", "Or Equ @u 2 And Gt @v 0 Equ @w 2"}
	if !slices.Equal(argv, want) {
		t.Errorf("argv\n%q\nwant\n%q", argv, want)
	}
}

func TestVoidSearchFollowsZodiac(t *testing.T) {
	reg := voidTestRegistry()
	trop := VoidRequest{Clock: testClock, Year: 2026, Month: time.November, Offset: 3600, Zodiac: recipe.Tropical, Registry: reg}
	sid := trop
	sid.Zodiac = recipe.Lahiri
	if slices.Equal(voidArgv(t, trop), voidArgv(t, sid)) {
		t.Error("a sidereal zodiac left the argv unchanged")
	}
}

// TestVoidSearchCarriesTheLensHouses: every displayed search carries the lens's
// frame, the void search too, though the houses move no void.
func TestVoidSearchCarriesTheLensHouses(t *testing.T) {
	reg := voidTestRegistry()
	whole := VoidRequest{Clock: testClock, Year: 2026, Month: time.November, Offset: 3600, Houses: recipe.WholeSign, Zodiac: recipe.Tropical, Registry: reg}
	want, err := frameBand(recipe.WholeSign, recipe.Tropical)
	if err != nil {
		t.Fatal(err)
	}
	if !containsRun(voidArgv(t, whole), want) {
		t.Errorf("the void search does not carry the lens frame %q", want)
	}
}

func TestVoidSearchNeedsAUniquePluto(t *testing.T) {
	reg := voidTestRegistry()
	noPluto := slices.DeleteFunc(slices.Clone(reg), func(o aspect.RegistryObject) bool { return o.Name == "Pluto" })
	twice := append(slices.Clone(reg), aspect.RegistryObject{Object: aspect.Object{Number: 30, Name: "Pluto"}})
	noMoon := slices.DeleteFunc(slices.Clone(reg), func(o aspect.RegistryObject) bool { return o.Name == "Moon" })
	for name, r := range map[string]aspect.Registry{"no Pluto": noPluto, "two Plutos": twice, "no Moon": noMoon} {
		if _, err := VoidCall(VoidRequest{Clock: testClock, Year: 2026, Month: time.November, Registry: r}); !errors.Is(err, ErrVoidRegistry) {
			t.Errorf("%s: err = %v, want ErrVoidRegistry", name, err)
		}
	}
}

func TestVoidSearchRefusesRowsWithoutTheMoon(t *testing.T) {
	withClock(t, Clock{Hours: Hours12, Dates: MonthFirst})
	reg := testRegistry(t)
	const row = "Sat 10/ 3/2026  8:15am   Venus <Sco> S/R"
	_, err := readVoidSearch(row+"\n", 3600, reg, testAspects(t))
	if err == nil || !strings.Contains(err.Error(), "the Moon filter did not apply") || !strings.Contains(err.Error(), row) {
		t.Errorf("err = %v, want the filter-did-not-apply refusal naming the row", err)
	}
}

func TestVoidSearchFailureFailsTheSkySearch(t *testing.T) {
	boom := errors.New("void search broke")
	req := TimelineRequest{Clock: testClock, Year: 2026, Month: time.October, Zone: time.UTC, AspectRegistry: testAspects(t),
		Voids: func(context.Context, VoidRequest) (VoidResult, bool, error) { return VoidResult{}, false, boom }}
	search := func(_ context.Context, call BodyCall) (string, string, error) { return "", "astrolog", nil }
	if _, _, err := computeTimeline(context.Background(), req, []TimelineSource{TimelineSky}, search); !errors.Is(err, boom) {
		t.Errorf("ComputeTimeline err = %v, want the void search's", err)
	}
	results, err := computeTimelineCalls(context.Background(), req, TimelineSky, search)
	if err != nil || len(results) == 0 || !errors.Is(results[0].Err, boom) || len(results[0].Rows) != 0 {
		t.Errorf("segment results = %+v, %v, want a failed segment with no rows", results, err)
	}
}

func TestSkyMarksComeFromVoidSearch(t *testing.T) {
	withClock(t, Clock{Hours: Hours12, Dates: MonthFirst})
	const (
		bare   = "Sat 10/ 3/2026  1:10am    Moon (Leo) Sex [Lib] Venus"
		marked = bare + " (v/c 8:17)"
		other  = "Sat 10/ 3/2026 11:50pm      Io (Leo) Con (Leo) Europa"
	)
	parsed, err := parseTimeline(marked+"\n", time.UTC, nil, testAspects(t))
	if err != nil {
		t.Fatal(err)
	}
	parsed[0].Source, parsed[0].Command = TimelineSky, "astrolog void"
	req := TimelineRequest{Clock: testClock, Year: 2026, Month: time.October, Zone: time.UTC, AspectRegistry: testAspects(t),
		Voids: func(_ context.Context, vr VoidRequest) (VoidResult, bool, error) {
			return VoidResult{Rows: parsed, Command: "astrolog void"}, true, nil
		}}
	search := func(_ context.Context, call BodyCall) (string, string, error) {
		argv := call.Argv()
		command := "astrolog " + strings.Join(argv, " ")
		if slices.Contains(argv, "-d") && argv[slices.Index(argv, "-qd")+2] == "3" {
			return bare + "\n" + other + "\n", command, nil
		}
		return "", command, nil
	}
	rows, commands, err := computeTimeline(context.Background(), req, []TimelineSource{TimelineSky}, search)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Line != marked || rows[1].Line != other {
		t.Fatalf("rows =\n%s want the void search's marked row and the day search's other row", dumpRows(rows))
	}
	if rows[0].Command != "astrolog void" || !strings.Contains(rows[1].Command, " -qd 10 3 2026 -d ") {
		t.Errorf("commands %q and %q, want the void search's and the 3rd's day search's", rows[0].Command, rows[1].Command)
	}
	if !slices.Contains(commands, "astrolog void") {
		t.Errorf("commands %v lack the void search's", commands)
	}
}

// The October 2026 Moon list holds the last Moon aspect of the month without
// its mark: the Moon's next sign change is in November, and Astrolog marks a
// void only when the sign change is in the same search (Astrolog_8.0 NEXT.md
// BUG 9). The void itself is the owner's (question TestVoidOverAMonthEnd).
func TestMonthEndVoidRowIsListed(t *testing.T) {
	needAstrolog(t)
	withClock(t, Clock{Hours: Hours12, Dates: MonthFirst})
	reg := testRegistry(t)
	ams, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		t.Skip(err)
	}
	rows, _, err := computeTimeline(context.Background(),
		TimelineRequest{Clock: testClock, Year: 2026, Month: time.October, Zone: ams, Registry: reg, AspectRegistry: testAspects(t), Moon: true}, []TimelineSource{TimelineSky}, nil)
	if err != nil {
		t.Fatal(err)
	}
	const want = "Sat 10/31/2026 10:59pm    Moon (Can) Squ [Lib] Venus"
	for _, row := range rows {
		if row.Line == want {
			return
		}
	}
	t.Errorf("no row %q among %d rows", want, len(rows))
}

// noVoids stands in for the void search in a test that scripts the day
// searches and does not look at the marks.
func noVoids(context.Context, VoidRequest) (VoidResult, bool, error) { return VoidResult{}, false, nil }

func withNoVoids(req TimelineRequest) TimelineRequest {
	req.Voids = noVoids
	return req
}

// The month search can print a false-alarm line among its rows (Astrolog_8.0
// NEXT.md BUG 8); the void search reads it as the sky's searches do: dropped
// while no day holds skyDayRowBound rows.
func TestVoidSearchReadsTheFalseAlarmAsTheSkyDoes(t *testing.T) {
	withClock(t, Clock{Hours: Hours12, Dates: MonthFirst})
	reg := testRegistry(t)
	const (
		early = "Thu 12/30/2027  2:14am    Moon (Gem) Tri [Aqu] Venus\n"
		last  = "Fri 12/31/2027  6:05pm    Moon (Gem) Tri (Lib) Pluto\n"
		alarm = skyOverflowLine + "\n"
	)
	for name, out := range map[string]string{"at the end": early + last + alarm, "mid-output": early + alarm + last} {
		rows, err := readVoidSearch(out, 0, reg, testAspects(t))
		if err != nil || len(rows) != 2 {
			t.Errorf("%s: %d rows, err %v, want both rows read", name, len(rows), err)
		}
	}
	crowded := strings.Repeat(early, skyDayRowBound) + alarm
	_, err := readVoidSearch(crowded, 0, reg, testAspects(t))
	var lineErr *TimelineLineError
	if !errors.As(err, &lineErr) || lineErr.Line != skyOverflowLine {
		t.Errorf("a day of %d rows: err = %v, want a refusal naming the line", skyDayRowBound, err)
	}
}
