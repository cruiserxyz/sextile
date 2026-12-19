package question

import (
	"context"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

func TestComputeRawReportRejectsInvalidRequestBeforeSpawn(t *testing.T) {
	place := location.PlaceInfo{Name: "Berlin", Country: "DE", Lat: 52.52, Lon: 13.405, TZ: "Europe/Berlin"}
	when := time.Date(2000, 1, 1, 12, 0, 0, 0, time.UTC)
	for _, request := range []RawReportRequest{
		{},
		{Kind: RawReportBody, Object: aspect.Object{}},
		{Kind: RawReportChart, Object: objMoon},
		{Kind: RawReportAspects, Object: objMoon},
	} {
		if _, _, err := ComputeRawReport(context.Background(), when, place, Hellenistic, request); err == nil {
			t.Errorf("invalid request %+v was accepted", request)
		}
	}
}

func TestComputeRawReportRejectsUntimedPlace(t *testing.T) {
	_, _, err := ComputeRawReport(
		context.Background(), time.Now(), location.PlaceInfo{Name: "Nowhere"}, Hellenistic,
		RawReportRequest{Kind: RawReportChart},
	)
	if err == nil {
		t.Fatal("raw report must reject a place without an IANA timezone")
	}
}

func TestComputeRawReportsAgainstLiveAstrolog(t *testing.T) {
	needAstrolog(t)
	place := location.PlaceInfo{Name: "London", Country: "GB", Lat: 51.5074, Lon: -0.1278, TZ: "Europe/London"}
	when := time.Date(2000, 1, 1, 12, 0, 0, 0, time.UTC)
	cases := []RawReportRequest{
		{Kind: RawReportChart},
		{Kind: RawReportBody, Object: objMoon},
		{Kind: RawReportAspects},
	}
	for _, request := range cases {
		raw, _, err := ComputeRawReport(context.Background(), when, place, Hellenistic, request)
		if err != nil {
			t.Fatalf("ComputeRawReport(%v): %v", request.Kind, err)
		}
		if strings.TrimSpace(raw.Text) == "" {
			t.Errorf("ComputeRawReport(%v) returned empty output", request.Kind)
		}
		if strings.Contains(raw.Text, "\x1b[") || !strings.Contains(raw.Colour, "\x1b[") || raw.Shown() != raw.Colour {
			t.Errorf("ComputeRawReport(%v): the text has colours, or the coloured text is not the text in colour", request.Kind)
		}
	}
}

// The chart report is Astrolog's influence chart, with the sign and house
// sections present. This is the end-to-end proof that the forced
// `=j0` beats whatever the host's astrolog.as sets: a bare `-j0` would
// toggle those sections OFF on a default installation.
func TestChartRawReportIsInfluenceChart(t *testing.T) {
	needAstrolog(t)
	place := location.PlaceInfo{Name: "London", Country: "GB", Lat: 51.5074, Lon: -0.1278, TZ: "Europe/London"}
	when := time.Date(2000, 1, 1, 12, 0, 0, 0, time.UTC)
	report, _, err := ComputeRawReport(context.Background(), when, place, Hellenistic, RawReportRequest{Kind: RawReportChart})
	raw := report.Text
	if err != nil {
		t.Fatalf("ComputeRawReport: %v", err)
	}
	for _, want := range []string{"Planet:", "Total:", "Sign:", "Element", "House:", "Angular"} {
		if !strings.Contains(raw, want) {
			t.Errorf("influence chart missing %q:\n%s", want, raw)
		}
	}
	// The -v listing it replaced is gone.
	if strings.Contains(raw, "House cusp") {
		t.Errorf("chart report is still the -v position listing:\n%s", raw)
	}
}

// aspectRowRE matches one numbered row of an Astrolog aspect list.
var aspectRowRE = regexp.MustCompile(`^\s*\d+:`)
