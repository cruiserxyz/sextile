package screen

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/features/choosers"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
)

// The Moon's lane when the screen forgets (forgetMemory): a resize or an Esc
// that takes Details off the screen, a change of the open charts. The chart
// drawn is the same, so its lane keeps its answer: a dot there would say an
// answer is on its way, and none is asked (rule I1).

// moonWord is the Moon's lane word as Bodies draws it.
func moonWord(t *testing.T, m Model) string {
	t.Helper()
	moon, ok := m.sit.Lens().Registry.ByName("Moon")
	if !ok {
		t.Fatal("no Moon in the registry")
	}
	return m.moonLane()[moon.Number]
}

// laneScreen is the screen on 24 October 2026, 09:00 in Berlin, its Moon's
// lane answered: not void.
func laneScreen(t *testing.T) *driver {
	t.Helper()
	probeStub(t, nil)
	d := clockScreen(t, berlinAt(t, 2026, time.October, 24, 9, 0), withLane(offline(Options{})))
	if got := moonWord(t, d.m); got != panel.MoonLaneNone {
		t.Fatalf("at the start the Moon's lane says %q, want %q", got, panel.MoonLaneNone)
	}
	if len(d.m.voids.all()) == 0 {
		t.Fatal("at the start the screen holds no void month")
	}
	return d
}

// moonRow is the Moon's row of Bodies as drawn.
func moonRow(t *testing.T, m Model) string {
	t.Helper()
	for _, l := range strings.Split(ansi.Strip(m.View()), "\n") {
		if i := strings.Index(l, "☽ Moon"); i >= 0 {
			return strings.SplitN(l[i:], "│", 2)[0]
		}
	}
	t.Fatalf("no Moon row on the screen:\n%s", ansi.Strip(m.View()))
	return ""
}

// The Moon's row keeps its answer while Details leaves the screen and comes
// back, by a resize or by Esc and Enter, and nothing is searched for it.
func TestTheMoonsLaneKeepsItsAnswerWithoutDetails(t *testing.T) {
	small := tea.WindowSizeMsg{Width: 80, Height: 24}
	for _, c := range []struct {
		name       string
		hide, show func(d *driver)
	}{
		{"a resize", func(d *driver) { d.send(small).settle() },
			func(d *driver) { d.send(tea.WindowSizeMsg{Width: 132, Height: 40}).settle() }},
		{"Esc and Enter", func(d *driver) { d.send(small).settle(); d.key("3").key("enter").key("esc") },
			func(d *driver) { d.key("enter") }},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := laneScreen(t)
			searched := countVoidSearches(t)
			for _, step := range []struct {
				name  string
				do    func(*driver)
				shown bool
			}{{"off", c.hide, false}, {"back", c.show, true}} {
				step.do(d)
				if d.m.detailsShown() != step.shown {
					t.Fatalf("Details %s: shown %v", step.name, d.m.detailsShown())
				}
				if row := moonRow(t, d.m); strings.Contains(row, panel.MoonLanePending) {
					t.Errorf("with Details %s the Moon's row waits: %q", step.name, row)
				}
			}
			if *searched != 0 {
				t.Errorf("%d void searches, want 0", *searched)
			}
		})
	}
}

// Rule I1 names a dot that nothing will answer.
func TestRuleI1NamesAMoonThatWaitsForNothing(t *testing.T) {
	d := laneScreen(t)
	waits := func() bool {
		return slices.ContainsFunc(d.m.BrokenRules(d.m, nil), func(b RuleBreak) bool {
			return b.Rule == "I1" && strings.Contains(b.Said, "Moon")
		})
	}
	if waits() {
		t.Fatal("an answered lane is named")
	}
	d.m.void = moonVoid{}
	if !waits() {
		t.Error("a dot with no lookup out is not named")
	}
}

