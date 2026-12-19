package astrolog

import (
	"context"
	"strings"
	"testing"

	"github.com/cruiserxyz/sextile/internal/astrologstyle"
	"github.com/cruiserxyz/sextile/internal/recipe"
)

// computeRawText is ComputeRawReport's text, the report without colours.
func computeRawText(ctx context.Context, spec recipe.ChartSpec, projection recipe.RawReport) (string, string, error) {
	r, command, err := ComputeRawReport(ctx, spec, projection)
	return r.Text, command, err
}

// TestARawReportCarriesAstrologsColours: Details' reports are asked with -k,
// as the chart call is, and come back as Astrolog's text and the same text in
// its colours.
func TestARawReportCarriesAstrologsColours(t *testing.T) {
	r, command, err := ComputeRawReport(context.Background(), hellenisticSpec(t), recipe.AspectsRawReport())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(command, " -k ") && !strings.HasSuffix(command, " -k") || strings.Contains(command, "-k0") {
		t.Errorf("the report is not asked with -k: %s", command)
	}
	if !strings.Contains(r.Colour, "\x1b[") || strings.Contains(r.Text, "\x1b[") {
		t.Errorf("colours: in Colour %v, in Text %v", strings.Contains(r.Colour, "\x1b["), strings.Contains(r.Text, "\x1b["))
	}
	if r.Shown() != r.Colour || strings.Contains(r.Text, "\xf8") || strings.Contains(r.Colour, "\xf8") {
		t.Errorf("Colour is not Text with colours, or a raw degree byte is left")
	}
}

// reportTextOf is Astrolog's stdout as the text Details shows.
func reportTextOf(stdout string) string { return astrologstyle.ReportOf(stdout).Text }
