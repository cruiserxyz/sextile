package question

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/recipe"
)

// The cases are the evidence's (Adverserial evidence/2026-11-25-void-sources,
// the month search of tmp/scratch/2026-12-04-sprint-ii/V0/cause.md § 4): a
// fixed offset of UTC+1 and no place, the minute as Astrolog prints it.

var plusOne = time.FixedZone("UTC+1", 3600)

func voidFrame(t *testing.T) VoidFrame {
	t.Helper()
	needAstrolog(t)
	return VoidFrame{Zodiac: recipe.Tropical, Registry: Hellenistic.Registry, AspectRegistry: Hellenistic.AspectRegistry}
}

// at is a minute at UTC+1.
func at(y int, m time.Month, d, h, mi int) time.Time { return time.Date(y, m, d, h, mi, 0, 0, plusOne) }

// countingSearch is the held month search, counting its asks.
type countingSearch struct {
	mu    sync.Mutex
	asked []VoidKey
}

func (c *countingSearch) search(ctx context.Context, req astrolog.VoidRequest) (VoidMonth, error) {
	c.mu.Lock()
	c.asked = append(c.asked, VoidKeyFor(req))
	c.mu.Unlock()
	return heldSearch(ctx, req)
}

// heldMonths holds the months the tests asked, by key, as a caller would.
var heldMonths sync.Map

func heldSearch(ctx context.Context, req astrolog.VoidRequest) (VoidMonth, error) {
	key := VoidKeyFor(req)
	if m, ok := heldMonths.Load(key); ok {
		return m.(VoidMonth), nil
	}
	m, err := SearchVoidMonth(nil)(ctx, req)
	if err == nil {
		heldMonths.Store(key, m)
	}
	return m, err
}

func askAt(t *testing.T, frame VoidFrame, when time.Time) VoidAnswer {
	t.Helper()
	ans, err := AskVoidAt(context.Background(), when, plusOne, frame, heldSearch)
	if err != nil {
		t.Fatal(err)
	}
	return ans
}

func wantVoid(t *testing.T, frame VoidFrame, when, start, end time.Time) {
	t.Helper()
	ans := askAt(t, frame, when)
	if ans.State != VoidYes || !ans.Period.Start.Equal(start) || !ans.Period.End.Equal(end) {
		t.Errorf("at %s: state %d, %s to %s; want void %s to %s", when, ans.State, ans.Period.Start, ans.Period.End, start, end)
	}
}

func wantNotVoid(t *testing.T, frame VoidFrame, when time.Time) {
	t.Helper()
	if ans := askAt(t, frame, when); ans.State != VoidNo {
		t.Errorf("at %s: state %d (%s to %s), want not void", when, ans.State, ans.Period.Start, ans.Period.End)
	}
}

// dayVoidFrom is what a day's line says of the voids that start that day,
// "v/c from 19:55": the owner's starts, printed as Astrolog prints a time.
func dayVoidFrom(t *testing.T, frame VoidFrame, y int, m time.Month, d int) []string {
	t.Helper()
	from := time.Date(y, m, d, 0, 0, 0, 0, plusOne)
	list, err := AskVoidsIn(context.Background(), from, from.AddDate(0, 0, 1), plusOne, frame, heldSearch)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, p := range list.Periods {
		if !p.Start.Before(from) {
			out = append(out, "v/c from "+p.Start.In(plusOne).Format("15:04"))
		}
	}
	return out
}

// 14 November 2026: the void runs over midnight, from 19:55 to the sign
// change at 15 November 10:24, whose minute is not void.
func TestVoidFourteenNovember2026(t *testing.T) {
	frame := voidFrame(t)
	start, end := at(2026, time.November, 14, 19, 55), at(2026, time.November, 15, 10, 24)
	if got := dayVoidFrom(t, frame, 2026, time.November, 14); !slices.Equal(got, []string{"v/c from 19:55"}) {
		t.Errorf("14 November's line says %q, want v/c from 19:55", got)
	}
	wantVoid(t, frame, start, start, end)
	wantVoid(t, frame, at(2026, time.November, 15, 0, 0), start, end)
	wantVoid(t, frame, at(2026, time.November, 15, 10, 23), start, end)
	wantNotVoid(t, frame, end)
	wantNotVoid(t, frame, at(2026, time.November, 14, 19, 54))
	// Found from the day it ends as well as from the day it starts.
	from := at(2026, time.November, 15, 0, 0)
	list, err := AskVoidsIn(context.Background(), from, from.AddDate(0, 0, 1), plusOne, frame, heldSearch)
	if err != nil || len(list.Periods) == 0 || !list.Periods[0].Start.Equal(start) || !list.Periods[0].End.Equal(end) {
		t.Errorf("15 November's voids = %+v, %v; want the void from 14 November 19:55 first", list.Periods, err)
	}
}

