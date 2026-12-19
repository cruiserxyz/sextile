package question

import (
	"context"
	"math"
	"path/filepath"
	"strings"

	"github.com/cruiserxyz/sextile/internal/astrolog"
)

// session_copy.go is what the session's copies need from Astrolog: a staged
// copy read back before it is published, and two versions of one chart compared
// on what Astrolog read, never on the bytes.

// CheckStaged is the read of a staged copy: Astrolog must be able to read the
// chart. It writes nothing.
func CheckStaged(ctx context.Context, path string) error {
	_, err := astrolog.ResolveChartFile(ctx, path)
	return err
}

// ChartDifferences says what differs between the copy at copyPath and a
// version of the pool file held in memory, comparing the parsed charts: the
// moment (Astrolog's Julian Day of it), the place (its label and coordinates)
// and the name. A file that differs only in bytes, such as spacing or a
// comment, differs in nothing. The words are "moment", "place" and "name", in
// that order. The title is the copy's own, as the session shows it.
func ChartDifferences(ctx context.Context, copyPath string, pool []byte, poolName string) (title string, what []string, err error) {
	a, err := astrolog.ResolveChartFile(ctx, copyPath)
	if err != nil {
		return "", nil, err
	}
	b, err := astrolog.ResolveChartBytes(ctx, pool, poolName)
	if err != nil {
		return "", nil, err
	}
	if a.JD != b.JD || !a.WhenUTC.Equal(b.WhenUTC) {
		what = append(what, "moment")
	}
	if a.PlaceLabel != b.PlaceLabel || !sameDegrees(a.Lon, b.Lon) || !sameDegrees(a.Lat, b.Lat) {
		what = append(what, "place")
	}
	if a.Name != b.Name {
		what = append(what, "name")
	}
	title = a.Name
	if title == "" {
		title = strings.TrimSuffix(poolName, filepath.Ext(poolName))
	}
	return title, what, nil
}

func sameDegrees(a, b float64) bool { return math.Abs(a-b) < 1e-9 }
