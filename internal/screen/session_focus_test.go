package screen

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/testenv"
)

// Where the screen stood comes back by name: the chart under the cursor, the
// focused panel, Details' tab for it, Details attached and the comparison's
// pair, after a quit and a new start.
func TestTheFocusComesBackByName(t *testing.T) {
	twoCharts(t)
	d := startRestored(t)
	if d.m.sit.Cursor() != d.slots().AnchoredCount() {
		t.Fatal("the restore did not start on Now")
	}
	d.m, _ = d.m.apply(door.ActOf(func(a *door.Act) { a.Sitting(sitting.PairChosen{Step: +1}) }))
	if d.m.sit.Scene().Pair == nil {
		t.Fatal("no pair chosen to keep")
	}
	d.m, _ = d.m.apply(door.ActOf(func(a *door.Act) { a.Focus(state.PanelBodies) }))
	d.m.st, _ = state.Step(d.m.st, state.DetailsTab{Panel: state.PanelBodies, Tab: "tpl:moon"})
	d.m.st, _ = state.Step(d.m.st, state.Attach{On: true, Restore: "aspects", HasRestore: true})
	if err := d.quitBy(tea.KeyMsg{Type: tea.KeyCtrlC}).WriteErr(); err != nil {
		t.Fatal(err)
	}

	d = startRestored(t)
	sc := d.m.sit.Scene()
	if d.m.sit.Cursor() != d.slots().AnchoredCount() {
		t.Errorf("the cursor is on %d, want Now", d.m.sit.Cursor())
	}
	if sc.Pair == nil || focusKey(sc.Slots, sc.Pair.Right) != focusFloating {
		t.Errorf("the pair did not come back: %+v", sc.Pair)
	}
	f := d.m.st.Focus()
	if f.Panel != state.PanelBodies {
		t.Errorf("the focused panel is %v, want Bodies", f.Panel)
	}
	if got := f.Details.Tab[state.PanelBodies]; got != "tpl:moon" {
		t.Errorf("Details' tab for Bodies is %q", got)
	}
	if !f.Details.Attached || f.Details.Restore != "aspects" || !f.Details.HasRestore {
		t.Errorf("Details attached = %+v", f.Details)
	}

	// Bob moved above Anna, the cursor on him, Details attached from the
	// Chart's own tab.
	d.m.st, _ = state.Step(d.m.st, state.Attach{On: false})
	d.m, _ = d.m.apply(door.ActOf(func(a *door.Act) {
		a.Sitting(sitting.ChartMoved{Index: chartAt(d, "Bob"), By: -1})
		a.Sitting(sitting.CursorTo{Index: 0})
	}))
	d.m.st, _ = state.Step(d.m.st, state.Attach{On: true, HasRestore: true})
	if d.slots().All()[0].Chart.Name != "Bob" || d.m.sit.Cursor() != 0 {
		t.Fatal("Bob did not move above Anna under the cursor")
	}
	if err := d.quitBy(tea.KeyMsg{Type: tea.KeyCtrlC}).WriteErr(); err != nil {
		t.Fatal(err)
	}
	d = startRestored(t)
	if i := d.m.sit.Cursor(); i != 0 || d.slots().All()[0].Chart.Name != "Bob" {
		t.Errorf("the cursor is on %d, want Bob first", i)
	}
	if f := d.m.st.Focus().Details; !f.Attached || !f.HasRestore || f.Restore != "" {
		t.Errorf("Details attached from the Chart's own tab came back as %+v", f)
	}
}