// 6 July 2026: 6:21 to 16:07 (the year search printed 6:20 and 16:06).
func TestVoidSixJuly2026(t *testing.T) {
	frame := voidFrame(t)
	start, end := at(2026, time.July, 6, 6, 21), at(2026, time.July, 6, 16, 7)
	wantNotVoid(t, frame, at(2026, time.July, 6, 6, 20))
	wantVoid(t, frame, start, start, end)
	wantVoid(t, frame, at(2026, time.July, 6, 16, 6), start, end)
	wantNotVoid(t, frame, end)
}

// 20 November 2026: 2:46 to 6:52; the ingress minute is not void.
func TestVoidTwentyNovember2026(t *testing.T) {
	frame := voidFrame(t)
	start, end := at(2026, time.November, 20, 2, 46), at(2026, time.November, 20, 6, 52)
	wantNotVoid(t, frame, at(2026, time.November, 20, 2, 45))
	wantVoid(t, frame, start, start, end)
	wantVoid(t, frame, at(2026, time.November, 20, 6, 51), start, end)
	wantNotVoid(t, frame, end)
}

// TestVoidAgreementBodiesAndTimeline is the agreement of the two places that
// show the void, here at the owner: the Bodies mark and a Timeline day's line
// read the same owner call. On 20 November 2026 at 02:45 both say not void;
// at 02:46 both say void from 02:46. Items B6 and 7a extend it on screen.
func TestVoidAgreementBodiesAndTimeline(t *testing.T) {
	frame := voidFrame(t)
	bodiesMark := func(a VoidAnswer) bool { return a.State == VoidYes }
	timelineFrom := func(a VoidAnswer) string {
		if a.State != VoidYes {
			return ""
		}
		return "v/c from " + a.Period.Start.In(plusOne).Format("15:04")
	}
	before := askAt(t, frame, at(2026, time.November, 20, 2, 45))
	if bodiesMark(before) || timelineFrom(before) != "" || before.State != VoidNo {
		t.Errorf("02:45: Bodies %v, Timeline %q, state %d; want both not void", bodiesMark(before), timelineFrom(before), before.State)
	}
	from := askAt(t, frame, at(2026, time.November, 20, 2, 46))
	if !bodiesMark(from) || timelineFrom(from) != "v/c from 02:46" {
		t.Errorf("02:46: Bodies %v, Timeline %q; want both void from 02:46", bodiesMark(from), timelineFrom(from))
	}
}

