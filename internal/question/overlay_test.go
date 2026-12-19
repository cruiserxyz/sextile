package question

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/astrologstyle"
	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// The comparison's calls (old lookup/cross_body_side_test.go and
// pair_bodies_live_test.go), and the roles of a pair's rows.

// The real report of the cross body report for Venus, captured with the
// complete Astrolog on 2026-11-02: chart 1 (the base, "Sep 23 1995 6:00pm
// Munich") first, chart 2 (the cursor's chart, "Jun 15 1990 4:30pm Bassum")
// second. There are no two blocks: the rows are ONE list ordered by power, and
// what tells the roles apart is the row's own shape. Venus left is the base's
// Venus (rows 2, 3, 4, 6, 7, 9, 10, 11); Venus right is the cursor chart's
// (rows 1, 5, 8).
const crossVenus = `Astrolog 8.00 chart for Sat Sep 23, 1995 18:00 (DT Zone 1E)  11°34E 48°08N
Chart #2 comparison for Fri Jun 15, 1990 16:30 (DT Zone 1E)   8°43E 52°51N

  1:    Moon (Vir) Tri with (Tau) Venus     - orb: a1°34' - power:  8.43
  2:   Venus (Lib) Squ with [Cap] Uranus    - orb: s1°06' - power:  6.06
  3:   Venus (Lib) Opp with (Ari) Mars      - orb: a1°50' - power:  5.89
  4:   Venus (Lib) Tri with (Aqu) Nadir     - orb: a1°50' - power:  4.42
  5:  Saturn [Pis] Sex with (Tau) Venus     - orb: a1°44' - power:  4.25
  6:   Venus (Lib) Tri with (Gem) Mercury   - orb: a3°24' - power:  3.08
  7:   Venus (Lib) Squ with [Cap] Neptune   - orb: a4°26' - power:  2.63
  8: Neptune [Cap] Tri with (Tau) Venus     - orb: a3°54' - power:  2.38
  9:   Venus (Lib) Tri with (Aqu) North Node- orb: s1°08' - power:  1.91
 10:   Venus (Lib) Squ with (Can) Jupiter   - orb: a6°38' - power:  0.41
 11:   Venus (Lib) Squ with (Can) Chiron    - orb: a6°47' - power:  0.18

Sum power: 39.66 - Average power: 3.61
Con:  0   Opp:  1   Squ:  4   Tri:  5   Sex:  1
Sun:  0   Moo:  1   Mer:  1   Ven: 11   Mar:  1   Jup:  1   Sat:  1   Ura:  1
Nep:  2   Plu:  0   Chi:  1   Nor:  1   Sou:  0   Lil:  0   Asc:  0   Nad:  1
Des:  0   Mid:  0
`

func keepText(report string, b aspect.Object) string {
	s, _, _ := KeepSecondEnd(report, b)
	return s
}

func rowNumbers(report string) []string {
	var nums []string
	for _, ln := range strings.Split(report, "\n") {
		if aspectRowRE.MatchString(ln) {
			nums = append(nums, strings.TrimSuffix(strings.Fields(ln)[0], ":"))
		}
	}
	return nums
}

func requireAstrolog(t *testing.T) {
	t.Helper()
	needAstrolog(t)
}

func TestKeepSecondEndKeepsOnlyTheCursorChartsBody(t *testing.T) {
	got, kept, total := KeepSecondEnd(crossVenus, objVenus)
	if kept != 3 || total != 11 {
		t.Errorf("kept %d of %d rows, want 3 of 11", kept, total)
	}
	if rows := strings.Join(rowNumbers(got), ","); rows != "1,2,3" {
		t.Errorf("rows kept = %s, want 1,2,3 (Astrolog's rows 1, 5 and 8, Venus right of \"with\", counted again)\n%s", rows, got)
	}
	for _, ln := range strings.Split(got, "\n") {
		if aspectRowRE.MatchString(ln) && !strings.Contains(ln, ") Venus") {
			t.Errorf("a row without the cursor chart's Venus survived: %q", ln)
		}
	}
	// Rows keep Astrolog's own text after the number, byte for byte, in order.
	var want, have []string
	for _, ln := range strings.Split(crossVenus, "\n") {
		if m := aspectWithRow.FindStringSubmatch(ln); m != nil && m[1] == "Venus" {
			want = append(want, aspectRowNumber.ReplaceAllString(ln, ""))
		}
	}
	for _, ln := range strings.Split(got, "\n") {
		if aspectRowRE.MatchString(ln) {
			have = append(have, aspectRowNumber.ReplaceAllString(ln, ""))
		}
	}
	if strings.Join(have, "|") != strings.Join(want, "|") {
		t.Errorf("row text altered:\n%q\nwant\n%q", have, want)
	}
	// The header (both chart lines) survives; the totals described the
	// unfiltered list and are dropped with it.
	if !strings.Contains(got, "Chart #2 comparison for") || !strings.HasPrefix(got, "Astrolog 8.00 chart for") {
		t.Errorf("header lost:\n%s", got)
	}
	if strings.Contains(got, "Sum power") || strings.Contains(got, "Ven: 11") {
		t.Errorf("totals of the unfiltered list survived:\n%s", got)
	}
}

