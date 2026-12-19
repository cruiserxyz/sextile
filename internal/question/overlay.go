package question

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/astrologstyle"
	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// A comparison's own calls: the cross list of a pair, and a body's report over a
// pair. Errors open "lookup:", as the old screen's do, so the Log lines compare.

// OverlayAspect is a cross aspect of a pair ready for display. Unlike
// aspect.Aspect it keeps the ROLES: TransitObject is the cursor chart's
// object (the moving chart's, for a pair with Now), NatalObject the base's,
// because aspect.NewObjectAspect orders a pair by object number and would
// collapse them. Power is Astrolog's real strength; Applying is Astrolog's own
// -rt -aa verdict with the base held still. Nothing is derived in Sextile.
type OverlayAspect struct {
	Kind     aspect.AspectKind
	Orb      aspect.Orb
	Power    float64
	Applying bool

	// TransitObject and NatalObject are Astrolog's objects for the two sides.
	// The zero Object is a side the registry could not resolve.
	TransitObject aspect.Object
	NatalObject   aspect.Object
}

// OverlayAspects is a pair's cross list with Astrolog's role-keeping style
// map beside it, keyed base first and cursor chart second.
type OverlayAspects struct {
	Aspects      []OverlayAspect
	AspectStyles astrologstyle.Aspects
	// Report is the list as Astrolog printed it (minus colour): the text the
	// Aspects were parsed from, shown verbatim in Details.
	Report string
	// Colour is the same list in Astrolog's colours (astrologstyle.Report).
	Colour string
	// Commands is the ephemeris probe's command and the relationship run's, in
	// spawn order, beside the error too when a spawn ran and then failed.
	Commands []string
	// Source is the relationship run's command, kept where Commands (what ran
	// this run) is cleared.
	Source string
}

// OverlayCrossAspects is the cross list of a chart and Now: Astrolog's -rt
// -aa relationship run, real power and orb, the roles kept, and Astrolog's
// applying/separating verdict with the natal chart held still. Both staged
// charts carry their own local clock and zone, so the report reads each
// chart's own time; the moving chart (Now) is unnamed.
func OverlayCrossAspects(ctx context.Context, lens Lens, natalChart store.AnchorChart, transitWhen time.Time, transitPlace location.PlaceInfo) (OverlayAspects, error) {
	if lens.AspectRegistry.Refusal() != "" {
		return OverlayAspects{}, nil // the pair tab shows the refusal, not a list
	}
	spec, err := lens.localComparisonSpecAt(AtChart(natalChart), AtMoment(astrolog.SlotJD(transitWhen), transitPlace, store.ReportLabel{}))
	if err != nil {
		return OverlayAspects{}, fmt.Errorf("lookup: OverlayCrossAspects: %w", err)
	}
	cross, err := astrolog.ComputeCrossAspects(ctx, spec)
	if err != nil {
		return OverlayAspects{Commands: cross.Commands}, fmt.Errorf("lookup: OverlayCrossAspects: %w", err)
	}
	return OverlayAspects{
		Aspects:      overlayAspectsFromCross(cross.Aspects),
		AspectStyles: cross.AspectStyles,
		Report:       cross.Report,
		Colour:       cross.Colour,
		Commands:     cross.Commands,
		Source:       cross.Command,
	}, nil
}

