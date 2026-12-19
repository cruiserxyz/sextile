package sitting

import (
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/store"
)

// The rule of each chart's own lens (old ui/house_frames.go ownHouses,
// ownZodiac, node_frames.go ownNodes): its session record when it was made for
// this chart's moment, else what its file says, else the sitting's lens.

var birth = time.Date(1995, 9, 23, 16, 0, 0, 0, time.UTC)

// framed is a sitting with one open chart read from anna.as, under the
// Hellenistic lens (Whole Sign, tropical, the mean Nodes), holding frames.
func framed(t *testing.T, frames ...store.FrameRecord) (Sitting, *store.Slot) {
	t.Helper()
	return framedClock(t, store.ChartClock{}, frames...)
}

// framedClock is framed with the clock Astrolog read from the chart's file.
func framedClock(t *testing.T, clock store.ChartClock, frames ...store.FrameRecord) (Sitting, *store.Slot) {
	t.Helper()
	slots := slotsAt(t)
	chart := store.SessionChart{ID: "anna", Name: "Anna", When: birth, Place: berlin, Clock: clock, Source: store.ChartSource{Kind: store.ChartKindFile, File: "copy/anna.as"}}
	if err := slots.AddAnchored(chart, birth, berlin); err != nil {
		t.Fatal(err)
	}
	s := Apply(New(), ChartsSetUp{Slots: slots, Lens: question.Hellenistic, Frames: frames})
	return s, s.Slots().All()[0]
}

func annaRecord(set func(*store.FrameRecord)) store.FrameRecord {
	r := store.FrameRecord{File: "anna.as", When: birth, From: store.FrameFromChosen}
	set(&r)
	return r
}

func read(s Sitting, r question.PickedChart) Sitting {
	return Apply(s, FileRead{File: "anna.as", Read: r, Sitting: s.ID()})
}

func TestARecordBeatsTheFileBeatsTheDefault(t *testing.T) {
	s, slot := framed(t)
	if got := s.OwnLens(slot).Houses; got != recipe.WholeSign {
		t.Fatalf("no record, no read: %v, want the sitting's Whole Sign", got)
	}
	s = read(s, question.PickedChart{When: birth, Houses: recipe.Koch, HasHouses: true})
	if l := s.OwnLens(slot); l.Houses != recipe.Koch || l.HousesChosen {
		t.Fatalf("the file names Koch: %v chosen %v, want Koch, not chosen", l.Houses, l.HousesChosen)
	}
	s, slot = framed(t, annaRecord(func(r *store.FrameRecord) { r.Houses, r.HasHouses = recipe.Equal, true }))
	s = read(s, question.PickedChart{When: birth, Houses: recipe.Koch, HasHouses: true})
	if l := s.OwnLens(slot); l.Houses != recipe.Equal || !l.HousesChosen {
		t.Fatalf("a record for Equal and a file for Koch: %v chosen %v, want the chosen Equal", l.Houses, l.HousesChosen)
	}
	if got := s.Lens().Houses; got != recipe.WholeSign {
		t.Errorf("an own lens changed the sitting's: %v", got)
	}
}

func TestARecordMadeForAnotherMomentIsIgnored(t *testing.T) {
	other := annaRecord(func(r *store.FrameRecord) { r.Houses, r.HasHouses = recipe.Equal, true })
	other.When = birth.Add(48 * time.Hour)
	s, slot := framed(t, other)
	if l := s.OwnLens(slot); l.Houses != recipe.WholeSign || l.HousesChosen {
		t.Errorf("a record for another moment was used: %v chosen %v", l.Houses, l.HousesChosen)
	}
	// The moment the file holds now is the chart's: a record rounded to the
	// minute still counts, one for the slot's old moment does not once the
	// file says otherwise.
	rounded := annaRecord(func(r *store.FrameRecord) { r.Houses, r.HasHouses = recipe.Equal, true })
	rounded.When = birth.Add(-20 * time.Second).Round(time.Minute)
	s, slot = framed(t, rounded)
	s = read(s, question.PickedChart{When: birth.Add(-20 * time.Second)})
	if l := s.OwnLens(slot); l.Houses != recipe.Equal {
		t.Errorf("a record rounded to the minute was not used: %v", l.Houses)
	}
	s = read(s, question.PickedChart{When: birth.Add(7 * 24 * time.Hour)})
	if l := s.OwnLens(slot); l.Houses != recipe.WholeSign {
		t.Errorf("a record made for the file's earlier moment was used: %v", l.Houses)
	}
}