// A resize that keeps Details keeps the answer.
func TestAResizeThatKeepsDetailsKeepsTheMoonsLane(t *testing.T) {
	d := laneScreen(t)
	d.send(tea.WindowSizeMsg{Width: 140, Height: 44}).settle()
	if !d.m.detailsShown() {
		t.Fatal("at 140x44 Details is not shown")
	}
	if got := moonWord(t, d.m); got != panel.MoonLaneNone {
		t.Errorf("after the resize the Moon's lane says %q, want %q", got, panel.MoonLaneNone)
	}
}

// Other open charts forget the frames and keep the void months, which depend
// on their month alone, and the lane of the frame still drawn.
func TestOtherOpenChartsKeepTheVoidMonths(t *testing.T) {
	d := laneScreen(t)
	first := d.m
	first.mem = textMemory{charts: "another chart\n"}
	if first = first.chartsChecked(); len(first.voids.all()) == 0 || moonWord(t, first) != panel.MoonLaneNone {
		t.Fatal("the first check of the open charts forgot the void months")
	}
	d.m.mem.charts = "another chart\n"
	d.m = d.m.chartsChecked()
	if n := len(d.m.voids.all()); n != 1 {
		t.Errorf("with other charts open the screen holds %d void months, want the 1 it knew", n)
	}
	if got := moonWord(t, d.m); got != panel.MoonLaneNone {
		t.Errorf("with other charts open the Moon's lane says %q, want %q", got, panel.MoonLaneNone)
	}
}

// A screen started again holds no month the one before it held.
func TestANewScreenHoldsNoVoidMonthOfTheOneBefore(t *testing.T) {
	laneScreen(t)
	if n := len(New(Options{}).voids.all()); n != 0 {
		t.Errorf("a new screen holds %d void months of the one before", n)
	}
}

// With a popup over the screen the void ask is owed, not made; closing the
// popup makes it, with no other answer to wait for.
func TestTheVoidAskWaitsForThePopups(t *testing.T) {
	t.Logf("holds the recordings %q and %q (decision 0104)", "35-changed-at-start", "35-changed-at-start~race")
	d := laneScreen(t)
	d.m.void = moonVoid{}
	d.opens("ctrl", choosers.KindHouses)
	d.m = d.m.askVoid(d.m.textAsk)
	if d.m.void.out || d.m.voidOwed == nil {
		t.Fatalf("with a popup open the void was asked (out %v, owed %v)", d.m.void.out, d.m.voidOwed != nil)
	}
	if got := moonWord(t, d.m); got != panel.MoonLanePending {
		t.Errorf("with the ask owed the Moon's lane says %q, want %q", got, panel.MoonLanePending)
	}
	d.press(esc)
	d.settle()
	if got := moonWord(t, d.m); got != panel.MoonLaneNone {
		t.Errorf("once the popup closed the Moon's lane says %q, want %q", got, panel.MoonLaneNone)
	}
	if d.m.voidOwed != nil {
		t.Error("the void ask is still owed once made")
	}
}

// countVoidSearches counts the void months asked of Astrolog from now on.
func countVoidSearches(t *testing.T) *int {
	t.Helper()
	n := 0
	was := voidSearch
	voidSearch = func(ctx context.Context, req astrolog.VoidRequest) (question.VoidMonth, error) {
		n++
		return was(ctx, req)
	}
	t.Cleanup(func() { voidSearch = was })
	return &n
}

// A month on and back asks Astrolog for no void month already known.
func TestAKnownVoidMonthIsNotAskedAgain(t *testing.T) {
	d := laneScreen(t)
	start := d.m.sit.Target()
	d.key("o")
	d.settle()
	if d.m.sit.Target().Month() == start.Month() {
		t.Fatalf("fixture: o did not step a month: %v", d.m.sit.Target())
	}
	searched := countVoidSearches(t)
	d.key("O")
	d.settle()
	if *searched != 0 {
		t.Errorf("a month back into a known month made %d void searches, want 0", *searched)
	}
	if got := moonWord(t, d.m); got != panel.MoonLaneNone {
		t.Errorf("back in the known month the Moon's lane says %q, want %q", got, panel.MoonLaneNone)
	}
}
