package astrolog

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/recipe"
)

const objPhobos = 52

// edgeRequest is a search of December 1899, the month Phobos' file begins in
// (the 27th, JD 2415015.5). The birth draws the Sun, the Moon and Phobos; the
// Sun and Phobos move.
func edgeRequest(t *testing.T, born time.Time) TimelineRequest {
	t.Helper()
	needAstrolog(t)
	req := bandReq(t, recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{1, 2, objPhobos}}, recipe.AspectPolicy{})
	req.Year, req.Month, req.Zone = 1899, time.December, time.UTC
	req.Registry, req.AspectRegistry = testRegistry(t), testAspects(t)
	natal := *req.Natal
	natal.When = born
	req.Natal = &natal
	req.Objects.Only = recipe.NewObjectSet(1, objPhobos)
	req.LeftOut = &LeftOut{}
	_, files, _, err := probeCast(context.Background(), []int{objPhobos})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) > 0 {
		t.Skip("this Astrolog's share has no file for Phobos")
	}
	return req
}

func rowWords(rows []TimelineRow) []string {
	var got []string
	for _, r := range rows {
		got = append(got, r.Instant.Format("2 Jan 15:04")+" "+r.Body+" "+r.Aspect+" "+r.Other)
	}
	return got
}

// Astrolog itself: a body whose file begins within the month has its transits
// and returns on the days the file reaches. Phobos' five rows of the 26th and
// 27th in Astrolog's month search, made of Phobos at 0 Aries, stay out, and the
// other bodies keep their whole month.
func TestABodyIsSearchedOnTheDaysItsFileReaches(t *testing.T) {
	for _, c := range []struct {
		name string
		src  TimelineSource
		born time.Time
		want []string
	}{
		{"transits", TimelineTransit, time.Date(2000, 1, 2, 12, 0, 0, 0, time.UTC),
			[]string{"20 Dec 19:11 Sun Sex Phobos", "28 Dec 18:41 Phobos Con Sun"}},
		{"transits, a birth without Phobos", TimelineTransit, time.Date(1850, 1, 2, 12, 0, 0, 0, time.UTC),
			[]string{"28 Dec 01:10 Sun Tri Moon", "29 Dec 08:00 Phobos Con Sun"}},
		{"returns", TimelineReturn, time.Date(1901, 12, 9, 12, 0, 0, 0, time.UTC),
			[]string{"9 Dec 00:12 Sun Con Sun", "29 Dec 04:39 Phobos Con Phobos"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			req := edgeRequest(t, c.born)
			if c.src == TimelineReturn {
				req.Natal.Objects.Selection = []int{1, objPhobos}
			}
			rows, commands, err := ComputeTimeline(context.Background(), req, []TimelineSource{c.src}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got := rowWords(rows); !slices.Equal(got, c.want) {
				t.Errorf("rows %q, want %q", got, c.want)
			}
			if !slices.Contains(req.LeftOut.Bodies, "Phobos") {
				t.Errorf("left out %v: nothing says Phobos lacks data on the other days", req.LeftOut.Bodies)
			}
			for _, r := range rows {
				if !slices.Contains(commands, r.Command) {
					t.Errorf("%q comes from %q, which is not among the commands", r.Line, r.Command)
				}
				if oneDay := strings.Contains(r.Command, " "+c.src.Switch()+"d 12 "); oneDay != (r.Body == "Phobos") {
					t.Errorf("%q comes from %q: only Phobos is searched by the day", r.Line, r.Command)
				}
			}
		})
	}
}

// A month with a clock change is two segments: the days of a body are cut
// between them as the month's rows are, none lost and none twice, where its
// dates begin (27 December 1899) and where they end (31 December 2047).
func TestTheDaysOfABodyAreCutAtAClockChange(t *testing.T) {
	for _, c := range []struct {
		year    int
		changes []time.Time
		want    []string
	}{
		{1899, []time.Time{
			time.Date(1899, 12, 10, 1, 0, 0, 0, time.UTC), time.Date(1899, 12, 28, 18, 0, 0, 0, time.UTC), time.Date(1899, 12, 28, 19, 0, 0, 0, time.UTC),
		}, []string{"28 Dec 18:41 Con Sun"}},
		{2047, []time.Time{time.Date(2047, 12, 10, 1, 0, 0, 0, time.UTC), time.Date(2047, 12, 30, 1, 0, 0, 0, time.UTC)}, []string{"25 Dec 17:05 Tri Phobos"}},
	} {
		req := edgeRequest(t, time.Date(2000, 1, 2, 12, 0, 0, 0, time.UTC))
		req.Year = c.year
		month := TimelineSegments(req.Year, req.Month, req.Zone)[0]
		for _, change := range c.changes {
			var got []string
			for _, seg := range []TimelineSegment{{Start: month.Start, End: change}, {Start: change, End: month.End, Offset: 3600}} {
				rows, _, err := timelineSegment(context.Background(), req, TimelineTransit, seg, RunTimelineSearch)
				if err != nil {
					t.Fatal(err)
				}
				for _, r := range rows {
					if r.Body == "Phobos" {
						got = append(got, r.Instant.UTC().Format("2 Jan 15:04")+" "+r.Aspect+" "+r.Other)
					}
				}
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("change at %s: %q, want %q", change, got, c.want)
			}
		}
	}
}

// Days are searched only in the month a body's dates begin or end in: not where
// it has no data all month, and not where only the birth is out of its dates.
func TestNoDayIsSearchedAwayFromTheEdge(t *testing.T) {
	for _, c := range []struct {
		name  string
		year  int
		month time.Month
		want  []string
	}{
		{"before its dates", 1899, time.November, []string{"4 Nov 10:41 Sun Sex Sun", "28 Nov 13:12 Sun Squ Moon"}},
		{"only the birth is before them", 1900, time.February, []string{"25 Feb 04:02 Sun Opp Moon"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			req := edgeRequest(t, time.Date(1850, 1, 2, 12, 0, 0, 0, time.UTC))
			req.Year, req.Month = c.year, c.month
			rows, commands, err := ComputeTimeline(context.Background(), req, []TimelineSource{TimelineTransit}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(commands) != 1 || strings.Contains(commands[0], " -td ") {
				t.Errorf("commands %q, want the month's search alone", commands)
			}
			if got := rowWords(rows); !slices.Equal(got, c.want) {
				t.Errorf("rows %q, want %q", got, c.want)
			}
		})
	}
}

// A warning that is not about missing data says nothing certain of a body's
// place: the question who can be placed is refused, with Astrolog's words.
func TestWhoCanBePlacedIsRefusedOnAnUnreadWarning(t *testing.T) {
	req := edgeRequest(t, time.Date(2000, 1, 2, 12, 0, 0, 0, time.UTC))
	real := binary
	for line, refused := range map[string]bool{
		"error in ephemeris file sepl_18.se1: 41 coefficients instead of 38.":                 true,
		"plan. moon No. 9401 (sepm9401.se1): jd 2414989.499976 < lower limit 2415015.500000;": false,
	} {
		path, err := exec.LookPath(real)
		if err != nil {
			t.Fatal(err)
		}
		warnShim(t, "echo '"+line+"' >&2; exec '"+path+"' \"$@\"")
		_, err = placedAt(context.Background(), req, []int{objPhobos}, time.Date(1899, 12, 28, 0, 0, 0, 0, time.UTC))
		if got := errors.Is(err, ErrAstrologWarned); got != refused || !refused && err != nil {
			t.Errorf("%q: err %v, want refused %v", line, err, refused)
		}
	}
}

// Astrolog itself: the days searched for a body list no 3D houses among its
// returns, as its month does not.
func TestTheReturnsOfAnEdgeMonthListNo3DHouses(t *testing.T) {
	req := edgeRequest(t, time.Date(1901, 12, 9, 12, 0, 0, 0, time.UTC))
	withClock(t, testClock)
	req.Natal.Objects.Selection = []int{1, 22, 25, 28, 31, objPhobos}
	req.Natal.Record = "@AI800\n-qb Dec 9 1901 12:00 ST 0 1:00E 52:22N\n=c3 1\n"
	listsReturnsAlone(t, req)
}

// listsReturnsAlone: the return search of req has rows, none of them an entry
// into a house, though a transit search of the same has some.
func listsReturnsAlone(t *testing.T, req TimelineRequest) {
	t.Helper()
	rows, _, err := ComputeTimeline(context.Background(), req, []TimelineSource{TimelineReturn, TimelineTransit}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var returns, houses int
	for _, r := range rows {
		switch {
		case r.Source == TimelineReturn && r.Kind == TimelineKindHouse:
			t.Errorf("the return search lists %q", r.Line)
		case r.Source == TimelineReturn:
			returns++
		case r.Kind == TimelineKindHouse:
			houses++
		}
	}
	if returns == 0 || houses == 0 {
		t.Errorf("%d returns and %d entries into houses, want some of each", returns, houses)
	}
}
