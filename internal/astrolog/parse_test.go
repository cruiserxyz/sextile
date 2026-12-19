package astrolog

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// Fixture: astrolog -qa 3 21 1985 14:30 0 0:10W 51:30N, the natal cast the day after
// the 1985 vernal equinox at Greenwich (Sun at 0 Aries 55).
// The positions file is the default chart output; the aspects file is the
// same chart with -a appended.

func TestParsePositions(t *testing.T) {
	data := readFixture(t, "natal_1985_positions.txt")
	positions := mustPositions(t, data, defaultSet...)

	// Default astrolog output: the classical ten + North Node + the two
	// angles emitted by default (Ascendant, Midheaven) — thirteen bodies.
	// (Slice B1 stopped dropping Asce/Midh.)
	if got, want := len(positions), 13; got != want {
		t.Fatalf("parsePositions returned %d positions, want %d", got, want)
	}

	// Angles are now first-class (Slice B1): Ascendant in the 1st house,
	// Midheaven in the 10th, per the fixture.
	asc := findPosition(t, positions, objAscendant)
	if asc.House != 1 {
		t.Errorf("Ascendant.House = %d, want 1", asc.House)
	}
	mc := findPosition(t, positions, objMidheaven)
	if mc.House != 10 {
		t.Errorf("Midheaven.House = %d, want 10", mc.House)
	}

	// Sun at 0°Ari55' — vernal-equinox baseline, non-retrograde.
	sun := findPosition(t, positions, objSun)
	const sunWant = 0.0 + 55.0/60.0
	if math.Abs(sun.Longitude-sunWant) > 0.02 {
		t.Errorf("Sun longitude = %v, want ~%v", sun.Longitude, sunWant)
	}
	if sun.Retrograde() {
		t.Error("Sun must not be retrograde")
	}

	// Venus: signed velocity -0.320 — retrograde.
	venus := findPosition(t, positions, objVenus)
	if !venus.Retrograde() {
		t.Errorf("Venus retrograde = false, want true (velocity %v)", venus.Speed)
	}

	// Jupiter in Aquarius — longitude between 300° and 330°.
	jupiter := findPosition(t, positions, objJupiter)
	if jupiter.Longitude < 300 || jupiter.Longitude >= 330 {
		t.Errorf("Jupiter longitude %v, expected in [300, 330) for Aquarius", jupiter.Longitude)
	}

	// Houses: per-body house assignment is location-dependent and is the
	// primary reason a chart visibly differs between cities (geocentric
	// longitudes don't shift with observer location). Astrolog emits the
	// house inline as "[ Nth house]"; the parser must capture it. cp3.
	if sun.House != 8 {
		t.Errorf("Sun.House = %d, want 8 (fixture reports '[ 8th house]')", sun.House)
	}
	moon := findPosition(t, positions, objMoon)
	if moon.House != 8 {
		t.Errorf("Moon.House = %d, want 8 (fixture reports '[ 8th house]')", moon.House)
	}
	merc := findPosition(t, positions, objMercury)
	if merc.House != 9 {
		t.Errorf("Mercury.House = %d, want 9 (fixture reports '[ 9th house]')", merc.House)
	}
}

// TestParsePositions_HouseNumberOrdinals covers the four ordinal-suffix
// variants astrolog emits ("1st", "2nd", "3rd", "Nth") to make sure the
// regex doesn't get fooled by a single one of them.
func TestParsePositions_HouseNumberOrdinals(t *testing.T) {
	fixture := strings.Join([]string{
		"Sun :  0Ari55   - 0:00' (X) [ 1st house] [-] +0.993  -  House cusp  1:  0Ari00",
		"Moon:  2Ari04   - 3:45' (-) [ 2nd house] [-] +11.93  -  House cusp  2:  0Tau00",
		"Merc: 17Ari59   + 2:57' (-) [ 3rd house] [-] +0.421  -  House cusp  3:  0Gem00",
		"Venu: 21Ari02 R + 7:55' (-) [11th house] [-] -0.320  -  House cusp  4:  0Can00",
		"Mars: 15Ari13   - 0:53' (R) [12th house] [-] +1.463  -  House cusp  5:  0Leo00",
	}, "\n")
	positions := mustPositions(t, fixture, 1, 2, 3, 4, 5)
	if len(positions) != 5 {
		t.Fatalf("parsed %d positions, want 5", len(positions))
	}
	want := map[aspect.Object]aspect.House{
		objSun:     1,
		objMoon:    2,
		objMercury: 3,
		objVenus:   11,
		objMars:    12,
	}
	for _, p := range positions {
		if p.House != want[p.Object] {
			t.Errorf("%v.House = %d, want %d", p.Object.Name, p.House, want[p.Object])
		}
	}
}

