package choosers

import (
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/pkg/aspect"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// Ported from play c4607bad internal/ui/body_modal_test.go.

func testObjectRegistry() []aspect.RegistryObject {
	return []aspect.RegistryObject{
		{Object: aspect.Object{Number: 0, Name: "Earth"}},
		{Object: aspect.Object{Number: 1, Name: "Sun"}},
		{Object: aspect.Object{Number: 2, Name: "Moon"}},
		{Object: aspect.Object{Number: 3, Name: "Mercury"}},
		{Object: aspect.Object{Number: 4, Name: "Venus"}},
		{Object: aspect.Object{Number: 10, Name: "Pluto"}},
		{Object: aspect.Object{Number: 12, Name: "Ceres"}},
		{Object: aspect.Object{Number: 16, Name: "North Node"}},
		{Object: aspect.Object{Number: 84, Name: "Sirius"}, Star: true},
		{Object: aspect.Object{Number: 133, Name: "Great Attr."}, Star: true},
	}
}

func openBodyTest(policy recipe.ObjectPolicy, lensDefault []int) Body {
	return Open(testObjectRegistry(), policy, lensDefault)
}

func TestBodySelectorSeedsFromTheLensNotTheRegistry(t *testing.T) {
	st := openBodyTest(recipe.ObjectPolicy{Baseline: recipe.AstrologDefault}, []int{1, 2, 4})
	on := ticksOn(st.Selected)
	if len(on) != 3 {
		t.Fatalf("seeded %d objects, want the lens's 3 — a registry-wide seed would silently widen the chart", len(on))
	}
	for _, n := range []int{1, 2, 4} {
		if !st.Selected[n] {
			t.Errorf("object %d is drawn by the lens and must open ticked", n)
		}
	}
	if st.Selected[133] {
		t.Error("a fixed star the lens does not draw must not open ticked")
	}
}

func TestUnnamedObjectsAreStillSelectable(t *testing.T) {
	st := openBodyTest(recipe.ObjectPolicy{Baseline: recipe.Explicit}, nil)

	var ceres, star int = -1, -1
	for i, o := range st.Matches {
		switch o.Number {
		case 12:
			ceres = i
		case 133:
			star = i
		}
	}
	if ceres < 0 || star < 0 {
		t.Fatal("Ceres and the fixed star must both be listed; a selector bounded by aspect.Object would show neither")
	}
	st.ToggleAt(GroupRows() + ceres)
	st.ToggleAt(GroupRows() + star)

	got := st.Policy().Selected()
	if !reflect.DeepEqual(got, []int{12, 133}) {
		t.Errorf("policy selection = %v, want [12 133] — by registry number, under the registry's own name", got)
	}
}

func TestBodyPolicyKeepsNodes(t *testing.T) {
	st := openBodyTest(recipe.ObjectPolicy{Baseline: recipe.AstrologDefault, Nodes: recipe.NodesTrue}, []int{1, 16})
	p := st.Policy()
	if p.Baseline != recipe.Explicit {
		t.Errorf("Baseline = %v, want Explicit", p.Baseline)
	}
	if p.Nodes != recipe.NodesTrue {
		t.Error("Nodes must survive the modal; it selects the true-node VARIANT of object 16, not which objects are drawn")
	}
}

func TestEmptyBodySelectionIsExplicit(t *testing.T) {
	st := openBodyTest(recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{1}}, nil)
	st.ToggleAt(0) // Earth is row 0 and is off; tick then untick to be sure
	st.Selected = map[int]bool{}
	p := st.Policy()
	if p.Baseline != recipe.Explicit {
		t.Fatal("an empty selection must stay Explicit — falling back to a delta baseline would silently redraw the lens default")
	}
	if len(p.Selected()) != 0 {
		t.Errorf("Selected() = %v, want empty", p.Selected())
	}
}

// --- filtering and the list ------------------------------------------------

func TestBodyFilterMatchesNameSubstring(t *testing.T) {
	st := openBodyTest(recipe.ObjectPolicy{Baseline: recipe.Explicit}, nil)
	st.AppendRunes([]rune("nod"))
	st.Refilter()
	if len(st.Matches) != 1 || st.Matches[0].Number != 16 {
		t.Fatalf("filter %q matched %v, want North Node alone", st.FilterText, st.Matches)
	}
}

