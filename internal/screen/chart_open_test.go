package screen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/screen/ask"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
)

// Opening a chart, and the Chart panel's keys, ported from the old screen's
// copy_open_test.go, copy_r1_test.go, copy_r2_test.go, chart_ticks_test.go,
// keys_move_test.go, slot_cursor_test.go and fresh_start_selection_test.go.

// A pick from the charts folder takes a copy into the session and opens the
// copy; the charts folder's file keeps its bytes, mode and time. Picked again,
// the cursor goes to the open chart and no second copy is taken (old
// TestAPickFromThePoolTakesACopyAndShowsTheCopy).
func TestAPickFromThePoolTakesACopyAndShowsTheCopy(t *testing.T) {
	d, dir := chartsScreen(t, true, map[string]string{"anna.as": annaPool})
	pool := filepath.Join(dir, "anna.as")
	stat, _ := os.Stat(pool)
	d.openList()
	d.pick("anna.as")
	s := d.m.sit.Slots().All()[0]
	if charts(d.m) != 1 || !store.IsCopyFile(s.Chart.Source.File) || s.Chart.Name != "Anna" {
		t.Fatalf("opened %+v, not the copy of Anna (reports %q)", s.Chart, d.m.Reports())
	}
	h := d.m.opt.Session
	cp, ok := h.CopyOf("anna.as")
	if !ok || cp.File != s.Chart.Source.File || cp.OriginFile != "anna.as" {
		t.Errorf("copy %+v, the chart reads %q", cp, s.Chart.Source.File)
	}
	if got := readFile(t, filepath.Join(h.Dir(), cp.File)); got != annaPool {
		t.Errorf("the copy in the session folder holds %q", got)
	}
	after, _ := os.Stat(pool)
	if !after.ModTime().Equal(stat.ModTime()) || after.Mode() != stat.Mode() || readFile(t, pool) != annaPool {
		t.Error("the charts folder's file changed")
	}
	if len(d.m.popups) != 0 || d.m.focused() != PanelChart || d.m.sit.Cursor() != 0 {
		t.Errorf("after the pick: popups %v, focus %v, cursor %d", kinds(d.m), d.m.focused(), d.m.sit.Cursor())
	}
	d.openList()
	d.pick("anna.as")
	if copies(d.m) != 1 || charts(d.m) != 1 {
		t.Errorf("%d copies and %d open charts after a second pick", copies(d.m), charts(d.m))
	}
}

// An unchanged copy and its charts-folder file are one chart (old
// TestAnUnchangedCopyAndItsPoolFileAreOneChart).
func TestAnUnchangedCopyAndItsPoolFileAreOneChart(t *testing.T) {
	d, _ := chartsScreen(t, true, map[string]string{"anna.as": annaPool})
	d.openList()
	l, _ := d.list()
	row := l.Matches[0]
	if d.m.chartIsOpen(row) {
		t.Fatal("open before it was picked")
	}
	d.pick("anna.as")
	if !d.m.chartIsOpen(row) {
		t.Error("the row of an open copy is not open")
	}
}

// A chart Astrolog cannot read is not opened: one Log line, no chart, no copy
// in the session (old TestAChartAstrologCannotReadIsNotOpenedAndNoCopyStays).
func TestAChartAstrologCannotReadIsNotOpenedAndNoCopyStays(t *testing.T) {
	d, _ := chartsScreen(t, true, map[string]string{"anna.as": annaPool, "broken.as": brokenAs})
	d.openList()
	d.pick("broken.as")
	if charts(d.m) != 0 || copies(d.m) != 0 {
		t.Errorf("%d charts, %d copies", charts(d.m), copies(d.m))
	}
	if len(d.m.Reports()) != 1 || !strings.HasPrefix(d.m.Reports()[0], "the chart was not opened, ") {
		t.Errorf("reports %q", d.m.Reports())
	}
	if _, ok := d.list(); !ok {
		t.Error("a refused read closed the list")
	}
}

