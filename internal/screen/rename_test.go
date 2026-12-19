package screen

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/testenv"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
)

// Rename: ctrl+r in the chart list opens the title form as a rename, written
// through the session's copy. Ported from the old screen's rename_test.go and
// the rename cases of copy_r1_test.go, copy_r2_test.go and title_form_test.go,
// driving the screen by its messages. Every chart is a constructed synthetic
// input, read and written by the real Astrolog.

const titledChart = "@AI780  ; Astrolog chart info.\n-qb Sep 23 1995 6:00pm DT 1E 11:34E 48:08N\n-zi \"Constructed Titled\" \"Munich, Germany\"\n"

// renamePool is a titled chart, an untitled one, a full one, and one more
// titled chart sorting first, so a cursor landing on row 0 by accident
// cannot pass for one landing on the renamed chart.
func renamePool(t *testing.T) map[string]string {
	return map[string]string{
		"Titled.as":           titledChart,
		"Aaa.as":              strings.Replace(titledChart, "Constructed Titled", "Aaa Fixture", 1),
		"Equinox-2026-09.as":  fixture(t, "Equinox-2026-09.as"),
		"FullMoon-2026-02.as": fixture(t, "FullMoon-2026-02.as"),
	}
}

var ctrlRKey = tea.KeyMsg{Type: tea.KeyCtrlR}

// ctrlR is ctrl+r in the list with what it asks answered.
func (d *chartsDriver) ctrlR() {
	d.t.Helper()
	d.key(ctrlRKey)
	d.settle()
}

// erase backspaces the form's focused field empty.
func (d *chartsDriver) erase() {
	f, _ := d.form()
	for range []rune(f.fields.Fields[f.fields.Focus].Value) {
		d.key(tea.KeyMsg{Type: tea.KeyBackspace})
	}
}

// renameWith renames file through the keys: an empty title or place leaves
// that field as ctrl+r filled it in. The write and what it asks are answered.
func (d *chartsDriver) renameWith(file, title, place string) {
	d.t.Helper()
	d.cursorTo(file)
	d.ctrlR()
	if f, ok := d.form(); !ok || !f.rename {
		d.t.Fatalf("ctrl+r did not open the rename form: %v", kinds(d.m))
	}
	if title != "" {
		d.erase()
		d.typed(title)
	}
	if place != "" {
		d.key(tea.KeyMsg{Type: tea.KeyTab})
		d.erase()
		d.typed(place)
	}
	d.key(enterKey)
	d.settle()
	if f, ok := d.form(); ok {
		d.t.Fatalf("the write was refused: %q (reports %q)", f.refusal, d.m.Reports())
	}
}

// ctrl+r on a chart file opens the title form holding what the file states
// now, as values to edit, and asks nothing (old TestCtrlROpensRenameForm).
func TestCtrlROpensRenameForm(t *testing.T) {
	for _, tc := range []struct {
		file, title, titleHint, place string
	}{
		{"Titled.as", "Constructed Titled", "Constructed Titled", "Munich, Germany"},
		{"Equinox-2026-09.as", "", "Equinox-2026-09", "Bremen, Germany"},
	} {
		t.Run(tc.file, func(t *testing.T) {
			d, _ := chartsScreen(t, true, renamePool(t))
			d.openList()
			d.cursorTo(tc.file)
			d.key(ctrlRKey)
			f, ok := d.form()
			if !ok || !f.rename || d.m.eng.Pending() != 0 {
				t.Fatalf("ctrl+r: popups %v, pending %d; want the rename form and nothing asked", kinds(d.m), d.m.eng.Pending())
			}
			if fl := f.fields.Fields; fl[0].Value != tc.title || fl[0].Placeholder != tc.titleHint || fl[1].Value != tc.place {
				t.Errorf("fields = %+v, want title %q hint %q place %q", fl, tc.title, tc.titleHint, tc.place)
			}
			if f.chart.Source.File != tc.file {
				t.Errorf("the form renames %s, want %s", f.chart.Source.File, tc.file)
			}
			if plain := ansi.Strip(renderTitleForm(f, plainCfg, 132, 40)); !strings.Contains(plain, "Please enter a new title or place for "+tc.file+".") {
				t.Errorf("the form does not ask for a new title or place:\n%s", plain)
			}
		})
	}
}