func TestBodyFilterDoesNotDisturbSelection(t *testing.T) {
	st := openBodyTest(recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{1, 133}}, nil)
	before := ticksOn(st.Selected)

	st.AppendRunes([]rune("sun"))
	st.Refilter()
	if !slices.Equal(before, ticksOn(st.Selected)) {
		t.Error("filtering changed the selection")
	}
	if !st.Selected[133] {
		t.Error("an object hidden by the filter must stay ticked")
	}
	// ...and it is still in the confirmed policy, which is what actually
	// reaches the chart.
	if got := st.Policy().Selected(); !reflect.DeepEqual(got, []int{1, 133}) {
		t.Errorf("policy selection under a filter = %v, want [1 133]", got)
	}
}

func TestBodyToggleFollowsTheFilteredRow(t *testing.T) {
	st := openBodyTest(recipe.ObjectPolicy{Baseline: recipe.Explicit}, nil)
	st.AppendRunes([]rune("ceres"))
	st.Refilter()
	st.ToggleAt(GroupRows()) // the first list row, past the group rows
	if !st.Selected[12] {
		t.Errorf("toggling the only filtered row must tick Ceres (12); selected = %v", ticksOn(st.Selected))
	}
	if len(ticksOn(st.Selected)) != 1 {
		t.Errorf("exactly one object should be ticked, got %v", ticksOn(st.Selected))
	}
}

func TestBodyEmptyFilterIsSafe(t *testing.T) {
	st := openBodyTest(recipe.ObjectPolicy{Baseline: recipe.Explicit}, nil)
	st.AppendRunes([]rune("zzzz"))
	st.Refilter()
	st.ToggleAt(st.Cursor) // must not panic
	rows := ListRows(st, plainCfg, 40, 5)
	if len(rows) != 1 || !strings.Contains(rows[0], "no body of that name") {
		t.Errorf("rows = %v, want a single no-matches line", rows)
	}
}

// --- the tag bar -----------------------------------------------------------

func TestBodyTagBarNamesTheSelection(t *testing.T) {
	st := openBodyTest(recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{1, 2}}, nil)
	bar := TagBar(st, 80, plainCfg)
	want := "2 of 10 selected · ● all ◐ some ○ none"
	if bar != want {
		t.Errorf("tag bar = %q, want exactly %q (no names)", bar, want)
	}
}

func TestBodyTagBarSaysWhenEmpty(t *testing.T) {
	st := openBodyTest(recipe.ObjectPolicy{Baseline: recipe.Explicit}, nil)
	bar := TagBar(st, 80, plainCfg)
	if !strings.HasPrefix(bar, "0 of 10 selected · ● all ◐ some ○ none") {
		t.Errorf("tag bar = %q, want it to start `0 of 10 selected`", bar)
	}
	if strings.Contains(bar, "(none)") || strings.Contains(bar, "Enabled") {
		t.Errorf("tag bar = %q, the old `Enabled: (none)` text is gone", bar)
	}
}

func TestBodyTagBarNeverWraps(t *testing.T) {
	reg := make([]aspect.RegistryObject, 0, 40)
	sel := make([]int, 0, 40)
	for i := 0; i < 40; i++ {
		reg = append(reg, aspect.RegistryObject{Object: aspect.Object{Number: i, Name: "Object"}})
		sel = append(sel, i)
	}
	st := Open(reg, recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: sel}, nil)
	legend := "40 of 40 selected · ● all ◐ some ○ none"
	if bar := TagBar(st, ansi.StringWidth(legend), plainCfg); bar != legend {
		t.Errorf("tag bar = %q, want the legend alone %q", bar, legend)
	}
	for _, w := range []int{20, 30} {
		if bar := TagBar(st, w, plainCfg); strings.Contains(bar, "\n") || ansi.StringWidth(bar) > w || !strings.HasSuffix(bar, "…") {
			t.Errorf("width %d: tag bar = %q, want one line cut with …", w, bar)
		}
		if bar := TagBar(st, w, asciiCfg); ansi.StringWidth(bar) > w || !strings.HasSuffix(bar, "...") {
			t.Errorf("width %d: tag bar = %q, want one line cut with ...", w, bar)
		}
	}
}

