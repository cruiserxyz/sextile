package screen

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/screen/features/choosers"
	settingspopup "github.com/cruiserxyz/sextile/internal/screen/features/settings"
	"github.com/cruiserxyz/sextile/internal/settings"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
)

// The five default rows of the settings popup (decisions 0086, 0097), typed
// as a user types them over a real settings folder and a real session.

// defaultsDriver is a started screen holding the settings file of the test.
type defaultsDriver struct {
	*driver
	session string // the session's folder
	h       *store.SessionHandle
}

// defaultsScreen is a screen started over a settings file of text, with the
// popup's writers wrapped by cfg when given.
func defaultsScreen(t *testing.T, text string, cfg ...settingspopup.Config) *defaultsDriver {
	t.Helper()
	s := settingsFile(t, text)
	return startDefaults(t, s, cfg...)
}

// restart is a second screen on the same folders, the first one's session
// closed with no quit write, as after a crash.
func (d *defaultsDriver) restart() *defaultsDriver {
	d.t.Helper()
	d.h.Close()
	s, _, err := settings.Read()
	if err != nil {
		d.t.Fatal(err)
	}
	return startDefaults(d.t, s)
}

func startDefaults(t *testing.T, s settings.Settings, cfg ...settingspopup.Config) *defaultsDriver {
	t.Helper()
	return startDefaultsAt(t, s, true, cfg...)
}

// startDefaultsAt is startDefaults with or without a city: without one the
// sitting has no charts.
func startDefaultsAt(t *testing.T, s settings.Settings, city bool, cfg ...settingspopup.Config) *defaultsDriver {
	t.Helper()
	dir := filepath.Join(store.SessionsDir(), store.ScratchIdentity)
	h := open(t)
	o := offline(Options{Session: h, Settings: s, Now: func() time.Time { return restoreNow }})
	if len(cfg) > 0 {
		c := cfg[0]
		if c.Write == nil {
			c.Write = func(sit sitting.Sitting) error { return writeSitting(h, sit) }
		}
		if c.CommandsKeys == nil {
			c.CommandsKeys = commandsKeys(keys.DefaultKeys())
		}
		o.Unlisted = append(o.Unlisted, settingspopup.Feature(c))
	}
	m := New(o)
	m.width, m.height = 132, 40
	d := &driver{t: t, m: m}
	_, aspects := registries()
	prefs := prefsMsg{settings: s}
	if city {
		prefs.candidate = &berlinCity
	}
	for _, msg := range []tea.Msg{probedMsg{}, ephemerisMsg{}, prefs,
		atlasMsg{index: testAtlas}, objectsMsg{rows: restoreRegistry()}, aspectsMsg{rows: aspects}} {
		d.send(msg)
	}
	return &defaultsDriver{driver: d.settle(), session: dir, h: h}
}

// testAtlas is the places a city is chosen from in these tests: Berlin as
// berlinCity has it, and two places called Lisbon.
var testAtlas = location.NewIndex([]location.PlaceInfo{
	{Name: "Berlin", Country: "DE", Lat: 52.52, Lon: 13.405, TZ: "Europe/Berlin"},
	{Name: "Lisbon", Country: "PT", Lat: 38.7167, Lon: -9.1333, TZ: "Europe/Lisbon"},
	{Name: "Lisbon", Country: "us", Lat: 41.7, Lon: -91.5, TZ: "America/Chicago"},
})

// settingsRowOrder is the settings popup's rows, top to bottom (decisions
// 0083, 0086).
var settingsRowOrder = []string{"Houses shown as", "Clock", "Dates", "Houses", "Zodiac", "Nodes and Lilith", "Aspects", "Bodies", "Default city", "Commands key", "Focus colour", "Cursor row colour"}

// toRow opens the settings popup and moves its cursor down to the row words.
func (d *defaultsDriver) toRow(words string) *defaultsDriver {
	d.t.Helper()
	d.press(typed(","), typed("c"), typed("s"))
	if topKind(d.m) != string(settingspopup.Kind) {
		d.t.Fatalf("`,cs` opened %q", topKind(d.m))
	}
	i := slices.Index(settingsRowOrder, words)
	if i < 0 {
		d.t.Fatalf("no settings row %q", words)
	}
	for range i {
		d.press(keyMsg("down"))
	}
	return d
}

