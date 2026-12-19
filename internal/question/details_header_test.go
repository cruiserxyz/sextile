package question

import (
	"strings"
	"testing"
)

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

// checkDetailsHeader holds, for one real Astrolog report, that the first line
// now opens "Chart " where Astrolog printed "Astrolog <version> chart ", and
// that every later line is byte for byte Astrolog's.
func checkDetailsHeader(t *testing.T, name, raw string) {
	t.Helper()
	if !strings.HasPrefix(raw, "Astrolog ") {
		t.Fatalf("%s: Astrolog's first line is %q, the test needs its header", name, firstLine(raw))
	}
	got := DetailsReport(raw)
	if !strings.HasPrefix(firstLine(got), "Chart ") || strings.Contains(firstLine(got), "Astrolog") {
		t.Errorf("%s: first line is %q, want it opening \"Chart \"", name, firstLine(got))
	}
	_, rawRest, _ := strings.Cut(raw, "\n")
	_, gotRest, _ := strings.Cut(got, "\n")
	if gotRest != rawRest {
		t.Errorf("%s: lines after the first changed", name)
	}
}

func TestDetailsReportKeepsOtherFirstLines(t *testing.T) {
	for _, in := range []string{
		"Astrolog 8.00: Sat Nov 21, 2026\nrest\n",
		"Planet: Sun\nAstrolog 8.00 chart for X\n",
		"astrolog 8.00 chart for X\n",
		"Astrolog 8 chart for X\n",
		" Astrolog 8.00 chart for X\n",
		"Astrolog 8.00 chart",
		"",
	} {
		if got := DetailsReport(in); got != in {
			t.Errorf("DetailsReport(%q) = %q, want it unchanged", in, got)
		}
	}
}

func TestDetailsReportSwapsOnlyTheFirstLinePrefix(t *testing.T) {
	in := "Astrolog 8.00 chart for Johannes Kepler\nAstrolog 8.00 chart for again\n"
	want := "Chart for Johannes Kepler\nAstrolog 8.00 chart for again\n"
	if got := DetailsReport(in); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := DetailsReport("Astrolog 8.00 chart (Composite)\nx\n"); got != "Chart (Composite)\nx\n" {
		t.Errorf("composite: got %q", got)
	}
}

// The header of a report in Astrolog's colours is read in its text and
// rewritten with its colours kept.
func TestDetailsReportKeepsTheColours(t *testing.T) {
	in := "\x1b[0m\x1b[1;37mAstrolog 8.00 chart for Anna\n\x1b[0m  1: x\n"
	if got, want := DetailsReport(in), "\x1b[0m\x1b[1;37mChart for Anna\n\x1b[0m  1: x\n"; got != want {
		t.Fatalf("DetailsReport = %q, want %q", got, want)
	}
}
