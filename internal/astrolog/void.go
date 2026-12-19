package astrolog

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// The void search is Astrolog's month search (`-qm <month> <year> -dm`) over
// the Moon's events: every row with the Moon, filtered by Astrolog's own
// AstroExpression event filter (`-~d`), over the objects up to Pluto and the
// five aspects Astrolog's void-of-course rule counts (FAspectVoid, extern.h:
// Con, Opp, Squ, Tri, Sex). A month search steps 48 times a day, as a day
// search does (charts3.cpp: a year search steps a tenth as often and prints
// some instants a minute earlier). This file holds the call and reads its
// rows; which rows make a void is the void's owner's (question).

// ErrVoidRegistry means the registry has no unique Pluto or no unique Moon, so
// the void search cannot say which objects and which Moon to ask for.
var ErrVoidRegistry = errors.New("astrolog: void search: the registry has no unique Moon and Pluto")

// VoidRequest is everything a void search depends on: the month in Astrolog's
// calendar, the fixed offset the rows are printed in, the frame, and the
// registry that names the objects.
type VoidRequest struct {
	Year   int
	Month  time.Month
	Offset int
	Houses recipe.HouseSystem
	Zodiac recipe.Zodiac
	// Clock is how the search prints its times and the reader reads them.
	Clock    Clock
	Registry aspect.Registry
	// AspectRegistry is the binary's aspect list, which reads the rows' aspects.
	AspectRegistry aspect.AspectRegistry
	// LeftOut, when set, collects what the search left out (see LeftOut).
	LeftOut *LeftOut
}

// voidAspects are Astrolog's Con, Opp, Squ, Tri and Sex: the aspects
// FAspectVoid counts.
var voidAspects = []int{1, 2, 3, 4, 5}

// voidObjects is every registry number from 1 up to Pluto's, ascending, and the
// Moon's number.
func voidObjects(reg aspect.Registry) (objects []int, moon int, err error) {
	moonObj, okMoon := reg.ByName("Moon")
	pluto, okPluto := reg.ByName("Pluto")
	if !okMoon || !okPluto {
		return nil, 0, ErrVoidRegistry
	}
	for _, o := range reg {
		if o.Number >= 1 && o.Number <= pluto.Number && !slices.Contains(objects, o.Number) {
			objects = append(objects, o.Number)
		}
	}
	slices.Sort(objects)
	return objects, moonObj.Number, nil
}

// VoidCall is the void search as a body call. Order is the timeline's: zone
// first, the mode switch, the frame, the pins, then the band.
func VoidCall(req VoidRequest) (BodyCall, error) {
	objects, moon, err := voidObjects(req.Registry)
	if err != nil {
		return BodyCall{}, err
	}
	if req.Month < time.January || req.Month > time.December {
		return BodyCall{}, fmt.Errorf("astrolog: VoidCall: month %d out of range", int(req.Month))
	}
	argv := []string{"-z", formatSearchZone(req.Offset), "-qm", strconv.Itoa(int(req.Month)), strconv.Itoa(req.Year), "-dm"}
	frame, err := frameBand(req.Houses, req.Zodiac)
	if err != nil {
		return BodyCall{}, err
	}
	argv = append(argv, frame...)
	argv = append(argv, reformPin...)
	argv = append(argv, req.Clock.Pins()...)
	band := newBand(emitShowList(flagMainShow, objects), emitShowList(flagAspectShow, voidAspects), moonEventFilter(moon))
	call := newBodyCall(append(argv, band.tokens...), band).asSearch()
	call.Registry, call.Aspects, call.Objects = req.Registry, req.AspectRegistry, objects
	call.Clock = req.Clock
	if req.LeftOut != nil {
		call = call.reportingLeftOut(&req.LeftOut.Bodies).reportingLeftOutLines(&req.LeftOut.Lines)
	}
	return call, nil
}

// moonEventFilter is Astrolog's `-~d` event filter: the first object is the
// Moon, or the event is an aspect whose second object is the Moon (`@v > 0`
// leaves out another body's sign change whose sign number equals the Moon's
// number). It is the one hook a call sets; ReadVoidSearch refuses output it did
// not apply to, because an AstroExpression that fails does so silently.
func moonEventFilter(moon int) []string {
	return []string{flagEventHook, fmt.Sprintf("Or Equ @u %d And Gt @v 0 Equ @w %d", moon, moon)}
}