// A file that kept changing is refused with the two plain sentences, the
// chart's title set off in curly quotes and cut to the Log's width (old
// TestAFileThatKeptChangingIsRefusedWithOneLogLine,
// TestATitleWithQuotesAndAColonIsSetOffInCurlyQuotes).
func TestAFileThatKeptChangingIsRefusedWithOneLogLine(t *testing.T) {
	for title, want := range map[string]string{
		"Anna":              "“Anna” was not opened, its file kept changing while it was read",
		`Dr. "X": Meridian`: "“Dr. \"X\": Meridian” was not opened, its file kept changing while it was read",
	} {
		d, _ := chartsScreen(t, true, nil)
		c := testChart(title)
		m := d.m.withChartRows().onChartCopied(ask.Landing[string, chartCopied]{Current: true, Err: store.ErrPoolUnstable, Value: chartCopied{chart: c}})
		if len(m.Reports()) != 1 || m.Reports()[0] != want || m.eng.Pending() != 0 || charts(m) != 0 {
			t.Errorf("reports %q, want [%q]; pending %d", m.Reports(), want, m.eng.Pending())
		}
	}
}

// A copy whose commit is not finished is read from the bytes it committed
// (old TestAPickWhoseCommitIsUnfinishedShowsTheCommittedBytes).
func TestAPickWhoseCommitIsUnfinishedShowsTheCommittedBytes(t *testing.T) {
	d, _ := chartsScreen(t, true, nil)
	c := testChart("Anna")
	d.m = d.m.withChartRows().onChartCopied(ask.Landing[string, chartCopied]{Current: true, Value: chartCopied{
		chain: pickChain{sitting: d.m.sit.ID()}, chart: c, copy: store.CopyEntry{File: "c_0123456789abcdef.as", OriginFile: c.Source.File},
		note: &store.AfterCommitError{Bytes: []byte(annaPool)},
	}})
	m, reader := d.m.listenOwed()
	d.m, d.cmds = m, append(d.cmds, reader)
	d.settle()
	if got := opened(d.m); len(got) != 1 || got[0] != "Anna" {
		t.Errorf("opened %v (reports %q)", got, d.m.Reports())
	}
}

// Esc during a pick opens nothing, while a copy already taken stands, whether
// the copy is still being taken or its read is running (requirement: Esc
// during a pick anchors nothing while the copy stands).
func TestEscDuringAPickOpensNothingAndTheCopyStands(t *testing.T) {
	for _, during := range []string{"the copy", "the read"} {
		t.Run(during, func(t *testing.T) {
			d, _ := chartsScreen(t, true, map[string]string{"anna.as": annaPool})
			d.openList()
			d.cursorTo("anna.as")
			d.key(enterKey)
			if during == "the read" {
				d.step() // the copy lands, and the read starts
				if copies(d.m) != 1 || d.m.eng.Pending() == 0 {
					t.Fatalf("after the copy: %d copies, pending %d", copies(d.m), d.m.eng.Pending())
				}
			}
			d.key(escKey)
			d.settle()
			for len(d.cmds) > 0 && d.m.eng.Pending() == 0 && d.m.readers > 0 {
				d.step() // the reader released
			}
			if charts(d.m) != 0 || len(d.m.popups) != 0 {
				t.Errorf("Esc during %s: %d charts, popups %v", during, charts(d.m), kinds(d.m))
			}
			if copies(d.m) != 1 {
				t.Errorf("the copy did not stand: %d copies", copies(d.m))
			}
			if len(d.m.Reports()) != 0 {
				t.Errorf("Esc said %q", d.m.Reports())
			}
		})
	}
}

// ticksScreen is a list over Anna, Bruno, Cleo and the untitled Equinox.
func ticksScreen(t *testing.T) *chartsDriver {
	d, _ := chartsScreen(t, true, map[string]string{
		"anna.as": annaPool, "bruno.as": brunoPool, "cleo.as": cleoPool,
		"Equinox-2026-09.as": fixture(t, "Equinox-2026-09.as"),
	})
	return d
}

