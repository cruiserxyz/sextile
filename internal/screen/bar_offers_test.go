package screen

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/ui/keys"
)

// deadOffered are the keys the bar still offers where they change nothing, as
// "<panel> <key>" with 30 charts open, each with why and what play does. The
// list may only shrink: each comes off when it is wired or taken off the bar,
// in its own item.
var deadOffered = map[string]string{}

// manyCharts open past one page of the Chart panel, so a page key has
// somewhere to go.
var manyCharts = func() []string {
	var out []string
	for i := range 30 {
		out = append(out, "Chart"+string(rune('A'+i%26))+string(rune('a'+i/26)))
	}
	return out
}()

// The key bar offers no dead key (Sprint IIa item 6): on every panel, each
// content key the main bar offers changes what the screen shows, from the
// list's first row or from its last. A key that acts only away from an end (up
// on the first row) is not dead: the bar does not change as the cursor moves.
func TestTheBarOffersOnlyKeysThatAct(t *testing.T) {
	var seen []string
	for _, panel := range []string{"1", "2", "3", "4"} {
		start := func(t *testing.T) *driver {
			d := startRestored(t)
			d.m = withCharts(t, d.m, manyCharts...)
			return d.key(panel)
		}
		var offered []keys.BindingEntry
		t.Run("panel "+panel, func(t *testing.T) {
			d := start(t)
			c := d.m.keyFacts()
			c.Table = d.m.mainBarTable()
			offered = keys.BarEntries(c)
		})
		for _, e := range offered {
			if !contentBindings[e.ID] || len(e.Binding.Keys()) == 0 {
				continue
			}
			k := e.Binding.Keys()[0]
			t.Run("panel "+panel+" key "+k, func(t *testing.T) {
				// from the list's first row, then from its last (down and pgdown until
				// they stop)
				acts := func(t *testing.T, toEnd bool) bool {
					d := start(t)
					if toEnd {
						for range 60 {
							d.key("down")
						}
						for range 10 {
							d.key("pgdown")
						}
					}
					was := d.m.View()
					d.key(k)
					return d.m.View() != was
				}
				var first, last bool
				t.Run("first", func(t *testing.T) { first = acts(t, false) })
				t.Run("last", func(t *testing.T) { last = acts(t, true) })
				_, listed := deadOffered[panel+" "+k]
				switch {
				case !first && !last && !listed:
					t.Errorf("the bar offers %q (%s), which changes nothing on screen from the first row or the last", k, e.Title)
				case (first || last) && listed:
					t.Errorf("deadOffered names %q on panel %s, which acts now: take it off", k, panel)
				}
				seen = append(seen, panel+" "+k)
			})
		}
	}
	for k := range deadOffered {
		if !slices.Contains(seen, k) {
			t.Errorf("deadOffered names %q, which the bar no longer offers: take it off", k)
		}
	}
}

// Space marks the planet on a Bodies row, so the bar on Bodies offers
// "Select: <space>", as on a chart's row of Chart, where Space selects.
func TestTheBodiesBarOffersSelect(t *testing.T) {
	const entry = "Select: <space>"
	d := startRestored(t)
	d.m = withCharts(t, d.m, "Alpha")
	if bar := ansi.Strip(d.key("3").m.keyBar()); !strings.Contains(bar, entry) {
		t.Errorf("on Bodies the bar does not offer %q: %q", entry, bar)
	}
	if bar := ansi.Strip(d.key("2").key("up").m.keyBar()); !strings.Contains(bar, entry) {
		t.Errorf("on Chart the bar does not offer %q: %q", entry, bar)
	}
}
