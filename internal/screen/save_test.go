package screen

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/features/save"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
)

// Save, ported from the old screen's save_modal_test.go and
// originals_ui_test.go (play c4607bad): each test types keys into the screen
// and reads what was written back from the disk. Every chart is a constructed
// synthetic input; Astrolog writes and reads it.

// saveWorld is a screen holding the scratch session, with Now set up at
// Berlin under the cursor, and the charts folder it saves into: made, or, with
// made false, the default charts folder in the data folder, which does not
// exist yet (its parent does). pos is the
// folder's position, written by hand into the position file as a user or the
// launcher would; "" leaves it with no line. The Save it runs counts the
// records it asks Astrolog for, and holds each until gate is closed when gate
// is not nil.
type saveWorld struct {
	*chartsDriver
	dir     string
	records *atomic.Int32
}

func newSaveWorld(t *testing.T, pos store.Position, made bool, gate chan struct{}) saveWorld {
	t.Helper()
	sessionSandbox(t)
	if !made {
		// the default layout: the charts folder in the data folder, beside
		// the backups that hold its lock
		t.Setenv("SEXTILE_CHARTS_DIR", "")
		t.Setenv("SEXTILE_DEV_CHARTS_DIR", "")
	}
	dir := store.ChartsDir()
	if _, err := os.Stat(dir); made == os.IsNotExist(err) {
		t.Fatalf("the charts folder %s: %v, want made %v", dir, err, made)
	}
	positioned(t, dir, pos)
	var n atomic.Int32
	rec := func(ctx context.Context, c astrolog.ChartToSave) ([]byte, error) {
		n.Add(1)
		if gate != nil {
			<-gate
		}
		return astrolog.ChartRecord(ctx, c)
	}
	opt := Options{Now: func() time.Time { return time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC) }, Session: open(t)}
	opt.Unlisted = []door.Feature{save.Feature(save.Config{
		Session: opt.Session, Record: rec, Reason: failureReason,
		Quote: func(s string) string { return quoted(s, opt.Config) },
	})}
	m := New(offline(opt))
	m.width, m.height = 132, 40
	return saveWorld{chartsDriver: &chartsDriver{t: t, m: setUp(t, m)}, dir: dir, records: &n}
}

