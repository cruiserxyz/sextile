package astrolog

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// A void over the reform of October 1582 is as long as the Moon takes, not ten
// days more; the same hours on any other date are not a void.
func TestTheVoidOverTheReformIsWithoutTheDroppedDays(t *testing.T) {
	withClock(t, Clock{})
	r := mustRow(t, "Thu 10/ 4/1582  8:41    Moon (Tau) Sex (Can) Neptune (v/c 255:34)")
	if want := "Thu 10/ 4/1582  8:41    Moon (Tau) Sex (Can) Neptune (v/c 15:34)"; r.Line != want {
		t.Errorf("Line %q, want %q", r.Line, want)
	}
	if want := 15*time.Hour + 34*time.Minute; !r.Void || r.VoidFor != want || !strings.HasSuffix(r.Rest, "Neptune (v/c 15:34)") || strings.Contains(r.Bare, "v/c") {
		t.Errorf("void %v for %v, rest %q, bare %q, want %v", r.Void, r.VoidFor, r.Rest, r.Bare, want)
	}
	for _, line := range []string{
		"Thu 10/ 4/1582  8:41    Moon (Tau) Sex (Can) Neptune (v/c 115:34)",
		"Thu 10/ 4/1582  8:41    Moon (Tau) Sex (Can) Neptune (v/c 355:34)",
		"Sat 10/16/1582  8:41    Moon (Tau) Sex (Can) Neptune (v/c 255:34)",
		"Mon  9/24/1582  8:41    Moon (Tau) Sex (Can) Neptune (v/c 255:34)",
	} {
		if rows, err := parseTimeline(line+"\n", utcPlusOne, testRegistry(t), testAspects(t)); err == nil {
			t.Errorf("%q was read as %v", line, rows)
		}
	}
}

// Astrolog itself, at UTC+9: the mark's length is the time to the Moon's next
// sign in the same list.
func TestOctober1582InTheFarEastHasItsVoids(t *testing.T) {
	needAstrolog(t)
	withClock(t, testClock)
	zone := time.FixedZone("", 9*3600)
	rows, _, err := ComputeTimeline(context.Background(), TimelineRequest{Clock: testClock, Year: 1582, Month: time.October, Zone: zone,
		Registry: testRegistry(t), AspectRegistry: testAspects(t), Moon: true, Voids: liveVoids}, []TimelineSource{TimelineSky}, nil)
	if err != nil {
		t.Fatal(err)
	}
	checked := false
	for i, r := range rows {
		if !r.Void || r.Instant.In(zone).AddDate(0, 0, -10).Day() != 4 {
			continue
		}
		for _, next := range rows[i+1:] {
			if next.Body == "Moon" && next.Kind == TimelineKindIngress {
				checked = true
				if d := next.Instant.Sub(r.Instant) - r.VoidFor; d.Abs() > 2*time.Minute {
					t.Errorf("%q lasts %v, and the Moon changes sign at %q, %v later", r.Line, r.VoidFor, next.Line, next.Instant.Sub(r.Instant))
				}
				break
			}
		}
	}
	if !checked {
		t.Errorf("no void on the 4th:\n%s", dumpRows(rows))
	}
}

// Astrolog itself: a chart file with 3D houses has its transits, the houses a
// body enters among them.
func TestAChartWith3DHousesHasItsTransits(t *testing.T) {
	needAstrolog(t)
	withClock(t, testClock)
	req := bandReq(t, recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{1, 2, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32}}, recipe.AspectPolicy{})
	req.Registry, req.AspectRegistry = testRegistry(t), testAspects(t)
	natal := *req.Natal
	natal.When = time.Date(2000, 1, 2, 12, 0, 0, 0, time.UTC)
	natal.Record = "@AI800\n-qb Jan 2 2000 12:00 ST 0 1:00E 52:22N\n=c3 1\n"
	req.Natal = &natal
	rows, _, err := ComputeTimeline(context.Background(), req, []TimelineSource{TimelineTransit}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var houses, others int
	for _, r := range rows {
		if r.Kind != TimelineKindHouse {
			others++
			continue
		}
		houses++
		if !strings.HasSuffix(r.Other, " 3D House") || r.Direction == "" || r.Object == (aspect.Object{}) || !r.Resolved || !r.Transit || r.Bare != r.Line {
			t.Errorf("%q is read as %+v", r.Line, r)
		}
	}
	if houses == 0 || others == 0 {
		t.Errorf("%d house rows and %d others, want some of each:\n%s", houses, others, dumpRows(rows))
	}
}

