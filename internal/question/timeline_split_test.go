package question

import (
	"context"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// splitRequest is November 2026 under the Sun to Pluto with Chiron, as the
// split was measured (Astrolog 8.00): Now alone, or with the two test charts of
// the strategy page.
func splitRequest(t *testing.T, moon, charts bool) TimelineRequest {
	t.Helper()
	needAstrolog(t)
	ctx := context.Background()
	objs, err := astrolog.ObjectRegistry(ctx)
	if err != nil {
		t.Fatal(err)
	}
	asps, err := astrolog.AspectRegistry(ctx)
	if err != nil {
		t.Fatal(err)
	}
	lens := Lens{
		Houses: recipe.Placidus, Zodiac: recipe.Tropical,
		Objects:  recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}},
		Registry: aspect.Registry(objs), AspectRegistry: astrolog.NewAspectRegistry(asps),
	}
	req := TimelineRequest{When: time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC), Place: timelinePlace(), Lens: lens, Moon: moon}
	if charts {
		one := store.AnchorChart{When: time.Date(1980, 6, 15, 12, 0, 0, 0, time.UTC), Place: location.PlaceInfo{Name: "One", Lat: 52.3667, Lon: 4.9, TZ: "Europe/Amsterdam"}}
		two := store.AnchorChart{When: time.Date(1990, 1, 1, 18, 0, 0, 0, time.UTC), Place: location.PlaceInfo{Name: "Two", Lat: 48.85, Lon: 2.35, TZ: "Europe/Paris"}}
		natalSide := recipe.ObjectPolicy{Baseline: recipe.AstrologDefault}
		req.Natals = []TimelineNatal{{Numeral: 1, Chart: one, Objects: natalSide}, {Numeral: 2, Chart: two, Objects: natalSide}}
	}
	return req
}

// Rules 1 and 3, Now alone: the Timeline holds the 18 rows that are not the
// Moon's and the 4 phases; the Moon list holds its 105.
func TestTimelineSplitNowAlone(t *testing.T) {
	tl, err := voidedTimeline(context.Background(), splitRequest(t, false, false))
	if err != nil {
		t.Fatal(err)
	}
	mn, err := voidedTimeline(context.Background(), splitRequest(t, true, false))
	if err != nil {
		t.Fatal(err)
	}
	phases := 0
	for _, r := range tl.Rows {
		if IsPhaseRow(r) {
			phases++
		}
	}
	if len(tl.Rows) != 22 || phases != 4 || len(mn.Rows) != 105 {
		t.Errorf("Timeline %d rows (%d phases), Moon list %d; want 22 (4 phases) and 105", len(tl.Rows), phases, len(mn.Rows))
	}
	onMoon := map[string]bool{}
	for _, r := range mn.Rows {
		onMoon[r.Line] = true
	}
	shared := 0
	for _, r := range tl.Rows {
		if onMoon[r.Line] {
			shared++
		}
	}
	if shared != 4 {
		t.Errorf("%d Timeline rows are on the Moon list too, want the 4 phases", shared)
	}
}

// Rule 3: with two charts the per-chart transit and return rows are never
// filtered: 81 Timeline rows, 7 of them also on the Moon list (the 4 phases and
// the 3 Lunar Returns), and the Moon list's 329.
func TestTimelineSplitWithTwoCharts(t *testing.T) {
	tl, err := voidedTimeline(context.Background(), splitRequest(t, false, true))
	if err != nil {
		t.Fatal(err)
	}
	mn, err := voidedTimeline(context.Background(), splitRequest(t, true, true))
	if err != nil {
		t.Fatal(err)
	}
	type id struct {
		line    string
		numeral int
	}
	onMoon := map[id]bool{}
	for _, r := range mn.Rows {
		onMoon[id{r.Line, r.Numeral}] = true
	}
	shared, sky := 0, 0
	for _, r := range tl.Rows {
		if onMoon[id{r.Line, r.Numeral}] {
			shared++
		}
		if r.Numeral == 0 {
			sky++
		}
	}
	if len(tl.Rows) != 81 || shared != 7 || sky != 22 || len(mn.Rows) != 329 {
		t.Errorf("Timeline %d rows (%d sky, %d on the Moon list too), Moon list %d; want 81 (22 sky, 7 shared) and 329", len(tl.Rows), sky, shared, len(mn.Rows))
	}
}
