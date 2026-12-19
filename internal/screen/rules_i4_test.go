package screen

import (
	"strings"
	"testing"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/features/timeline"
)

// I4 holds after Enter on a sky aspect row: Aspects shows the row's tab.
func TestEnterOnASkyRowKeepsRuleI4(t *testing.T) {
	d, _ := enteredScreen(t)
	before := d.m
	d.key("enter")
	if _, ok := d.m.enteredRow(); !ok {
		t.Fatal("fixture: Enter put no row in force")
	}
	for _, b := range d.m.BrokenRules(before, nil) {
		if b.Rule == "I4" {
			t.Errorf("I4 broken after Enter on a sky row: %s", b.Said)
		}
	}
	if said := d.m.tabNotFollowing(d.m); said != "" {
		t.Errorf("a row already in force before the message was read again: %s", said)
	}
}

// I4's reading fails by name for a row on another tab and for a row on no
// tab, and passes for a row on the tab shown.
func TestRuleI4FailsByName(t *testing.T) {
	if got := tabUnfollowed("aspects", "aspects"); got != "" {
		t.Errorf("the row on the tab shown: %q", got)
	}
	if got := tabUnfollowed("pair-1", "aspects"); !strings.Contains(got, "on pair-1 and Aspects shows aspects") {
		t.Errorf("the row on another tab: %q", got)
	}
	if got := tabUnfollowed("", "aspects"); !strings.Contains(got, "on no Aspects tab") {
		t.Errorf("the row on no tab: %q", got)
	}
}

// I4 and I3 hold after Enter on a chart row and then on a sky row with a chart
// selected beside Now (the walk of TestEnterShowsTheTabOfItsRow): each time
// the rule is read over the message that brought the row into force.
func TestEnterOnAChartRowKeepsRuleI4(t *testing.T) {
	d := timelineCompare(t)
	d.m = d.m.attachDetails().reask()
	d.settle()
	for _, c := range []struct {
		name    string
		numeral func(int) bool
	}{
		{"a chart row", func(n int) bool { return n > 0 }},
		{"then a sky row", func(n int) bool { return n == 0 }},
	} {
		for range 200 {
			r, ok := timeline.CursorRow(d.m.facts())
			if !ok {
				t.Fatal("fixture: the Timeline has no rows")
			}
			if r.Group == nil && r.Kind == question.TimelineKindAspect && r.Resolved && r.Station == "" && c.numeral(r.Numeral) {
				break
			}
			d.key("down")
		}
		before := d.m
		d.key("enter")
		d.settle()
		if _, ok := d.m.enteredRow(); !ok {
			t.Fatalf("fixture: %s put no row in force", c.name)
		}
		if said := d.m.tabNotFollowing(before); said != "" {
			t.Errorf("I4 broken after Enter on %s: %s", c.name, said)
		}
		// Aspects folds beside Details: focus it, so its body (and the cell) is drawn
		lit := d.m.focusTo(PanelAspects)
		if r, ok := lit.layout().rects[PanelAspects]; !ok || r.h < 3 {
			t.Fatalf("fixture: Aspects has no body after Enter on %s and focus (%+v)", c.name, r)
		}
		frame, log, err := drawnSafely(lit)
		if err != nil {
			t.Fatal(err)
		}
		if said := lit.litOutOfView(frame, log); said != "" {
			t.Errorf("I3 broken after Enter on %s: %s", c.name, said)
		}
	}
}
