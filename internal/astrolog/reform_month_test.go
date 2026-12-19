package astrolog

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/recipe"
)

// Astrolog itself: October 1582 has 21 days, the 4th followed by the 15th. Its
// month search steps through 31 dates and reads the 5th to the 14th as the 15th
// to the 24th, so each event there came twice, with false ones where it turned
// back. Here every event is listed once, at an instant where the two bodies stand at
// the aspect.
func TestTheMonthOfTheReformListsEachEventOnce(t *testing.T) {
	needAstrolog(t)
	bodies := []int{1, 2, 3, 4, 5}
	returns := []string{"20 Oct Mars Con Mars", "20 Oct Mercury Con Mercury", "20 Oct Moon Con Moon", "20 Oct Sun Con Sun", "20 Oct Venus Con Venus"}
	for _, zone := range []*time.Location{time.UTC, time.FixedZone("", 1172), time.FixedZone("", -5*3600)} {
		req := bandReq(t, recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: bodies}, recipe.AspectPolicy{})
		req.Year, req.Month, req.Zone = 1582, time.October, zone
		req.Registry, req.AspectRegistry = testRegistry(t), testAspects(t)
		natal := *req.Natal
		natal.When = time.Date(1582, 10, 20, 12, 0, 0, 0, time.UTC)
		req.Natal = &natal
		for src, want := range map[TimelineSource][]string{
			TimelineReturn: returns,
			TimelineTransit: {"12 Oct Sun Sex Moon", "12 Oct Sun Squ Mars", "16 Oct Mercury Squ Mars", "16 Oct Venus Sex Mars", "17 Oct Mercury Sex Moon",
				"18 Oct Sun Con Mercury", "20 Oct Mars Con Mars", "20 Oct Mercury Con Mercury", "20 Oct Sun Con Sun", "20 Oct Venus Con Venus", "21 Oct Mercury Con Sun"},
		} {
			rows, _, err := ComputeTimeline(context.Background(), req, []TimelineSource{src}, nil)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for i, r := range rows {
				if i > 0 && r.Instant.Before(rows[i-1].Instant) {
					t.Errorf("%s: %q comes after %q", src, r.Line, rows[i-1].Line)
				}
				got = append(got, r.Instant.UTC().Format("2 Jan ")+r.Body+" "+r.Aspect+" "+r.Other)
				moving, still := reformPlace(t, r.Instant, r.Body), reformPlace(t, natal.When, r.Other)
				apart := math.Abs(math.Remainder(moving-still, 360))
				if exact := map[string]float64{"Con": 0, "Sex": 60, "Squ": 90}[r.Aspect]; math.Abs(apart-exact) > 0.03 {
					t.Errorf("%s: %q, and the two stand %.3f° apart", src, r.Line, apart)
				}
			}
			slices.Sort(got)
			if !slices.Equal(got, want) {
				t.Errorf("%s at offset %v: %q, want %q", src, zone, got, want)
			}
		}
	}
}

// A day's search prints an event at the very midnight it ends at as 00:00 of
// its own date, and the next day's prints it again. A chart file's birth at
// midnight has its returns there: each is listed once, on its day, on both sides of the days the
// reform dropped and in the month a body's dates begin.
func TestAMidnightEventIsListedOnItsDayAlone(t *testing.T) {
	needAstrolog(t)
	for _, birth := range []string{"2 Oct 00:00", "4 Oct 00:00", "15 Oct 00:00", "16 Oct 00:00", "28 Oct 00:00"} {
		at, err := time.Parse("2006 2 Jan 15:04", "1582 "+birth)
		if err != nil {
			t.Fatal(err)
		}
		if at.Day() < 15 {
			at = at.AddDate(0, 0, 10) // a Julian date
		}
		req := bandReq(t, recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{1, 2, 3}}, recipe.AspectPolicy{})
		req.Year, req.Month, req.Zone = 1582, time.October, time.UTC
		req.Registry, req.AspectRegistry = testRegistry(t), testAspects(t)
		natal := *req.Natal
		natal.When = at
		natal.Record = fmt.Sprintf("@AI800\n-qb Oct %s 1582 0:00 ST 0 0:00E 0:00N\n", strings.Fields(birth)[0])
		req.Natal = &natal
		for _, src := range []TimelineSource{TimelineTransit, TimelineReturn} {
			rows, _, err := ComputeTimeline(context.Background(), req, []TimelineSource{src}, nil)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, r := range rows {
				if r.Body == "Sun" && r.Other == "Sun" && r.Aspect == "Con" {
					got = append(got, r.Line)
					if off := r.Instant.Sub(at).Abs(); off > 2*time.Minute {
						t.Errorf("%s: born %s, its solar return is listed %v away: %s", src, birth, off, r.Line)
					}
				}
			}
			if len(got) != 1 {
				t.Errorf("%s: born %s, its solar return is listed %d times: %q", src, birth, len(got), got)
			}
		}
	}
	req := edgeRequest(t, time.Date(1899, 12, 29, 0, 0, 0, 0, time.UTC))
	req.Natal.Objects.Selection = []int{objPhobos}
	req.Natal.Record = "@AI800\n-qb Dec 29 1899 0:00 ST 0 0:00E 0:00N\n"
	rows, _, err := ComputeTimeline(context.Background(), req, []TimelineSource{TimelineReturn}, nil)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, r := range rows {
		if r.Instant.Hour() == 0 && r.Instant.Minute() == 0 {
			seen++
		}
	}
	if seen != 1 {
		t.Errorf("Phobos born with the midnight of 29 December 1899 returns then %d times:\n%s", seen, dumpRows(rows))
	}
}

// reformPlace is where a body stands at an instant, in degrees of the zodiac.
func reformPlace(t *testing.T, at time.Time, body string) float64 {
	t.Helper()
	o, ok := testRegistry(t).ByName(body)
	if !ok {
		t.Fatalf("no body %q", body)
	}
	call, err := probeCallAt([]int{o.Number}, SlotJD(at), recipe.ObjectPolicy{}, testClock)
	if err != nil {
		t.Fatal(err)
	}
	out, _, _, err := castProbe(context.Background(), call, nil)
	if err != nil {
		t.Fatal(err)
	}
	found, err := parsePositions(out, []int{o.Number}, testRegistry(t))
	if err != nil || len(found) != 1 {
		t.Fatalf("%s at %s: %v, %v", body, at, found, err)
	}
	return found[0].Longitude
}

// Astrolog itself: a return searched by the day lists no 3D houses either.
func TestTheReturnsOfTheReformListNo3DHouses(t *testing.T) {
	needAstrolog(t)
	withClock(t, testClock)
	req := bandReq(t, recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{1, 2, 22, 25, 28, 31}}, recipe.AspectPolicy{})
	req.Year, req.Month, req.Zone = 1582, time.October, time.UTC
	req.Registry, req.AspectRegistry = testRegistry(t), testAspects(t)
	natal := *req.Natal
	natal.When = time.Date(1582, 10, 20, 12, 0, 0, 0, time.UTC)
	natal.Record = "@AI800\n-qb Oct 20 1582 12:00 ST 0 1:00E 52:22N\n=c3 1\n"
	req.Natal = &natal
	listsReturnsAlone(t, req)
}
