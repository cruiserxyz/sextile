package screen

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/store"
)

// Each chart keeps its own lens (old ui/frames_lens_test.go): a chart whose
// file names its house system is cast and tagged in it under a default of
// another.

// equinoxFile is the fixture chart that names Placidus, with a title (an
// untitled file is asked for one when it is picked).
func equinoxFile(t *testing.T) string {
	t.Helper()
	return strings.Replace(fixture(t, "Equinox-2026-03.as"), `-zi ""`, `-zi "Equinox"`, 1)
}

// castIn fails the test unless the frame was cast in house system number
// want and not in notWant (Astrolog's -c).
func castIn(t *testing.T, d *driver, want, notWant string) {
	t.Helper()
	f := d.m.textFrame
	if f == nil {
		t.Fatalf("no text frame (reports %q)", d.m.Reports())
	}
	cast := strings.Join(f.Commands, "\n")
	if !strings.Contains(cast, want) || strings.Contains(cast, notWant) {
		t.Errorf("the chart was cast with %q missing or %q present:\n%s", want, notWant, cast)
	}
}

// A chart file that names Placidus is cast in Placidus and its row says so,
// though the default is Whole Sign (the screen's default lens is Hellenistic).
func TestAPickedFileChartIsCastInItsOwnHouses(t *testing.T) {
	sessionSandbox(t)
	pool(t, "equinox.as", equinoxFile(t))
	d := startRestored(t)
	d.send(tea.KeyMsg{Type: tea.KeyCtrlO}).settle()
	d.send(tea.KeyMsg{Type: tea.KeyEnter}).settle()
	if charts(d.m) != 1 {
		t.Fatalf("not opened: reports %q", d.m.Reports())
	}
	if got := d.m.sit.Lens().Houses; got != recipe.WholeSign {
		t.Fatalf("setup: the default is %v, want Whole Sign", got)
	}
	castIn(t, d, " -c 0", " -c 14")
	slot := d.m.sit.Slots().All()[0]
	if tag, want := d.m.rowTag(slot), question.HouseTag("Placidus"); !strings.HasPrefix(tag, want) {
		t.Errorf("the row's tag is %q, want one starting %q", tag, want)
	}
}

// The same chart restored from the session is cast in its file's own system
// once the restore read lands.
func TestARestoredFileChartIsCastInItsOwnHouses(t *testing.T) {
	sessionSandbox(t)
	h := open(t)
	pool(t, "equinox.as", equinoxFile(t))
	s := h.Session()
	s.Slots = append(s.Slots, store.SessionSlot{Chart: copyIn(t, h, "equinox.as"), Usable: true})
	writeSession(t, h, s)
	d := startRestored(t)
	if charts(d.m) != 1 {
		t.Fatalf("restored %d charts (reports %q)", charts(d.m), d.m.Reports())
	}
	d.key("up")
	castIn(t, d, " -c 0", " -c 14")
	if tag := d.m.rowTag(d.slots().All()[0]); !strings.HasPrefix(tag, question.HouseCode(recipe.Placidus)) {
		t.Errorf("the row's tag is %q", tag)
	}
}

// framedScreen is the comparison's screen over charts whose frame records are
// set by set (the chart's index in list order; len(charts) is Now's).
func framedScreen(t *testing.T, nowSelected bool, charts []openChart, set func(i int, r *store.FrameRecord)) *driver {
	t.Helper()
	sessionSandbox(t)
	h := open(t)
	s := h.Session()
	var frames []store.FrameRecord
	for i, c := range charts {
		pool(t, c.file, c.text)
		rec := copyIn(t, h, c.file)
		s.Slots = append(s.Slots, store.SessionSlot{Chart: rec, Usable: true, Selected: c.selected, Bodies: c.bodies})
		fr := store.FrameRecord{File: rec.Source.File, When: rec.When, From: store.FrameFromChosen}
		set(i, &fr)
		frames = append(frames, fr)
	}
	now := store.FrameRecord{Floating: true, From: store.FrameFromChosen}
	set(len(charts), &now)
	s.Frames = append(frames, now)
	s.FloatingSelected = nowSelected
	writeSession(t, h, s)
	return startRestored(t)
}

// ownFrames sets the houses and zodiac of chart i from the lists, by index.
func ownFrames(hs []recipe.HouseSystem, zs []recipe.Zodiac) func(int, *store.FrameRecord) {
	return func(i int, r *store.FrameRecord) {
		if i < len(hs) {
			r.Houses, r.HasHouses = hs[i], true
		}
		if i < len(zs) {
			r.Zodiac, r.HasZodiac = zs[i].RecordName(), true
		}
	}
}