// the specification rule 2: the Bodies panel recognises a ticked
// plain cusp by its Object (aspect.CuspHouse), whose four-cell cut is the label
// Astrolog prints for the row. Rows captured
// from Astrolog 8.00 (-R0 with the cusp objects toggled on).
func TestParsePositions_PlainCuspObjectLabels(t *testing.T) {
	fixture := strings.Join([]string{
		"2nd :  3Aqu58   + 0:00'     [ 2nd house]     +452.5  -  House cusp  1:  4Cap47",
		"3rd : 13Pis26   + 0:00'     [ 3rd house]     +599.9  -  House cusp  2:  3Aqu58",
		"5th : 19Tau38   + 0:00'     [ 5th house]     +380.1  -  House cusp  3: 13Pis26",
		"6th : 11Gem11   + 0:00'     [ 6th house]     +300.2  -  House cusp  4: 28Ari28",
		"8th :  3Leo58   + 0:00'     [ 8th house]     +452.5  -  House cusp  5: 19Tau38",
		"9th : 13Vir26   + 0:00'     [ 9th house]     +599.9  -  House cusp  6: 11Gem11",
		"11th: 19Sco38   + 0:00'     [11th house]     +380.1  -  House cusp  7:  4Can47",
		"12th: 11Sag11   + 0:00'     [12th house]     +297.5  -  House cusp  8:  3Leo58",
	}, "\n")
	positions := mustPositions(t, fixture, 23, 24, 26, 27, 29, 30, 32, 33)
	want := []string{"2nd", "3rd", "5th", "6th", "8th", "9th", "11th", "12th"}
	if len(positions) != len(want) {
		t.Fatalf("parsed %d rows, want %d", len(positions), len(want))
	}
	for i, p := range positions {
		if p.Object.Cut(4) != want[i] {
			t.Errorf("row %d = %q, want %q", i, p.Object.Cut(4), want[i])
		}
		if _, ok := aspect.CuspHouse(p.Object); !ok {
			t.Errorf("row %d (%+v) is not a house cusp object", i, p.Object)
		}
	}
}

func TestParseAspects(t *testing.T) {
	data := readFixture(t, "natal_1985_positions_aspects.txt")
	aspects := mustAspects(t, data, testRegistry(t))

	// The fixture reports 22 aspects; several involve Ascendant or Midheaven
	// and drop out. Expect at least ten retained aspects between
	// the bodies the fixture's registry lists.
	if got := len(aspects); got < 10 {
		t.Fatalf("parseAspects returned %d aspects, want >= 10", got)
	}

	// The fixture's top-ranked aspect is a Sun-Moon conjunction — the
	// chart was captured at a New Moon by design. Verify it survives
	// canonicalisation through aspect.NewObjectAspect.
	want := aspect.NewObjectAspect(objSun, objMoon, kindOf("Con"), 0)
	var found aspect.Aspect
	var ok bool
	for _, a := range aspects {
		if a.AObject == want.AObject && a.BObject == want.BObject && a.Kind == want.Kind {
			found, ok = a, true
			break
		}
	}
	if !ok {
		t.Fatal("expected a Sun-Moon conjunction in parsed aspects")
	}
	// D1: the aspect power column is parsed (it drives the waterfall sort). The
	// fixture's Sun-Moon conjunction reports "power: 23.99".
	if found.Power < 23.9 || found.Power > 24.1 {
		t.Errorf("Sun-Moon conjunction power = %v, want ~23.99", found.Power)
	}
}

func readFixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return string(data)
}

func findPosition(t *testing.T, ps []aspect.Position, object aspect.Object) aspect.Position {
	t.Helper()
	for _, p := range ps {
		if p.Object == object {
			return p
		}
	}
	t.Fatalf("no Position for %v in %d parsed positions", object.Name, len(ps))
	return aspect.Position{}
}

// TestParseAspects_PhaseMarkers: under -aa Astrolog prints the orb as
// `a`/`s`; the parser reads it into Applying. Plain -a lines (+/- offsets)
// still parse, with Applying false.
func TestParseAspects_PhaseMarkers(t *testing.T) {
	out := mustAspects(t, `
  1:   Venus (Tau) Squ (Leo) Midheaven  - orb: a0:20' - power:  9.51
  2:    Moon (Pis) Tri (Can) Jupiter    - orb: s1:23' - power:  8.68
  3:    Moon (Pis) Sex (Tau) Venus      - orb: +1:38' - power:  8.04
`, testRegistry(t))
	if len(out) != 3 {
		t.Fatalf("parsed %d aspects, want 3 (Midheaven is kept since 2026-10-05)", len(out))
	}
	byKind := map[aspect.AspectKind]aspect.Aspect{}
	for _, a := range out {
		byKind[a.Kind] = a
	}
	if a := byKind[kindOf("Squ")]; !a.Applying || a.AObject != objVenus || a.BObject != objMidheaven {
		t.Errorf("Venus Squ Midheaven marked `a` = %+v, want applying Venus/Midheaven", a)
	}
	if a := byKind[kindOf("Tri")]; a.Applying {
		t.Errorf("Moon Tri Jupiter marked `s` parsed as applying: %+v", a)
	}
	if a := byKind[kindOf("Sex")]; a.Applying {
		t.Errorf("plain +orb line parsed as applying: %+v", a)
	}
	single := mustAspects(t, "  6:     Sun (Gem) Squ (Pis) Moon       - orb: a6:57' - power:  4.99 (Half Moon)\n", testRegistry(t))
	if len(single) != 1 || !single[0].Applying {
		t.Errorf("Sun Squ Moon marked `a` = %+v, want applying", single)
	}
}

// TestParseCrossAspects_PhaseMarkers: the -rt -aa relationship list
// carries the same `a`/`s` marker; roles stay positional.
func TestParseCrossAspects_PhaseMarkers(t *testing.T) {
	out := mustCross(t, `
Chart #2 comparison for Mon Aug 24, 2026 12:00pm (ST Zone 0W)  13:24E 52:31N

  1:    Moon (Pis) Opp with (Vir) Midheaven - orb: a2:18' - power: 11.37
  2:    Moon (Pis) Sex with (Cap) Moon      - orb: s2:05' - power: 11.07
  4: Mercury (Gem) Con with (Gem) Uranus    - orb: a0:22' - power:  8.52
`, testRegistry(t))
	if len(out) != 3 {
		t.Fatalf("parsed %d cross-aspects, want 3", len(out))
	}
	if !out[0].Applying || out[0].PrimaryObject != objMoon || out[0].SecondaryObject != objMidheaven {
		t.Errorf("row 1 = %+v, want natal Moon / transit Midheaven applying", out[0])
	}
	if out[1].Applying {
		t.Errorf("row 2 = %+v, want separating", out[1])
	}
	if !out[2].Applying || out[2].PrimaryObject != objMercury || out[2].SecondaryObject != objUranus || out[2].Power != 8.52 {
		t.Errorf("row 4 = %+v, want natal Mercury / transit Uranus applying, power 8.52", out[2])
	}
}

// parseCusps must recover the chart's house frame from the same stdout
// parsePositions reads — no second invocation, no extra switch.
func TestParseCusps(t *testing.T) {
	cusps := parseCusps(readFixture(t, "natal_1985_positions.txt"))
	if !cusps.Valid() {
		t.Fatalf("parseCusps returned an invalid frame: %v", cusps)
	}
	for i, c := range cusps {
		if c < 0 || c >= 360 {
			t.Errorf("cusp %d out of range: %.4f", i+1, c)
		}
	}
}

