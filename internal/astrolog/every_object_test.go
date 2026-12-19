package astrolog

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// Every object of Astrolog's own list, asked of every chart at the edges of
// time and place: each is cast, or named as left out, and the chart is never
// refused for one object's sake.
func TestEveryObjectIsCastOrNamed(t *testing.T) {
	needAstrolog(t)
	ctx := context.Background()
	reg, err := ObjectRegistry(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var all []int
	for _, o := range reg {
		all = append(all, o.Number)
	}
	files, err := filepath.Glob("testdata/moments/*.as")
	if err != nil || len(files) == 0 {
		t.Fatalf("no edge charts: %v", err)
	}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			spec := everyObjectSpec(t, f, reg, all)
			out, err := ComputeChart(ctx, spec)
			if err != nil {
				t.Fatalf("the chart was not cast: %v", err)
			}
			for _, o := range reg {
				cast := slices.ContainsFunc(out.Positions, func(p aspect.Position) bool { return p.Object.Number == o.Number })
				if left := slices.Contains(out.Unavailable, o.Name); cast == left {
					t.Errorf("%s (%d): cast %v, named as left out %v", o.Name, o.Number, cast, left)
				}
			}
			t.Logf("left out: %v", out.Unavailable)
		})
	}
}

// everyObjectSpec is the chart of file f with the objects nums.
func everyObjectSpec(t *testing.T, f string, reg aspect.Registry, nums []int) recipe.ChartSpec {
	t.Helper()
	raw, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	cf, err := ResolveChartBytes(context.Background(), raw, filepath.Base(f))
	if err != nil {
		t.Fatal(err)
	}
	spec, err := recipe.NewChartSpec(recipe.FileChart{Record: cf.Record, JD: cf.JD, Lon: cf.Lon, Lat: cf.Lat}, recipe.Placidus, recipe.Tropical, recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: nums})
	if err != nil {
		t.Fatal(err)
	}
	spec.Registry, spec.AspectRegistry = reg, testAspects(t)
	return spec
}

// Each object asked beside the Sun alone stands where the cast of them all has
// it, or is named as left out in both: its row is its own though another prints
// the same four letters, and its warning is read though no other warning
// stands beside it.
func TestAnObjectAloneIsTheOneAmongAll(t *testing.T) {
	needAstrolog(t)
	ctx := context.Background()
	reg, err := ObjectRegistry(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var all []int
	for _, o := range reg {
		all = append(all, o.Number)
	}
	for _, f := range []string{"BC-0050.as", "CoordsDecimal.as"} {
		t.Run(f, func(t *testing.T) {
			path := filepath.Join("testdata/moments", f)
			whole, err := ComputeChart(ctx, everyObjectSpec(t, path, reg, all))
			if err != nil {
				t.Fatal(err)
			}
			at := func(out []aspect.Position, n int) (aspect.Position, bool) {
				i := slices.IndexFunc(out, func(p aspect.Position) bool { return p.Object.Number == n })
				if i < 0 {
					return aspect.Position{}, false
				}
				return out[i], true
			}
			for _, o := range reg {
				if o.Number == 1 {
					continue
				}
				alone, err := ComputeChartPositionsOnly(ctx, everyObjectSpec(t, path, reg, []int{1, o.Number}))
				if err != nil {
					t.Errorf("%s (%d) beside the Sun: %v", o.Name, o.Number, err)
					continue
				}
				one, cast := at(alone.Positions, o.Number)
				many, among := at(whole.Positions, o.Number)
				if cast != among || one.Longitude != many.Longitude || one.Latitude != many.Latitude {
					t.Errorf("%s (%d): alone %v at %v, among all %v at %v", o.Name, o.Number, cast, one.Longitude, among, many.Longitude)
				}
			}
		})
	}
}
