package choosers

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/ui/menu"
	"github.com/cruiserxyz/sextile/pkg/aspect"
	"sort"
	"strings"
	"testing"
)

// Ported from play c4607bad internal/ui/aspect_modal_test.go.

func testRegistry() []aspect.RegistryAspect {
	return []aspect.RegistryAspect{
		{Kind: aspect.AspectKind{Index: 1, Name: "Conjunct", Abbrev: "Con"}, Angle: 0, Orb: 7, InForce: true},
		{Kind: aspect.AspectKind{Index: 2, Name: "Opposite", Abbrev: "Opp"}, Angle: 180, Orb: 7, InForce: true},
		{Kind: aspect.AspectKind{Index: 3, Name: "Square", Abbrev: "Squ"}, Angle: 90, Orb: 7, InForce: true},
		{Kind: aspect.AspectKind{Index: 4, Name: "Trine", Abbrev: "Tri"}, Angle: 120, Orb: 7, InForce: true},
		{Kind: aspect.AspectKind{Index: 5, Name: "Sextile", Abbrev: "Sex"}, Angle: 60, Orb: 6, InForce: true},
		{Kind: aspect.AspectKind{Index: 6, Name: "Inconjunct", Abbrev: "Inc"}, Angle: 150, Orb: 3},
		{Kind: aspect.AspectKind{Index: 7, Name: "SemiSextile", Abbrev: "SSx"}, Angle: 30, Orb: 3},
		{Kind: aspect.AspectKind{Index: 8, Name: "SemiSquare", Abbrev: "SSq"}, Angle: 45, Orb: 3},
		{Kind: aspect.AspectKind{Index: 9, Name: "SesquiQuadrate", Abbrev: "Ses"}, Angle: 135, Orb: 3},
		{Kind: aspect.AspectKind{Index: 10, Name: "Quintile", Abbrev: "Qui"}, Angle: 72, Orb: 2},
		{Kind: aspect.AspectKind{Index: 11, Name: "BiQuintile", Abbrev: "BQn"}, Angle: 144, Orb: 2},
		{Kind: aspect.AspectKind{Index: 13, Name: "Septile", Abbrev: "Sep"}, Angle: 51.43, Orb: 1},
	}
}

func ticked(st Aspects) []int {
	var out []int
	for n, on := range st.Selected {
		if on {
			out = append(out, n)
		}
	}
	sort.Ints(out)
	return out
}