// Astrolog itself: the Moon's entries into 3D houses are the Moon list's, and
// the return search lists returns alone.
func TestAReturnSearchListsNo3DHouses(t *testing.T) {
	needAstrolog(t)
	withClock(t, testClock)
	req := bandReq(t, recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{1, 2, 22, 25, 28, 31}}, recipe.AspectPolicy{})
	req.Registry, req.AspectRegistry = testRegistry(t), testAspects(t)
	natal := *req.Natal
	natal.When = time.Date(2000, 1, 2, 12, 0, 0, 0, time.UTC)
	natal.Record = "@AI800\n-qb Jan 2 2000 12:00 ST 0 1:00E 52:22N\n=c3 1\n"
	req.Natal = &natal
	count := func(src TimelineSource) (houses, others int) {
		rows, _, err := ComputeTimeline(context.Background(), req, []TimelineSource{src}, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			if r.Kind == TimelineKindHouse {
				houses++
			} else {
				others++
			}
		}
		return houses, others
	}
	if houses, returns := count(TimelineReturn); houses != 0 || returns == 0 {
		t.Errorf("the return search lists %d houses and %d returns, want returns alone", houses, returns)
	}
	req.Moon = true
	if houses, _ := count(TimelineTransit); houses < 4 {
		t.Errorf("the Moon list has %d houses, want the four angles at least", houses)
	}
}

// Astrolog itself: in the last month of a moon's file the sky keeps every row
// it has without that moon, and the moon is named as left out.
func TestAMoonsLastMonthKeepsTheOtherBodies(t *testing.T) {
	needAstrolog(t)
	withClock(t, testClock)
	for name, year := range map[string]int{"Mimas": 2199, "Deimos": 2199, "Proteus": 2099} {
		moon, ok := testRegistry(t).ByName(name)
		if !ok {
			t.Fatalf("no body %q", name)
		}
		list := func(bodies ...int) ([]string, LeftOut) {
			req := bandReq(t, recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: bodies}, recipe.AspectPolicy{})
			req.Year, req.Month, req.Zone = year, time.December, time.UTC
			req.Registry, req.AspectRegistry = testRegistry(t), testAspects(t)
			req.Voids = liveVoids
			var left LeftOut
			req.LeftOut = &left
			rows, _, err := ComputeTimeline(context.Background(), req, []TimelineSource{TimelineSky, TimelineTransit}, nil)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			var lines []string
			for _, r := range rows {
				if r.Body != name && r.Other != name {
					lines = append(lines, r.Line)
				}
			}
			return lines, left
		}
		with, left := list(1, 3, 4, moon.Number)
		without, _ := list(1, 3, 4)
		if len(without) == 0 || !slices.Equal(with, without) {
			t.Errorf("%s chosen: %q, without it %q", name, with, without)
		}
		if !slices.Contains(left.Bodies, name) {
			t.Errorf("%s is not named as left out: %q", name, left.Bodies)
		}
	}
}

// Only a moon's file reads as missing data: a planet can be placed without its own.
func TestOnlyAMoonsFileThatRunsOutNamesNoObject(t *testing.T) {
	for line, want := range map[string]bool{
		"error in ephemeris file /usr/local/share/astrolog/sepm9601.se1: 41 coefficients instead of 38. ": true,
		"error in ephemeris file sepm9402.se1: 48 coefficients instead of 43.":                            true,
		"error in ephemeris file /usr/local/share/astrolog/sepl_18.se1: 41 coefficients instead of 38. ":  false,
		"error in ephemeris file: 41 coefficients instead of 38. ":                                        false,
	} {
		if got := namesNoObject(line); got != want {
			t.Errorf("%q: %v, want %v", line, got, want)
		}
	}
}

// liveVoids is Astrolog's own void search, as the screen asks it.
func liveVoids(ctx context.Context, req VoidRequest) (VoidResult, bool, error) {
	res, err := RunVoidSearch(ctx, req, nil)
	return res, true, err
}