// IsMoonRow is moonEventFilter's rule over a parsed row: the first object is the
// Moon, or the row is an aspect whose second object is the Moon. Another body's
// sign change is never a Moon row, whatever its sign's number.
func IsMoonRow(row TimelineRow, moon int) bool {
	if moon <= 0 {
		return false
	}
	if row.Object.Number == moon {
		return true
	}
	return row.Kind == TimelineKindAspect && row.AspectID.Index > 0 && row.OtherObject.Number == moon
}

// IsPhaseRow says Astrolog labels the aspect row a Sun-Moon phase: `(New
// Moon)`, `(Half Moon)` or `(Full Moon)`.
func IsPhaseRow(row TimelineRow) bool {
	return row.Kind == TimelineKindAspect && row.Phase != PhaseNone
}

// LeavesTimeline says the sky row is the Moon's and not a phase: the Timeline
// does not list it; the Moon list does.
func LeavesTimeline(row TimelineRow, moon int) bool {
	return IsMoonRow(row, moon) && !IsPhaseRow(row)
}

// VoidResult is what one void search yields: the month's Moon rows in
// Astrolog's order, and the command that ran.
type VoidResult struct {
	Rows    []TimelineRow
	Command string
}

// errMoonFilter is output the Moon's event filter did not shape: a row
// without the Moon, or a month with no Moon event at all (the Moon changes
// sign and meets the planets every month, so an empty month is the filter
// keeping nothing).
var errMoonFilter = errors.New("astrolog: void search: the Moon filter did not apply")

// ReadVoidSearch reads the output of one void search printed in offset seconds
// east of UTC. A row without the Moon, or no row at all, refuses the whole
// output (errMoonFilter). The month
// search's false alarm (skyOverflowLine) is read as the sky's searches read it
// (parseSearchOutput).
func ReadVoidSearch(out string, clock Clock, offset int, reg aspect.Registry, aspects aspect.AspectRegistry) ([]TimelineRow, error) {
	moon, ok := reg.ByName("Moon")
	if !ok {
		return nil, ErrVoidRegistry
	}
	rows, err := parseSearchOutput(TimelineSky, out, clock, time.FixedZone("", offset), reg, aspects)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("%w: the month has no Moon event", errMoonFilter)
	}
	for _, row := range rows {
		if row.Object.Number != moon.Number && row.OtherObject.Number != moon.Number {
			return nil, fmt.Errorf("%w: %q", errMoonFilter, row.Line)
		}
	}
	return rows, nil
}

// VoidSource answers a void search: the result, whether a process was spawned
// for it (false for a remembered answer), and the error.
type VoidSource func(ctx context.Context, req VoidRequest) (res VoidResult, spawned bool, err error)

// RunVoidSearch runs the void search through search (RunTimelineSearch when
// nil) and reads it. Every row carries the sky source and the command.
func RunVoidSearch(ctx context.Context, req VoidRequest, search TimelineSearcher) (VoidResult, error) {
	if err := requireReadableAspects(req.AspectRegistry); err != nil {
		return VoidResult{}, fmt.Errorf("astrolog: RunVoidSearch: %w", err)
	}
	if search == nil {
		search = RunTimelineSearch
	}
	call, err := VoidCall(req)
	if err != nil {
		return VoidResult{}, err
	}
	out, command, err := search(ctx, call)
	if err != nil {
		return VoidResult{Command: command}, err
	}
	rows, err := ReadVoidSearch(out, req.Clock, req.Offset, req.Registry, req.AspectRegistry)
	if errors.Is(err, errMoonFilter) {
		err = refuseSuspect(ctx, needOnAsIs, err)
	}
	if err != nil {
		return VoidResult{Command: command}, err
	}
	for i := range rows {
		rows[i].Source, rows[i].Command = TimelineSky, command
	}
	return VoidResult{Rows: rows, Command: command}, nil
}