// SynastryCrossAspects is the cross list of two open charts: Astrolog's -r0
// -aa run, the cursor's chart (other) as file 1 and the base (natalChart) as
// file 2, so the Report names the cursor's body first. The rows and their
// styles are turned back from Astrolog's file order, so a row's TransitObject
// is the cursor chart's body and NatalObject the base's, as in the -rt list.
// Applying is Astrolog's synthetic both-natal-motions verdict, which a pair
// does not show.
func SynastryCrossAspects(ctx context.Context, lens Lens, natalChart, other store.AnchorChart) (OverlayAspects, error) {
	if lens.AspectRegistry.Refusal() != "" {
		return OverlayAspects{}, nil // the pair tab shows the refusal, not a list
	}
	spec, err := lens.localSynastrySpecAt(AtChart(natalChart), AtChart(other))
	if err != nil {
		return OverlayAspects{}, fmt.Errorf("lookup: SynastryCrossAspects: %w", err)
	}
	cross, err := astrolog.ComputeCrossAspects(ctx, spec)
	if err != nil {
		return OverlayAspects{Commands: cross.Commands}, fmt.Errorf("lookup: SynastryCrossAspects: %w", err)
	}
	return OverlayAspects{
		Aspects:      overlayAspectsFromCross(swapCrossSides(cross.Aspects)),
		AspectStyles: swapAspectStyleSides(cross.AspectStyles),
		Report:       cross.Report,
		Colour:       cross.Colour,
		Commands:     cross.Commands,
		Source:       cross.Command,
	}, nil
}

// swapCrossSides turns a list read with the cursor's chart as file 1 into the
// roles every pair row carries: Primary the base's body, Secondary the cursor
// chart's.
func swapCrossSides(in []aspect.CrossAspect) []aspect.CrossAspect {
	out := make([]aspect.CrossAspect, len(in))
	for i, c := range in {
		c.PrimaryObject, c.SecondaryObject = c.SecondaryObject, c.PrimaryObject
		out[i] = c
	}
	return out
}

// swapAspectStyleSides re-keys the spans of a list read cursor-first to the
// same roles, each span staying with the body it coloured.
func swapAspectStyleSides(in astrologstyle.Aspects) astrologstyle.Aspects {
	if in == nil {
		return nil
	}
	out := make(astrologstyle.Aspects, len(in))
	for id, st := range in {
		id.First, id.Second = id.Second, id.First
		st.First, st.Second = st.Second, st.First
		out[id] = st
	}
	return out
}

// overlayAspectsFromCross lays the roles out: Primary (chart 1) is the
// natal side, Secondary (chart 2) the moving one, Astrolog's verdict carried
// unchanged.
func overlayAspectsFromCross(cross []aspect.CrossAspect) []OverlayAspect {
	out := make([]OverlayAspect, 0, len(cross))
	for _, c := range cross {
		out = append(out, OverlayAspect{
			Kind:          c.Kind,
			Orb:           c.Orb,
			Power:         c.Power,
			Applying:      c.Applying,
			TransitObject: c.SecondaryObject,
			NatalObject:   c.PrimaryObject,
		})
	}
	return out
}

// CrossBodyRawReport is Astrolog's cross list of a chart and Now
// restricted to one object: the same -rt -aa run the pair's rows read, plus
// -RO <n>. The restriction is Astrolog's, by object: every row with that body
// at either end.
func CrossBodyRawReport(ctx context.Context, lens Lens, natalChart store.AnchorChart, transitWhen time.Time, transitPlace location.PlaceInfo, object aspect.Object) (report astrologstyle.Report, command string, err error) {
	if !transitPlace.HasTimezone() {
		return astrologstyle.Report{}, "", fmt.Errorf("lookup: CrossBodyRawReport: place %q has no IANA timezone", transitPlace.Display())
	}
	projection := recipe.BodyRawReport(object)
	if err := projection.Validate(); err != nil {
		return astrologstyle.Report{}, "", fmt.Errorf("lookup: CrossBodyRawReport: %w", err)
	}
	spec, err := lens.localComparisonSpecAt(AtChart(natalChart), AtMoment(astrolog.SlotJD(transitWhen), transitPlace, store.ReportLabel{}))
	if err != nil {
		return astrologstyle.Report{}, "", fmt.Errorf("lookup: CrossBodyRawReport: %w", err)
	}
	return astrolog.ComputeRawReport(ctx, spec, projection)
}

