package screen

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
)

// A chart with marked planets shows only them on every surface that draws
// that chart alone, each asking for exactly its marks: the Aspects list (its
// own surface; Bodies keeps every row), the Details report and the own wheel. A
// comparison's sides are TestThePairShowsEachChartsOwnMarks; the Timeline's
// searches, timeline's TestEachSearchAsksForItsChartsShownPlanets.
func TestEverySurfaceOfAChartAsksForItsShownPlanets(t *testing.T) {
	names := []string{"Sun", "Moon", "Mercury", "Venus", "Mars"}
	marks := []int{1, 2, 3, 4, 5}
	d, _ := removeScreen(t, openChart{file: "anna.as", text: annaPool, bodies: names})
	var reported []question.Lens
	d.m.opt.Reports = fromText(func(_ context.Context, _ time.Time, _ location.PlaceInfo, l question.Lens, _ question.RawReportRequest) (string, string, error) {
		reported = append(reported, l)
		return "report\n", "astrolog -fake", nil
	})
	d.m.width, d.m.height = 220, 50
	d.key("up") // Anna, alone
	d.key("3")  // Bodies: Details reports the planet under its cursor
	d.settle()
	if s := d.m.sit.Cursor(); !d.m.sit.Slots().HasMarks(s) || d.m.sit.Scene().Comparing {
		t.Fatal("fixture: the cursor is not on Anna alone with her marks")
	}

	t.Run("Aspects", func(t *testing.T) {
		f := d.m.aspectsFrame()
		if f == nil || len(f.Aspects) == 0 {
			t.Fatal("no Aspects list")
		}
		for _, a := range f.Aspects {
			if !slices.Contains(marks, a.AObject.Number) || !slices.Contains(marks, a.BObject.Number) {
				t.Errorf("an aspect of a planet Anna does not show: %s %s", a.AObject.Name, a.BObject.Name)
			}
		}
		if len(f.Positions) <= len(marks) {
			t.Errorf("Bodies keeps %d rows, want every planet", len(f.Positions))
		}
	})
	t.Run("report", func(t *testing.T) {
		if len(reported) == 0 {
			t.Fatal("no report asked")
		}
		if got := reported[len(reported)-1].Objects.Only.Members(); !slices.Equal(got, marks) {
			t.Errorf("the report is asked for %v, want %v", got, marks)
		}
	})
	t.Run("wheel", func(t *testing.T) {
		q, _, ok := d.m.wheelWanted()
		if !ok || q.marks != fmt.Sprint(marks) {
			t.Errorf("the wheel is asked for %q, want %v", q.marks, marks)
		}
	})
}