// Enter with ticks opens the ticked charts in tick order, leaves out a chart
// open already without a word (ticked last, it would take the cursor), and
// asks the title of an untitled one after the others (requirement: the tick
// order).
func TestTicksOpenInTickOrderSkipOpenChartsAndAskTitlesLast(t *testing.T) {
	d := ticksScreen(t)
	d.openList()
	d.pick("bruno.as")
	d.openList()
	for _, f := range []string{"Equinox-2026-09.as", "cleo.as", "anna.as", "bruno.as"} {
		d.tick(f)
	}
	before := len(d.m.Reports())
	d.cursorTo("bruno.as")
	d.key(enterKey)
	d.settle()
	if got := strings.Join(opened(d.m), ","); got != "Bruno,Cleo,Anna" || d.m.sit.Cursor() != 2 {
		t.Fatalf("opened %s, cursor %d; want the cursor on Anna", got, d.m.sit.Cursor())
	}
	f, ok := d.form()
	if !ok || f.chart.Source.File != "Equinox-2026-09.as" || !f.batch {
		t.Fatalf("the title form for the untitled chart is not last: %v", kinds(d.m))
	}
	if len(d.m.Reports()) != before {
		t.Errorf("the batch said %q", d.m.Reports()[before:])
	}
}

// With every ticked chart open already, Enter picks the last one ticked, as
// a single Enter would: the cursor goes to it (requirement: the tick order).
func TestTicksAllOpenPicksTheLastTicked(t *testing.T) {
	d := ticksScreen(t)
	for _, f := range []string{"anna.as", "bruno.as", "cleo.as"} {
		d.openList()
		d.pick(f)
	}
	d.openList()
	d.tick("bruno.as")
	d.tick("anna.as")
	d.cursorTo("cleo.as")
	d.key(enterKey)
	d.settle()
	if got := strings.Join(opened(d.m), ","); got != "Anna,Bruno,Cleo" || d.m.sit.Cursor() != 0 || len(d.m.popups) != 0 {
		t.Errorf("opened %s, cursor %d, popups %v; want the cursor on Anna", got, d.m.sit.Cursor(), kinds(d.m))
	}
}

// The ticked charts open, only they, the cursor on the last, nothing selected
// (old TestTicksEnterOpensTheTickedChartsOnly).
func TestTicksEnterOpensTheTickedChartsOnly(t *testing.T) {
	d := ticksScreen(t)
	d.openList()
	d.tick("cleo.as")
	d.tick("anna.as")
	d.cursorTo("bruno.as")
	d.key(enterKey)
	d.settle()
	if got := strings.Join(opened(d.m), ","); got != "Cleo,Anna" || d.m.sit.Cursor() != 1 || d.m.sit.Slots().SelectedCount() != 0 {
		t.Errorf("opened %s, cursor %d, %d selected", got, d.m.sit.Cursor(), d.m.sit.Slots().SelectedCount())
	}
}

// In a batch the title form's Esc reads "Use the file name" and opens the
// chart under it, as an empty title does; outside a batch it reads Back (old
// TestTicksATitleIsAskedAfterTheOthersAndEscOpensUnderTheFileName,
// TestTicksAnEmptyTitleOpensTheChartAndGoesOn).
func TestTicksTheTitleFormsEscUsesTheFileName(t *testing.T) {
	for _, key := range []tea.KeyMsg{escKey, enterKey} {
		d, _ := chartsScreen(t, true, map[string]string{
			"anna.as":             annaPool,
			"Equinox-2026-09.as":  fixture(t, "Equinox-2026-09.as"),
			"Solstice-2025-12.as": fixture(t, "Solstice-2025-12.as"),
		})
		d.openList()
		for _, f := range []string{"Equinox-2026-09.as", "anna.as", "Solstice-2025-12.as"} {
			d.tick(f)
		}
		d.key(enterKey)
		d.settle()
		if f, _ := d.form(); escTitle(f) != "Use the file name" {
			t.Errorf("in a batch the form's Esc reads %q", escTitle(f))
		}
		d.key(key)
		d.settle()
		f, ok := d.form()
		if !ok || f.chart.Source.File != "Solstice-2025-12.as" {
			t.Fatalf("%s: the next form is not Solstice's: %v (opened %v, reports %q)", key, kinds(d.m), opened(d.m), d.m.Reports())
		}
		if got := strings.Join(opened(d.m), ","); got != "Anna,Equinox-2026-09" {
			t.Errorf("%s: opened %s", key, got)
		}
		for _, r := range d.m.Reports() {
			if strings.Contains(r, "not opened") {
				t.Errorf("%s said %q", key, r)
			}
		}
	}
	if got := escTitle(titleForm{}); got != "Back" {
		t.Errorf("outside a batch Esc reads %q", got)
	}
}