// ctrl+r opens on every chart file, whatever else it holds: FullMoon carries
// a house-system line. Opening the form says nothing and changes no file
// (old TestCtrlROpensOnEveryChartFile).
func TestCtrlROpensOnEveryChartFile(t *testing.T) {
	d, dir := chartsScreen(t, true, renamePool(t))
	path := filepath.Join(dir, "FullMoon-2026-02.as")
	before := readFile(t, path)
	d.openList()
	d.typed("Full")
	said := len(d.m.Reports())
	d.cursorTo("FullMoon-2026-02.as")
	d.ctrlR()
	if f, ok := d.form(); !ok || !f.rename || f.chart.Source.File != "FullMoon-2026-02.as" {
		t.Fatalf("ctrl+r on a full chart file did not open its rename form: %v", kinds(d.m))
	}
	if got := d.m.Reports()[said:]; len(got) != 0 {
		t.Errorf("opening the form said %q", got)
	}
	if readFile(t, path) != before {
		t.Error("opening the form changed the file")
	}
}

// A changed title or place is written into the session's copy, taken first
// for a chart not yet open; the charts folder's file keeps its bytes and the
// version replaced is the one revision. The list comes back with its filter
// cleared, read again, the cursor on the renamed chart, and nothing opens
// (old TestRenameWritesAndReturnsToPicker).
func TestRenameWritesAndReturnsToTheList(t *testing.T) {
	for _, tc := range []struct {
		name, filter, title, place string
	}{
		{"title", "", "Constructed Renamed", ""},
		// The cursor can only land on the chart if the filter was cleared.
		{"filter typed", "Titl", "Zed Fixture", ""},
		// A changed place alone is a change: it is written, the title kept.
		{"place only", "", "", "Munich, Bavaria"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, dir := chartsScreen(t, true, renamePool(t))
			path := filepath.Join(dir, "Titled.as")
			d.openList()
			if tc.filter != "" {
				d.typed(tc.filter)
			}
			d.renameWith("Titled.as", tc.title, tc.place)
			title, place := tc.title, tc.place
			if title == "" {
				title = "Constructed Titled"
			}
			if place == "" {
				place = "Munich, Germany"
			}
			l, ok := d.list()
			if !ok || !l.loaded || l.FilterText != "" || len(d.m.popups) != 1 {
				t.Fatalf("want the list back, read, filter cleared: %v loaded %v filter %q", kinds(d.m), l.loaded, l.FilterText)
			}
			if row := l.Matches[l.Cursor]; row.Source.File != "Titled.as" {
				t.Errorf("the cursor is on %s, want Titled.as", row.Source.File)
			}
			if len(opened(d.m)) != 0 {
				t.Errorf("the rename opened %v", opened(d.m))
			}
			if readFile(t, path) != titledChart {
				t.Errorf("the charts folder's file changed:\n%s", readFile(t, path))
			}
			h := d.m.opt.Session
			cp, held := h.CopyOf("Titled.as")
			if !held || !strings.Contains(readFile(t, h.CopyPath(cp.File)), `-zi "`+title+`" "`+place+`"`) {
				t.Fatalf("the copy does not carry the new title and place (held %v)", held)
			}
			revs := h.Session().Revisions
			if len(revs) != 1 {
				t.Fatalf("revisions = %+v, want one", revs)
			}
			rp := filepath.Join(h.Dir(), ".revisions", revs[0].ID)
			if fi, err := os.Stat(rp); err != nil || fi.Mode().Perm() != 0o400 || readFile(t, rp) != titledChart {
				t.Errorf("the old version: %v %v", fi, err)
			}
			if n := said(d.m, `Titled.as is now named "`+title+`"`); n != 1 {
				t.Errorf("the write was said %d times: %q", n, d.m.Reports())
			}
		})
	}
}

