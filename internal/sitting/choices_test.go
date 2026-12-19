package sitting

import (
	"slices"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// What the choosers change (choices.go): a chart's own frame, recorded per
// chart and given to the session; the aspects and bodies of the lens; the
// chosen view.

var born = time.Date(1980, 5, 1, 12, 0, 0, 0, time.UTC)

// withAnna is a sitting with anna.as open above Now.
func withAnna(t *testing.T, frames []store.FrameRecord) Sitting {
	t.Helper()
	s := Apply(New(), ChartsSetUp{Slots: slotsAt(t), Lens: question.Hellenistic, Frames: frames})
	return Apply(s, ChartOpened{Chart: chartFile("anna", born), Sitting: s.ID()})
}

func target(t *testing.T, s Sitting, i int) Target {
	t.Helper()
	tg, ok := s.TargetAt(i)
	if !ok {
		t.Fatalf("no chart %d", i)
	}
	return tg
}

func frames(t *testing.T, s Sitting) []store.FrameRecord {
	t.Helper()
	return s.ToWrite(store.Session{}).Frames
}

func TestAHouseChoiceIsTheChartsRecordAndItsLens(t *testing.T) {
	s := withAnna(t, nil)
	s = Apply(s, HousesChosen{Target: target(t, s, 0), Houses: recipe.Porphyry})
	got := frames(t, s)
	want := store.FrameRecord{File: "anna.as", When: born, Houses: recipe.Porphyry, HasHouses: true, From: store.FrameFromChosen}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("records %+v, want %+v", got, want)
	}
	if l := s.OwnLens(s.Slots().All()[0]); l.Houses != recipe.Porphyry || !l.HousesChosen {
		t.Errorf("anna's lens: %v chosen %v", l.Houses, l.HousesChosen)
	}
	if l := s.OwnLens(s.Slots().All()[1]); l.Houses != question.Hellenistic.Houses {
		t.Errorf("Now's lens changed with anna's choice: %v", l.Houses)
	}
	// The zodiac joins the same record; its houses stay.
	s = Apply(s, ZodiacChosen{Target: target(t, s, 0), Zodiac: recipe.FaganBradley})
	if got := frames(t, s); len(got) != 1 || !got[0].HasHouses || got[0].Zodiac != recipe.FaganBradley.RecordName() {
		t.Fatalf("after the zodiac: %+v", got)
	}
	// An offset no ayanamsa has is a file's own, never a choice: a record
	// could not hold it.
	before := frames(t, s)
	s = Apply(s, ZodiacChosen{Target: target(t, s, 0), Zodiac: recipe.SiderealAt(2.5)})
	if got := frames(t, s); len(got) != 1 || got[0].Zodiac != before[0].Zodiac || !got[0].HasHouses {
		t.Errorf("an offset was chosen: %+v", got)
	}
	if l := s.OwnLens(s.Slots().All()[0]); l.Zodiac != recipe.FaganBradley {
		t.Errorf("an offset was chosen for the lens: %v", l.Zodiac)
	}
}

func TestNowsChoiceIsTheFloatingRecord(t *testing.T) {
	s := withAnna(t, nil)
	s = Apply(s, ZodiacChosen{Target: target(t, s, 1), Zodiac: recipe.FaganBradley})
	got := frames(t, s)
	if len(got) != 1 || !got[0].Floating || got[0].File != "" || !got[0].When.IsZero() || got[0].Zodiac != "sidereal Fagan-Bradley" {
		t.Fatalf("records %+v", got)
	}
}

// A record made for another moment of the same file carries nothing over.
func TestARecordForAnotherMomentIsReplaced(t *testing.T) {
	old := store.FrameRecord{File: "anna.as", When: born.AddDate(-1, 0, 0), Zodiac: "sidereal Lahiri", HasZodiac: true}
	s := withAnna(t, []store.FrameRecord{old})
	s = Apply(s, HousesChosen{Target: target(t, s, 0), Houses: recipe.Koch})
	got := frames(t, s)
	if len(got) != 1 || got[0].HasZodiac || !got[0].When.Equal(born) || got[0].Houses != recipe.Koch {
		t.Fatalf("records %+v", got)
	}
}