// firstSwitch is the first `-c n` of an Astrolog command: the house system
// the call is cast in, before any chart file's own line.
var firstSwitch = regexp.MustCompile(` -c (\d+) `)

// Operator, 2026-10-24: "changing all group charts is not wanted! only the
// focused chart should have it": each chart's own rows are cast in its own
// house system and zodiac; a comparison carries the base's.
func TestEachChartKeepsItsOwnSystem(t *testing.T) {
	d := framedScreen(t, true, []openChart{
		{file: "bob.as", text: bobPool, selected: true},
		{file: "anna.as", text: annaPool, selected: true},
	}, ownFrames([]recipe.HouseSystem{recipe.Placidus, recipe.WholeSign}, []recipe.Zodiac{recipe.Lahiri, recipe.Tropical}))
	bob, anna := d.slots().All()[0], d.slots().All()[1]
	if l := d.m.sit.OwnLens(bob); l.Houses != recipe.Placidus || l.Zodiac != recipe.Lahiri {
		t.Fatalf("Bob's own lens is %v / %v", l.Houses, l.Zodiac)
	}
	if l := d.m.sit.OwnLens(anna); l.Houses != recipe.WholeSign || l.Zodiac != recipe.Tropical {
		t.Fatalf("Anna's own lens is %v / %v", l.Houses, l.Zodiac)
	}
	if got, want := d.m.rowTag(bob), question.HouseCode(recipe.Placidus)+question.ZodiacCode(recipe.Lahiri); got != want {
		t.Errorf("Bob's row tag = %q, want his own %q", got, want)
	}
	if got, want := d.m.rowTag(anna), question.HouseCode(recipe.WholeSign)+question.ZodiacCode(recipe.Tropical); got != want {
		t.Errorf("Anna's row tag = %q, want her own %q", got, want)
	}
	// On Now's own tab every column is its chart cast alone in its own lens.
	cols := d.m.textFrame.columns
	if len(cols) != 3 {
		t.Fatalf("%d columns, want 3", len(cols))
	}
	for i, s := range d.slots().All() {
		var want question.Result
		var err error
		if s.Floating {
			want, err = question.FirstCallTransits(context.Background(), nil, d.m.sit.Moment(), d.m.sit.Place(), d.m.sit.OwnLens(s))
		} else {
			want, err = question.FirstCallNatalPositions(context.Background(), nil, anchorOf(s), d.m.sit.OwnLens(s))
		}
		if err != nil || cols[i].Err != nil || !slices.Equal(cols[i].Positions, want.Positions) {
			t.Errorf("column %d (%s) is not that chart alone in its own lens (%v)", i, cols[i].Label, err)
		}
	}
	tropicalBob, err := question.FirstCallNatalPositions(context.Background(), nil, anchorOf(bob), d.m.sit.Lens())
	if err != nil || slices.Equal(cols[0].Positions, tropicalBob.Positions) {
		t.Errorf("Bob's column is cast in the default zodiac, not his own (%v)", err)
	}
	// The pair "② in ①" is cast in the base's: Bob's Placidus and Lahiri.
	d.key("up").key("]")
	cross := frameCommandWith(d, " -r0 ")
	if m := firstSwitch.FindStringSubmatch(cross); m == nil || m[1] != "0" {
		t.Errorf("the comparison carried %v, want the base's Placidus (-c 0):\n%s", m, cross)
	}
	annaInBobsZodiac := d.m.sit.OwnLens(anna)
	annaInBobsZodiac.Zodiac = recipe.Lahiri
	want, err := question.FirstCallNatalPositions(context.Background(), nil, anchorOf(anna), annaInBobsZodiac)
	if err != nil {
		t.Fatal(err)
	}
	if got := d.m.textFrame.columns[1].Positions; !slices.Equal(got, want.Positions) {
		t.Error("on the pair tab Anna's column is not cast in the base's zodiac")
	}
}

