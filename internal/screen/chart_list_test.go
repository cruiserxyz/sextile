package screen

import (
	"errors"
	"fmt"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/ask"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
	"github.com/cruiserxyz/sextile/internal/ui/menu"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// The chart list, ported from the old screen's chart_modal_test.go and
// chart_ticks_test.go.

var plainCfg = Config{Accessible: true}

// ctrl+o opens the list with a loading line, reads the charts folder, and
// lists what it holds, sorted; typing filters it (old
// TestChartPicker_CtrlO_OpensAndDispatchesLoad, _EndToEnd_RealDir,
// TestApplyChartsLoaded_PopulatesAndFilters).
func TestChartListOpensAndReadsTheFolder(t *testing.T) {
	d, _ := chartsScreen(t, true, map[string]string{"anna.as": annaPool, "bruno.as": brunoPool})
	d.key(tea.KeyMsg{Type: tea.KeyCtrlO})
	if l, ok := d.list(); !ok || l.loaded || !strings.Contains(boxText(d.m), "(loading charts…)") {
		t.Fatalf("ctrl+o: list %v, loaded %v:\n%s", ok, l.loaded, boxText(d.m))
	}
	if len(d.cmds) == 0 {
		t.Fatal("ctrl+o read nothing")
	}
	d.settle()
	l, _ := d.list()
	if got := strings.Join(names(l.Matches), ","); got != "Anna,Bruno" {
		t.Fatalf("listed %s", got)
	}
	if b := bar(d.m); !strings.Contains(b, "Tick") || !strings.Contains(b, "Open") || !strings.Contains(b, "Cancel") {
		t.Errorf("the bar is not the list's: %q", b)
	}
	d.typed("bru")
	if l, _ = d.list(); strings.Join(names(l.Matches), ",") != "Bruno" {
		t.Errorf("typing bru listed %v", names(l.Matches))
	}
}

// Before a city is chosen ctrl+o opens nothing and reads no folder (old
// TestChartPicker_CtrlO_NoopBeforeWorkspace); the key bar says why.
func TestChartListCtrlODoesNothingBeforeACity(t *testing.T) {
	m := New(offline(Options{}))
	m.width, m.height = 132, 40
	m.st, _ = state.Step(m.st, state.StartDone{OK: true})
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlO})
	if m = next.(Model); len(m.popups) != 0 || m.st.Notice().Text != "Needs a city with a time zone" {
		t.Fatalf("ctrl+o before a city: popups %v, notice %q", kinds(m), m.st.Notice().Text)
	}
}

// A read for a list that closed lands nowhere (old
// TestApplyChartsLoaded_DropsStaleGen).
func TestChartListAReadForAClosedListLandsNowhere(t *testing.T) {
	d, _ := chartsScreen(t, true, map[string]string{"anna.as": annaPool})
	d.openList()
	l, _ := d.list()
	inv := d.m.stack()[0].inv
	d.key(escKey)
	m := d.m.onChartsLoaded(ask.Landing[uint64, chartsLoaded]{Value: chartsLoaded{inv: inv, lib: question.Library{Charts: []store.NamedChart{testChart("Late")}}}})
	if len(m.popups) != 0 || len(l.Matches) != 1 {
		t.Errorf("a stale read opened %v", kinds(m))
	}
}

// A failed read shows its error; a later clean read clears it and the
// unreadable rows of the read before (old TestApplyChartsLoaded_Error,
// _ClearsPriorError, _CleanLoadClearsPriorDrops).
func TestChartListAFailedReadAndACleanOne(t *testing.T) {
	p := chartList{}.withLoad(question.Library{}, errors.New("no folder"), plainCfg)
	if p.loadErr == nil || len(p.Matches) != 0 || !strings.Contains(ansi.Strip(renderChartList(p, plainCfg, 80, 24)), "(charts unavailable: no folder)") {
		t.Fatalf("a failed read: %+v", p)
	}
	p.drops = []store.ChartDrop{{File: "was-broken.as", Reason: "could not be opened"}}
	p = p.withLoad(question.Library{Charts: []store.NamedChart{testChart("Fixed")}}, nil, plainCfg)
	if p.loadErr != nil || len(p.drops) != 0 || len(p.Matches) != 1 {
		t.Errorf("a clean read after: err %v, drops %v, matches %v", p.loadErr, p.drops, names(p.Matches))
	}
}

