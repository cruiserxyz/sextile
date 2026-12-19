package question

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// The Moon's void of course has one owner: this file. It reads one search,
// Astrolog's month search over the Moon's rows (astrolog.VoidCall), held by
// month, and one rule over those rows: a void starts at an aspect row whose
// next row is the Moon's sign change, and ends at that sign change. The
// `(v/c …)` mark is never read for it: Astrolog leaves it off a void whose sign
// change falls in the next month (Astrolog_8.0 NEXT.md BUG 9), and the rule
// finds that void across the two months. A span is start inclusive, end
// exclusive, both at the minute Astrolog prints, which it cuts and never
// rounds. An edge whose neighbouring month is not held is not known, never
// "not void".

// VoidKey names one held month of the void search: the month in Astrolog's
// calendar, the offset its rows are printed in, the frame, the clock and the
// registry's identity. A month with a summer-time change is two keys, one per
// offset.
type VoidKey struct {
	Year     int
	Month    time.Month
	Offset   int
	Houses   recipe.HouseSystem
	Zodiac   recipe.Zodiac
	Clock    astrolog.Clock
	Registry string
}

// VoidKeyFor is the key of a request.
func VoidKeyFor(req astrolog.VoidRequest) VoidKey {
	entries := slices.Clone(req.Registry)
	slices.SortFunc(entries, func(a, b aspect.RegistryObject) int {
		if a.Number != b.Number {
			return a.Number - b.Number
		}
		return strings.Compare(a.Name, b.Name)
	})
	ids := make([]string, len(entries))
	for i, o := range entries {
		ids[i] = fmt.Sprintf("%d:%s", o.Number, o.Name)
	}
	return VoidKey{Year: req.Year, Month: req.Month, Offset: req.Offset, Houses: req.Houses, Zodiac: req.Zodiac,
		Clock: req.Clock, Registry: strings.Join(ids, "\n")}
}

// VoidFrame is what every month of one question shares: the frame, the clock
// and the registries.
type VoidFrame struct {
	Houses         recipe.HouseSystem
	Zodiac         recipe.Zodiac
	Clock          astrolog.Clock
	Registry       aspect.Registry
	AspectRegistry aspect.AspectRegistry
	// LeftOut, when set, collects what the searches left out.
	LeftOut *astrolog.LeftOut
}

func (f VoidFrame) request(year int, month time.Month, offset int) astrolog.VoidRequest {
	return astrolog.VoidRequest{Year: year, Month: month, Offset: offset, Houses: f.Houses, Zodiac: f.Zodiac,
		Clock: f.Clock, Registry: f.Registry, AspectRegistry: f.AspectRegistry, LeftOut: f.LeftOut}
}

// VoidMonth is one month search as held: its key, the month's Moon rows in
// Astrolog's order, and the command that ran.
type VoidMonth struct {
	Key     VoidKey
	Rows    []astrolog.TimelineRow
	Command string
}

// VoidPeriod is one void of course: from the instant of its aspect row (From)
// to the instant of the Moon's next sign change (To), Start inclusive, End
// exclusive.
type VoidPeriod struct {
	Start, End time.Time
	From, To   astrolog.TimelineRow
}

// VoidState is the owner's answer to "is the Moon void": three values, so an
// edge whose neighbour is not held can never read as not void.
type VoidState uint8

const (
	VoidNotKnown VoidState = iota
	VoidNo
	VoidYes
)

// VoidAnswer is the answer at one instant. Period is the void when State is
// VoidYes. Need is the month to ask when State is VoidNotKnown (nil when no
// month can answer, as before Julian Day 0).
type VoidAnswer struct {
	State  VoidState
	Period VoidPeriod
	Need   *astrolog.VoidRequest
	// Calls are the searches the answer was decided from: each held month's
	// that was read.
	Calls []string
}

// VoidList is the voids that overlap a span: Known says every edge was
// decided; when it is not, Need is the month to ask and Periods is empty.
type VoidList struct {
	Known   bool
	Periods []VoidPeriod
	Need    *astrolog.VoidRequest
	// Calls are the searches the list was decided from, as VoidAnswer's.
	Calls []string
}