// escTitle is the title form's Esc as the bar names it.
func escTitle(f titleForm) string {
	for _, e := range chartTitleBindings() {
		if e.ID == keys.BindingClose {
			return e.TitleFor(f.KeyBar(keys.Context{}))
		}
	}
	return ""
}

// A window with no session reads the chart from the charts folder, taking
// no copy, and its title form writes nothing: the write is refused (old
// TestAWindowWithNoSessionRenamesNothing, for the title at a pick).
func TestAWindowWithNoSessionCopiesAndTitlesNothing(t *testing.T) {
	d, dir := chartsScreen(t, false, map[string]string{"anna.as": annaPool, "NoPlace.as": noPlaceAs})
	d.openList()
	d.pick("anna.as")
	if got := d.m.sit.Slots().All()[0].Chart.Source.File; charts(d.m) != 1 || got != "anna.as" {
		t.Fatalf("opened %d charts, reading %q", charts(d.m), got)
	}
	d.openList()
	d.pick("NoPlace.as")
	d.typed("Constructed One")
	d.key(tea.KeyMsg{Type: tea.KeyTab})
	d.typed("Nowhere")
	d.key(enterKey)
	d.settle()
	f, ok := d.form()
	if !ok || f.refusal != errNoSession.Error() || f.saving {
		t.Fatalf("the write was not refused: %+v", f)
	}
	if said(d.m, "the chart was not renamed, this window no longer holds its session") != 1 {
		t.Errorf("reports %q", d.m.Reports())
	}
	if readFile(t, filepath.Join(dir, "NoPlace.as")) != noPlaceAs {
		t.Error("the charts folder's file changed")
	}
}

// K and J move the chart under the cursor and the cursor follows; nothing
// moves past the top or below Now, and only on the Chart panel (old
// TestCapitalKAndJMoveAChart).
func TestCapitalKAndJMoveAChart(t *testing.T) {
	d, _ := chartsScreen(t, true, nil)
	d.m = withCharts(t, d.m, "Anna", "Bruno", "Cleo")
	d.m = d.m.focusTo(PanelChart)
	d.key(runes("K"))
	if got := strings.Join(opened(d.m), ","); got != "Anna,Cleo,Bruno" || d.m.sit.Cursor() != 1 {
		t.Fatalf("K: %s, cursor %d", got, d.m.sit.Cursor())
	}
	d.key(runes("J"), runes("J"))
	if got := strings.Join(opened(d.m), ","); got != "Anna,Bruno,Cleo" || d.m.sit.Cursor() != 2 {
		t.Errorf("J J: %s, cursor %d; Cleo stays above Now", got, d.m.sit.Cursor())
	}
	d.key(runes("K"), runes("K"), runes("K"))
	if got := strings.Join(opened(d.m), ","); got != "Cleo,Anna,Bruno" || d.m.sit.Cursor() != 0 {
		t.Errorf("K K K: %s, cursor %d", got, d.m.sit.Cursor())
	}
	d.m = d.m.focusTo(PanelBodies)
	d.key(runes("J"))
	if got := strings.Join(opened(d.m), ","); got != "Cleo,Anna,Bruno" {
		t.Errorf("J on Bodies moved a chart: %s", got)
	}
}

