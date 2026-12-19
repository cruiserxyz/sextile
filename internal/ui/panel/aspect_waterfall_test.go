package panel

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/astrologstyle"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// The waterfall's cells, ported from the old screen's aspect_waterfall_test.go,
// aspect_letters_cell_test.go and aspect_cusp_glyph_test.go.

// style is a launch's two axes, colour and ASCII.
type style struct{ colour, ascii bool }

func (s style) UseColor() bool                  { return s.colour }
func (s style) UseASCII() bool                  { return s.ascii }
func (s style) FocusColour() lipgloss.Color     { return "" }
func (s style) CursorRowColour() lipgloss.Color { return "" }

var (
	plain      = style{}
	colour     = style{colour: true}
	accessible = style{ascii: true}
)

// The objects these tests name, as the registry the fixtures were captured
// from (internal/astrolog/testdata/ho-all.txt) numbers and names them.
var (
	objSun        = aspect.Object{Number: 1, Name: "Sun"}
	objMoon       = aspect.Object{Number: 2, Name: "Moon"}
	objMercury    = aspect.Object{Number: 3, Name: "Mercury"}
	objVenus      = aspect.Object{Number: 4, Name: "Venus"}
	objMars       = aspect.Object{Number: 5, Name: "Mars"}
	objJupiter    = aspect.Object{Number: 6, Name: "Jupiter"}
	objSaturn     = aspect.Object{Number: 7, Name: "Saturn"}
	objAscendant  = aspect.Object{Number: 22, Name: "Ascendant"}
	objNadir      = aspect.Object{Number: 25, Name: "Nadir"}
	objDescendant = aspect.Object{Number: 28, Name: "Descendant"}
	objMidheaven  = aspect.Object{Number: 31, Name: "Midheaven"}
)

var (
	fixturesOnce sync.Once
	fixtureObjs  []aspect.RegistryObject
	fixtureAsps  aspect.AspectRegistry
	fixturesErr  error
)

// fixtures reads the registries the fixtures were captured from: `astrolog
// -HO` and `astrolog -HA` of Astrolog 8.00.
func fixtures() ([]aspect.RegistryObject, aspect.AspectRegistry, error) {
	fixturesOnce.Do(func() {
		b, err := os.ReadFile("../../astrolog/testdata/ho-all.txt")
		if err != nil {
			fixturesErr = err
			return
		}
		if fixtureObjs, err = astrolog.ParseObjectRegistry(string(b)); err != nil {
			fixturesErr = err
			return
		}
		if b, err = os.ReadFile("../../astrolog/testdata/ha-default.txt"); err != nil {
			fixturesErr = err
			return
		}
		rows, err := astrolog.ParseAspectRegistry(string(b))
		fixtureAsps, fixturesErr = aspect.NewAspectRegistry(rows), err
	})
	return fixtureObjs, fixtureAsps, fixturesErr
}

// kindOf is the fixture registry's aspect for three letters.
func kindOf(abbrev string) aspect.AspectKind {
	_, reg, err := fixtures()
	if err != nil {
		panic(err)
	}
	row, ok := reg.ByAbbrev(abbrev)
	if !ok {
		panic("no aspect " + abbrev + " in the fixture registry")
	}
	return row.Kind
}

// fixtureObject is Astrolog's object number n in the fixture registry.
func fixtureObject(t *testing.T, n int) aspect.Object {
	t.Helper()
	objs, _, err := fixtures()
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range objs {
		if o.Number == n {
			return o.Object
		}
	}
	t.Fatalf("object %d is not in the fixture registry", n)
	return aspect.Object{}
}

func waterfall(aspects []aspect.Aspect, innerWidth, innerHeight int) string {
	return renderAspectWaterfall(aspects, nil, nil, innerWidth, innerHeight, plain, EnteredMark{}, nil)
}

func crossWaterfall(aspects []question.OverlayAspect, innerWidth, innerHeight int) string {
	return renderCrossAspectWaterfall(aspects, nil, nil, innerWidth, innerHeight, plain, true, EnteredMark{}, nil)
}

// entry is one cell of a list that holds only a.
func entry(a aspect.Aspect, st astrologstyle.AspectStyle, cfg style) string {
	return formatAspectEntryCells(a, st, nil, cfg, sideCells(a.AObject, cfg), orbRoom(a.BObject, a.Orb, cfg), "")
}

