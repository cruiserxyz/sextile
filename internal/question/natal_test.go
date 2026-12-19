package question

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/payload"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

var natalPlace = location.PlaceInfo{Name: "Amsterdam", Country: "NL", Lat: 52.3676, Lon: 4.9041, TZ: "Europe/Amsterdam"}

// specStub records every spec it is handed and answers with commands and err.
func specStub(specs *[]recipe.ChartSpec, commands []string, err error) *Probers {
	stub := ChartComputer(func(_ context.Context, spec recipe.ChartSpec) (payload.RawOutput, error) {
		*specs = append(*specs, spec)
		return payload.RawOutput{Positions: []aspect.Position{{Object: objSun, Longitude: 35.5}}, Commands: commands}, err
	})
	return &Probers{Full: stub, PositionsOnly: stub}
}

// A chart with no moment or no place is refused before any spawn.
func TestFirstCallNatalPositions_RefusesAZeroChart(t *testing.T) {
	var specs []recipe.ChartSpec
	for _, c := range []store.AnchorChart{{Place: natalPlace}, {When: time.Date(1990, 6, 15, 14, 30, 0, 0, time.UTC)}} {
		if _, err := FirstCallNatalPositions(context.Background(), specStub(&specs, nil, nil), c, Hellenistic); err == nil {
			t.Errorf("%+v: no error for a zero chart", c)
		}
	}
	if len(specs) != 0 {
		t.Errorf("the compute ran %d times for a zero chart", len(specs))
	}
}

// The chart is cast at its moment and place, with its zone for the header,
// its label, under the lens; an unloadable zone refuses before any spawn
// (old chart_zone_test.go).
func TestFirstCallNatalPositions_CastsTheChartInItsZone(t *testing.T) {
	when := time.Date(1990, 6, 15, 14, 30, 7, 999_500_000, time.UTC)
	var specs []recipe.ChartSpec
	bad := natalPlace
	bad.TZ = "Mars/Olympus_Mons"
	_, err := FirstCallNatalPositions(context.Background(), specStub(&specs, nil, nil), store.AnchorChart{When: when, Place: bad}, Hellenistic)
	if err == nil || !strings.Contains(err.Error(), "Mars/Olympus_Mons") {
		t.Fatalf("err = %v, want one naming the zone", err)
	}
	if len(specs) != 0 {
		t.Fatalf("the compute ran %d times for an unloadable zone", len(specs))
	}
	label := store.ReportLabel{Name: "Anna", Place: "Amsterdam, Netherlands"}
	if _, err := FirstCallNatalPositions(context.Background(), specStub(&specs, nil, nil), store.AnchorChart{When: when, Place: natalPlace, Label: label}, Hellenistic); err != nil {
		t.Fatal(err)
	}
	if len(specs) != 1 {
		t.Fatalf("computes = %d, want 1", len(specs))
	}
	src, ok := specs[0].Source.(recipe.MomentAtPlace)
	want := recipe.MomentAtPlace{JD: astrolog.SlotJD(when), Lon: natalPlace.Lon, Lat: natalPlace.Lat, TZ: natalPlace.TZ, Name: label.Name, Place: label.Place}
	if !ok || src != want {
		t.Errorf("source = %#v, want %#v (the chart's whole second, its zone and label)", specs[0].Source, want)
	}
	if specs[0].Houses != Hellenistic.Houses || specs[0].Zodiac != Hellenistic.Zodiac {
		t.Errorf("houses %v zodiac %v, want the lens's", specs[0].Houses, specs[0].Zodiac)
	}
}

// A chart that holds its file's record is cast from that record.
func TestFirstCallNatalPositions_CastsAFileChartFromItsRecord(t *testing.T) {
	record := "@AI780\n-qb Sep 23 1995 6:00pm DT 1E 11:34E 48:08N\n-zi \"Anna\" \"Munich, Germany\"\n"
	var specs []recipe.ChartSpec
	chart := store.AnchorChart{When: time.Date(1995, 9, 23, 16, 0, 0, 0, time.UTC), Place: natalPlace, Record: record}
	if _, err := FirstCallNatalPositions(context.Background(), specStub(&specs, nil, nil), chart, Hellenistic); err != nil {
		t.Fatal(err)
	}
	if src, ok := specs[0].Source.(recipe.FileChart); !ok || src.Record != record {
		t.Errorf("source = %#v, want the file's record", specs[0].Source)
	}
}

// The commands ride on the result as the compute completed them, and beside
// the wrapped error when it failed (old commands_test.go C11, C14).
func TestFirstCallNatalPositions_CarriesItsCommands(t *testing.T) {
	chart := store.AnchorChart{When: time.Date(1990, 6, 15, 14, 30, 0, 0, time.UTC), Place: natalPlace}
	var specs []recipe.ChartSpec
	want := []string{"first spawn", "second spawn"}
	res, err := FirstCallNatalPositions(context.Background(), specStub(&specs, want, nil), chart, Hellenistic)
	if err != nil || !slices.Equal(res.Commands, want) {
		t.Errorf("Commands = %q (err %v), want %q", res.Commands, err, want)
	}
	boom := errors.New("boom")
	ran := []string{"the spawn that ran"}
	res, err = FirstCallNatalPositions(context.Background(), specStub(&specs, ran, boom), chart, Hellenistic)
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	if !slices.Equal(res.Commands, ran) {
		t.Errorf("the commands were dropped on error: %q", res.Commands)
	}
}

// Astrolog's applying and separating verdicts pass through untouched, from
// one full compute and no probe (old phase_test.go).
func TestFirstCallNatalPositions_CarriesAstrologPhaseWithoutProbe(t *testing.T) {
	var full, probe int
	stub := func(calls *int) ChartComputer {
		return func(context.Context, recipe.ChartSpec) (payload.RawOutput, error) {
			*calls++
			applying := aspect.NewObjectAspect(objSun, objMoon, kindOf("Con"), aspect.Orb(2))
			applying.Applying = true
			separating := aspect.NewObjectAspect(objSun, objMars, kindOf("Tri"), aspect.Orb(1))
			return payload.RawOutput{Aspects: []aspect.Aspect{applying, separating}}, nil
		}
	}
	chart := store.AnchorChart{When: time.Date(1990, 6, 15, 14, 30, 0, 0, time.UTC), Place: natalPlace}
	res, err := FirstCallNatalPositions(context.Background(), &Probers{Full: stub(&full), PositionsOnly: stub(&probe)}, chart, Hellenistic)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Aspects) != 2 || !res.Aspects[0].Applying || res.Aspects[1].Applying {
		t.Errorf("Astrolog's phase verdicts were changed: %+v", res.Aspects)
	}
	if full != 1 || probe != 0 {
		t.Errorf("computer calls full=%d probe=%d, want 1/0", full, probe)
	}
}