// The four voids of 2026 that cross a month end, and the year end: with only
// the earlier month held an instant inside is not known, and the answer names
// the month to ask; with both held it is decided.
func TestVoidOverAMonthEnd(t *testing.T) {
	frame := voidFrame(t)
	ctx := context.Background()
	month := func(y int, m time.Month) VoidMonth {
		t.Helper()
		got, err := heldSearch(ctx, frame.request(y, m, 3600))
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	for _, c := range []struct {
		start, end time.Time
	}{
		{at(2026, time.January, 31, 22, 51), at(2026, time.February, 1, 1, 8)},
		{at(2026, time.May, 31, 14, 21), at(2026, time.June, 2, 2, 19)},
		{at(2026, time.August, 31, 20, 47), at(2026, time.September, 1, 9, 1)},
		{at(2026, time.October, 31, 22, 59), at(2026, time.November, 1, 5, 18)},
	} {
		earlier, later := month(c.start.Year(), c.start.Month()), month(c.end.Year(), c.end.Month())
		inside := c.start.Add(time.Minute)
		ans := VoidAt(inside, plusOne, frame, []VoidMonth{earlier})
		if ans.State != VoidNotKnown || ans.Need == nil || ans.Need.Month != c.end.Month() || ans.Need.Year != c.end.Year() {
			t.Errorf("%s with %s alone: state %d, need %+v; want not known, ask %s", inside, c.start.Month(), ans.State, ans.Need, c.end.Month())
		}
		ans = VoidAt(c.end.Add(-time.Minute), plusOne, frame, []VoidMonth{later})
		if ans.State != VoidNotKnown || ans.Need == nil || ans.Need.Month != c.start.Month() {
			t.Errorf("%s with %s alone: state %d; want not known, ask %s", c.end.Add(-time.Minute), c.end.Month(), ans.State, c.start.Month())
		}
		for _, when := range []time.Time{c.start, inside, c.end.Add(-time.Minute)} {
			ans = VoidAt(when, plusOne, frame, []VoidMonth{earlier, later})
			if ans.State != VoidYes || !ans.Period.Start.Equal(c.start) || !ans.Period.End.Equal(c.end) {
				t.Errorf("%s with both months: state %d, %s to %s; want void %s to %s", when, ans.State, ans.Period.Start, ans.Period.End, c.start, c.end)
			}
		}
		if ans := VoidAt(c.end, plusOne, frame, []VoidMonth{earlier, later}); ans.State != VoidNo {
			t.Errorf("%s, the sign change: state %d, want not void", c.end, ans.State)
		}
		wantVoid(t, frame, inside, c.start, c.end)
	}
	// The year end: December 2026's last row is an aspect (the Half Moon of
	// 30 December 19:59), and January 2027's first row another, so after it the
	// Moon is not void, which only January can say.
	dec, jan := month(2026, time.December), month(2027, time.January)
	late := at(2026, time.December, 31, 12, 0)
	if ans := VoidAt(late, plusOne, frame, []VoidMonth{dec}); ans.State != VoidNotKnown || ans.Need == nil || ans.Need.Year != 2027 || ans.Need.Month != time.January {
		t.Errorf("31 December with December alone: state %d, need %+v; want not known, ask January 2027", ans.State, ans.Need)
	}
	if ans := VoidAt(late, plusOne, frame, []VoidMonth{dec, jan}); ans.State != VoidNo {
		t.Errorf("31 December with both: state %d, want not void", ans.State)
	}
}

// All of 2026: the owner's starts are Astrolog's 156 marked rows and the four
// month-end rows it leaves unmarked, 160; and every void line of the Moon
// lists, the marks of each month's void search merged in as the Timeline does,
// is a start at the same minute, all 156.
func TestVoidStartsOf2026(t *testing.T) {
	frame := voidFrame(t)
	ctx := context.Background()
	counting := &countingSearch{}
	from, to := at(2026, time.January, 1, 0, 0), at(2027, time.January, 1, 0, 0)
	list, err := AskVoidsIn(ctx, from, to, plusOne, frame, counting.search)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(counting.asked); n != 13 {
		t.Errorf("%d month searches, want the twelve months and January 2027", n)
	}
	starts := map[int64]bool{}
	unmarked := 0
	for _, p := range list.Periods {
		if p.Start.Before(from) {
			continue
		}
		starts[p.Start.UnixNano()] = true
		if !p.From.Void {
			unmarked++
		}
	}
	if len(starts) != 160 || unmarked != 4 {
		t.Errorf("%d starts in 2026, %d without Astrolog's mark; want 160 and 4", len(starts), unmarked)
	}

	defaults, err := astrolog.ReadDefaultSets(ctx)
	if err != nil {
		t.Fatal(err)
	}
	marks := func(ctx context.Context, req astrolog.VoidRequest) (astrolog.VoidResult, bool, error) {
		res, err := astrolog.RunVoidSearch(ctx, req, nil)
		return res, true, err
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	dayLines, missed := 0, []string{}
	errs := make([]error, 12)
	for m := time.January; m <= time.December; m++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := astrolog.TimelineRequest{Year: 2026, Month: m, Zone: plusOne, Clock: frame.Clock, Moon: true,
				Defaults: defaults, Registry: frame.Registry, AspectRegistry: frame.AspectRegistry, Voids: marks}
			rows, _, err := astrolog.ComputeTimeline(ctx, req, []astrolog.TimelineSource{astrolog.TimelineSky}, nil)
			mu.Lock()
			defer mu.Unlock()
			errs[m-1] = err
			for _, r := range rows {
				if !r.Void {
					continue
				}
				dayLines++
				if !starts[r.Instant.UnixNano()] {
					missed = append(missed, r.Line)
				}
			}
		}()
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
	if dayLines != 156 || len(missed) != 0 {
		t.Errorf("%d void lines in the Moon lists, want 156; not an owner's start at the same minute: %q", dayLines, missed)
	}
}

// An answer under another month's key is refused, never held.
func TestVoidRefusesAnotherMonthsAnswer(t *testing.T) {
	frame := VoidFrame{Registry: Hellenistic.Registry, AspectRegistry: Hellenistic.AspectRegistry}
	wrong := func(_ context.Context, req astrolog.VoidRequest) (VoidMonth, error) {
		req.Month = req.Month%12 + 1
		return VoidMonth{Key: VoidKeyFor(req)}, nil
	}
	if _, err := AskVoidAt(context.Background(), at(2026, time.March, 3, 3, 0), plusOne, frame, wrong); err == nil {
		t.Error("an answer for another month was taken")
	}
}

// The key follows every input of the call: the month, the offset, the
// zodiac, the houses (the frame every displayed search carries) and the
// registry.
func TestVoidKeyFollowsTheCall(t *testing.T) {
	base := astrolog.VoidRequest{Year: 2026, Month: time.November, Offset: 3600, Zodiac: recipe.Tropical, Registry: Hellenistic.Registry}
	for name, change := range map[string]func(*astrolog.VoidRequest){
		"month":    func(r *astrolog.VoidRequest) { r.Month = time.December },
		"year":     func(r *astrolog.VoidRequest) { r.Year = 2027 },
		"offset":   func(r *astrolog.VoidRequest) { r.Offset = 7200 },
		"zodiac":   func(r *astrolog.VoidRequest) { r.Zodiac = recipe.Lahiri },
		"houses":   func(r *astrolog.VoidRequest) { r.Houses = recipe.WholeSign },
		"registry": func(r *astrolog.VoidRequest) { r.Registry = r.Registry[:len(r.Registry)-1] },
		"clock":    func(r *astrolog.VoidRequest) { r.Clock = astrolog.Clock{Hours: astrolog.Hours12} },
	} {
		other := base
		change(&other)
		if VoidKeyFor(base) == VoidKeyFor(other) {
			t.Errorf("another %s left the key unchanged", name)
		}
	}
}