func crossEntry(a question.OverlayAspect) string {
	return formatCrossAspectEntryCells(a, astrologstyle.AspectStyle{}, nil, plain, true, 1, orbRoom(a.NatalObject, a.Orb, plain), "")
}

// Aspects are sorted by power descending and laid out column-major (highest
// power fills column 0 top-down).
func TestAspectWaterfallPowerSortColumnMajor(t *testing.T) {
	mk := func(b aspect.Object, k aspect.AspectKind, pow float64) aspect.Aspect {
		a := aspect.NewObjectAspect(objSun, b, k, aspect.Orb(1))
		a.Power = pow
		return a
	}
	aspects := []aspect.Aspect{
		mk(objJupiter, kindOf("Sex"), 1), // ☉ ⚹ ♃  (lowest)
		mk(objMoon, kindOf("Con"), 4),    // ☉ ☌ ☽  (highest)
		mk(objVenus, kindOf("Tri"), 2),   // ☉ △ ♀
		mk(objMars, kindOf("Squ"), 3),    // ☉ □ ♂
	}
	// innerWidth 31 → 2 columns; innerHeight 2 → 2 rows. Column-major fill:
	// col0 = [pow4, pow3], col1 = [pow2, pow1].
	out := waterfall(aspects, 31, 2)
	lines := strings.Split(out, "\n")
	if len(lines) != 2 {
		t.Fatalf("got %d lines, want 2:\n%s", len(lines), out)
	}
	if !strings.HasPrefix(lines[0], "☉ ☌ ☽") {
		t.Errorf("line0 must start with the highest-power aspect, got %q", lines[0])
	}
	if !strings.Contains(lines[0], "△") {
		t.Errorf("line0 col1 should hold the pow-2 trine, got %q", lines[0])
	}
	if !strings.Contains(lines[1], "□") || !strings.Contains(lines[1], "⚹") {
		t.Errorf("line1 should hold pow-3 square (col0) and pow-1 sextile (col1), got %q", lines[1])
	}
}

// Every entry is exactly AspectColWidth display cells; an orb of 10° or more
// drops the space before "(" yet still fits.
func TestFormatAspectEntryWidth(t *testing.T) {
	small := aspect.NewObjectAspect(objSun, objSaturn, kindOf("Squ"), aspect.Orb(1.55))
	if w := ansi.StringWidth(entry(small, astrologstyle.AspectStyle{}, plain)); w != AspectColWidth {
		t.Errorf("entry width = %d, want %d", w, AspectColWidth)
	}
	big := aspect.NewObjectAspect(objSun, objSaturn, kindOf("Squ"), aspect.Orb(12.5))
	eb := entry(big, astrologstyle.AspectStyle{}, plain)
	if w := ansi.StringWidth(eb); w != AspectColWidth {
		t.Errorf("wide-orb entry width = %d, want %d (%q)", w, AspectColWidth, eb)
	}
	if strings.Contains(eb, " (") {
		t.Errorf("orb>=10 entry should drop the space before '(', got %q", eb)
	}
}

// The A/S suffix in the parentheses follows the Applying flag.
func TestFormatAspectEntryApplyingSuffix(t *testing.T) {
	applying := aspect.NewObjectAspect(objSun, objMoon, kindOf("Squ"), aspect.Orb(1))
	applying.Applying = true
	if e := entry(applying, astrologstyle.AspectStyle{}, plain); !strings.Contains(e, "'A)") {
		t.Errorf("applying aspect should show \"'A)\", got %q", e)
	}
	if e := entry(aspect.NewObjectAspect(objSun, objMoon, kindOf("Squ"), aspect.Orb(1)), astrologstyle.AspectStyle{}, plain); !strings.Contains(e, "'S)") {
		t.Errorf("separating aspect should show \"'S)\", got %q", e)
	}
}

