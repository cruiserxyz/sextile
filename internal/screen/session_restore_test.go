package screen

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// marked is chart i's marked objects, in object order.
func marked(s *store.Slots, i int) []aspect.Object { return s.SelectedObjects(i) }

// twoCharts seeds the scratch session with copies of Anna and Bob, Anna
// selected and marked, Now selected and marked, every field the index carries
// set: the name, the drawn set, the actions, the frames, and marks this
// Astrolog does not know. It returns the session folder and what it wrote.
func twoCharts(t *testing.T) (string, store.Session) {
	t.Helper()
	dir := sessionSandbox(t)
	pool(t, "anna.as", annaPool)
	pool(t, "bob.as", bobPool)
	h := open(t)
	anna, bob := copyIn(t, h, "anna.as"), copyIn(t, h, "bob.as")
	s := h.Session()
	s.Name = "scratch"
	s.Drawn = []string{"Sun", "Moon", "Fortune"}
	s.Actions = []string{"Choose zodiac", `Say "now": here`}
	s.Slots = []store.SessionSlot{
		{Chart: anna, Usable: true, Selected: true, Bodies: []string{"Sun", "Moon", "Zorblax"}},
		{Chart: bob, Usable: true, Bodies: []string{"Mars"}},
	}
	s.FloatingSelected = true
	s.FloatingBodies = []string{"North Node", "Quaoar Prime"}
	s.Frames = []store.FrameRecord{
		{File: anna.Source.File, When: anna.When, Zodiac: "sidereal Lahiri", HasZodiac: true},
		{Floating: true, Zodiac: "tropical", HasZodiac: true},
	}
	writeSession(t, h, s)
	h = open(t)
	s = h.Session()
	h.Close()
	return dir, s
}

// The round trip: a session with every field set is restored, quit and opened
// again, and every field of it, and the index line by line, is as it was. The
// store keeps no line it does not know: an index with one is refused whole
// (TestAnUnreadableSessionIsSaidAndLeftAlone), so there is none to carry.
func TestARestoredSessionIsWrittenBackWhole(t *testing.T) {
	dir, before := twoCharts(t)
	index := readFile(t, filepath.Join(dir, "index"))
	files := folder(t, dir)

	d := startRestored(t)
	s := d.slots()
	if s.AnchoredCount() != 2 || s.All()[0].Chart.Name != "Anna" || s.All()[1].Chart.Name != "Bob" {
		t.Fatalf("restored %d charts: %+v", s.AnchoredCount(), s.All())
	}
	if !s.SlotSelected(0) || s.SlotSelected(1) || !s.SlotSelected(2) {
		t.Errorf("selected (Anna, Bob, Now) = %v %v %v, want true false true", s.SlotSelected(0), s.SlotSelected(1), s.SlotSelected(2))
	}
	if got := marked(s, 0); !reflect.DeepEqual(got, []aspect.Object{objSun(), objMoon()}) {
		t.Errorf("Anna's marks = %v", got)
	}
	if got := s.KeptMarks(0); !reflect.DeepEqual(got, []string{"Zorblax"}) {
		t.Errorf("Anna's kept names = %v", got)
	}
	if got := marked(s, 2); !reflect.DeepEqual(got, []aspect.Object{objNode()}) {
		t.Errorf("Now's marks = %v", got)
	}
	if d.m.sit.Cursor() != 2 {
		t.Errorf("the cursor is on chart %d, want Now (2)", d.m.sit.Cursor())
	}
	for _, name := range []string{"Zorblax", "Quaoar Prime"} {
		if n := said(d.m, name+" is not known to this Astrolog, the session keeps its name"); n != 1 {
			t.Errorf("%s said %d times, want once (reports %q)", name, n, d.m.Reports())
		}
	}
	m := d.quit()
	if err := m.WriteErr(); err != nil {
		t.Fatalf("the write: %v", err)
	}
	if got := readFile(t, filepath.Join(dir, "index")); got != index {
		gl, wl := strings.Split(got, "\n"), strings.Split(index, "\n")
		for i := range max(len(gl), len(wl)) {
			g, w := "", ""
			if i < len(gl) {
				g = gl[i]
			}
			if i < len(wl) {
				w = wl[i]
			}
			if g != w {
				t.Errorf("index line %d = %q, want %q", i+1, g, w)
			}
		}
	}
	if got := folder(t, dir); got != files {
		t.Errorf("the session folder changed:\nbefore %s\nafter  %s", files, got)
	}
	h := open(t)
	after := h.Session()
	h.Close()
	if !reflect.DeepEqual(after, before) {
		bv, av := reflect.ValueOf(before), reflect.ValueOf(after)
		for i := range bv.NumField() {
			if !reflect.DeepEqual(bv.Field(i).Interface(), av.Field(i).Interface()) {
				t.Errorf("%s = %+v, want %+v", bv.Type().Field(i).Name, av.Field(i).Interface(), bv.Field(i).Interface())
			}
		}
	}
}

