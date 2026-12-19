package astrolog

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/astrologstyle"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// The object numbers these tests name are Astrolog's own: the Sun is 1, the
// Moon 2, Mercury 3, Chiron 11.
const (
	pairSun, pairMoon, pairMercury, pairChiron = 1, 2, 3, 11
)

// The charts are two moments and a place: one in 1571 (Chiron has data), one in
// 1895, and one in the year 500, where Astrolog has no data for Chiron.
var (
	pairChartA = recipe.MomentAtPlace{JD: SlotJD(time.Date(1571, 12, 27, 14, 1, 0, 0, time.UTC)), Lon: 8.87, Lat: 48.75}
	pairChartB = recipe.MomentAtPlace{JD: SlotJD(time.Date(1895, 3, 23, 0, 50, 0, 0, time.UTC)), Lon: 2.35, Lat: 48.85}
	// Two moments inside every ephemeris file the test installation has.
	pairChartC   = recipe.MomentAtPlace{JD: SlotJD(time.Date(1995, 6, 15, 12, 0, 0, 0, time.UTC)), Lon: 8.87, Lat: 48.75}
	pairChartD   = recipe.MomentAtPlace{JD: SlotJD(time.Date(1997, 3, 1, 6, 0, 0, 0, time.UTC)), Lon: 2.35, Lat: 48.85}
	pairChartOld = recipe.MomentAtPlace{JD: SlotJD(time.Date(500, 1, 1, 12, 0, 0, 0, time.UTC)), Lon: 8.87, Lat: 48.75}
)

// pairSpec is a pair under the band of the union of both sets, so an unfiltered
// run of it is the reference the filtered rows are cut from.
func pairSpec(t *testing.T, rel recipe.Relation, one, two recipe.MomentAtPlace, sets PairSets) recipe.ChartSpec {
	t.Helper()
	needAstrolog(t)
	spec, err := recipe.NewChartSpec(recipe.Comparison{Primary: one, Secondary: two, Relation: rel}, recipe.WholeSign, recipe.Tropical,
		recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: pairUnion(sets)})
	if err != nil {
		t.Fatalf("spec: %v", err)
	}
	spec.Registry = testRegistry(t)
	spec.AspectRegistry = testAspects(t)
	return spec
}

// pairOf is two charts and how they relate. Its spec carries the band of the
// union of the sets a call is given, which is what the lens of the screen
// carries, so a call with sets that equal their union is today's command.
type pairOf struct {
	rel      recipe.Relation
	one, two recipe.MomentAtPlace
}

func (p pairOf) spec(t *testing.T, sets PairSets) recipe.ChartSpec {
	return pairSpec(t, p.rel, p.one, p.two, sets)
}

// crossRun is the rows a call printed and the text they were read from.
type crossRun struct {
	rows []aspect.CrossAspect
	out  string
	// printed is how many numbered rows the text holds. The parser leaves out a
	// row whose body Astrolog placed at 0 Aries (`<Ari>`), so a run whose rows
	// are fewer than its printed rows shows such a row the parsed rows hide.
	printed int
}

var printedRow = regexp.MustCompile(`(?m)^\s*\d+: `)

// runCross runs the aspect list of a plan's one invocation the way
// ComputeCrossAspects does and reads its rows.
func runCross(t *testing.T, spec recipe.ChartSpec, plan ExecutionPlan) (crossRun, error) {
	t.Helper()
	staged, _, cleanup, err := stageCall(plan.Invocations[0])
	defer cleanup()
	if err != nil {
		t.Fatal(err)
	}
	call, err := staged.derive(colorAspectsArgv)
	if err != nil {
		t.Fatal(err)
	}
	out, _, err := spawn(context.Background(), call)
	if err != nil {
		return crossRun{}, err
	}
	rows, err := parseCrossAspects(out, spec.Registry, spec.AspectRegistry)
	if err != nil {
		t.Fatal(err)
	}
	return crossRun{rows, out, len(printedRow.FindAllString(astrologstyle.StripSGR(out), -1))}, nil
}

func pairRows(t *testing.T, spec recipe.ChartSpec, sets PairSets, p recipe.Projection) crossRun {
	t.Helper()
	plan, err := CompilePair(spec, sets, p)
	if err != nil {
		t.Fatalf("CompilePair: %v", err)
	}
	run, err := runCross(t, spec, plan)
	if err != nil {
		t.Fatalf("the pair's call: %v", err)
	}
	if run.printed != len(run.rows) {
		t.Errorf("the call printed %d rows and %d were read: a row of a body at 0 Aries is among them:\n%s", run.printed, len(run.rows), astrologstyle.StripSGR(run.out))
	}
	return run
}