// Unchanged fields, an empty title, or Esc write nothing and go back to the
// list as it was (old TestRenameNoChangeWritesNothing).
func TestRenameNoChangeWritesNothing(t *testing.T) {
	for _, tc := range []struct {
		name string
		do   func(d *chartsDriver)
	}{
		{"unchanged", func(d *chartsDriver) { d.key(enterKey) }},
		{"retyped the same", func(d *chartsDriver) { d.erase(); d.typed("Constructed Titled "); d.key(enterKey) }},
		{"empty title", func(d *chartsDriver) { d.erase(); d.key(enterKey) }},
		{"esc", func(d *chartsDriver) { d.erase(); d.typed("Constructed Other"); d.key(escKey) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, dir := chartsScreen(t, true, renamePool(t))
			path := filepath.Join(dir, "Titled.as")
			d.openList()
			d.typed("Titled")
			d.cursorTo("Titled.as")
			before, _ := d.list()
			d.ctrlR()
			if _, ok := d.form(); !ok {
				t.Fatalf("ctrl+r did not open the form: %v", kinds(d.m))
			}
			tc.do(d)
			d.settle()
			l, ok := d.list()
			if !ok || len(d.m.popups) != 1 || l.FilterText != before.FilterText || l.Cursor != before.Cursor {
				t.Errorf("the list is not as it was: %v filter %q cursor %d", kinds(d.m), l.FilterText, l.Cursor)
			}
			if readFile(t, path) != titledChart || copies(d.m) != 0 || d.m.eng.Pending() != 0 {
				t.Error("something was written or asked")
			}
			if said(d.m, " is now named ") != 0 {
				t.Errorf("said a write: %q", d.m.Reports())
			}
		})
	}
}

// ctrl+r is the chart list's key, on its bar between Open and Cancel and in
// Keybindings over it; on the main screen it changes nothing (old
// TestCtrlRIsDeclared).
func TestCtrlRIsDeclared(t *testing.T) {
	d, _ := chartsScreen(t, true, renamePool(t))
	listed := false
	for _, e := range openChartBindings() {
		if e.ID == keys.BindingRename && e.Title == "Rename" {
			listed = true
			if !e.Bar {
				t.Error("ctrl+r is not on the list's key bar")
			}
		}
	}
	if !listed {
		t.Error("ctrl+r is not in the list's table")
	}
	view, said := d.m.View(), len(d.m.Reports())
	if strings.Contains(ansi.Strip(view), "Rename") {
		t.Error("the main screen offers Rename")
	}
	d.key(ctrlRKey)
	d.settle()
	if d.m.View() != view || len(d.m.popups) != 0 || len(d.m.Reports()) != said {
		t.Error("ctrl+r on the main screen changed the screen or the Log")
	}
	d.openList()
	d.cursorTo("Titled.as")
	bar := ansi.Strip(d.m.keyBar())
	open, rename, cancel := strings.Index(bar, "Open"), strings.Index(bar, "Rename"), strings.Index(bar, "Cancel")
	if open < 0 || rename < open || cancel < rename {
		t.Errorf("the list's bar reads %q, want Rename between Open and Cancel", bar)
	}
	d.key(keyMsg("?"))
	if !strings.Contains(boxText(d.m), "Rename") {
		t.Errorf("Keybindings over the list does not offer Rename:\n%s", boxText(d.m))
	}
}