// The home form takes the session's choice away, and a record left with no
// choice goes.
func TestNodesHomeFormTakesTheChoiceAway(t *testing.T) {
	s := withAnna(t, nil)
	s = Apply(s, NodesChosen{Target: target(t, s, 0), Nodes: recipe.NodesTrue})
	if got := frames(t, s); len(got) != 1 || !got[0].HasNodes || got[0].Nodes != recipe.NodesTrue {
		t.Fatalf("records %+v", got)
	}
	if l := s.OwnLens(s.Slots().All()[0]); l.Objects.Nodes != recipe.NodesTrue {
		t.Fatalf("lens nodes %v", l.Objects.Nodes)
	}
	home, fromFile := s.HomeNodes(s.Slots().All()[0])
	if fromFile || home != question.Hellenistic.Objects.Nodes {
		t.Fatalf("home %v from file %v", home, fromFile)
	}
	s = Apply(s, NodesChosen{Target: target(t, s, 0), Nodes: home})
	if got := frames(t, s); len(got) != 0 {
		t.Fatalf("an empty record stayed: %+v", got)
	}
}

// A choice asked under another consultation changes nothing; a chart that
// moved is found by its file.
func TestAChoiceFindsItsChart(t *testing.T) {
	s := withAnna(t, nil)
	stale := target(t, s, 0)
	stale.Sitting++
	if got := frames(t, Apply(s, HousesChosen{Target: stale, Houses: recipe.Koch})); len(got) != 0 {
		t.Fatalf("a choice of another consultation was applied: %+v", got)
	}
	moved := target(t, s, 0)
	s = Apply(s, ChartOpened{Chart: chartFile("ben", born), Sitting: s.ID()})
	s = Apply(s, ChartMoved{Index: 1, By: -1}) // ben above anna: anna is now 1
	s = Apply(s, HousesChosen{Target: moved, Houses: recipe.Koch})
	if got := frames(t, s); len(got) != 1 || got[0].File != "anna.as" {
		t.Fatalf("records %+v", got)
	}
}

// A chart with no file keeps its choice until quit: the session is not given it.
func TestAChartWithNoFileHoldsItsChoiceUntilQuit(t *testing.T) {
	s := Apply(New(), ChartsSetUp{Slots: slotsAt(t), Lens: question.Hellenistic})
	s = Apply(s, ChartSaved{Chart: store.SessionChart{ID: "x", Name: "x", When: born, Place: berlin}, Sitting: s.ID()})
	tg := target(t, s, 0)
	if !s.HasNoFile(tg) {
		t.Fatal("a chart with no file is said to have one")
	}
	s = Apply(s, HousesChosen{Target: tg, Houses: recipe.Koch})
	if l := s.OwnLens(s.Slots().All()[0]); l.Houses != recipe.Koch {
		t.Fatalf("the held choice is not used: %v", l.Houses)
	}
	if got := frames(t, s); len(got) != 0 {
		t.Fatalf("a held choice reached the session: %+v", got)
	}
}

func registry() (aspect.Registry, aspect.AspectRegistry) {
	objects := aspect.Registry{
		{Object: aspect.Object{Number: 1, Name: "Sun"}},
		{Object: aspect.Object{Number: 2, Name: "Moon"}},
		{Object: aspect.Object{Number: 3, Name: "Mercury, old"}},
	}
	aspects := aspect.NewAspectRegistry([]aspect.RegistryAspect{
		{Kind: aspect.AspectKind{Index: 1, Name: "Conjunction", Abbrev: "Con"}, Orb: 7, InForce: true},
		{Kind: aspect.AspectKind{Index: 2, Name: "Opposition", Abbrev: "Opp"}, Orb: 7},
	})
	return objects, aspects
}