// A slot that names a pool file (a session of an earlier version) is copied
// into the session first and shows the copy: the copy's file holds the pool
// file's bytes, the pool file is untouched, nothing goes to the revisions or
// the trash, and the frames chosen under the pool name hold for the copy.
func TestARestoredPoolFileIsCopiedInAndItsFramesFollow(t *testing.T) {
	dir := sessionSandbox(t)
	pool(t, "anna.as", annaPool)
	h := open(t)
	// Anna as Astrolog reads her, named by her pool file.
	cp := copyIn(t, h, "anna.as")
	h.Close()
	if err := os.RemoveAll(dir); err != nil { // the session of an earlier version held no copy
		t.Fatal(err)
	}
	h = open(t)
	rec := cp
	rec.Source.File = "anna.as"
	s := h.Session()
	s.Slots = []store.SessionSlot{{Chart: rec, Usable: true, Selected: true}}
	s.Frames = []store.FrameRecord{{File: "anna.as", When: rec.When, Zodiac: "sidereal Lahiri", HasZodiac: true}}
	writeSession(t, h, s)
	poolStat, _ := os.Stat(filepath.Join(store.ChartsDir(), "anna.as"))

	d := startRestored(t)
	got := d.slots().All()[0].Chart
	if !store.IsCopyFile(got.Source.File) || d.slots().AnchoredCount() != 1 || !d.slots().SlotSelected(0) {
		t.Fatalf("the chart reads %q (%d open, selected %v), not a copy in the session", got.Source.File, d.slots().AnchoredCount(), d.slots().SlotSelected(0))
	}
	want := got.Source.File + "\n" + annaPool + "\n--\nindex\n" + readFile(t, filepath.Join(dir, "index"))
	if f := folder(t, dir); f != want {
		t.Errorf("the session folder holds\n%s\nwant the index and the copy alone", f)
	}
	if readFile(t, filepath.Join(store.ChartsDir(), "anna.as")) != annaPool {
		t.Error("the pool file changed")
	}
	if after, _ := os.Stat(filepath.Join(store.ChartsDir(), "anna.as")); !after.ModTime().Equal(poolStat.ModTime()) || after.Mode() != poolStat.Mode() {
		t.Error("the pool file was touched")
	}
	m := d.quit()
	if err := m.WriteErr(); err != nil {
		t.Fatal(err)
	}
	h = open(t)
	s = h.Session()
	h.Close()
	if len(s.Slots) != 1 || s.Slots[0].Chart.Source.File != got.Source.File || !s.Slots[0].Selected {
		t.Errorf("the quit wrote %+v", s.Slots)
	}
	if len(s.Frames) != 1 || s.Frames[0].File != got.Source.File || s.Frames[0].Zodiac != "sidereal Lahiri" {
		t.Errorf("the frames written are %+v, want the pool name's under the copy's %q", s.Frames, got.Source.File)
	}
}

// A slot whose pool file cannot be copied (Astrolog cannot read it) is not
// restored, with one line; the others come back.
func TestAPoolFileThatCannotBeCopiedIsNotRestored(t *testing.T) {
	sessionSandbox(t)
	pool(t, "anna.as", annaPool)
	pool(t, "broken.as", "@AI780\n-qb Feb 30 1995 6:00pm DT 1E 11:34E 48:08N\n-zi \"Broken\" \"Nowhere\"\n")
	h := open(t)
	anna := copyIn(t, h, "anna.as")
	broken := store.SessionChart{ID: "broken", Name: "Broken", When: anna.When, Place: anna.Place, Source: store.ChartSource{Kind: store.ChartKindFile, File: "broken.as"}}
	s := h.Session()
	s.Slots = []store.SessionSlot{{Chart: broken, Usable: true}, {Chart: anna, Usable: true, Selected: true}}
	writeSession(t, h, s)

	d := startRestored(t)
	if n := d.slots().AnchoredCount(); n != 1 || d.slots().All()[0].Chart.Name != "Anna" || !d.slots().SlotSelected(0) {
		t.Fatalf("%d charts open: %+v", n, d.slots().All())
	}
	if got, want := d.m.Reports(), []string{"one chart is set aside, its file could not be copied", "  “Broken”, broken.as"}; !reflect.DeepEqual(got, want) {
		t.Errorf("reports = %q, want %q", got, want)
	}
	if h := d.m.opt.Session; len(h.Session().Copies) != 1 {
		t.Errorf("copies = %+v, want Anna's alone", h.Session().Copies)
	}
}

