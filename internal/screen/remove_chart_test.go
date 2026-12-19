package screen

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/features/remove"
	"github.com/cruiserxyz/sextile/internal/screen/yesno"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
)

// Delete on a chart, ported from the old screen's remove_chart_test.go: the
// screen is started on a real session holding copies of charts of the charts
// folder, restored with their marks and selection, and driven by its keys.
// The question's words are the feature's own tests (features/remove).

var deleteKey = tea.KeyMsg{Type: tea.KeyDelete}

// openChart is a chart of the charts folder the session holds a copy of, open
// with this selection and these marks.
type openChart struct {
	file, text string
	selected   bool
	bodies     []string
}

// removeScreen is the screen started on a session holding charts, and the
// session's folder.
func removeScreen(t *testing.T, charts ...openChart) (*driver, string) {
	t.Helper()
	dir := sessionSandbox(t)
	h := open(t)
	var recs []store.SessionChart
	for _, c := range charts {
		pool(t, c.file, c.text)
		recs = append(recs, copyIn(t, h, c.file))
	}
	s := h.Session()
	for i, c := range charts {
		s.Slots = append(s.Slots, store.SessionSlot{Chart: recs[i], Usable: true, Selected: c.selected, Bodies: c.bodies})
	}
	writeSession(t, h, s)
	d := startRestored(t)
	if d.slots().AnchoredCount() != len(charts) {
		t.Fatalf("restored %d charts, want %d (reports %q)", d.slots().AnchoredCount(), len(charts), d.m.Reports())
	}
	return d, dir
}

var (
	annaPlain = openChart{file: "anna.as", text: annaPool}
	bobPlain  = openChart{file: "bob.as", text: bobPool}
)

// chartAt is the index of the open chart called name, -1 for none.
func chartAt(d *driver, name string) int {
	s := d.slots()
	return slices.IndexFunc(s.All()[:s.AnchoredCount()], func(sl *store.Slot) bool { return sl.Chart.Name == name })
}

// cursorOn moves the Chart panel's cursor to the chart called name, by the keys.
func (d *driver) cursorOn(name string) {
	d.t.Helper()
	i := chartAt(d, name)
	if i < 0 {
		d.t.Fatalf("%s is not open", name)
	}
	for range 20 {
		switch c := d.m.sit.Cursor(); {
		case c > i:
			d.key("up")
		case c < i:
			d.key("down")
		default:
			return
		}
	}
	d.t.Fatalf("the cursor never reached %s", name)
}

// del presses Delete on the chart called name.
func (d *driver) del(name string) *driver {
	d.t.Helper()
	d.cursorOn(name)
	return d.send(deleteKey).settle()
}

// removeQuestion is the removal question on top, if it is.
func (d *driver) removeQuestion() (yesno.Question, bool) {
	top, ok := d.m.topPopup()
	if !ok || top.p.Kind() != remove.Kind {
		return yesno.Question{}, false
	}
	q, ok := top.p.(yesno.Question)
	return q, ok
}

// pickFromList opens the chart list, moves to file's row and opens it.
func (d *driver) pickFromList(file string) {
	d.t.Helper()
	d.send(tea.KeyMsg{Type: tea.KeyCtrlO}).settle()
	cd := &chartsDriver{t: d.t, m: d.m}
	if _, ok := cd.list(); !ok {
		d.t.Fatalf("no chart list: %v", kinds(d.m))
	}
	cd.cursorTo(file)
	d.m = cd.m
	d.send(enterKey).settle()
}

// copyFile is the file of the copy the open chart called name reads.
func copyFile(t *testing.T, d *driver, name string) string {
	t.Helper()
	i := chartAt(d, name)
	if i < 0 {
		t.Fatalf("%s is not open", name)
	}
	return d.slots().All()[i].Chart.Source.File
}

