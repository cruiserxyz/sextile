package screen

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/yesno"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// Charts changed in the charts folder (decision 0057): the old screen's
// copy_open_test, copy_r1_test and copy_r2_test pool-change cases, on a
// session restored at start.

// openCopies seeds the scratch session with a copy of each pool file, every
// chart open, the first selected, and returns the session folder.
func openCopies(t *testing.T, files ...[2]string) string {
	t.Helper()
	dir := sessionSandbox(t)
	h := open(t)
	s := h.Session()
	for i, f := range files {
		pool(t, f[0], f[1])
		s.Slots = append(s.Slots, store.SessionSlot{Chart: copyIn(t, h, f[0]), Usable: true, Selected: i == 0})
	}
	writeSession(t, h, s)
	return dir
}

// askedAtStart is a restore of Anna's copy after her pool file moved to
// Berlin: the start's scan asks.
func askedAtStart(t *testing.T) (*driver, string) {
	t.Helper()
	dir := openCopies(t, [2]string{"anna.as", annaPool})
	pool(t, "anna.as", annaMoved)
	d := startRestored(t)
	if _, ok := d.question(); !ok {
		t.Fatalf("no question at the start (popups %v, reports %q)", d.popupKinds(), d.m.Reports())
	}
	return d, dir
}

func differs(d *driver, i int) bool { return d.m.withDiffers(d.slots()).All()[i].Chart.Differs }

// sessionAndPool is every file of the session and of the charts folder, with
// its mode.
func sessionAndPool(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	for _, root := range []string{dir, store.ChartsDir()} {
		_ = filepath.Walk(root, func(p string, fi os.FileInfo, err error) error {
			if err != nil || fi.IsDir() {
				return nil
			}
			c, _ := os.ReadFile(p)
			b.WriteString(p + " " + fi.Mode().String() + " " + string(c) + "\n")
			return nil
		})
	}
	return b.String()
}