// Renaming an open chart changes the name it is shown and remembered under,
// in place: the chart keeps its row, its moment and its place; its record
// changes in its -zi line only; the copy carries the rename and the charts
// folder's file keeps its bytes; the old version is the one revision; the row
// carries the mark of a copy that differs from its file (old
// TestRenameAnchoredUpdatesNameOnly).
func TestRenameAnchoredUpdatesNameOnly(t *testing.T) {
	for _, tc := range []struct {
		name, title, place, want string
	}{
		{"title", "Zed One", "", "Zed One"},
		{"place only", "", "Munich, Bavaria", "Constructed Titled"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, dir := chartsScreen(t, true, renamePool(t))
			d.openList()
			d.pick("Titled.as")
			if got := opened(d.m); len(got) != 1 || got[0] != "Constructed Titled" {
				t.Fatalf("precondition: opened %v (reports %q)", got, d.m.Reports())
			}
			before := d.m.sit.Slots().All()[0]
			cursor := d.m.sit.Cursor()
			d.openList()
			d.renameWith("Titled.as", tc.title, tc.place)
			slots := d.m.sit.Slots()
			after := slots.All()[0]
			if slots.AnchoredCount() != 1 || d.m.sit.Cursor() != cursor || !after.Time.Equal(before.Time) || after.Location != before.Location || after.Chart.Source != before.Chart.Source {
				t.Fatalf("the rename moved the chart: %+v, was %+v", after, before)
			}
			if after.Chart.Name != tc.want || (tc.title != "" && after.Chart.Label.Name != tc.want) {
				t.Errorf("name %q label %+v, want %q", after.Chart.Name, after.Chart.Label, tc.want)
			}
			zi := regexp.MustCompile(`(?m)^-zi .*$`)
			if zi.ReplaceAllString(after.Chart.Record, "") != zi.ReplaceAllString(before.Chart.Record, "") || after.Chart.Record == before.Chart.Record {
				t.Errorf("the record changed outside its -zi line, or not at all:\n%s\nwas\n%s", after.Chart.Record, before.Chart.Record)
			}
			if tc.place != "" && !strings.Contains(after.Chart.Record, tc.place) {
				t.Errorf("the record does not carry the new place:\n%s", after.Chart.Record)
			}
			if got := readFile(t, filepath.Join(dir, "Titled.as")); got != titledChart {
				t.Errorf("the charts folder's file changed:\n%s", got)
			}
			h := d.m.opt.Session
			if copied := readFile(t, h.CopyPath(after.Chart.Source.File)); !strings.Contains(copied, tc.want) || copied == titledChart {
				t.Errorf("the copy does not carry the rename:\n%s", copied)
			}
			if revs := h.Session().Revisions; len(revs) != 1 {
				t.Errorf("revisions = %+v, want one", revs)
			}
			if !d.m.withDiffers(slots).All()[0].Chart.Differs {
				t.Error("the row carries no mark of a copy that differs from its file")
			}
			d.key(escKey)
			if view := ansi.Strip(d.m.View()); tc.title != "" && (!strings.Contains(view, tc.want) || strings.Contains(view, "Constructed")) {
				t.Errorf("the Chart panel does not show the new name:\n%s", view)
			}
		})
	}
}

// ctrl+r on a chart the session holds starts from the copy, read first, not
// from the charts folder's row (old TestCtrlRStartsFromTheCopyNotThePoolRow).
func TestCtrlRStartsFromTheCopyNotThePoolRow(t *testing.T) {
	d, _ := chartsScreen(t, true, map[string]string{"anna.as": annaPool})
	d.openList()
	d.pick("anna.as")
	d.openList()
	l, _ := d.list()
	if _, err := question.RetitleCopy(context.Background(), d.m.opt.Session, l.Matches[0], "Anna Two", "Munich, Germany"); err != nil {
		t.Fatal(err)
	}
	d.cursorTo("anna.as")
	d.key(ctrlRKey)
	if _, ok := d.form(); ok || d.m.eng.Pending() == 0 {
		t.Fatal("the form opened on the list's row, or nothing was read")
	}
	d.settle()
	if f, ok := d.form(); !ok || !f.rename || f.fields.Fields[0].Value != "Anna Two" {
		t.Errorf("the form holds %+v", f.fields.Fields)
	}
}

