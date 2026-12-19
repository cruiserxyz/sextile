package astrolog

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/cruiserxyz/sextile/internal/recipe"
)

// A quoted label that starts with ";" is the switch's argument, as the guard
// and Astrolog read it, not a comment: the inline record keeps it, and the
// chart casts as the same chart with a plain place does, a chosen zodiac
// after the record included.
func TestASemicolonLabelStaysInTheRecord(t *testing.T) {
	const head = "@AI800  ; Astrolog chart info.\n-qb Sep 23 1995 6:00:00pm DT 1E 11:34E 48:08N\n"
	// The rest of the line after the label is read too: a house system and
	// a zodiac, which FileZodiac reads.
	guarded, _, err := GuardChartFile(head + "-zi \"Anna\" \";Berlin\" -c Koch =s 2.5\n")
	if err != nil {
		t.Fatalf("fixture: the guard refused the file: %v", err)
	}
	rec := InlineRecord(guarded)
	if i := slices.Index(rec, "-zi"); i < 0 || !slices.Equal(rec[i:], []string{"-zi", "Anna", ";Berlin", "-c", "Koch", "=s", "2.5"}) {
		t.Errorf("the record Astrolog gets is %q, want -zi Anna ;Berlin -c Koch =s 2.5", rec)
	}
	if set, z := FileZodiac(guarded); !set || z != recipe.SiderealAt(2.5) {
		t.Errorf("FileZodiac reads %v %v after the label, want the file's 2.5", set, z.Name())
	}

	needAstrolog(t)
	dir := t.TempDir()
	read := func(name, zi string) ChartFile {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(head+zi+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		cf, err := ResolveChartFile(context.Background(), p)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return cf
	}
	semi, plain := read("semi.as", `-zi "Anna" ";Berlin"`), read("plain.as", `-zi "Anna" "Berlin"`)
	cast := func(cf ChartFile, z recipe.Zodiac) castResult {
		return castChart(t, fixtureSpec(t, recipe.FileChart{Record: cf.Record, JD: cf.JD, Lon: cf.Lon, Lat: cf.Lat, ZodiacChosen: true}, recipe.Placidus, z))
	}
	if sameCast(cast(plain, recipe.Lahiri), cast(plain, recipe.Tropical)) {
		t.Fatal("fixture: the chosen Lahiri does not reach the cast")
	}
	if !sameCast(cast(semi, recipe.Lahiri), cast(plain, recipe.Lahiri)) {
		t.Error("the chart with the place \";Berlin\" casts unlike the same chart with \"Berlin\", Lahiri chosen")
	}
}