// After Delete on a chart with nothing set up the chart leaves at once, its
// unchanged copy is in the session's trash with the bytes it had, and the
// charts folder's file is untouched.
func TestDelOnAChartWithNothingSetUpAsksNothing(t *testing.T) {
	d, dir := removeScreen(t, annaPlain)
	file := copyFile(t, d, "Anna")
	h := d.m.opt.Session
	copied := readFile(t, h.CopyPath(file))
	d.del("Anna")
	if top, ok := d.m.topPopup(); ok {
		t.Fatalf("a question opened for a chart with nothing set up: %v", top.p.Kind())
	}
	if chartAt(d, "Anna") >= 0 {
		t.Fatal("the chart is still on the panel")
	}
	s := h.Session()
	if len(s.Copies) != 0 || len(s.Trash) != 1 || s.Trash[0].Of != file {
		t.Fatalf("the unchanged copy did not leave by itself: copies %v trash %v", s.Copies, s.Trash)
	}
	if got := readFile(t, filepath.Join(dir, ".trash", s.Trash[0].ID)); got != copied {
		t.Errorf("the copy in the trash is not the copy as it was:\n%s\nwas\n%s", got, copied)
	}
	if _, err := os.Stat(h.CopyPath(file)); !os.IsNotExist(err) {
		t.Errorf("the copy is still in the session: %v", err)
	}
	if got := readFile(t, filepath.Join(store.ChartsDir(), "anna.as")); got != annaPool {
		t.Errorf("the charts folder's file changed:\n%s", got)
	}
}

// Delete does nothing where its gate says no: the cursor on Now, or Bodies
// holding the focus (old actions_test.go's two cases).
func TestDelOnNowOrFromBodiesDoesNothing(t *testing.T) {
	d, dir := removeScreen(t, annaPlain)
	before := folder(t, dir)
	d.send(deleteKey).settle() // the restore leaves the cursor on Now
	d.cursorOn("Anna")
	d.key("3")
	d.send(deleteKey).settle()
	if chartAt(d, "Anna") < 0 || len(d.m.popups) != 0 {
		t.Fatalf("Delete acted: open %v, popups %v", opened(d.m), kinds(d.m))
	}
	if folder(t, dir) != before {
		t.Error("the session folder changed")
	}
}

func TestDelAsksForMarkedBodiesForASelectedChartAndForTheBase(t *testing.T) {
	for name, c := range map[string]struct {
		anna, bob openChart
		want      string
	}{
		"a marked body":             {openChart{file: "anna.as", text: annaPool, bodies: []string{"Sun"}}, bobPlain, "☉ Sun"},
		"selected for a comparison": {openChart{file: "anna.as", text: annaPool, selected: true}, openChart{file: "bob.as", text: bobPool, selected: true}, "Anna (comparison)"},
		"the base":                  {openChart{file: "anna.as", text: annaPool, selected: true}, bobPlain, "Anna (base)"},
	} {
		t.Run(name, func(t *testing.T) {
			d, _ := removeScreen(t, c.bob, c.anna)
			d.del("Anna")
			q, ok := d.removeQuestion()
			if !ok {
				t.Fatalf("no question opened: %v", kinds(d.m))
			}
			if q.Lit != 1 || q.Buttons[q.Lit].Label != yesno.No {
				t.Errorf("the lit button is %d, not No", q.Lit)
			}
			if box := boxText(d.m); !strings.Contains(box, "Remove chart") || !strings.Contains(box, "Remove it?") || !strings.Contains(box, c.want) {
				t.Errorf("the question does not say %q:\n%s", c.want, box)
			}
			if d.m.eng.Pending() != 0 || chartAt(d, "Anna") < 0 {
				t.Error("the chart left, or something started, before the answer")
			}
		})
	}
}

// The comparison case through the real box: the chart removed is the second
// of a pair, and the box names no other chart.
func TestTheRemoveQuestionOfTheSecondChartOfARealPair(t *testing.T) {
	d, _ := removeScreen(t, openChart{file: "bob.as", text: bobPool, selected: true}, openChart{file: "anna.as", text: annaPool, selected: true, bodies: []string{"Moon"}})
	d.m.width, d.m.height = 80, 24
	d.del("Anna")
	box := boxText(d.m)
	for _, want := range []string{"Remove chart", "Chart    Anna (comparison)", "Marked   ☽ Moon", "Remove it?"} {
		if !strings.Contains(box, want) {
			t.Errorf("the box lacks %q:\n%s", want, box)
		}
	}
	if strings.Contains(box, "Bob") {
		t.Errorf("the box names the other chart:\n%s", box)
	}
}