func TestTheFloatingRecordAlwaysCounts(t *testing.T) {
	rec := store.FrameRecord{Floating: true, When: birth.Add(1000 * time.Hour), Houses: recipe.Koch, HasHouses: true, From: store.FrameFromChosen,
		Zodiac: recipe.Lahiri.RecordName(), HasZodiac: true, Nodes: recipe.NodesTrueNatural, HasNodes: true}
	s, _ := framed(t, rec)
	all := s.Slots().All()
	l := s.OwnLens(all[len(all)-1])
	if l.Houses != recipe.Koch || !l.HousesChosen || l.Zodiac != recipe.Lahiri || l.ZodiacChosen || l.Objects.Nodes != recipe.NodesTrueNatural {
		t.Errorf("Now's record: houses %v chosen %v, zodiac %v chosen %v, nodes %v", l.Houses, l.HousesChosen, l.Zodiac, l.ZodiacChosen, l.Objects.Nodes)
	}
}

func TestTheZodiacAndTheNodesFollowTheSameRule(t *testing.T) {
	s, slot := framed(t)
	s = read(s, question.PickedChart{When: birth, Nodes: recipe.NodesTrueNatural, NodesStated: true})
	if got := s.OwnLens(slot).Objects.Nodes; got != recipe.NodesTrueNatural {
		t.Errorf("the file states the true Node: %v", got)
	}
	rec := annaRecord(func(r *store.FrameRecord) {
		r.Zodiac, r.HasZodiac = recipe.Raman.RecordName(), true
		r.Nodes, r.HasNodes = recipe.NodesMeanNatural, true
	})
	s2, slot2 := framed(t, rec)
	s2 = read(s2, question.PickedChart{When: birth, Nodes: recipe.NodesTrueNatural, NodesStated: true})
	l := s2.OwnLens(slot2)
	if l.Zodiac != recipe.Raman || !l.ZodiacChosen || l.Objects.Nodes != recipe.NodesMeanNatural {
		t.Errorf("the record's zodiac %v chosen %v, nodes %v; want Raman chosen and the mean-south form over the file's", l.Zodiac, l.ZodiacChosen, l.Objects.Nodes)
	}
	// With no record the file's own zodiac stands over the default, unchosen.
	off, ok := astrolog.AyanamsaOffset(recipe.Lahiri)
	if !ok {
		t.Fatal("no offset for Lahiri")
	}
	s3, slot3 := framedClock(t, store.ChartClock{ZodiacSet: true, Zodiac: recipe.SiderealAt(off)})
	if l := s3.OwnLens(slot3); l.Zodiac != recipe.Lahiri || l.ZodiacChosen {
		t.Errorf("the file's zodiac: %v chosen %v, want Lahiri not chosen", l.Zodiac, l.ZodiacChosen)
	}
}

func TestARenameRekeysTheRecords(t *testing.T) {
	rec := annaRecord(func(r *store.FrameRecord) { r.Houses, r.HasHouses = recipe.Equal, true })
	rec.File = "pool/anna.as"
	s, slot := framed(t, rec)
	if l := s.OwnLens(slot); l.Houses != recipe.WholeSign {
		t.Fatalf("a record of another file counted: %v", l.Houses)
	}
	s = Apply(s, FramesRekeyed{From: "pool/anna.as", To: "anna.as"})
	if l := s.OwnLens(slot); l.Houses != recipe.Equal {
		t.Errorf("the record did not follow the file: %v", l.Houses)
	}
	// A record of the new name wins over the moved one.
	mine := annaRecord(func(r *store.FrameRecord) { r.Houses, r.HasHouses = recipe.Koch, true })
	s, slot = framed(t, rec, mine)
	s = Apply(s, FramesRekeyed{From: "pool/anna.as", To: "anna.as"})
	if l := s.OwnLens(slot); l.Houses != recipe.Koch {
		t.Errorf("the moved record beat the record of the new name: %v", l.Houses)
	}
}

