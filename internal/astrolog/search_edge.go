package astrolog

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
)

// edgeSegment is the rows of the bodies whose ephemeris begins or ends within
// the month call searched. Astrolog casts a month search's whole month and
// warns when any of it is out of a body's dates, so call left those bodies out;
// on a day it can place them throughout, its day search gives no warning and
// its rows stand. A day asked for wrongly does warn, and leaves them out too. names are the bodies call left out of either of its dates.
// The day the ephemeris begins or ends in has no rows of the body.
func edgeSegment(ctx context.Context, req TimelineRequest, src TimelineSource, seg TimelineSegment, call BodyCall, names []string, search TimelineSearcher) ([]TimelineRow, []string, error) {
	moving := call.sides.moving
	if src == TimelineReturn {
		moving = call.sides.birth // a return search moves what the birth draws
	}
	var out []int
	for _, name := range names {
		if o, ok := call.Registry.ByName(name); ok && slices.Contains(moving, o.Number) {
			out = append(out, o.Number)
		}
	}
	if len(out) == 0 {
		return nil, nil, nil
	}
	// The month as call searched it: its every day at seg's offset.
	month, err := timelineSegments(req.Year, req.Month, time.FixedZone("", seg.Offset))
	if err != nil {
		return nil, nil, err
	}
	first, err := placedAt(ctx, req, out, month[0].Start)
	if err != nil {
		return nil, nil, err
	}
	last, err := placedAt(ctx, req, out, month[0].End)
	if err != nil {
		return nil, nil, err
	}
	// Placed at neither end is a body without data all month; at both, one left
	// out for the birth alone, which call has moved.
	edge := slices.DeleteFunc(out, func(n int) bool { return slices.Contains(first, n) == slices.Contains(last, n) })
	if len(edge) == 0 {
		return nil, nil, nil
	}
	// The days need not find out again who has no place at the birth. A body
	// without one has no return.
	birth, err := placedAtBirth(ctx, call)
	if err != nil {
		return nil, nil, err
	}
	if src == TimelineReturn {
		edge = slices.DeleteFunc(edge, func(n int) bool { return !slices.Contains(birth, n) })
		if len(edge) == 0 {
			return nil, nil, nil
		}
	}
	var rows []TimelineRow
	var commands []string
	var before []int
	for i, day := range skyDays(seg) {
		if i == 0 {
			if before, err = placedAt(ctx, req, edge, day.Start); err != nil {
				return nil, commands, err
			}
		}
		after, err := placedAt(ctx, req, edge, day.End)
		if err != nil {
			return nil, commands, err
		}
		onDay := slices.DeleteFunc(slices.Clone(before), func(n int) bool { return !slices.Contains(after, n) })
		before = after
		if len(onDay) == 0 {
			continue
		}
		dayCall, err := timelineCall(src, day, req, true)
		if err != nil {
			return nil, commands, err
		}
		natal := birth
		if src == TimelineReturn {
			natal = onDay
		}
		got, command, err := searchCall(ctx, dayCall.onSides(natal, onDay), src, day, search)
		commands = recordCommand(commands, command)
		if err != nil {
			return nil, commands, err
		}
		rows = append(misdatedOut(rows, got, day), got...)
	}
	return rows, commands, nil
}

// placedAt is the objects of nums Astrolog can place at the instant at. A
// warning that is not about missing data refuses the question: what it did to
// the places is not known.
func placedAt(ctx context.Context, req TimelineRequest, nums []int, at time.Time) ([]int, error) {
	call, err := probeCallAt(nums, SlotJD(at), req.Natal.Objects, req.Clock)
	if err != nil {
		return nil, err
	}
	var heard []string
	out, _, _, err := castProbe(ctx, call, &heard)
	if err != nil {
		return nil, err
	}
	for _, w := range heard {
		if !namesNoObject(w) && !rangeWarning.MatchString(w) {
			return nil, &WarnedError{Stderr: strings.Join(heard, "\n")}
		}
	}
	found, err := parsePositions(out, nums, req.Registry)
	if err != nil {
		return nil, fmt.Errorf("astrolog: timeline: who can be placed at %s: %w", at.Format(time.RFC3339), err)
	}
	var placed []int
	for _, p := range found {
		placed = append(placed, p.Object.Number)
	}
	return placed, nil
}

// placedAtBirth is the objects of a search's birth side that Astrolog can place
// there: the search asked with nothing moving, which names the others.
func placedAtBirth(ctx context.Context, call BodyCall) ([]int, error) {
	var lacking []string
	if _, _, err := spawn(ctx, call.onSides(call.sides.birth, nil).reportingLeftOut(&lacking).reportingLeftOutLines(nil)); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(slices.Clone(call.sides.birth), func(n int) bool {
		o, ok := call.Registry.ByNumber(n)
		return ok && slices.Contains(lacking, o.Name)
	}), nil
}
