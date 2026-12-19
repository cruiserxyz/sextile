package store

import (
	"fmt"
	"math"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/location"
)

// All chart values in this file are constructed synthetic test inputs.

// sessionSandbox points every Sextile folder at a temp directory and returns a
// folder for a test's own files. Every test here writes real files, so the
// isolation is not optional: without it the suite would write into the
// operator's own sessions on any host that has them.
func sessionSandbox(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "data"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "state"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv("HOME", filepath.Join(dir, "home"))
	t.Setenv("SEXTILE_CHARTS_DIR", filepath.Join(dir, "charts"))
	return filepath.Join(dir, "plain")
}

// oneSlot is the session shape every test below used to build by hand: one
// anchored chart, with the selection and bodies it carried.
func oneSlot(c SessionChart, selected bool, bodies ...string) []SessionSlot {
	return []SessionSlot{{Chart: c, Usable: true, Selected: selected, Bodies: bodies}}
}

func fixtureChart() SessionChart {
	return SessionChart{
		ID:   "fixture-one",
		Name: "Constructed One",
		When: time.Date(2001, 2, 3, 4, 5, 0, 0, time.UTC),
		Place: location.PlaceInfo{
			Name: "Test Bay", Country: "TS", Lat: 12.34, Lon: 56.78, TZ: "Etc/UTC",
		},
	}
}

func assertSessionEqual(t *testing.T, got, want Session) {
	t.Helper()
	if len(got.Slots) != len(want.Slots) {
		t.Fatalf("%d slots came back, want %d", len(got.Slots), len(want.Slots))
	}
	for i := range want.Slots {
		w, g := want.Slots[i], got.Slots[i]
		if !g.Chart.When.Equal(w.Chart.When.UTC().Truncate(time.Second)) {
			t.Errorf("slot %d When = %v, want %v", i, g.Chart.When, w.Chart.When)
		}
		wc, gc := w.Chart, g.Chart
		wc.When, gc.When = time.Time{}, time.Time{}
		if !reflect.DeepEqual(gc, wc) {
			t.Errorf("slot %d Chart =\n  %+v\nwant\n  %+v", i, gc, wc)
		}
		if g.Selected != w.Selected {
			t.Errorf("slot %d Selected = %v, want %v", i, g.Selected, w.Selected)
		}
		if !sameBodies(g.Bodies, w.Bodies) {
			t.Errorf("slot %d Bodies = %v, want %v", i, g.Bodies, w.Bodies)
		}
	}
	if got.FloatingSelected != want.FloatingSelected {
		t.Errorf("FloatingSelected = %v, want %v", got.FloatingSelected, want.FloatingSelected)
	}
	if !sameBodies(got.FloatingBodies, want.FloatingBodies) {
		t.Errorf("FloatingBodies = %v, want %v", got.FloatingBodies, want.FloatingBodies)
	}
}

