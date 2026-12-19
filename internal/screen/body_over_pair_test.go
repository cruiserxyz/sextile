package screen

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// A body's report over a pair holds the aspects of that body of the chart
// under the cursor, the base's and the other's, beside an open chart and
// beside Now: the rows the pair's own list has for it, and no other.
func TestABodyOverAPairIsTheCursorChartsOwn(t *testing.T) {
	w, keys, run := pairWorld(t)
	row := regexp.MustCompile(`(?m)^\s*\d+:\s+(.+?)\s+[(\[<]\w{3}[)\]>]\s+\S+\s+with\s+[(\[<]\w{3}[)\]>]\s+(.+?)\s*-\s+orb:`)
	for _, c := range []struct {
		name string
		key  string
	}{
		{"Anna, with Bob", "]"},
		{"Anna, with Now", "]"},
		{"Bob, in Anna", "down"},
		{"Now, in Anna", "down"},
	} {
		keys(c.key)
		run("job 0")
		sc := w.m.sit.Scene()
		if sc.Pair == nil {
			t.Fatalf("%s: no pair is open", c.name)
		}
		keys("3", "home")
		q, ok := w.m.reportAt(w.m.sit.Moment())
		if !ok || !q.cross || q.object.Name != "Sun" {
			t.Fatalf("%s: the report asked is of %q, %v", c.name, q.object.Name, ok)
		}
		report, err := crossReport(context.Background(), q, w.m.pairBodiesOf(sc).lens(w.m.sit.PairLens(sc)))
		if err != nil {
			t.Fatal(err)
		}
		text := report.Text
		var got, want, other []string
		for _, m := range row.FindAllStringSubmatch(text, -1) {
			got = append(got, m[1]+"/"+m[2])
		}
		for _, a := range w.m.textFrame.cross.Aspects {
			first, second := a.NatalObject, a.TransitObject // the base first, beside Now
			own := a.TransitObject
			if q.synastry {
				first, second = second, first
			}
			if sc.Cursor == sc.Pair.Left {
				own = a.NatalObject
			}
			if line := first.Cut(7) + "/" + second.Cut(10); own.Name == "Sun" {
				want = append(want, line)
			} else if first.Name == "Sun" || second.Name == "Sun" {
				other = append(other, line)
			}
		}
		slices.Sort(got)
		slices.Sort(want)
		if len(want) == 0 || len(other) == 0 {
			t.Fatalf("fixture: %s: the Sun has %d rows, the other chart's %d", c.name, len(want), len(other))
		}
		if !slices.EqualFunc(got, want, strings.EqualFold) {
			t.Errorf("%s: the Sun's report holds %q, want %q; the other chart's are %q", c.name, got, want, other)
		}
		keys("2")
	}
}
