package screen

import (
	"testing"
)

// The Timeline is offered on Now, and on a numbered member of a selected
// group that holds Now, titled with that member's caption: the same list, the
// month's sky and each selected chart's transits, as the old screen's (old
// tabs.go timelineTabOffered, timeline-tab rules T1 rule 1). A chart in a
// group without Now has none.
func TestTheTimelineIsOfferedOnAMemberOfAGroupWithNow(t *testing.T) {
	d, c := timelineBeside(t)
	d.key("up")
	if tabs := d.m.detailsTabs(); tabs[0].ID == TabDetailsTimeline {
		t.Errorf("on Anna in a group without Now Details offers %v, want no Timeline", tabs)
	}
	d.key("down")
	d.key(" ")
	d.key("up")
	sky0, moon0, natals0 := c.get()
	d.key("0")
	if !d.m.sit.Scene().Comparing || d.m.cursorSlot() == nil || d.m.cursorSlot().Floating {
		t.Fatalf("fixture: comparing %v, cursor on Now %v; want the cursor on Anna in a comparison", d.m.sit.Scene().Comparing, d.m.cursorSlot() != nil && d.m.cursorSlot().Floating)
	}
	tabs := d.m.detailsTabs()
	if len(tabs) != 2 || tabs[0].ID != TabDetailsTimeline || tabs[1].ID != TabDetailsReport || tabs[1].Title != tabTitleInfluence {
		t.Fatalf("on Anna in a group with Now Details offers %v, want the Timeline, then Influence", tabs)
	}
	if tabs[0].Title != d.m.chartCaption() {
		t.Errorf("the Timeline is titled %q, want Anna's caption %q", tabs[0].Title, d.m.chartCaption())
	}
	if !d.m.detailsShown() || d.m.detailsActive() != TabDetailsTimeline {
		t.Fatalf("0 on Anna: Details shown %v with %s, want the Timeline", d.m.detailsShown(), d.m.detailsActive())
	}
	if sky, moon, natals := c.get(); sky-sky0 != 1 || moon-moon0 != 1 || natals-natals0 != 2 {
		t.Errorf("opening the Timeline on Anna searched the sky %d times, the Moon list %d, with %d natal searches; want 1, 1 and 2 (the group's list, Anna in each)", sky-sky0, moon-moon0, natals-natals0)
	}
}