// An empty filter browses every chart; a filter narrows (old
// TestChartPicker_Refilter_BrowseThenFilter, TestUpdateChartModalKey_TypingFilters).
func TestChartListBrowseThenFilter(t *testing.T) {
	p := loadedList(testChart("Constructed One"), testChart("Constructed Two"), testChart("Other"))
	if len(p.Matches) != 3 {
		t.Fatalf("browse: %v", names(p.Matches))
	}
	p.FilterText = "two"
	p.refilter()
	if strings.Join(names(p.Matches), ",") != "Constructed Two" {
		t.Errorf("filter two: %v", names(p.Matches))
	}
}

// Enter does nothing with no match, and over unreadable rows alone, which are
// never positions (old TestUpdateChartModalKey_EnterNoopWhenEmpty,
// _EnterIgnoresUnreadableRows).
func TestChartListEnterOnNothingOpensNothing(t *testing.T) {
	for _, p := range []chartList{
		{loaded: true},
		{loaded: true, drops: []store.ChartDrop{{File: "broken.as", Reason: "no chart in the file"}}},
	} {
		p.refilter()
		if got := p.Update(door.Facts{}, 1, enterKey, nil).(chartList); got.enter {
			t.Errorf("Enter over %+v asked for a pick", p.drops)
		}
	}
}

// Esc closes the list and opens nothing; the ticks are gone when it opens
// again (old TestUpdateChartModalKey_EscRestoresPrior,
// TestTicksEscOpensNothingAndTheTicksGo).
func TestChartListEscOpensNothingAndTheTicksGo(t *testing.T) {
	d, _ := chartsScreen(t, true, map[string]string{"anna.as": annaPool, "bruno.as": brunoPool})
	d.openList()
	d.tick("bruno.as")
	d.key(escKey)
	d.settle()
	if len(d.m.popups) != 0 || charts(d.m) != 0 {
		t.Fatalf("Esc: popups %v, %d charts", kinds(d.m), charts(d.m))
	}
	d.openList()
	if l, _ := d.list(); len(l.ticked) != 0 {
		t.Errorf("the ticks came back: %v", l.ticked)
	}
}

// The list's states draw (old TestRenderChartModal_StatesRenderWithoutPanic).
func TestChartListStatesDraw(t *testing.T) {
	p := loadedList(testChart("Constructed One"))
	if out := renderChartList(p, plainCfg, 132, 40); !strings.Contains(out, "Constructed One") {
		t.Errorf("the chart is not drawn:\n%s", out)
	}
	for _, p := range []chartList{{}, {loaded: true}, {loaded: true, loadErr: errors.New("x")}} {
		_ = renderChartList(p, plainCfg, 80, 24)
	}
}

// A folder holding only files that failed to read never says it holds no
// charts: every such file is named with its reason; an empty folder says it
// is empty (old TestRenderChartModal_UnreadableFilesAreNamedNotSilent,
// _TrulyEmptyLibraryStillSaysSo).
func TestChartListUnreadableFilesAreNamed(t *testing.T) {
	p := chartList{loaded: true, drops: []store.ChartDrop{
		{File: "fixture-one.yaml", Reason: "no chart block in the file"},
		{File: "example-three.as", Reason: "not a chart astrolog can read"},
	}}
	p.refilter()
	out := renderChartList(p, plainCfg, 132, 40)
	if strings.Contains(out, "no saved charts yet") {
		t.Errorf("files failed and the list says there are none:\n%s", out)
	}
	for _, want := range []string{"fixture-one.yaml", "no chart block", "example-three.as", "not a chart astrolog can read"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q is not named:\n%s", want, out)
		}
	}
	empty := loadedList()
	if out := renderChartList(empty, plainCfg, 132, 40); !strings.Contains(out, "no saved charts yet") {
		t.Errorf("an empty folder does not say so:\n%s", out)
	}
}