// The drawn set and the aspects reach the session in `drawn:`'s form: names in
// Astrolog's order, then the kept ones; nil for no choice, empty for none
// ticked (aspects).
func TestBodiesAndAspectsAreWrittenAsNames(t *testing.T) {
	lens := question.Hellenistic
	lens.Registry, lens.AspectRegistry = registry()
	s := Apply(New(), ChartsSetUp{Slots: slotsAt(t), Lens: lens, DrawnKept: []string{"Zork"}, AspectsKept: []string{"Quux"}, AspectsOwn: true, BodiesOwn: true})
	out := s.ToWrite(store.Session{})
	if !slices.Equal(out.Drawn, []string{"Zork"}) || !slices.Equal(out.Aspects, []string{"Quux"}) {
		t.Fatalf("kept names: drawn %q aspects %q", out.Drawn, out.Aspects)
	}
	s = Apply(s, BodiesChosen{Policy: recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{2, 1}}})
	s = Apply(s, AspectsChosen{Policy: recipe.AspectPolicy{Explicit: true, Indices: []int{2, 1}}})
	out = s.ToWrite(store.Session{})
	if !slices.Equal(out.Drawn, []string{"Sun", "Moon", "Zork"}) {
		t.Errorf("drawn %q: in Astrolog's order, the kept one last", out.Drawn)
	}
	if !slices.Equal(out.Aspects, []string{"Conjunction", "Opposition", "Quux"}) {
		t.Errorf("aspects %q", out.Aspects)
	}
	s = Apply(Apply(New(), ChartsSetUp{Slots: slotsAt(t), Lens: lens}),
		AspectsChosen{Policy: recipe.AspectPolicy{Explicit: true}})
	if out = s.ToWrite(store.Session{}); out.Aspects == nil || len(out.Aspects) != 0 || out.Drawn != nil {
		t.Errorf("none ticked: aspects %#v, drawn %#v", out.Aspects, out.Drawn)
	}
}

// Nothing ticked is no choice: the lens draws its default bodies, in its form
// of the Nodes and Lilith.
func TestNoBodyTickedIsTheDefaultBodies(t *testing.T) {
	lens := question.Hellenistic
	lens.Objects.Nodes = recipe.NodesTrue
	s := Apply(New(), ChartsSetUp{Slots: slotsAt(t), Lens: lens})
	s = Apply(s, BodiesChosen{Policy: recipe.ObjectPolicy{Baseline: recipe.Explicit, Nodes: recipe.NodesMean}})
	want := question.Hellenistic.Objects
	want.Nodes = recipe.NodesTrue
	if got := s.Lens().Objects; got.Baseline != want.Baseline || got.Nodes != recipe.NodesTrue || got.Selection != nil {
		t.Fatalf("lens objects %+v", got)
	}
	if out := s.ToWrite(store.Session{}); out.Drawn != nil {
		t.Fatalf("drawn %q for the default bodies", out.Drawn)
	}
}

// The view is a named field: written when it is not the built-in lens, and
// set up from the session.
func TestTheViewIsChosenWrittenAndSetUp(t *testing.T) {
	s := Apply(New(), ChartsSetUp{Slots: slotsAt(t)})
	if out := s.ToWrite(store.Session{}); out.View != "" || s.View() != "" {
		t.Fatalf("the built-in view is written: %q", out.View)
	}
	s = Apply(s, ViewChosen{Name: "Second"})
	if out := s.ToWrite(store.Session{}); out.View != "Second" {
		t.Fatalf("view %q", out.View)
	}
	s = Apply(s, ViewChosen{Name: question.Hellenistic.Name})
	if s.View() != "" {
		t.Fatalf("the built-in view by its name is %q", s.View())
	}
	if s = Apply(New(), ChartsSetUp{Slots: slotsAt(t), View: "Second"}); s.View() != "Second" {
		t.Fatalf("set up with view %q", s.View())
	}
}

// An action's payload is the caller's: changing it afterwards changes nothing.
func TestAChoicesPayloadIsNotShared(t *testing.T) {
	idx := []int{1}
	sel := []int{1}
	s := Apply(New(), ChartsSetUp{Slots: slotsAt(t)})
	s = Apply(s, AspectsChosen{Policy: recipe.AspectPolicy{Explicit: true, Indices: idx}})
	s = Apply(s, BodiesChosen{Policy: recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: sel}})
	idx[0], sel[0] = 9, 9
	if s.Lens().Aspects.Indices[0] != 1 || s.Lens().Objects.Selection[0] != 1 {
		t.Fatal("the sitting shares an action's slice")
	}
}