// handRestore is the restore of a session built by hand, as the store would
// never hand one over: onto Now alone, at Berlin.
func handRestore(t *testing.T, sess store.Session) (Model, *store.Slots, []store.SessionChart) {
	t.Helper()
	m := New(Options{})
	m.lens.Registry = aspect.Registry(restoreRegistry())
	slots, err := store.NewSlots(restoreNow, berlin)
	if err != nil {
		t.Fatal(err)
	}
	m, owed, marks := m.restoreSession(slots, sess)
	s := sitting.Apply(sitting.New(), sitting.ChartsSetUp{Slots: slots})
	for _, a := range marks {
		s = sitting.Apply(s, a)
	}
	return m.tellIfDone(), s.Slots(), owed
}

// handChart is a chart file's record, as a session names it.
func handChart(name string) store.SessionChart {
	return store.SessionChart{ID: strings.ToLower(name), Name: name, When: restoreNow.AddDate(-30, 0, 0),
		Place:  location.PlaceInfo{Name: "Munich, Germany", Lat: 48.13, Lon: 11.57},
		Source: store.ChartSource{Kind: store.ChartKindFile, File: strings.ToLower(name) + ".as"}}
}

// A chart that cannot stand on its own is dropped alone, with one line, and
// its marks go with it; the others come back in order. A session with no
// chart says nothing.
func TestAChartThatCannotStandIsDroppedAlone(t *testing.T) {
	anna, bob := handChart("Anna"), handChart("Bob")
	_, sl, owed := handRestore(t, store.Session{})
	if sl.AnchoredCount() != 0 || len(owed) != 0 {
		t.Errorf("an empty session restored %d charts", sl.AnchoredCount())
	}
	for name, breakIt := range map[string]func(*store.SessionSlot){
		"unusable":            func(s *store.SessionSlot) { s.Usable = false },
		"no zone, not a file": func(s *store.SessionSlot) { s.Chart.Source = store.ChartSource{} },
	} {
		t.Run(name, func(t *testing.T) {
			bad := store.SessionSlot{Chart: anna, Usable: true, Selected: true, Bodies: []string{"Sun"}}
			breakIt(&bad)
			m, sl, owed := handRestore(t, store.Session{Slots: []store.SessionSlot{bad, {Chart: bob, Usable: true, Bodies: []string{"Moon"}}}})
			if sl.AnchoredCount() != 1 || sl.All()[0].Chart.Name != "Bob" || len(owed) != 1 || owed[0].Name != "Bob" {
				t.Fatalf("restored %d charts: %+v (owed %+v)", sl.AnchoredCount(), sl.All(), owed)
			}
			if sl.SlotSelected(0) || !reflect.DeepEqual(marked(sl, 0), []aspect.Object{objMoon()}) {
				t.Errorf("the dropped chart's marks went to the next: %v %v", sl.SlotSelected(0), marked(sl, 0))
			}
			if !reflect.DeepEqual(m.Reports(), []string{"one chart was not restored", "  “Anna”" + map[bool]string{true: ", anna.as"}[bad.Chart.Source.File != ""]}) {
				t.Errorf("reports = %q", m.Reports())
			}
		})
	}
}