// The unreadable rows keep their place under a long list, and a block too
// small for them all spends its last row on the count (old
// TestRenderChartModal_UnreadableFilesSurviveALongList, _ManyUnreadableFilesReportTheCount).
func TestChartListUnreadableFilesSurviveALongList(t *testing.T) {
	var cs []store.NamedChart
	for _, n := range strings.Split("ABCDEFGHIJKL", "") {
		cs = append(cs, testChart("Client "+n))
	}
	p := loadedList(cs...)
	p.drops = []store.ChartDrop{{File: "broken.yaml", Reason: "no chart block in the file"}}
	for _, size := range []struct{ w, h int }{{132, 40}, {80, 24}} {
		out := renderChartList(p, plainCfg, size.w, size.h)
		if !strings.Contains(out, "broken.yaml") || !strings.Contains(out, "Client A") {
			t.Errorf("at %dx%d:\n%s", size.w, size.h, out)
		}
	}
	var drops []store.ChartDrop
	for i := range 40 {
		drops = append(drops, store.ChartDrop{File: fmt.Sprintf("client-%02d.yaml", i), Reason: "could not be opened"})
	}
	q := loadedList(testChart("Readable"))
	q.drops = drops
	if out := renderChartList(q, plainCfg, 80, 24); !strings.Contains(out, "more could not be read") || !strings.Contains(out, "Readable") {
		t.Errorf("the count of what was hidden is not said:\n%s", out)
	}
}

// The row shows the age after the name, faint with colours on, kept whole
// when the name is cut (old TestChartRowShowsAgeAfterName).
func TestChartRowShowsAgeAfterName(t *testing.T) {
	c := testChart("Good Fella")
	c.Year, c.Month, c.Day = 1980, 6, 15
	today := time.Date(2026, 6, 15, 9, 0, 0, 0, time.UTC)
	colour := Config{Color: ColorAlways}
	if got := menu.Row(chartRow(c, false, false, today, question.ClockPref{}), plainCfg, 60); !strings.HasPrefix(got, "  Good Fella (46) ") {
		t.Errorf("plain row = %q", got)
	}
	got := menu.Row(chartRow(c, false, false, today, question.ClockPref{}), colour, 60)
	if !strings.Contains(got, "Good Fella"+term.SGRFaint+" (46)"+term.SGRReset) || ansi.StringWidth(got) != 60 || !strings.HasSuffix(ansi.Strip(got), chartDate(c, question.ClockPref{})) {
		t.Errorf("colour row = %q", got)
	}
	long := c
	long.Name = strings.Repeat("Longname ", 8)
	if got := ansi.Strip(menu.Row(chartRow(long, false, false, today, question.ClockPref{}), colour, 40)); !strings.Contains(got, " (46)") || ansi.StringWidth(got) != 40 {
		t.Errorf("a cut name lost its age: %q", got)
	}
	if got := menu.Row(chartRow(c, false, false, today.AddDate(0, 0, -1), question.ClockPref{}), plainCfg, 60); !strings.Contains(got, "Good Fella (45)") {
		t.Errorf("the day before the birthday: %q", got)
	}
	b := c
	b.Year, b.Month, b.Day = 2026, 1, 1
	if got := menu.Row(chartRow(b, false, false, today, question.ClockPref{}), plainCfg, 60); !strings.Contains(got, "Good Fella (0)") {
		t.Errorf("under a year: %q", got)
	}
	nd, fut := c, c
	nd.Month, nd.Day = 0, 0
	fut.Year = 2030
	for name, got := range map[string]string{
		"no date":   menu.Row(chartRow(nd, false, false, today, question.ClockPref{}), plainCfg, 60),
		"future":    menu.Row(chartRow(fut, false, false, today, question.ClockPref{}), plainCfg, 60),
		"zero time": menu.Row(chartRow(c, false, false, time.Time{}, question.ClockPref{}), plainCfg, 60),
	} {
		if strings.Contains(got, "(") {
			t.Errorf("%s: %q shows an age", name, got)
		}
	}
}

