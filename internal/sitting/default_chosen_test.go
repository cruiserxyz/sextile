package sitting

import (
	"maps"
	"testing"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/store"
)

// A default changed from the settings popup (decision 0086): the charts that
// are open keep what they show, a chart opened afterwards takes the default.

// defaultsWorld is a sitting in Whole Sign with: anna.as read, stating no
// houses; ben.as read, with a houses record Equal; cara.as read, stating Koch;
// dora.as not read; x, a chart with no file; and Now.
func defaultsWorld(t *testing.T) Sitting {
	t.Helper()
	lens := question.Hellenistic
	lens.Houses = recipe.WholeSign
	ben := store.FrameRecord{File: "ben.as", When: born, Houses: recipe.Equal, HasHouses: true, From: store.FrameFromChosen}
	s := Apply(New(), ChartsSetUp{Slots: slotsAt(t), Lens: lens, Frames: []store.FrameRecord{ben}})
	for _, n := range []string{"anna", "ben", "cara", "dora"} {
		s = Apply(s, ChartOpened{Chart: chartFile(n, born), Sitting: s.ID()})
	}
	s = Apply(s, FileRead{File: "anna.as", Read: question.PickedChart{When: born}, Sitting: s.ID()})
	s = Apply(s, FileRead{File: "ben.as", Read: question.PickedChart{When: born}, Sitting: s.ID()})
	s = Apply(s, FileRead{File: "cara.as", Read: question.PickedChart{When: born, Houses: recipe.Koch, HasHouses: true}, Sitting: s.ID()})
	return Apply(s, ChartSaved{Chart: store.SessionChart{ID: "x", Name: "x", When: born, Place: berlin}, Sitting: s.ID()})
}

// slotNamed is the open chart called name; "Now" is the floating chart.
func slotNamed(t *testing.T, s Sitting, name string) *store.Slot {
	t.Helper()
	for _, sl := range s.Slots().All() {
		if sl.Floating && name == "Now" || !sl.Floating && sl.Chart.Name == name {
			return sl
		}
	}
	t.Fatalf("no chart %q", name)
	return nil
}

func housesOf(t *testing.T, s Sitting, name string) recipe.HouseSystem {
	t.Helper()
	return s.OwnLens(slotNamed(t, s, name)).Houses
}

func TestADefaultHoldsTheOpenChartsAndReachesTheNextOne(t *testing.T) {
	s := defaultsWorld(t)
	held := s.Held(FramesHeld{Houses: true})
	if len(held) != 1 || held[0].File != "anna.as" || !held[0].HasHouses || held[0].Houses != recipe.WholeSign || held[0].HasZodiac || held[0].HasNodes {
		t.Fatalf("the hold is %+v, want anna's houses only", held)
	}
	s = Apply(s, FramesHeld{Houses: true})
	placidus := recipe.Placidus
	s = Apply(s, DefaultChosen{Houses: &placidus})
	for name, want := range map[string]recipe.HouseSystem{
		"anna": recipe.WholeSign, "x": recipe.WholeSign, "ben": recipe.Equal, "cara": recipe.Koch, "Now": recipe.Placidus,
	} {
		if got := housesOf(t, s, name); got != want {
			t.Errorf("%s shows %v, want %v", name, got, want)
		}
	}
	written := frames(t, s)
	for _, r := range written {
		switch {
		case r.Floating:
			t.Errorf("Now was held: %+v", r)
		case r.File == "dora.as":
			t.Errorf("a chart file not read was held: %+v", r)
		case r.File == "cara.as":
			t.Errorf("a chart whose file states its houses was held: %+v", r)
		}
	}
	s = Apply(s, ChartOpened{Chart: chartFile("eve", born), Sitting: s.ID()})
	s = Apply(s, FileRead{File: "eve.as", Read: question.PickedChart{When: born}, Sitting: s.ID()})
	if got := housesOf(t, s, "eve"); got != recipe.Placidus {
		t.Errorf("a chart opened after the change shows %v, want Placidus", got)
	}

	// the restart: the written frames and the new default
	lens := question.Hellenistic
	lens.Houses = recipe.Placidus
	r := Apply(New(), ChartsSetUp{Slots: slotsAt(t), Lens: lens, Frames: written})
	r = Apply(r, ChartOpened{Chart: chartFile("anna", born), Sitting: r.ID()})
	r = Apply(r, FileRead{File: "anna.as", Read: question.PickedChart{When: born}, Sitting: r.ID()})
	if got := housesOf(t, r, "anna"); got != recipe.WholeSign {
		t.Errorf("after a restart anna shows %v, want the Whole Sign she showed", got)
	}

	// removed and opened again, anna keeps her hold
	i := -1
	for j, sl := range s.Slots().All() {
		if sl.Chart.Name == "anna" {
			i = j
		}
	}
	s = Apply(s, ChartRemoved{Index: i, Chart: chartFile("anna", born), Sitting: s.ID()})
	s = Apply(s, ChartOpened{Chart: chartFile("anna", born), Sitting: s.ID()})
	s = Apply(s, FileRead{File: "anna.as", Read: question.PickedChart{When: born}, Sitting: s.ID()})
	if got := housesOf(t, s, "anna"); got != recipe.WholeSign {
		t.Errorf("anna opened again shows %v, want her held Whole Sign", got)
	}
}