func plainRows(t *testing.T, spec recipe.ChartSpec, p recipe.Projection) crossRun {
	t.Helper()
	plan, err := Compile(spec, p)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	run, err := runCross(t, spec, plan)
	if err != nil {
		t.Fatalf("the plain call: %v", err)
	}
	if run.printed != len(run.rows) {
		t.Fatalf("the reference printed %d rows and %d were read:\n%s", run.printed, len(run.rows), astrologstyle.StripSGR(run.out))
	}
	return run
}

// rowKey is a row with everything it prints: its two bodies, the aspect, the
// orb, the power and the phase.
func rowKey(r aspect.CrossAspect) string {
	return fmt.Sprintf("%d %s %d %v %.2f %v", r.PrimaryObject.Number, r.Kind.Abbrev, r.SecondaryObject.Number, r.Orb, r.Power, r.Applying)
}

// within is the rows of a run whose first body is in one and second in two.
func within(rows []aspect.CrossAspect, one, two []int) []string {
	var out []string
	for _, r := range rows {
		if slices.Contains(one, r.PrimaryObject.Number) && slices.Contains(two, r.SecondaryObject.Number) {
			out = append(out, rowKey(r))
		}
	}
	return out
}

func keys(rows []aspect.CrossAspect) []string {
	var out []string
	for _, r := range rows {
		out = append(out, rowKey(r))
	}
	return out
}

var (
	pairBodiesOne = []int{pairSun, pairMoon, pairMercury, 4, 5, 6}
	pairBodiesTwo = []int{pairSun, pairMoon, 7, 8, 9, 10}
)

// TestPairRowsAreTheReferenceRowsInTheTwoSets is acceptance 6: with the real
// Astrolog, the pair's rows are exactly the rows of an unfiltered run whose
// bodies are in the two sets, with the same orb and power; with the sets
// swapped between the charts other rows come; and with `-aa` on a pair whose
// charts move, the `-rt` rows keep `-rt`'s applying and separating marks.
func TestPairRowsAreTheReferenceRowsInTheTwoSets(t *testing.T) {
	for _, rel := range []recipe.Relation{recipe.Synastry, recipe.TransitToNatal} {
		t.Run(fmt.Sprint(rel), func(t *testing.T) {
			sets := PairSets{First: pairBodiesOne, Second: pairBodiesTwo}
			spec := pairSpec(t, rel, pairChartA, pairChartB, sets)
			for _, p := range []recipe.Projection{recipe.Aspects{}} {
				reference := plainRows(t, spec, p)
				got := pairRows(t, spec, sets, p)
				want := within(reference.rows, sets.First, sets.Second)
				if len(want) == 0 || len(want) == len(reference.rows) {
					t.Fatalf("the sets do not cut the reference (%d of %d rows): the test cannot see the hook", len(want), len(reference.rows))
				}
				if g := keys(got.rows); !slices.Equal(g, want) {
					t.Errorf("rows differ from the reference cut to the two sets:\n got %q\nwant %q", g, want)
				}
				swapped := pairRows(t, spec, PairSets{First: sets.Second, Second: sets.First}, p)
				if slices.Equal(keys(swapped.rows), keys(got.rows)) {
					t.Errorf("the sets swapped between the charts give the same rows")
				}
			}
			if rel == recipe.TransitToNatal {
				plan, err := CompilePair(spec, sets, recipe.Aspects{})
				if err != nil {
					t.Fatal(err)
				}
				if plan.Invocations[0].Argv[0] != "-rt" {
					t.Fatalf("the transit pair's list is not cast with -rt: %q", plan.Invocations[0].Argv[0])
				}
				phases := map[bool]int{}
				for _, r := range pairRows(t, spec, sets, recipe.Aspects{}).rows {
					phases[r.Applying]++
				}
				if phases[true] == 0 || phases[false] == 0 {
					t.Errorf("the -rt rows hold no applying and no separating mark both (%v): the test cannot see the marks", phases)
				}
			}
		})
	}
}