// The marked bodies are drawn as Bodies draws them: in the styles of the
// chart text Bodies shows.
func TestTheMarkedBodiesAreDrawnAsBodiesDrawsThem(t *testing.T) {
	d, _ := removeScreen(t, openChart{file: "anna.as", text: annaPool, bodies: []string{"Sun"}})
	shown, ok := door.Answer[question.Result](d.m.facts(), surfaceText)
	if !ok || d.m.textFrame == nil || len(shown.BodyStyles) == 0 {
		t.Fatalf("the chart text Bodies draws is not an answer a feature reads (answer %v, frame %v)", ok, d.m.textFrame != nil)
	}
	style := shown.BodyStyles[objSun()].Body
	if style == "" {
		t.Fatal("fixture: Astrolog gave the Sun no style")
	}
	d.del("Anna")
	top, _ := d.m.topPopup()
	box := d.m.live(top.p).Box(d.m.facts(), d.m.width, d.m.height)
	if want := panel.RenderSGR(style, "☉ Sun"); !strings.Contains(box, want) {
		t.Errorf("the box lacks the Sun as Bodies draws it, %q:\n%q", want, box)
	}
}

// Enter (No is lit), n and Esc close the question and change nothing: the
// chart, its marks and the session folder are as they were.
func TestTheRemoveQuestionLightsNoAndNoAndEscLeaveEverythingAsItWas(t *testing.T) {
	for name, k := range map[string]tea.KeyMsg{"enter": enterKey, "n": keyMsg("n"), "esc": escKey} {
		t.Run(name, func(t *testing.T) {
			d, dir := removeScreen(t, openChart{file: "anna.as", text: annaPool, bodies: []string{"Sun"}})
			before := folder(t, dir)
			d.del("Anna")
			if _, ok := d.removeQuestion(); !ok {
				t.Fatal("no question")
			}
			d.send(k).settle()
			if len(d.m.popups) != 0 {
				t.Errorf("the question is still open: %v", kinds(d.m))
			}
			j := chartAt(d, "Anna")
			if j < 0 || len(d.slots().SelectedObjects(j)) != 1 {
				t.Errorf("the row or its marks changed (row %d)", j)
			}
			if after := folder(t, dir); after != before {
				t.Errorf("the session folder changed:\n%s\n---\n%s", before, after)
			}
		})
	}
}

// Yes removes the chart with its marks and selection; opened again from the
// charts folder it is fresh, from a new copy.
func TestYesClearsTheMarksRemovesTheChartAndReopeningStartsFresh(t *testing.T) {
	d, _ := removeScreen(t, openChart{file: "anna.as", text: annaPool, selected: true, bodies: []string{"Sun"}})
	d.del("Anna")
	d.key("y")
	if chartAt(d, "Anna") >= 0 {
		t.Fatal("the chart is still on the panel")
	}
	h := d.m.opt.Session
	if s := h.Session(); len(s.Copies) != 0 || len(s.Trash) != 1 {
		t.Fatalf("copies %v trash %v", s.Copies, s.Trash)
	}
	d.pickFromList("anna.as")
	j := chartAt(d, "Anna")
	if j < 0 || len(d.slots().SelectedObjects(j)) != 0 || d.slots().SlotSelected(j) {
		t.Errorf("the reopened chart is not fresh (row %d, reports %q)", j, d.m.Reports())
	}
	if n := len(h.Session().Copies); n != 1 {
		t.Errorf("%d copies after reopening", n)
	}
}

// A changed copy stays in the session; opened again, the chart reads it and no
// second copy is made.
func TestReopeningAChartWhoseCopyStayedTakesThatCopyAndMakesNoSecond(t *testing.T) {
	d, _ := removeScreen(t, annaPlain)
	h := d.m.opt.Session
	file := copyFile(t, d, "Anna")
	retitle(t, h, file, "Anna Two")
	d.del("Anna")
	if s := h.Session(); len(s.Copies) != 1 || len(s.Trash) != 0 || s.Copies[0].File != file {
		t.Fatalf("a changed copy did not stay: copies %v trash %v", s.Copies, s.Trash)
	}
	d.pickFromList("anna.as")
	if s := h.Session(); len(s.Copies) != 1 || s.Copies[0].File != file {
		t.Errorf("a second copy was made: %v", s.Copies)
	}
	if i := chartAt(d, "Anna Two"); i < 0 || d.slots().All()[i].Chart.Source.File != file {
		t.Errorf("the reopened chart does not read the copy that stayed: %v", opened(d.m))
	}
}

