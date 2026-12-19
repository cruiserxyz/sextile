package screen

import (
	"context"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/astrologstyle"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// The Aspects panel, its own tab and its pair tabs, ported from the old
// screen's aspect_waterfall_test.go, aspects_pairs_cursor_test.go,
// scene_swap_test.go and the Aspects part of tabs_test.go: the screen is
// started on a real session, driven by its keys, and every list is checked
// against a cast of its own by the real Astrolog.

// aspectsDrawn is the Aspects panel as drawn, colours stripped: its title
// line and the rows inside its border, trailing blanks cut.
func aspectsDrawn(t *testing.T, m Model) (title string, rows []string) {
	t.Helper()
	lay := m.layout()
	r, ok := lay.rects[PanelAspects]
	if !ok || r.h < 3 || lay.folded[PanelAspects] {
		t.Fatalf("the Aspects panel is not open: %+v", r)
	}
	lines := strings.Split(m.View(), "\n")
	title = ansi.Strip(ansi.Cut(lines[r.y], r.x, r.x+r.w))
	for _, ln := range lines[r.y+1 : r.y+r.h-1] {
		rows = append(rows, strings.TrimRight(ansi.Strip(ansi.Cut(ln, r.x+1, r.x+r.w-1)), " "))
	}
	return title, rows
}

// rowsOf is a body as the panel's rows: n of them, colours stripped,
// trailing blanks cut.
func rowsOf(body string, n int) []string {
	lines := strings.Split(ansi.Strip(body), "\n")
	out := make([]string, n)
	for i := range out {
		if i < len(lines) {
			out[i] = strings.TrimRight(lines[i], " ")
		}
	}
	return out
}

// innerSize is the Aspects panel's inside.
func innerSize(m Model) (w, h int) {
	r := m.layout().rects[PanelAspects]
	return r.w - 2, r.h - 2
}

// ownListOf is the chart's own list drawn by the panel's renderer from a cast
// of its own, at the panel's size.
func ownListOf(t *testing.T, m Model, r question.Result) []string {
	t.Helper()
	if len(r.Aspects) < 3 {
		t.Fatalf("fixture: the chart has %d aspects, too few to show an order", len(r.Aspects))
	}
	w, h := innerSize(m)
	return rowsOf(panel.RenderAspectsTabRows(panel.AspectsBag{Rows: r.Aspects, RowStyles: r.AspectStyles, Settled: true}, w, h, m.opt.Config), h)
}

// crossListOf is a pair's list drawn by the panel's renderer from a cast of its
// own, at the panel's size.
func crossListOf(t *testing.T, m Model, c question.OverlayAspects, synastry bool) []string {
	t.Helper()
	if len(c.Aspects) < 3 {
		t.Fatalf("fixture: the pair has %d aspects, too few to show an order", len(c.Aspects))
	}
	w, h := innerSize(m)
	return rowsOf(panel.RenderAspectsTabCross(panel.AspectsBag{Cross: c.Aspects, CrossStyles: c.AspectStyles, Synastry: synastry, Settled: true}, w, h, m.opt.Config), h)
}

// inPowerOrder says the drawn rows hold the list as the old waterfall lays it
// out: the aspects by power, strongest first, down the first column and on
// into the next. Each cell is read by what it begins with, its sides and mark
// and orb, so the check is the layout, not a second drawing of it.
func inPowerOrder(t *testing.T, rows []string, aspects []aspect.Aspect, cfg Config) {
	t.Helper()
	sorted := slices.Clone(aspects)
	slices.SortStableFunc(sorted, func(a, b aspect.Aspect) int {
		switch {
		case a.Power > b.Power:
			return -1
		case a.Power < b.Power:
			return 1
		}
		return 0
	})
	norm := func(s string) string { return strings.Join(strings.Fields(ansi.Strip(s)), " ") }
	cell := func(a aspect.Aspect) string {
		return norm(panel.RenderAspectsTabRows(panel.AspectsBag{Rows: []aspect.Aspect{a}}, 2*panel.AspectColWidth, 1, cfg))
	}
	for r, row := range rows {
		if r < len(sorted) && !strings.HasPrefix(norm(row), cell(sorted[r])) {
			t.Errorf("row %d is %q, want it to begin with the aspect of power rank %d, %q", r, row, r+1, cell(sorted[r]))
		}
	}
	if n := len(rows); len(sorted) > n {
		first := norm(rows[0])
		if next := cell(sorted[n]); !strings.Contains(first[len(cell(sorted[0])):], next) {
			t.Errorf("row 0 is %q, want the second column to begin with the aspect of power rank %d, %q", rows[0], n+1, next)
		}
	}
}

func natalOf(t *testing.T, d *driver, name string) question.Result {
	t.Helper()
	r, err := question.FirstCallNatalPositions(context.Background(), nil, anchorOf(d.slots().All()[chartAt(d, name)]), d.m.sit.Lens())
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// synastryOf is the pair of the open charts base and cursor, cast on its own.
func synastryOf(t *testing.T, d *driver, base, cursor string) question.OverlayAspects {
	t.Helper()
	all := d.slots().All()
	c, err := question.SynastryCrossAspects(context.Background(), d.m.sit.Lens(), anchorOf(all[chartAt(d, base)]), anchorOf(all[chartAt(d, cursor)]))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// Alone, the Aspects panel lists the chart under the cursor's own aspects as
// the old waterfall draws them: power-sorted, column by column, the strongest
// first (old ui/layout.go, panel.RenderAspectsTabRows).
func TestTheAspectsPanelListsTheCursorChartsOwnAspects(t *testing.T) {
	d, _ := removeScreen(t, annaPlain)
	d.m.opt.Config = Config{Color: ColorNever}
	now, err := question.FirstCallTransits(context.Background(), nil, d.m.sit.Moment(), d.m.sit.Place(), d.m.sit.Lens())
	if err != nil {
		t.Fatal(err)
	}
	title, rows := aspectsDrawn(t, d.m)
	if !strings.Contains(title, "[4] Aspects─") {
		t.Errorf("alone the panel's title is %q, want the one tab Aspects", title)
	}
	if want := ownListOf(t, d.m, now); !slices.Equal(rows, want) {
		t.Errorf("on Now the panel is\n%s\nwant Now's own list\n%s", strings.Join(rows, "\n"), strings.Join(want, "\n"))
	}
	d.key("up") // Anna
	anna := natalOf(t, d, "Anna")
	_, rows = aspectsDrawn(t, d.m)
	if want := ownListOf(t, d.m, anna); !slices.Equal(rows, want) {
		t.Errorf("on Anna the panel is\n%s\nwant Anna's own list\n%s", strings.Join(rows, "\n"), strings.Join(want, "\n"))
	}
	inPowerOrder(t, rows, anna.Aspects, d.m.opt.Config)
}

// Comparing, the strip is `Aspects` and one tab per pair, titled as the old
// screen titles them: on ①'s row every other selected chart in ①, on another
// row that chart in ①; Now is never a base. A deselect takes its pair away.
func TestOnePairTabPerPairTitledAsTheOldScreen(t *testing.T) {
	d := compareScreen(t, true, annaSelected, bobSelected, cleoSelected)
	d.send(tea.WindowSizeMsg{Width: 260, Height: 50})
	for _, tc := range []struct{ on, title string }{
		{"", "[4] Aspects - ④ in ① ─"},
		{"Cleo", "[4] Aspects - ③ in ① ─"},
		{"Bob", "[4] Aspects - ② in ① ─"},
		{"Anna", "[4] Aspects - ② in ① - ③ in ① - ④ in ① ─"},
	} {
		if tc.on != "" {
			d.cursorOn(tc.on)
		}
		if title, _ := aspectsDrawn(t, d.m); !strings.Contains(title, tc.title) {
			t.Errorf("on %q the strip is %q, want %q", tc.on, title, tc.title)
		}
	}
	d.cursorOn("Cleo")
	d.key(" ") // Cleo deselected
	d.cursorOn("Anna")
	if title, _ := aspectsDrawn(t, d.m); !strings.Contains(title, "[4] Aspects - ② in ① - ③ in ① ─") {
		t.Errorf("Cleo deselected, on Anna the strip is %q", title)
	}
	if got := bodiesTitleOnScreen(d); got != "Positions" {
		t.Errorf("on ①'s row Bodies is titled %q", got)
	}
}

// `[` and `]` move the tab and never the base (UI rule B5, decision 0064), and
// never the cursor; the panel shows the chosen pair's cross list, the
// cursor's body on the left of every cell (old aspects_pairs_cursor_test.go).
func TestBracketsChooseThePairAndTheBaseStays(t *testing.T) {
	d, _ := removeScreen(t, annaSelected, bobSelected, cleoSelected)
	d.m.opt.Config = Config{Color: ColorNever}
	d.send(tea.WindowSizeMsg{Width: 260, Height: 50})
	pairs := map[string]question.OverlayAspects{}
	pairOf := func(cursor string) question.OverlayAspects {
		if _, ok := pairs[cursor]; !ok {
			pairs[cursor] = synastryOf(t, d, "Anna", cursor)
		}
		return pairs[cursor]
	}
	d.cursorOn("Cleo")
	cleo := natalOf(t, d, "Cleo")
	for i, step := range []struct {
		key, strip string
		pair       string // the pair's cursor chart, "" for the own tab
	}{
		{"", "[4] [Aspects] - 3 in 1─", ""},
		{"]", "[4] Aspects - [3 in 1]─", "Cleo"},
		{"up", "[4] Aspects - [2 in 1]─", "Bob"},
		{"up", "[4] [Aspects] - 2 in 1 - 3 in 1─", ""},
		{"]", "[4] Aspects - [2 in 1] - 3 in 1─", "Bob"},
		{"]", "[4] Aspects - 2 in 1 - [3 in 1]─", "Cleo"},
		{"]", "[4] [Aspects] - 2 in 1 - 3 in 1─", ""},
		{"[", "[4] Aspects - 2 in 1 - [3 in 1]─", "Cleo"},
	} {
		before := d.m.sit.Cursor()
		if step.key != "" {
			d.key(step.key)
		}
		if step.key != "up" && d.m.sit.Cursor() != before {
			t.Fatalf("step %d %q moved the cursor", i, step.key)
		}
		if baseOf(d) != "Anna" {
			t.Fatalf("step %d %q: the base is %q, want Anna", i, step.key, baseOf(d))
		}
		title, rows := aspectsDrawn(t, d.m)
		if !strings.Contains(title, step.strip) {
			t.Errorf("step %d %q: the strip is %q, want %q", i, step.key, title, step.strip)
		}
		var want []string
		switch {
		case step.pair != "":
			want = crossListOf(t, d.m, pairOf(step.pair), true)
		case i == 0:
			want = ownListOf(t, d.m, cleo)
		default:
			want = ownListOf(t, d.m, natalOf(t, d, "Anna"))
		}
		if !slices.Equal(rows, want) {
			t.Errorf("step %d %q: the panel is\n%s\nwant\n%s", i, step.key, strings.Join(rows, "\n"), strings.Join(want, "\n"))
		}
		if step.pair != "" && (strings.Contains(rows[0], "'A)") || strings.Contains(rows[0], "'S)")) {
			t.Errorf("step %d %q: a pair of two open charts shows a phase: %q", i, step.key, rows[0])
		}
	}
}

// A chart and Now: the pair is Astrolog's -rt list, each cell ending in its
// phase, Now's body on the left (old TestTwoChartsFlipTheirSides).
func TestAChartAndNowShowTheirPairWithItsPhase(t *testing.T) {
	d := selectAnnaThenNow(t)
	d.m.opt.Config = Config{Color: ColorNever}
	d.send(tea.WindowSizeMsg{Width: 260, Height: 50})
	title, rows := aspectsDrawn(t, d.m)
	if !strings.Contains(title, "[4] Aspects - [2 in 1]─") {
		t.Fatalf("the strip is %q, want the pair chosen", title)
	}
	c, err := question.OverlayCrossAspects(context.Background(), d.m.sit.Lens(), anchorOf(d.slots().All()[chartAt(d, "Anna")]), d.m.sit.Moment(), d.m.sit.Place())
	if err != nil {
		t.Fatal(err)
	}
	if want := crossListOf(t, d.m, c, false); !slices.Equal(rows, want) {
		t.Errorf("the panel is\n%s\nwant Now in Anna\n%s", strings.Join(rows, "\n"), strings.Join(want, "\n"))
	}
	if !strings.Contains(rows[0], "'A)") && !strings.Contains(rows[0], "'S)") {
		t.Errorf("a pair with Now shows no phase: %q", rows[0])
	}
}

// An aspect without a glyph shows its text, never a dot (decision 0064): the
// sides and the three letters, as the old cell draws them.
func TestAnAspectWithoutAGlyphShowsItsLetters(t *testing.T) {
	d, _ := removeScreen(t, annaPlain)
	d.m.opt.Config = Config{Color: ColorNever}
	d.key("up") // Anna
	sep, ok := d.m.lens.AspectRegistry.ByAbbrev("Sep")
	if !ok || panel.HasGlyph(sep.Kind) {
		t.Fatal("fixture: this Astrolog has no Septile, or it has a glyph")
	}
	f := *d.m.textFrame
	a := aspect.NewObjectAspect(objSun(), objMoon(), sep.Kind, aspect.Orb(20.0/60))
	a.Power = 1e6
	f.Aspects = append([]aspect.Aspect{a}, f.Aspects...)
	d.m.textFrame = &f
	_, rows := aspectsDrawn(t, d.m)
	if !strings.HasPrefix(rows[0], "☉Sep☽ (0°20'S)") || strings.Contains(rows[0][:strings.Index(rows[0], "(")], panel.PlaceholderGlyph) {
		t.Errorf("the first cell is %q, want the Septile drawn by its letters", rows[0])
	}
}

// Details over the panel is the frame's own report for what the panel shows,
// titled as its tab: the chart's own -aa list on `Aspects`, the pair's list on
// a pair tab (old details.go aspectsDetailsFromFrame).
func TestDetailsOverTheAspectsPanelFollowsItsTab(t *testing.T) {
	d, _ := removeScreen(t, annaSelected, bobSelected)
	d.send(tea.WindowSizeMsg{Width: 260, Height: 22}) // both lists longer than Details
	d.key("up").key("4")                              // Bob, Aspects
	if !d.m.detailsShown() || d.m.focused() != PanelAspects {
		t.Fatal("fixture: Details is not beside the Aspects panel")
	}
	body, _, blank, _ := d.m.detailsTextBody()
	if got := d.m.detailsCaption(); got != "Aspects" || blank || body.Text != question.DetailsReport(d.m.textFrame.AspectsReport) {
		t.Errorf("on the own tab: caption %q, the own list %v", got, body.Text == question.DetailsReport(d.m.textFrame.AspectsReport))
	}
	d.key("]")
	body, _, blank, _ = d.m.detailsTextBody()
	if got := d.m.detailsCaption(); got != "② in ①" || blank || body.Text != question.DetailsReport(d.m.textFrame.cross.Report) || !strings.Contains(body.Text, "comparison for Anna") {
		t.Errorf("on the pair tab: caption %q, body\n%s", got, body.Text)
	}
	if !strings.Contains(ansi.Strip(d.m.View()), "[0] ② in ①") {
		t.Error("Details' title does not name the pair")
	}
	// Another tab is another list, read from the top (old adoptDetailsReport:
	// a new subject).
	d.send(tea.KeyMsg{Type: tea.KeyCtrlPgDown})
	if d.m.st.Focus().Details.Top == 0 || d.m.st.Focus().Details.TopOf != d.m.detailsPlaceNow().state() {
		t.Fatal("fixture: the pair's Details did not scroll")
	}
	d.key("[")
	if d.m.st.Focus().Details.TopOf == d.m.detailsPlaceNow().state() && d.m.st.Focus().Details.Top != 0 {
		t.Errorf("back on the own tab, Details keeps the pair's scroll %d", d.m.st.Focus().Details.Top)
	}
	d.key("]")
	// A frame cast without the pair's list has nothing of the pair tab.
	f := *d.m.textFrame
	f.cross = question.OverlayAspects{}
	d.m.textFrame = &f
	if _, _, blank, _ := d.m.detailsTextBody(); !blank {
		t.Error("a frame without the pair's list fills the pair's Details")
	}
}

// The Aspects digit pressed on the panel it focuses steps its tabs (old
// pressPanelDigit); with one tab it changes nothing. A click focuses the panel.
func TestTheAspectsDigitAgainStepsItsTabs(t *testing.T) {
	d, _ := removeScreen(t, annaSelected, bobSelected)
	d.send(tea.WindowSizeMsg{Width: 260, Height: 50})
	d.key("up") // Bob
	r := d.m.layout().rects[PanelAspects]
	d.send(tea.MouseMsg{X: r.x + 2, Y: r.y + 2, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if d.m.focused() != PanelAspects {
		t.Fatalf("a click on the Aspects panel focused %v", d.m.focused())
	}
	if d.m.aspectsStrip().activeID() != TabAspects {
		t.Fatal("focusing the panel changed its tab")
	}
	d.key("4")
	if got := d.m.aspectsStrip().activeID(); got != TabAspectsCross || baseOf(d) != "Anna" {
		t.Errorf("4 again: the tab is %q, the base %q", got, baseOf(d))
	}
	d.key("4")
	if got := d.m.aspectsStrip().activeID(); got != TabAspects {
		t.Errorf("4 a third time: the tab is %q, want Aspects", got)
	}
	d.key("2").key("down").key("4").key("4") // Now, outside the comparison: one tab
	if got := d.m.aspectsStrip(); len(got.tabs) != 1 || got.activeID() != TabAspects || d.m.focused() != PanelAspects {
		t.Errorf("4 again on a one-tab panel: %+v", got)
	}
}

// Bodies and Aspects draw one frame: while the next is on its way both still
// draw the frame they have, and both change when it lands (old
// scene_swap_test.go).
func TestBodiesAndAspectsSwapTogether(t *testing.T) {
	d, _ := removeScreen(t, annaSelected, bobSelected)
	d.m.opt.Config = Config{Color: ColorNever}
	d.send(tea.WindowSizeMsg{Width: 260, Height: 50})
	_, aspects0 := aspectsDrawn(t, d.m)
	bodies0 := bodiesRow(d.m, "Sun")
	d.send(keyMsg("up")) // Bob, not yet answered
	if _, mid := aspectsDrawn(t, d.m); !slices.Equal(mid, aspects0) || bodiesRow(d.m, "Sun") != bodies0 {
		t.Fatalf("before the frame landed the panels changed:\n%s", strings.Join(mid, "\n"))
	}
	d.settle()
	if _, after := aspectsDrawn(t, d.m); slices.Equal(after, aspects0) || bodiesRow(d.m, "Sun") == bodies0 {
		t.Error("the frame landed and the panels did not both change")
	}
}

// Astrolog's colours are drawn only where the launch has colours
// (old TestAspectsSuppressColorInAccessibleAndNoColorModes).
func TestAspectsColourFollowsTheLaunch(t *testing.T) {
	sun, moon := aspect.Object{Number: 1, Name: "Sun"}, aspect.Object{Number: 2, Name: "Moon"}
	_, kinds := registries()
	row, ok := aspect.NewAspectRegistry(kinds).ByAbbrev("Tri")
	if !ok {
		t.Fatal("fixture: this Astrolog has no Trine")
	}
	tri := row.Kind
	bag := panel.AspectsBag{
		Rows:      []aspect.Aspect{aspect.NewObjectAspect(sun, moon, tri, 1)},
		RowStyles: astrologstyle.Aspects{{First: sun, Second: moon, Kind: tri}: {First: "\x1b[1;31m", Kind: "\x1b[1;32m", Second: "\x1b[1;34m"}},
	}
	for name, cfg := range map[string]Config{"accessible": {Accessible: true}, "no colour": {Color: ColorNever}} {
		if got := renderAspectsBody(bag, TabAspects, 64, 4, cfg); strings.Contains(got, "\x1b[") {
			t.Errorf("%s: the panel has colour: %q", name, got)
		}
	}
	if got := renderAspectsBody(bag, TabAspects, 64, 4, Config{}); !strings.Contains(got, "\x1b[") {
		t.Errorf("colours on: Astrolog's colour is not drawn: %q", got)
	}
}

// The drawn lists carry Astrolog's own colour of each aspect, the chart's own
// list and a pair's (old TestApplyTextCommitCarriesSingleAndCrossAspectStyles).
func TestTheListsCarryAstrologsColours(t *testing.T) {
	d, _ := removeScreen(t, annaSelected, bobSelected)
	d.send(tea.WindowSizeMsg{Width: 260, Height: 50})
	d.key("up") // Bob, his own tab
	raw := func() string {
		r := d.m.layout().rects[PanelAspects]
		// before View moves the space after a wide glyph into its colour
		// (term.PaintGlyphRoom): the colour is the list's, the room the frame's
		lines := strings.Split(d.m.viewFrame(), "\n")
		var rows []string
		for _, ln := range lines[r.y+1 : r.y+r.h-1] {
			rows = append(rows, ansi.Cut(ln, r.x+1, r.x+r.w-1))
		}
		return strings.Join(rows, "\n")
	}
	f := d.m.textFrame
	own := f.Aspects[0]
	span := panel.RenderSGR(f.AspectStyles[astrologstyle.AspectIdentity{First: own.AObject, Second: own.BObject, Kind: own.Kind}].Kind, panel.AspectGlyph(own.Kind))
	if !strings.Contains(span, "\x1b[") || !strings.Contains(raw(), span) {
		t.Errorf("the own list does not draw Astrolog's colour of %s %s %s: %q", own.AObject.Name, own.Kind.Abbrev, own.BObject.Name, span)
	}
	d.key("]")
	f = d.m.textFrame
	cross := f.cross.Aspects[0]
	span = panel.RenderSGR(f.cross.AspectStyles[astrologstyle.AspectIdentity{First: cross.NatalObject, Second: cross.TransitObject, Kind: cross.Kind}].Second, panel.BodyGlyph(cross.TransitObject))
	if !strings.Contains(span, "\x1b[") || !strings.Contains(raw(), span) {
		t.Errorf("the pair's list does not draw Astrolog's colour of Bob's %s: %q", cross.TransitObject.Name, span)
	}
}

// An aspect renamed to letters no list can be read with: every tab says so,
// and none shows rows with an aspect missing (old ui/layout.go).
func TestARefusedAspectListIsSaidOnEveryTab(t *testing.T) {
	d, _ := removeScreen(t, annaSelected, bobSelected)
	d.m.opt.Config = Config{Color: ColorNever}
	d.send(tea.WindowSizeMsg{Width: 260, Height: 50})
	d.key("up") // Bob
	_, rows := registries()
	d.m.lens.AspectRegistry = aspect.NewAspectRegistryChecked(rows, func(letters string) bool { return letters != "Tri" })
	refusal := d.m.lens.AspectRegistry.Refusal()
	if refusal == "" {
		t.Fatal("fixture: the registry refuses nothing")
	}
	for _, k := range []string{"", "]"} {
		if k != "" {
			d.key(k)
		}
		_, drawn := aspectsDrawn(t, d.m)
		if got := strings.Join(strings.Fields(strings.Join(drawn, " ")), " "); got != refusal {
			t.Errorf("tab %q: the panel says %q, want %q", d.m.aspectsStrip().activeID(), got, refusal)
		}
	}
}