// The read for an older ctrl+r never opens the form of a newer one, though
// its answer was decided first (old
// TestAnOlderRenameSeedNeverOpensTheFormOfANewerOne).
func TestAnOlderRenameSeedNeverOpensTheFormOfANewerOne(t *testing.T) {
	for _, decided := range []bool{false, true} {
		name := map[bool]string{false: "both asked at once", true: "anna decided before bob was asked"}[decided]
		t.Run(name, func(t *testing.T) {
			bob := strings.Replace(annaPool, `"Anna"`, `"Bob"`, 1)
			d, _ := chartsScreen(t, true, map[string]string{"anna.as": annaPool, "bob.as": bob})
			d.openList()
			d.pick("anna.as")
			d.openList()
			d.pick("bob.as")
			d.openList()
			l, _ := d.list()
			for _, c := range l.Matches {
				if _, err := question.RetitleCopy(context.Background(), d.m.opt.Session, c, c.Name+" Two", "Munich, Germany"); err != nil {
					t.Fatal(err)
				}
			}
			d.cursorTo("anna.as")
			d.key(ctrlRKey)
			var late tea.Msg
			if decided {
				reader := d.cmds[len(d.cmds)-1]
				d.cmds = d.cmds[:len(d.cmds)-1]
				late = reader()
			}
			d.cursorTo("bob.as")
			d.key(ctrlRKey)
			if late != nil {
				d.deliver(late)
			}
			d.settle()
			f, ok := d.form()
			if !ok {
				t.Fatalf("no rename form: %v", kinds(d.m))
			}
			if got := f.fields.Fields[0].Value; got != "Bob Two" || f.chart.Source.File != "bob.as" {
				t.Errorf("the form holds %q for %s, want Bob's copy", got, f.chart.Source.File)
			}
		})
	}
}

// A rename that failed after its commit point says its one line, and nothing
// of the later step: there is no large log yet, and the Log states what is
// true, the rename (old TestARenameAfterCommitReachesTheLargeLogOnly).
func TestARenameAfterCommitSaysOnlyTheRename(t *testing.T) {
	d, _ := chartsScreen(t, true, map[string]string{"anna.as": annaPool})
	r := question.Retitled{File: "c_" + strings.Repeat("b", 32) + ".as", Name: "Anna Two", AfterCommit: &store.AfterCommitError{Err: errors.New("a folder could not be flushed")}}
	m := d.m.sayTitled(r)
	if said(m, `is now named "Anna Two"`) != 1 || said(m, "flushed") != 0 {
		t.Errorf("reports = %q", m.Reports())
	}
}

// A window with no session opens the form, and its write is refused in the
// Log and in the form; the charts folder is not touched (old
// TestARenameInAWindowWithNoSessionIsRefusedThroughTheKeys).
func TestARenameInAWindowWithNoSessionIsRefusedThroughTheKeys(t *testing.T) {
	d, dir := chartsScreen(t, false, map[string]string{"anna.as": annaPool})
	d.openList()
	d.cursorTo("anna.as")
	d.ctrlR()
	if f, ok := d.form(); !ok || !f.rename {
		t.Fatalf("no rename form: %v", kinds(d.m))
	}
	d.erase()
	d.typed("Anna Two")
	d.key(enterKey)
	d.settle()
	if said(d.m, "the chart was not renamed, this window no longer holds its session") != 1 {
		t.Errorf("the Log does not say the rename was refused: %q", d.m.Reports())
	}
	if f, ok := d.form(); !ok || f.refusal == "" {
		t.Error("the form did not stay open with the refusal")
	}
	if readFile(t, filepath.Join(dir, "anna.as")) != annaPool {
		t.Error("the charts folder changed")
	}
}

// The rename takes its copy from the charts folder the session holds, though
// SEXTILE_CHARTS_DIR names another folder before Enter, one holding a file of
// the same name and the same bytes: neither folder changes (old
// TestRenameActsOnThePickersFolder).
func TestRenameActsOnTheSessionsChartsFolder(t *testing.T) {
	eq := fixture(t, "Equinox-2026-09.as")
	d, a := chartsScreen(t, true, map[string]string{"Equinox-2026-09.as": eq})
	b := testenv.Dir(t)
	if err := os.WriteFile(filepath.Join(b, "Equinox-2026-09.as"), []byte(eq), 0o600); err != nil {
		t.Fatal(err)
	}
	d.openList()
	d.cursorTo("Equinox-2026-09.as")
	d.ctrlR()
	t.Setenv("SEXTILE_CHARTS_DIR", b)
	before := folder(t, b)
	d.typed("Constructed One")
	d.key(enterKey)
	d.settle()
	h := d.m.opt.Session
	cp, held := h.CopyOf("Equinox-2026-09.as")
	if !held || !strings.Contains(readFile(t, h.CopyPath(cp.File)), "Constructed One") {
		t.Fatalf("the session's copy was not renamed (reports %q)", d.m.Reports())
	}
	if readFile(t, filepath.Join(a, "Equinox-2026-09.as")) != eq || folder(t, b) != before {
		t.Error("a charts folder changed")
	}
}