// retitle changes the copy file's title by hand.
func retitle(t *testing.T, h *store.SessionHandle, file, title string) {
	t.Helper()
	old, err := h.ReadCopy(file)
	if err != nil {
		t.Fatal(err)
	}
	changed := []byte(strings.Replace(string(old), `"Anna"`, strconv.Quote(title), 1))
	if err := h.Rewrite(file, store.SumOf(old), changed, func(string) error { return nil }); err != nil {
		t.Fatal(err)
	}
}

// An unused copy may appear in the changed-charts question: the scan covers
// every copy the session holds, open or not.
func TestAnUnusedCopyMayAppearInTheStartQuestion(t *testing.T) {
	d, _ := removeScreen(t, annaPlain)
	file := copyFile(t, d, "Anna")
	retitle(t, d.m.opt.Session, file, "Anna Two")
	d.del("Anna")
	if chartAt(d, "Anna Two") >= 0 || chartAt(d, "Anna") >= 0 {
		t.Fatal("the chart is on the panel")
	}
	pool(t, "anna.as", annaMoved)
	d.m = d.m.startDiffs(true)
	d.settle()
	if _, ok := d.question(); !ok || !strings.Contains(d.questionText(), "Anna") {
		t.Fatalf("the question does not list the unused copy: %v\n%s", kinds(d.m), d.questionText())
	}
}

// The copy's move is made in the input of Delete itself: the chart opened
// again at once takes a new copy, not the one that left.
func TestOpeningAgainRightAfterDelNeverNamesATrashedFile(t *testing.T) {
	d, _ := removeScreen(t, annaPlain)
	h := d.m.opt.Session
	d.cursorOn("Anna")
	d.send(deleteKey) // nothing drained
	d.pickFromList("anna.as")
	file := copyFile(t, d, "Anna")
	s := h.Session()
	if len(s.Copies) != 1 || s.Copies[0].File != file {
		t.Errorf("copies %v, want the one the open chart reads (%s)", s.Copies, file)
	}
	for _, tr := range s.Trash {
		if tr.Of == file {
			t.Errorf("the open chart reads %s, which is in the trash", file)
		}
	}
	if _, err := os.Stat(h.CopyPath(file)); err != nil {
		t.Errorf("the open chart's file is not in the session: %v", err)
	}
}

// A quit right after Delete writes the session without the chart, and no
// slot that names a file in the trash.
func TestQuitRightAfterDelWritesTheSessionWithoutTheChart(t *testing.T) {
	d, _ := removeScreen(t, annaPlain, bobPlain)
	file := copyFile(t, d, "Anna")
	d.del("Anna")
	m := d.quit()
	if m.WriteErr() != nil {
		t.Fatal(m.WriteErr())
	}
	s := open(t).Session()
	if len(s.Trash) != 1 || s.Trash[0].Of != file || len(s.Copies) != 1 {
		t.Errorf("copies %v trash %v", s.Copies, s.Trash)
	}
	if len(s.Slots) != 1 || s.Slots[0].Chart.Name != "Bob" {
		t.Errorf("the session holds %+v, want Bob alone", s.Slots)
	}
	for _, sl := range s.Slots {
		if sl.Chart.Source.File == file {
			t.Errorf("the index names %s, which is in the trash", file)
		}
	}
}

// The copy's fate is not the Log's: a Delete says nothing.
func TestTheLogOfADelSaysNothingOfTheCopy(t *testing.T) {
	d, _ := removeScreen(t, annaPlain)
	before := len(d.m.Reports())
	d.del("Anna")
	if got := d.m.Reports()[before:]; len(got) != 0 {
		t.Errorf("Delete said %q", got)
	}
	if len(d.m.opt.Session.Session().Trash) != 1 {
		t.Error("the copy did not leave")
	}
}

// A move to the trash that fails before its commit point is said in the Log,
// and the chart stays where it was with its copy.
func TestAFailedMoveIsSaidAndRemovesNothing(t *testing.T) {
	d, dir := removeScreen(t, annaPlain)
	file := copyFile(t, d, "Anna")
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	d.del("Anna")
	_ = os.Chmod(dir, 0o700)
	if chartAt(d, "Anna") < 0 {
		t.Fatal("the chart left though its copy did not")
	}
	if s := d.m.opt.Session.Session(); len(s.Copies) != 1 || len(s.Trash) != 0 {
		t.Errorf("copies %v trash %v", s.Copies, s.Trash)
	}
	if !d.reported("the copy " + file + " stays in the session, the move to the trash failed: ") {
		t.Errorf("the failure was not said: %q", d.m.Reports())
	}
}