// SynastryCrossBodyRawReport is CrossBodyRawReport for two open charts: the
// same -RO <n> over the -r0 -aa run, the cursor's chart first, both in their
// own local clock.
func SynastryCrossBodyRawReport(ctx context.Context, lens Lens, natalChart, other store.AnchorChart, object aspect.Object) (report astrologstyle.Report, command string, err error) {
	projection := recipe.BodyRawReport(object)
	if err := projection.Validate(); err != nil {
		return astrologstyle.Report{}, "", fmt.Errorf("lookup: SynastryCrossBodyRawReport: %w", err)
	}
	spec, err := lens.localSynastrySpecAt(AtChart(natalChart), AtChart(other))
	if err != nil {
		return astrologstyle.Report{}, "", fmt.Errorf("lookup: SynastryCrossBodyRawReport: %w", err)
	}
	return astrolog.ComputeRawReport(ctx, spec, projection)
}

// aspectWithRow matches one row of a cross aspect list and captures the name
// Astrolog printed for the SECOND chart's body, the one right of "with". The
// name field is ten cells wide and can abut the dash ("North Node- orb").
var aspectWithRow = regexp.MustCompile(`^\s*\d+:.*\swith\s+[(\[<][A-Z][a-z]{2}[)\]>]\s+(.+?)\s*-\s+orb:`)

// KeepSecondEnd arranges Astrolog's body report of two charts; it
// computes nothing. -RO <n> keeps every row with the body at either end, so the
// rows whose right end (chart 2) is not the body are
// dropped, their text unchanged. When anything was dropped the kept rows are
// counted 1..n again and the totals, which described the whole list, go with
// it.
func KeepSecondEnd(report string, o aspect.Object) (shown string, kept, total int) {
	return keepSide(report, o, aspectWithRow, secondNameWidth)
}

// aspectFirstRow matches one row of a cross aspect list and captures the name
// Astrolog printed for the FIRST chart's body, the one left of the sign.
var aspectFirstRow = regexp.MustCompile(`^\s*\d+:\s+(.+?)\s+[(\[<][A-Z][a-z]{2}[)\]>]\s+\S+\s+with\s`)

// KeepFirstEnd is KeepSecondEnd for a body of chart 1: the rows kept are those
// whose LEFT end is the body.
func KeepFirstEnd(report string, o aspect.Object) (shown string, kept, total int) {
	return keepSide(report, o, aspectFirstRow, firstNameWidth)
}

// secondNameWidth and firstNameWidth are the widths of the name columns right
// of "with" (ten cells) and left of the sign (seven) in an aspect list:
// Object.Cut at that width is the name as the list prints it.
const (
	secondNameWidth = 10
	firstNameWidth  = 7
)

// aspectRowNumber is the "  12:" that opens a numbered row.
var aspectRowNumber = regexp.MustCompile(`^\s*\d+:`)

func keepSide(report string, o aspect.Object, row *regexp.Regexp, width int) (shown string, kept, total int) {
	lines := strings.Split(report, "\n")
	keptLines := make([]string, 0, len(lines))
	for _, ln := range lines {
		if m := row.FindStringSubmatch(astrologstyle.StripSGR(ln)); m != nil {
			total++
			if !strings.EqualFold(m[1], o.Cut(width)) {
				continue
			}
			kept++
		}
		keptLines = append(keptLines, ln)
	}
	if kept == total {
		return report, kept, total
	}
	// Cut at the totals line ("Sum power: ..."), keeping the blank before it.
	for i, ln := range keptLines {
		if strings.HasPrefix(astrologstyle.StripSGR(ln), "Sum power:") {
			keptLines = keptLines[:i]
			break
		}
	}
	n := 0
	for i, ln := range keptLines {
		if loc := aspectRowNumber.FindStringIndex(astrologstyle.StripSGR(ln)); loc != nil {
			n++
			keptLines[i] = astrologstyle.Retext(ln, loc[1], fmt.Sprintf("%3d:", n))
		}
	}
	for len(keptLines) > 0 && astrologstyle.StripSGR(keptLines[len(keptLines)-1]) == "" {
		keptLines = keptLines[:len(keptLines)-1] // blank lines at the end, colours or none
	}
	return strings.Join(keptLines, "\n") + "\n", kept, total
}