// A focus naming what is no longer there leaves it out: a chart not back puts
// the cursor on Now; an unknown panel, tab line or pair changes nothing.
func TestAFocusOnWhatIsGoneIsLeftOut(t *testing.T) {
	twoCharts(t)
	h := open(t)
	s := h.Session()
	// Written on a chart now gone, its pair Anna with it, whose right-hand
	// chart was Now: Now's own row has a pair of the same right-hand chart,
	// Anna with Now, which is not the one chosen.
	s.Focus = store.Focus{Chart: "file:gone.as 2020-01-01T00:00:00Z", Panel: "nonsense",
		Tabs: []string{"bogus", "nowhere tab", "pair floating", "attached", "attached x"}}
	writeSession(t, h, s)
	d := startRestored(t)
	if i := d.m.sit.Cursor(); i != d.slots().AnchoredCount() {
		t.Errorf("the cursor is on %d, want Now", i)
	}
	f := d.m.st.Focus()
	if f.Panel != state.PanelChart || f.Details.Attached || len(f.Details.Tab) != 0 {
		t.Errorf("focus = %+v, want the start's", f)
	}
	if len(d.m.sit.Scene().Pairs) == 0 {
		t.Fatal("Now has no pairs: the fixture proves nothing")
	}
	if d.m.sit.Scene().Pair != nil {
		t.Error("the pair of a chart not back was chosen for Now")
	}
	d.m.opt.Session.Close()

	h = open(t)
	s = h.Session()
	s.Focus = store.Focus{Chart: "floating", Panel: "details"}
	writeSession(t, h, s)
	d = startRestored(t)
	if f := d.m.st.Focus(); f.Panel != state.PanelChart {
		t.Errorf("a focus on Details put the ring's focus on %v", f.Panel)
	}
}

// A file and a chart typed in whose id is spelled like it are two charts.
func TestAFileAndAnIdSpelledAlikeAreTwoKeys(t *testing.T) {
	var file, typed store.SessionChart
	file.Source = store.ChartSource{Kind: store.ChartKindFile, File: "id:anna.as"}
	typed.ID = "anna.as"
	if focusChartKey(file, restoreNow) == focusChartKey(typed, restoreNow) {
		t.Error("one key names both")
	}
}

// A quit before the charts were set up keeps the focus read.
func TestAQuitBeforeTheChartsKeepsTheFocus(t *testing.T) {
	sessionSandbox(t)
	h := open(t)
	s := h.Session()
	s.Focus = store.Focus{Chart: "floating", Panel: "bodies", Tabs: []string{"bodies tpl:moon"}}
	writeSession(t, h, s)
	h = open(t)
	if err := quit(t, started(New(Options{Session: h}), nil)).WriteErr(); err != nil {
		t.Fatal(err)
	}
	h.Close()
	h = open(t)
	defer h.Close()
	if f := h.Session().Focus; f.Panel != "bodies" || len(f.Tabs) != 1 {
		t.Errorf("the focus after the quit is %+v", f)
	}
}

// A pair whose other chart is a pool file restored as a copy is still the
// pair once the copy is in.
func TestAPairWithAPoolFileFollowsItsCopy(t *testing.T) {
	dir := sessionSandbox(t)
	pool(t, "anna.as", annaPool)
	pool(t, "bob.as", bobPool)
	h := open(t)
	anna, bob := copyIn(t, h, "anna.as"), copyIn(t, h, "bob.as")
	h.Close()
	if err := os.RemoveAll(dir); err != nil { // a session of an earlier version held no copies
		t.Fatal(err)
	}
	anna.Source.File, bob.Source.File = "anna.as", "bob.as"
	h = open(t)
	s := h.Session()
	s.Slots = []store.SessionSlot{{Chart: anna, Usable: true, Selected: true}, {Chart: bob, Usable: true, Selected: true}}
	s.Focus = store.Focus{Chart: focusChartKey(anna, anna.When), Panel: "chart", Tabs: []string{"baseline " + focusChartKey(anna, anna.When), "pair " + focusChartKey(bob, bob.When)}}
	writeSession(t, h, s)

	d := startRestored(t)
	sc := d.m.sit.Scene()
	if !store.IsCopyFile(d.slots().All()[1].Chart.Source.File) {
		t.Fatal("Bob was not copied in")
	}
	if sc.Pair == nil || sc.Pair.Right.Chart.Name != "Bob" {
		t.Errorf("the pair after Bob's copy is %+v, want Anna with Bob", sc.Pair)
	}
}