// A chart file the chart guard refuses is listed with a red ! before its
// name; with the cursor on it the reason shows inside the list, and Enter
// starts no read (old TestARefusedChartFileIsMarkedInTheList).
func TestARefusedChartFileIsMarkedInTheList(t *testing.T) {
	d, _ := chartsScreen(t, true, map[string]string{
		"Helio.as": "@AI800\n-qb Dec 27 1571 14:37 ST LMT 8:52E 48:45N\n-zi \"A Helio\" \"Here\"\n-h\n",
		"Plain.as": "@AI800\n-qb Dec 27 1571 14:37 ST LMT 8:52E 48:45N\n-zi \"B Plain\" \"Here\"\n",
	})
	d.m.opt.Config = plainCfg
	d.openList()
	l, _ := d.list()
	if l.Matches[0].Name != "A Helio" {
		t.Fatalf("the first row is %q", l.Matches[0].Name)
	}
	view := ansi.Strip(renderChartList(l, plainCfg, 80, 24))
	if !strings.Contains(view, "▶!A Helio") {
		t.Errorf("the refused row carries no !:\n%s", view)
	}
	if !strings.Contains(view, "It does not open: line 4,") || !strings.Contains(view, "“-h”: it asks for a") || !strings.Contains(view, "heliocentric chart.") {
		t.Errorf("the reason is not under the list:\n%s", view)
	}
	d.key(enterKey)
	if d.m.eng.Pending() != 0 || charts(d.m) != 0 {
		t.Error("Enter on a refused chart started a read")
	}
	if want := "“A Helio” was not opened, line 4, “-h”: it asks for a heliocentric chart"; len(d.m.Reports()) != 1 || d.m.Reports()[0] != want {
		t.Errorf("Enter on a refused chart reported %q, want [%q]", d.m.Reports(), want)
	}
	d.key(tea.KeyMsg{Type: tea.KeyDown})
	l, _ = d.list()
	if view := ansi.Strip(renderChartList(l, plainCfg, 80, 24)); strings.Contains(view, "heliocentric") || strings.Contains(view, "!B Plain") {
		t.Errorf("the plain chart shows a refusal:\n%s", view)
	}
}

// Space ticks the row under the cursor and unticks it; a search takes no
// space (old TestTicksSpaceTicksAndUnticks).
func TestTicksSpaceTicksAndUnticks(t *testing.T) {
	p := loadedList(testChart("Albert Einstein"), testChart("Johannes Kepler"))
	p = p.Update(door.Facts{}, 1, spaceKey, nil).(chartList)
	if len(p.ticked) != 1 || p.ticked[0] != "Albert Einstein.as" || p.FilterText != "" {
		t.Fatalf("after Space: ticked %v, filter %q", p.ticked, p.FilterText)
	}
	if p = p.Update(door.Facts{}, 1, spaceKey, nil).(chartList); len(p.ticked) != 0 {
		t.Errorf("a second Space left %v", p.ticked)
	}
}

// While a search is typed the ticked rows stay on top in tick order, matching
// or not; typing leaves the cursor on the first match below them (old
// TestTicksStayOnTopWhileSearching, TestTicksTypingLeavesTheCursorBelowTheTicks).
func TestTicksStayOnTopWhileSearching(t *testing.T) {
	p := loadedList(testChart("Albert Einstein"), testChart("Goethe"), testChart("Johannes Kepler"), testChart("Kepler Two"), testChart("Marie Curie"))
	tick := func(name string) {
		for i, c := range p.Matches {
			if c.Name == name {
				p.Cursor = i
			}
		}
		p = p.Update(door.Facts{}, 1, spaceKey, nil).(chartList)
	}
	tick("Marie Curie")
	tick("Albert Einstein")
	for _, r := range "kepler" {
		p = p.Update(door.Facts{}, 1, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}, nil).(chartList)
	}
	if got := strings.Join(names(p.Matches), ","); got != "Marie Curie,Albert Einstein,Kepler Two,Johannes Kepler" {
		t.Fatalf("rows while searching: %s", got)
	}
	if p.Matches[p.Cursor].Name != "Kepler Two" {
		t.Errorf("typing left the cursor on %q", p.Matches[p.Cursor].Name)
	}
	tick("Johannes Kepler")
	if got := strings.Join(names(p.Matches), ","); got != "Marie Curie,Albert Einstein,Johannes Kepler,Kepler Two" {
		t.Fatalf("rows after a third tick: %s", got)
	}
	if p.Matches[p.Cursor].Name != "Kepler Two" {
		t.Errorf("cursor on %q, want the first row below the ticks", p.Matches[p.Cursor].Name)
	}
}