// A ticked set holding a name its line cannot carry (two entries share it, it
// holds a comma, or a space at an end) is no choice the session keeps: no
// line, and the sitting names it; a set of names that are their own writes
// the line again.
func TestANameTheLineCannotCarryKeepsNoLine(t *testing.T) {
	objects := aspect.Registry{
		{Object: aspect.Object{Number: 1, Name: "Sun"}},
		{Object: aspect.Object{Number: 2, Name: "Titan"}},
		{Object: aspect.Object{Number: 3, Name: "Titan"}},
		{Object: aspect.Object{Number: 4, Name: "Mercury, old"}},
		{Object: aspect.Object{Number: 5, Name: " Ceres"}},
	}
	aspects := aspect.NewAspectRegistry([]aspect.RegistryAspect{
		{Kind: aspect.AspectKind{Index: 1, Name: "Conjunction", Abbrev: "Con"}, Orb: 7},
		{Kind: aspect.AspectKind{Index: 2, Name: "Conjunction", Abbrev: "Opp"}, Orb: 7},
		{Kind: aspect.AspectKind{Index: 3, Name: "Square", Abbrev: "Squ"}, Orb: 7},
		{Kind: aspect.AspectKind{Index: 4, Name: "Sex,tile", Abbrev: "Sex"}, Orb: 7},
		{Kind: aspect.AspectKind{Index: 5, Name: "Trine ", Abbrev: "Tri"}, Orb: 7},
	})
	lens := question.Hellenistic
	lens.Registry, lens.AspectRegistry = objects, aspects
	s := Apply(New(), ChartsSetUp{Slots: slotsAt(t), Lens: lens, DrawnKept: []string{"Zork"}, AspectsKept: []string{"Quux"}})
	for _, c := range []struct {
		idx  []int
		name string
	}{{[]int{1, 2}, "Conjunction"}, {[]int{2, 3}, "Conjunction"}, {[]int{3, 4}, "Sex,tile"}, {[]int{5}, "Trine "}} {
		s = Apply(s, AspectsChosen{Policy: recipe.AspectPolicy{Explicit: true, Indices: c.idx}})
		if out := s.ToWrite(store.Session{}); out.Aspects != nil || s.AspectsNotKept() != c.name {
			t.Errorf("aspects %v ticked: written %q, not kept %q", c.idx, out.Aspects, s.AspectsNotKept())
		}
	}
	for _, c := range []struct {
		sel  []int
		name string
	}{{[]int{1, 2}, "Titan"}, {[]int{3}, "Titan"}, {[]int{1, 4}, "Mercury, old"}, {[]int{5}, " Ceres"}} {
		s = Apply(s, BodiesChosen{Policy: recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: c.sel}})
		if out := s.ToWrite(store.Session{}); out.Drawn != nil || s.BodiesNotKept() != c.name {
			t.Errorf("bodies %v ticked: written %q, not kept %q", c.sel, out.Drawn, s.BodiesNotKept())
		}
	}
	s = Apply(s, AspectsChosen{Policy: recipe.AspectPolicy{Explicit: true, Indices: []int{3}}})
	s = Apply(s, BodiesChosen{Policy: recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{1}}})
	out := s.ToWrite(store.Session{})
	if !slices.Equal(out.Aspects, []string{"Square", "Quux"}) || !slices.Equal(out.Drawn, []string{"Sun", "Zork"}) || s.AspectsNotKept() != "" || s.BodiesNotKept() != "" {
		t.Errorf("own names: aspects %q, drawn %q", out.Aspects, out.Drawn)
	}
}

// The Restore row drops the session's choice of bodies whole: the default
// bodies, and the names kept from its `drawn:` line go too.
func TestDefaultBodiesDropTheKeptNames(t *testing.T) {
	lens := question.Hellenistic
	lens.Registry, lens.AspectRegistry = registry()
	lens.Objects = recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{1}, Nodes: recipe.NodesTrue}
	s := Apply(New(), ChartsSetUp{Slots: slotsAt(t), Lens: lens, DrawnKept: []string{"Zork"}})
	s = Apply(s, DefaultBodies{})
	if out := s.ToWrite(store.Session{}); out.Drawn != nil {
		t.Errorf("drawn %q after the Restore row", out.Drawn)
	}
	if got := s.Lens().Objects; got.Baseline != question.Hellenistic.Objects.Baseline || got.Nodes != recipe.NodesTrue {
		t.Errorf("objects %+v, want the defaults in the lens's form of the Nodes", got)
	}
}