// A file with a sidereal offset no named ayanamsa has states its zodiac: it
// is not held, and its zodiac is not counted as chosen.
func TestAFilesUnnamedOffsetIsNotHeld(t *testing.T) {
	s := Apply(New(), ChartsSetUp{Slots: slotsAt(t), Lens: question.Hellenistic})
	odd := chartFile("odd", born)
	odd.Clock.ZodiacSet, odd.Clock.Zodiac = true, recipe.SiderealAt(1.2345)
	s = Apply(s, ChartOpened{Chart: odd, Sitting: s.ID()})
	s = Apply(s, FileRead{File: "odd.as", Read: question.PickedChart{When: born}, Sitting: s.ID()})
	if held := s.Held(FramesHeld{Zodiac: true}); len(held) != 0 {
		t.Fatalf("a file stating its own offset was held: %+v", held)
	}
	s = Apply(s, FramesHeld{Zodiac: true})
	if s.OwnLens(slotNamed(t, s, "odd")).ZodiacChosen {
		t.Error("the file's zodiac is counted as chosen")
	}
}

// Aspects: a session with no choice of its own follows the new default; one
// with its own keeps it, and only its default changes.
func TestANewAspectsDefaultFollowsOnlyWithoutAnOwnChoice(t *testing.T) {
	next := recipe.AspectPolicy{Explicit: true, Indices: []int{3}}
	for _, own := range []bool{false, true} {
		s := fileDefaults(t, own, question.Hellenistic)
		before := s.Lens().Aspects
		s = Apply(s, DefaultChosen{Aspects: &next})
		got := s.Lens().Aspects
		switch {
		case !own && !aspectsEqual(got, next):
			t.Errorf("with no own choice the lens counts %+v, want %+v", got, next)
		case own && !aspectsEqual(got, before):
			t.Errorf("an own choice was replaced: %+v, was %+v", got, before)
		}
		if !aspectsEqual(s.DefaultAspects(), next) {
			t.Errorf("own %v: the default is %+v, want %+v", own, s.DefaultAspects(), next)
		}
	}
}

// Bodies the same; a session whose own names left nothing to draw draws the
// default, so it follows, and keeps its names.
func TestANewBodiesDefaultFollowsOnlyWithoutAnOwnChoice(t *testing.T) {
	next := recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{5}}
	for _, own := range []bool{false, true} {
		s := fileDefaults(t, own, question.Hellenistic)
		before := s.Lens().Objects
		s = Apply(s, DefaultChosen{Bodies: &next})
		got := s.Lens().Objects
		if !own && !sameMembers(got.Selection, next.Selection) || own && !sameMembers(got.Selection, before.Selection) {
			t.Errorf("own %v: the lens draws %v, was %v", own, got.Selection, before.Selection)
		}
	}
	s := fileDefaults(t, true, question.Hellenistic, "Vesta")
	s.bodiesDefaulted = true
	s = Apply(s, DefaultChosen{Bodies: &next})
	if !sameMembers(s.Lens().Objects.Selection, next.Selection) || len(s.drawnKept) != 1 {
		t.Errorf("a defaulted session: draws %v, kept %v", s.Lens().Objects.Selection, s.drawnKept)
	}
	// the zero policy: the file sets none, the built-in set is drawn
	s = Apply(fileDefaults(t, false, question.Hellenistic), DefaultChosen{Bodies: &recipe.ObjectPolicy{}})
	builtIn := question.Hellenistic.Objects
	builtIn.Nodes = s.Lens().Objects.Nodes
	if got := s.Lens().Objects; s.DefaultBodiesSet() || got.Baseline != builtIn.Baseline ||
		!sameMembers(got.Selection, builtIn.Selection) || !maps.Equal(got.Add, builtIn.Add) || !maps.Equal(got.Remove, builtIn.Remove) {
		t.Errorf("the zero policy: set %v, draws %+v, want the built-in set %+v", s.DefaultBodiesSet(), got, builtIn)
	}
	if len(builtIn.Add) == 0 {
		t.Error("the built-in set adds nothing: the comparison above proves nothing")
	}
}

// DefaultChosen alone, with no FramesHeld before it, holds too.
func TestADefaultAloneHolds(t *testing.T) {
	s := defaultsWorld(t)
	placidus := recipe.Placidus
	s = Apply(s, DefaultChosen{Houses: &placidus})
	if got := housesOf(t, s, "anna"); got != recipe.WholeSign {
		t.Errorf("anna shows %v, want Whole Sign", got)
	}
}

func aspectsEqual(a, b recipe.AspectPolicy) bool {
	return a.Explicit == b.Explicit && sameMembers(a.Indices, b.Indices)
}

func sameMembers(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