// The strongest check available: the frame we parsed, run through
// Cusps.HouseFor, must reproduce the house Astrolog itself printed beside
// every body in the same output. If cusp parsing, longitude reconstruction or
// the boundary rule is wrong, this disagrees with the ephemeris rather than
// merely with our own expectations.
func TestParseCusps_ReproducesAstrologHouseColumn(t *testing.T) {
	out := readFixture(t, "natal_1985_positions.txt")
	cusps := parseCusps(out)
	if !cusps.Valid() {
		t.Fatal("parseCusps returned an invalid frame")
	}
	positions := mustPositions(t, out, defaultSet...)
	if len(positions) == 0 {
		t.Fatal("no positions parsed")
	}
	checked := 0
	for _, p := range positions {
		if !p.House.Valid() {
			continue
		}
		checked++
		if got := cusps.HouseFor(p.Longitude); got != p.House {
			t.Errorf("object %d at %.4f: HouseFor = %d, Astrolog printed %d",
				p.Object.Number, p.Longitude, got, p.House)
		}
	}
	if checked == 0 {
		t.Fatal("no bodies carried a house to check against")
	}
}

// A truncated frame is refused whole: a partial set would place some bodies
// plausibly and others wrongly, with nothing on screen to say which.
func TestParseCusps_PartialFrameRefused(t *testing.T) {
	if got := parseCusps("House cusp  1: 22Leo22\nHouse cusp  2: 11Vir10\n"); got.Valid() {
		t.Errorf("partial frame accepted: %v", got)
	}
}

// findAspect returns the parsed aspect pairing a and b (either order, since
// NewObjectAspect canonicalises by object number) with the given kind.
func findAspect(t *testing.T, got []aspect.Aspect, a, b aspect.Object, kind aspect.AspectKind) aspect.Aspect {
	t.Helper()
	want := aspect.NewObjectAspect(a, b, kind, 0)
	for _, g := range got {
		if g.AObject == want.AObject && g.BObject == want.BObject && g.Kind == kind {
			return g
		}
	}
	t.Fatalf("no %v %v %v aspect in %d parsed aspects", a.Name, kind, b.Name, len(got))
	return aspect.Aspect{}
}

// TestParseAspectsKeepsAnglesLilithAndNodes: a real Astrolog 8 -aa list names
// the angles, Lilith and the nodes in full ("Ascendant", "South Node"); every
// such line used to be dropped, so the Aspects panel never showed an angle.
// Fixture: constructed moment 2461156.0 JD at 13:25E 52:31N, no person.
func TestParseAspectsKeepsAnglesLilithAndNodes(t *testing.T) {
	got := mustAspects(t, readFixture(t, "aspects_angles_lilith_nodes.txt"), testRegistry(t))
	if len(got) != 26 {
		t.Fatalf("parsed %d aspects, want all 26 lines of the fixture", len(got))
	}
	cases := []struct {
		a, b     aspect.Object
		kind     aspect.AspectKind
		orb      float64
		applying bool
	}{
		{objUranus, objAscendant, kindOf("Squ"), 9.0 / 60, false},
		{objMoon, objMidheaven, kindOf("Squ"), 3 + 24.0/60, true},
		{objLilith, objNadir, kindOf("Con"), 23.0 / 60, false},
		{objSun, objSouthNode, kindOf("Tri"), 2 + 3.0/60, true},
		{objJupiter, objLilith, kindOf("Tri"), 48.0 / 60, false},
	}
	for _, c := range cases {
		g := findAspect(t, got, c.a, c.b, c.kind)
		if math.Abs(float64(g.Orb)-c.orb) > 1e-9 || g.Applying != c.applying {
			t.Errorf("%v %v %v = orb %v applying %v, want orb %v applying %v",
				c.a.Name, c.kind, c.b.Name, g.Orb, g.Applying, c.orb, c.applying)
		}
	}
}