// VoidAt decides from held months alone whether the Moon is void at t, the
// months taken in zone's offsets.
func VoidAt(t time.Time, zone *time.Location, frame VoidFrame, held []VoidMonth) VoidAnswer {
	list := VoidsIn(t, t.Add(time.Nanosecond), zone, frame, held)
	switch {
	case !list.Known:
		return VoidAnswer{State: VoidNotKnown, Need: list.Need}
	case len(list.Periods) > 0:
		return VoidAnswer{State: VoidYes, Period: list.Periods[0], Calls: list.Calls}
	}
	return VoidAnswer{State: VoidNo, Calls: list.Calls}
}

// VoidsIn decides from held months alone the voids that overlap [from, to):
// a void is found from the day it starts and from the day it ends.
func VoidsIn(from, to time.Time, zone *time.Location, frame VoidFrame, held []VoidMonth) VoidList {
	rows, calls, need, ok := voidRun(from, to, zone, frame, held)
	if !ok {
		return VoidList{Need: need}
	}
	var periods []VoidPeriod
	for i := 0; i+1 < len(rows); i++ {
		start, end := rows[i], rows[i+1]
		if start.Kind != astrolog.TimelineKindAspect || end.Kind != astrolog.TimelineKindIngress {
			continue
		}
		if start.Instant.Before(to) && end.Instant.After(from) {
			periods = append(periods, VoidPeriod{Start: start.Instant, End: end.Instant, From: start, To: end})
		}
	}
	return VoidList{Known: true, Periods: periods, Calls: calls}
}

// maxVoidSegments bounds how far voidRun reaches past [from, to) for a row
// that decides an edge; the Moon has rows every few hours, so one segment
// each way is the most it takes.
const maxVoidSegments = 4

// voidRun is the held rows of the offset segments that cover [from, to),
// widened by a neighbouring segment while an edge is not decided: the first
// row a sign change after from (its void starts in the segment before), or the
// last row an aspect before to (its void ends in the segment after), or no
// rows. ok is false when a segment is not held (need names its month) or
// none can be named.
func voidRun(from, to time.Time, zone *time.Location, frame VoidFrame, held []VoidMonth) (rows []astrolog.TimelineRow, calls []string, need *astrolog.VoidRequest, ok bool) {
	if zone == nil || !from.Before(to) {
		return nil, nil, nil, false
	}
	first, ok := segmentAt(from, zone)
	if !ok {
		return nil, nil, nil, false
	}
	segs := []astrolog.TimelineSegment{first}
	for last := first; last.End.Before(to); {
		if last, ok = segmentAt(last.End, zone); !ok {
			return nil, nil, nil, false
		}
		segs = append(segs, last)
	}
	for _, seg := range segs {
		got, read, req, ok := heldRows(seg, frame, held)
		if !ok {
			return nil, nil, req, false
		}
		rows, calls = append(rows, got...), unionCalls(calls, read)
	}
	for range maxVoidSegments {
		left := len(rows) == 0 || rows[0].Kind == astrolog.TimelineKindIngress && rows[0].Instant.After(from)
		right := len(rows) == 0 || rows[len(rows)-1].Kind == astrolog.TimelineKindAspect && rows[len(rows)-1].Instant.Before(to)
		if !left && !right {
			return rows, calls, nil, true
		}
		if left {
			seg, ok := segmentAt(segs[0].Start.Add(-time.Nanosecond), zone)
			if !ok {
				return nil, nil, nil, false
			}
			got, read, req, ok := heldRows(seg, frame, held)
			if !ok {
				return nil, nil, req, false
			}
			segs, rows, calls = append([]astrolog.TimelineSegment{seg}, segs...), append(got, rows...), unionCalls(calls, read)
		}
		if right {
			seg, ok := segmentAt(segs[len(segs)-1].End, zone)
			if !ok {
				return nil, nil, nil, false
			}
			got, read, req, ok := heldRows(seg, frame, held)
			if !ok {
				return nil, nil, req, false
			}
			segs, rows, calls = append(segs, seg), append(rows, got...), unionCalls(calls, read)
		}
	}
	return nil, nil, nil, false
}

