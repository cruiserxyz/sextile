package question

// A slot's name and place for Astrolog.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/store"
)

// A library chart's report label is its file's own title and the place text
// the chart list shows, from the one read that resolves the moment. An
// untitled file shows its stem in the list and sends Astrolog nothing.
func TestSlotNameAndPlaceForAstrolog(t *testing.T) {
	dir := useLibraryDir(t)
	writeChartFile(t, dir, "titled.as", munichChart)
	writeChartFile(t, dir, "untitled.as", "@AI780  ; test\n-qb Sep 23 1995 6:00pm DT 1E 11:34E 48:08N\n")
	writeChartFile(t, dir, "empty-zi.as", "@AI780  ; test\n-qb Sep 23 1995 6:00pm DT 1E 11:34E 48:08N\n-zi \"\" \"Somewhere\"\n")
	writeChartFile(t, dir, "twice.as", "@AI780  ; test\n-qb Sep 23 1995 6:00pm DT 1E 11:34E 48:08N\n-zi \"First\" \"x\"\n-zi \"Last\" \"y\"\n")

	lib, err := LoadChartLibrary()
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]store.NamedChart{}
	for _, c := range lib.Charts {
		rows[c.Source.File] = c
	}
	for _, tc := range []struct {
		file         string
		listedName   string
		untitled     bool
		wantLabel    store.ReportLabel
		wantListedAs string
	}{
		{"titled.as", "Test Person", false, store.ReportLabel{Name: "Test Person", Place: "Munich, Germany"}, "Munich, Germany"},
		{"untitled.as", "untitled", true, store.ReportLabel{}, "11°34'E 48°08'N"},
		{"empty-zi.as", "empty-zi", true, store.ReportLabel{}, "Somewhere"},
		{"twice.as", "Last", false, store.ReportLabel{Name: "Last", Place: "y"}, "y"},
	} {
		row, ok := rows[tc.file]
		if !ok {
			t.Fatalf("%s is not in the library: %+v", tc.file, lib.Drops)
		}
		if row.Name != tc.listedName || row.Untitled != tc.untitled {
			t.Fatalf("%s: the list shows %q (untitled %v), want %q (%v)", tc.file, row.Name, row.Untitled, tc.listedName, tc.untitled)
		}
		if got := row.Place.Display(); got != tc.wantListedAs {
			t.Fatalf("%s: the list shows the place %q, want %q", tc.file, got, tc.wantListedAs)
		}
		picked, err := ResolvePickedChart(context.Background(), row)
		if err != nil {
			t.Fatalf("%s: %v", tc.file, err)
		}
		if picked.Label != tc.wantLabel {
			t.Errorf("%s: label %+v, want %+v", tc.file, picked.Label, tc.wantLabel)
		}
		if picked.Place.Display() != tc.wantListedAs {
			t.Errorf("%s: resolved place %+v, want the list's %q", tc.file, picked.Place, tc.wantListedAs)
		}
	}
}

// Name, place and moment are one read: a file replaced between the listing and
// the pick gives the replacement's name WITH the replacement's moment.
func TestResolveReadsNameMomentAndPlaceTogether(t *testing.T) {
	dir := useLibraryDir(t)
	writeChartFile(t, dir, "client.as", munichChart)
	lib, err := LoadChartLibrary()
	if err != nil || len(lib.Charts) != 1 {
		t.Fatalf("library: %v %+v", err, lib)
	}
	row := lib.Charts[0]
	// The file is replaced by another client's, born elsewhere.
	writeChartFile(t, dir, "client.as", "@AI780  ; test\n-qb Jan 1 2001 9:00am ST 0W 13:24E 52:31N\n-zi \"Other Client\" \"Berlin\"\n")
	picked, err := ResolvePickedChart(context.Background(), row)
	if err != nil {
		t.Fatal(err)
	}
	if picked.Label.Name != "Other Client" || strings.Contains(picked.Label.Place, "Munich") || picked.Label.Place != picked.Place.Display() {
		t.Errorf("label %+v is not the replacement's", picked.Label)
	}
	if picked.When.Year() != 2001 {
		t.Errorf("moment %v is not the replacement's", picked.When)
	}
	if picked.Place.Name != "Berlin" || picked.Place.Lon < 13 {
		t.Errorf("resolved place %+v is not the replacement's", picked.Place)
	}
}

// A title and a place of exactly 54 bytes survive a retitle whole, read back by
// the library's reader AND by the live binary; 55 is refused with a
// LabelTooLongError.
func TestRetitleLongLabelsRoundTrip(t *testing.T) {
	needLiveAstrolog(t)
	atBound := strings.Repeat("T", 54)
	over := strings.Repeat("T", 55)
	t.Run("retitle", func(t *testing.T) {
		dir := useLibraryDir(t)
		writeChartFile(t, dir, "munich.as", munichChart)
		src := filepath.Join(dir, "munich.as")
		record, err := astrolog.RetitleRecord(context.Background(), src, atBound, atBound)
		if err != nil {
			t.Fatal(err)
		}
		dest := filepath.Join(t.TempDir(), "out.as")
		if err := os.WriteFile(dest, record, 0o600); err != nil {
			t.Fatal(err)
		}
		h, err := astrolog.ReadChartFileHeader(dest)
		if err != nil {
			t.Fatal(err)
		}
		if h.Name != atBound || h.PlaceLabel != atBound {
			t.Errorf("retitled and read back as %d/%d bytes, want 54/54", len(h.Name), len(h.PlaceLabel))
		}
		if _, err := astrolog.ResolveChartFile(context.Background(), dest); err != nil {
			t.Errorf("Astrolog cannot read back what was retitled at the bound: %v", err)
		}
		var long *astrolog.LabelTooLongError
		if _, err := astrolog.RetitleRecord(context.Background(), src, over, atBound); !errors.As(err, &long) {
			t.Errorf("a 55-byte title got %v, want a LabelTooLongError", err)
		}
		if _, err := astrolog.RetitleRecord(context.Background(), src, atBound, over); !errors.As(err, &long) || long.Bytes != 55 || long.What != "place" {
			t.Errorf("a 55-byte place got %v, want a LabelTooLongError of 55 bytes", err)
		}
	})
}

func needLiveAstrolog(t *testing.T) {
	t.Helper()
	needAstrolog(t)
}