func TestKeepSecondEndOtherBodyAndNamesWithSpaces(t *testing.T) {
	if rows := strings.Join(rowNumbers(keepText(crossVenus, objMars)), ","); rows != "1" {
		t.Errorf("Mars rows = %q, want 1", rows)
	}
	if rows := strings.Join(rowNumbers(keepText(crossVenus, objNorthNode)), ","); rows != "1" {
		t.Errorf("North Node rows = %q, want 1 (a name with a space abutting the dash)", rows)
	}
}

func TestKeepSecondEndBodyWithNoRowReadsEmpty(t *testing.T) {
	got := keepText(crossVenus, objSun)
	if rows := rowNumbers(got); len(rows) != 0 {
		t.Errorf("Sun has no right-side row, got %v", rows)
	}
	if !strings.Contains(got, "Chart #2 comparison for") {
		t.Errorf("header lost:\n%s", got)
	}
}

func TestKeepSecondEndPassesThroughWhatItDoesNotDrop(t *testing.T) {
	oneBlock := "Astrolog 8.00 chart for X\nChart #2 comparison for Y\n\n  1:    Moon (Vir) Tri with (Tau) Venus     - orb: a1°34' - power:  8.43\n\nSum power: 8.43 - Average power: 8.43\nCon:  0   Opp:  0\n"
	if got, k, n := KeepSecondEnd(oneBlock, objVenus); got != oneBlock || k != 1 || n != 1 {
		t.Errorf("a report whose rows all belong was changed:\n%q", got)
	}
	for _, in := range []string{"", "no rows here\n"} {
		if got, _, _ := KeepSecondEnd(in, objVenus); got != in {
			t.Errorf("%q changed to %q", in, got)
		}
	}
}

// The cursor's side is matched by the name Astrolog prints right of "with"
// (ten cells), for any object, not only the ones Sextile has a glyph for.
func TestKeepSecondEndByPrintedName(t *testing.T) {
	report := "Astrolog 8.00 chart for X\nChart #2 comparison for Y\n\n" +
		"  1:     Sun (Ari) Tri with (Leo) Fortune    - orb: s0:37' - power:  9.41\n" +
		"  2: Ascenda (Sag) Tri with (Leo) Ascendant  - orb: a1:20' - power:  6.07\n" +
		"  3: Fortune (Sag) Con with (Sag) 11th Cusp  - orb: s2:19' - power:  4.68\n" +
		"  4:    Juno (Aqu) Squ with (Tau) Nadir      - orb: a0:03' - power:  3.96\n" +
		"\nSum power: 24.12 - Average power: 6.03\n"
	for _, c := range []struct {
		o    aspect.Object
		rows string
	}{
		{aspect.Object{Number: 19, Name: "Fortune"}, "1"},
		{aspect.Object{Number: 22, Name: "Ascendant"}, "1"},
		{aspect.Object{Number: 32, Name: "11th Cusp"}, "1"},
		{aspect.Object{Number: 25, Name: "Nadir"}, "1"},
		{aspect.Object{Number: 5, Name: "Mars"}, ""},
	} {
		got, _, _ := KeepSecondEnd(report, c.o)
		if rows := strings.Join(rowNumbers(got), ","); rows != c.rows {
			t.Errorf("%s: rows kept = %q, want %q\n%s", c.o.Name, rows, c.rows, got)
		}
	}
	got, _, _ := KeepSecondEnd(report, aspect.Object{Number: 19, Name: "Fortune"})
	if !strings.Contains(got, "with (Leo) Fortune") || strings.Contains(got, "Fortune (Sag)") {
		t.Errorf("wrong side kept:\n%s", got)
	}
}