// Every chart is shown in its own house system on every row and tab; the
// comparison's is the frame's: the base the tab picks, else the chart under
// the cursor on its own tab.
func TestComparisonHousesFollowTheFrame(t *testing.T) {
	own := []recipe.HouseSystem{recipe.Placidus, recipe.Koch, recipe.Campanus}
	d := framedScreen(t, true, []openChart{
		{file: "anna.as", text: annaPool, selected: true},
		{file: "bob.as", text: bobPool, selected: true},
	}, ownFrames(own, nil))
	check := func(frame recipe.HouseSystem, where string) {
		t.Helper()
		for i, s := range d.slots().All() {
			if got := d.m.sit.OwnLens(s).Houses; got != own[i] {
				t.Errorf("%s: slot %d is shown in %v, want its own %v", where, i, got, own[i])
			}
		}
		if got := d.m.sit.PairLens(d.m.sit.Scene()).Houses; got != frame {
			t.Errorf("%s: the comparison carries %v, want the frame's %v", where, got, frame)
		}
	}
	d.key("up").key("up")
	check(recipe.Placidus, "on Anna")
	d.key("down")
	check(recipe.Koch, "an arrow to Bob: his own tab, Bob frames")
	d.key("down")
	check(recipe.Campanus, "on Now's own tab: no pair, the cursor's own")
	d.key("]")
	check(recipe.Placidus, "Now read in Anna: Anna frames")
	d.key("up") // the chosen pair tab stays: Bob read in Anna
	check(recipe.Placidus, "Bob read in Anna: Anna frames")

	// Outside a comparison a chart is shown in its own system too.
	d = framedScreen(t, false, []openChart{
		{file: "anna.as", text: annaPool, selected: true},
		{file: "bob.as", text: bobPool, selected: true},
		{file: "cleo.as", text: cleoPool},
	}, ownFrames([]recipe.HouseSystem{recipe.Placidus, recipe.Koch, recipe.Equal}, nil))
	if got := d.m.sit.OwnLens(d.slots().All()[2]).Houses; got != recipe.Equal {
		t.Errorf("an unselected chart is shown in %v, want its own %v", got, recipe.Equal)
	}
}

// The zodiac follows the same rule: each chart's own on its rows, the frame's
// for the comparison, wherever the cursor stands.
func TestComparisonZodiacFollowsTheFrame(t *testing.T) {
	own := []recipe.Zodiac{recipe.Tropical, recipe.Lahiri, recipe.Raman}
	d := framedScreen(t, true, []openChart{
		{file: "anna.as", text: annaPool, selected: true},
		{file: "bob.as", text: bobPool, selected: true},
	}, ownFrames(nil, own))
	check := func(frame recipe.Zodiac, where string) {
		t.Helper()
		for i, s := range d.slots().All() {
			if got := d.m.sit.OwnLens(s).Zodiac; got != own[i] {
				t.Errorf("%s: slot %d is shown in %v, want its own %v", where, i, got, own[i])
			}
		}
		if got := d.m.sit.PairLens(d.m.sit.Scene()).Zodiac; got != frame {
			t.Errorf("%s: the comparison carries %v, want the frame's %v", where, got, frame)
		}
	}
	d.key("up").key("up")
	check(recipe.Tropical, "on Anna")
	d.key("down")
	check(recipe.Lahiri, "an arrow to Bob")
	d.key("down")
	check(recipe.Raman, "Now's own tab")
	d.key("]")
	check(recipe.Tropical, "Now read in Anna: Anna frames")
	d.key("up") // the chosen pair tab stays: Bob read in Anna
	check(recipe.Tropical, "Bob read in Anna: Anna frames")
}

// The floating slot never frames another chart: every pair tab, on any row,
// is framed by an anchored chart and its comparison never carries Now's own
// system; on Now's own tab every row keeps its own.
func TestNowNeverFramesOtherHouses(t *testing.T) {
	d := framedScreen(t, true, []openChart{
		{file: "anna.as", text: annaPool, selected: true},
		{file: "bob.as", text: bobPool, selected: true},
	}, ownFrames([]recipe.HouseSystem{recipe.Koch, recipe.Equal, recipe.WholeSign}, nil))
	if sc := d.m.sit.Scene(); !sc.Comparing || sc.Pair != nil || sc.Frame == nil || !sc.Frame.Floating {
		t.Fatalf("setup: want comparing on Now's own tab, got comparing %v pair %v", sc.Comparing, sc.Pair)
	}
	// What the operator reads on Now's own tab: each row its own tag.
	screen := ansi.Strip(d.m.View())
	for _, hs := range []recipe.HouseSystem{recipe.Koch, recipe.Equal, recipe.WholeSign} {
		if tag := question.HouseCode(hs) + question.ZodiacCode(recipe.Tropical); !strings.Contains(screen, tag) {
			t.Errorf("no row carries %s on Now's own tab:\n%s", tag, screen)
		}
	}
	for cursor := 2; cursor >= 0; cursor-- {
		for range len(d.m.sit.Scene().Pairs) + 1 {
			d.key("]")
			sc := d.m.sit.Scene()
			if sc.Pair == nil {
				continue
			}
			if sc.Frame == nil || sc.Frame.Floating {
				t.Errorf("cursor %d, pair %s in %s: Now frames it", cursor, sc.Pair.Right.Chart.Name, sc.Pair.Left.Chart.Name)
			}
			if got := d.m.sit.PairLens(sc).Houses; got == recipe.WholeSign {
				t.Errorf("cursor %d, pair %s in %s: the comparison carries Now's Whole Sign", cursor, sc.Pair.Right.Chart.Name, sc.Pair.Left.Chart.Name)
			}
		}
		d.key("up")
	}
}