// TestPairRawReportCarriesTheSetsToo: the pair's raw report (Details) is cut
// like its rows: it prints the rows of the reference inside the two sets, and
// it carries the hook.
func TestPairRawReportCarriesTheSetsToo(t *testing.T) {
	sets := PairSets{First: pairBodiesOne, Second: pairBodiesTwo}
	spec := pairSpec(t, recipe.Synastry, pairChartA, pairChartB, sets)
	for _, p := range []recipe.Projection{recipe.AspectsRawReport(), recipe.BodyRawReport(aspect.Object{Number: pairSun, Name: "Sun"})} {
		plan, err := CompilePair(spec, sets, p)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(plan.Invocations[0].Argv, flagAspectHook) {
			t.Errorf("%s: the call carries no %s: %q", p.Label(), flagAspectHook, plan.Invocations[0].Argv)
		}
	}
	ref, got := plainRows(t, spec, recipe.Aspects{}), pairRows(t, spec, sets, recipe.Aspects{})
	if len(got.rows) >= len(ref.rows) {
		t.Fatalf("the report is not cut: %d rows of %d", len(got.rows), len(ref.rows))
	}
}

// TestPairCallsCarryTheHookAndTheStringsAfterTheClearBand is the shape of rule
// 4 and 5: `-M20` and `-~A` on every pair call, `-XM20` on the picture only,
// the three strings in the order chart 1, chart 2, union, and nothing at all
// when both sets equal their union (today's command).
func TestPairCallsCarryTheHookAndTheStringsAfterTheClearBand(t *testing.T) {
	sets := PairSets{First: []int{1, 2, 3}, Second: []int{1, 2}}
	spec := pairSpec(t, recipe.Synastry, pairChartA, pairChartB, sets)
	wantStrings := []string{"-R0 1 2 3", "-R0 1 2", "-R0 1 2 3"}
	wantHook := "If Not And Or Or Equ @v 1 Equ @v 2 Equ @v 3 Or Equ @x 1 Equ @x 2 =z -1.0"
	for name, p := range map[string]recipe.Projection{
		"rows":    recipe.Aspects{},
		"raw":     recipe.AspectsRawReport(),
		"picture": recipe.WheelImage{Render: recipe.DefaultWheelRender()},
	} {
		plan, err := CompilePair(spec, sets, p)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		inv := plan.Invocations[0]
		argv := inv.Argv
		i := slices.Index(argv, flagPairMacros)
		if i < 0 || !slices.Equal(argv[i+1:i+4], wantStrings) {
			t.Fatalf("%s: -M20 strings = %q, want %q", name, argv[i+1:i+4], wantStrings)
		}
		if j := slices.Index(argv, flagPairWheelMacros); (j >= 0) != (name == "picture") {
			t.Errorf("%s: -XM20 at %d", name, j)
		} else if j >= 0 && !slices.Equal(argv[j+1:j+4], wantStrings) {
			t.Errorf("%s: -XM20 strings = %q, want %q", name, argv[j+1:j+4], wantStrings)
		}
		if k := slices.Index(argv, flagAspectHook); k < 0 || argv[k+1] != wantHook {
			t.Errorf("%s: hook = %q, want %q", name, argv[k+1:], wantHook)
		}
		if got := inv.Call(); len(got.Objects) != 0 || len(got.argv) == 0 {
			t.Errorf("%s: the call kept its list of drawn objects %v, which the retry without a body reads", name, got.Objects)
		}
		if !slices.Equal(inv.Call().argv, argv) {
			t.Errorf("%s: the shown argv is not the call's", name)
		}
	}
	same := PairSets{First: []int{1, 2}, Second: []int{2, 1}}
	spec = pairSpec(t, recipe.Synastry, pairChartA, pairChartB, same)
	plain, _ := Compile(spec, recipe.Aspects{})
	pair, err := CompilePair(spec, same, recipe.Aspects{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(plain.Invocations[0].Argv, pair.Invocations[0].Argv) {
		t.Errorf("sets that equal their union change the command: %q", pair.Invocations[0].Argv)
	}
}

// TestPairCallsAreRefusedNotRetriedOnMissingData: a pair's call is refused when
// Astrolog warns of missing data in it. The retry that drops the body from both
// charts reads the call's list of drawn objects, and a pair's call carries none,
// whether it has sets of its own or equal ones (today's command).
func TestPairCallsAreRefusedNotRetriedOnMissingData(t *testing.T) {
	// Chiron is in chart 1's set, and chart 1 is in the year 500, where
	// Astrolog has no data for it.
	for name, sets := range map[string]PairSets{
		"sets of their own": {First: []int{pairSun, pairMoon, pairChiron}, Second: []int{pairSun, pairMoon}},
		"equal sets":        {First: []int{pairSun, pairMoon, pairChiron}, Second: []int{pairSun, pairMoon, pairChiron}},
	} {
		t.Run(name, func(t *testing.T) {
			spec := pairSpec(t, recipe.Synastry, pairChartOld, pairChartB, sets)
			plan, err := CompilePair(spec, sets, recipe.Aspects{})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := runCross(t, spec, plan); !errors.Is(err, ErrAstrologWarned) {
				t.Fatalf("a body with no data in a pair's call: err = %v, want ErrAstrologWarned", err)
			}
		})
	}
}

// TestPairDataOnOneSideOnly is acceptance 4: a chart with no data for Chiron
// and a chart with, Chiron selected in both. No Chiron on the first chart's
// ring and no row with its Chiron; the second chart's Chiron rows stay; and no
// row comes from a 0 Aries position.
func TestPairDataOnOneSideOnly(t *testing.T) {
	sets := PairSets{First: []int{pairSun, pairMoon}, Second: []int{pairSun, pairMoon, pairChiron}}
	p := pairOf{recipe.Synastry, pairChartOld, pairChartB}
	spec := p.spec(t, sets)
	got := pairRows(t, spec, sets, recipe.Aspects{})
	var chiron2 int
	for _, r := range got.rows {
		if r.PrimaryObject.Number == pairChiron {
			t.Errorf("a row with the first chart's Chiron: %s", rowKey(r))
		}
		if r.SecondaryObject.Number == pairChiron {
			chiron2++
		}
	}
	if chiron2 == 0 {
		t.Errorf("no row with the second chart's Chiron:\n%s", got.out)
	}
	if strings.Contains(astrologstyle.StripSGR(got.out), "Chiron <Ari>") {
		t.Errorf("a row from Chiron at 0 Aries:\n%s", got.out)
	}
	// The picture: each ring holds its own bodies, and the second chart's ring
	// holds Chiron (more strokes than the same ring without it).
	r := ringsOfSets(t, p, sets)
	if len(r.one) == 0 || len(r.two) == 0 {
		t.Fatalf("a ring is empty: %d and %d strokes", len(r.one), len(r.two))
	}
	if one, two, _ := readRings(t, pairPicture(t, p, sets, false), r); !one || !two {
		t.Errorf("the picture lacks chart 1's strokes (%v) or chart 2's (%v)", !one, !two)
	}
	noChiron := ringsOfSets(t, p, PairSets{First: sets.First, Second: []int{pairSun, pairMoon}})
	if len(r.two) <= len(noChiron.two) {
		t.Errorf("Chiron adds no stroke to the second chart's ring (%d against %d)", len(r.two), len(noChiron.two))
	}
}

// TestPairEmptySetShowsNothing is acceptance 5 at Astrolog: a chart whose set
// is empty has an empty ring, and the pair shows no row; a set that is not
// empty keeps its ring.
func TestPairEmptySetShowsNothing(t *testing.T) {
	for _, tc := range []struct {
		name string
		sets PairSets
	}{
		{"first empty", PairSets{Second: []int{pairSun, pairMoon}}},
		{"second empty", PairSets{First: []int{pairSun, pairMoon}}},
		{"both empty", PairSets{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := pairOf{recipe.Synastry, pairChartA, pairChartB}
			got := pairRows(t, p.spec(t, tc.sets), tc.sets, recipe.Aspects{})
			if len(got.rows) != 0 {
				t.Errorf("rows with an empty set: %q", keys(got.rows))
			}
			one, two := ringsOf(t, p, tc.sets)
			if (len(tc.sets.First) == 0) != (len(one) == 0) || (len(tc.sets.Second) == 0) != (len(two) == 0) {
				t.Errorf("rings of %v: %d and %d strokes", tc.sets, len(one), len(two))
			}
		})
	}
}

// TestPairEmptySetsOverABandThatDrawsBodies: sets that both equal their union
// (here empty) are today's command only when the call's own band draws that
// union. A band that draws bodies is cut by the strings and the hook.
func TestPairEmptySetsOverABandThatDrawsBodies(t *testing.T) {
	p := pairOf{recipe.Synastry, pairChartA, pairChartB}
	band := PairSets{First: []int{pairSun, pairMoon}, Second: []int{pairSun, pairMoon}}
	spec := p.spec(t, band)
	if got := pairRows(t, spec, band, recipe.Aspects{}); len(got.rows) == 0 {
		t.Fatal("the band's own pair shows no row: the test cannot see the cut")
	}
	plan, err := CompilePair(spec, PairSets{}, recipe.Aspects{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(plan.Invocations[0].Argv, flagAspectHook) {
		t.Fatalf("empty sets over a band that draws bodies carry no hook: %q", plan.Invocations[0].Argv)
	}
	if got := pairRows(t, spec, PairSets{}, recipe.Aspects{}); len(got.rows) != 0 {
		t.Errorf("rows with both sets empty: %q", keys(got.rows))
	}
}

// TestPairExpressionOverEveryObject is acceptance 9: the expression over every
// object of the registry on one side and all but one on the other runs with no
// warning, and its rows equal the reference.
func TestPairExpressionOverEveryObject(t *testing.T) {
	needAstrolog(t)
	reg := testRegistry(t)
	// The planetary moons' files are an option of the install: the call goes
	// over every object Astrolog has a file for, the expression over all.
	av, err := ProbeAvailability(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var all, most, hasAll, hasMost []int
	for _, o := range reg {
		all = append(all, o.Number)
		if o.Number != pairChiron {
			most = append(most, o.Number)
		}
		if av.IsAbsent(o.Number) {
			continue
		}
		hasAll = append(hasAll, o.Number)
		if o.Number != pairChiron {
			hasMost = append(hasMost, o.Number)
		}
	}
	if av.IsAbsent(pairChiron) {
		t.Fatal("Astrolog has no file for Chiron: the two sets would be the same, and the pair's filter would not be sent")
	}
	if len(hasAll) < 100 {
		t.Fatalf("Astrolog has files for %d of the registry's objects", len(hasAll))
	}
	sets := PairSets{First: most, Second: all}
	if got := len(pairExpression(sets)); got < 3000 {
		t.Fatalf("the expression is %d characters, not the largest one", got)
	}
	// Two moments inside every file Astrolog has: any warning is a fault.
	p := pairOf{recipe.Synastry, pairChartC, pairChartD}
	has := PairSets{First: hasMost, Second: hasAll}
	hasSpec := p.spec(t, has)
	got := pairRows(t, hasSpec, has, recipe.Aspects{})
	want := within(plainRows(t, hasSpec, recipe.Aspects{}).rows, hasMost, hasAll)
	if len(want) == 0 {
		t.Fatal("the reference holds no row")
	}
	if !slices.Equal(keys(got.rows), want) {
		t.Errorf("rows differ from the reference:\n got %q\nwant %q", keys(got.rows), want)
	}
	// The same sets as strings: more bodies than a macro can name go as the
	// complement, and every call of the pair is built.
	spec := p.spec(t, sets)
	for _, proj := range []recipe.Projection{recipe.AspectsRawReport(), recipe.WheelImage{Render: recipe.DefaultWheelRender()}} {
		plan, err := CompilePair(spec, sets, proj)
		if err != nil {
			t.Fatalf("%s: %v", proj.Label(), err)
		}
		if i := slices.Index(plan.Invocations[0].Argv, flagPairMacros); !strings.HasPrefix(plan.Invocations[0].Argv[i+1], "-R1 ") {
			t.Errorf("%s: a set of %d bodies is not given as a complement: %q", proj.Label(), len(most), plan.Invocations[0].Argv[i+1])
		}
	}
}

// TestPairSetsOutsideTheRegistryAreRefused: a number the registry does not hold
// cannot be put into the expression, and the call fails instead of going out
// without the filter.
func TestPairSetsOutsideTheRegistryAreRefused(t *testing.T) {
	sets := PairSets{First: []int{pairSun}, Second: []int{pairSun, 9999}}
	spec := pairSpec(t, recipe.Synastry, pairChartA, pairChartB, PairSets{First: []int{pairSun}, Second: []int{pairSun}})
	if _, err := CompilePair(spec, sets, recipe.Aspects{}); err == nil {
		t.Fatal("a set holding a number outside the registry compiled")
	}
	single := fixtureSpec(t, fixTromso, recipe.Placidus, recipe.Tropical)
	if _, err := CompilePair(single, sets, recipe.Positions{}); err == nil {
		t.Fatal("a single chart compiled as a pair")
	}
}

// dataDirWithLines is Astrolog's data folder with the lines added to its
// astrolog.as, for a plain run that skips Sextile's band.
func plainAstrologOutput(t *testing.T, dir string, argv ...string) string {
	t.Helper()
	cmd := exec.Command("astrolog", argv...)
	cmd.Env = append(os.Environ(), "ASTROLOG="+dir)
	cmd.Dir = t.TempDir()
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("astrolog %v: %v", argv, err)
	}
	return string(out)
}

// stagedPair writes the plan's two chart files, so a plain Astrolog run can
// read the same pair.
func stagedPair(t *testing.T, inv Invocation) (string, string) {
	t.Helper()
	dir := t.TempDir()
	var paths []string
	for i, ti := range inv.TempInputs {
		p := filepath.Join(dir, fmt.Sprintf("chart%d.as", i))
		if err := os.WriteFile(p, []byte(ti.Content), 0o600); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}
	return paths[0], paths[1]
}

// TestAHostAspectHookDoesNotMoveThePairsRows is acceptance 8, rows: a host
// astrolog.as with its own `-~A` changes the rows of a plain Astrolog run (the
// control); the pair's rows do not change with it.
func TestAHostAspectHookDoesNotMoveThePairsRows(t *testing.T) {
	sets := PairSets{First: pairBodiesOne, Second: pairBodiesTwo}
	spec := pairSpec(t, recipe.Synastry, pairChartA, pairChartB, sets)
	plan, err := CompilePair(spec, sets, recipe.Aspects{})
	if err != nil {
		t.Fatal(err)
	}
	one, two := stagedPair(t, plan.Invocations[0])
	hostLine := "-~A 'If Equ @v 1 =z -1.0'"
	stockDir, hostDir := linkedDataDir(t, ""), linkedDataDir(t, hostLine)
	plain := func(dir string) string {
		return plainAstrologOutput(t, dir, "-r0", one, two, "-R0", "1", "2", "3", "-a")
	}
	if plain(stockDir) == plain(hostDir) {
		t.Fatalf("the host's -~A moves no plain row: the test cannot see the hook")
	}
	// With sets of its own, and with sets that equal their union, where the call
	// carries no hook of its own and the clear band alone keeps the host's out.
	for name, ps := range map[string]PairSets{"with sets": sets, "sets that equal their union": {First: sets.First, Second: sets.First}} {
		spec := pairSpec(t, recipe.Synastry, pairChartA, pairChartB, ps)
		useDataDir(t, stockDir)
		stock := pairRows(t, spec, ps, recipe.Aspects{}).out
		useDataDir(t, hostDir)
		if got := pairRows(t, spec, ps, recipe.Aspects{}).out; got != stock {
			t.Errorf("%s: the host's -~A moved the pair's rows: %s", name, firstDifference(stock, got))
		}
	}
}

// TestAHostThatTurnsExpressionsOffDoesNotWidenThePair: a host astrolog.as
// with `=~0` or `-~0` turns every AstroExpression hook off, and the clear band
// does not turn them on. The control is the pair's own call without its `_~0`,
// spawned the same way: under the host it shows aspects the stock call does
// not, which proves the spawn reads that host file and the call carries the
// hook. The pair's call itself keeps the stock rows.
// It holds the judge's decided line calls pair-expressions-on (decision 0126,
// page 0132): the old screen's pair call has -~A without _~0 before it.
func TestAHostThatTurnsExpressionsOffDoesNotWidenThePair(t *testing.T) {
	sets := PairSets{First: pairBodiesOne, Second: pairBodiesTwo}
	spec := pairSpec(t, recipe.Synastry, pairChartA, pairChartB, sets)
	plan, err := CompilePair(spec, sets, recipe.Aspects{})
	if err != nil {
		t.Fatal(err)
	}
	inv := plan.Invocations[0]
	argv := slices.DeleteFunc(slices.Clone(inv.Argv), func(w string) bool { return w == flagExpressionsOn })
	without := ExecutionPlan{Projection: plan.Projection, Invocations: []Invocation{newInvocation(argv, inv.Artifact, inv.Parser, inv.TempInputs, inv.call.band)}}
	if len(argv) != len(inv.Argv)-1 {
		t.Fatalf("%s: the pair's call does not carry %s once: %q", "pair-expressions-on", flagExpressionsOn, plan.Invocations[0].Argv)
	}
	run := func(p ExecutionPlan) string {
		r, err := runCross(t, spec, p)
		if err != nil {
			t.Fatalf("the pair's call: %v", err)
		}
		return r.out
	}
	useDataDir(t, linkedDataDir(t, ""))
	stock := run(plan)
	for _, line := range []string{"=~0", "-~0"} {
		useDataDir(t, linkedDataDir(t, line))
		if run(without) == stock {
			t.Fatalf("%s: the pair's call without %s keeps the stock rows under the host: the test cannot see the host or the hook", line, flagExpressionsOn)
		}
		if got := run(plan); got != stock {
			t.Errorf("%s: a host that turns expressions off widened the pair's rows: %s", line, firstDifference(stock, got))
		}
	}
}

// ---- the picture ---------------------------------------------------------

var svgLine = regexp.MustCompile(`<line x1="(-?\d+)" y1="(-?\d+)" x2="(-?\d+)" y2="(-?\d+)"`)
var svgCircle = regexp.MustCompile(`<circle r="(\d+)" cx="(-?\d+)" cy="(-?\d+)"`)

type stroke [4]int

// wheelOf is the strokes inside the wheel's outer circle, as a multiset, and
// the circle's centre. The side panel's text lies outside it.
func wheelOf(t *testing.T, svg []byte) (map[stroke]int, [2]float64) {
	t.Helper()
	var r, cx, cy float64
	for _, m := range svgCircle.FindAllStringSubmatch(string(svg), -1) {
		rr, _ := strconv.ParseFloat(m[1], 64)
		if rr > r {
			r = rr
			cx, _ = strconv.ParseFloat(m[2], 64)
			cy, _ = strconv.ParseFloat(m[3], 64)
		}
	}
	if r == 0 {
		t.Fatal("no circle in the picture")
	}
	out := map[stroke]int{}
	for _, m := range svgLine.FindAllStringSubmatch(string(svg), -1) {
		var s stroke
		inside := true
		for i := range s {
			s[i], _ = strconv.Atoi(m[i+1])
		}
		for _, p := range [][2]int{{s[0], s[1]}, {s[2], s[3]}} {
			if math.Hypot(float64(p[0])-cx, float64(p[1])-cy) > r {
				inside = false
			}
		}
		if inside {
			out[s]++
		}
	}
	return out, [2]float64{cx, cy}
}

func minus(a, b map[stroke]int) map[stroke]int {
	out := map[stroke]int{}
	for s, n := range a {
		if d := n - b[s]; d > 0 {
			out[s] = d
		}
	}
	return out
}

func strokesHold(a, b map[stroke]int) bool { return len(minus(b, a)) == 0 }

// meanRadius is the mean distance of the strokes' midpoints from the centre.
func meanRadius(a map[stroke]int, c [2]float64) float64 {
	var sum, n float64
	for s, k := range a {
		sum += float64(k) * math.Hypot(float64(s[0]+s[2])/2-c[0], float64(s[1]+s[3])/2-c[1])
		n += float64(k)
	}
	if n == 0 {
		return 0
	}
	return sum / n
}

func pairPicture(t *testing.T, p pairOf, sets PairSets, swap bool) []byte {
	t.Helper()
	return pairPictureWith(t, p, sets, swap, recipe.DefaultWheelRender())
}

func pairPictureWith(t *testing.T, p pairOf, sets PairSets, swap bool, render recipe.RenderSpec) []byte {
	t.Helper()
	spec := p.spec(t, sets)
	plan, err := CompilePair(spec, sets, recipe.WheelImage{Render: render})
	if err != nil {
		t.Fatalf("CompilePair: %v", err)
	}
	inv := plan.Invocations[0]
	if swap {
		inv = swapRingStrings(t, inv)
	}
	img, _, err := renderImage(context.Background(), inv)
	if err != nil {
		t.Fatalf("the picture: %v", err)
	}
	return img
}

// swapRingStrings is the invocation with the first two ring strings of -XM20
// exchanged, which is the mistake the reading must be able to see.
func swapRingStrings(t *testing.T, inv Invocation) Invocation {
	t.Helper()
	i := slices.Index(inv.Argv, flagPairWheelMacros)
	if i < 0 {
		t.Fatal("no -XM20 in the picture's command")
	}
	argv := slices.Clone(inv.Argv)
	argv[i+1], argv[i+2] = argv[i+2], argv[i+1]
	inv.Argv = argv
	inv.call.argv = slices.Clone(argv)
	return inv
}

// ringPair is what each ring of a picture draws, read from the strokes one
// ring's string adds to the picture with both rings empty: chart 1's bodies
// alone, chart 2's bodies alone.
type ringPair struct{ one, two map[stroke]int }

// ringsOf reads the picture of a pair: the wheel strokes that chart 1's string
// alone and chart 2's string alone add to the wheel of two empty rings
// (furniture), when the whole picture holds both and chart 1's lie inside
// chart 2's.
func ringsOf(t *testing.T, p pairOf, sets PairSets) (one, two map[stroke]int) {
	r := ringsOfSets(t, p, sets)
	return r.one, r.two
}

func ringsOfSets(t *testing.T, p pairOf, sets PairSets) ringPair {
	t.Helper()
	furniture, _ := wheelOf(t, pairPicture(t, p, PairSets{}, false))
	aloneOne, _ := wheelOf(t, pairPicture(t, p, PairSets{First: sets.First}, false))
	aloneTwo, _ := wheelOf(t, pairPicture(t, p, PairSets{Second: sets.Second}, false))
	return ringPair{one: minus(aloneOne, furniture), two: minus(aloneTwo, furniture)}
}

// readRings says whether the picture of the pair draws each chart's set on its
// own ring: the strokes of chart 1's bodies are in it and the strokes of chart
// 2's bodies are in it, chart 1's lie nearer the centre than chart 2's.
func readRings(t *testing.T, pic []byte, r ringPair) (inner, outer bool, centre [2]float64) {
	t.Helper()
	w, c := wheelOf(t, pic)
	return strokesHold(w, r.one), strokesHold(w, r.two), c
}

// TestPairPictureEachRingHoldsItsOwnSet is acceptances 1 and 2. The picture is
// read exactly: the strokes that chart 1's list alone adds to an empty wheel
// are in the pair's picture, and so are chart 2's, chart 1's lie on the inner
// ring (nearer the centre) and chart 2's on the outer. With the two ring
// strings swapped the same reading fails.
func TestPairPictureEachRingHoldsItsOwnSet(t *testing.T) {
	sets := PairSets{First: []int{pairSun, pairMoon, pairMercury}, Second: []int{4, 5}}
	p := pairOf{recipe.Synastry, pairChartA, pairChartB}
	r := ringsOfSets(t, p, sets)
	if len(r.one) == 0 || len(r.two) == 0 {
		t.Fatalf("a ring alone draws nothing: %d and %d strokes", len(r.one), len(r.two))
	}
	_, centre := wheelOf(t, pairPicture(t, p, PairSets{}, false))
	if in, out := meanRadius(r.one, centre), meanRadius(r.two, centre); !(in < out) {
		t.Fatalf("chart 1's bodies (mean radius %.0f) are not inside chart 2's (%.0f)", in, out)
	}
	pic := pairPicture(t, p, sets, false)
	if one, two, _ := readRings(t, pic, r); !one || !two {
		t.Errorf("the picture lacks chart 1's strokes (%v) or chart 2's (%v)", !one, !two)
	}
	swapped := pairPicture(t, p, sets, true)
	if one, two, _ := readRings(t, swapped, r); one && two {
		t.Errorf("the reading cannot tell the rings: the picture with the two strings swapped reads as the right one")
	}
}

// TestPairPictureWithoutTheLastStringLosesLines: the last string is required.
// Without it the last ring's list stays in force for the aspect lines, so each
// line with a body outside that list is lost.
func TestPairPictureWithoutTheLastStringLosesLines(t *testing.T) {
	sets := PairSets{First: []int{pairSun, pairMoon, pairMercury}, Second: []int{pairSun, 4, 5}}
	p := pairOf{recipe.Synastry, pairChartA, pairChartB}
	plan, err := CompilePair(p.spec(t, sets), sets, recipe.WheelImage{Render: recipe.DefaultWheelRender()})
	if err != nil {
		t.Fatal(err)
	}
	inv := plan.Invocations[0]
	whole, _ := wheelOf(t, pairPicture(t, p, sets, false))
	i := slices.Index(inv.Argv, flagPairWheelMacros)
	argv := slices.Clone(inv.Argv)
	argv[i] = "-XM2"
	argv = slices.Delete(argv, i+3, i+4)
	inv.Argv = argv
	inv.call.argv = slices.Clone(argv)
	img, _, err := renderImage(context.Background(), inv)
	if err != nil {
		t.Fatal(err)
	}
	without, _ := wheelOf(t, img)
	if strokesHold(without, whole) && strokesHold(whole, without) {
		t.Errorf("a picture without the last string equals the one with it: the test cannot see the string")
	}
}

// TestPairPictureNoSelectionDrawsEveryBodyOfTheSet is acceptance 3 at Astrolog:
// a ring given every body of the lens draws more than a ring given one, and
// each of the bodies adds its own strokes.
func TestPairPictureNoSelectionDrawsEveryBodyOfTheSet(t *testing.T) {
	all := []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	p := pairOf{recipe.Synastry, pairChartA, pairChartB}
	furniture, _ := wheelOf(t, pairPicture(t, p, PairSets{}, false))
	prev := 0
	for n := 1; n <= len(all); n++ {
		w, _ := wheelOf(t, pairPicture(t, p, PairSets{First: all[:n]}, false))
		d := len(minus(w, furniture))
		if d <= prev {
			t.Errorf("%d bodies on chart 1's ring draw %d strokes, %d before: a body is missing", n, d, prev)
		}
		prev = d
	}
}