var (
	munich = location.PlaceInfo{Name: "Munich", Country: "DE", Lon: 11.5667, Lat: 48.1333, TZ: "Europe/Berlin"}
	bassum = location.PlaceInfo{Name: "Bassum", Country: "DE", Lon: 8.7167, Lat: 52.85, TZ: "Europe/Berlin"}
	// pairBase and pairCursor are the base and the cursor's chart of the live
	// tests, each named in its report header.
	pairBase   = store.AnchorChart{When: time.Date(1995, 9, 23, 16, 0, 0, 0, time.UTC), Place: munich, Label: store.ReportLabel{Name: "Anna"}}
	pairCursor = store.AnchorChart{When: time.Date(1990, 6, 15, 14, 30, 0, 0, time.UTC), Place: bassum, Label: store.ReportLabel{Name: "Bob"}}
)

// rightOfWith is the body name Astrolog prints after "with (Sign) ".
var rightOfWith = regexp.MustCompile(`with\s+[(\[][A-Z][a-z]{2}[)\]]\s+(.+?)\s*-\s+orb:`)

// Live: on the real report of a chart and Now the filter keeps only the rows
// whose RIGHT end (chart 2, the cursor's chart) is the body; on two open
// charts, named cursor first, only those whose LEFT end is.
func TestKeepSecondEndOnTheLiveCrossReports(t *testing.T) {
	requireAstrolog(t)
	crossReport, _, err := CrossBodyRawReport(context.Background(), Hellenistic, pairBase, pairCursor.When, bassum, objVenus)
	if err != nil {
		t.Fatal(err)
	}
	cross := crossReport.Text
	rows := 0
	for _, ln := range strings.Split(keepText(cross, objVenus), "\n") {
		if !aspectRowRE.MatchString(ln) {
			continue
		}
		rows++
		if m := rightOfWith.FindStringSubmatch(ln); m == nil || m[1] != "Venus" {
			t.Errorf("a row whose right end is not Venus survived: %q", ln)
		}
	}
	if rows == 0 {
		t.Errorf("no Venus row at all:\n%s", cross)
	}
	synReport, _, err := SynastryCrossBodyRawReport(context.Background(), Hellenistic, pairBase, pairCursor, objVenus)
	if err != nil {
		t.Fatal(err)
	}
	syn := synReport.Text
	kept, _, _ := KeepFirstEnd(syn, objVenus)
	// The same rows are kept of the list in Astrolog's colours, renumbered
	// the same, the colours kept.
	for _, c := range []struct {
		name string
		keep func(string, aspect.Object) (string, int, int)
		of   astrologstyle.Report
	}{{"KeepSecondEnd", KeepSecondEnd, crossReport}, {"KeepFirstEnd", KeepFirstEnd, synReport}} {
		plain, _, _ := c.keep(c.of.Text, objVenus)
		coloured, _, _ := c.keep(c.of.Colour, objVenus)
		if astrologstyle.StripSGR(coloured) != plain || !strings.Contains(coloured, "\x1b[") {
			t.Errorf("%s on the coloured list is not the plain list in colour:\n%q\n%q", c.name, coloured, plain)
		}
	}
	rows = 0
	for _, ln := range strings.Split(kept, "\n") {
		if !aspectRowRE.MatchString(ln) {
			continue
		}
		rows++
		if m := aspectFirstRow.FindStringSubmatch(ln); m == nil || m[1] != "Venus" {
			t.Errorf("a row whose left end is not Venus survived: %q", ln)
		}
	}
	if rows == 0 || !strings.HasPrefix(syn, "Astrolog 8.00 chart for Bob") {
		t.Errorf("no Venus row, or the cursor's chart is not first:\n%s", syn)
	}
}

// Two open charts are Astrolog's -r0 list with the cursor's chart as chart 1,
// and its rows are turned back: each row's TransitObject is the body Astrolog
// printed left (the cursor's chart), NatalObject the one right (the base). A
// chart and Now are the -rt list with the base as chart 1, the roles as
// Astrolog prints them.
func TestThePairsRowsKeepTheirRoles(t *testing.T) {
	requireAstrolog(t)
	syn, err := SynastryCrossAspects(context.Background(), Hellenistic, pairBase, pairCursor)
	if err != nil {
		t.Fatal(err)
	}
	last := syn.Commands[len(syn.Commands)-1]
	if !strings.Contains(last, " -r0 ") || !strings.HasPrefix(syn.Report, "Astrolog 8.00 chart for Bob") || !strings.Contains(syn.Report, "Chart #2 comparison for Anna") {
		t.Fatalf("the pair of two charts is not -r0 with the cursor's chart first:\n%s", syn.Report)
	}
	checkRoles(t, syn, aspectFirstRow, rightOfWith)

	rt, err := OverlayCrossAspects(context.Background(), Hellenistic, pairBase, pairCursor.When, bassum)
	if err != nil {
		t.Fatal(err)
	}
	if last := rt.Commands[len(rt.Commands)-1]; !strings.Contains(last, " -rt ") || !strings.HasPrefix(rt.Report, "Astrolog 8.00 chart for Anna") {
		t.Fatalf("a chart and Now is not -rt with the chart first:\n%s", rt.Report)
	}
	checkRoles(t, rt, rightOfWith, aspectFirstRow)
}

