package astrolog

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/recipe"
)

// sidesOf is the two lists of a search's argv: what it casts for the birth, and
// what it moves.
func sidesOf(argv []string) (birth, moving []int) {
	into := (*[]int)(nil)
	for _, t := range argv {
		switch n, err := strconv.Atoi(t); {
		case t == flagMainShow:
			into = &birth
		case t == flagTransitShow:
			into = &moving
		case err == nil && into != nil:
			*into = append(*into, n)
		default:
			into = nil
		}
	}
	return birth, moving
}

// sidesShim is an Astrolog that has no Chiron (11) at the birth, none at the
// month searched, or neither, and no Ceres (12) likewise. line is what it says
// about each, "" for the line that names the body. Like Astrolog it says the
// first thing only, the birth's before the month's.
func sidesShim(t *testing.T, line string, birth, moving []int) (argvLog string) {
	t.Helper()
	has := func(side string, nums []int) string {
		names := map[int]string{11: "Chiron", 12: "Ceres"}
		s := ""
		for _, n := range nums {
			say := line
			if say == "" {
				say = names[n] + "'s ephemeris is restricted to JD 1967601.5 - JD 3419437.5"
			}
			s += `case "$` + side + ` " in *" ` + strconv.Itoa(n) + ` "*) [ -n "$said" ] || echo "` + say + `" >&2; said=1;; esac` + "\n"
		}
		return s
	}
	return warnShim(t, `said=; side=; birth=; moving=
for a in "$@"; do case "$a" in
-R0) side=b;; -RT0) side=m;; -*|=*|_*) side=;;
*) case "$side" in b) birth="$birth $a";; m) moving="$moving $a";; esac;; esac; done
`+has("birth", birth)+has("moving", moving)+`echo "No transits found."`)
}

// A transit search leaves a body out of the date its ephemeris does not reach
// and of that date alone: the other date's transits are still listed.
func TestATransitSearchLeavesABodyOutOfItsOwnDateOnly(t *testing.T) {
	all := []int{1, 11, 12}
	for _, c := range []struct {
		name                   string
		birthLacks, monthLacks []int // what the shim has no data for, by date
		wantBirth, wantMoving  []int
	}{
		{"the birth", []int{11}, nil, []int{1, 12}, all},
		{"the month searched", nil, []int{11}, all, []int{1, 12}},
		{"both", []int{11}, []int{11}, []int{1, 12}, []int{1, 12}},
		{"two bodies at the birth", []int{11, 12}, nil, []int{1}, all},
		{"two bodies in the month", nil, []int{11, 12}, all, []int{1}},
		{"one body each", []int{11}, []int{12}, []int{1, 12}, []int{1, 11}},
	} {
		t.Run(c.name, func(t *testing.T) {
			argvLog := sidesShim(t, "", c.birthLacks, c.monthLacks)
			call, left := searchCallFor(t, TimelineTransit, recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: all})
			out, _, err := RunTimelineSearch(context.Background(), call)
			if err != nil || out == "" {
				t.Fatalf("out %q, err %v, want the search's answer", out, err)
			}
			argvs := spawnArgvs(t, argvLog)
			birth, moving := sidesOf(argvs[len(argvs)-1])
			if !slices.Equal(birth, c.wantBirth) || !slices.Equal(moving, c.wantMoving) {
				t.Errorf("the search answered from birth %v, moving %v; want %v and %v", birth, moving, c.wantBirth, c.wantMoving)
			}
			if len(left.Bodies) == 0 {
				t.Error("nothing is said to be left out")
			}
		})
	}
}

// A return is a body come back to its own place at the birth: without either
// place there is none, so the body leaves both lists.
func TestAReturnSearchLeavesABodyOutOfBothDates(t *testing.T) {
	for name, lacks := range map[string][2][]int{"the birth": {{11}, nil}, "the month searched": {nil, {11}}} {
		t.Run(name, func(t *testing.T) {
			argvLog := sidesShim(t, "", lacks[0], lacks[1])
			call, _ := searchCallFor(t, TimelineReturn, recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{1, 11}})
			if _, _, err := RunTimelineSearch(context.Background(), call); err != nil {
				t.Fatal(err)
			}
			argvs := spawnArgvs(t, argvLog)
			birth, moving := sidesOf(argvs[len(argvs)-1])
			if want := []int{1}; !slices.Equal(birth, want) || !slices.Equal(moving, want) {
				t.Errorf("birth %v, moving %v, want the Sun alone in both", birth, moving)
			}
		})
	}
}

// Astrolog itself, for a birth in 50 BC that neither Chiron's nor Ceres'
// ephemeris reaches: both transit its Sun in January 2004, and nothing
// transits them, though Astrolog first prints such rows, at 0 Aries.
func TestBodiesTransitAChartBornBeforeTheirEphemeris(t *testing.T) {
	needAstrolog(t)
	req := bandReq(t, recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{1, 11, 12}}, recipe.AspectPolicy{})
	req.Year, req.Month, req.Zone = 2004, time.January, time.UTC
	req.Registry, req.AspectRegistry = testRegistry(t), testAspects(t)
	natal := *req.Natal
	natal.When = time.Date(-49, 1, 10, 12, 0, 0, 0, time.UTC)
	req.Natal = &natal
	rows, _, err := ComputeTimeline(context.Background(), req, []TimelineSource{TimelineTransit}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range rows {
		got = append(got, r.Instant.Format("2 Jan")+" "+r.Body+" "+r.Aspect+" "+r.Other)
	}
	if want := []string{"3 Jan Ceres Opp Sun", "11 Jan Sun Con Sun", "19 Jan Chiron Con Sun"}; !slices.Equal(got, want) {
		t.Errorf("transits %q, want %q", got, want)
	}
}