func TestBodyTagBarCountFollowsGroupToggles(t *testing.T) {
	st := Open(groupsRegistry(), recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{1}}, nil)
	count := func(s Body) string {
		return strings.SplitN(TagBar(s, 200, plainCfg), " selected", 2)[0]
	}
	if got := count(st); got != "1 of 134" {
		t.Fatalf("count = %q, want 1 of 134", got)
	}
	st.ToggleAt(0) // Planets: ten members (Earth has its own row), Sun already ticked
	if got := count(st); got != "10 of 134" {
		t.Errorf("after ticking Planets count = %q, want 10 of 134 (9 newly ticked)", got)
	}
	st.ToggleAt(0)
	if got := count(st); got != "0 of 134" {
		t.Errorf("after unticking Planets count = %q, want 0 of 134", got)
	}
	st.ToggleAt(0)
	st.AppendRunes([]rune("hyg"))
	st.Refilter()
	if got := count(st); got != "10 of 134" {
		t.Errorf("a filter changed the count: %q", got)
	}
}

func TestBodyLegendMarksAreTheGroupRowMarks(t *testing.T) {
	legend := TagBar(openBodyTest(recipe.ObjectPolicy{Baseline: recipe.Explicit}, nil), 80, plainCfg)
	want := GroupMarkAll + " all " + GroupMarkSome + " some " + GroupMarkNone + " none"
	if !strings.Contains(legend, want) {
		t.Errorf("legend = %q, want %q", legend, want)
	}
	for _, c := range []struct {
		sel  []int
		mark string
	}{{nil, GroupMarkNone}, {[]int{1}, GroupMarkSome}} {
		st := Open(groupsRegistry(), recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: c.sel}, nil)
		row := PinnedGroupRows(st, plainCfg, 60)[0]
		if !strings.Contains(row, "["+c.mark+" ]") {
			t.Errorf("Planets row = %q, want mark %q", row, c.mark)
		}
	}
	all := make([]int, 0, 11)
	for i := 0; i <= 10; i++ {
		all = append(all, i)
	}
	st := Open(groupsRegistry(), recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: all}, nil)
	if row := PinnedGroupRows(st, plainCfg, 60)[0]; !strings.Contains(row, "["+GroupMarkAll+" ]") {
		t.Errorf("Planets row = %q, want mark %q", row, GroupMarkAll)
	}
}

// The Bodies list takes the one filter form (decisions 0085, 0098): the note
// on its top edge and no line while nothing is typed, then `Find: `.
func TestTheBodiesFilterLineBeginsWithFind(t *testing.T) {
	st := openBodyTest(recipe.ObjectPolicy{Baseline: recipe.Explicit}, nil)
	view := ansi.Strip(renderBodyModal(st, asciiCfg, 132, 40))
	if top, _, _ := strings.Cut(view, "\n"); !strings.Contains(top, dialog.TypeToFilter) || strings.Contains(view, "Find") {
		t.Errorf("with nothing typed the box is not the filter form:\n%s", view)
	}
	st.AppendRunes([]rune("su"))
	if view := ansi.Strip(renderBodyModal(st, asciiCfg, 132, 40)); !strings.Contains(view, " Find: su█") {
		t.Errorf("the Bodies filter line is not `Find: su`:\n%s", view)
	}
}

// --- the chassis is bound, not reimplemented ---------------------------

// groupsRegistry is a full 134-object registry with the names the group
// tests need (old ui/body_groups_test.go).
func groupsRegistry() []aspect.RegistryObject {
	named := map[int]string{0: "Earth", 1: "Sun", 2: "Moon", 10: "Pluto", 11: "Chiron", 12: "Ceres", 16: "North Node", 34: "Vulcan", 43: "Hygiea", 84: "Sirius"}
	reg := make([]aspect.RegistryObject, 0, 134)
	for i := 0; i <= 133; i++ {
		name, ok := named[i]
		if !ok {
			name = fmt.Sprintf("Obj%03d", i)
		}
		reg = append(reg, aspect.RegistryObject{Object: aspect.Object{Number: i, Name: name}, Star: i >= 84})
	}
	return reg
}

// The counter counts the rows the arrow keys walk, the Restore row among
// them: it never says the same on two rows.
func TestTheRestoreRowIsCounted(t *testing.T) {
	b := openBodyTest(recipe.ObjectPolicy{Baseline: recipe.AstrologDefault}, []int{1, 2, 4})
	seen := map[string]bool{}
	for b.Cursor = -1; b.Cursor < 3; b.Cursor++ {
		box := ansi.Strip(renderBodyModal(b, plainCfg, 100, 40))
		want := fmt.Sprintf("%d of %d", b.Cursor+2, b.TotalRows()+1)
		if !strings.Contains(box, want) || seen[want] {
			t.Errorf("cursor %d: no %q in the box's edge:\n%s", b.Cursor, want, box)
		}
		seen[want] = true
	}
}