// The selections come back exactly as written, every other cleared; a
// seventh is not kept, with one line; a name twice is one mark; a 0.1.2 wire
// name resolves; Now with no chart beside it comes back unselected.
func TestTheSelectionsComeBackAsWritten(t *testing.T) {
	var slots []store.SessionSlot
	for i := range 8 {
		slots = append(slots, store.SessionSlot{Chart: handChart("Chart" + string(rune('A'+i))), Usable: true, Selected: i != 1, Bodies: []string{"north_node", "Sun", "Sun"}})
	}
	m, sl, _ := handRestore(t, store.Session{Slots: slots})
	var got []bool
	for i := range 9 {
		got = append(got, sl.SlotSelected(i))
	}
	if want := []bool{true, false, true, true, true, true, true, false, false}; !reflect.DeepEqual(got, want) {
		t.Errorf("selected = %v, want %v", got, want)
	}
	if !reflect.DeepEqual(m.Reports(), []string{"1 of the selections were not kept, six charts at most can be selected"}) {
		t.Errorf("reports = %q", m.Reports())
	}
	if got := marked(sl, 0); !reflect.DeepEqual(got, []aspect.Object{objSun(), objNode()}) {
		t.Errorf("marks = %v, want Sun once and the wire name north_node", got)
	}
	_, sl, _ = handRestore(t, store.Session{FloatingSelected: true, FloatingBodies: []string{"Mars"}})
	if sl.SlotSelected(0) || !reflect.DeepEqual(marked(sl, 0), []aspect.Object{objMars()}) {
		t.Errorf("Now alone: selected %v, marks %v", sl.SlotSelected(0), marked(sl, 0))
	}
}

// ---- the read of a restored copy -------------------------------------------

// A copy changed while Sextile was closed shows what it holds, in its place,
// its selection and marks kept, and the Log says so once.
func TestACopyChangedWhileClosedIsShownNew(t *testing.T) {
	dir, s := twoCharts(t)
	other := strings.Replace(strings.Replace(annaPool, `"Anna"`, `"Anna Back"`, 1), "Munich, Germany", "Berlin, Germany", 1)
	other = strings.Replace(other, "1E 11:34E 48:08N", "1E 13:24E 52:31N", 1)
	if err := os.WriteFile(filepath.Join(dir, s.Slots[0].Chart.Source.File), []byte(other), 0o600); err != nil {
		t.Fatal(err)
	}
	d := startRestored(t)
	sl := d.slots()
	got := sl.All()[0]
	if got.Chart.Name != "Anna Back" || got.Chart.Place.Name != "Berlin, Germany" || got.Location.Name != "Berlin, Germany" {
		t.Errorf("the chart shows %q at %q, not what its copy holds", got.Chart.Name, got.Chart.Place.Name)
	}
	if !sl.SlotSelected(0) || !reflect.DeepEqual(marked(sl, 0), []aspect.Object{objSun(), objMoon()}) || !reflect.DeepEqual(sl.KeptMarks(0), []string{"Zorblax"}) {
		t.Errorf("the chart lost its selection or marks: %v %v %v", sl.SlotSelected(0), marked(sl, 0), sl.KeptMarks(0))
	}
	if n := said(d.m, "one chart changed in its file, the new version is shown"); n != 1 || said(d.m, "  “Anna Back”, anna.as") != 1 {
		t.Errorf("said %d times (reports %q)", n, d.m.Reports())
	}
	if said(d.m, "Bob") != 0 {
		t.Errorf("the chart that did not change was named: %q", d.m.Reports())
	}
	if got.Chart.Record == "" || got.Chart.Label.Name != "Anna Back" {
		t.Errorf("the read's record and label did not come with it: %+v", got.Chart)
	}
}

// A copy that did not change says nothing and brings what a restore lacks:
// the record, the report's name and place.
func TestACopyThatDidNotChangeSaysNothing(t *testing.T) {
	twoCharts(t)
	d := startRestored(t)
	for _, r := range d.m.Reports() {
		if strings.Contains(r, "Anna") || strings.Contains(r, "Bob") {
			t.Errorf("an unchanged chart was named: %q", r)
		}
	}
	for i, c := range d.slots().All()[:2] {
		if c.Chart.Record == "" || c.Chart.Label.Name == "" {
			t.Errorf("chart %d carries no record or label after its read: %+v", i, c.Chart)
		}
	}
}

// recheckedOf is the landing of a read of chart i's copy as the session
// remembers it.
func recheckedOf(_ *driver, r rechecked) recheckedMsg {
	m := recheckedMsg{}
	m.l.Current, m.l.Value = true, r
	return m
}