// segmentAt is the offset segment of t's month in zone that holds t.
func segmentAt(t time.Time, zone *time.Location) (astrolog.TimelineSegment, bool) {
	year, month := astrolog.TimelineMonth(t, zone)
	for _, seg := range astrolog.TimelineSegments(year, month, zone) {
		if !t.Before(seg.Start) && t.Before(seg.End) {
			return seg, true
		}
	}
	return astrolog.TimelineSegment{}, false
}

// heldRows is the rows of the held month that covers seg, cut to seg. When
// that month is not held, ok is false and req is the month to ask.
func heldRows(seg astrolog.TimelineSegment, frame VoidFrame, held []VoidMonth) (rows []astrolog.TimelineRow, calls []string, req *astrolog.VoidRequest, ok bool) {
	year, month, _ := astrolog.AstrologCalendar{}.DateOf(seg.Start, seg.Offset)
	want := frame.request(year, month, seg.Offset)
	key := VoidKeyFor(want)
	for _, m := range held {
		if m.Key != key {
			continue
		}
		for _, r := range m.Rows {
			if !r.Instant.Before(seg.Start) && r.Instant.Before(seg.End) {
				rows = append(rows, r)
			}
		}
		return rows, unionCalls(nil, []string{m.Command}), nil, true
	}
	return nil, nil, &want, false
}

// unionCalls is calls with each of more not in it yet added, in order; an
// empty call is no call.
func unionCalls(calls, more []string) []string {
	for _, c := range more {
		if c != "" && !slices.Contains(calls, c) {
			calls = append(calls, c)
		}
	}
	return calls
}

// VoidSearcher answers one month of the void search. The caller may hold its
// answers by VoidKeyFor(req).
type VoidSearcher func(ctx context.Context, req astrolog.VoidRequest) (VoidMonth, error)

// SearchVoidMonth is the searcher that runs the month search through search
// (Astrolog itself when nil).
func SearchVoidMonth(search astrolog.TimelineSearcher) VoidSearcher {
	return func(ctx context.Context, req astrolog.VoidRequest) (VoidMonth, error) {
		res, err := astrolog.RunVoidSearch(ctx, req, search)
		if err != nil {
			return VoidMonth{Command: res.Command}, err
		}
		return VoidMonth{Key: VoidKeyFor(req), Rows: res.Rows, Command: res.Command}, nil
	}
}

// ErrVoidUnaskable means the void cannot be decided and no month search can
// decide it: a moment Astrolog cannot name, or months without the Moon's rows.
var ErrVoidUnaskable = errors.New("question: the Moon's void cannot be asked here")

// AskVoidAt resolves VoidAt, asking search for each month it needs.
func AskVoidAt(ctx context.Context, t time.Time, zone *time.Location, frame VoidFrame, search VoidSearcher) (VoidAnswer, error) {
	var held []VoidMonth
	for {
		ans := VoidAt(t, zone, frame, held)
		if ans.State != VoidNotKnown {
			return ans, nil
		}
		var err error
		if held, err = askNeeded(ctx, ans.Need, held, search); err != nil {
			return VoidAnswer{}, err
		}
	}
}

// AskVoidsIn resolves VoidsIn, asking search for each month it needs.
func AskVoidsIn(ctx context.Context, from, to time.Time, zone *time.Location, frame VoidFrame, search VoidSearcher) (VoidList, error) {
	var held []VoidMonth
	for {
		list := VoidsIn(from, to, zone, frame, held)
		if list.Known {
			return list, nil
		}
		var err error
		if held, err = askNeeded(ctx, list.Need, held, search); err != nil {
			return VoidList{}, err
		}
	}
}

// askNeeded asks the needed month and adds it to held. An answer under
// another key is refused: held, it would be asked for again without end.
func askNeeded(ctx context.Context, need *astrolog.VoidRequest, held []VoidMonth, search VoidSearcher) ([]VoidMonth, error) {
	if need == nil {
		return nil, ErrVoidUnaskable
	}
	key := VoidKeyFor(*need)
	m, err := search(ctx, *need)
	if err != nil {
		return nil, err
	}
	if m.Key != key {
		return nil, fmt.Errorf("question: void search: asked %d-%02d at offset %d, answered %d-%02d at offset %d",
			key.Year, int(key.Month), key.Offset, m.Key.Year, int(m.Key.Month), m.Key.Offset)
	}
	return append(held, m), nil
}