// Narrow widths reduce the column count, and a grid that cannot hold every
// aspect drops the lowest-power ones.
func TestAspectWaterfallWidthDegradationAndOverflow(t *testing.T) {
	var aspects []aspect.Aspect
	for i := 0; i < 20; i++ {
		a := aspect.NewObjectAspect(objSun, objMoon, kindOf("Con"), aspect.Orb(1))
		a.Power = float64(20 - i)
		aspects = append(aspects, a)
	}
	// Narrow: innerWidth 15 → 1 column, innerHeight 3 → only 3 rows shown.
	narrow := strings.Split(waterfall(aspects, 15, 3), "\n")
	if len(narrow) != 3 {
		t.Fatalf("narrow waterfall: %d lines, want 3", len(narrow))
	}
	// Wide: innerWidth 64 → 4 columns × 4 rows = 16 cells; 20 aspects → 4 drop.
	wide := waterfall(aspects, 64, 4)
	if n := strings.Count(wide, "☌"); n != 16 {
		t.Errorf("wide grid should show 16 of 20 aspects (lowest 4 dropped), got %d", n)
	}
}

func TestAspectWaterfallUsesAstrologSpansWithoutChangingWidth(t *testing.T) {
	a := aspect.NewObjectAspect(objSun, objMoon, kindOf("Squ"), aspect.Orb(1.5))
	styles := astrologstyle.Aspects{
		{First: objSun, Second: objMoon, Kind: kindOf("Squ")}: {
			First: "\x1b[1;31m", Kind: "\x1b[1;34m", Second: "\x1b[1;32m",
		},
	}
	st := styles[astrologstyle.AspectIdentity{First: objSun, Second: objMoon, Kind: kindOf("Squ")}]
	plainCell := entry(a, st, plain)
	colored := entry(a, st, colour)

	if strings.Contains(plainCell, "\x1b[") {
		t.Fatalf("no-color waterfall emitted ANSI: %q", plainCell)
	}
	for _, want := range []string{"\x1b[91m☉\x1b[0m", "\x1b[94m□\x1b[0m", "\x1b[92m☽\x1b[0m"} {
		if !strings.Contains(colored, want) {
			t.Errorf("colored waterfall %q missing exact normalized Astrolog span %q", colored, want)
		}
	}
	if astrologstyle.StripSGR(colored) != plainCell {
		t.Fatalf("color changed aspect text/alignment: colored=%q plain=%q", colored, plainCell)
	}
	if ansi.StringWidth(colored) != AspectColWidth {
		t.Fatalf("colored width = %d, want %d", ansi.StringWidth(colored), AspectColWidth)
	}
}

func TestCrossAspectWaterfallMapsPrimarySecondaryStylesToDisplayRoles(t *testing.T) {
	a := question.OverlayAspect{TransitObject: objMars, NatalObject: objMoon, Kind: kindOf("Sex"), Orb: 1}
	styles := astrologstyle.Aspects{
		// Astrolog -r0 order is primary/natal Moon, secondary/transit Mars.
		{First: objMoon, Second: objMars, Kind: kindOf("Sex")}: {
			First: "\x1b[1;34m", Kind: "\x1b[1;36m", Second: "\x1b[1;31m",
		},
	}
	got := renderCrossAspectWaterfall([]question.OverlayAspect{a}, styles, nil, AspectColWidth, 1, colour, true, EnteredMark{}, nil)
	for _, want := range []string{"\x1b[91m♂\x1b[0m", "\x1b[96m⚹\x1b[0m", "\x1b[94m☽\x1b[0m"} {
		if !strings.Contains(got, want) {
			t.Errorf("cross waterfall %q missing role-mapped span %q", got, want)
		}
	}
	// The cell reads like the tab and the Timeline's transit row: the transit
	// side (the chart under the cursor) left, the natal side right, each in its
	// own colour.
	if strings.Index(got, "\x1b[91m♂") > strings.Index(got, "\x1b[94m☽") {
		t.Errorf("cross cell prints natal before transit: %q", got)
	}
	if p := crossWaterfall([]question.OverlayAspect{a}, AspectColWidth, 1); !strings.HasPrefix(p, "♂ ⚹ ☽") {
		t.Errorf("plain cross cell = %q, want transit-left %q", p, "♂ ⚹ ☽")
	}
}