// A rename whose form was closed while it wrote is said once when it lands,
// opens nothing and brings no list back, and the open chart takes its new
// title: the screen never shows a title its file no longer holds.
func TestARenameLandingAfterEscStillRetitlesTheOpenChart(t *testing.T) {
	d, _ := chartsScreen(t, true, renamePool(t))
	d.openList()
	d.pick("Titled.as")
	d.openList()
	d.cursorTo("Titled.as")
	d.ctrlR()
	d.erase()
	d.typed("Zed One")
	d.key(enterKey)
	d.key(escKey) // the form closes while the write runs
	d.key(escKey) // and the list
	d.settle()
	if len(d.m.popups) != 0 {
		t.Errorf("popups %v after the late landing", kinds(d.m))
	}
	if got := opened(d.m); len(got) != 1 || got[0] != "Zed One" {
		t.Errorf("open charts %v, want the renamed one", got)
	}
	if said(d.m, `Titled.as is now named "Zed One"`) != 1 {
		t.Errorf("reports = %q", d.m.Reports())
	}
}

// Esc in the list while the copy is read for the form opens no form, though
// the read's answer was decided before the Esc.
func TestEscInTheListFencesTheReadForTheForm(t *testing.T) {
	for _, decided := range []bool{false, true} {
		t.Run(map[bool]string{false: "asked", true: "decided"}[decided], func(t *testing.T) {
			d, _ := chartsScreen(t, true, map[string]string{"anna.as": annaPool})
			d.openList()
			d.pick("anna.as")
			d.openList()
			d.cursorTo("anna.as")
			d.key(ctrlRKey)
			var late tea.Msg
			if decided {
				reader := d.cmds[len(d.cmds)-1]
				d.cmds = d.cmds[:len(d.cmds)-1]
				late = reader()
			}
			d.key(escKey)
			if late != nil {
				d.deliver(late)
			}
			d.settle()
			if len(d.m.popups) != 0 {
				t.Errorf("popups %v after Esc", kinds(d.m))
			}
		})
	}
}

// A chart the session holds, renamed in the list, shows its new title there
// at once, as the Chart panel does: the list's row of a file the session holds
// a copy of reads the copy's title. The charts folder's file is not changed.
func TestARenamedChartShowsItsNewTitleInTheList(t *testing.T) {
	d, dir := chartsScreen(t, true, renamePool(t))
	d.openList()
	d.pick("Titled.as")
	d.openList()
	d.renameWith("Titled.as", "Zed One", "")
	l, ok := d.list()
	if !ok {
		t.Fatalf("the list is not open again after the rename: %v", kinds(d.m))
	}
	i := slices.IndexFunc(l.Matches, func(c store.NamedChart) bool { return c.Source.File == "Titled.as" })
	if i < 0 || l.Matches[i].Name != "Zed One" {
		t.Fatalf("the list's row of Titled.as: %+v", l.Matches)
	}
	if got := readFile(t, filepath.Join(dir, "Titled.as")); got != titledChart {
		t.Errorf("the charts folder's file changed:\n%s", got)
	}
	d.key(escKey)
	d.openList()
	if l, _ := d.list(); !slices.ContainsFunc(l.Matches, func(c store.NamedChart) bool { return c.Name == "Zed One" }) {
		t.Errorf("the list opened again shows the old title: %+v", l.Matches)
	}
}