func TestFramesAreOwnedByTheSitting(t *testing.T) {
	given := []store.FrameRecord{annaRecord(func(r *store.FrameRecord) { r.Houses, r.HasHouses = recipe.Equal, true })}
	s, slot := framed(t, given...)
	given[0].Houses = recipe.Koch
	if l := s.OwnLens(slot); l.Houses != recipe.Equal {
		t.Errorf("a change to the records an action carried reached the sitting: %v", l.Houses)
	}
	older := s
	_ = Apply(s, FramesRekeyed{From: "anna.as", To: "other.as"})
	_ = read(s, question.PickedChart{When: birth, Houses: recipe.Koch, HasHouses: true})
	if l := older.OwnLens(slot); l.Houses != recipe.Equal {
		t.Errorf("a later action changed an older sitting: %v", l.Houses)
	}
}

func TestTheCursorsLensFollowsTheCursor(t *testing.T) {
	s, _ := framed(t, annaRecord(func(r *store.FrameRecord) { r.Houses, r.HasHouses = recipe.Equal, true }))
	s = read(s, question.PickedChart{When: birth})
	s = Apply(s, CursorTo{Index: 0})
	if got := s.CursorLens().Houses; got != recipe.Equal {
		t.Errorf("on Anna the cursor's lens is %v, want her Equal", got)
	}
	s = Apply(s, CursorTo{Index: 1})
	if got := s.CursorLens().Houses; got != recipe.WholeSign {
		t.Errorf("on Now the cursor's lens is %v, want the sitting's Whole Sign", got)
	}
}

func TestAnUnreadableFileLeavesTheChartUnresolvedUntilReadOrChosen(t *testing.T) {
	s, _ := framed(t)
	s = Apply(s, FileUnreadable{File: "anna.as", Why: "refused", Sitting: s.ID()})
	if _, _, ok := Apply(s, CursorTo{Index: 1}).UnresolvedCursor(); ok {
		t.Fatalf("setup: the cursor is on Now, which is resolved")
	}
	s = Apply(s, CursorTo{Index: 0})
	if file, why, ok := s.UnresolvedCursor(); !ok || file != "anna.as" || why != "refused" {
		t.Fatalf("the unreadable chart is %q %q %v", file, why, ok)
	}
	if _, _, ok := Apply(s, FileUnreadable{File: "anna.as", Why: "late", Sitting: s.ID() + 1}).UnresolvedCursor(); !ok {
		t.Error("a failure under another consultation changed this one")
	}
	if _, _, ok := read(s, question.PickedChart{When: birth}).UnresolvedCursor(); ok {
		t.Error("a later successful read did not clear it")
	}
	chosen, _ := framed(t, annaRecord(func(r *store.FrameRecord) { r.Houses, r.HasHouses = recipe.Equal, true }))
	chosen = Apply(chosen, FileUnreadable{File: "anna.as", Why: "refused", Sitting: chosen.ID()})
	chosen = Apply(chosen, CursorTo{Index: 0})
	if _, _, ok := chosen.UnresolvedCursor(); ok {
		t.Error("a record naming the houses did not resolve it")
	}
}

// Keep as defaults leaves the zodiac of a chart whose file states a sidereal
// offset no named ayanamsa has: no record is made, and the chart is still
// cast in its file's own offset, not the sitting's zodiac. A named offset is
// recorded as the ayanamsa it is.
func TestKeepAsDefaultsLeavesAnUnnamedOffset(t *testing.T) {
	const unnamed = 1.2345
	if recipe.SiderealAt(unnamed).Named() {
		t.Fatalf("offset %v has a name; the test needs one that has none", unnamed)
	}
	s, slot := framedClock(t, store.ChartClock{ZodiacSet: true, Zodiac: recipe.SiderealAt(unnamed)})
	open := s.OpenFrames()
	for _, r := range open {
		if r.HasZodiac {
			t.Fatalf("a zodiac recorded for the unnamed offset: %+v", r)
		}
	}
	s = Apply(s, FramesKept{Open: open})
	if l := s.OwnLens(slot); l.ZodiacChosen {
		t.Errorf("after the keep the zodiac counts as chosen (%v): the sitting's would be sent over the file's offset", l.Zodiac)
	}

	off, ok := astrolog.AyanamsaOffset(recipe.Lahiri)
	if !ok {
		t.Fatal("no offset for Lahiri")
	}
	s2, _ := framedClock(t, store.ChartClock{ZodiacSet: true, Zodiac: recipe.SiderealAt(off)})
	open2 := s2.OpenFrames()
	if len(open2) != 1 || !open2[0].HasZodiac || open2[0].Zodiac != recipe.Lahiri.RecordName() {
		t.Errorf("a named offset: %+v, want Lahiri recorded", open2)
	}
}
