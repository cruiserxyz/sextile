package question

import (
	"context"
	"fmt"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/recipe"
)

// Wheel asks Astrolog for the wheel picture of charts under lens, in format:
// one chart is a single wheel, two a bi-wheel (the first inside, with its
// houses). It answers the picture's bytes and the command of every Astrolog
// run that started, a failed one too.
func Wheel(ctx context.Context, charts []At, lens Lens, format recipe.ImageFormat) ([]byte, []string, error) {
	var spec recipe.ChartSpec
	var err error
	switch n := len(charts); {
	case n == 1:
		spec, err = lens.specAt(charts[0])
	case n == 2:
		spec, err = lens.comparisonSpecAt(charts[0], charts[1])
	default:
		return nil, nil, fmt.Errorf("question: a wheel of %d charts, want 1 or 2", n)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("question: wheel: %w", err)
	}
	render := recipe.DefaultWheelRender()
	render.Format = format
	return astrolog.RenderWheelImageCommands(ctx, spec, render)
}