// fileDefaults is a sitting whose settings file sets the aspects Conjunction
// and Opposition and the bodies Sun and Moon as the defaults, which the lens
// counts and draws; own says the session's lines were read.
func fileDefaults(t *testing.T, own bool, lens question.Lens, kept ...string) Sitting {
	t.Helper()
	objects, aspects := registry()
	lens.Registry, lens.AspectRegistry = objects, aspects
	def := Defaults{
		Aspects: recipe.AspectPolicy{Explicit: true, Indices: []int{1, 2}},
		Bodies:  recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{1, 2}},
	}
	if !own {
		lens.Aspects, lens.Objects = def.Aspects, def.Bodies
	}
	return Apply(New(), ChartsSetUp{Slots: slotsAt(t), Lens: lens, Defaults: def, AspectsOwn: own, BodiesOwn: own, DrawnKept: kept})
}

// A default the file sets is not the session's choice: a session that chose
// nothing writes no `aspects:` and no `drawn:`, even after a chooser was
// opened and closed on the default (a policy equal to the one in force makes
// no choice); the first real change is the choice (section 1 (a)).
func TestTheFilesDefaultsAreNotTheSessionsChoice(t *testing.T) {
	s := fileDefaults(t, false, question.Hellenistic)
	s = Apply(s, AspectsChosen{Policy: s.Lens().Aspects})
	s = Apply(s, BodiesChosen{Policy: s.Lens().Objects})
	if out := s.ToWrite(store.Session{}); out.Aspects != nil || out.Drawn != nil || s.AspectsOwn() || s.BodiesOwn() {
		t.Fatalf("a default was written as a choice: aspects %q drawn %q", out.Aspects, out.Drawn)
	}
	if !slices.Equal(s.Lens().Objects.Selected(), []int{1, 2}) || !slices.Equal(s.DefaultAspects().Selected(), []int{1, 2}) {
		t.Fatalf("the defaults are not in force: %+v, %+v", s.Lens().Objects, s.DefaultAspects())
	}
	s = Apply(s, AspectsChosen{Policy: recipe.AspectPolicy{Explicit: true, Indices: []int{2}}})
	s = Apply(s, BodiesChosen{Policy: recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{1}}})
	out := s.ToWrite(store.Session{})
	if !slices.Equal(out.Aspects, []string{"Opposition"}) || !slices.Equal(out.Drawn, []string{"Sun"}) || !s.AspectsOwn() || !s.BodiesOwn() {
		t.Fatalf("a change is the choice: aspects %q drawn %q", out.Aspects, out.Drawn)
	}
}

// The session's own lines beat the file's defaults (section 1 (b)): they are
// written, and the defaults stay what the file says.
func TestTheSessionsOwnLinesBeatTheFile(t *testing.T) {
	lens := question.Hellenistic
	lens.Aspects = recipe.AspectPolicy{Explicit: true, Indices: []int{2}}
	lens.Objects = recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{1}}
	s := fileDefaults(t, true, lens)
	out := s.ToWrite(store.Session{})
	if !slices.Equal(out.Aspects, []string{"Opposition"}) || !slices.Equal(out.Drawn, []string{"Sun"}) {
		t.Fatalf("the session's own lines: aspects %q drawn %q", out.Aspects, out.Drawn)
	}
	if !slices.Equal(s.DefaultBodies().Selected(), []int{1, 2}) {
		t.Fatalf("the file's bodies are not the default: %v", s.DefaultBodies().Selected())
	}
}

