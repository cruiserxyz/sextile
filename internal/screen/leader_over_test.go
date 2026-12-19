package screen

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// Over a popup the leader offers the popup's own commands, each its Ctrl
// key's letter: in the chart list `, r` renames as ctrl+r does, and the menu
// names rename and Esc only (old leader.go twinsOver, leaderOverPopup;
// REFERENCE "Over a popup, , offers the popup's own commands").
func TestTheLeaderOverTheChartListRenames(t *testing.T) {
	d, _ := chartsScreen(t, true, renamePool(t))
	d.openList()
	d.cursorTo("Titled.as")
	d.key(runes(","))
	top, _ := d.m.topPopup()
	if l := d.m.st.Leader(); !l.Pending || l.Over != top.inv {
		t.Fatalf("the leader over the chart list: %+v, the list is %d", l, top.inv)
	}
	bar := ansi.Strip(d.m.keyBar())
	if !strings.Contains(bar, "r rename") || strings.Contains(bar, "open") || strings.Contains(bar, "copy") {
		t.Errorf("the menu over the chart list: %q, want rename and Esc only", bar)
	}
	d.key(runes("r"))
	d.settle()
	if f, ok := d.form(); !ok || !f.rename {
		t.Fatalf(", r did not open the rename form: %v", kinds(d.m))
	}
	if d.m.st.Leader().Pending {
		t.Error("the leader still waits over the rename form")
	}
}

// After the leader over the chart list, Esc and any letter that is not the
// list's own end the leader and change nothing in the list.
func TestTheLeaderOverTheChartListDoesNothingElse(t *testing.T) {
	for _, k := range []tea.KeyMsg{{Type: tea.KeyEsc}, runes("o"), runes("q")} {
		d, _ := chartsScreen(t, true, renamePool(t))
		d.openList()
		d.cursorTo("Titled.as")
		before, _ := d.list()
		d.key(runes(","), k)
		after, ok := d.list()
		if !ok || d.m.st.Leader().Pending {
			t.Fatalf("%s after the leader: list open %v, leader %+v", k, ok, d.m.st.Leader())
		}
		if after.FilterText != before.FilterText || after.Cursor != before.Cursor {
			t.Errorf("%s after the leader changed the list: filter %q, cursor %d", k, after.FilterText, after.Cursor)
		}
	}
}

// Where the popup has no command that acts now, the leader does nothing: no
// menu, and no text in the filter (old leader.go commandsOver). The chart
// list with its filter matching nothing has no chart to rename.
func TestTheLeaderDoesNothingWhereAPopupOffersNothing(t *testing.T) {
	d, _ := chartsScreen(t, true, renamePool(t))
	d.openList()
	d.typed("zzzz")
	before, _ := d.list()
	d.key(runes(","))
	after, _ := d.list()
	if d.m.st.Leader().Pending || after.FilterText != before.FilterText {
		t.Errorf("the leader over a list with nothing to rename: leader %+v, filter %q", d.m.st.Leader(), after.FilterText)
	}
}