// At the start one question lists the chart that changed and what changed,
// No lit, and the chart carries the mark.
func TestOneQuestionListsTheChangedChartAndWhatChanged(t *testing.T) {
	d, _ := askedAtStart(t)
	q, _ := d.question()
	if q.Buttons[q.Lit].Label != yesno.No {
		t.Errorf("lit = %q, want No", q.Buttons[q.Lit].Label)
	}
	text := d.questionText()
	for _, want := range []string{"Charts changed in your charts folder", "Anna, the place changed", "Take the new versions into this session?", "The old versions stay in the session."} {
		if !strings.Contains(text, want) {
			t.Errorf("the question does not say %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "moment") {
		t.Errorf("the question names a moment that did not change:\n%s", text)
	}
	if !differs(d, 0) {
		t.Error("the changed chart carries no mark")
	}
	if n := len(d.popupKinds()); n != 1 {
		t.Errorf("%d popups, want the one question", n)
	}
}

// A file whose bytes changed and whose chart did not is neither asked about
// nor marked.
func TestAFileThatChangedOnlyInBytesIsNotAsked(t *testing.T) {
	openCopies(t, [2]string{"anna.as", annaPool})
	pool(t, "anna.as", strings.Replace(annaPool, "@AI780", "@AI780  ; a note", 1))
	d := startRestored(t)
	if _, ok := d.question(); ok || differs(d, 0) {
		t.Error("a byte-only change was asked about or marked")
	}
}

// No, Esc and Enter on the lit No change nothing: the session, its files and
// the pool stay as they were, the question closes, and the mark stays.
func TestNoEscAndEnterOnTheLitNoChangeNothing(t *testing.T) {
	for _, k := range []string{"n", "esc", "enter"} {
		t.Run(k, func(t *testing.T) {
			d, dir := askedAtStart(t)
			before, sess := sessionAndPool(t, dir), d.m.opt.Session.Session()
			d.key(k)
			if _, ok := d.question(); ok {
				t.Error("the question stays open")
			}
			if after := sessionAndPool(t, dir); after != before {
				t.Errorf("files changed:\n%s\n---\n%s", before, after)
			}
			if fmt.Sprint(d.m.opt.Session.Session()) != fmt.Sprint(sess) {
				t.Error("the session changed")
			}
			if !differs(d, 0) || d.slots().All()[0].Chart.Place.Name != "Munich, Germany" {
				t.Error("the chart or its mark changed")
			}
		})
	}
}

// Yes takes exactly the version the question showed: the copy changes, the
// old version is kept 0400 in the session's revisions, the open chart reads
// the new copy where it stands, its selection and the cursor kept, the mark
// goes, the trash holds nothing and the pool is not written.
func TestYesTakesTheShownVersionAndTheOpenChartReadsIt(t *testing.T) {
	d, dir := askedAtStart(t)
	poolBefore := readFile(t, filepath.Join(store.ChartsDir(), "anna.as"))
	h := d.m.opt.Session
	cp, _ := h.CopyOf("anna.as")
	cursor := d.m.sit.Cursor()
	d.key("y")
	if got := readFile(t, h.CopyPath(cp.File)); got != annaMoved {
		t.Errorf("the copy holds %q", got)
	}
	s := h.Session()
	if len(s.Revisions) != 1 || len(s.Trash) != 0 {
		t.Fatalf("revisions %+v, trash %+v", s.Revisions, s.Trash)
	}
	rp := filepath.Join(dir, ".revisions", s.Revisions[0].ID)
	if fi, err := os.Stat(rp); err != nil || fi.Mode().Perm() != 0o400 || readFile(t, rp) != annaPool {
		t.Errorf("the old version: %v %v", fi, err)
	}
	if got := folder(t, filepath.Join(dir, ".revisions")); got != s.Revisions[0].ID+"\n"+annaPool {
		t.Errorf("the revisions hold %q", got)
	}
	slot := d.slots().All()[0]
	if slot.Chart.Place.Name != "Berlin, Germany" || d.slots().AnchoredCount() != 1 || !d.slots().SlotSelected(0) {
		t.Errorf("the open chart: place %q, %d open, selected %v", slot.Chart.Place.Name, d.slots().AnchoredCount(), d.slots().SlotSelected(0))
	}
	if d.m.sit.Cursor() != cursor {
		t.Errorf("the cursor moved from %d to %d", cursor, d.m.sit.Cursor())
	}
	if differs(d, 0) {
		t.Error("the mark stayed after Yes")
	}
	if !d.reported("Anna changed in its file, the new version is shown") {
		t.Errorf("reports = %q", d.m.Reports())
	}
	if readFile(t, filepath.Join(store.ChartsDir(), "anna.as")) != poolBefore {
		t.Error("the pool file changed")
	}
	// What Yes took is what the next quit writes.
	m := d.quit()
	if err := m.WriteErr(); err != nil {
		t.Fatal(err)
	}
	h = open(t)
	defer h.Close()
	if got := h.Session().Slots; len(got) != 1 || got[0].Chart.Place.Name != "Berlin, Germany" || !got[0].Selected {
		t.Errorf("the quit wrote %+v", got)
	}
}

// A pool file that changed again while the question was open: nothing is
// taken, and the question comes again with the newest version.
func TestAPoolFileChangedWhileTheQuestionWasOpenAsksAgain(t *testing.T) {
	d, _ := askedAtStart(t)
	again := strings.Replace(annaMoved, "52:31N", "52:32N", 1)
	pool(t, "anna.as", again)
	h := d.m.opt.Session
	cp, _ := h.CopyOf("anna.as")
	d.key("y")
	if got := readFile(t, h.CopyPath(cp.File)); got != annaPool {
		t.Errorf("the copy changed: %q", got)
	}
	if _, ok := d.question(); !ok {
		t.Fatal("the question did not come again")
	}
	d.key("y")
	if got := readFile(t, h.CopyPath(cp.File)); got != again {
		t.Errorf("Yes on the second question took %q, not the newest version", got)
	}
}

// The question lists every chart; when they do not fit, the list scrolls and
// each cut says how much is hidden, and Yes waits for its end.
func TestTheQuestionListsEveryChartAndScrolls(t *testing.T) {
	var changes scanned
	for i := range 20 {
		changes = append(changes, poolChange{Copy: store.CopyEntry{OriginFile: fmt.Sprintf("c%02d.as", i)}, Title: fmt.Sprintf("Chart %02d", i), Outside: []string{"place"}, Moved: true})
	}
	if body := poolChangedBody(changes, Config{}); len(body) != yesno.Head+20+yesno.Tail {
		t.Fatalf("the body has %d lines for 20 charts", len(body))
	}
	q, ok := poolQuestion(changes, nil, Config{})
	if !ok || !q.Scrolls {
		t.Fatal("no scrolling question")
	}
	m := New(Options{})
	f := door.NewFacts(m.sit, m.st, nil, 100, 24)
	seen := map[string]bool{}
	var p door.Popup = q
	for range 30 {
		box := m.live(p).Box(f, 100, 24)
		for _, l := range strings.Split(box, "\n") {
			if i := strings.Index(l, "Chart "); i >= 0 {
				seen[l[i:i+8]] = true
			}
		}
		p = p.Update(f, 1, keyMsg("down"), &door.Act{})
	}
	if len(seen) != 20 {
		t.Errorf("scrolling showed %d of 20 charts", len(seen))
	}
	if box := m.live(q).Box(f, 100, 24); !strings.Contains(box, "more below. Yes waits for the end of the list") {
		t.Errorf("a cut list does not say it is cut:\n%s", box)
	}
}

// The question says Yes also replaces the chart's own change in the session,
// for the chart retitled there and for no other.
func TestTheQuestionSaysYesReplacesARenamedCopyAndOnlyThat(t *testing.T) {
	sessionSandbox(t)
	pool(t, "anna.as", annaPool)
	pool(t, "bob.as", bobPool)
	h := open(t)
	copyIn(t, h, "anna.as")
	bob := copyIn(t, h, "bob.as")
	_, err := question.RetitleCopy(context.Background(), h, store.NamedChart{Name: "Anna", Source: store.ChartSource{Kind: store.ChartKindFile, File: "anna.as"}}, "Anna Two", "Munich, Germany")
	if err != nil {
		t.Fatal(err)
	}
	cp, _ := h.CopyOf("anna.as")
	anna := readCopy(t, h, cp.File)
	s := h.Session()
	s.Slots = []store.SessionSlot{{Chart: anna, Usable: true}, {Chart: bob, Usable: true}}
	writeSession(t, h, s)
	pool(t, "anna.as", annaMoved)
	pool(t, "bob.as", strings.Replace(bobPool, "5:07E 52:05N", "5:08E 52:06N", 1))
	d := startRestored(t)
	text := strings.Join(strings.Fields(strings.NewReplacer("│", " ", "\n", " ").Replace(d.questionText())), " ")
	for _, want := range []string{"Anna Two, the place changed. Your own change to it is replaced Bob", "Bob, the place changed Take"} {
		if !strings.Contains(text, want) {
			t.Errorf("the question does not say %q:\n%s", want, text)
		}
	}
}

// A scan that is not the newest changes nothing; a scan after a pick asks no
// question, and a start's scan not landed yet still does.
func TestAnOlderScanIsDroppedAndALaterScanDoesNotAsk(t *testing.T) {
	d, _ := askedAtStart(t)
	d.key("n")
	old := scannedMsg{}
	old.l.Current = false
	d.send(old)
	if !differs(d, 0) {
		t.Error("an older scan, which found nothing, cleared the mark")
	}
	d.m = d.m.scanPoolChanges()
	d.settle()
	if _, ok := d.question(); ok {
		t.Error("a scan after a pick asked the question")
	}
	if !differs(d, 0) {
		t.Error("the scan after a pick cleared the mark of a chart that still differs")
	}
}

// The mark is drawn on the chart's row, after its title.
func TestTheMarkIsDrawnOnTheChangedChartsRow(t *testing.T) {
	d, _ := askedAtStart(t)
	d.key("n")
	mark := term.DiffersMark(d.m.opt.Config)
	for _, l := range strings.Split(d.m.View(), "\n") {
		if strings.Contains(l, "Anna") {
			if !strings.Contains(l, "Anna "+mark) {
				t.Errorf("Anna's row carries no mark: %q", l)
			}
			return
		}
	}
	t.Errorf("no row names Anna (reports %q):\n%s", d.m.Reports(), d.m.View())
}

// The charts folder is scanned only when the session holds a copy: with none,
// no question runs at all, so the start asks one question at a time (the
// judge's guard, 0045). A session with copies is scanned at the start:
// askedAtStart's tests.
func TestASessionWithNoCopyIsNotScanned(t *testing.T) {
	sessionSandbox(t)
	if d := startRestored(t); d.m.restore.asked != 0 || d.m.restore.scan != nil {
		t.Errorf("a session with no copies was scanned (%d asked)", d.m.restore.asked)
	}
}

// A scan whose answer is already taken when the session's last copy goes does
// not count: it judged a copy the session no longer holds, so it neither marks
// a chart nor asks. A fence alone misses an answer already taken.
func TestAnOlderScanDoesNotCountOnceTheLastCopyGoes(t *testing.T) {
	openCopies(t, [2]string{"anna.as", annaPool})
	pool(t, "anna.as", annaMoved)
	h := open(t)
	m := New(offline(Options{Session: h, Now: func() time.Time { return restoreNow }}))
	m.width, m.height = 132, 40
	d := &driver{t: t, m: m}
	_, aspects := registries()
	for _, msg := range []tea.Msg{probedMsg{}, ephemerisMsg{}, prefsMsg{candidate: &berlinCity},
		atlasMsg{index: []location.Indexed{}}, objectsMsg{rows: restoreRegistry()}, aspectsMsg{rows: aspects}} {
		d.send(msg)
	}
	// Every answer is delivered but the scan's, which is held as taken.
	var held tea.Msg
	for held == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		msg, ok := d.m.eng.Next(ctx)
		cancel()
		if !ok {
			t.Fatal("the start's scan never answered")
		}
		if _, ok := unacted(msg).(scannedMsg); ok {
			held = msg
			continue
		}
		d.send(msg)
	}
	// The pool file goes back, and the copy, unchanged against it again, is
	// left to the trash: the session holds no copy any more.
	pool(t, "anna.as", annaPool)
	cp, _ := h.CopyOf("anna.as")
	if _, err := h.LeaveUnchanged(cp.File); err != nil || len(h.Session().Copies) != 0 {
		t.Fatalf("the copy did not go: %v, copies %v", err, h.Session().Copies)
	}
	d.m = d.m.scanPoolChanges()
	d.send(held)
	d.settle()
	if _, ok := d.question(); ok || len(d.m.restore.differing) != 0 {
		t.Errorf("the older scan counted: question %v, marks %v", ok, d.m.restore.differing)
	}
}

// A writer asked while every surface has settled has a reader out for its
// answer: Yes on the question takes the new versions with nothing waiting on
// screen, and its landing must reach the screen: a reader is out while the
// engine owes an answer.
func TestAWriterAskedOnASettledScreenHasAReader(t *testing.T) {
	d, _ := askedAtStart(t)
	if d.m.readers != 0 || d.m.eng.Pending() != 0 {
		t.Fatalf("before Yes: %d readers, %d owed", d.m.readers, d.m.eng.Pending())
	}
	d.send(keyMsg("y"))
	if d.m.eng.Pending() == 0 {
		t.Fatal("Yes asked no writer")
	}
	if d.m.readers == 0 {
		t.Error("the writer's answer is owed and no reader is out for it")
	}
}
