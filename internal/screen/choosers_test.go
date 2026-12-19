package screen

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/screen/ask"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/features/choosers"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/settings"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// The five choosers, driven by their keys, and what they leave on disk: the
// houses, zodiac and Nodes and Lilith choosers write the session at Enter,
// before any quit (old ui/house_frames.go:566-612); the aspects and bodies
// choosers change the chart at each tick and reach the session at its next
// write; the session's `drawn:`, `aspects:` and `view:` lines come back at a
// new start. Every chart is a constructed synthetic input, read by the real
// Astrolog.

// openers are the two ways to each chooser: its comma sequence and its Ctrl key.
var openers = map[string]map[state.PopupKind][]tea.KeyMsg{
	"comma": {
		choosers.KindHouses:  {keyMsg(","), keyMsg("u")},
		choosers.KindZodiac:  {keyMsg(","), keyMsg("z")},
		choosers.KindNodes:   {keyMsg(","), keyMsg("t")},
		choosers.KindAspects: {keyMsg(","), keyMsg("a")},
		choosers.KindBodies:  {keyMsg(","), keyMsg("b")},
	},
	"ctrl": {
		choosers.KindHouses:  {{Type: tea.KeyCtrlU}},
		choosers.KindZodiac:  {{Type: tea.KeyCtrlZ}},
		choosers.KindNodes:   {{Type: tea.KeyCtrlT}},
		choosers.KindAspects: {{Type: tea.KeyCtrlA}},
		choosers.KindBodies:  {{Type: tea.KeyCtrlB}},
	},
}

// choosersScreen is the screen started over a session holding one file chart,
// Equinox, above Now; the cursor is on Now. It returns the session folder.
func choosersScreen(t *testing.T) (*driver, string) {
	t.Helper()
	dir := sessionSandbox(t)
	h := open(t)
	pool(t, "equinox.as", equinoxFile(t))
	s := h.Session()
	s.Slots = append(s.Slots, store.SessionSlot{Chart: copyIn(t, h, "equinox.as"), Usable: true})
	writeSession(t, h, s)
	return startRestored(t), dir
}