// A frame chosen under a chart's pool name holds for its copy in the session:
// the chart is shown in it as soon as it is restored.
func TestARestoredPoolFilesChoiceHoldsForItsCopy(t *testing.T) {
	dir := sessionSandbox(t)
	pool(t, "anna.as", annaPool)
	h := open(t)
	cp := copyIn(t, h, "anna.as")
	h.Close()
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	h = open(t)
	rec := cp
	rec.Source.File = "anna.as"
	s := h.Session()
	s.Slots = []store.SessionSlot{{Chart: rec, Usable: true}}
	s.Frames = []store.FrameRecord{{File: "anna.as", When: rec.When, Houses: recipe.Koch, HasHouses: true, From: store.FrameFromChosen}}
	writeSession(t, h, s)
	d := startRestored(t)
	if l := d.m.sit.OwnLens(d.slots().All()[0]); l.Houses != recipe.Koch || !l.HousesChosen {
		t.Errorf("the copy is shown in %v (chosen %v), want the choice made under the pool name", l.Houses, l.HousesChosen)
	}
}

// Taking a changed chart file's new version reads its house system again.
func TestAChangedFilesNewHousesAreUsedOnceTaken(t *testing.T) {
	openCopies(t, [2]string{"anna.as", annaPool})
	pool(t, "anna.as", annaMoved+"-c Koch\n")
	d := startRestored(t)
	if _, ok := d.question(); !ok {
		t.Fatalf("no question at the start (reports %q)", d.m.Reports())
	}
	if l := d.m.sit.OwnLens(d.slots().All()[0]); l.Houses != recipe.WholeSign {
		t.Fatalf("setup: before Yes the chart is shown in %v", l.Houses)
	}
	d.key("y")
	if l := d.m.sit.OwnLens(d.slots().All()[0]); l.Houses != recipe.Koch {
		t.Errorf("after Yes the chart is shown in %v, want its file's Koch", l.Houses)
	}
}

// A chart's report is cast in its own lens, not the default.
func TestAChartsReportIsCastInItsOwnLens(t *testing.T) {
	d := framedScreen(t, false, []openChart{{file: "anna.as", text: annaPool}}, ownFrames([]recipe.HouseSystem{recipe.Koch}, nil))
	var asked []question.Lens
	d.m.opt.Reports = fromText(func(_ context.Context, _ time.Time, _ location.PlaceInfo, l question.Lens, _ question.RawReportRequest) (string, string, error) {
		asked = append(asked, l)
		return "report\n", "astrolog -fake", nil
	})
	d.m.width, d.m.height = 220, 50
	d.key("up").key("3")
	if !d.m.detailsShown() {
		t.Fatal("fixture: Details is not on screen")
	}
	if len(asked) == 0 {
		t.Fatal("no report was asked")
	}
	for _, l := range asked {
		if l.Houses != recipe.Koch {
			t.Errorf("the report was cast in %v, want Anna's own Koch", l.Houses)
		}
	}
}

// A chart Astrolog cast in another system than the one asked (Placidus does
// not exist north of the polar circle) shows the system it used, starred, on
// its own row.
func TestARowShowsTheSystemAstrologUsedForItsOwnCast(t *testing.T) {
	sessionSandbox(t)
	pool(t, "arctic.as", fixtureMoment(t, "ArcticPlacidus.as"))
	d := startRestored(t)
	d.send(tea.KeyMsg{Type: tea.KeyCtrlO}).settle()
	d.send(tea.KeyMsg{Type: tea.KeyEnter}).settle()
	if charts(d.m) != 1 {
		t.Fatalf("not opened: reports %q", d.m.Reports())
	}
	f := d.m.textFrame
	if f == nil || f.HousesUsed == "" || f.HousesUsed == "Placidus" {
		t.Fatalf("setup: Astrolog used %q for the polar chart, want a substitute", f.HousesUsed)
	}
	tag := d.m.rowTag(d.slots().All()[0])
	if want := question.HouseTag(f.HousesUsed) + "*"; !strings.HasPrefix(tag, want) {
		t.Errorf("the row's tag is %q, want one starting %q (Astrolog used %s)", tag, want, f.HousesUsed)
	}
}