// openChartFile puts anna.as in the sitting, read, stating no houses, zodiac
// or Nodes: a chart that inherits every frame default.
func (d *defaultsDriver) openChartFile(name string) {
	d.t.Helper()
	born := time.Date(1980, 5, 1, 12, 0, 0, 0, time.UTC)
	c := store.SessionChart{ID: name, Name: name, When: born, Place: location.PlaceInfo{Name: "Berlin", Country: "DE", Lat: 52.52, Lon: 13.4, TZ: "Europe/Berlin"},
		Source: store.ChartSource{Kind: store.ChartKindFile, File: name + ".as"}}
	d.m.sit = sitting.Apply(d.m.sit, sitting.ChartOpened{Chart: c, Sitting: d.m.sit.ID()})
	d.m.sit = sitting.Apply(d.m.sit, sitting.FileRead{File: name + ".as", Read: question.PickedChart{When: born}, Sitting: d.m.sit.ID()})
}

func (d *defaultsDriver) chart(name string) *store.Slot {
	d.t.Helper()
	for _, s := range d.m.sit.Slots().All() {
		if !s.Floating && s.Chart.Name == name {
			return s
		}
	}
	d.t.Fatalf("no chart %q", name)
	return nil
}

func fileText(t *testing.T) string {
	t.Helper()
	return readFile(t, settings.Path())
}

// settingsBox is the settings popup's box as it is drawn now, by lines.
func settingsBox(m Model) []string {
	for _, p := range m.stack() {
		if p.p.Kind() == settingspopup.Kind {
			return strings.Split(ansi.Strip(m.live(p.p).Box(m.facts(), m.width, m.height)), "\n")
		}
	}
	return nil
}

func topKind(m Model) string {
	if top, ok := m.topPopup(); ok {
		return string(top.p.Kind())
	}
	return ""
}

// typeAndEnter types a finder's filter and takes the first row.
func (d *defaultsDriver) typeAndEnter(filter string) {
	for _, r := range filter {
		d.press(typed(string(r)))
	}
	d.press(keyMsg("enter"))
}

