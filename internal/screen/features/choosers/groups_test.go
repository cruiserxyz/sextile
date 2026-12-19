package choosers

import (
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/pkg/aspect"
	"slices"
	"strings"
	"testing"
)

// Ported from play c4607bad internal/ui/chooser_groups_test.go.

func TestSevenGroups(t *testing.T) {
	want := []struct {
		name    string
		members []int
	}{
		{"Planets", seq(0, 10)},
		{"Angles", []int{22, 25, 28, 31}},
		{"Points", seq(16, 21)},
		{"House cusps", []int{23, 24, 26, 27, 29, 30, 32, 33}},
		{"Asteroids", append(seq(11, 15), seq(43, 51)...)},
		{"Uranians", seq(34, 42)},
		{"Other", seq(52, 133)},
	}
	if got := len(recipe.ObjectGroups); got != len(want) {
		t.Fatalf("%d groups, want %d", got, len(want))
	}
	for i, w := range want {
		if got := recipe.ObjectGroups[i].Name; got != w.name {
			t.Errorf("group %d is %q, want %q", i, got, w.name)
		}
		var members []int
		for n := 0; n <= 133; n++ {
			if recipe.ObjectGroupOf(n) == i {
				members = append(members, n)
			}
		}
		if !slices.Equal(members, w.members) {
			t.Errorf("%s holds %v, want %v", w.name, members, w.members)
		}
	}

	// The pinned rows follow that order.
	st := Open(groupsRegistry(), recipe.ObjectPolicy{Baseline: recipe.Explicit}, nil)
	if GroupRows() != len(want) {
		t.Fatalf("%d pinned group rows, want %d", GroupRows(), len(want))
	}
	for i, l := range PinnedGroupRows(st, plainBodyCfg(), 60) {
		if !strings.Contains(l, want[i].name) {
			t.Errorf("pinned row %d = %q, want %q", i, l, want[i].name)
		}
	}

	// Earth is in Planets' list, ticked only by its own row: the group's Space,
	// its mark and its two numbers leave it out.
	if _, ok := st.ObjectUnderCursor(); ok {
		t.Fatal("fixture: the cursor starts on a list row")
	}
	if i := listIndex(t, st, 0); st.Matches[i].Name != "Earth" {
		t.Fatalf("fixture: object 0 is %q", st.Matches[i].Name)
	}
	st.ToggleAt(0) // Planets
	if on := tickedNums(st); !slices.Equal(on, seq(1, 10)) {
		t.Errorf("Space on Planets ticked %v, want Sun to Pluto and not Earth", on)
	}
	if l := groupRow(t, st, "Planets"); !strings.Contains(l, "[● ]") || !strings.Contains(l, "(10/10)") {
		t.Errorf("Planets with ten ticked reads %q, want [● ] and (10/10)", l)
	}
	st.ToggleAt(GroupRows() + listIndex(t, st, 0)) // Earth's own row
	if !st.Selected[0] {
		t.Error("Earth's own row did not tick it")
	}
	if l := groupRow(t, st, "Planets"); !strings.Contains(l, "[● ]") || !strings.Contains(l, "(10/10)") {
		t.Errorf("Earth ticked changed Planets to %q, want [● ] and (10/10) as before", l)
	}
	st.ToggleAt(0) // all ticked: unticks the ten
	if on := tickedNums(st); !slices.Equal(on, []int{0}) {
		t.Errorf("Space on an all-ticked Planets left %v, want Earth alone (hers is her own row)", on)
	}
	if l := groupRow(t, st, "Planets"); !strings.Contains(l, "[○ ]") || !strings.Contains(l, "(0/10)") {
		t.Errorf("Planets with only Earth ticked reads %q, want [○ ] and (0/10)", l)
	}
}

