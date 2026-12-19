package screen

import (
	"strings"
	"testing"
)

// The large Log's standing lines say, panel by panel, what the screen shows:
// the charts compared with their zodiac and houses, the pair Bodies and
// Aspects read, Details' tab and subject; a panel folded or not on screen
// has none.
func TestTheStandingLinesSayWhatThePanelsShow(t *testing.T) {
	d, _ := timelineBeside(t)
	d.key("up")
	t.Logf("on Anna: %q", d.m.log.standing)
	d.key("down")
	d.key(" ")
	d.key("up")
	d.key("0")
	lines := d.m.log.standing
	t.Logf("comparing, Details on Anna: %q", lines)
	has := func(prefix, words string) {
		t.Helper()
		for _, l := range lines {
			if strings.HasPrefix(l, prefix) {
				if !strings.Contains(l, words) {
					t.Errorf("%q, want it to say %q", l, words)
				}
				return
			}
		}
		t.Errorf("no standing line for %s in %q", prefix, lines)
	}
	has("Chart: ", " and ")
	has("Details, Timeline: ", d.m.chartCaption())
	for _, l := range lines {
		for _, n := range []string{"①", "②", "③"} {
			if strings.Contains(l, n) {
				t.Errorf("%q names a chart by its numeral, want its name", l)
			}
		}
	}
	if len(lines) != len(d.m.standingLines()) {
		t.Errorf("held %q, the panels say %q", lines, d.m.standingLines())
	}
}