// The Restore row returns to the file's bodies, not the built-in ones, and
// leaves the session with no choice and no kept name (section 1 (c)); a
// default that `,cd` keeps changes the default and not the choice.
func TestRestoreIsTheSittingsDefaultBodies(t *testing.T) {
	lens := question.Hellenistic
	lens.Objects = recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{3}, Nodes: recipe.NodesTrue}
	s := fileDefaults(t, true, lens, "Zork")
	s = Apply(s, DefaultBodies{})
	got := s.Lens().Objects
	if got.Baseline != recipe.Explicit || !slices.Equal(got.Selected(), []int{1, 2}) || got.Nodes != recipe.NodesTrue {
		t.Fatalf("after Restore: %+v", got)
	}
	if out := s.ToWrite(store.Session{}); out.Drawn != nil || s.BodiesOwn() {
		t.Fatalf("a choice stayed after Restore: %q", out.Drawn)
	}
	// An empty ticked set falls back to the same default.
	s = Apply(s, BodiesChosen{Policy: recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{3}}})
	s = Apply(s, BodiesChosen{Policy: recipe.ObjectPolicy{Baseline: recipe.Explicit}})
	if got := s.Lens().Objects.Selected(); !slices.Equal(got, []int{1, 2}) {
		t.Fatalf("nothing ticked drew %v, want the file's bodies", got)
	}
	// Kept: the defaults change, the flags do not.
	keep := recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{3}}
	aspects := recipe.AspectPolicy{Explicit: true, Indices: []int{1}}
	own := s.BodiesOwn()
	s = Apply(s, DefaultsKept{Aspects: &aspects, Bodies: &keep})
	if !slices.Equal(s.DefaultBodies().Selected(), []int{3}) || !slices.Equal(s.DefaultAspects().Selected(), []int{1}) || s.BodiesOwn() != own {
		t.Fatalf("kept: bodies %v aspects %v own %v", s.DefaultBodies().Selected(), s.DefaultAspects().Selected(), s.BodiesOwn())
	}
	keep.Selection[0] = 9
	if s.DefaultBodies().Selected()[0] != 3 {
		t.Fatal("the sitting shares the kept policy")
	}
}

// OpenFrames and FramesKept (section 2): for each anchored chart with a file,
// the fields its record lacks, shown as they are; Now and a chart with no file
// have none; a field the record holds is not changed.
func TestFramesKeptFillsOnlyWhatTheOpenChartsLack(t *testing.T) {
	lens := question.Hellenistic
	lens.Houses, lens.Zodiac, lens.Objects.Nodes = recipe.Koch, recipe.Lahiri, recipe.NodesTrue
	have := store.FrameRecord{File: "anna.as", When: born, Houses: recipe.Porphyry, HasHouses: true, From: store.FrameFromChosen}
	s := Apply(New(), ChartsSetUp{Slots: slotsAt(t), Lens: lens, Frames: []store.FrameRecord{have}})
	s = Apply(s, ChartOpened{Chart: chartFile("anna", born), Sitting: s.ID()})
	s = Apply(s, ChartOpened{Chart: chartFile("ben", born), Sitting: s.ID()})
	s = Apply(s, ChartSaved{Chart: store.SessionChart{ID: "x", Name: "x", When: born, Place: berlin}, Sitting: s.ID()})
	open := s.OpenFrames()
	if len(open) != 2 {
		t.Fatalf("records for %+v, want the two chart files only", open)
	}
	s = Apply(s, FramesKept{Open: open})
	byFile := map[string]store.FrameRecord{}
	for _, r := range frames(t, s) {
		if r.Floating {
			t.Fatalf("Now has a record: %+v", r)
		}
		byFile[r.File] = r
	}
	anna, ben := byFile["anna.as"], byFile["ben.as"]
	if anna.Houses != recipe.Porphyry || !anna.HasZodiac || anna.Zodiac != recipe.Lahiri.RecordName() || !anna.HasNodes || anna.Nodes != recipe.NodesTrue {
		t.Errorf("anna: houses kept, zodiac and Nodes added: %+v", anna)
	}
	if !ben.HasHouses || ben.Houses != recipe.Koch || ben.Zodiac != recipe.Lahiri.RecordName() || !ben.HasNodes || ben.Nodes != recipe.NodesTrue {
		t.Errorf("ben: all three recorded as shown: %+v", ben)
	}
	if again := s.OpenFrames(); len(again) != 0 {
		t.Errorf("a second keep has nothing to add: %+v", again)
	}
}