func TestFilterByGroupName(t *testing.T) {
	st := Open(groupsRegistry(), recipe.ObjectPolicy{Baseline: recipe.Explicit}, nil)
	typeInto := func(st Body, q string) Body {
		st.AppendRunes([]rune(q))
		st.Refilter()
		return st
	}

	angles := typeInto(st, "angles")
	if got := numbersOf(angles.Matches); !slices.Equal(got, []int{22, 25, 28, 31}) {
		t.Errorf("angles lists %v, want the four angles", got)
	}
	if l := groupRow(t, angles, "Angles"); !strings.Contains(l, "(0/4)") {
		t.Errorf("with angles typed the group reads %q, want (0/4)", l)
	}

	planets := typeInto(st, "planets")
	if got := numbersOf(planets.Matches); !slices.Equal(got, seq(0, 10)) {
		t.Errorf("planets lists %v, want Earth to Pluto", got)
	}
	if l := groupRow(t, planets, "Planets"); !strings.Contains(l, "(0/10)") {
		t.Errorf("with planets typed the group reads %q, want (0/10)", l)
	}

	if sun := typeInto(st, "sun"); len(sun.Matches) == 0 || sun.Matches[0].Name != "Sun" {
		t.Errorf("sun lists %v, want Sun first", numbersOf(sun.Matches))
	}

	// A body's own name outranks its group's name, whatever the tiers say: here
	// "ast" is a prefix of the group Asteroids and only inside Pasta's name.
	reg := []aspect.RegistryObject{
		{Object: aspect.Object{Number: 1, Name: "Sun"}},
		{Object: aspect.Object{Number: 3, Name: "Pasta"}},
		{Object: aspect.Object{Number: 11, Name: "Chiron"}},
		{Object: aspect.Object{Number: 12, Name: "Ceres"}},
		{Object: aspect.Object{Number: 16, Name: "North Node"}},
	}
	own := Open(reg, recipe.ObjectPolicy{Baseline: recipe.Explicit}, nil)
	own = typeInto(own, "ast")
	if got := numbersOf(own.Matches); !slices.Equal(got, []int{3, 11, 12}) {
		t.Errorf("ast lists %v, want Pasta by its own name first, then the asteroids by their group", got)
	}

	// A group's name finds its members by the exact or prefix match only: `an`
	// is a prefix of Angles and merely inside Planets and Uranians, so those two
	// list nothing by their group (Vulcan is listed by its own name).
	an := typeInto(st, "an")
	if got := numbersOf(an.Matches); !slices.Equal(got, []int{34, 22, 25, 28, 31}) {
		t.Errorf("an lists %v, want Vulcan by its own name, then the four angles by their group", got)
	}
	// `e` is a prefix of no group: every row it lists has an e in its own name.
	e := typeInto(st, "e")
	if len(e.Matches) == 0 {
		t.Fatal("e lists nothing, even by an own name")
	}
	for _, o := range e.Matches {
		if !strings.Contains(strings.ToLower(o.Name), "e") {
			t.Errorf("e lists %s (%d) by its group %q, not by its own name", o.Name, o.Number, recipe.ObjectGroups[recipe.ObjectGroupOf(o.Number)].Name)
			break
		}
	}
}

func seq(from, to int) []int {
	var out []int
	for n := from; n <= to; n++ {
		out = append(out, n)
	}
	return out
}

func listIndex(t *testing.T, st Body, n int) int {
	t.Helper()
	i := slices.IndexFunc(st.Matches, func(o aspect.RegistryObject) bool { return o.Number == n })
	if i < 0 {
		t.Fatalf("object %d is not listed", n)
	}
	return i
}

func tickedNums(st Body) []int { return ticksOn(st.Selected) }

func groupRow(t *testing.T, st Body, name string) string {
	t.Helper()
	for _, l := range PinnedGroupRows(st, plainBodyCfg(), 60) {
		if strings.Contains(l, name) {
			return l
		}
	}
	t.Fatalf("no group row for %q", name)
	return ""
}

func numbersOf(rows []aspect.RegistryObject) []int {
	out := make([]int, 0, len(rows))
	for _, o := range rows {
		out = append(out, o.Number)
	}
	return out
}

func plainBodyCfg() testStyle { return asciiCfg }