// A fresh start selects nothing; Space selects nothing while only Now is
// open, and the bar does not offer it; once a chart is open Space selects and
// deselects the chart under the cursor, Now included (old
// TestAFreshStartHasNothingSelected, TestSpaceSelectsNothingWhileOnlyTheFloatingSlotIsOpen,
// TestKeyBarOffersSelectOnlyWithAChartOpen, TestSpaceSelectsAnySlotOnceAChartIsOpen).
func TestSpaceSelectsOnlyOnceAChartIsOpen(t *testing.T) {
	d, _ := chartsScreen(t, true, nil)
	d.m = d.m.focusTo(PanelChart)
	if d.m.sit.Slots().SelectedCount() != 0 {
		t.Fatal("a fresh start has a selection")
	}
	d.key(spaceKey)
	if d.m.sit.Slots().SelectedCount() != 0 || strings.Contains(bar(d.m), "Select") {
		t.Fatalf("Space with Now alone: %d selected, bar %q", d.m.sit.Slots().SelectedCount(), bar(d.m))
	}
	d.m = withCharts(t, d.m, "Anna")
	if !strings.Contains(bar(d.m), "Select") {
		t.Errorf("the bar does not offer Select with a chart open: %q", bar(d.m))
	}
	d.key(spaceKey)
	if !d.m.sit.Slots().SlotSelected(0) {
		t.Fatal("Space did not select the open chart")
	}
	d.key(tea.KeyMsg{Type: tea.KeyDown}, spaceKey)
	if !d.m.sit.Slots().SlotSelected(1) {
		t.Error("Space did not select Now once a chart is open")
	}
	d.key(spaceKey)
	if d.m.sit.Slots().SlotSelected(1) || d.m.sit.Slots().SelectedCount() != 1 {
		t.Error("a second Space did not deselect Now")
	}
}

// Up and down walk the Chart panel's cursor and stop at both ends; with Now
// alone they do nothing (old TestCycleSlotCursor_FloatingOnly_NoOp,
// _TwoSlots_StopsAtBothEnds, TestSlotCycleKeyBindings_DispatchToHandler).
func TestUpAndDownWalkTheChartsAndStopAtBothEnds(t *testing.T) {
	d, _ := chartsScreen(t, true, nil)
	d.m = d.m.focusTo(PanelChart)
	d.key(tea.KeyMsg{Type: tea.KeyUp}, tea.KeyMsg{Type: tea.KeyDown})
	if d.m.sit.Cursor() != 0 {
		t.Fatalf("with Now alone the cursor moved to %d", d.m.sit.Cursor())
	}
	d.m = withCharts(t, d.m, "Anna")
	for _, step := range []struct {
		key  tea.KeyMsg
		want int
	}{{tea.KeyMsg{Type: tea.KeyDown}, 1}, {tea.KeyMsg{Type: tea.KeyDown}, 1}, {tea.KeyMsg{Type: tea.KeyUp}, 0}, {tea.KeyMsg{Type: tea.KeyUp}, 0}} {
		d.key(step.key)
		if d.m.sit.Cursor() != step.want {
			t.Errorf("%s: cursor %d, want %d", step.key, d.m.sit.Cursor(), step.want)
		}
	}
	d.m = d.m.focusTo(PanelStatus)
	d.key(tea.KeyMsg{Type: tea.KeyDown})
	if d.m.sit.Cursor() != 0 {
		t.Error("down on Status moved the Chart cursor")
	}
}

// Once nothing is owed, no engine reader is left out: a pick runs a copy, a
// read and the charts folder's scan, and when all have landed the screen runs
// no command, so a recorder that waits for every command to return is not
// held (the judge's "a command never returned").
func TestNoReaderIsLeftOutOnceNothingIsOwed(t *testing.T) {
	d, _ := chartsScreen(t, true, map[string]string{"anna.as": annaPool})
	d.openList()
	d.pick("anna.as")
	for range 50 {
		if len(d.cmds) == 0 || d.m.eng.Pending() == 0 {
			break // a reader out now would wait for ever: not stepped
		}
		d.step()
	}
	if p := d.m.eng.Pending(); p != 0 {
		t.Fatalf("%d answers still owed after the pick", p)
	}
	if d.m.readers != 0 {
		t.Errorf("%d engine readers left out with nothing owed", d.m.readers)
	}
}