// positioned puts dir at p by a hand edit of the position file; "" leaves it
// with no line.
func positioned(t *testing.T, dir string, p store.Position) {
	t.Helper()
	if p == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(store.PositionFile()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.PositionFile(), []byte(folderIdentity(t, dir)+"="+string(p)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// folderIdentity is the identity the position file keys dir by.
func folderIdentity(t *testing.T, dir string) string {
	t.Helper()
	abs, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		abs = real
	}
	return filepath.Clean(abs)
}

// prompt is the save prompt, while it is open.
func (w saveWorld) prompt() (save.Prompt, bool) {
	for _, p := range w.m.stack() {
		if s, ok := p.p.(save.Prompt); ok {
			return s, true
		}
	}
	return save.Prompt{}, false
}

// top is the kind of the popup on top, "" for none.
func (w saveWorld) top() state.PopupKind {
	if p, ok := w.m.topPopup(); ok {
		return p.p.Kind()
	}
	return ""
}

// enterName opens the prompt with ctrl+s, types name and presses Enter.
func (w saveWorld) enterName(name string) {
	w.t.Helper()
	w.key(tea.KeyMsg{Type: tea.KeyCtrlS})
	if w.top() != save.KindPrompt {
		w.t.Fatalf("ctrl+s on Now opened %q, not the prompt", w.top())
	}
	w.typed(name)
	w.key(enterKey)
}

// chartFiles are the chart files in dir.
func chartFiles(t *testing.T, dir string) []string {
	t.Helper()
	hits, err := filepath.Glob(filepath.Join(dir, "*"+store.ChartFileExt))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, h := range hits {
		out = append(out, filepath.Base(h))
	}
	return out
}

// positionBytes is the position file as it is on disk, "<none>" when absent.
func positionBytes(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(store.PositionFile())
	if os.IsNotExist(err) {
		return "<none>"
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// box is the drawn frame, without colour, its spaces squeezed.
func box(m Model) string {
	return strings.Join(strings.Fields(ansi.Strip(m.View())), " ")
}

// holds says the drawn frame holds text, read with the borders, the spaces
// and the line ends taken out: a long path wraps inside the box.
func holds(m Model, text string) bool {
	bare := func(s string) string {
		return strings.Map(func(r rune) rune {
			if r == ' ' || r == '\n' || r >= 0x2500 && r <= 0x257f {
				return -1
			}
			return r
		}, s)
	}
	return strings.Contains(bare(ansi.Strip(m.View())), bare(text))
}

// ctrl+s and `,s` open the prompt on Now, empty; on an opened chart they do
// nothing and say nothing (the gate's "only Now can be saved").
func TestSaveOpensOnNowOnlyByBothKeys(t *testing.T) {
	for _, name := range []string{"ctrl+s", "leader s"} {
		t.Run(name, func(t *testing.T) {
			d, _ := chartsScreen(t, true, map[string]string{"anna.as": annaPool})
			press := func() {
				if name == "ctrl+s" {
					d.key(tea.KeyMsg{Type: tea.KeyCtrlS})
				} else {
					d.key(runes(","), runes("s"))
				}
			}
			d.openList()
			d.pick("anna.as")
			if c := d.m.sit.Slots().All()[d.m.sit.Cursor()]; c.Floating {
				t.Fatal("premise: the cursor is not on the opened chart")
			}
			reports := len(d.m.Reports())
			press()
			if len(d.m.popups) != 0 || len(d.m.Reports()) != reports {
				t.Fatalf("on an opened chart: popups %v, said %q", kinds(d.m), d.m.Reports()[reports:])
			}
			if why := d.m.blocked(keys.BindingSaveChart); why != whyOnlyNow {
				t.Errorf("the gate says %q, want %q", why, whyOnlyNow)
			}
			d.key(tea.KeyMsg{Type: tea.KeyDown})
			if c := d.m.sit.Slots().All()[d.m.sit.Cursor()]; !c.Floating {
				t.Fatal("premise: down did not reach Now")
			}
			press()
			top, ok := d.m.topPopup()
			p, isPrompt := top.p.(save.Prompt)
			if !ok || !isPrompt || p.Typed() != "" {
				t.Fatalf("on Now: popups %v, want the prompt, empty", kinds(d.m))
			}
		})
	}
}

// A confirmed name is written as Astrolog writes it, the prompt closes, one
// line names the chart and the full path, and the chart opens as Ctrl+O opens
// one: copied into the session, the cursor on it, the Chart panel focused,
// nothing selected, Now where it was.
func TestSaveWritesClosesSaysAndOpensTheCopy(t *testing.T) {
	w := newSaveWorld(t, store.PositionAdd, true, nil)
	now := w.m.sit.Slots().Floating().Time
	w.enterName("Test Person")
	w.settle()
	path := filepath.Join(w.dir, "test-person.as")
	b, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(b), `"Test Person"`) {
		t.Fatalf("the chart file: %q, %v", b, err)
	}
	if len(w.m.popups) != 0 {
		t.Errorf("popups %v after the save", kinds(w.m))
	}
	if want := `"Test Person" saved as ` + path; said(w.m, want) != 1 || len(w.m.Reports()) != 1 {
		t.Errorf("said %q, want only %q", w.m.Reports(), want)
	}
	slots := w.m.sit.Slots()
	if slots.AnchoredCount() != 1 || w.m.sit.Cursor() != 0 || w.m.focused() != PanelChart || slots.SelectedCount() != 0 {
		t.Fatalf("charts %d, cursor %d, focus %v, selected %d", slots.AnchoredCount(), w.m.sit.Cursor(), w.m.focused(), slots.SelectedCount())
	}
	c := slots.All()[0].Chart
	cp, ok := w.m.opt.Session.CopyByFile(c.Source.File)
	if !ok || cp.OriginFile != "test-person.as" || c.Name != "Test Person" || c.Record == "" {
		t.Errorf("the opened chart is %+v (copy %+v, %v), want the session's copy of test-person.as", c, cp, ok)
	}
	if !slots.Floating().Time.Equal(now) {
		t.Errorf("Now moved: %v -> %v", now, slots.Floating().Time)
	}
}

// A name Astrolog records otherwise is said as recorded: a double quote
// becomes a single one.
func TestSaveSaysTheRecordedName(t *testing.T) {
	w := newSaveWorld(t, store.PositionAdd, true, nil)
	w.enterName(`Say "Hi" Now`)
	w.settle()
	if said(w.m, `"Say 'Hi' Now" saved as `) != 1 {
		t.Errorf("said %q", w.m.Reports())
	}
}

// The prompt shows the file the typed name becomes, under the folder's last
// part.
func TestThePromptShowsTheFile(t *testing.T) {
	w := newSaveWorld(t, store.PositionAdd, true, nil)
	w.key(tea.KeyMsg{Type: tea.KeyCtrlS})
	w.typed("Test Person")
	if b := box(w.m); !strings.Contains(b, "Save as: Test Person") || !strings.Contains(b, "…/charts/test-person.as") {
		t.Errorf("the prompt reads:\n%s", b)
	}
}

// A pasted newline cannot enter the name: it becomes a space, and the name
// saves.
func TestThePromptTakesAPastedNewlineAsASpace(t *testing.T) {
	w := newSaveWorld(t, store.PositionAdd, true, nil)
	w.key(tea.KeyMsg{Type: tea.KeyCtrlS}, tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: []rune("Jane Doe\nb. 1987")})
	if p, _ := w.prompt(); p.Typed() != "Jane Doe b. 1987" {
		t.Fatalf("name %q", p.Typed())
	}
	w.key(enterKey)
	w.settle()
	if files := chartFiles(t, w.dir); len(files) != 1 || files[0] != "jane-doe-b-1987.as" {
		t.Errorf("files %v", files)
	}
}

// A name another chart owns is refused: its file keeps its bytes, the prompt
// stays with the typed name and says what it met.
func TestSaveRefusesATakenName(t *testing.T) {
	w := newSaveWorld(t, store.PositionAdd, true, nil)
	if err := os.WriteFile(filepath.Join(w.dir, "Test Person.as"), []byte(annaPool), 0o600); err != nil {
		t.Fatal(err)
	}
	w.enterName("Test  Person")
	w.settle()
	if b, _ := os.ReadFile(filepath.Join(w.dir, "Test Person.as")); string(b) != annaPool {
		t.Fatalf("the existing chart changed: %q", b)
	}
	p, ok := w.prompt()
	if !ok || p.Typed() != "Test  Person" || p.Refusal() != `"test-person" is taken — try another name` || p.Saving() {
		t.Fatalf("prompt %v: name %q, refusal %q", ok, p.Typed(), p.Refusal())
	}
	if !strings.Contains(box(w.m), "is taken") || charts(w.m) != 0 {
		t.Errorf("the refusal is not drawn, or a chart opened:\n%s", box(w.m))
	}
}

// A name with nothing to make a file name from is refused, and nothing is
// written.
func TestSaveRefusesANameWithNoLetters(t *testing.T) {
	w := newSaveWorld(t, store.PositionAdd, true, nil)
	w.enterName("!!!")
	w.settle()
	if p, _ := w.prompt(); p.Refusal() != "That name has no letters or digits to save under." {
		t.Errorf("refusal %q", p.Refusal())
	}
	if files := chartFiles(t, w.dir); len(files) != 0 {
		t.Errorf("files %v", files)
	}
}

// A protected folder is unchanged by a save, and Astrolog is not asked.
func TestSaveIntoAProtectedFolderIsRefused(t *testing.T) {
	w := newSaveWorld(t, store.PositionProtected, true, nil)
	before := folder(t, w.dir)
	w.enterName("Anna Return")
	p, ok := w.prompt()
	if !ok || w.top() != save.KindPrompt || p.Saving() || p.Typed() != "Anna Return" {
		t.Fatalf("top %q, saving %v, name %q; want the prompt with the typed name", w.top(), p.Saving(), p.Typed())
	}
	if want := "This charts folder is protected.\nNothing was written.\nTo allow saving here, press ? and run\nProtect the charts folder."; p.Refusal() != want {
		t.Errorf("refusal %q", p.Refusal())
	}
	if folder(t, w.dir) != before || w.records.Load() != 0 {
		t.Errorf("the folder changed, or Astrolog was asked %d times", w.records.Load())
	}
}

// In a run the launcher started read-only, the folder row cannot open the
// folder for this run, so the refusal never offers it as the way to save now:
// a folder stored as protected is told the two steps, any other that a new
// start is needed.
func TestAReadOnlyRunsRefusalSaysWhatANewStartNeeds(t *testing.T) {
	for _, tc := range []struct {
		stored store.Position
		want   string
	}{
		{store.PositionProtected, "This charts folder is protected.\nNothing was written.\nThis run only reads it. To save here, press ?\nand run Protect the charts folder, then start Sextile again."},
		{"", "This charts folder is read-only for this run.\nNothing was written.\nA new start is needed to save here."},
	} {
		t.Run("stored "+string(tc.stored), func(t *testing.T) {
			w := newSaveWorld(t, tc.stored, true, nil)
			t.Setenv("SEXTILE_CHARTS_READONLY", "1")
			w.enterName("Anna Return")
			if p, _ := w.prompt(); p.Refusal() != tc.want || w.records.Load() != 0 {
				t.Errorf("refusal %q, records %d", p.Refusal(), w.records.Load())
			}
		})
	}
}

// In the refusal a comma is text, and the first character typed ends it.
func TestACommaTypesInTheRefusal(t *testing.T) {
	w := newSaveWorld(t, store.PositionProtected, true, nil)
	w.enterName("Anna")
	w.key(runes(","), runes("x"))
	if p, _ := w.prompt(); p.Typed() != "Anna,x" || p.Refusal() != "" {
		t.Errorf("name %q, refusal %q", p.Typed(), p.Refusal())
	}
}

// At ask, Enter asks before anything is written or Astrolog is asked.
func TestFirstWriteAsks(t *testing.T) {
	for _, p := range []store.Position{"", store.PositionAsk} {
		t.Run("stored "+string(p), func(t *testing.T) {
			w := newSaveWorld(t, p, true, nil)
			w.enterName("Anna Return 2026")
			if w.top() != save.KindFirstWrite {
				t.Fatalf("top %q, want the first-write question", w.top())
			}
			for _, want := range []string{"Charts folder", "Sextile asks before it writes a new chart in", w.dir, "Create anna-return-2026.as there?", "Yes (y)", "Always (a)", "[ No (n) ]"} {
				if !holds(w.m, want) {
					t.Errorf("the question lacks %q:\n%s", want, ansi.Strip(w.m.View()))
				}
			}
			if got, want := ansi.Strip(w.m.keyBar()), "Choose: <left>/<right> | Take: <enter> | Yes: y | Always: a | No: n/<esc>"; !strings.Contains(got, want) {
				t.Errorf("bar %q, want %q", got, want)
			}
			if files := chartFiles(t, w.dir); len(files) != 0 || w.records.Load() != 0 {
				t.Errorf("files %v, %d records before the answer", files, w.records.Load())
			}
		})
	}
}

// y saves once and leaves ask; a saves and records add; n, Esc and Enter on
// the lit No write nothing and give the name back.
func TestFirstWriteAnswers(t *testing.T) {
	asked := func(t *testing.T) saveWorld {
		w := newSaveWorld(t, store.PositionAsk, true, nil)
		w.enterName("Anna Return")
		if w.top() != save.KindFirstWrite {
			t.Fatalf("premise: top %q", w.top())
		}
		return w
	}
	t.Run("y", func(t *testing.T) {
		w := asked(t)
		w.key(runes("y"))
		w.settle()
		if files := chartFiles(t, w.dir); len(files) != 1 || files[0] != "anna-return.as" {
			t.Errorf("files %v", files)
		}
		if r := store.ReadPosition(w.dir); r.Stored != store.PositionAsk {
			t.Errorf("position %+v, want ask kept", r)
		}
	})
	t.Run("a", func(t *testing.T) {
		w := asked(t)
		w.key(runes("a"))
		w.settle()
		if files := chartFiles(t, w.dir); len(files) != 1 || store.ReadPosition(w.dir).Stored != store.PositionAdd {
			t.Errorf("files %v, position %+v; want one chart and add", files, store.ReadPosition(w.dir))
		}
	})
	for _, k := range []tea.KeyMsg{runes("n"), escKey, enterKey} {
		t.Run("other "+k.String(), func(t *testing.T) {
			w := asked(t)
			w.key(k)
			p, ok := w.prompt()
			if !ok || w.top() != save.KindPrompt || p.Saving() || p.Typed() != "Anna Return" {
				t.Fatalf("top %q, name %q; want the prompt with the typed name", w.top(), p.Typed())
			}
			if files := chartFiles(t, w.dir); len(files) != 0 || store.ReadPosition(w.dir).Stored != store.PositionAsk || w.records.Load() != 0 {
				t.Errorf("files %v, position %+v, records %d; want nothing", files, store.ReadPosition(w.dir), w.records.Load())
			}
		})
	}
}

// add and allow save with no question.
func TestOwnFolderSavesWithoutQuestion(t *testing.T) {
	for _, p := range []store.Position{store.PositionAdd, store.PositionAllow} {
		t.Run(string(p), func(t *testing.T) {
			w := newSaveWorld(t, p, true, nil)
			w.enterName("Anna Return")
			if w.top() == save.KindFirstWrite {
				t.Fatal("a question was asked")
			}
			w.settle()
			if files := chartFiles(t, w.dir); len(files) != 1 {
				t.Errorf("files %v", files)
			}
		})
	}
}

// An answer reads the position again: a folder protected since the question
// opened gets the refusal and no Astrolog process, and a never writes add
// over a word set since.
func TestFirstWriteAnswerReadsThePositionAgain(t *testing.T) {
	for _, k := range []string{"y", "a"} {
		t.Run("protected meanwhile, "+k, func(t *testing.T) {
			w := newSaveWorld(t, store.PositionAsk, true, nil)
			w.enterName("Anna Return")
			positioned(t, w.dir, store.PositionProtected)
			before := folder(t, w.dir)
			w.key(runes(k))
			p, _ := w.prompt()
			if p.Saving() || !strings.HasPrefix(p.Refusal(), "This charts folder is protected.") || w.records.Load() != 0 {
				t.Errorf("saving %v, refusal %q, records %d", p.Saving(), p.Refusal(), w.records.Load())
			}
			if store.ReadPosition(w.dir).Stored != store.PositionProtected || folder(t, w.dir) != before {
				t.Error("the position or the folder changed")
			}
		})
	}
	t.Run("allow meanwhile, a", func(t *testing.T) {
		w := newSaveWorld(t, store.PositionAsk, true, nil)
		w.enterName("Anna Return")
		positioned(t, w.dir, store.PositionAllow)
		w.key(runes("a"))
		w.settle()
		if store.ReadPosition(w.dir).Stored != store.PositionAllow || len(chartFiles(t, w.dir)) != 1 {
			t.Errorf("position %+v, files %v", store.ReadPosition(w.dir), chartFiles(t, w.dir))
		}
	})
}

// The question before the charts folder is created (decisions 0062 and
// 0077): asked when the folder is missing and its position is ask or add, in
// the first-write question's box, buttons and keys.
func TestTheFolderQuestionIsAsked(t *testing.T) {
	for _, p := range []store.Position{"", store.PositionAsk, store.PositionAdd} {
		t.Run("stored "+string(p), func(t *testing.T) {
			w := newSaveWorld(t, p, false, nil)
			w.enterName("Midsummer Transit")
			if w.top() != save.KindFolder {
				t.Fatalf("top %q, want the folder question", w.top())
			}
			// the box's title starts with its first word (decision 0077), on the
			// box's top edge
			const title = "Charts"
			if !strings.Contains(ansi.Strip(w.m.View()), "╭─"+title) {
				t.Errorf("the box's title does not start with %q:\n%s", title, ansi.Strip(w.m.View()))
			}
			for _, want := range []string{"Charts folder", w.dir, "This folder does not exist yet.", "Create it, and midsummer-transit.as in it?", "Yes (y)", "Always (a)", "[ No (n) ]"} {
				if !holds(w.m, want) {
					t.Errorf("the question lacks %q:\n%s", want, ansi.Strip(w.m.View()))
				}
			}
			if got, want := ansi.Strip(w.m.keyBar()), "Choose: <left>/<right> | Take: <enter> | Yes: y | Always: a | No: n/<esc>"; !strings.Contains(got, want) {
				t.Errorf("bar %q, want %q", got, want)
			}
			if _, err := os.Stat(w.dir); !os.IsNotExist(err) || w.records.Load() != 0 {
				t.Errorf("before the answer: the folder %v, %d records", err, w.records.Load())
			}
		})
	}
}

// No, Esc and Enter on the lit No make nothing: the folder's parent, the
// data folder that also holds the backups and the folder's lock, is byte for
// byte as it was, the position file gains no line, and the prompt is back
// with the typed name.
func TestTheFolderQuestionNoMakesNothing(t *testing.T) {
	// the judge keeps the question, No and then Yes in its new-only baseline (decision 0077)
	const recording = "44-folder-question-no-yes"
	t.Log("judge baseline:", recording)
	for _, k := range []tea.KeyMsg{runes("n"), escKey, enterKey} {
		t.Run(k.String(), func(t *testing.T) {
			w := newSaveWorld(t, "", false, nil)
			parent := filepath.Dir(w.dir)
			before, position := tree(t, parent), positionBytes(t)
			w.enterName("Midsummer Transit")
			if w.top() != save.KindFolder {
				t.Fatalf("top %q, want the folder question", w.top())
			}
			w.key(k)
			if got := tree(t, parent); got != before {
				t.Errorf("No changed the parent:\n%s\nwas\n%s", got, before)
			}
			if positionBytes(t) != position {
				t.Errorf("No changed the position file: %q", positionBytes(t))
			}
			p, ok := w.prompt()
			if !ok || w.top() != save.KindPrompt || p.Typed() != "Midsummer Transit" || p.Saving() || w.records.Load() != 0 {
				t.Errorf("top %q, name %q, saving %v, records %d", w.top(), p.Typed(), p.Saving(), w.records.Load())
			}
		})
	}
}

// tree is every entry under dir, folders included, with each file's bytes.
func tree(t *testing.T, dir string) string {
	t.Helper()
	var out []string
	err := filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		row := rel + " " + fi.Mode().String()
		if fi.Mode().IsRegular() {
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			row += "\n" + string(b)
		}
		out = append(out, row)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(out, "\n--\n")
}

// Yes makes the folder and the chart and records no position; Always makes
// both and records add. The chart then opens through the session's copy of
// the file just written.
func TestTheFolderQuestionYesAndAlways(t *testing.T) {
	// the judge keeps Always across a restart in its new-only baseline (decision 0077)
	const recording = "45-folder-question-always"
	t.Log("judge baseline:", recording)
	for _, tc := range []struct {
		key  string
		want store.PositionRead
	}{
		{"y", store.PositionRead{Effective: store.PositionAsk}},
		{"a", store.PositionRead{Stored: store.PositionAdd, HasLine: true, Effective: store.PositionAdd}},
	} {
		t.Run(tc.key, func(t *testing.T) {
			w := newSaveWorld(t, "", false, nil)
			w.enterName("Midsummer Transit")
			w.key(runes(tc.key))
			w.settle()
			if files := chartFiles(t, w.dir); len(files) != 1 || files[0] != "midsummer-transit.as" {
				t.Fatalf("files %v", files)
			}
			saved, err := os.ReadFile(filepath.Join(w.dir, "midsummer-transit.as"))
			if err != nil || !strings.Contains(string(saved), `"Midsummer Transit"`) {
				t.Fatalf("the saved file: %q, %v", saved, err)
			}
			if r := store.ReadPosition(w.dir); r != tc.want {
				t.Errorf("position %+v, want %+v", r, tc.want)
			}
			if len(w.m.popups) != 0 || charts(w.m) != 1 {
				t.Errorf("popups %v, said %q, charts %d", kinds(w.m), w.m.Reports(), charts(w.m))
			}
			if said(w.m, "not opened") != 0 {
				t.Errorf("a not-opened line was said: %q", w.m.Reports())
			}
			c := w.m.sit.Slots().All()[0].Chart
			cp, ok := w.m.opt.Session.CopyByFile(c.Source.File)
			if !ok || cp.OriginFile != "midsummer-transit.as" {
				t.Fatalf("the opened chart is %+v (copy %+v, %v), want the session's copy", c, cp, ok)
			}
			if got, err := os.ReadFile(w.m.opt.Session.CopyPath(cp.File)); err != nil || string(got) != string(saved) {
				t.Errorf("the copy holds %q (%v), want the saved file's bytes %q", got, err, saved)
			}
		})
	}
}

// notTheSavedLine is decision 0088's line for the chart these tests save.
const notTheSavedLine = "The file of “Midsummer Transit” in the charts folder is not the one Sextile saved. It was not opened"

// The session holds the charts folder it first opened. When the folder at the
// path is another one by the time of the save, the chart is saved there and not
// opened, and no copy of the held folder's file under that name is taken.
func TestASaveIntoARecreatedFolderDoesNotOpenTheOlderChart(t *testing.T) {
	w := newSaveWorld(t, "", false, nil)
	if err := os.MkdirAll(w.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.dir, "midsummer-transit.as"), []byte("Old Chart\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := w.m.opt.Session.ReadPoolStable("midsummer-transit.as"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(w.dir, w.dir+"-away"); err != nil {
		t.Fatal(err)
	}
	w.enterName("Midsummer Transit")
	w.key(runes("y"))
	w.settle()
	saved, err := os.ReadFile(filepath.Join(w.dir, "midsummer-transit.as"))
	if err != nil || !strings.Contains(string(saved), `"Midsummer Transit"`) {
		t.Fatalf("the saved file: %q, %v", saved, err)
	}
	if charts(w.m) != 0 || said(w.m, notTheSavedLine) != 1 {
		t.Errorf("charts %d, said %q", charts(w.m), w.m.Reports())
	}
	if cp, ok := w.m.opt.Session.CopyOf("midsummer-transit.as"); ok {
		t.Errorf("a copy was taken of the held folder's file: %+v", cp)
	}
}

// A copy the session already holds for a file name is the file's old bytes.
// A save under that name, once the old pool file is gone, writes a new chart;
// the chart opened is never the old copy.
func TestASaveOverAnOlderCopyDoesNotOpenTheOlderCopy(t *testing.T) {
	w := newSaveWorld(t, store.PositionAdd, false, nil)
	h := w.m.opt.Session
	if err := os.MkdirAll(w.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(w.dir, "midsummer-transit.as")
	if err := os.WriteFile(old, []byte("Old Chart\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	was, err := h.Admit("midsummer-transit.as", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(old); err != nil {
		t.Fatal(err)
	}
	w.enterName("Midsummer Transit")
	w.settle()
	saved, err := os.ReadFile(old)
	if err != nil || !strings.Contains(string(saved), `"Midsummer Transit"`) {
		t.Fatalf("the saved file: %q, %v", saved, err)
	}
	if charts(w.m) != 0 || said(w.m, notTheSavedLine) != 1 {
		t.Errorf("charts %d, said %q", charts(w.m), w.m.Reports())
	}
	if cp, ok := h.CopyOf("midsummer-transit.as"); !ok || cp != was {
		t.Errorf("the session's copy is %+v (%v), want the one it held", cp, ok)
	}
}

// At allow, set by hand to mean no question, the folder is made without one
// and the position is left as it was.
func TestAMissingFolderAtAllowIsMadeWithoutAQuestion(t *testing.T) {
	w := newSaveWorld(t, store.PositionAllow, false, nil)
	position := positionBytes(t)
	w.enterName("Midsummer Transit")
	if w.top() == save.KindFolder {
		t.Fatal("a question was asked at allow")
	}
	w.settle()
	if files := chartFiles(t, w.dir); len(files) != 1 || positionBytes(t) != position {
		t.Errorf("files %v, position file %q", files, positionBytes(t))
	}
}

// A protected folder that does not exist refuses as an existing one does,
// and nothing is made.
func TestAMissingProtectedFolderRefuses(t *testing.T) {
	w := newSaveWorld(t, store.PositionProtected, false, nil)
	w.enterName("Midsummer Transit")
	if p, _ := w.prompt(); w.top() != save.KindPrompt || !strings.HasPrefix(p.Refusal(), "This charts folder is protected.") {
		t.Errorf("top %q, refusal %q", w.top(), p.Refusal())
	}
	if _, err := os.Stat(w.dir); !os.IsNotExist(err) {
		t.Errorf("a folder was made: %v", err)
	}
}

// What was agreed to is read again at the answer: a folder that appeared
// meanwhile gets the old refusal, a folder protected meanwhile refuses; in
// both nothing is written and Astrolog is not asked.
func TestTheFolderAnswerReadsTheFolderAgain(t *testing.T) {
	for _, k := range []string{"y", "a"} {
		t.Run("appeared meanwhile, "+k, func(t *testing.T) {
			w := newSaveWorld(t, "", false, nil)
			w.enterName("Midsummer Transit")
			if err := os.MkdirAll(w.dir, 0o700); err != nil {
				t.Fatal(err)
			}
			position := positionBytes(t)
			w.key(runes(k))
			p, _ := w.prompt()
			if p.Refusal() != store.ErrFolderAppeared.Error() || p.Saving() || w.records.Load() != 0 {
				t.Errorf("refusal %q, saving %v, records %d", p.Refusal(), p.Saving(), w.records.Load())
			}
			if files := chartFiles(t, w.dir); len(files) != 0 || positionBytes(t) != position {
				t.Errorf("files %v, position file %q", files, positionBytes(t))
			}
		})
		t.Run("protected meanwhile, "+k, func(t *testing.T) {
			w := newSaveWorld(t, "", false, nil)
			w.enterName("Midsummer Transit")
			positioned(t, w.dir, store.PositionProtected)
			w.key(runes(k))
			p, _ := w.prompt()
			if !strings.HasPrefix(p.Refusal(), "This charts folder is protected.") || w.records.Load() != 0 {
				t.Errorf("refusal %q, records %d", p.Refusal(), w.records.Load())
			}
			if _, err := os.Stat(w.dir); !os.IsNotExist(err) || store.ReadPosition(w.dir).Stored != store.PositionProtected {
				t.Errorf("a folder was made (%v) or the position changed", err)
			}
		})
	}
}

// holdFolder takes dir's writing lock through a file of its own, as another
// Sextile window would, and returns the release.
func holdFolder(t *testing.T, dir string) func() {
	t.Helper()
	path := store.BackupDir(dir) + ".writer.lock"
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	release := func() { f.Close() }
	t.Cleanup(release)
	return release
}

const busyText = "Another Sextile window writes this charts folder. Nothing was written."

// While another window holds the folder a save writes nothing and asks
// nothing of Astrolog; the refusal shows under the prompt and the name is
// kept; once the holder has gone, the same Enter goes on to its question.
func TestSaveInAFolderAnotherWindowHolds(t *testing.T) {
	w := newSaveWorld(t, store.PositionAsk, true, nil)
	release := holdFolder(t, w.dir)
	before := folder(t, w.dir)
	w.enterName("Anna Return")
	if p, _ := w.prompt(); p.Refusal() != busyText || w.top() != save.KindPrompt || p.Typed() != "Anna Return" {
		t.Errorf("refusal %q, top %q, name %q", p.Refusal(), w.top(), p.Typed())
	}
	if folder(t, w.dir) != before || w.records.Load() != 0 {
		t.Error("the folder changed, or Astrolog was asked")
	}
	release()
	w.key(enterKey)
	if w.top() != save.KindFirstWrite {
		t.Errorf("after the holder left, top %q, want the question", w.top())
	}
}

// pressFolderRow runs "Protect the charts folder, or not" from Keybindings:
// `?`, the row found by its words, Enter.
func pressFolderRow(t *testing.T, m Model) Model {
	t.Helper()
	m = send(m, runes("?"))
	for _, r := range "protect the charts folder" {
		if r == ' ' {
			m = send(m, tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}})
			continue
		}
		m = send(m, runes(string(r)))
	}
	if kb := kbOf(t, m); len(kb.st.Matches) != 1 {
		t.Fatalf("%d rows match the folder row, want one", len(kb.st.Matches))
	}
	return send(m, enterKey)
}

// folderRowWorld is a running screen whose charts folder is at p.
func folderRowWorld(t *testing.T, p store.Position) (Model, string) {
	t.Helper()
	sessionSandbox(t)
	dir := store.ChartsDir()
	positioned(t, dir, p)
	m := answer(wantText(textScreen(), 1), 1, false, chartOf(sun, moon))
	if !m.running() {
		t.Fatal("premise: the screen is not running")
	}
	return m, dir
}

const protectedLine = "protected, Sextile writes nothing here"

// The folder row protects a folder at ask, add or with no line, in one press,
// and the door then refuses; the next press opens it to ask again.
func TestTheFolderRowProtectsAndOpens(t *testing.T) {
	for _, p := range []store.Position{"", store.PositionAsk, store.PositionAdd} {
		t.Run("stored "+string(p), func(t *testing.T) {
			m, dir := folderRowWorld(t, p)
			m = pressFolderRow(t, m)
			if store.ReadPosition(dir).Stored != store.PositionProtected || said(m, protectedLine) != 1 {
				t.Fatalf("stored %q, said %q", store.ReadPosition(dir).Stored, m.Reports())
			}
			if _, err := store.OriginalsDoor(dir).Place("anna", []byte(annaPool)); err != store.ErrOriginalsProtected {
				t.Errorf("the door answered %v, want it to refuse", err)
			}
			m = pressFolderRow(t, m)
			if store.ReadPosition(dir).Stored != store.PositionAsk || said(m, "Sextile asks before each write") != 1 {
				t.Errorf("the second press: stored %q, said %q", store.ReadPosition(dir).Stored, m.Reports())
			}
		})
	}
	t.Run("in a run started read-only", func(t *testing.T) {
		m, dir := folderRowWorld(t, store.PositionProtected)
		t.Setenv("SEXTILE_CHARTS_READONLY", "1")
		m = pressFolderRow(t, m)
		if store.ReadPosition(dir).Stored != store.PositionAsk || said(m, "asks first from the next start, writes nothing now") != 1 {
			t.Errorf("stored %q, said %q", store.ReadPosition(dir).Stored, m.Reports())
		}
		if store.ReadPosition(dir).Effective != store.PositionProtected {
			t.Error("this run is no longer protected")
		}
	})
}

// The folder row leaves a hand-set allow and a faulty position file as they
// are, and says why; another window holding the folder changes nothing.
func TestTheFolderRowLeavesWhatItMustNotChange(t *testing.T) {
	t.Run("allow", func(t *testing.T) {
		m, dir := folderRowWorld(t, store.PositionAllow)
		before := positionBytes(t)
		m = pressFolderRow(t, m)
		if positionBytes(t) != before || said(m, "no question before a write, set in launcher-originals.conf") != 1 {
			t.Errorf("position file %q, said %q (%s)", positionBytes(t), m.Reports(), dir)
		}
	})
	t.Run("a faulty file", func(t *testing.T) {
		m, dir := folderRowWorld(t, "")
		id := folderIdentity(t, dir)
		faulty := id + "=ask\n" + id + "=add\n"
		if err := os.MkdirAll(filepath.Dir(store.PositionFile()), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(store.PositionFile(), []byte(faulty), 0o600); err != nil {
			t.Fatal(err)
		}
		m = pressFolderRow(t, m)
		if positionBytes(t) != faulty || said(m, "protected, launcher-originals.conf has 2 lines for it") != 1 {
			t.Errorf("position file %q, said %q", positionBytes(t), m.Reports())
		}
	})
	t.Run("another window", func(t *testing.T) {
		m, dir := folderRowWorld(t, store.PositionAsk)
		holdFolder(t, dir)
		m = pressFolderRow(t, m)
		if store.ReadPosition(dir).Stored != store.PositionAsk || said(m, "another Sextile window writes this charts folder, nothing was written") != 1 {
			t.Errorf("stored %q, said %q", store.ReadPosition(dir).Stored, m.Reports())
		}
	})
}

// The folder row waits for the start: before it, it does nothing.
func TestTheFolderRowWaitsForTheStart(t *testing.T) {
	sessionSandbox(t)
	dir := store.ChartsDir()
	positioned(t, dir, store.PositionAsk)
	m := textScreen()
	if why := m.blocked(keys.BindingOriginals); why != whyLoading {
		t.Fatalf("the gate says %q, want %q", why, whyLoading)
	}
	m = pressFolderRow(t, m)
	if store.ReadPosition(dir).Stored != store.PositionAsk || len(m.Reports()) != 0 {
		t.Errorf("the row ran before the start: stored %q, said %q", store.ReadPosition(dir).Stored, m.Reports())
	}
}

// The landing of a write is fenced by its identities: it lands after its
// prompt was closed, after another popup was put on top, after the prompt was
// closed and opened again, and after the sitting was replaced; each with the
// write still running and with its answer already queued. In every case the
// file stands and the Log says it once; only what the landing's identities
// still name is touched.
func TestSaveLandingIsFencedByItsIdentities(t *testing.T) {
	cases := []struct {
		name   string
		change func(w saveWorld)
		check  func(t *testing.T, w saveWorld, inv uint64, was view)
	}{
		{"Esc during the write", func(w saveWorld) { w.key(escKey) }, func(t *testing.T, w saveWorld, _ uint64, was view) {
			if len(w.m.popups) != 0 || len(w.m.st.Popups()) != 0 {
				t.Errorf("popups %v", kinds(w.m))
			}
			// the line alone: nothing opens and nothing of the view moves
			if now := viewOf(t, w); now != was {
				t.Errorf("the view moved:\n%+v\nwas\n%+v", now, was)
			}
		}},
		{"a popup on top", func(w saveWorld) {
			w.m, _ = w.m.apply(actOf(func(a *door.Act) { a.Push(stubPopup{"keybindings"}) }))
		}, func(t *testing.T, w saveWorld, _ uint64, _ view) {
			if k := kinds(w.m); len(k) != 1 || k[0] != "keybindings" {
				t.Errorf("the landing closed %v, not the save prompt alone", k)
			}
		}},
		{"the prompt closed and opened again", func(w saveWorld) {
			w.key(escKey, tea.KeyMsg{Type: tea.KeyCtrlS}, runes("B"))
		}, func(t *testing.T, w saveWorld, inv uint64, _ view) {
			p, ok := w.prompt()
			if !ok || p.Typed() != "B" || w.m.stack()[0].inv == inv {
				t.Errorf("the new prompt was touched: %+v", w.m.popups)
			}
		}},
		{"the sitting replaced", func(w saveWorld) { w.m = setUp(w.t, w.m) }, func(t *testing.T, w saveWorld, _ uint64, _ view) {
			if charts(w.m) != 0 {
				t.Errorf("the new sitting gained %d charts", charts(w.m))
			}
		}},
	}
	for _, c := range cases {
		for _, queued := range []bool{false, true} {
			t.Run(c.name+map[bool]string{false: ", still running", true: ", already queued"}[queued], func(t *testing.T) {
				gate := make(chan struct{})
				w := newSaveWorld(t, store.PositionAdd, true, gate)
				w.enterName("Anna")
				inv := w.m.stack()[0].inv
				reader := w.cmds[len(w.cmds)-1]
				w.cmds = nil
				var msg tea.Msg
				if queued {
					close(gate)
					msg = reader()
				}
				was := viewOf(t, w)
				c.change(w)
				if !queued {
					close(gate)
					msg = reader()
				}
				w.cmds = nil
				w.deliver(msg)
				w.settle()
				if _, err := os.Stat(filepath.Join(w.dir, "anna.as")); err != nil {
					t.Errorf("the file does not stand: %v", err)
				}
				if n := said(w.m, `"Anna" saved as `); n != 1 {
					t.Errorf("the Log said it %d times: %q", n, w.m.Reports())
				}
				c.check(t, w, inv, was)
			})
		}
	}
}

// view is what a landing must not move once its prompt is closed: the
// cursor, the focus, the sitting's charts and the session folder.
type view struct {
	cursor  int
	focus   PanelID
	charts  int
	session string
}

func viewOf(t *testing.T, w saveWorld) view {
	t.Helper()
	return view{w.m.sit.Cursor(), w.m.focused(), charts(w.m), tree(t, w.m.opt.Session.Dir())}
}

// The saved chart's opening is a pick, as the old screen's was: a chart
// opened by Ctrl+O after the save landed and before its opening lands
// supersedes it. The cursor stays on the chart picked, and the saved chart
// is not opened.
func TestSaveOpeningIsSupersededByANewerPick(t *testing.T) {
	w := newSaveWorld(t, store.PositionAdd, true, nil)
	zone, err := time.LoadLocation(berlin.TZ)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := astrolog.ChartRecord(context.Background(), astrolog.ChartToSave{Name: "Bert", Place: berlin.Display(), When: time.Date(1990, 6, 15, 12, 0, 0, 0, zone), Lon: berlin.Lon, Lat: berlin.Lat})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.dir, "bert.as"), rec, 0o600); err != nil {
		t.Fatal(err)
	}
	w.enterName("Anna")
	write := w.cmds[len(w.cmds)-1]
	w.cmds = nil
	w.deliver(write()) // the save lands: its opening is asked
	if said(w.m, `"Anna" saved as `) != 1 || len(w.cmds) == 0 {
		t.Fatalf("the save did not land: said %q, %d readers", w.m.Reports(), len(w.cmds))
	}
	opening := w.cmds[len(w.cmds)-1]
	if b, ok := opening().(tea.BatchMsg); ok {
		opening = b[len(b)-1] // the notice's timer comes first
	}
	w.cmds = nil
	held := opening() // its answer is in, not yet applied
	// The program reads on while that answer waits in its queue: the reader
	// that took it is counted back when it is delivered.
	w.m.readers--
	var next tea.Cmd
	w.m, next = w.m.listen()
	w.cmds = append(w.cmds, next)
	w.openList()
	w.pick("bert.as")
	if got := opened(w.m); len(got) != 1 || got[0] != "Bert" {
		t.Fatalf("Ctrl+O opened %v, want Bert (said %q, popups %v, pending %d, readers %d)", got, w.m.Reports(), kinds(w.m), w.m.eng.Pending(), w.m.readers)
	}
	w.m.readers++
	w.deliver(held)
	w.settle()
	slots := w.m.sit.Slots()
	if got := opened(w.m); len(got) != 1 || got[0] != "Bert" || slots.All()[w.m.sit.Cursor()].Chart.Name != "Bert" {
		t.Errorf("after the late opening: charts %v, cursor %d", got, w.m.sit.Cursor())
	}
}

// Always on a missing folder, through the keys: a write that fails after the
// folder was made (the journal cannot be written) leaves no folder and no
// line in the position file.
func TestAFailedSaveTakesBackTheFolderAndItsLine(t *testing.T) {
	w := newSaveWorld(t, "", false, nil)
	position := positionBytes(t)
	if err := os.MkdirAll(store.JournalPath(w.dir), 0o700); err != nil {
		t.Fatal(err)
	}
	w.enterName("Midsummer Transit")
	w.key(runes("a"))
	w.settle()
	p, ok := w.prompt()
	if !ok || p.Saving() || !strings.HasPrefix(p.Refusal(), "The journal could not be written.") {
		t.Errorf("prompt %v, saving %v, refusal %q", ok, p.Saving(), p.Refusal())
	}
	if _, err := os.Stat(w.dir); !os.IsNotExist(err) {
		t.Errorf("the folder was left: %v", err)
	}
	if r := store.ReadPosition(w.dir); r.HasLine || strings.Contains(positionBytes(t), "=") != strings.Contains(position, "=") {
		t.Errorf("the position file holds %q (%+v), was %q", positionBytes(t), r, position)
	}
}

// A refusal replaces only its own prompt: not a popup put on top of it, and
// nothing once the prompt was closed; the Log says it either way.
func TestSaveRefusalTouchesOnlyItsPrompt(t *testing.T) {
	for _, closed := range []bool{false, true} {
		gate := make(chan struct{})
		w := newSaveWorld(t, store.PositionAdd, true, gate)
		if err := os.WriteFile(filepath.Join(w.dir, "anna.as"), []byte(annaPool), 0o600); err != nil {
			t.Fatal(err)
		}
		w.enterName("Anna")
		if closed {
			w.key(escKey)
		} else {
			w.m, _ = w.m.apply(actOf(func(a *door.Act) { a.Push(stubPopup{"keybindings"}) }))
		}
		close(gate)
		w.settle()
		if said(w.m, `"Anna" was not saved, a chart has that name`) != 1 {
			t.Errorf("closed %v: said %q", closed, w.m.Reports())
		}
		if closed {
			if len(w.m.popups) != 0 {
				t.Errorf("a refusal after Esc opened %v", kinds(w.m))
			}
			continue
		}
		p, ok := w.m.stack()[0].p.(save.Prompt)
		_, top := w.m.stack()[1].p.(stubPopup)
		if len(w.m.popups) != 2 || !ok || p.Refusal() == "" || !top {
			t.Errorf("the refusal reached the wrong popup: %+v", w.m.popups)
		}
	}
}

// A writer's answer reaches the screen though a reader of another row was
// out when it asked: after that reader's answer, one is out again.
func TestAWriterIsHeardAfterTheTextAnswers(t *testing.T) {
	gate := make(chan struct{})
	w := newSaveWorld(t, store.PositionAdd, true, gate)
	m := wantText(w.m, w.m.text.Want(textQuestion{at: 1}, func(context.Context) (chartFrame, error) {
		return chartFrame{Result: chartOf(sun, moon)}, nil
	}))
	m, textReader := m.listen()
	w.m = m
	w.enterName("Anna")
	next, cmd := w.m.Update(textReader())
	w.m = next.(Model)
	if cmd == nil {
		t.Fatal("after the text's answer no reader is out for the writer")
	}
	close(gate)
	w.cmds = []tea.Cmd{cmd}
	w.settle()
	if said(w.m, `"Anna" saved as `) != 1 {
		t.Fatalf("the writer was not heard: %q", w.m.Reports())
	}
}

// stubPopup is a popup that takes every key and does nothing.
type stubPopup struct{ kind state.PopupKind }

func (s stubPopup) Kind() state.PopupKind { return s.kind }
func (s stubPopup) Update(door.Facts, uint64, tea.KeyMsg, *door.Act) door.Popup {
	return s
}
func (stubPopup) Over() bool                      { return false }
func (stubPopup) Listed() bool                    { return false }
func (stubPopup) Box(door.Facts, int, int) string { return "" }

// The screen's test helpers, used across the package.

var berlin = location.PlaceInfo{Name: "Berlin", Country: "DE", Lat: 52.52, Lon: 13.4, TZ: "Europe/Berlin"}

// setUp sets the charts up: Now at Berlin, under the cursor.
func setUp(t *testing.T, m Model) Model {
	t.Helper()
	slots, err := store.NewSlots(time.Date(2026, 11, 20, 2, 45, 0, 0, time.UTC), berlin)
	if err != nil {
		t.Fatal(err)
	}
	m, _ = m.apply(actOf(func(t *door.Act) { t.Sitting(sitting.ChartsSetUp{Slots: slots}) }))
	return m
}

func actOf(f func(*door.Act)) *door.Act {
	t := &door.Act{}
	f(t)
	return t
}

// keyMsg is the key named k: a name Bubble Tea gives one, or runes.
func keyMsg(k string) tea.KeyMsg {
	switch k {
	case "ctrl+s":
		return tea.KeyMsg{Type: tea.KeyCtrlS}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "up":
		return tea.KeyMsg{Type: tea.KeyUp}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	}
	if t, ok := namedKeyTypes[k]; ok {
		return tea.KeyMsg{Type: t}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
}

// namedKeyTypes maps bubbletea's own key names ("left", "pgdown") to their
// types: a name is one key, never a burst of its letters.
var namedKeyTypes = func() map[string]tea.KeyType {
	out := map[string]tea.KeyType{}
	for k := tea.KeyType(-200); k <= 200; k++ {
		if k == tea.KeyRunes {
			continue
		}
		if name := k.String(); name != "" && !strings.HasPrefix(name, "%!") {
			out[name] = k
		}
	}
	return out
}()

// keysIn presses each key and returns the last command a key gave (the
// reader the door keeps out, once it asked).
func keysIn(t *testing.T, m Model, ks ...string) (Model, tea.Cmd) {
	t.Helper()
	var reader tea.Cmd
	for _, k := range ks {
		next, cmd := m.Update(keyMsg(k))
		m = next.(Model)
		if cmd != nil {
			reader = cmd
		}
	}
	return m, reader
}

func deliver(t *testing.T, m Model, msg tea.Msg) Model {
	t.Helper()
	next, _ := m.Update(msg)
	return next.(Model)
}

func said(m Model, part string) int {
	n := 0
	for _, r := range m.Reports() {
		if strings.Contains(r, part) {
			n++
		}
	}
	return n
}

func kinds(m Model) []state.PopupKind {
	var k []state.PopupKind
	for _, p := range m.st.Popups() {
		k = append(k, p.Kind)
	}
	return k
}

func charts(m Model) int { return m.sit.Slots().AnchoredCount() }