// Enter on Houses opens "Default houses" over Settings; Koch chosen there is
// one value's bytes in the file (its comment, its indent and the file's mode
// kept, preferences.yaml untouched), the default in force for Now and a chart
// opened later, while the chart open before keeps the system it showed, in
// the session on disk too. Settings is as it was but for that row.
func TestADefaultHousesChangeWritesOneValueAndHoldsTheOpenChart(t *testing.T) {
	const before = "version = 1\n\n[chart]\n  houses = \"Placidus\"  # mine\nzodiac = \"tropical\"\n"
	d := defaultsScreen(t, before)
	if err := os.Chmod(settings.Path(), 0o640); err != nil {
		t.Fatal(err)
	}
	prefs := filepath.Join(settings.Dir(), "preferences.yaml")
	if err := os.WriteFile(prefs, []byte("version: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d.openChartFile("anna")
	d.toRow("Houses")
	boxBefore := settingsBox(d.m)
	d.press(keyMsg("enter"))
	if got := topKind(d.m); got != string(choosers.KindDefaultHouses) {
		t.Fatalf("Enter on Houses opened %q", got)
	}
	if !strings.Contains(popupText(d.m), "Default houses") || !strings.Contains(popupText(d.m), "Settings") {
		t.Fatalf("the default chooser is not drawn over Settings:\n%s", popupText(d.m))
	}
	d.typeAndEnter("koch")
	if want := strings.Replace(before, `"Placidus"`, `"Koch"`, 1); fileText(t) != want {
		t.Fatalf("the file is\n%q\nwant\n%q", fileText(t), want)
	}
	if fi, err := os.Stat(settings.Path()); err != nil || fi.Mode().Perm() != 0o640 {
		t.Errorf("the file's mode is %v (%v), want 0640", fi.Mode().Perm(), err)
	}
	if b, _ := os.ReadFile(prefs); string(b) != "version: 1\n" {
		t.Errorf("preferences.yaml changed: %q", b)
	}
	if h, _ := d.m.held.Houses(); h != recipe.Koch || d.m.sit.Lens().Houses != recipe.Koch {
		t.Errorf("held %v, the sitting's default %v, want Koch", h, d.m.sit.Lens().Houses)
	}
	if got := d.m.sit.OwnLens(d.chart("anna")).Houses; got != recipe.Placidus {
		t.Errorf("anna, open before, shows %v, want the Placidus she showed", got)
	}
	disk, _ := onDisk(t, d.session)
	held := false
	for _, r := range disk.Frames {
		if r.File == "anna.as" && r.HasHouses && r.Houses == recipe.Placidus {
			held = true
		}
		if r.Floating {
			t.Errorf("Now was held: %+v", r)
		}
	}
	if !held {
		t.Errorf("the session on disk holds no Placidus for anna: %+v", disk.Frames)
	}
	if topKind(d.m) != string(settingspopup.Kind) || len(d.m.popups) != 1 {
		t.Fatalf("after the choice the stack is %q (%d)", topKind(d.m), len(d.m.popups))
	}
	after := settingsBox(d.m)
	differ := 0
	for i := range min(len(after), len(boxBefore)) {
		if after[i] != boxBefore[i] {
			differ++
			if !strings.Contains(after[i], "Koch") {
				t.Errorf("Settings changed beyond the row: %q", after[i])
			}
		}
	}
	if differ == 0 || len(after) != len(boxBefore) {
		t.Errorf("Settings: %d lines differ, %d lines against %d", differ, len(after), len(boxBefore))
	}
	d.openChartFile("ben")
	if got := d.m.sit.OwnLens(d.chart("ben")).Houses; got != recipe.Koch {
		t.Errorf("a chart opened after the change shows %v, want Koch", got)
	}
}

// A key the file does not set is one line added in its table.
func TestADefaultTheFileLacksIsOneLineAdded(t *testing.T) {
	d := defaultsScreen(t, "version = 1\n\n[chart]\nzodiac = \"tropical\"\n")
	d.toRow("Houses")
	d.press(keyMsg("enter"))
	d.typeAndEnter("koch")
	if got, want := fileText(t), "version = 1\n\n[chart]\nzodiac = \"tropical\"\nhouses = \"Koch\"\n"; got != want {
		t.Fatalf("the file is %q, want %q", got, want)
	}
}

// Nodes and Lilith are one write of two keys: a file whose Lilith the writer
// does not change keeps both, though the Nodes alone could be written, and
// the foot says why; nothing changes on screen.
func TestTheNodesPairLandsWholeOrNotAtAll(t *testing.T) {
	const before = "version = 1\n\n[chart]\nnodes = \"true\"\nlilith = \"\"\"\nnatural\"\"\"\n"
	d := defaultsScreen(t, before)
	if n, _ := d.m.held.Nodes(); n != recipe.NodesTrueNatural {
		t.Fatalf("fixture: the file reads as %v, not True Node, natural Lilith", n)
	}
	if err := settings.Set("chart.nodes", "mean"); err != nil {
		t.Fatalf("fixture: the Nodes alone cannot be written (%v), so the pair proves nothing", err)
	}
	if err := os.WriteFile(settings.Path(), []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	was := d.m.sit.Lens().Objects.Nodes
	d.toRow("Nodes and Lilith")
	d.press(keyMsg("enter"))
	d.typeAndEnter("mean")
	if fileText(t) != before {
		t.Fatalf("a refused pair changed the file: %q", fileText(t))
	}
	if !strings.Contains(popupWords(d.m, "Settings"), "Not saved: your file writes this setting in a form Sextile does not change") {
		t.Errorf("no foot:\n%s", popupText(d.m))
	}
	if d.m.sit.Lens().Objects.Nodes != was {
		t.Errorf("the sitting's Nodes changed to %v", d.m.sit.Lens().Objects.Nodes)
	}
}

// A file write refused, or one whose error comes before the rename, shows the
// foot and changes neither the file, the held row nor any chart; the hold of
// the open chart stands. Esc in the finder changes nothing.
func TestARefusedFileWriteLeavesTheDefault(t *testing.T) {
	const before = "version = 1\n\n[chart]\nhouses = \"Placidus\"\n"
	d := defaultsScreen(t, before, settingspopup.Config{SetAll: func([][2]string) error { return settings.ErrBusy }})
	d.openChartFile("anna")
	d.toRow("Houses")
	d.press(keyMsg("enter"))
	d.press(keyMsg("down"), keyMsg("esc"))
	if fileText(t) != before || topKind(d.m) != string(settingspopup.Kind) {
		t.Fatalf("Esc in the finder: file %q, top %q", fileText(t), topKind(d.m))
	}
	d.press(keyMsg("enter"))
	d.typeAndEnter("koch")
	if fileText(t) != before {
		t.Fatalf("the file changed: %q", fileText(t))
	}
	if !strings.Contains(popupWords(d.m, "Settings"), "Not saved: another Sextile window is writing your settings") {
		t.Errorf("no foot:\n%s", popupText(d.m))
	}
	if h, _ := d.m.held.Houses(); h != recipe.Placidus || d.m.sit.Lens().Houses != recipe.Placidus {
		t.Errorf("the default moved: held %v, sitting %v", h, d.m.sit.Lens().Houses)
	}
	if got := d.m.sit.OwnLens(d.chart("anna")).Houses; got != recipe.Placidus {
		t.Errorf("anna shows %v", got)
	}
	// the hold made before the write stands, in the sitting and on disk
	if len(d.m.sit.Held(sitting.FramesHeld{Houses: true})) != 0 {
		t.Error("the sitting does not hold anna's houses after the refused write")
	}
	if !annaHeld(t, d.session) {
		t.Error("the session on disk does not hold anna's houses after the refused write")
	}
}

// annaHeld says the session on disk holds Placidus for anna.as.
func annaHeld(t *testing.T, dir string) bool {
	t.Helper()
	disk, _ := onDisk(t, dir)
	for _, r := range disk.Frames {
		if r.File == "anna.as" && r.HasHouses && r.Houses == recipe.Placidus {
			return true
		}
	}
	return false
}

// A write whose error comes after it published (the folder's sync) leaves the
// change in force with no foot: the file read again holds it.
func TestAWriteErrorAfterPublishingIsInForce(t *testing.T) {
	d := defaultsScreen(t, "version = 1\n", settingspopup.Config{SetAll: func(p [][2]string) error {
		if err := settings.SetAll(p); err != nil {
			return err
		}
		return errors.New("sync settings folder: input/output error")
	}})
	d.toRow("Houses")
	d.press(keyMsg("enter"))
	d.typeAndEnter("koch")
	if strings.Contains(popupText(d.m), "Not saved") {
		t.Errorf("a foot over a file that was saved:\n%s", popupText(d.m))
	}
	if h, _ := d.m.held.Houses(); h != recipe.Koch || d.m.sit.Lens().Houses != recipe.Koch {
		t.Errorf("held %v, sitting %v, want Koch", h, d.m.sit.Lens().Houses)
	}
}

// A session write that fails stops the change before the file: the foot, the
// file's bytes, the held row and every chart as before. Its error before the
// session is written and after it is the same to the screen.
func TestAFailedSessionWriteStopsBeforeTheFile(t *testing.T) {
	t.Run("before", func(t *testing.T) {
		failedSessionWrite(t, func(*store.SessionHandle, sitting.Sitting) error {
			return errors.New("write session: no space left on device")
		})
	})
	t.Run("after", func(t *testing.T) {
		failedSessionWrite(t, func(h *store.SessionHandle, sit sitting.Sitting) error {
			if err := writeSitting(h, sit); err != nil {
				return err
			}
			return errors.New("write session: no space left on device")
		})
	})
}

func failedSessionWrite(t *testing.T, write func(*store.SessionHandle, sitting.Sitting) error) {
	const before = "version = 1\n\n[chart]\nhouses = \"Placidus\"\n"
	var d *defaultsDriver
	d = defaultsScreen(t, before, settingspopup.Config{Write: func(sit sitting.Sitting) error { return write(d.h, sit) }})
	d.openChartFile("anna")
	d.toRow("Houses")
	d.press(keyMsg("enter"))
	d.typeAndEnter("koch")
	if fileText(t) != before {
		t.Fatalf("the file was written after a failed session write: %q", fileText(t))
	}
	if !strings.Contains(popupWords(d.m, "Settings"), "Not saved: write session: no space left on device") {
		t.Errorf("no foot:\n%s", popupText(d.m))
	}
	if d.m.sit.Lens().Houses != recipe.Placidus || d.m.sit.OwnLens(d.chart("anna")).Houses != recipe.Placidus {
		t.Errorf("a chart changed: sitting %v", d.m.sit.Lens().Houses)
	}
	if len(d.m.sit.Held(sitting.FramesHeld{Houses: true})) == 0 {
		t.Error("the sitting took the hold although the session write failed")
	}
}

// writeCounts are the popup's writers, each counting and calling the real one.
type writeCounts struct{ setAll, unset, session int }

func (w *writeCounts) config(h func() *store.SessionHandle) settingspopup.Config {
	return settingspopup.Config{
		SetAll: func(p [][2]string) error { w.setAll++; return settings.SetAll(p) },
		Unset:  func(k string) error { w.unset++; return settings.Unset(k) },
		Write:  func(sit sitting.Sitting) error { w.session++; return writeSitting(h(), sit) },
	}
}

// A tick list writes once, at its close, and nothing at each tick; closed as
// it opened, by Enter or Esc or after a tick and its untick, it writes
// nothing (the file sets no list: Astrolog's own stay the default).
func TestATickListWritesOnceAtItsClose(t *testing.T) {
	for _, row := range []struct {
		words string
		kind  string
		key   string
	}{{"Aspects", string(choosers.KindDefaultAspects), "aspects = ["}, {"Bodies", string(choosers.KindDefaultBodies), "bodies = ["}} {
		t.Run(row.words, func(t *testing.T) {
			var w writeCounts
			var d *defaultsDriver
			d = defaultsScreen(t, "version = 1\n", w.config(func() *store.SessionHandle { return d.h }))
			open := func() {
				if topKind(d.m) == string(settingspopup.Kind) {
					d.press(keyMsg("esc"))
				}
				d.toRow(row.words)
				d.press(keyMsg("enter"))
				if got := topKind(d.m); got != row.kind {
					t.Fatalf("Enter on %s opened %q", row.words, got)
				}
			}
			untouched := func(how string) {
				if w != (writeCounts{}) || fileText(t) != "version = 1\n" {
					t.Fatalf("%s wrote: %+v, %q", how, w, fileText(t))
				}
			}
			open()
			d.press(keyMsg("enter"))
			untouched("an untouched Enter")
			open()
			d.press(keyMsg("esc"))
			untouched("an untouched Esc")
			open()
			// on the last row, one entry, never a family's row
			for range 60 {
				d.press(keyMsg("down"))
			}
			d.press(typed(" "), typed(" "), keyMsg("enter"))
			untouched("a tick and its untick")
			open()
			lens := d.m.sit.Lens()
			for range 3 {
				d.press(keyMsg("down"), typed(" "))
				if w != (writeCounts{}) || fileText(t) != "version = 1\n" || !sameLens(d.m.sit.Lens(), lens) {
					t.Fatalf("a tick wrote (%+v) or moved the lens: %q", w, fileText(t))
				}
			}
			ticked := tickedNow(t, d.m)
			d.press(keyMsg("enter"))
			if w.setAll != 1 || w.unset != 0 || w.session != 0 || !strings.Contains(fileText(t), row.key) {
				t.Fatalf("the close wrote %+v: %q", w, fileText(t))
			}
			// what was ticked is what the file says and the default the
			// sitting holds
			read, _, err := settings.Read()
			if err != nil {
				t.Fatal(err)
			}
			lens = d.m.sit.Lens()
			var inFile []string
			var want []string
			var def []int
			if row.words == "Aspects" {
				inFile, _ = read.Aspects()
				want, _ = sitting.AspectNames(lens.AspectRegistry, ticked)
				def = d.m.sit.DefaultAspects().Selected()
			} else {
				inFile, _ = read.Bodies()
				want, _ = sitting.ObjectNames(lens.Registry, ticked)
				def = d.m.sit.DefaultBodies().Selected()
			}
			if !slices.Equal(inFile, want) || !sameMembersInts(def, ticked) {
				t.Errorf("ticked %v: the file says %q, want %q; the default is %v", ticked, inFile, want, def)
			}
		})
	}
}

// Restore, then a tick: the list ticked is written, not the key taken out.
func TestATickAfterRestoreWritesTheList(t *testing.T) {
	var w writeCounts
	var d *defaultsDriver
	d = defaultsScreen(t, "version = 1\n\n[chart]\nbodies = [\"Sun\", \"Moon\"]\n", w.config(func() *store.SessionHandle { return d.h }))
	d.toRow("Bodies")
	d.press(keyMsg("enter"))
	for range 30 {
		d.press(keyMsg("up"))
	}
	d.press(keyMsg("enter"), keyMsg("down"), typed(" "), keyMsg("esc"))
	if w.unset != 0 || w.setAll != 1 || !strings.Contains(fileText(t), "bodies = [") {
		t.Fatalf("Restore then a tick wrote %+v: %q", w, fileText(t))
	}
}

func sameLens(a, b question.Lens) bool {
	return sameAspectsPolicy(a.Aspects, b.Aspects) && slices.Equal(a.Objects.Selected(), b.Objects.Selected())
}

func sameAspectsPolicy(a, b recipe.AspectPolicy) bool {
	return a.Explicit == b.Explicit && slices.Equal(a.Selected(), b.Selected())
}

// Restore in the default bodies takes the key out of the file, every other
// byte kept: also when the file lists exactly the built-in set, which Restore
// ticks without a change of ticks. With no key in the file it writes nothing.
func TestRestoreInTheDefaultBodiesRemovesTheKey(t *testing.T) {
	builtIn := func(d *defaultsDriver) string {
		l := d.m.sit.Lens()
		l.Objects = question.Hellenistic.Objects
		nums, err := l.VisibleObjectNumbers()
		if err != nil {
			t.Fatal(err)
		}
		names, _ := sitting.ObjectNames(l.Registry, nums)
		quoted := make([]string, len(names))
		for i, n := range names {
			quoted[i] = `"` + n + `"`
		}
		return strings.Join(quoted, ", ")
	}
	restore := func(d *defaultsDriver) {
		d.toRow("Bodies")
		d.press(keyMsg("enter"))
		if got := topKind(d.m); got != string(choosers.KindDefaultBodies) {
			t.Fatalf("Enter on Bodies opened %q", got)
		}
		for range 30 {
			d.press(keyMsg("up"))
		}
		d.press(keyMsg("enter"), keyMsg("esc"))
	}
	t.Run("Sun and Moon", func(t *testing.T) {
		d := defaultsScreen(t, "version = 1\n\n[chart]\nbodies = [\"Sun\", \"Moon\"]  # mine\nhouses = \"Koch\"\n")
		restore(d)
		if got, want := fileText(t), "version = 1\n\n[chart]\n# mine\nhouses = \"Koch\"\n"; got != want {
			t.Fatalf("the file is %q, want %q", got, want)
		}
		if d.m.held.Set("chart.bodies") || d.m.sit.DefaultBodiesSet() {
			t.Error("the bodies default is still set on screen")
		}
	})
	t.Run("the built-in set listed", func(t *testing.T) {
		probe := defaultsScreen(t, "version = 1\n")
		text := "version = 1\n\n[chart]\nbodies = [" + builtIn(probe) + "]\n"
		d := defaultsScreen(t, text)
		restore(d)
		if got, want := fileText(t), "version = 1\n\n[chart]\n"; got != want {
			t.Fatalf("the file is %q, want %q: Restore changed no tick and must still take the key out", got, want)
		}
	})
	t.Run("no key", func(t *testing.T) {
		const text = "version = 1\n\n[chart]\nhouses = \"Koch\"\n"
		d := defaultsScreen(t, text)
		before, err := os.Stat(settings.Path())
		if err != nil {
			t.Fatal(err)
		}
		restore(d)
		after, err := os.Stat(settings.Path())
		if err != nil || fileText(t) != text || !os.SameFile(before, after) {
			t.Fatalf("a Restore with no key wrote the file: %q", fileText(t))
		}
	})
}

// A default chosen holds after a restart: Now is cast with it, by what the
// file says alone (the session holds no record for Now).
func TestADefaultHoldsAfterARestart(t *testing.T) {
	d := defaultsScreen(t, "version = 1\n")
	d.toRow("Houses")
	d.press(keyMsg("enter"))
	d.typeAndEnter("koch")
	again := d.restart()
	if got := again.m.sit.Lens().Houses; got != recipe.Koch {
		t.Fatalf("after a restart the default is %v, want Koch", got)
	}
	disk, _ := onDisk(t, again.session)
	for _, r := range disk.Frames {
		if r.Floating {
			t.Errorf("the session carries Now's houses, so the restart proves nothing of the file: %+v", r)
		}
	}
}

// A write that returned nil is in force by what it wrote: the file is not
// read again, so a read that would fail changes nothing on screen.
func TestASavedDefaultIsInForceWithoutAReadBack(t *testing.T) {
	reads := 0
	d := defaultsScreen(t, "version = 1\n", settingspopup.Config{Read: func() (settings.Settings, bool, error) {
		reads++
		return settings.Settings{}, false, errors.New("read settings: permission denied")
	}})
	d.toRow("Houses")
	d.press(keyMsg("enter"))
	d.typeAndEnter("koch")
	if strings.Contains(popupText(d.m), "Not saved") || reads != 0 {
		t.Errorf("%d reads after a saved write; the box:\n%s", reads, popupText(d.m))
	}
	if h, _ := d.m.held.Houses(); h != recipe.Koch || d.m.sit.Lens().Houses != recipe.Koch {
		t.Errorf("held %v, sitting %v, want Koch", h, d.m.sit.Lens().Houses)
	}
}

// tickedNow is the ticks of the tick list on top.
func tickedNow(t *testing.T, m Model) []int {
	t.Helper()
	top, ok := m.topPopup()
	if !ok {
		t.Fatal("no list open")
	}
	switch p := top.p.(type) {
	case interface{ Policy() recipe.AspectPolicy }:
		return p.Policy().Selected()
	case interface{ Policy() recipe.ObjectPolicy }:
		return p.Policy().Selected()
	}
	t.Fatalf("%T is no tick list", top.p)
	return nil
}

func sameMembersInts(a, b []int) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

// With no city the sitting has no charts: a frame default is still compared
// with what the row shows. A file's Koch changed to Placidus is written; with
// no key, the built-in Whole Sign chosen writes nothing and Placidus is
// written.
func TestAFrameDefaultWithNoCityComparesWithTheRow(t *testing.T) {
	choose := func(t *testing.T, text, filter string) string {
		s := settingsFile(t, text)
		d := startDefaultsAt(t, s, false)
		if d.m.sit.HasCharts() {
			t.Fatal("fixture: the sitting has charts")
		}
		// the start opened Settings on Default city, the chooser over it
		d.press(keyMsg("esc"))
		for range slices.Index(settingsRowOrder, "Default city") - slices.Index(settingsRowOrder, "Houses") {
			d.press(keyMsg("up"))
		}
		d.press(keyMsg("enter"))
		d.typeAndEnter(filter)
		return fileText(t)
	}
	if got := choose(t, "version = 1\n\n[chart]\nhouses = \"Koch\"\n", "placidus"); !strings.Contains(got, `houses = "Placidus"`) {
		t.Errorf("Koch to Placidus with no city: %q", got)
	}
	if got := choose(t, "version = 1\n", "whole"); got != "version = 1\n" {
		t.Errorf("the built-in Whole Sign with no key was written: %q", got)
	}
	if got := choose(t, "version = 1\n", "placidus"); !strings.Contains(got, `houses = "Placidus"`) {
		t.Errorf("Placidus with no key and no city: %q", got)
	}
}