// checkRoles holds each row's TransitObject to the name the moving side's
// pattern reads off its report row, and NatalObject to the other's.
func checkRoles(t *testing.T, o OverlayAspects, transit, natal *regexp.Regexp) {
	t.Helper()
	var rows []string
	for _, ln := range strings.Split(o.Report, "\n") {
		if aspectRowRE.MatchString(ln) {
			rows = append(rows, ln)
		}
	}
	if len(rows) == 0 || len(rows) != len(o.Aspects) {
		t.Fatalf("%d report rows, %d aspects", len(rows), len(o.Aspects))
	}
	for i, ln := range rows {
		tm, nm := transit.FindStringSubmatch(ln), natal.FindStringSubmatch(ln)
		a := o.Aspects[i]
		if tm == nil || nm == nil || !strings.EqualFold(strings.TrimSpace(tm[1]), strings.TrimSpace(a.TransitObject.Cut(len(tm[1])))) ||
			!strings.EqualFold(strings.TrimSpace(nm[1]), strings.TrimSpace(a.NatalObject.Cut(len(nm[1])))) {
			t.Errorf("row %d %q holds transit %q, natal %q", i+1, ln, a.TransitObject.Name, a.NatalObject.Name)
		}
	}
}

// With a pair of bodies on the lens, the pair's rows are the rows the same pair
// has without it, cut to the bodies each chart shows: no row that the pair
// keeps without the sets is lost, and none outside them stays (old
// pair_bodies_live_test.go).
func TestPairBodiesCutThePairsRowsAndLoseNone(t *testing.T) {
	requireAstrolog(t)
	first, second := []int{1, 3, 4, 5}, []int{1, 2, 6, 7}
	union := []int{1, 2, 3, 4, 5, 6, 7}
	lens := Hellenistic
	lens.Objects = recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: union, Nodes: recipe.NodesTrue}
	whole, err := SynastryCrossAspects(context.Background(), lens, pairBase, pairCursor)
	if err != nil {
		t.Fatal(err)
	}
	lens.Pair = &recipe.PairBodies{First: first, Second: second}
	cut, err := SynastryCrossAspects(context.Background(), lens, pairBase, pairCursor)
	if err != nil {
		t.Fatal(err)
	}
	var want, got [][2]int
	for _, r := range whole.Aspects {
		if slices.Contains(first, r.NatalObject.Number) && slices.Contains(second, r.TransitObject.Number) {
			want = append(want, [2]int{r.NatalObject.Number, r.TransitObject.Number})
		}
	}
	for _, r := range cut.Aspects {
		got = append(got, [2]int{r.NatalObject.Number, r.TransitObject.Number})
	}
	if len(want) == 0 || len(want) == len(whole.Aspects) {
		t.Fatalf("the sets cut %d of %d rows: the test cannot see the cut", len(want), len(whole.Aspects))
	}
	if !slices.Equal(got, want) {
		t.Errorf("rows %v, want the whole run's rows inside the sets %v", got, want)
	}
}

// A point with no speed, a cusp in some house systems, has its sign in angle
// brackets: its row is read as any other, at either end.
func TestKeepsReadASignInAngleBrackets(t *testing.T) {
	const rows = "  1: 3rd Cus <Pis> Con with (Ari) Sun        - orb: +6°23' - power: 12.34\n" +
		"  2:     Sun (Ari) Squ with <Can> 6th Cusp   - orb: +1°02' - power: 10.00\n"
	first, kept, total := KeepFirstEnd(rows, aspect.Object{Number: 0, Name: "Sun"})
	if kept != 1 || total != 2 || strings.Contains(first, "3rd Cus") {
		t.Errorf("first end: %d of %d rows:\n%s", kept, total, first)
	}
	second, kept, total := KeepSecondEnd(rows, aspect.Object{Number: 0, Name: "Sun"})
	if kept != 1 || total != 2 || strings.Contains(second, "6th Cusp") {
		t.Errorf("second end: %d of %d rows:\n%s", kept, total, second)
	}
}