// A read that cannot conclude keeps the chart as restored, and says why in
// one line naming the chart or its file and nothing else of it.
func TestAReadThatCannotConcludeKeepsTheChart(t *testing.T) {
	for name, c := range map[string]struct {
		r    func(rec store.SessionChart, sit uint64) rechecked
		line string
	}{
		"the copy is gone": {func(rec store.SessionChart, sit uint64) rechecked { return rechecked{rec: rec, sit: sit} }, "anna.as is not in the charts folder"},
		"the read failed": {func(rec store.SessionChart, sit uint64) rechecked {
			return rechecked{rec: rec, sit: sit, found: true, err: errors.New("x")}
		}, "the file of Anna could not be read"},
		"no place": {func(rec store.SessionChart, sit uint64) rechecked {
			row := store.NamedChart{ID: rec.ID, Name: rec.Name, Source: rec.Source}
			return rechecked{rec: rec, sit: sit, found: true, row: row, read: questionRead(rec)}
		}, "one chart was not opened, it has no place"},
	} {
		t.Run(name, func(t *testing.T) {
			_, s := twoCharts(t)
			d := startRestored(t)
			rec := s.Slots[0].Chart
			d.reportsReset()
			d.send(recheckedOf(d, c.r(rec, d.m.sit.ID())))
			if got := d.slots().All()[0]; !got.Time.Equal(rec.When) || got.Location != rec.Place {
				t.Errorf("the chart moved to %v at %+v", got.Time, got.Location)
			}
			if !reflect.DeepEqual(d.m.Reports(), []string{c.line}) {
				t.Errorf("reports = %q, want exactly %q", d.m.Reports(), c.line)
			}
		})
	}
}

func questionRead(rec store.SessionChart) (p question.PickedChart) {
	p.When, p.Record = rec.When.Add(27*60e9), "@AI780\n"
	return p
}

func (d *driver) reportsReset() { d.m.log = logBuffer{} }

// A read is dropped whole when the chart changed since it was asked (a pick of
// the same file, the operator's choice), or the charts were set up anew.
func TestAReadOfAChangedChartIsDropped(t *testing.T) {
	_, s := twoCharts(t)
	d := startRestored(t)
	rec := s.Slots[0].Chart
	edited := rec
	edited.When = rec.When.Add(90 * 60e9)
	picked := rec
	picked.When = rec.When.Add(30 * 60e9)
	d.m, _ = d.m.apply(actOf(func(t *door.Act) {
		t.Sitting(sitting.ChartReplaced{Was: rec, Chart: picked, Sitting: d.m.sit.ID()})
	}))
	d.reportsReset()
	row := store.NamedChart{ID: rec.ID, Name: rec.Name, Place: rec.Place, Source: rec.Source}
	read := question.PickedChart{When: edited.When, Record: "@AI780\n", Place: rec.Place}
	d.send(recheckedOf(d, rechecked{rec: rec, sit: d.m.sit.ID(), found: true, row: row, read: read}))
	if got := d.slots().All()[0].Time; !got.Equal(picked.When) || len(d.m.Reports()) != 0 {
		t.Errorf("a read of a chart changed since moved it to %v (reports %q)", got, d.m.Reports())
	}
	// Another consultation: the same read, asked under the first, changes nothing.
	d.m, _ = d.m.apply(actOf(func(t *door.Act) {
		t.Sitting(sitting.ChartReplaced{Was: picked, Chart: rec, Sitting: d.m.sit.ID()})
	}))
	d.send(recheckedOf(d, rechecked{rec: rec, sit: d.m.sit.ID() + 99, found: true, row: row, read: read}))
	if got := d.slots().All()[0].Time; !got.Equal(rec.When) {
		t.Errorf("a read of another consultation moved the chart to %v", got)
	}
}

// Every line a read says cuts an absurd name to the name's room, marked; the
// Log carries a long line on below its row.
func TestTheReadsLinesCutAnAbsurdName(t *testing.T) {
	long := strings.Repeat("Annabelle-Marie ", 8)
	for _, line := range []string{
		"the file of " + logIdent(long, Config{}) + " could not be read",
		logIdent(long+".as", Config{}) + " is not in the charts folder",
		changedInItsFile(long, Config{}),
	} {
		cut := logIdent(long, Config{})
		if strings.Contains(line, long) || !strings.Contains(line, cut) {
			t.Errorf("%q does not name the chart cut to %d cells", line, logIdentWidth)
		}
	}
	if cut := logIdent(long, Config{}); len([]rune(cut)) != logIdentWidth || !strings.HasSuffix(cut, "…") {
		t.Errorf("the name was cut to %q, not %d cells ending in its mark", cut, logIdentWidth)
	}
}