// choosersScreenWithSettings is choosersScreen over a home that holds a
// settings file beside the old program's preferences.yaml, which the start
// never reads (decision 0133).
func choosersScreenWithSettings(t *testing.T) (*driver, string) {
	t.Helper()
	dir := sessionSandbox(t)
	if err := os.MkdirAll(filepath.Dir(store.PreferencesPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	writeText(t, store.PreferencesPath(), "version: 1\nlocation:\n  name: Utrecht\n")
	writeText(t, settings.Path(), "version = 1\n\n[place]\nname = \"Utrecht\"\n")
	h := open(t)
	pool(t, "equinox.as", equinoxFile(t))
	s := h.Session()
	s.Slots = append(s.Slots, store.SessionSlot{Chart: copyIn(t, h, "equinox.as"), Usable: true})
	writeSession(t, h, s)
	return startRestored(t), dir
}

// opens presses the keys that open kind and fails unless it is on top.
func (d *driver) opens(via string, kind state.PopupKind) *driver {
	d.t.Helper()
	for _, k := range openers[via][kind] {
		d.send(k).settle()
	}
	if top, ok := d.m.topPopup(); !ok || top.p.Kind() != kind {
		d.t.Fatalf("%s did not open %s (popups %v)", via, kind, d.popupKinds())
	}
	return d
}

func (d *driver) press(ks ...tea.KeyMsg) *driver {
	d.t.Helper()
	for _, k := range ks {
		d.send(k).settle()
	}
	return d
}

var (
	enter = tea.KeyMsg{Type: tea.KeyEnter}
	esc   = tea.KeyMsg{Type: tea.KeyEsc}
	down  = tea.KeyMsg{Type: tea.KeyDown}
	space = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")}
)

// typed is text typed into a search line.
func typed(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

// onDisk is the session's index as the disk holds it now.
func onDisk(t *testing.T, dir string) (store.Session, string) {
	t.Helper()
	text := readFile(t, filepath.Join(dir, "index"))
	s, err := store.ParseIndex([]byte(text))
	if err != nil {
		t.Fatalf("the index on disk does not read: %v\n%s", err, text)
	}
	return s, text
}

func floatingRecord(s store.Session) (store.FrameRecord, bool) {
	i := slices.IndexFunc(s.Frames, func(r store.FrameRecord) bool { return r.Floating })
	if i < 0 {
		return store.FrameRecord{}, false
	}
	return s.Frames[i], true
}

// Houses, zodiac and the Nodes and Lilith: each opens by its comma sequence
// and its Ctrl key, Enter casts Now in the choice under the cursor, closes the
// chooser and writes the session at once (recording 07: `houses: Porphyry`,
// `from: chosen`; 15: `zodiac: sidereal Fagan-Bradley`).
func TestTheFrameChoosersWriteTheSessionAtEnter(t *testing.T) {
	for _, via := range []string{"comma", "ctrl"} {
		t.Run(via+" houses", func(t *testing.T) {
			d, dir := choosersScreen(t)
			d.opens(via, choosers.KindHouses).press(typed("porphyry"), enter)
			if len(d.m.popups) != 0 {
				t.Fatalf("Enter left %v open", d.popupKinds())
			}
			if got := d.m.sit.CursorLens().Houses; got != recipe.Porphyry {
				t.Errorf("Now is cast in %v", got)
			}
			s, text := onDisk(t, dir)
			if r, ok := floatingRecord(s); !ok || r.Houses != recipe.Porphyry || r.From != store.FrameFromChosen {
				t.Errorf("the index read back before any quit has no choice for Now:\n%s", text)
			}
			if !strings.Contains(text, "  - slot: floating\n    houses: Porphyry\n    from: chosen\n") {
				t.Errorf("the record is not the old screen's:\n%s", text)
			}
		})
		t.Run(via+" zodiac", func(t *testing.T) {
			d, dir := choosersScreen(t)
			d.opens(via, choosers.KindZodiac).press(typed("fagan"), enter)
			if got := d.m.sit.CursorLens().Zodiac; got != recipe.FaganBradley {
				t.Errorf("Now is cast in %v", got)
			}
			if _, text := onDisk(t, dir); !strings.Contains(text, "    zodiac: sidereal Fagan-Bradley\n") {
				t.Errorf("the index read back before any quit:\n%s", text)
			}
		})
		t.Run(via+" nodes", func(t *testing.T) {
			d, dir := choosersScreen(t)
			cast := d.m.sit.CursorLens().Objects.Nodes
			d.opens(via, choosers.KindNodes).press(down, enter)
			got := d.m.sit.CursorLens().Objects.Nodes
			if got == cast {
				t.Fatalf("Now is still cast in %v", got)
			}
			s, text := onDisk(t, dir)
			if r, ok := floatingRecord(s); !ok || !r.HasNodes || r.Nodes != got {
				t.Errorf("the index read back before any quit has no form %v for Now:\n%s", got, text)
			}
		})
	}
}

// A chart file's choice is recorded under its file and moment; Esc closes a
// finder and changes and writes nothing.
func TestAFileChartsChoiceIsItsRecordAndEscWritesNothing(t *testing.T) {
	d, dir := choosersScreen(t)
	_, before := onDisk(t, dir)
	d.opens("ctrl", choosers.KindHouses).press(typed("koch"), esc)
	if _, after := onDisk(t, dir); after != before || len(d.m.popups) != 0 {
		t.Fatalf("Esc changed the index or left the finder open:\n%s", after)
	}
	d.press(keyMsg("up"))
	chart := d.m.sit.Slots().All()[0]
	d.opens("comma", choosers.KindHouses).press(typed("koch"), enter)
	s, text := onDisk(t, dir)
	i := slices.IndexFunc(s.Frames, func(r store.FrameRecord) bool { return r.File == filepath.Base(chart.Chart.Source.File) })
	if i < 0 || s.Frames[i].Houses != recipe.Koch || !s.Frames[i].When.Equal(chart.Time) {
		t.Fatalf("no record for the chart's file and moment:\n%s", text)
	}
	if _, ok := floatingRecord(s); ok {
		t.Errorf("Now got a record from a choice for another chart:\n%s", text)
	}
	if got := d.m.sit.CursorLens().Houses; got != recipe.Koch {
		t.Errorf("the chart is cast in %v", got)
	}
}

// Aspects: a tick changes what the chart counts at once, and the chart is
// asked again; Enter keeps it. The session holds it after the next write, and
// after a quit and a new start.
//
// The judge's recording of it starts over a home with a settings file beside
// preferences.yaml, and the tick still comes back.
func TestTickedAspectsReachTheSessionAndComeBack(t *testing.T) {
	const recording = "42-kept-aspects"
	for _, via := range []string{"comma", "ctrl"} {
		t.Run(via, func(t *testing.T) {
			d, dir := choosersScreenWithSettings(t)
			asked := d.m.textAsk
			d.opens(via, choosers.KindAspects)
			for range choosers.FamilyRows() {
				d.press(down)
			}
			d.press(space)
			ticked := d.m.sit.Lens().Aspects
			if !ticked.Explicit || d.m.textAsk == asked {
				t.Fatalf("the tick did not reach the chart: %+v, asked again %v", ticked, d.m.textAsk != asked)
			}
			if cmds := d.chartCommands(); !argvHolds(cmds, "-RA0", ticked.Selected()) {
				t.Fatalf("the chart was not computed with the aspects %v: %q", ticked.Selected(), cmds)
			}
			d.press(enter)
			if len(d.m.popups) != 0 {
				t.Fatalf("Enter left %v open", d.popupKinds())
			}
			if s, _ := onDisk(t, dir); s.Aspects != nil {
				t.Fatalf("the aspects were written before a write: %q", s.Aspects)
			}
			d.opens(via, choosers.KindHouses).press(enter) // a later write
			s, text := onDisk(t, dir)
			if want := aspectNamesOf(ticked); !slices.Equal(s.Aspects, want) {
				t.Fatalf("the next write holds aspects %q, want %q:\n%s", s.Aspects, want, text)
			}
			d.quit()
			again := startRestored(t)
			if got := again.m.sit.Lens().Aspects; !got.Explicit || !slices.Equal(got.Selected(), ticked.Selected()) {
				t.Errorf("after a new start the aspects are %+v, want %+v", got, ticked)
			}
		})
	}
}

// chartCommands are the Astrolog commands behind the chart Bodies draws now.
func (d *driver) chartCommands() []string {
	if d.m.textFrame == nil {
		return nil
	}
	return d.m.textFrame.Result.Commands
}

// chartDraws says the chart Bodies draws now holds object n.
func (d *driver) chartDraws(n int) bool {
	return d.m.textFrame != nil && slices.ContainsFunc(d.m.textFrame.Result.Positions, func(p aspect.Position) bool { return p.Object.Number == n })
}

// argvHolds says the commands hand Astrolog flag followed by exactly nums: at
// least one carries flag, and in every one that does, the band after it, up
// to the next switch, is nums.
func argvHolds(cmds []string, flag string, nums []int) bool {
	found := false
	for _, c := range cmds {
		fields := strings.Fields(c)
		for i, f := range fields {
			if f != flag {
				continue
			}
			found = true
			var band []int
			for _, g := range fields[i+1:] {
				n, err := strconv.Atoi(g)
				if err != nil {
					break
				}
				band = append(band, n)
			}
			if !slices.Equal(band, nums) {
				return false
			}
		}
	}
	return found
}

// aspectNamesOf is a policy's aspects by Astrolog's names, in its order.
func aspectNamesOf(p recipe.AspectPolicy) []string {
	_, rows := registries()
	names := []string{}
	for _, n := range p.Selected() {
		if r, ok := aspect.NewAspectRegistry(rows).ByIndex(n); ok {
			names = append(names, r.Kind.Name)
		}
	}
	return names
}

// Bodies: as the aspects, through `drawn:`.
func TestTickedBodiesReachTheSessionAndComeBack(t *testing.T) {
	for _, via := range []string{"comma", "ctrl"} {
		t.Run(via, func(t *testing.T) {
			d, dir := choosersScreen(t)
			asked := d.m.textAsk
			before, _ := d.m.sit.Lens().VisibleObjectNumbers()
			d.opens(via, choosers.KindBodies).press(typed("vesta"), space)
			ticked := d.m.sit.Lens().Objects
			now, _ := d.m.sit.Lens().VisibleObjectNumbers()
			if ticked.Baseline != recipe.Explicit || slices.Equal(now, before) || d.m.textAsk == asked {
				t.Fatalf("the tick did not reach the chart: %v drawn, was %v", now, before)
			}
			if vesta := object("Vesta").Number; !d.chartDraws(vesta) || !argvHolds(d.chartCommands(), "-R0", now) {
				t.Fatalf("the chart was not computed with Vesta (%v drawn): %q", now, d.chartCommands())
			}
			d.press(esc)
			if len(d.m.popups) != 0 {
				t.Fatalf("Esc left %v open", d.popupKinds())
			}
			if got := d.m.sit.Lens().Objects; !slices.Equal(got.Selected(), ticked.Selected()) {
				t.Fatalf("Esc did not keep the tick: %v", got.Selected())
			}
			d.opens(via, choosers.KindZodiac).press(enter) // a later write
			s, text := onDisk(t, dir)
			if !slices.Contains(s.Drawn, "Vesta") {
				t.Fatalf("the next write holds drawn %q:\n%s", s.Drawn, text)
			}
			d.quit()
			again := startRestored(t)
			if got := again.m.sit.Lens().Objects; got.Baseline != recipe.Explicit || !slices.Equal(got.Selected(), ticked.Selected()) {
				t.Errorf("after a new start the bodies are %v, want %v", got.Selected(), ticked.Selected())
			}
		})
	}
}

// Absent, empty and unknown names of `drawn:` and `aspects:`, through a start
// and a quit. An empty `drawn:` is no choice, as the old screen reads it: the
// default bodies, said, and no line written back.
func TestDrawnAndAspectsRoundTrip(t *testing.T) {
	_, rows := registries()
	var known []string
	for _, r := range rows {
		if r.CountsAnything() && len(known) < 2 {
			known = append(known, r.Kind.Name)
		}
	}
	cases := []struct {
		name               string
		drawn, aspects     []string
		wantD, wantA, said string
	}{
		{name: "absent"},
		{name: "empty aspects", aspects: []string{}, wantA: "aspects:\n"},
		{name: "unknown aspect", aspects: []string{known[1], "Zork"}, wantA: "aspects: " + known[1] + ",Zork\n", said: "Zork is not known"},
		{name: "known aspects", aspects: known, wantA: "aspects: " + strings.Join(known, ",") + "\n"},
		{name: "unknown body", drawn: []string{"Sun", "Zork"}, wantD: "drawn: Sun,Zork\n", said: "Zork is not known"},
		{name: "empty drawn", drawn: []string{}, said: choosers.NoBodiesChosen},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := sessionSandbox(t)
			h := open(t)
			s := h.Session()
			s.Drawn, s.Aspects = c.drawn, c.aspects
			writeSession(t, h, s)
			d := startRestored(t)
			if c.said != "" && !d.reported(c.said) {
				t.Errorf("not said: %q (reports %q)", c.said, d.m.Reports())
			}
			d.quit()
			_, text := onDisk(t, dir)
			for key, want := range map[string]string{"drawn:": c.wantD, "aspects:": c.wantA} {
				has := strings.Contains(text, "\n"+key)
				if want == "" && has || want != "" && !strings.Contains(text, "\n"+want) {
					t.Errorf("%s written as %q missing or present unasked:\n%s", key, want, text)
				}
			}
		})
	}
}

// The chosen view: a second lens's name, handed in by a test, is chosen,
// written, and restored at a new start; the built-in view writes no line.
func TestASecondViewIsChosenWrittenAndRestored(t *testing.T) {
	dir := sessionSandbox(t)
	second := door.Feature{Name: "second view", Commands: []door.Command{
		{Key: "!", Run: func(_ door.Facts, t *door.Act) { t.Sitting(sitting.ViewChosen{Name: "Second"}) }},
		{Key: "@", Run: func(_ door.Facts, t *door.Act) { t.Sitting(sitting.ViewChosen{Name: question.Hellenistic.Name}) }},
	}}
	d := startWith(t, second)
	if d.m.sit.View() != "" {
		t.Fatalf("a new session has view %q", d.m.sit.View())
	}
	d.key("!")
	if d.m.sit.View() != "Second" {
		t.Fatalf("the view chosen is %q", d.m.sit.View())
	}
	d.quit()
	if s, text := onDisk(t, dir); s.View != "Second" || !strings.Contains(text, "\nview: Second\n") {
		t.Fatalf("the view was not written:\n%s", text)
	}
	d = startWith(t, second)
	if d.m.sit.View() != "Second" {
		t.Fatalf("the view restored is %q", d.m.sit.View())
	}
	d.key("@")
	d.quit()
	if _, text := onDisk(t, dir); strings.Contains(text, "view:") {
		t.Fatalf("the built-in view wrote a line:\n%s", text)
	}
}

// startWith is startRestored with unlisted features handed in.
func startWith(t *testing.T, unlisted ...door.Feature) *driver {
	t.Helper()
	h := open(t)
	m := New(offline(Options{Session: h, Now: func() time.Time { return restoreNow }, Unlisted: unlisted}))
	m.width, m.height = 132, 40
	d := &driver{t: t, m: m}
	_, aspects := registries()
	for _, msg := range []tea.Msg{probedMsg{}, ephemerisMsg{}, prefsMsg{candidate: &berlinCity},
		atlasMsg{index: []location.Indexed{}}, objectsMsg{rows: restoreRegistry()}, aspectsMsg{rows: aspects}} {
		d.send(msg)
	}
	return d.settle()
}

// The write at Enter goes through the store's transaction and no other path:
// an index changed by something else since it was read is replaced and kept,
// and the Log says so once (decision 0115); a folder whose index cannot be
// replaced keeps its index (the transaction's own staging may remain, for its
// recovery). The choice shows either way.
func TestTheWriteAtEnterGoesThroughTheTransaction(t *testing.T) {
	t.Run("changed outside", func(t *testing.T) {
		d, dir := choosersScreen(t)
		outside := "version: 1\nname: scratch\ndrawn: Sun\nfloating:\n  selected: false\n"
		if err := os.WriteFile(filepath.Join(dir, "index"), []byte(outside), 0o600); err != nil {
			t.Fatal(err)
		}
		d.opens("ctrl", choosers.KindHouses).press(typed("koch"), enter)
		if s, text := onDisk(t, dir); text == outside || !strings.Contains(text, "houses: Koch") {
			t.Errorf("the choice was not saved over the outside index:\n%s (%v)", text, s.Slots)
		}
		if kept := keptIndexes(t, dir); len(kept) != 1 || kept[0] != outside {
			t.Errorf("kept %q, want the outside index", kept)
		}
		if n := said(d.m, keptLine); n != 1 || d.m.sit.CursorLens().Houses != recipe.Koch {
			t.Errorf("the Log said the line %d times (%q), Now in %v", n, d.m.Reports(), d.m.sit.CursorLens().Houses)
		}
		d.press(typed("j"))
		if n := said(d.m, keptLine); n != 1 {
			t.Errorf("the line was said %d times after one more key", n)
		}
	})
	t.Run("folder not writable", func(t *testing.T) {
		d, dir := choosersScreen(t)
		_, before := onDisk(t, dir)
		if err := os.Chmod(dir, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
		d.opens("comma", choosers.KindZodiac).press(typed("lahiri"), enter)
		if err := os.Chmod(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if _, after := onDisk(t, dir); after != before {
			t.Errorf("a failed write changed the index:\nbefore %s\nafter  %s", before, after)
		}
		if !d.reported("the zodiac choice was not saved, it is saved again when Sextile closes") {
			t.Errorf("reports %q", d.m.Reports())
		}
	})
}

// Over a chooser the leader key does nothing: it opens no command line and is
// no text in the search line (old leader.go commandsOver: the choosers offer
// no command). Enter after it takes the row under the cursor, as with nothing
// typed.
func TestTheLeaderKeyDoesNothingOverAChooser(t *testing.T) {
	for _, kind := range []state.PopupKind{choosers.KindHouses, choosers.KindZodiac, choosers.KindNodes, choosers.KindAspects, choosers.KindBodies} {
		d, _ := choosersScreen(t)
		d.opens("comma", kind)
		box := func() string {
			top, _ := d.m.topPopup()
			return d.m.live(top.p).Box(d.m.facts(), d.m.width, d.m.height)
		}
		before := box()
		d.press(typed(","))
		if d.m.st.Leader().Pending {
			t.Fatalf("%s: the leader opened the commands", kind)
		}
		if top, ok := d.m.topPopup(); !ok || top.p.Kind() != kind {
			t.Fatalf("%s: the leader closed the chooser: %v", kind, d.popupKinds())
		}
		if after := box(); after != before {
			t.Errorf("%s: the leader changed the chooser:\n%s\n---\n%s", kind, before, after)
		}
	}
}

// renamedOpposition is Astrolog's aspect list with the Opposition renamed to
// the Conjunction's name, its letters its own, as an astrolog.as may rename
// it; and that name.
func renamedOpposition(t *testing.T) ([]aspect.RegistryAspect, string) {
	t.Helper()
	_, rows := registries()
	rows = slices.Clone(rows)
	conj := slices.IndexFunc(rows, func(r aspect.RegistryAspect) bool { return r.Kind.Index == 1 })
	opp := slices.IndexFunc(rows, func(r aspect.RegistryAspect) bool { return r.Kind.Index == 2 })
	if conj < 0 || opp < 0 {
		t.Fatal("Astrolog lists no Conjunction or Opposition")
	}
	rows[opp].Kind.Name = rows[conj].Kind.Name
	return rows, rows[conj].Kind.Name
}

// startWithAspects is the screen started over the scratch session with rows
// as Astrolog's aspect list.
func startWithAspects(t *testing.T, rows []aspect.RegistryAspect) *driver {
	t.Helper()
	return startWithLists(t, restoreRegistry(), rows)
}

// startWithLists is the screen started over the scratch session with objects
// and aspects as Astrolog's lists.
func startWithLists(t *testing.T, objects []aspect.RegistryObject, aspects []aspect.RegistryAspect) *driver {
	t.Helper()
	h := open(t)
	m := New(offline(Options{Session: h, Now: func() time.Time { return restoreNow }}))
	m.width, m.height = 132, 40
	d := &driver{t: t, m: m}
	for _, msg := range []tea.Msg{probedMsg{}, ephemerisMsg{}, prefsMsg{candidate: &berlinCity},
		atlasMsg{index: []location.Indexed{}}, objectsMsg{rows: objects}, aspectsMsg{rows: aspects}} {
		d.send(msg)
	}
	return d.settle()
}

// Two aspects of this Astrolog share a name: ticking both writes no
// `aspects:` line, the Log says why once, and the index still reads; an index
// naming the shared name selects neither aspect, keeps the name and says so.
func TestASharedAspectNameIsNotKeptAndRestoresNeither(t *testing.T) {
	rows, shared := renamedOpposition(t)
	square := rows[slices.IndexFunc(rows, func(r aspect.RegistryAspect) bool { return r.Kind.Index == 3 })].Kind.Name
	t.Run("tick both", func(t *testing.T) {
		dir := sessionSandbox(t)
		h := open(t)
		s := h.Session()
		s.Aspects = []string{square}
		writeSession(t, h, s)
		d := startWithAspects(t, rows)
		d.opens("comma", choosers.KindAspects).press(typed(strings.ToLower(shared)), space, down, space, enter)
		if got := d.m.sit.Lens().Aspects.Selected(); !slices.Contains(got, 1) || !slices.Contains(got, 2) {
			t.Fatalf("both aspects named %s are not ticked: %v", shared, got)
		}
		want := "the aspects are not kept in the session, two aspects share the name " + shared
		if n := slices.Index(d.m.Reports(), want); n < 0 || slices.Index(d.m.Reports()[n+1:], want) >= 0 {
			t.Errorf("said not once: %q (reports %q)", want, d.m.Reports())
		}
		d.opens("comma", choosers.KindHouses).press(enter) // a later write
		if _, text := onDisk(t, dir); strings.Contains(text, "aspects:") {
			t.Fatalf("an aspects line was written:\n%s", text)
		}
		d.quit()
		if _, text := onDisk(t, dir); strings.Contains(text, "aspects:") {
			t.Fatalf("the quit wrote an aspects line:\n%s", text)
		}
	})
	t.Run("restore", func(t *testing.T) {
		dir := sessionSandbox(t)
		h := open(t)
		s := h.Session()
		s.Aspects = []string{shared}
		writeSession(t, h, s)
		d := startWithAspects(t, rows)
		if got := d.m.sit.Lens().Aspects; !got.Explicit || len(got.Selected()) != 0 {
			t.Errorf("aspects: %s restored %+v, want neither aspect", shared, got)
		}
		if !d.reported(shared + " names two aspects in this Astrolog, the session keeps its name") {
			t.Errorf("not said (reports %q)", d.m.Reports())
		}
		d.quit()
		if _, text := onDisk(t, dir); !strings.Contains(text, "\naspects: "+shared+"\n") {
			t.Errorf("the name was not kept:\n%s", text)
		}
	})
}

// admitHold starts the engine's work at once, except a restore's copy taken
// (its row "admit"), which waits until the test releases it.
type admitHold struct {
	mu   sync.Mutex
	held []func()
}

func (r *admitHold) Go(k ask.Key, job func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if k.Row == "admit" {
		r.held = append(r.held, job)
		return
	}
	go job()
}

func (r *admitHold) After(_ ask.Key, d time.Duration, fire func()) func() bool {
	return time.AfterFunc(d, fire).Stop
}

func (r *admitHold) Closing() { r.release() }

func (r *admitHold) release() {
	r.mu.Lock()
	jobs := r.held
	r.held = nil
	r.mu.Unlock()
	for _, j := range jobs {
		j()
	}
}

func (r *admitHold) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.held)
}

// settleBut is settle while n answers are held back.
func (d *driver) settleBut(n int) *driver {
	d.t.Helper()
	for d.m.eng.Pending() > n {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		msg, ok := d.m.eng.Next(ctx)
		cancel()
		if !ok {
			d.t.Fatal("an answer owed never came")
		}
		d.send(msg)
	}
	return d
}

// A chooser opened on a restored chart that names a charts-folder file keeps
// its chart when the restore's copy lands before Enter: the choice is recorded
// for the copy and is in the index on disk.
func TestAChooserKeepsItsChartWhenTheRestoresCopyLands(t *testing.T) {
	dir := sessionSandbox(t)
	pool(t, "anna.as", annaPool)
	src := store.ChartSource{Kind: store.ChartKindFile, File: "anna.as"}
	p, err := question.ResolvePickedChartIn(context.Background(), store.ChartsDir(), store.NamedChart{Source: src})
	if err != nil {
		t.Fatal(err)
	}
	rec := store.SessionChart{ID: store.Slugify(p.Label.Name), Name: p.Label.Name, When: p.When, Place: p.Place, Source: src}
	h := open(t)
	s := h.Session()
	s.Slots = []store.SessionSlot{{Chart: rec, Usable: true, Selected: true}}
	writeSession(t, h, s)

	r := &admitHold{}
	m := New(offline(Options{Session: open(t), Now: func() time.Time { return restoreNow }, AskRunner: r}))
	m.width, m.height = 132, 40
	d := &driver{t: t, m: m}
	_, aspects := registries()
	for _, msg := range []tea.Msg{probedMsg{}, ephemerisMsg{}, prefsMsg{candidate: &berlinCity},
		atlasMsg{index: []location.Indexed{}}, objectsMsg{rows: restoreRegistry()}, aspectsMsg{rows: aspects}} {
		d.send(msg)
	}
	d.settleBut(r.count())
	if r.count() != 1 {
		t.Fatalf("%d copies held, want Anna's", r.count())
	}
	if d.m.sit.Cursor() != 0 {
		d.send(keyMsg("up")).settleBut(1)
	}
	for _, k := range openers["comma"][choosers.KindHouses] {
		d.send(k).settleBut(1)
	}
	if top, ok := d.m.topPopup(); !ok || top.p.Kind() != choosers.KindHouses {
		t.Fatalf("the houses chooser did not open (popups %v, reports %q)", d.popupKinds(), d.m.Reports())
	}
	r.release()
	d.settle()
	copied := d.slots().All()[0].Chart.Source.File
	if !store.IsCopyFile(copied) {
		t.Fatalf("the restore's copy did not land: Anna reads %q", copied)
	}
	d.press(typed("koch"), enter)
	got, text := onDisk(t, dir)
	i := slices.IndexFunc(got.Frames, func(r store.FrameRecord) bool { return r.File == filepath.Base(copied) })
	if i < 0 || got.Frames[i].Houses != recipe.Koch {
		t.Fatalf("the choice for Anna is not in the index (reports %q):\n%s", d.m.Reports(), text)
	}
	if h := d.m.sit.CursorLens().Houses; h != recipe.Koch {
		t.Errorf("Anna is cast in %v", h)
	}
}

// Ticked aspects and bodies with no write between the close and the quit:
// the quit alone puts them on disk, and a new start restores them.
func TestTicksReachTheDiskAtTheQuitAlone(t *testing.T) {
	t.Run("aspects", func(t *testing.T) {
		d, dir := choosersScreen(t)
		_, before := onDisk(t, dir)
		d.opens("comma", choosers.KindAspects)
		for range choosers.FamilyRows() {
			d.press(down)
		}
		d.press(space, enter)
		ticked := d.m.sit.Lens().Aspects
		if _, text := onDisk(t, dir); text != before || !ticked.Explicit {
			t.Fatalf("written before the quit, or nothing ticked (%+v):\n%s", ticked, text)
		}
		d.quit()
		if s, text := onDisk(t, dir); !slices.Equal(s.Aspects, aspectNamesOf(ticked)) {
			t.Fatalf("the quit wrote aspects %q, want %q:\n%s", s.Aspects, aspectNamesOf(ticked), text)
		}
		if got := startRestored(t).m.sit.Lens().Aspects; !got.Explicit || !slices.Equal(got.Selected(), ticked.Selected()) {
			t.Errorf("after a new start the aspects are %+v, want %+v", got, ticked)
		}
	})
	t.Run("bodies", func(t *testing.T) {
		d, dir := choosersScreen(t)
		_, before := onDisk(t, dir)
		d.opens("ctrl", choosers.KindBodies).press(typed("vesta"), space, esc)
		ticked := d.m.sit.Lens().Objects
		if _, text := onDisk(t, dir); text != before || ticked.Baseline != recipe.Explicit {
			t.Fatalf("written before the quit, or nothing ticked (%v):\n%s", ticked.Selected(), text)
		}
		d.quit()
		if s, text := onDisk(t, dir); !slices.Contains(s.Drawn, "Vesta") {
			t.Fatalf("the quit wrote drawn %q:\n%s", s.Drawn, text)
		}
		if got := startRestored(t).m.sit.Lens().Objects; got.Baseline != recipe.Explicit || !slices.Equal(got.Selected(), ticked.Selected()) {
			t.Errorf("after a new start the bodies are %v, want %v", got.Selected(), ticked.Selected())
		}
	})
}

// Each frame chooser's Enter, over a session holding every field: the index
// read back right after Enter differs from the one read at start only in
// the field the choice sets, on Now's record.
func TestAFrameChoiceAtEnterKeepsEveryOtherField(t *testing.T) {
	cases := []struct {
		kind state.PopupKind
		keys []tea.KeyMsg
		// set is the record's field the choice sets, moved from one record
		// to another
		set func(to *store.FrameRecord, from store.FrameRecord)
	}{
		{choosers.KindHouses, []tea.KeyMsg{typed("koch"), enter}, func(to *store.FrameRecord, from store.FrameRecord) {
			to.Houses, to.HasHouses, to.From = from.Houses, from.HasHouses, from.From
		}},
		{choosers.KindZodiac, []tea.KeyMsg{typed("fagan"), enter}, func(to *store.FrameRecord, from store.FrameRecord) {
			to.Zodiac, to.HasZodiac = from.Zodiac, from.HasZodiac
		}},
		{choosers.KindNodes, []tea.KeyMsg{{Type: tea.KeyUp}, enter}, func(to *store.FrameRecord, from store.FrameRecord) {
			to.Nodes, to.HasNodes = from.Nodes, from.HasNodes
		}},
	}
	for _, c := range cases {
		t.Run(string(c.kind), func(t *testing.T) {
			dir := sessionSandbox(t)
			h := open(t)
			pool(t, "equinox.as", equinoxFile(t))
			_, aspects := registries()
			full := h.Session()
			full.Slots = []store.SessionSlot{{Chart: copyIn(t, h, "equinox.as"), Usable: true, Selected: true, Bodies: []string{"Moon", "Zork"}}}
			full.Drawn = []string{"Sun", "Moon", "Fortune", "Zork"}
			full.Aspects = []string{aspects[0].Kind.Name, aspects[2].Kind.Name, "Quux"}
			full.View = "Second"
			full.Actions = []string{"Choose zodiac", `Say "now": here`, "a: b", "it's"}
			full.FloatingSelected = true
			full.FloatingBodies = []string{"Sun", "North Node", "Nadir-ish"}
			full.Frames = []store.FrameRecord{
				{Floating: true, Zodiac: "sidereal Lahiri", HasZodiac: true, Nodes: recipe.NodesTrueNatural, HasNodes: true, Houses: recipe.Campanus, HasHouses: true, From: store.FrameFromChosen},
				{File: filepath.Base(full.Slots[0].Chart.Source.File), When: full.Slots[0].Chart.When, Houses: recipe.Regiomontanus, HasHouses: true, From: store.FrameFromChosen},
			}
			writeSession(t, h, full)
			d := startRestored(t)
			if top := len(d.m.sit.Slots().All()) - 1; d.m.sit.Cursor() != top {
				d.press(keyMsg("down"))
			}
			before, beforeText := onDisk(t, dir)
			d.opens("comma", c.kind).press(c.keys...)
			after, afterText := onDisk(t, dir)
			now := func(s store.Session) int {
				return slices.IndexFunc(s.Frames, func(r store.FrameRecord) bool { return r.Floating })
			}
			i, j := now(after), now(before)
			if i < 0 || j < 0 || reflect.DeepEqual(after.Frames[i], before.Frames[j]) {
				t.Fatalf("Enter recorded no new choice for Now:\nbefore %s\nafter  %s", beforeText, afterText)
			}
			c.set(&after.Frames[i], before.Frames[j]) // the choice taken back: the rest must be as read
			// A change stamps the time it was left, by the screen's clock.
			if want := restoreNow.UTC().Truncate(time.Second); !after.Left.Equal(want) {
				t.Errorf("the session says it was left at %v, want the screen's %v", after.Left, want)
			}
			after.Left = before.Left
			if !reflect.DeepEqual(after, before) {
				t.Errorf("Enter changed more than its choice:\nbefore %s\nafter  %s", beforeText, afterText)
			}
		})
	}
}

// renamed is Astrolog's list with the entry numbered n renamed to name, as an
// astrolog.as may rename it.
func renamedObject(t *testing.T, n int, name string) []aspect.RegistryObject {
	t.Helper()
	rows := slices.Clone(restoreRegistry())
	i := slices.IndexFunc(rows, func(r aspect.RegistryObject) bool { return r.Number == n })
	if i < 0 {
		t.Fatalf("Astrolog lists no object %d", n)
	}
	rows[i].Name = name
	return rows
}

func renamedAspect(t *testing.T, index int, name string) []aspect.RegistryAspect {
	t.Helper()
	_, rows := registries()
	rows = slices.Clone(rows)
	i := slices.IndexFunc(rows, func(r aspect.RegistryAspect) bool { return r.Kind.Index == index })
	if i < 0 {
		t.Fatalf("Astrolog lists no aspect %d", index)
	}
	rows[i].Kind.Name = name
	return rows
}

// withDrawnAndAspects writes a session holding drawn and aspects.
func withDrawnAndAspects(t *testing.T, drawn, aspects []string) string {
	t.Helper()
	dir := sessionSandbox(t)
	h := open(t)
	s := h.Session()
	s.Drawn, s.Aspects = drawn, aspects
	writeSession(t, h, s)
	return dir
}

// A body name the `drawn:` line cannot carry (two bodies share it): ticking
// it writes no line, says why once, and the index reads; a session naming it
// selects neither body, keeps the name and says so.
func TestASharedBodyNameIsNotKeptAndRestoresNeither(t *testing.T) {
	vesta, juno := object("Vesta"), object("Juno")
	objects := renamedObject(t, juno.Number, vesta.Name)
	t.Run("tick both", func(t *testing.T) {
		dir := withDrawnAndAspects(t, nil, nil)
		d := startWithLists(t, objects, func() []aspect.RegistryAspect { _, a := registries(); return a }())
		d.opens("ctrl", choosers.KindBodies).press(typed("vesta"), space, down, space, esc)
		if got := d.m.sit.Lens().Objects.Selected(); !slices.Contains(got, vesta.Number) || !slices.Contains(got, juno.Number) {
			t.Fatalf("both bodies named %s are not ticked: %v", vesta.Name, got)
		}
		want := "the bodies are not kept in the session, two bodies share the name " + vesta.Name
		if n := slices.Index(d.m.Reports(), want); n < 0 || slices.Index(d.m.Reports()[n+1:], want) >= 0 {
			t.Errorf("said not once: %q (reports %q)", want, d.m.Reports())
		}
		d.quit()
		if _, text := onDisk(t, dir); strings.Contains(text, "drawn:") {
			t.Fatalf("a drawn line was written:\n%s", text)
		}
	})
	t.Run("restore", func(t *testing.T) {
		dir := withDrawnAndAspects(t, []string{"Sun", vesta.Name}, nil)
		d := startWithLists(t, objects, func() []aspect.RegistryAspect { _, a := registries(); return a }())
		if got := d.m.sit.Lens().Objects.Selected(); slices.Contains(got, vesta.Number) || slices.Contains(got, juno.Number) || !slices.Contains(got, objSun().Number) {
			t.Errorf("drawn: Sun,%s restored %v, want the Sun alone", vesta.Name, got)
		}
		if !d.reported(vesta.Name + " names two bodies in this Astrolog, the session keeps its name") {
			t.Errorf("not said (reports %q)", d.m.Reports())
		}
		d.quit()
		if _, text := onDisk(t, dir); !strings.Contains(text, "\ndrawn: Sun,"+vesta.Name+"\n") {
			t.Errorf("the name was not kept:\n%s", text)
		}
	})
}

// An aspect name with a comma: ticking it writes no `aspects:` line (a bare
// line would read back as none ticked) and says why once; a session holding
// that line reads two names this Astrolog does not know, selects nothing and
// writes them back as read.
func TestAnAspectNameWithACommaIsNotKept(t *testing.T) {
	rows := renamedAspect(t, 5, "Sex,tile")
	t.Run("tick", func(t *testing.T) {
		dir := withDrawnAndAspects(t, nil, []string{rows[slices.IndexFunc(rows, func(r aspect.RegistryAspect) bool { return r.Kind.Index == 3 })].Kind.Name})
		d := startWithAspects(t, rows)
		d.opens("comma", choosers.KindAspects).press(typed("sex"), space, enter)
		if got := d.m.sit.Lens().Aspects.Selected(); !slices.Contains(got, 5) {
			t.Fatalf("Sex,tile is not ticked: %v", got)
		}
		want := "the aspects are not kept in the session, the name “Sex,tile” cannot be written in it"
		if n := slices.Index(d.m.Reports(), want); n < 0 || slices.Index(d.m.Reports()[n+1:], want) >= 0 {
			t.Errorf("said not once: %q (reports %q)", want, d.m.Reports())
		}
		d.quit()
		if _, text := onDisk(t, dir); strings.Contains(text, "aspects:") {
			t.Fatalf("an aspects line was written:\n%s", text)
		}
	})
	t.Run("restore", func(t *testing.T) {
		dir := withDrawnAndAspects(t, nil, []string{"Sex", "tile"})
		d := startWithAspects(t, rows)
		if got := d.m.sit.Lens().Aspects; !got.Explicit || len(got.Selected()) != 0 {
			t.Errorf("aspects: Sex,tile restored %+v, want nothing selected", got)
		}
		if !d.reported("Sex is not known to this Astrolog") || !d.reported("tile is not known to this Astrolog") {
			t.Errorf("not said (reports %q)", d.m.Reports())
		}
		d.quit()
		if _, text := onDisk(t, dir); !strings.Contains(text, "\naspects: Sex,tile\n") {
			t.Errorf("the names were not kept:\n%s", text)
		}
	})
}

// The Restore row drops the session's own choice of bodies whatever the
// ticks: the names kept from `drawn:` go, and a saved set that is the default
// bodies goes too, also when the chooser closes with Esc after it.
func TestTheRestoreRowDropsTheSessionsChoice(t *testing.T) {
	restoreAndQuit := func(t *testing.T, dir string) string {
		d := startRestored(t)
		d.opens("comma", choosers.KindBodies).press(keyMsg("up"))
		if top, _ := d.m.topPopup(); top.p.Kind() != choosers.KindBodies {
			t.Fatal("the chooser closed")
		}
		d.press(enter, esc)
		if len(d.m.popups) != 0 {
			t.Fatalf("Esc left %v open", d.popupKinds())
		}
		d.quit()
		_, text := onDisk(t, dir)
		return text
	}
	t.Run("kept name", func(t *testing.T) {
		dir := withDrawnAndAspects(t, []string{"Sun", "Zork"}, nil)
		if text := restoreAndQuit(t, dir); strings.Contains(text, "drawn:") {
			t.Errorf("a drawn line was written after the Restore row:\n%s", text)
		}
	})
	t.Run("saved defaults", func(t *testing.T) {
		sessionSandbox(t)
		drawn, _ := startRestored(t).m.sit.Lens().VisibleObjectNumbers()
		var names []string
		for _, n := range drawn {
			o, _ := aspect.Registry(restoreRegistry()).ByNumber(n)
			names = append(names, o.Name)
		}
		dir := withDrawnAndAspects(t, names, nil)
		if text := restoreAndQuit(t, dir); strings.Contains(text, "drawn:") {
			t.Errorf("a drawn line was written after the Restore row:\n%s", text)
		}
	})
}

// With `[keys] leader = ";"` the leader over a chooser is `;`, and it does
// nothing there: no command line, no text in the search line. Each chooser
// is opened by its Ctrl key, the comma being text now.
func TestTheSettingsLeaderDoesNothingOverAChooser(t *testing.T) {
	for _, kind := range []state.PopupKind{choosers.KindHouses, choosers.KindZodiac, choosers.KindNodes, choosers.KindAspects, choosers.KindBodies} {
		sessionSandbox(t)
		s := settingsOf(t, "version = 1\n[keys]\nleader = \";\"\n")
		m := New(offline(Options{Session: open(t), Settings: s, Now: func() time.Time { return restoreNow }}))
		m.width, m.height = 132, 40
		d := &driver{t: t, m: m}
		for _, msg := range []tea.Msg{probedMsg{}, ephemerisMsg{}, prefsMsg{candidate: &berlinCity, settings: s},
			atlasMsg{index: []location.Indexed{}}, objectsMsg{rows: restoreRegistry()}, aspectsMsg{rows: func() []aspect.RegistryAspect { _, a := registries(); return a }()}} {
			d.send(msg)
		}
		d.settle().opens("ctrl", kind)
		box := func() string {
			top, _ := d.m.topPopup()
			return d.m.live(top.p).Box(d.m.facts(), d.m.width, d.m.height)
		}
		before := box()
		d.press(typed(";"))
		if d.m.st.Leader().Pending {
			t.Fatalf("%s: ; opened the commands", kind)
		}
		if top, ok := d.m.topPopup(); !ok || top.p.Kind() != kind {
			t.Fatalf("%s: ; closed the chooser: %v", kind, d.popupKinds())
		}
		if after := box(); after != before {
			t.Errorf("%s: ; changed the chooser:\n%s\n---\n%s", kind, before, after)
		}
	}
}

// The houses chooser lists the house systems alone: "Houses shown as" and its
// four forms moved to the settings popup (decision 0072), so no row of the box
// names them.
func TestTheHousesChooserHasNoShownAsRow(t *testing.T) {
	// the judge keeps this chooser whole in its new-only baseline (decision 0072)
	const recording = "43-houses-chooser"
	t.Log("judge baseline:", recording)
	d, _ := choosersScreen(t)
	d.opens("comma", choosers.KindHouses)
	box := ansi.Strip(d.m.View())
	if !strings.Contains(box, "Placidus") || !strings.Contains(box, "Houses") {
		t.Fatalf("the houses chooser is not open:\n%s", box)
	}
	for _, word := range []string{"Houses shown as", "Shown as", "Angularity at a glance", "True quadrants", "Plain number", "Number + angularity"} {
		if strings.Contains(box, word) {
			t.Errorf("the houses chooser shows %q:\n%s", word, box)
		}
	}
}

// Opening the aspects chooser over Astrolog's own aspects and pressing Enter
// without a tick is no choice: the chooser hands back an explicit policy
// counting the set already counted, and the quit writes no `aspects:` line.
func TestEnterOnAnUntouchedAspectsChooserMakesNoChoice(t *testing.T) {
	dir := keepSetup(t, keepSettings, nil, nil)
	d := keepStart(t)
	d.opens("comma", choosers.KindAspects).press(enter)
	if len(d.m.popups) != 0 || d.m.sit.AspectsOwn() {
		t.Fatalf("after Enter: popups %v, session's own aspects %v", d.popupKinds(), d.m.sit.AspectsOwn())
	}
	d.quit()
	if s, text := onDisk(t, dir); s.Aspects != nil || strings.Contains(text, "aspects:") {
		t.Fatalf("the quit wrote an aspects line:\n%s", text)
	}
}

// The same for the bodies chooser: Enter without a tick draws what was drawn
// and the quit writes no `drawn:` line.
func TestEnterOnAnUntouchedBodiesChooserMakesNoChoice(t *testing.T) {
	dir := keepSetup(t, keepSettings, nil, nil)
	d := keepStart(t)
	d.opens("comma", choosers.KindBodies).press(enter)
	if len(d.m.popups) != 0 || d.m.sit.BodiesOwn() {
		t.Fatalf("after Enter: popups %v, session's own bodies %v", d.popupKinds(), d.m.sit.BodiesOwn())
	}
	d.quit()
	if s, text := onDisk(t, dir); s.Drawn != nil || strings.Contains(text, "drawn:") {
		t.Fatalf("the quit wrote a drawn line:\n%s", text)
	}
}