func sameBodies(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// listSession is three synthetic anchored slots with distinct identities,
// moments, places, selections and marks, plus a marked floating slot.
func listSession() Session {
	// The second chart is dated 44 BC, the third in the year 12345 and carries a
	// 70 KiB name: the reader takes any year the chart reader does and any line
	// the writer can produce in practice.
	mk := func(n int, kind ChartKind, file string) SessionChart {
		return SessionChart{
			ID:   fmt.Sprintf("synthetic-%d", n),
			Name: fmt.Sprintf("Synthetic %d", n),
			When: time.Date(1970+n, time.Month(n), 10+n, 6, n, 0, 0, time.UTC),
			Place: location.PlaceInfo{
				Name: fmt.Sprintf("Testford %d", n), Country: "TS",
				Lat: 40.5 + float64(n), Lon: -70.25 - float64(n), TZ: "America/New_York",
			},
			Source: ChartSource{Kind: kind, File: file},
		}
	}
	bc := mk(2, ChartKindNone, "")
	bc.When = time.Date(-43, 3, 15, 12, 0, 0, 0, time.UTC)
	far := mk(3, ChartKindFile, "synthetic-3.as")
	far.When = time.Date(12345, 6, 7, 8, 9, 10, 0, time.UTC)
	far.Name = strings.Repeat("L", 70*1024)
	first := mk(1, ChartKindFile, "synthetic-1.as")
	first.When = time.Date(100000, 1, 2, 3, 4, 5, 0, time.UTC) // six digits: the writer has no year bound
	return Session{
		Slots: []SessionSlot{
			{Chart: first, Usable: true, Selected: true, Bodies: []string{"Sun"}},
			{Chart: bc, Usable: true, Bodies: []string{"Moon", "Mars"}},
			{Chart: far, Usable: true, Selected: true},
		},
		FloatingSelected: true,
		FloatingBodies:   []string{"Venus"},
	}
}

// strictChart is a usable synthetic chart; the tests below write it with the
// production writer, so every line of it is in the form the writer emits.
func strictChart(n int) SessionChart {
	return SessionChart{
		ID:   fmt.Sprintf("client-%d", n),
		Name: fmt.Sprintf("Client %d", n),
		When: time.Date(1960+n, time.Month(n), 10+n, 6, n, 0, 0, time.UTC),
		Place: location.PlaceInfo{
			Name: fmt.Sprintf("Place %d", n), Country: "TS", Lat: 10 + float64(n), Lon: 20 + float64(n), TZ: "Europe/Berlin",
		},
	}
}

// chartsText writes charts through the production writer, in list order.
func chartsText(slots ...SessionSlot) string {
	return formatIndex(Session{Name: "scratch", Slots: slots})
}

// SessionChart.Usable is the single bar a chart must clear to anchor, whether
// it arrived from the session file or from the live library. A row the library
// happily lists but that cannot anchor must fail it.
func TestSessionChartUsableIsTheOneBar(t *testing.T) {
	full := SessionChart{
		Name: "Constructed One", When: time.Date(2001, 3, 14, 11, 30, 0, 0, time.UTC),
		Place: location.PlaceInfo{Name: "Test Bay", Country: "DE", Lat: 48.4, Lon: 10, TZ: "Europe/Berlin"},
	}
	if !full.Usable() {
		t.Fatalf("a complete record was refused: %+v", full)
	}
	if reason := full.UnusableReason(); reason != "" {
		t.Fatalf("a complete record was given a reason to refuse it: %q", reason)
	}
	cases := []struct {
		name   string
		break_ func(SessionChart) SessionChart
		reason string
	}{
		{"no label", func(c SessionChart) SessionChart { c.Name = ""; return c }, "no name"},
		{"no moment", func(c SessionChart) SessionChart { c.When = time.Time{}; return c }, "no time"},
		{"no place name", func(c SessionChart) SessionChart { c.Place.Name = ""; return c }, "no place"},
		{"a latitude that is not a number", func(c SessionChart) SessionChart {
			c.Place.Lat = math.NaN()
			return c
		}, "no coordinates"},
		{"an infinite longitude", func(c SessionChart) SessionChart {
			c.Place.Lon = math.Inf(1)
			return c
		}, "no coordinates"},
		{"no timezone", func(c SessionChart) SessionChart { c.Place.TZ = ""; return c }, "an unknown time zone"},
		{"a timezone the host does not have", func(c SessionChart) SessionChart {
			c.Place.TZ = "Mars/Olympus_Mons"
			return c
		}, "an unknown time zone"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			broken := tc.break_(full)
			if broken.Usable() {
				t.Errorf("Usable() accepted %+v", broken)
			}
			// The refusal has to NAME what it refused over. A pick that says
			// only "no" leaves the astrologer opening files at random, and a
			// reason that names the wrong key sends them to edit a line that
			// was never the problem.
			if got := broken.UnusableReason(); got != tc.reason {
				t.Errorf("UnusableReason() = %q, want %q (record %+v)", got, tc.reason, broken)
			}
		})
	}
}

// The wire names are their own constants so a renumbered enum cannot silently
// turn one kind of file into another across a relaunch. An unknown name reads
// as ChartKindNone, which is what String() writes for anything that is not a
// .as, so the two agree in both directions. "yaml" is one of those unknown
// names now: a record written when YAML charts existed names no file this
// build reads.
func TestChartKindWireNamesRoundTrip(t *testing.T) {
	for _, kind := range []ChartKind{ChartKindNone, ChartKindFile} {
		if got := ParseChartKind(kind.String()); got != kind {
			t.Errorf("ParseChartKind(%q) = %v, want %v", kind.String(), got, kind)
		}
	}
	for _, unknown := range []string{"", "yaml", "toml", "DAT", "1"} {
		if got := ParseChartKind(unknown); got != ChartKindNone {
			t.Errorf("ParseChartKind(%q) = %v, want ChartKindNone", unknown, got)
		}
	}
}

// testIndexPath is the index of the sandbox's scratch session.
func testIndexPath() string { return filepath.Join(scratchDir(), indexFile) }

// saveTestIndex writes s as the scratch session's index, through a session
// handle: the transaction, the lock and the checks a real write goes through.
func saveTestIndex(t *testing.T, s Session) error {
	t.Helper()
	h, err := OpenScratch(ChartsDir())
	if err != nil {
		return err
	}
	defer h.Close()
	return h.Write(s)
}

// loadTestIndex opens scratch through a session handle and returns the session
// it read: whole, or an error.
func loadTestIndex(t *testing.T) (Session, bool, error) {
	t.Helper()
	h, err := OpenScratch(ChartsDir())
	if err != nil {
		return Session{}, false, err
	}
	defer h.Close()
	return h.Session(), true, nil
}

func mustTime(t *testing.T, v string) time.Time {
	t.Helper()
	ts, err := time.Parse(time.RFC3339, v)
	if err != nil {
		t.Fatal(err)
	}
	return ts
}
