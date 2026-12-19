package astrolog

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/recipe"
)

// moonSplitRequest is the real-binary month request of the split tests: the
// Sun to Pluto with Chiron, November 2026 in UTC, no void marks asked of the
// void search (the rows' marks are stripped before they are compared).
func moonSplitRequest(t *testing.T) TimelineRequest {
	t.Helper()
	defaults, err := ReadDefaultSets(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return TimelineRequest{Clock: testClock,
		Year: 2026, Month: time.November, Zone: time.UTC,
		Objects:  recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}}, // Sun to Pluto with Chiron
		Defaults: defaults, Registry: testRegistry(t), AspectRegistry: testAspects(t),
	}
}

func lineSet(rows []TimelineRow) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Bare
	}
	slices.Sort(out)
	return out
}

// Rule 2: a real month, searched with Astrolog's Moon filter and searched
// without it then cut by the Go predicate, holds the same rows.
func TestMoonRowPredicateAgreesWithAstrologsFilter(t *testing.T) {
	needAstrolog(t)
	ctx := context.Background()
	moon, _ := testRegistry(t).ByName("Moon")

	filtered := moonSplitRequest(t)
	filtered.Moon = true
	want, _, err := computeTimeline(ctx, filtered, []TimelineSource{TimelineSky}, nil)
	if err != nil {
		t.Fatal(err)
	}

	// The unfiltered day searches, as the binary printed them.
	var mu sync.Mutex
	var raw []string
	tee := func(ctx context.Context, call BodyCall) (string, string, error) {
		out, command, err := RunTimelineSearch(ctx, call)
		if !slices.Contains(call.Argv(), "-~d") && slices.Contains(call.Argv(), "-qd") {
			mu.Lock()
			raw = append(raw, out)
			mu.Unlock()
		}
		return out, command, err
	}
	plain := moonSplitRequest(t)
	if _, _, err := computeTimeline(ctx, plain, []TimelineSource{TimelineSky}, tee); err != nil {
		t.Fatal(err)
	}
	var all, got []TimelineRow
	for _, out := range raw {
		rows, err := parseTimeline(out, time.UTC, plain.Registry, plain.AspectRegistry)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, rows...)
	}
	for _, r := range all {
		if IsMoonRow(r, moon.Number) {
			got = append(got, r)
		}
	}
	if len(want) == 0 || len(got) == 0 {
		t.Fatalf("filtered %d rows, predicate %d rows: the month holds Moon rows", len(want), len(got))
	}
	if a, b := lineSet(want), lineSet(got); !slices.Equal(a, b) {
		t.Errorf("Astrolog's filter and IsMoonRow disagree:\nfilter:    %d rows\npredicate: %d rows\nfirst filter-only/predicate-only: %v", len(a), len(b), symmetricDiff(a, b))
	}
}

func symmetricDiff(a, b []string) []string {
	var out []string
	for _, x := range a {
		if !slices.Contains(b, x) {
			out = append(out, "filter only: "+x)
		}
	}
	for _, x := range b {
		if !slices.Contains(a, x) {
			out = append(out, "predicate only: "+x)
		}
	}
	if len(out) > 4 {
		out = out[:4]
	}
	return out
}

// Rule 2: another body's sign change into the sign whose number is the Moon's
// is not a Moon row.
func TestMoonRowPredicateLeavesAnIngressIntoTheMoonsNumber(t *testing.T) {
	withClock(t, Clock{Hours: Hours12, Dates: MonthFirst})
	reg, aspects := testRegistry(t), testAspects(t)
	moon, _ := reg.ByName("Moon")
	// Sign 2 is Taurus, and the Moon's number is 2.
	rows, err := parseTimeline("Mon 11/ 2/2026  1:00am   Venus (Ari) --> Taurus\nMon 11/ 2/2026  2:00am    Moon (Ari) --> Taurus\nMon 11/ 2/2026  3:00am     Sun (Sco) Con [Sco] Venus\nMon 11/ 2/2026  4:00am   Venus (Sco) Sex [Cap] Moon\n", time.UTC, reg, aspects)
	if err != nil {
		t.Fatal(err)
	}
	want := []bool{false, true, false, true}
	for i, r := range rows {
		if got := IsMoonRow(r, moon.Number); got != want[i] {
			t.Errorf("IsMoonRow(%q) = %v, want %v", strings.TrimSpace(r.Line), got, want[i])
		}
	}
}

// Rule 1: the Timeline's sky leaves every Moon row but the phases, and each
// row it keeps is Astrolog's line word for word.
func TestTimelineSkyLeavesTheMoonRowsButPhases(t *testing.T) {
	needAstrolog(t)
	ctx := context.Background()
	moon, _ := testRegistry(t).ByName("Moon")
	req := moonSplitRequest(t)
	req.Voids = noVoids
	rows, _, err := computeTimeline(ctx, req, []TimelineSource{TimelineSky}, nil)
	if err != nil {
		t.Fatal(err)
	}
	phases := 0
	for _, r := range rows {
		if IsMoonRow(r, moon.Number) {
			if !IsPhaseRow(r) {
				t.Errorf("a Moon row stayed on the Timeline: %q", r.Line)
			}
			phases++
		}
	}
	if len(rows) != 22 || phases != 4 {
		t.Errorf("the Timeline's sky holds %d rows of which %d phases, want 22 and 4 (November 2026, Now alone)", len(rows), phases)
	}
}

// Rule 1 and 4: a phase row keeps its place, and the Moon list's own rows are
// not cut (105 for the same month).
func TestMoonListKeepsEveryMoonRow(t *testing.T) {
	needAstrolog(t)
	req := moonSplitRequest(t)
	req.Voids = noVoids
	req.Moon = true
	rows, _, err := computeTimeline(context.Background(), req, []TimelineSource{TimelineSky}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 105 {
		t.Errorf("the Moon list holds %d rows, want 105 (November 2026, Now alone)", len(rows))
	}
}