// A chart that will not open cannot be ticked (old TestTicksARefusedChartCannotBeTicked).
func TestTicksARefusedChartCannotBeTicked(t *testing.T) {
	p := loadedList(testChart("Albert Einstein"), testChart("Helio"))
	p.refused = map[string]error{"Helio.as": errors.New("a heliocentric chart")}
	p.Cursor = 1
	if p = p.Update(door.Facts{}, 1, spaceKey, nil).(chartList); len(p.ticked) != 0 {
		t.Errorf("a refused chart was ticked: %v", p.ticked)
	}
}

// The bar says Tick, and Open N with the number ticked (old TestTicksTheBarSaysTickAndOpenN).
func TestTicksTheBarSaysTickAndOpenN(t *testing.T) {
	var tick, enter keys.BindingEntry
	for _, e := range openChartBindings() {
		switch e.ID {
		case keys.BindingToggle:
			tick = e
		case keys.BindingConfirm:
			enter = e
		}
	}
	if tick.Binding.Keys()[0] != " " || tick.TitleFor(keys.Context{}) != "Tick" || !tick.Bar {
		t.Errorf("tick entry = %+v", tick)
	}
	for n, want := range map[int]string{0: "Open", 1: "Open 1", 3: "Open 3"} {
		c := keys.Context{}
		c.Picker.Ticked = n
		if got := enter.TitleFor(c); got != want {
			t.Errorf("%d ticked: Enter is %q, want %q", n, got, want)
		}
	}
	d, _ := chartsScreen(t, true, map[string]string{"anna.as": annaPool, "bruno.as": brunoPool})
	d.openList()
	d.tick("bruno.as")
	if b := bar(d.m); !strings.Contains(b, "Open 1") {
		t.Errorf("the bar does not count the tick: %q", b)
	}
}

// A refused file says which line refuses it and what Astrolog makes of it; a
// long line is cut, and a byte that is no letter cannot reach the screen.
func TestARefusedLineInWords(t *testing.T) {
	for _, c := range []struct {
		refused question.ChartRefused
		want    string
	}{
		{question.ChartRefused{Switch: "=Yt", Line: 6, Text: "=Yt s\tLahiri", Reads: "a sidereal zodiac"}, "line 6, “=Yt s Lahiri”: Astrolog reads a sidereal zodiac here, Sextile would not"},
		{question.ChartRefused{Switch: "-h", Line: 4, Text: "-h", Asks: "a heliocentric chart"}, "line 4, “-h”: it asks for a heliocentric chart"},
		{question.ChartRefused{Switch: "=Yt", Line: 4, Text: "=Yt qz", Unreadable: true}, "line 4, “=Yt qz”: Astrolog cannot read it"},
		{question.ChartRefused{Switch: "-zi", Line: 3, Text: "-zi …", Long: true}, "line 3 holds a title or place longer than Astrolog can read"},
		{question.ChartRefused{Switch: "-o", Line: 5, Text: "-o a/very/long/path/to/some/other/file.as"}, "line 5, “-o a/very/long/path/to/some/oth…”: Sextile does not pass -o to Astrolog"},
		{question.ChartRefused{Switch: "\x9b", Line: 2, Text: "\x9b2J"}, "line 2, “?2J”: that is not a line of a chart"},
		{question.ChartRefused{Switch: "This", Line: 2, Text: "This is no chart"}, "line 2, “This is no chart”: that is not a line of a chart"},
		{question.ChartRefused{Reads: "other positions"}, "Astrolog reads other positions in its file, Sextile would not"},
		{question.ChartRefused{Unreadable: true}, "Astrolog cannot read its file"},
		{question.ChartRefused{}, "its file is empty"},
	} {
		if got := refusedLine(&c.refused); got != c.want {
			t.Errorf("refused %+v:\n got  %s\n want %s", c.refused, got, c.want)
		}
	}
}