// A chart whose file cannot be copied in is set aside: the quit writes it
// aside, Status' Session tab names it with its file, and a later start keeps it.
func TestAChartThatCannotBeCopiedIsSetAsideAndKept(t *testing.T) {
	sessionSandbox(t)
	pool(t, "anna.as", annaPool)
	pool(t, "broken.as", "@AI780\n-qb Feb 30 1995 6:00pm DT 1E 11:34E 48:08N\n-zi \"Broken\" \"Nowhere\"\n")
	h := open(t)
	anna := copyIn(t, h, "anna.as")
	broken := store.SessionChart{ID: "broken", Name: "Broken", When: anna.When, Place: anna.Place, Source: store.ChartSource{Kind: store.ChartKindFile, File: "broken.as"}}
	s := h.Session()
	// Two more of the same file, id and moment: one by another name, one by
	// the same name with other marks. Each is set aside as written.
	twin := broken
	twin.Name = "Broken twin"
	s.Slots = []store.SessionSlot{{Chart: broken, Usable: true, Selected: true, Bodies: []string{"Sun"}}, {Chart: anna, Usable: true},
		{Chart: twin, Usable: true}, {Chart: broken, Usable: true, Bodies: []string{"Moon"}}}
	s.Focus = store.Focus{Chart: focusChartKey(broken, broken.When), Panel: "chart"}
	writeSession(t, h, s)

	d := startRestored(t).settle()
	if i := d.m.sit.Cursor(); i != d.slots().AnchoredCount() {
		t.Errorf("the cursor is on %d, want Now once the chart under it is set aside", i)
	}
	d.m.st, _ = state.Step(d.m.st, state.FocusTo{Panel: state.PanelStatus})
	d.m = d.m.withDetailsTab(PanelStatus, TabStatusSession)
	if v := ansi.Strip(d.m.View()); !strings.Contains(v, "Broken (broken.as)") {
		t.Errorf("Status' Session tab does not name the chart set aside:\n%s", v)
	}
	if err := d.quit().WriteErr(); err != nil {
		t.Fatal(err)
	}
	h = open(t)
	a := h.Session().Aside
	h.Close()
	if got := asideSummary(a); got != "Broken Moon|Broken selected Sun|Broken twin" {
		t.Fatalf("set aside after the quit: %s", got)
	}
	d = startRestored(t)
	if err := d.quit().WriteErr(); err != nil {
		t.Fatal(err)
	}
	h = open(t)
	defer h.Close()
	if got := asideSummary(h.Session().Aside); got != "Broken Moon|Broken selected Sun|Broken twin" {
		t.Errorf("a second start kept %s", got)
	}
}

// asideSummary is each record set aside as its name, selection and marks,
// sorted: the order the answers came in is not the screen's to keep.
func asideSummary(a []store.SessionSlot) string {
	var rows []string
	for _, e := range a {
		r := e.Chart.Name
		if e.Selected {
			r += " selected"
		}
		if len(e.Bodies) > 0 {
			r += " " + strings.Join(e.Bodies, ",")
		}
		rows = append(rows, r)
	}
	slices.Sort(rows)
	return strings.Join(rows, "|")
}

// A chart gone above the cursor's moves it up a row: the cursor follows the
// chart, not the row. A pair whose baseline did not come back is not put
// back on another baseline's comparison.
func TestTheFocusFollowsItsChartWhenOneAboveIsGone(t *testing.T) {
	dir, s := twoCharts(t)
	anna, bob := s.Slots[0].Chart, s.Slots[1].Chart
	h := open(t)
	s = h.Session()
	s.Slots[1].Selected = true
	s.Focus = store.Focus{Chart: focusChartKey(bob, bob.When), Panel: "chart",
		Tabs: []string{"baseline " + focusChartKey(anna, anna.When), "pair " + focusChartKey(bob, bob.When)}}
	writeSession(t, h, s)
	if err := os.Rename(filepath.Join(dir, anna.Source.File), filepath.Join(testenv.Dir(t), "gone")); err != nil {
		t.Fatal(err)
	}
	d := startRestored(t)
	all := d.slots().All()
	if i := d.m.sit.Cursor(); i != 0 || all[0].Chart.Name != "Bob" {
		t.Errorf("the cursor is on %d, want Bob, now first", i)
	}
	sc := d.m.sit.Scene()
	if len(sc.Pairs) == 0 {
		t.Fatal("Bob has no pairs: the fixture proves nothing")
	}
	if sc.Pair != nil {
		t.Errorf("Anna with Bob came back as %s with %s", sc.Pair.Left.Chart.Name, sc.Pair.Right.Chart.Name)
	}
	d.m.opt.Session.Close()

	// Anna with Now chosen on Now's row: Bob, the baseline now, with Now has
	// the same right-hand chart and is not the pair put back.
	h = open(t)
	s = h.Session()
	s.Focus = store.Focus{Chart: focusFloating, Panel: "chart",
		Tabs: []string{"baseline " + focusChartKey(anna, anna.When), "pair " + focusFloating}}
	writeSession(t, h, s)
	d = startRestored(t)
	sc = d.m.sit.Scene()
	if len(sc.Pairs) == 0 || d.m.sit.Cursor() != d.slots().AnchoredCount() {
		t.Fatal("Now has no pairs, or the cursor is not on it: the fixture proves nothing")
	}
	if sc.Pair != nil {
		t.Errorf("Anna with Now came back as %s with %s", sc.Pair.Left.Chart.Name, sc.Pair.Right.Chart.Name)
	}
}

