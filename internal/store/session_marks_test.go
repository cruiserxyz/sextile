package store

import (
	"slices"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

func marksSlots(t *testing.T) *Slots {
	t.Helper()
	place := location.PlaceInfo{Name: "Berlin", Country: "DE", TZ: "Europe/Berlin"}
	s, err := NewSlots(time.Date(2026, 5, 7, 12, 0, 0, 0, time.UTC), place)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.AddAnchored(SessionChart{}, time.Date(1990, 1, 1, 14, 0, 0, 0, time.UTC), place); err != nil {
		t.Fatal(err)
	}
	return s
}

// A mark is on the object's number: any object marks, the list comes back in
// number order whatever the order of marking, and the zero object is refused.
func TestMarksKeyOnTheNumber(t *testing.T) {
	s := marksSlots(t)
	star := aspect.Object{Number: 60, Name: "Algol"}
	for _, o := range []aspect.Object{star, objFortune, objSun} {
		if !s.MarkObject(0, o, true) {
			t.Fatalf("marking %v was refused", o)
		}
	}
	if got, want := s.SelectedObjects(0), []aspect.Object{objSun, objFortune, star}; !slices.Equal(got, want) {
		t.Errorf("SelectedObjects = %v, want %v (ascending number)", got, want)
	}
	if !s.ObjectSelected(0, 19) || s.ObjectSelected(1, 19) {
		t.Error("the Fortune mark is not on slot 0 alone")
	}
	if !s.MarkObject(0, objFortune, false) || s.ObjectSelected(0, 19) {
		t.Error("unmarking Fortune left it marked")
	}
	earth := aspect.Object{Number: 0, Name: "Earth"}
	if !s.MarkObject(0, earth, true) || !s.ObjectSelected(0, 0) {
		t.Error("Earth (number 0, named) was refused; only the zero Object is")
	}
	if got := s.SelectedObjects(0); len(got) == 0 || got[0] != earth {
		t.Errorf("Earth is not listed first: %v", got)
	}
	if s.MarkObject(0, aspect.Object{}, true) {
		t.Error("the zero object was accepted")
	}
}

// Kept names belong to their slot: they count as a selection, collapse a
// repeat, and stay out of the marked objects.
func TestKeptMarksFollowTheSlot(t *testing.T) {
	s := marksSlots(t)
	s.KeepMark(0, "sedna")
	s.KeepMark(0, "sedna")
	s.KeepMark(0, "eris")
	s.KeepMark(99, "ignored")
	if got := s.KeptMarks(0); !slices.Equal(got, []string{"sedna", "eris"}) {
		t.Fatalf("KeptMarks = %v, want [sedna eris] once each, in order", got)
	}
	if s.HasMarks(0) {
		t.Error("kept names reserve the marker column")
	}
	if len(s.SelectedObjects(0)) != 0 {
		t.Error("a kept name came back as a marked object")
	}
}