// A side its band leaves to Astrolog is Astrolog's default set, written out
// once an object has to leave it: the other side keeps the object.
func TestASearchSideLeftToAstrologIsWrittenOutWhole(t *testing.T) {
	call := newBodyCall([]string{"-t", "1", "2004", "=Yn", "-RA0", "1"}, newBand([]string{"=Yn", "-RA0", "1"}))
	call.sides = sidesOfBand(call.band, DefaultSets{Main: []int{1, 2, 11, 22}, Transit: []int{1, 11}}, true)
	got := call.onSides([]int{1, 2, 22}, call.sides.moving)
	want := []string{"-t", "1", "2004", "-R0", "1", "2", "22", "-RT0", "1", "11", "=Yn", "-RA0", "1"}
	if !slices.Equal(got.argv, want) || checkBand(got) != nil {
		t.Errorf("argv %q (%v), want %q", got.argv, checkBand(got), want)
	}
}

// A line that names a file and no body is asked about on each date by itself:
// the same words about another date are another body's.
func TestATransitSearchAsksEachDateWhoLacksAFile(t *testing.T) {
	argvLog := sidesShim(t, missingLine("seas_30.se1"), []int{11}, []int{12})
	call, _ := searchCallFor(t, TimelineTransit, recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{1, 11, 12}})
	if out, _, err := RunTimelineSearch(context.Background(), call); err != nil || out == "" {
		t.Fatalf("out %q, err %v, want the search's answer", out, err)
	}
	argvs := spawnArgvs(t, argvLog)
	birth, moving := sidesOf(argvs[len(argvs)-1])
	if !slices.Equal(birth, []int{1, 12}) || !slices.Equal(moving, []int{1, 11}) {
		t.Errorf("the search answered from birth %v, moving %v; want [1 12] and [1 11]", birth, moving)
	}
}

// Two births whose warnings read the same may lack different bodies: one's
// answer is not kept for the other.
func TestASearchDoesNotAnswerForAnotherBirth(t *testing.T) {
	line := missingLine("seas_30.se1")
	argvLog := warnShim(t, `lacks=11; case " $* " in *" 2415020.5"*) lacks=12;; esac
side=; for a in "$@"; do case "$a" in -R0) side=b;; -*|=*|_*) side=;;
"$lacks") [ "$side" != b ] || { echo "`+line+`" >&2; break; };; esac; done
echo "No transits found."`)
	for _, c := range []struct {
		born time.Time
		want []int
	}{{time.Date(1980, 4, 15, 12, 0, 0, 0, time.UTC), []int{1, 12}}, {time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC), []int{1, 11}}} {
		req := bandReq(t, recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{1, 11, 12}}, recipe.AspectPolicy{})
		req.Registry, req.AspectRegistry = testRegistry(t), testAspects(t)
		natal := *req.Natal
		natal.When = c.born
		req.Natal = &natal
		call, err := TimelineCall(TimelineTransit, TimelineSegments(req.Year, req.Month, req.Zone)[0], req)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := RunTimelineSearch(context.Background(), call); err != nil {
			t.Fatal(err)
		}
		argvs := spawnArgvs(t, argvLog)
		if birth, moving := sidesOf(argvs[len(argvs)-1]); !slices.Equal(birth, c.want) || !slices.Equal(moving, []int{1, 11, 12}) {
			t.Errorf("born %s: birth %v, moving %v, want %v and all three", c.born.Format(time.DateOnly), birth, moving, c.want)
		}
	}
}

// A body the sky moves and the birth does not draw is one of the search's, also
// where both lists are Astrolog's own defaults: a warning about it leaves it
// out and does not refuse the search.
func TestASearchKnowsTheBodiesOnlyTheSkyMoves(t *testing.T) {
	warnShim(t, `case " $* " in *" -RT0 1 "[!1]*) ;; *) echo "`+chironRange+`" >&2;; esac
echo "No transits found."`)
	req := bandReq(t, recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{1, 11}}, recipe.AspectPolicy{})
	req.Defaults = DefaultSets{Main: []int{1}, Transit: []int{1, 11}}
	req.Registry, req.AspectRegistry = testRegistry(t), testAspects(t)
	req.Natal.Objects.Only = recipe.NewObjectSet(1)
	req.Objects.Only = nil
	call, err := TimelineCall(TimelineTransit, TimelineSegments(req.Year, req.Month, req.Zone)[0], req)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(call.argv, flagMainShow) || slices.Contains(call.argv, flagTransitShow) {
		t.Fatalf("argv %q lists a side: the case needs both left to Astrolog", call.argv)
	}
	if out, _, err := RunTimelineSearch(context.Background(), call); err != nil || out == "" {
		t.Errorf("out %q, err %v, want the search without Chiron", out, err)
	}
}

// A warning Sextile cannot read refuses the search, also when Astrolog gives
// it while it is asked about the birth alone.
func TestASearchIsRefusedOnAnUnreadWarningAboutTheBirth(t *testing.T) {
	warnShim(t, `case " $* " in *" -R0 11 -RT0 "[!1]*) echo "Something is wrong" >&2;; *) echo "`+chironRange+`" >&2;; esac
echo "No transits found."`)
	call, _ := searchCallFor(t, TimelineTransit, recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{1, 11}})
	_, command, err := RunTimelineSearch(context.Background(), call)
	if !errors.Is(err, ErrAstrologWarned) || !strings.Contains(err.Error(), "Something is wrong") || command == "" {
		t.Errorf("err %v, command %q, want Astrolog's own words and its command", err, command)
	}
}