func sameInts(a, b []int) bool {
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

func openTest(policy recipe.AspectPolicy) Aspects {
	return OpenAspects(testRegistry(), policy)
}

func TestGroupsAreDefinedByAngle(t *testing.T) {
	st := openTest(recipe.AspectPolicy{})

	want := map[aspect.Family][]int{
		aspect.FamilyPtolemaic: {1, 2, 3, 4, 5},
		aspect.FamilyMajor:     {1, 2, 3, 4, 5, 6, 7, 8, 9},
		aspect.FamilyHardMinor: {6, 7, 8, 9},
		aspect.FamilyHarmonic:  {10, 11, 13},
		aspect.FamilyAll:       {1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 13},
	}
	for f, exp := range want {
		got := st.FamilyMembers(f)
		if len(got) != len(exp) {
			t.Errorf("%s members = %v, want %v", f.Name(), got, exp)
			continue
		}
		for i := range got {
			if got[i] != exp[i] {
				t.Errorf("%s members = %v, want %v", f.Name(), got, exp)
				break
			}
		}
	}

	// Renaming every aspect must change no membership: the predicate reads
	// the angle, and a user's binary can rename aspects with -YAD.
	renamed := testRegistry()
	for i := range renamed {
		renamed[i].Kind.Name = "Renamed"
		renamed[i].Kind.Abbrev = "Rnm"
	}
	rst := OpenAspects(renamed, recipe.AspectPolicy{})
	for _, f := range aspect.Families() {
		a, b := st.FamilyMembers(f), rst.FamilyMembers(f)
		if len(a) != len(b) {
			t.Errorf("%s membership changed when every aspect was renamed", f.Name())
		}
	}
}

func TestGroupRowSurvivesEmptyMembership(t *testing.T) {
	onlyConjunction := []aspect.RegistryAspect{{Kind: aspect.AspectKind{Index: 1, Name: "Conjunct", Abbrev: "Con"}, Angle: 0, Orb: 7}}
	st := OpenAspects(onlyConjunction, recipe.AspectPolicy{})
	if got := len(st.FamilyMembers(aspect.FamilyHarmonic)); got != 0 {
		t.Fatalf("Harmonic has %d members in a conjunction-only registry", got)
	}
	rows := AspectFamilyRows(st, plainCfg, 60)
	if len(rows) != FamilyRows() {
		t.Fatalf("family block rendered %d rows, want %d", len(rows), FamilyRows())
	}
	if !strings.Contains(rows[3], "Harmonic") || !strings.Contains(rows[3], "(0)") {
		t.Errorf("empty family row = %q, want it present with a zero count", rows[3])
	}
}

func TestGroupTriStateAndToggle(t *testing.T) {
	st := openTest(recipe.AspectPolicy{Explicit: true, Indices: []int{1, 2, 3, 4, 5}})

	if got := st.FamilyState(aspect.FamilyPtolemaic); got != FamilyAll {
		t.Errorf("Ptolemaic = %v, want all-selected", got)
	}
	if got := st.FamilyState(aspect.FamilyMajor); got != FamilyPartial {
		t.Errorf("Major = %v, want partial (it is a superset of Ptolemaic)", got)
	}
	if got := st.FamilyState(aspect.FamilyHarmonic); got != FamilyNone {
		t.Errorf("Harmonic = %v, want none-selected", got)
	}

	// Not all selected -> select all.
	st.ToggleFamily(aspect.FamilyMajor)
	if got := st.FamilyState(aspect.FamilyMajor); got != FamilyAll {
		t.Errorf("after toggling a partial family it is %v, want all", got)
	}
	// All selected -> deselect all.
	st.ToggleFamily(aspect.FamilyMajor)
	if got := st.FamilyState(aspect.FamilyMajor); got != FamilyNone {
		t.Errorf("after toggling a full family it is %v, want none", got)
	}
	// Overlap is not a defect: Ptolemaic went with Major because it is a
	// subset, and that is what the tri-state marker exists to show.
	if got := st.FamilyState(aspect.FamilyPtolemaic); got != FamilyNone {
		t.Errorf("Ptolemaic = %v after Major was cleared, want none", got)
	}
}

func TestEmptySelectionComputesNoAspects(t *testing.T) {
	st := openTest(recipe.AspectPolicy{Explicit: true, Indices: []int{1, 2}})
	// All is PARTIAL here (two of twelve), so the first toggle selects every
	// member and only the second clears them. That is the rule and not an
	// accident: a partial group fills before it empties.
	st.ToggleFamily(aspect.FamilyAll)
	if got := st.FamilyState(aspect.FamilyAll); got != FamilyAll {
		t.Fatalf("toggling a partial All gave %v, want all-selected", got)
	}
	st.ToggleFamily(aspect.FamilyAll)
	p := st.Policy()
	if !p.Explicit {
		t.Fatal("an emptied selection is not Explicit; it would silently fall back to the host default")
	}
	if len(p.Selected()) != 0 {
		t.Errorf("selected = %v, want none", p.Selected())
	}
}

func TestModalTogglesStartNoCompute(t *testing.T) {
	st := openTest(recipe.AspectPolicy{})
	for _, msg := range []tea.KeyMsg{
		{Type: tea.KeyDown}, {Type: tea.KeyDown}, {Type: tea.KeySpace},
		{Type: tea.KeyRunes, Runes: []rune("squ")}, {Type: tea.KeySpace},
		{Type: tea.KeyBackspace}, {Type: tea.KeyUp},
	} {
		if out := st.Apply(tickAction(msg), msg, testListHeight); out.Confirmed {
			t.Fatalf("%v ended the modal", msg.Type)
		}
	}
	// Only a closing key hands a policy back.
	if out := st.Apply(tickAction(tea.KeyMsg{Type: tea.KeyEnter}), tea.KeyMsg{Type: tea.KeyEnter}, testListHeight); !out.Confirmed || out.Dismissed {
		t.Error("Enter did not confirm")
	}
}

// Enter and Esc both close keeping the ticks (the old switched-on rule); Esc
// says it was Esc, so the caller can leave an untouched set alone.
func TestEnterAndEscBothKeepTheTicks(t *testing.T) {
	entry := recipe.AspectPolicy{Explicit: true, Indices: []int{1, 2, 3, 4, 5}}
	st := openTest(entry)
	st.ToggleFamily(aspect.FamilyHarmonic)
	st.ToggleAt(0)
	for _, k := range []tea.KeyMsg{{Type: tea.KeyEsc}, {Type: tea.KeyEnter}} {
		out := st.Apply(tickAction(k), k, testListHeight)
		if !out.Confirmed || out.Dismissed != (k.Type == tea.KeyEsc) {
			t.Fatalf("%v: %+v", k.Type, out)
		}
		if len(out.Policy.Selected()) == len(entry.Selected()) {
			t.Errorf("%v handed back the entry policy; the edits were lost", k.Type)
		}
	}
}

var testListHeight = AspectListHeight(40, "")

func TestUnknownAspectsAreStillSelectable(t *testing.T) {
	st := openTest(recipe.AspectPolicy{Explicit: true})
	found := false
	for i, r := range st.Matches {
		if r.Kind.Index != 13 {
			continue
		}
		found = true
		st.ToggleAt(FamilyRows() + i)
	}
	if !found {
		t.Fatal("the septile is not in the list at all")
	}
	for _, n := range st.Policy().Selected() {
		if n == 13 {
			return
		}
	}
	t.Error("the septile was selectable but never reached the policy")
}

func TestZeroOrbAspectsAreDistinguished(t *testing.T) {
	reg := testRegistry()
	reg[4].Orb = 0 // the host's astrolog.as disabled the sextile
	st := OpenAspects(reg, recipe.AspectPolicy{})

	if st.Selected[5] {
		t.Error("a zero-orb aspect was seeded as selected; it cannot produce a row")
	}
	for _, width := range []int{54, 60} {
		row := menu.Row(AspectRow(st, plainCfg, reg[4], false, width), plainCfg, width)
		if !strings.Contains(row, "[-]") {
			t.Errorf("width %d: zero-orb row = %q, want the unavailable marker", width, row)
		}
		live := menu.Row(AspectRow(st, plainCfg, reg[3], false, width), plainCfg, width)
		if strings.Contains(live, "[-]") {
			t.Errorf("width %d: a counting aspect was marked unavailable: %q", width, live)
		}
	}

	// The half a marker cannot deliver: selecting
	// it must not REPORT SUCCESS. A `-` row that still ticks is worse than an
	// unmarked one — the chooser then names a set Astrolog will silently omit
	// from, and every other row of this contract passes while it does.

	// Individually, from the list.
	for i, r := range st.Matches {
		if r.Kind.Index == 5 {
			st.ToggleAt(FamilyRows() + i)
		}
	}
	if st.Selected[5] {
		t.Error("Space on a zero-orb row ticked it")
	}

	// Through the family row that contains it. Ptolemaic is Con/Opp/Squ/Tri
	// plus this sextile, so "select all" is the path that used to sweep it in
	// without the operator ever putting a cursor on it.
	st.ToggleFamily(aspect.FamilyPtolemaic) // full -> empty
	if got := st.FamilyState(aspect.FamilyPtolemaic); got != FamilyNone {
		t.Fatalf("Ptolemaic = %v after clearing it, want none", got)
	}
	st.ToggleFamily(aspect.FamilyPtolemaic) // empty -> full
	if st.Selected[5] {
		t.Error("selecting the family swept the zero-orb aspect in")
	}
	if got := st.FamilyState(aspect.FamilyPtolemaic); got != FamilyAll {
		t.Errorf("Ptolemaic = %v after select-all, want all — a family holding one member that cannot be ticked would fill forever and never empty", got)
	}

	// And it reaches no policy by any route, including an entry policy that
	// still names it from a session where its orb was not yet zero.
	for _, n := range st.Policy().Selected() {
		if n == 5 {
			t.Error("a zero-orb aspect reached the policy; the chart will omit it and the chooser says it is on")
		}
	}
	stale := OpenAspects(reg, recipe.AspectPolicy{Explicit: true, Indices: []int{1, 5}})
	for _, n := range stale.Policy().Selected() {
		if n == 5 {
			t.Error("a stale explicit policy carried the zero-orb aspect back into a confirmed set")
		}
	}
}

func TestFilteredFamilyRowAgreesWithItsGlyph(t *testing.T) {
	// Square (3) selected, SemiSquare (8) and SesquiQuadrate (9) not. All
	// three match "squ"; nothing else in the fixture does.
	st := openTest(recipe.AspectPolicy{Explicit: true, Indices: []int{3}})
	st.FilterText = "squ"
	st.Refilter()

	if got := len(st.Matches); got != 3 {
		t.Fatalf("filter matched %d rows, want Square, SemiSquare and SesquiQuadrate", got)
	}

	// Ptolemaic's only visible member is Square, and Square is selected, so
	// the row is ALL of what it can currently speak for.
	if got := st.FamilyState(aspect.FamilyPtolemaic); got != FamilyAll {
		t.Errorf("Ptolemaic = %v with its one visible member selected, want all", got)
	}
	rows := AspectFamilyRows(st, plainCfg, 60)
	if !strings.Contains(rows[0], "[● ]") || !strings.Contains(rows[0], "(1)") {
		t.Errorf("Ptolemaic row = %q, want a full glyph and a count of 1 — both over the same set", rows[0])
	}

	// And the toggle acts on what the row speaks for. Clearing it must not
	// reach Conjunct, Opposite or Trine, which the operator cannot see.
	st.ToggleFamily(aspect.FamilyPtolemaic)
	if st.Selected[3] {
		t.Error("clearing the family left its one visible member selected")
	}

	st.FilterText = ""
	st.Refilter()
	st.Selected = map[int]bool{}
	st.FilterText = "squ"
	st.Refilter()
	st.ToggleFamily(aspect.FamilyPtolemaic)
	for _, n := range []int{1, 2, 4, 5} {
		if st.Selected[n] {
			t.Errorf("filling a filtered family reached index %d, which is not on screen", n)
		}
	}
	if !st.Selected[3] {
		t.Error("filling a filtered family did not reach its one visible member")
	}
}