// A side with no glyph is drawn as the placeholder in both cells, never as a
// question mark.
func TestAspectCellDrawsAPlaceholderForGlyphlessBodies(t *testing.T) {
	single := aspect.NewObjectAspect(fixtureObject(t, 12), fixtureObject(t, 1), kindOf("Tri"), aspect.Orb(1.5))
	cell := entry(single, astrologstyle.AspectStyle{}, plain)
	// Astrolog's number order puts the Sun (1) before object 12.
	if !strings.HasPrefix(cell, "☉ △ ·") || strings.Contains(cell, "?") {
		t.Errorf("single cell = %q, want Sun trine placeholder and no question mark", cell)
	}
	both := entry(aspect.NewObjectAspect(fixtureObject(t, 12), fixtureObject(t, 20), kindOf("Squ"), aspect.Orb(2)), astrologstyle.AspectStyle{}, plain)
	if !strings.HasPrefix(both, "· □ ·") || strings.Contains(both, "?") {
		t.Errorf("two-placeholder cell = %q, want '· □ ·'", both)
	}
	cross := crossEntry(question.OverlayAspect{
		NatalObject: fixtureObject(t, 20), TransitObject: objMoon,
		Kind: kindOf("Opp"), Orb: aspect.Orb(1),
	})
	if !strings.HasPrefix(cross, "☽ ☍ ·") || strings.Contains(cross, "?") {
		t.Errorf("cross cell = %q, want the transiting Moon opposition placeholder and no question mark", cross)
	}
}

// A glyph a terminal may draw wide keeps its room before a 10° orb: on the
// right of a cell it is not glued to "(", and its list's columns grow by one
// cell. Next to any other glyph the orb still sits flush.
func TestATenDegreeOrbLeavesRoomAfterAWideGlyph(t *testing.T) {
	orb := aspect.Orb(10 + 11.0/60)
	cross := crossWaterfall([]question.OverlayAspect{{TransitObject: objSaturn, NatalObject: objMars, Kind: kindOf("Opp"), Orb: orb}}, 40, 1)
	if !strings.HasPrefix(cross, "♄ ☍ ♂ (10°11'") {
		t.Errorf("cross cell = %q, want Mars keeping its space before the 10° orb", cross)
	}
	own := waterfall([]aspect.Aspect{aspect.NewObjectAspect(objSun, objVenus, kindOf("Opp"), orb)}, 40, 1)
	if !strings.HasPrefix(own, "☉ ☍ ♀ (10°11'") {
		t.Errorf("own cell = %q, want Venus keeping its space before the 10° orb", own)
	}
	flush := crossWaterfall([]question.OverlayAspect{{TransitObject: objMars, NatalObject: objSaturn, Kind: kindOf("Opp"), Orb: orb}}, 40, 1)
	if !strings.HasPrefix(flush, "♂ ☍ ♄(10°11'") {
		t.Errorf("cross cell = %q, want the orb flush on Saturn as before", flush)
	}
}

func septileAt(a, b aspect.Object) aspect.Aspect {
	return aspect.NewObjectAspect(a, b, kindOf("Sep"), aspect.Orb(float64(20)/60.0))
}

// An aspect without a glyph shows its text, never a dot (decision 0064): the
// first glyph, the three letters, the second glyph, no spaces, then the orb as
// every cell draws it; the letters carry Astrolog's colour of the aspect. Its
// cell is as wide as any other.
func TestAspectWithoutAGlyphIsDrawnByItsLetters(t *testing.T) {
	st := astrologstyle.AspectStyle{First: "\x1b[1;31m", Kind: "\x1b[1;36m", Second: "\x1b[1;32m"}
	if HasGlyph(kindOf("Sep")) {
		t.Fatal("fixture: the Septile has a glyph")
	}
	for _, tc := range []struct {
		a, b aspect.Object
		want string
	}{
		{objMercury, objSaturn, "☿Sep♄ (0°20'S)"},
		{objSun, objSaturn, "☉Sep♄ (0°20'S)"},
	} {
		sep := septileAt(tc.a, tc.b)
		got := strings.TrimSpace(entry(sep, astrologstyle.AspectStyle{}, plain))
		if got != tc.want || strings.Contains(got, PlaceholderGlyph) {
			t.Errorf("single list: %q, want %q", got, tc.want)
		}
		coloured := entry(sep, st, colour)
		if !strings.Contains(coloured, "\x1b[96mSep\x1b[0m") {
			t.Errorf("the letters are not in Astrolog's colour: %q", coloured)
		}
		if astrologstyle.StripSGR(coloured) != entry(sep, st, plain) {
			t.Errorf("colour changed the cell's text or width")
		}
		if w := ansi.StringWidth(coloured); w != AspectColWidth {
			t.Errorf("the cell is %d wide, want %d", w, AspectColWidth)
		}
	}
	cross := question.OverlayAspect{TransitObject: objSun, NatalObject: objMercury, Kind: kindOf("Sep"), Orb: aspect.Orb(20.0 / 60)}
	if got := strings.TrimSpace(crossEntry(cross)); !strings.HasPrefix(got, "☉Sep☿ (0°") || strings.Contains(got, PlaceholderGlyph) {
		t.Errorf("pair tab: %q, want the sides and the letters with no space", got)
	}
	// A classical aspect keeps its glyph.
	sq := aspect.NewObjectAspect(objSun, objSaturn, kindOf("Squ"), aspect.Orb(1.55))
	if got := entry(sq, astrologstyle.AspectStyle{}, plain); !strings.HasPrefix(got, "☉ □ ♄") {
		t.Errorf("a classical aspect lost its glyph: %q", got)
	}
}