// The question's pictures: at each size the title, the sentence and both
// buttons are on screen and the box fits. No golden is made here.
func TestTheRemoveQuestionFitsEverySize(t *testing.T) {
	long := "Anna Maria Magdalena of Saxe-Coburg-Gotha and Hohe" // longer than the Log gives a name, within what Astrolog reads
	for _, sz := range [][2]int{{132, 24}, {80, 24}, {66, 15}} {
		d, _ := removeScreen(t, openChart{file: "anna.as", text: strings.Replace(annaPool, `"Anna"`, strconv.Quote(long), 1), selected: true,
			bodies: []string{"Sun", "Moon", "Mercury", "Venus", "Mars", "Jupiter", "Saturn"}})
		d.send(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		d.del(long)
		box := boxText(d.m)
		for _, want := range []string{"Remove chart", "Anna Maria", "(base)", "☉ Sun", "+ 3 more", "Remove it?", "Yes", "No"} {
			if !strings.Contains(box, want) {
				t.Errorf("%dx%d: the box lacks %q:\n%s", sz[0], sz[1], want, box)
			}
		}
		rows := strings.Split(box, "\n")
		if len(rows) > sz[1] {
			t.Errorf("%dx%d: %d rows", sz[0], sz[1], len(rows))
		}
		for _, r := range rows {
			if w := ansi.StringWidth(r); w > sz[0] {
				t.Errorf("%dx%d: a row is %d cells", sz[0], sz[1], w)
			}
		}
	}
}

// No question's title is a question: the title is a label, the closing line
// of the body asks. Every call of Ask with three arguments in the screen and
// its features is read, a title that is a constant included.
func TestNoQuestionTitleEndsInAQuestionMark(t *testing.T) {
	titles := askTitles(t, nil)
	if len(titles) < 2 {
		t.Fatalf("found %d questions, the walk is not looking", len(titles))
	}
	for _, ti := range titles {
		if strings.HasSuffix(strings.TrimSpace(ti), "?") {
			t.Errorf("a question's title is a question: %q", ti)
		}
	}
	planted := askTitles(t, map[string]string{"planted.go": "package screen\nfunc f() { q.Ask(\"Remove it?\", nil, nil) }\n"})
	if !slices.Contains(planted, "Remove it?") {
		t.Errorf("the walk missed a planted title: %q", planted)
	}
}

// askTitles is the first argument of every call of Ask in the source of the
// screen and its feature folders (and in extra, name to text), resolved when
// it is a string or a constant of its package.
func askTitles(t *testing.T, extra map[string]string) []string {
	t.Helper()
	names, _ := filepath.Glob("*.go")
	more, _ := filepath.Glob(filepath.Join("features", "*", "*.go"))
	fset := token.NewFileSet()
	type file struct {
		pkg string
		f   *ast.File
	}
	var files []file
	for _, n := range append(names, more...) {
		if strings.HasSuffix(n, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, n, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, file{filepath.Dir(n), f})
	}
	for n, src := range extra {
		f, err := parser.ParseFile(fset, n, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, file{".", f})
	}
	consts := map[string]string{}
	for _, f := range files {
		for _, d := range f.f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.CONST {
				continue
			}
			for _, sp := range g.Specs {
				v := sp.(*ast.ValueSpec)
				for i, id := range v.Names {
					if i < len(v.Values) {
						if lit, ok := v.Values[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
							consts[f.pkg+"."+id.Name], _ = strconv.Unquote(lit.Value)
						}
					}
				}
			}
		}
	}
	var out []string
	for _, f := range files {
		ast.Inspect(f.f, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok || len(c.Args) != 3 {
				return true
			}
			if sel, ok := c.Fun.(*ast.SelectorExpr); !ok || sel.Sel.Name != "Ask" {
				return true
			}
			switch a := c.Args[0].(type) {
			case *ast.BasicLit:
				v, _ := strconv.Unquote(a.Value)
				out = append(out, v)
			case *ast.Ident:
				if v, ok := consts[f.pkg+"."+a.Name]; ok {
					out = append(out, v)
				} else {
					t.Errorf("the title %s of a question is not a constant the walk can read", a.Name)
				}
			default:
				t.Errorf("the title of a question at %v is not a literal or a constant", fset.Position(a.Pos()))
			}
			return true
		})
	}
	return out
}
