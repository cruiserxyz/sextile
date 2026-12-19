package question

import (
	"context"
	"fmt"

	"github.com/cruiserxyz/sextile/internal/store"
)

// FirstCallNatalPositions is the single-chart query for an anchored chart: it
// casts chart (its moment and place, or its file's record) under lens and
// returns the positions with the chart's own aspects in a Result, as
// FirstCallTransits does for a moment.
//
// Errors are wrapped with %w; a spawn that ran and then failed keeps its
// command beside the error.
func FirstCallNatalPositions(ctx context.Context, probers *Probers, chart store.AnchorChart, lens Lens) (Result, error) {
	if chart.IsZero() {
		return Result{}, fmt.Errorf("question: FirstCallNatalPositions: chart is zero")
	}
	spec, err := lens.chartSpecAt(AtChart(chart))
	if err != nil {
		return Result{}, fmt.Errorf("question: FirstCallNatalPositions: %w", err)
	}
	raw, err := probers.full()(ctx, spec)
	if err != nil {
		return Result{Commands: raw.Commands}, fmt.Errorf("question: FirstCallNatalPositions: %w", err)
	}
	// Applying/separating arrives on each aspect from Astrolog's -aa list
	// (the chart's own velocities at its moment); no t+ε probe.
	return Result{
		Positions:     raw.Positions,
		BodyStyles:    raw.BodyStyles,
		Aspects:       raw.Aspects,
		AspectStyles:  raw.AspectStyles,
		AspectsReport: raw.AspectsReport,
		AspectsColour: raw.AspectsColour,
		Commands:      raw.Commands,
		Calls:         raw.Commands,
		Source:        raw.PositionsCommand,
		AspectsSource: raw.AspectsCommand,
		Cusps:         raw.Cusps,
		HousesUsed:    raw.HousesUsed,
		Nodes:         raw.Nodes,
		Unavailable:   raw.Unavailable,
		LeftOutLines:  raw.LeftOutLines,
	}, nil
}
