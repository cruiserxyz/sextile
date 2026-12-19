package keys

import (
	"slices"
	"testing"
)

// The comma menu's first line offers a group of two-key rows while one of its
// rows is bound, and leaves it out once none is: the group `c` made here of
// two rows, `c s` and a `c q` of the test's own.
func TestAGroupStaysWhileOneOfItsRowsIsBound(t *testing.T) {
	was := commands
	t.Cleanup(func() { commands = was })
	commands = append(slices.Clone(was), Command{Letter: "c", Then: "q", ID: BindingAttach, Word: "other"})
	boundBut := func(out ...BindingID) []LeaderBinding {
		var bs []LeaderBinding
		for _, c := range commands {
			if !slices.Contains(out, c.ID) {
				bs = append(bs, LeaderBinding{Seq: []string{c.Letter, c.Then}, ID: c.ID})
			}
		}
		return bs
	}
	group := func(bs []LeaderBinding) bool {
		return slices.ContainsFunc(menuEntries("", LeaderFacts{Bindings: bs}), func(e BindingEntry) bool {
			return e.BarKey == "c" && e.Word == "settings…"
		})
	}
	if !group(boundBut()) {
		t.Fatal("the group with both rows bound is not offered: this test tests nothing")
	}
	if !group(boundBut(BindingSettings)) {
		t.Error("the group with c q still bound is left out")
	}
	if group(boundBut(BindingSettings, BindingAttach)) {
		t.Error("the group with no row bound is offered")
	}
}
