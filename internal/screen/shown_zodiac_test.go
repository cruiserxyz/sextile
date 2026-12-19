package screen

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/screen/features/templatetab"
	"github.com/cruiserxyz/sextile/internal/screen/features/timeline"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
)

// TestOneZodiacIsOnScreen holds the operator's rule (2026-12-12): while a pair
// is shown, its columns, a body's Details and the Timeline all speak the
// pair's zodiac; on the chart's own tab, the chart's own. Bob's file is
// tropical and Anna's names Lahiri or an unnamed offset; in "Bob in Anna" the
// three ask in Anna's, and back on Bob's own tab in his.
func TestOneZodiacIsOnScreen(t *testing.T) {
	for _, tc := range []struct {
		name, anna string
		want       recipe.Zodiac
	}{
		{"a Lahiri file", "=s Lahiri\n", recipe.Lahiri},
		{"an unnamed offset", "=s 2.5\n", recipe.SiderealAt(2.5)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := framedScreen(t, true, []openChart{
				{file: "anna.as", text: annaPool + tc.anna, selected: true},
				{file: "bob.as", text: bobPool + "_s\n", selected: true},
			}, func(int, *store.FrameRecord) {})
			d.key("up").key("up").key("down").key("down").settle()
			d.key("]").key("up").settle()
			if sc := d.m.sit.Scene(); sc.Pair == nil || sc.Pair.Right.Chart.Name != "Bob" || sc.Pair.Left.Chart.Name != "Anna" {
				t.Fatalf("not the pair Bob in Anna: %+v", sc.Pair)
			}
			spoken(t, d, "in the pair", tc.want)
			d.key("[").settle()
			if sc := d.m.sit.Scene(); sc.Pair != nil || sc.Cursor == nil || sc.Cursor.Chart.Name != "Bob" {
				t.Fatalf("not Bob's own tab: pair %+v, cursor %+v", sc.Pair, sc.Cursor)
			}
			spoken(t, d, "on Bob's own tab", recipe.Tropical)
		})
	}
}

// spoken checks the zodiac of the cursor chart's column, of the Timeline's
// search and of a body's Details, asked over the screen as it is.
func spoken(t *testing.T, d *driver, where string, want recipe.Zodiac) {
	t.Helper()
	bob := false
	for _, c := range d.m.textFrame.columnsFor {
		if strings.Contains(c.label, "Bob") {
			bob = true
			if c.zodiac != want {
				t.Errorf("%s: Bob's column is cast in %v, want %v", where, c.zodiac, want)
			}
		}
	}
	if !bob {
		t.Errorf("%s: no column of Bob's", where)
	}
	// The Moon's void in Bodies and the phase keys search the Timeline's months.
	if z := d.m.sit.MonthsLens().Zodiac; z != want {
		t.Errorf("%s: the Moon's months are searched in %v, want %v", where, z, want)
	}
	var timelineZ []recipe.Zodiac
	tl := timeline.Feature(timeline.Config{
		Search: func(_ context.Context, req question.TimelineRequest) (question.TimelineResult, error) {
			timelineZ = append(timelineZ, req.Lens.Zodiac)
			return question.TimelineResult{}, nil
		},
		Voids: func(context.Context, time.Time, time.Time, *time.Location, question.VoidFrame) (question.VoidList, error) {
			return question.VoidList{}, nil
		},
	})
	if a, ok := tl.Tab.Ask(d.m.facts()); !ok {
		t.Errorf("%s: the Timeline asks nothing", where)
	} else {
		a.Run(context.Background())
	}
	for _, z := range timelineZ {
		if z != want {
			t.Errorf("%s: the Timeline searches in %v, want %v", where, z, want)
		}
	}
	var detailsZ []recipe.Zodiac
	cfg := shippedTemplate
	cfg.Facts = func(_ context.Context, req question.BodyFactsRequest) (question.BodyFactsResult, error) {
		detailsZ = append(detailsZ, req.Lens.Zodiac)
		return question.BodyFactsResult{}, nil
	}
	d.key("3")
	for range 20 {
		f := d.m.textFrame
		if o, ok := panel.ObjectAtCursor(f.Positions, f.Cusps, d.m.bodiesCursor()); ok && o.Name == "Venus" {
			break
		}
		d.key("down")
	}
	if a, ok := templatetab.Feature(cfg).Tab.Ask(d.m.facts()); !ok {
		t.Errorf("%s: Details asks nothing on Venus", where)
	} else {
		a.Run(context.Background())
	}
	if len(timelineZ) == 0 || len(detailsZ) == 0 {
		t.Fatalf("%s: searched the Timeline %d times and Details %d", where, len(timelineZ), len(detailsZ))
	}
	for _, z := range detailsZ {
		if z != want {
			t.Errorf("%s: Details asks in %v, want %v", where, z, want)
		}
	}
}