// The column widths never depend on what is shown: a glyph-less cell measures
// as a classical cell does, and a list that holds a Septile needs the same
// width as one that does not.
func TestAspectColumnsDoNotDependOnWhichAspectsAreShown(t *testing.T) {
	sunSat := aspect.NewObjectAspect(objSun, objSaturn, kindOf("Squ"), aspect.Orb(1.55))
	sep := septileAt(objMercury, objSaturn)
	for name, cfg := range map[string]style{"colour": colour, "plain": plain, "accessible": accessible} {
		bag := AspectsBag{Rows: []aspect.Aspect{sep}}
		square := AspectsBag{Rows: []aspect.Aspect{sunSat}}
		if a, b := ansi.StringWidth(RenderAspectsTabRows(bag, 40, 1, cfg)), ansi.StringWidth(RenderAspectsTabRows(square, 40, 1, cfg)); a != b {
			t.Errorf("%s: a Septile cell is %d wide, a Square cell %d", name, a, b)
		}
		if w := ansi.StringWidth(entry(sep, astrologstyle.AspectStyle{}, cfg)); w != entryWidth(sideCells(objSaturn, cfg), cfg) {
			t.Errorf("%s: the cell is %d cells, want the list's width", name, w)
		}
	}
	wide := func(rows ...aspect.Aspect) int {
		out := ansi.Strip(RenderAspectsTabRows(AspectsBag{Rows: rows}, 31, 2, plain))
		w := 0
		for _, l := range strings.Split(out, "\n") {
			w = max(w, ansi.StringWidth(strings.TrimRight(l, " ")))
		}
		return w
	}
	if a, b := wide(sunSat), wide(sunSat, sep); a != b {
		t.Errorf("the panel's text is %d wide without the Septile and %d with it", a, b)
	}
}

func cuspSide(t *testing.T, n int) aspect.Aspect {
	return aspect.Aspect{AObject: objMoon, BObject: fixtureObject(t, n), Kind: kindOf("Con"), Orb: 1.5, Power: 9}
}

// A plain cusp point shows its house number; any other object without a
// glyph keeps the placeholder.
func TestAspectCuspShowsItsHouseNumber(t *testing.T) {
	for _, tc := range []struct {
		obj  int
		want string
	}{
		{23, "☽ ☌ 2 "},
		{27, "☽ ☌ 6 "},
		{33, "☽ ☌ 12"},
		{32, "☽ ☌ 11"},
	} {
		got := waterfall([]aspect.Aspect{cuspSide(t, tc.obj)}, 40, 1)
		if !strings.Contains(got, tc.want) || strings.Contains(got, PlaceholderGlyph) {
			t.Errorf("object %d: got %q, want it to contain %q and no %q", tc.obj, got, tc.want, PlaceholderGlyph)
		}
	}
	if got := waterfall([]aspect.Aspect{cuspSide(t, 20)}, 40, 1); !strings.Contains(got, PlaceholderGlyph) {
		t.Errorf("Vertex: got %q, want the placeholder", got)
	}
	a := question.OverlayAspect{NatalObject: fixtureObject(t, 32), TransitObject: objMars, Kind: kindOf("Con"), Orb: 1, Power: 5}
	if got := crossWaterfall([]question.OverlayAspect{a}, 40, 1); !strings.HasPrefix(got, " ♂ ☌ 11") {
		t.Errorf("got %q, want the transiting Mars first (in the cusp number's two cells), then the natal cusp's number", got)
	}
}