// TestParseAspectsKeepsGlyphlessBodies: an object Sextile has no glyph for
// (Ceres, Vertex, East Point) is kept with its own Object, on the side it was
// printed. Fixture adds objects 12, 20 and 21 to the same moment.
func TestParseAspectsKeepsGlyphlessBodies(t *testing.T) {
	got := mustAspects(t, readFixture(t, "aspects_glyphless.txt"), testRegistry(t))
	byPair := func(a, b string) (aspect.Aspect, bool) {
		for _, g := range got {
			if (g.AObject.Name == a && g.BObject.Name == b) || (g.AObject.Name == b && g.BObject.Name == a) {
				return g, true
			}
		}
		return aspect.Aspect{}, false
	}
	// Ceres (Tau) Con (Tau) Midheaven: Ceres (12) comes before the Midheaven
	// (31), as printed; the label stays with the body that was printed as Ceres.
	withKind := func(a, b string, kind aspect.AspectKind) aspect.Aspect {
		t.Helper()
		for _, g := range got {
			if g.Kind == kind && ((g.AObject.Name == a && g.BObject.Name == b) || (g.AObject.Name == b && g.BObject.Name == a)) {
				return g
			}
		}
		t.Fatalf("no %s %v %s aspect in %d parsed aspects", a, kind, b, len(got))
		return aspect.Aspect{}
	}
	g := withKind("Ceres", "Midheaven", kindOf("Con"))
	if g.AObject.Name != "Ceres" || g.BObject != objMidheaven {
		t.Errorf("Ceres/Midheaven = %+v, want A the Ceres object, B Midheaven", g)
	}
	if g.Orb < 3 || g.Orb > 3.1 || g.Applying {
		t.Errorf("Ceres/Midheaven orb %v applying %v, want 3:05 separating", g.Orb, g.Applying)
	}
	// Chiron (Ari) Squ (Cap) Vertex: Chiron (11) comes before Vertex (20), as
	// printed; each side keeps its own Object.
	g = withKind("Chiron", "Vertex", kindOf("Squ"))
	if g.AObject != objChiron || g.BObject.Name != "Vertex" {
		t.Errorf("Chiron/Vertex = %+v, want Chiron on A and the Vertex object on B", g)
	}
	// Two glyphless bodies, one a two-word name that abuts nothing.
	g, ok := byPair("Ceres", "East Point")
	if !ok {
		t.Fatalf("Ceres/East Point missing: %+v ok=%v", g, ok)
	}
	if g.AObject.Name != "Ceres" || g.BObject.Name != "East Point" {
		t.Errorf("both-unknown sides = %q/%q, want printed order Ceres/East Point", g.AObject.Name, g.BObject.Name)
	}
	if len(got) != 36 {
		t.Errorf("parsed %d aspects, want every line of the fixture (36)", len(got))
	}
}

// TestCrossAspectsKeepGlyphlessBodies: the -r0 parser keeps an object with no
// glyph by its printed name, left (Primary) and right (Secondary) as printed.
func TestCrossAspectsKeepGlyphlessBodies(t *testing.T) {
	got := mustCross(t, readFixture(t, "cross_glyphless.txt"), testRegistry(t))
	var vertexLeft, ceresRight, ceresLeft, eastRight bool
	for _, c := range got {
		switch {
		case c.PrimaryObject.Name == "Vertex" && c.SecondaryObject == objSun && c.Kind == kindOf("Tri"):
			vertexLeft = true
		case c.SecondaryObject.Name == "Ceres" && c.PrimaryObject == objMars && c.Kind == kindOf("Squ"):
			ceresRight = true
		case c.PrimaryObject.Name == "Ceres" && c.SecondaryObject == objJupiter && c.Kind == kindOf("Squ"):
			ceresLeft = true
		case c.SecondaryObject.Name == "East Point" && c.PrimaryObject == objSaturn && c.Kind == kindOf("Squ"):
			eastRight = true
		}
	}
	if !vertexLeft || !ceresRight || !ceresLeft || !eastRight {
		t.Errorf("vertexLeft=%v ceresRight=%v ceresLeft=%v eastRight=%v, want all true", vertexLeft, ceresRight, ceresLeft, eastRight)
	}
	if err := checkCrossAspectSanity(readFixture(t, "cross_glyphless.txt")); err != nil {
		t.Errorf("sanity check on the fixture: %v", err)
	}
	lines := 0
	for _, l := range strings.Split(readFixture(t, "cross_glyphless.txt"), "\n") {
		if crossAspectLinePat.MatchString(l) {
			lines++
		}
	}
	if len(got) != lines {
		t.Errorf("parsed %d of %d aspect lines", len(got), lines)
	}
}

