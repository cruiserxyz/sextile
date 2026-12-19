package question

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/astrologstyle"
	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// RawReportKind is the report context question exposes to the screen. question maps it
// to recipe's sealed projection while retaining ownership of ChartSpec
// construction; the UI never assembles Astrolog switches or recipe sources.
type RawReportKind uint8

const (
	RawReportChart RawReportKind = iota + 1
	RawReportBody
	// RawReportAspects is the chart's -aa list. The Details panel takes that
	// list from the frame it was parsed from (Result.AspectsReport) and never
	// asks this; the kind is for callers that want the report on its own (a
	// CLI, a debug dump).
	RawReportAspects
)

// RawReportRequest selects a single-chart raw report. Object is required only
// for RawReportBody and rejected for the other kinds.
type RawReportRequest struct {
	Kind   RawReportKind
	Object aspect.Object
	// Label is the chart's name and place as its report header prints them
	// (the specification C1); the zero value is the unnamed chart.
	Label store.ReportLabel
	// Record is the chart file's text for a chart cast from its file
	// (store.AnchorChart.Record); empty for Now.
	Record string
}

func (r RawReportRequest) projection() (recipe.RawReport, error) {
	var p recipe.RawReport
	switch r.Kind {
	case RawReportChart:
		if r.Object != (aspect.Object{}) {
			return p, fmt.Errorf("an object is only valid for a body report")
		}
		p = recipe.ChartRawReport()
	case RawReportBody:
		p = recipe.BodyRawReport(r.Object)
	case RawReportAspects:
		if r.Object != (aspect.Object{}) {
			return p, fmt.Errorf("an object is only valid for a body report")
		}
		p = recipe.AspectsRawReport()
	default:
		return p, fmt.Errorf("unknown report kind %d", int(r.Kind))
	}
	if err := p.Validate(); err != nil {
		return recipe.RawReport{}, err
	}
	return p, nil
}

// ComputeRawReport returns an unparsed Astrolog report for one moment at one
// place under lens, its text and the same text in Astrolog's colours,
// together with the command that produced it — carried from astrolog unchanged, and present beside the
// error whenever the spawn happened.
//
// Its errors open "lookup: ComputeRawReport:", as the old screen's do: the Log
// line "the report was not read, <why>" is compared with the old screen's.
func ComputeRawReport(ctx context.Context, when time.Time, place location.PlaceInfo, lens Lens, request RawReportRequest) (report astrologstyle.Report, command string, err error) {
	if request.Record == "" && !place.HasTimezone() {
		return astrologstyle.Report{}, "", fmt.Errorf("lookup: ComputeRawReport: place %q has no IANA timezone", place.Display())
	}
	projection, err := request.projection()
	if err != nil {
		return astrologstyle.Report{}, "", fmt.Errorf("lookup: ComputeRawReport: %w", err)
	}
	if request.Kind == RawReportChart {
		// Fenced: Astrolog 8.00's influence chart (-j) reads past its arrays
		// for every fixed star, so it dies or prints power in a wrong sign.
		// See Astrolog NEXT.md BUG 7, and docs/REFERENCE.md, Limits.
		// TestInfluenceChartBugSeven records which stars still end the run on
		// the Astrolog in use; no check for "fixed" holds on every build, so
		// retiring this line is a decision made against that entry, not a test
		// turning red.
		lens = lens.withoutStars()
	}
	spec, err := lens.localSpecAt(At{JD: astrolog.SlotJD(when), Place: place, Label: request.Label, Record: request.Record})
	if err != nil {
		return astrologstyle.Report{}, "", fmt.Errorf("lookup: ComputeRawReport: %w", err)
	}
	return astrolog.ComputeRawReport(ctx, spec, projection)
}

// InfluenceLeavesOut are the fixed stars the lens would draw that the chart
// report (Astrolog's influence chart) leaves out, as Astrolog's numbers,
// ascending; nil when none. The large log notes it once.
func (l Lens) InfluenceLeavesOut() []int {
	if !slices.ContainsFunc(l.Registry, func(o aspect.RegistryObject) bool { return o.Star }) {
		return nil
	}
	drawn, err := l.VisibleObjectNumbers()
	if err != nil {
		return nil
	}
	var out []int
	for _, n := range drawn {
		if l.Registry.IsStar(n) {
			out = append(out, n)
		}
	}
	return out
}

// withoutStars is the lens with no fixed star in its object policy, in any of
// the policy's forms. Under the host's default with deltas, a star is taken out
// of Add and put in Remove (a set operation that holds whatever the host's
// default lists). An explicit pick loses its stars; a pick of stars alone falls
// back to the lens's default set, as an empty pick does.
func (l Lens) withoutStars() Lens {
	var stars []int
	for _, o := range l.Registry {
		if o.Star {
			stars = append(stars, o.Number)
		}
	}
	if len(stars) == 0 {
		return l
	}
	p := l.Objects
	if p.Baseline == recipe.Explicit {
		if len(p.Selection) == 0 {
			return l
		}
		kept := make([]int, 0, len(p.Selection))
		for _, n := range p.Selection {
			if !l.Registry.IsStar(n) {
				kept = append(kept, n)
			}
		}
		if len(kept) > 0 {
			p.Selection = kept
			l.Objects = p
			return l
		}
		fallback := Hellenistic.Objects
		fallback.Nodes, fallback.Only = p.Nodes, p.Only
		p = fallback
	}
	add := make([]int, 0, len(p.Add))
	for _, n := range p.Add.Members() {
		if !l.Registry.IsStar(n) {
			add = append(add, n)
		}
	}
	p.Add = recipe.NewObjectSet(add...)
	p.Remove = recipe.NewObjectSet(append(p.Remove.Members(), stars...)...)
	l.Objects = p
	return l
}

// astrologHeader is the opening of the first line of an Astrolog text report,
// "Astrolog 8.00 chart ", up to and including the space before what follows.
var astrologHeader = regexp.MustCompile(`^Astrolog [0-9]+\.[0-9]+ chart `)

// DetailsReport arranges an Astrolog text report for Details: on its first line
// "Astrolog <version> chart " becomes "Chart ". A report whose first line does
// not open that way, and every other line, is returned as Astrolog printed it.
// Every report Details shows passes through here once, so what Details copies
// is what it shows. The header is read in the text without colours, and
// report's colours are kept (astrologstyle.Retext).
func DetailsReport(report string) string {
	first, rest, more := strings.Cut(report, "\n")
	loc := astrologHeader.FindStringIndex(astrologstyle.StripSGR(first))
	if loc == nil {
		return report
	}
	first = astrologstyle.Retext(first, loc[1], "Chart ")
	if !more {
		return first
	}
	return first + "\n" + rest
}