// fixtureMoment is a chart of the astrolog package's moments folder.
func fixtureMoment(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "astrolog", "testdata", "moments", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// unreadableAnna is a restored session of Anna and Bob whose copy of Anna holds
// bytes Astrolog refuses: her read fails at the restore, and nothing names her
// houses. The screen is settled with the cursor on Now.
func unreadableAnna(t *testing.T, houses bool) (*driver, string) {
	t.Helper()
	sessionSandbox(t)
	h := open(t)
	pool(t, "anna.as", annaPool)
	pool(t, "bob.as", bobPool)
	anna, bob := copyIn(t, h, "anna.as"), copyIn(t, h, "bob.as")
	s := h.Session()
	s.Slots = []store.SessionSlot{{Chart: anna, Usable: true}, {Chart: bob, Usable: true}}
	if houses {
		s.Frames = []store.FrameRecord{{File: anna.Source.File, When: anna.When, Houses: recipe.Koch, HasHouses: true, From: store.FrameFromChosen}}
	}
	if err := os.WriteFile(h.CopyPath(anna.Source.File), []byte("not a chart\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeSession(t, h, s)
	return startRestored(t), anna.Source.File
}

// A restored chart whose file cannot be read has no house system: nothing is
// cast for it (no guess in the default system), the Log says why, and the
// next chart is cast as ever.
func TestAChartWhoseFileCannotBeReadIsNotCastInAGuess(t *testing.T) {
	d, _ := unreadableAnna(t, false)
	if charts(d.m) != 2 {
		t.Fatalf("restored %d charts (reports %q)", charts(d.m), d.m.Reports())
	}
	d.key("up").key("up") // Bob, then Anna
	if got := d.m.st.Surfaces()[surfaceText].Content.Kind; got != state.Failed {
		t.Fatalf("the cast for Anna is %v, want it refused", got)
	}
	if want := "Anna was not cast, " + pickFallback; said(d.m, want) != 1 {
		t.Errorf("the Log does not say %q: %q", want, d.m.Reports())
	}
	if d.m.textFrame != nil {
		t.Error("a frame is held for Anna: one cast for it, or Bob's")
	}
	d.key("down") // Bob
	bob, err := question.FirstCallNatalPositions(context.Background(), nil, anchorOf(d.slots().All()[1]), d.m.sit.OwnLens(d.slots().All()[1]))
	if d.m.st.Surfaces()[surfaceText].Content.Kind != state.Landed || err != nil || !slices.Equal(d.m.textFrame.Positions, bob.Positions) {
		t.Errorf("Bob is not cast normally: %v (%v)", d.m.st.Surfaces()[surfaceText].Content.Kind, err)
	}
}

// A choice of houses made for the chart answers for it: it is cast in it.
func TestARecordedChoiceResolvesAnUnreadableChart(t *testing.T) {
	d, _ := unreadableAnna(t, true)
	d.key("up").key("up")
	if got := d.m.st.Surfaces()[surfaceText].Content.Kind; got != state.Landed {
		t.Errorf("the cast for Anna is %v, want it cast in her chosen Koch", got)
	}
}

// While comparing, one unresolved chart among those shown refuses the scene.
func TestAnUnresolvedChartRefusesTheComparison(t *testing.T) {
	d, _ := unreadableAnna(t, false)
	d.key("up").key("up").key(" ") // Anna selected
	d.key("down").key(" ")         // Bob too
	if sc := d.m.sit.Scene(); !sc.Comparing {
		t.Fatalf("setup: not comparing")
	}
	if _, _, bad := d.m.sit.Unresolved(d.m.sit.Scene()); !bad {
		t.Fatal("the comparison with an unresolved chart is resolved")
	}
	if d.m.drawnFrame() != nil {
		t.Error("Bob's own chart is still drawn under the comparison's title")
	}
}

// The report of an unresolved chart is not asked.
func TestAnUnresolvedChartsReportIsNotAsked(t *testing.T) {
	d, _ := unreadableAnna(t, false)
	asked := 0
	d.m.opt.Reports = fromText(func(context.Context, time.Time, location.PlaceInfo, question.Lens, question.RawReportRequest) (string, string, error) {
		asked++
		return "report\n", "astrolog -fake", nil
	})
	d.m.width, d.m.height = 220, 50
	d.key("up").key("up")
	asked = 0
	d.key("3")
	if _, owed := d.m.reportWanted(); owed || asked != 0 {
		t.Errorf("a report was owed (%v) or asked (%d times) for an unresolved chart", owed, asked)
	}
}