// TestPositionsKeepNegativeZero: a `-v0` row at Astrolog's station minute reads
// `R … -0.000`; the parser keeps the sign bit so the position is retrograde,
// and `+0.000` stays direct (the specification C11).
func TestPositionsKeepNegativeZero(t *testing.T) {
	fixture := strings.Join([]string{
		"Merc: 17Sco22 R - 3:07' (-) [ 3rd house] [R] -0.000  -  House cusp  3:  5Sco49",
		"Venu:  5Sco18   - 7:26' (d) [ 2nd house] [R] +0.000  -  House cusp  4: 11Sag06",
	}, "\n")
	positions := mustPositions(t, fixture, 3, 4)
	if len(positions) != 2 {
		t.Fatalf("parsed %d positions, want 2", len(positions))
	}
	if !findPosition(t, positions, objMercury).Retrograde() {
		t.Error("Mercury at -0.000 is not retrograde; Astrolog printed R")
	}
	if findPosition(t, positions, objVenus).Retrograde() {
		t.Error("Venus at +0.000 is retrograde; Astrolog printed no R")
	}
}

// A Whole Sign chart has twelve cusps, one of them at 0Ari00, and the
// frame is kept, tropical and sidereal.
func TestWholeSignChartKeepsItsCusps(t *testing.T) {
	needAstrolog(t)
	for name, z := range map[string]recipe.Zodiac{"tropical": recipe.Tropical, "sidereal": recipe.Sidereal} {
		t.Run(name, func(t *testing.T) {
			zero := 0
			for h := 0; h < 24; h += 3 {
				src := recipe.MomentAtPlace{JD: 2451623.5 + float64(h)/24, Lon: 4.9, Lat: 52.37}
				spec := fixtureSpec(t, src, recipe.WholeSign, z)
				out, err := ComputeChartPositionsOnly(context.Background(), spec)
				if err != nil {
					t.Fatal(err)
				}
				if !out.Cusps.Valid() {
					t.Errorf("hour %d: the Whole Sign frame was discarded: %v", h, out.Cusps)
					continue
				}
				if slices.Contains(out.Cusps[:], 0) {
					zero++
				}
			}
			if zero == 0 {
				t.Error("no cast had a cusp at 0Ari00, so the case was not exercised")
			}
		})
	}
}

// cuspRows is Astrolog's twelve cusp rows of a Whole Sign chart whose first
// house is Aries, so cusp 1 is 0Ari00.
func cuspRows() string {
	var rows strings.Builder
	signs := []string{"Ari", "Tau", "Gem", "Can", "Leo", "Vir", "Lib", "Sco", "Sag", "Cap", "Aqu", "Pis"}
	for i, s := range signs {
		rows.WriteString("Sun :  0Ari55   + 0:00' (X) [ 1st house] [X] +0.992  -  House cusp " + fmt.Sprintf("%2d", i+1) + ":  0" + s + "00\n")
	}
	return rows.String()
}

// A 0Ari00 cusp listed once keeps the frame.
func TestCuspAtZeroAriesIsKept(t *testing.T) {
	if !parseCusps(cuspRows()).Valid() {
		t.Error("a single listing with 0Ari00 as cusp 1 was discarded")
	}
}

// The same twelve rows printed twice. No call of the
// package prints a frame twice today; this shows what the parser would do.
func TestCuspRowsPrintedTwiceCountOnce(t *testing.T) {
	if !parseCusps(cuspRows() + cuspRows()).Valid() {
		t.Error("the same frame printed twice was discarded (0Ari00 counted twice)")
	}
}
