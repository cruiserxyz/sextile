package screen

import "testing"

// I7 holds while the moment steps on the restored screen, before and after
// each answer lands: no surface is bright with the answer to a question the
// screen no longer asks.
func TestSteppingTheMomentKeepsRuleI7(t *testing.T) {
	d, _ := enteredScreen(t)
	for _, k := range []string{"h", "d", "enter", "h"} {
		d.key(k)
		if stale := d.m.staleBright(); len(stale) > 0 {
			t.Errorf("after %q: %v bright with an answer no longer asked", k, stale)
		}
		d.settle()
		if stale := d.m.staleBright(); len(stale) > 0 {
			t.Errorf("after %q settled: %v bright with an answer no longer asked", k, stale)
		}
	}
}

// I7 holds for the tabs too: with Anna beside Now and Details on the
// Timeline, deselecting Anna and selecting her again changes the Timeline's
// question, which is asked, so the tab is never bright with the old list.
func TestSelectingAChartKeepsRuleI7(t *testing.T) {
	d := timelineCompare(t)
	d.m = d.m.attachDetails().reask()
	d.settle()
	asked := 0
	for _, k := range []string{"2", "up", "space", "space"} {
		was := d.m.acts.tabs
		d.key(k)
		for s, tr := range d.m.acts.tabs {
			if tr.key != was[s].key {
				asked++
			}
		}
		if stale := d.m.staleBright(); len(stale) > 0 {
			t.Errorf("after %q: %v bright with an answer no longer asked", k, stale)
		}
		d.settle()
	}
	if asked == 0 {
		t.Error("fixture: no tab question changed as Anna was deselected and selected")
	}
}