// Each side's glyph grows to two cells only when the list holds a cusp 11 or
// 12, and the aspect symbols stay in one column.
func TestAspectCuspWidensTheGlyphCellsOnlyForTwoDigits(t *testing.T) {
	square := aspect.Aspect{AObject: objSun, BObject: objMars, Kind: kindOf("Squ"), Orb: 2, Power: 5}
	kindCol := func(row string) int { return ansi.StringWidth(row[:strings.IndexAny(row, "□☌")]) }

	got := strings.Split(waterfall([]aspect.Aspect{square, cuspSide(t, 23)}, AspectColWidth, 2), "\n")
	if len(got) != 2 || kindCol(got[0]) != 2 || kindCol(got[1]) != 2 {
		t.Errorf("one-cell rows changed: %q", got)
	}
	for _, row := range got {
		if strings.HasPrefix(row, " ") {
			t.Errorf("a one-cell glyph was padded: %q", row)
		}
	}
	got = strings.Split(waterfall([]aspect.Aspect{square, cuspSide(t, 33)}, AspectColWidth+2, 2), "\n")
	if len(got) != 2 {
		t.Fatalf("want two rows, got %q", got)
	}
	for _, row := range got {
		if w := ansi.StringWidth(row); w > AspectColWidth+2 {
			t.Errorf("row %q is %d cells, want at most %d", row, w, AspectColWidth+2)
		}
	}
	if joined := strings.Join(got, "\n"); !strings.Contains(joined, " ☽ ☌ 12") || !strings.Contains(joined, " ☉ □ ♂ ") {
		t.Errorf("cells not two wide: %q", got)
	}
	if kindCol(got[0]) != kindCol(got[1]) || kindCol(got[0]) != 3 {
		t.Errorf("aspect symbols not in one column: %q", got)
	}
}

// A user's sign replaces the aspect's mark: one or two cells stand between
// spaces as a glyph does, three fill the cell as Astrolog's letters do.
func TestAUsersSignIsTheAspectsMark(t *testing.T) {
	qui := aspect.AspectKind{Index: 9, Name: "Quintile", Abbrev: "Qui"}
	sun, moon := aspect.Object{Name: "Sun"}, aspect.Object{Name: "Moon"}
	a := aspect.Aspect{AObject: sun, BObject: moon, Kind: qui, Orb: 1}
	for _, c := range []struct{ sign, want string }{
		{"5", BodyGlyph(sun) + " 5 " + BodyGlyph(moon)},
		{"Q5", BodyGlyph(sun) + " Q5 " + BodyGlyph(moon)},
		{"Qnt", BodyGlyph(sun) + "Qnt" + BodyGlyph(moon)},
	} {
		got := formatAspectEntryCells(a, astrologstyle.AspectStyle{}, map[string]string{"Quintile": c.sign}, plain, 1, 0, "")
		if !strings.HasPrefix(got, c.want) {
			t.Errorf("sign %q: %q, want it to start %q", c.sign, got, c.want)
		}
	}
	if got := formatAspectEntryCells(a, astrologstyle.AspectStyle{}, nil, plain, 1, 0, ""); !strings.HasPrefix(got, BodyGlyph(sun)+" Q ") {
		t.Errorf("without a sign Quintile keeps Sextile's glyph: %q", got)
	}
}

// Every whole minute Astrolog prints is the minute a cell shows, the orb held
// as the fraction of a degree the list's parser makes of it.
func TestAnOrbIsDrawnAsAstrologPrintsIt(t *testing.T) {
	for deg := range 15 {
		for minute := range 60 {
			want := fmt.Sprintf("(%d°%02d'A)", deg, minute)
			if got := orbFigure(aspect.Orb(float64(deg)+float64(minute)/60.0), "A"); got != want {
				t.Errorf("%d:%02d is drawn %s", deg, minute, got)
			}
		}
	}
}