// A chart under the cursor that cannot be copied leaves the cursor on Now,
// on Now's own tab: the comparison chosen for it is not carried to Now.
func TestTheCursorOnAChartSetAsideGoesToNowsOwnTab(t *testing.T) {
	sessionSandbox(t)
	pool(t, "anna.as", annaPool)
	pool(t, "broken.as", "@AI780\n-qb Feb 30 1995 6:00pm DT 1E 11:34E 48:08N\n-zi \"Broken\" \"Nowhere\"\n")
	h := open(t)
	anna := copyIn(t, h, "anna.as")
	broken := store.SessionChart{ID: "broken", Name: "Broken", When: anna.When, Place: anna.Place, Source: store.ChartSource{Kind: store.ChartKindFile, File: "broken.as"}}
	s := h.Session()
	s.Slots = []store.SessionSlot{{Chart: anna, Usable: true, Selected: true}, {Chart: broken, Usable: true, Selected: true}}
	s.FloatingSelected = true
	s.Focus = store.Focus{Chart: focusChartKey(broken, broken.When), Panel: "chart",
		Tabs: []string{"baseline " + focusChartKey(anna, anna.When), "pair " + focusChartKey(broken, broken.When)}}
	writeSession(t, h, s)
	d := startRestored(t).settle()
	if d.m.sit.Cursor() != d.slots().AnchoredCount() {
		t.Fatalf("the cursor is on %d, want Now", d.m.sit.Cursor())
	}
	if sc := d.m.sit.Scene(); sc.Pair != nil {
		t.Errorf("Now shows %s with %s, want its own tab", sc.Pair.Left.Chart.Name, sc.Pair.Right.Chart.Name)
	}
}

// Of two records of one file, id and moment, the one set aside is the one
// that failed, by its name, with its own marks.
func TestTheEntrySetAsideIsTheFailedChartsOwn(t *testing.T) {
	sessionSandbox(t)
	pool(t, "anna.as", annaPool)
	h := open(t)
	anna := copyIn(t, h, "anna.as")
	beth := anna
	beth.Name = "Beth"
	s := h.Session()
	s.Slots = []store.SessionSlot{{Chart: anna, Usable: true, Bodies: []string{"Sun"}}, {Chart: beth, Usable: true, Bodies: []string{"Moon"}}}
	if err := h.Write(s); err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	m := New(offline(Options{Session: h}))
	if e := m.savedEntry(beth); e.Chart.Name != "Beth" || len(e.Bodies) != 1 || e.Bodies[0] != "Moon" {
		t.Errorf("Beth's entry is %+v", e)
	}
}

// A start that changes nothing leaves the index as it was: where a start
// stands is written as no focus (a read-only session quits in silence).
func TestAQuitWhereTheStartStoodWritesNoFocus(t *testing.T) {
	dir, _ := twoCharts(t)
	before := readFile(t, filepath.Join(dir, "index"))
	d := startRestored(t)
	if err := d.quit().WriteErr(); err != nil {
		t.Fatal(err)
	}
	h := open(t)
	defer h.Close()
	if f := h.Session().Focus; f.Chart != "" || f.Panel != "" || len(f.Tabs) != 0 {
		t.Errorf("the start's own focus was written: %+v", f)
	}
	if after := readFile(t, filepath.Join(dir, "index")); after != before {
		t.Errorf("the index changed:\n%s\nwant\n%s", after, before)
	}
}
