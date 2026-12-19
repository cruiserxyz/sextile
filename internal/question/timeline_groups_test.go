package question

import (
	"github.com/cruiserxyz/sextile/internal/astrolog"
	"slices"
	"strings"
	"testing"
	"time"
)

// groupFixture is three days of the Moon list and the Timeline's rows around
// them. Day 1: three sky aspects (one of them a phase), a contact to ① and two to
// ②, a sign change and a void's start at 10:24pm. Day 2: two more rows, the void
// ending with the sign change at 4:24am. Day 3: a Lunar Return only.
func groupFixture() (timeline, moon []TimelineRow) {
	at := func(d, h, m int) time.Time { return time.Date(2026, 11, d, h, m, 0, 0, time.UTC) }
	row := func(d int, clock, line string, kind TimelineKind, n int, when time.Time) TimelineRow {
		r := TimelineRow{Instant: when, Line: line, Date: "11/ " + string(rune('0'+d)) + "/2026", Time: clock, Kind: kind, Numeral: n, Transit: n > 0}
		if n == 0 {
			r.Weekday = "Sun"
		}
		return r
	}
	a1 := row(1, "2:01am", "Sun 11/ 1/2026  2:01am    Moon (Can) Squ [Ari] Chiron", TimelineKindAspect, 0, at(1, 2, 1))
	sign := row(1, "5:18am", "Sun 11/ 1/2026  5:18am    Moon (Can) --> Leo", TimelineKindIngress, 0, at(1, 5, 18))
	sign.Sign = "Leo"
	phase := row(1, "9:00am", "Sun 11/ 1/2026  9:00am     Sun (Sco) Opp (Tau) Moon (Full Moon)", TimelineKindAspect, 0, at(1, 9, 0))
	phase.Phase = astrolog.PhaseFull // as the parser decodes the label
	c1 := row(1, "10:00am", " 11/ 1/2026 10:00am trans    Moon (Leo) Con natal (Leo) Venus", TimelineKindAspect, 1, at(1, 10, 0))
	c2 := row(1, "11:00am", " 11/ 1/2026 11:00am trans    Moon (Leo) Sex natal (Gem) Mars", TimelineKindAspect, 2, at(1, 11, 0))
	c2b := row(1, "11:30am", " 11/ 1/2026 11:30am trans    Moon (Leo) Sqr natal (Gem) Sun", TimelineKindAspect, 2, at(1, 11, 30))
	voidRow := row(1, "10:24pm", "Sun 11/ 1/2026 10:24pm    Moon (Leo) Tri [Sag] Jupiter (v/c 6:00)", TimelineKindAspect, 0, at(1, 22, 24))
	a2 := row(2, "1:00am", "Mon 11/ 2/2026  1:00am    Moon (Leo) Con [Leo] Pluto", TimelineKindAspect, 0, at(2, 1, 0))
	a2.Weekday = "Mon"
	sign2 := row(2, "4:24am", "Mon 11/ 2/2026  4:24am    Moon (Leo) --> Virgo", TimelineKindIngress, 0, at(2, 4, 24))
	sign2.Weekday, sign2.Sign = "Mon", "Virgo"
	lr := row(3, "3:00am", " 11/ 3/2026  3:00am trans    Moon (Vir) Con natal (Vir) Moon (Lunar Return)", TimelineKindAspect, 2, at(3, 3, 0))
	// A phase and a ① Lunar Return the Timeline does not list (an object policy
	// that hid them) are still no child.
	newMoon := row(2, "6:00am", "Mon 11/ 2/2026  6:00am     Sun (Sco) Con (Sco) Moon (New Moon)", TimelineKindAspect, 0, at(2, 6, 0))
	newMoon.Weekday, newMoon.Phase = "Mon", astrolog.PhaseNew
	lr1 := row(2, "7:00am", " 11/ 2/2026  7:00am trans    Moon (Vir) Con natal (Vir) Moon (Lunar Return)", TimelineKindAspect, 1, at(2, 7, 0))
	moon = []TimelineRow{a1, sign, phase, c1, c2, c2b, voidRow, a2, sign2, newMoon, lr1, lr}
	sky := row(1, "7:00am", "Sun 11/ 1/2026  7:00am     Sun (Sco) Squ [Aqu] Mars", TimelineKindAspect, 0, at(1, 7, 0))
	sky2 := row(2, "12:00pm", "Mon 11/ 2/2026 12:00pm     Sun (Sco) Tri [Aqu] Mars", TimelineKindAspect, 0, at(2, 12, 0))
	sky2.Weekday = "Mon"
	timeline = []TimelineRow{sky, phase, sky2, lr}
	return timeline, moon
}

func allOpen(string) bool  { return true }
func noneOpen(string) bool { return false }

func dayRows(rows []TimelineRow) []TimelineRow {
	var out []TimelineRow
	for _, r := range rows {
		if r.Group != nil {
			out = append(out, r)
		}
	}
	return out
}

// Rules 6 and 7: a day row for each day with Moon rows to count, the first row
// of its day; its counts are the Moon list's rows of the day by kind. Phases and
// Lunar Returns are not counted.
func TestGroupRowsHaveADayRowCountingTheDaysMoonRows(t *testing.T) {
	timeline, moon := groupFixture()
	got := GroupRows(timeline, moon, fixtureVoids(moon), noneOpen)
	days := dayRows(got)
	if len(days) != 2 {
		t.Fatalf("%d day rows, want 2 (day 3 holds only a Lunar Return)", len(days))
	}
	for _, d := range days {
		i := slices.IndexFunc(got, func(r TimelineRow) bool { return r.Group == d.Group })
		if i > 0 && got[i-1].Date == d.Date {
			t.Errorf("the day row of %s follows a row of its own day: %q", d.Date, got[i-1].Line)
		}
	}
	g := days[0].Group
	if g.Aspects != 2 || !slices.Equal(g.Contacts, []GroupContact{{1, 1}, {2, 2}}) || g.Sign != "Leo" || g.SignTime != "5:18am" || g.VoidFrom != "10:24pm" {
		t.Errorf("day 1 = %+v", *g)
	}
	numeral := func(n int) string { return string(rune('0' + n)) }
	if want := "Moon  2 aspects · 1 1 · 2 2 · → Leo 5:18am · v/c from 10:24pm"; g.Summary(numeral) != want {
		t.Errorf("summary %q, want %q", g.Summary(numeral), want)
	}
	if g2 := days[1].Group; g2.Aspects != 1 || g2.Sign != "Virgo" || g2.VoidFrom != "" || len(g2.Contacts) != 0 {
		t.Errorf("day 2 = %+v", *g2)
	}
	if s := days[1].Group.Summary(numeral); s != "Moon  1 aspect · → Virgo 4:24am" {
		t.Errorf("day 2 summary %q: a part with nothing in it is left out, one aspect is singular", s)
	}
	if len(got) != len(timeline)+2 {
		t.Errorf("%d rows closed, want the Timeline's %d and the 2 day rows", len(got), len(timeline))
	}
}

// Rule 8: an open day weaves its Moon rows in by time, the day row in place; a
// closed day has none of them.
func TestOpenDayWeavesItsMoonRowsInByTime(t *testing.T) {
	timeline, moon := groupFixture()
	open := func(d string) bool { return d == "11/ 1/2026" }
	got := GroupRows(timeline, moon, fixtureVoids(moon), open)
	var lines []string
	for _, r := range got {
		lines = append(lines, r.Time+"|"+strings.TrimSpace(r.Line[strings.LastIndex(r.Line, "  ")+1:]))
	}
	times := []string{}
	for _, r := range got {
		times = append(times, r.Time)
	}
	want := []string{"", "2:01am", "5:18am", "7:00am", "9:00am", "10:00am", "11:00am", "11:30am", "10:24pm", "", "12:00pm", "3:00am"}
	if !slices.Equal(times, want) {
		t.Errorf("times %q, want %q (the Timeline's rows and day 1's Moon rows by time, day 2 closed)\n%q", times, want, lines)
	}
	if got[0].Group == nil || !got[0].Group.Open || got[9].Group == nil || got[9].Group.Open {
		t.Errorf("day rows misplaced: %v", times)
	}
	if closed := GroupRows(timeline, moon, fixtureVoids(moon), noneOpen); len(closed) != len(timeline)+2 {
		t.Errorf("closed days still weave rows: %d rows", len(closed))
	}
}

// Rules 8 and 9: the guide is `│`, `└` on the day's last Moon row, and dotted
// from the row Astrolog marks (v/c …) to the next sign change, across a day's end.
func TestGuidesRunDownTheMoonRowsAndDotTheVoid(t *testing.T) {
	timeline, moon := groupFixture()
	got := GroupRows(timeline, moon, fixtureVoids(moon), allOpen)
	guide := map[string]Guide{}
	for _, r := range got {
		if r.Parent != "" {
			guide[r.Date+" "+r.Time] = r.Guide
		}
	}
	want := map[string]Guide{
		"11/ 1/2026 2:01am": GuideLine, "11/ 1/2026 5:18am": GuideLine, "11/ 1/2026 10:00am": GuideLine, "11/ 1/2026 11:00am": GuideLine, "11/ 1/2026 11:30am": GuideLine,
		"11/ 1/2026 10:24pm": GuideLast, // the day's last Moon row, and the void's start
		"11/ 2/2026 1:00am":  GuideVoid, // the void goes on past midnight
		"11/ 2/2026 4:24am":  GuideLast, // the sign change ends it
	}
	if len(guide) != len(want) {
		t.Fatalf("%d children, want %d: %v", len(guide), len(want), guide)
	}
	for k, w := range want {
		if guide[k] != w {
			t.Errorf("guide of %s = %d, want %d", k, guide[k], w)
		}
	}
	// A void ending before the day's last row dots only the rows between.
	moon2 := slices.Clone(moon)
	moon2[0].Line += " (v/c 3:00)"
	got2 := GroupRows(timeline, moon2, fixtureVoids(moon2), allOpen)
	dotted := 0
	for _, r := range got2 {
		if r.Parent == "11/ 1/2026" && r.Guide == GuideVoid {
			dotted++
		}
	}
	if dotted != 2 {
		t.Errorf("%d dotted rows from the 2:01am void to the 5:18am sign change, want those two", dotted)
	}
}

// Rule 17: a phase and a Lunar Return stay ordinary rows, always shown, without
// a guide, and a day with only those has no day row.
func TestPhasesAndLunarReturnsStayOrdinaryRows(t *testing.T) {
	timeline, moon := groupFixture()
	for _, open := range []func(string) bool{noneOpen, allOpen} {
		got := GroupRows(timeline, moon, fixtureVoids(moon), open)
		for _, r := range got {
			phase := strings.Contains(r.Line, "(Full Moon)") || strings.Contains(r.Line, "(Lunar Return)")
			if phase && (r.Guide != GuideNone || r.Parent != "" || r.Group != nil) {
				t.Errorf("%q is grouped", r.Line)
			}
		}
		n := 0
		for _, r := range got {
			if strings.Contains(r.Line, "(Full Moon)") || strings.Contains(r.Line, "(Lunar Return)") {
				n++
			}
		}
		if n != 2 {
			t.Errorf("%d phase and return rows shown, want 2 whatever is open", n)
		}
	}
	for _, d := range dayRows(GroupRows(timeline, moon, fixtureVoids(moon), noneOpen)) {
		if d.Date == "11/ 3/2026" {
			t.Error("a day whose only Moon row is a Lunar Return has a day row")
		}
	}
}

// A Moon row the list already shows is no child.
func TestARowTheListAlreadyShowsIsNoChild(t *testing.T) {
	timeline, moon := groupFixture()
	timeline = append(timeline, moon[0])
	slices.SortStableFunc(timeline, func(a, b TimelineRow) int { return a.Instant.Compare(b.Instant) })
	for _, r := range GroupRows(timeline, moon, fixtureVoids(moon), allOpen) {
		if r.Parent != "" && r.Line == moon[0].Line {
			t.Errorf("%q is a child and an ordinary row", r.Line)
		}
	}
}

// fixtureVoids are the voids a fixture's Moon list states by Astrolog's mark,
// as the void owner would give them: from the marked row to the Moon's next
// sign change in the list, or on when there is none.
func fixtureVoids(moon []TimelineRow) []VoidPeriod {
	var out []VoidPeriod
	for i, r := range moon {
		if r.Numeral != 0 || !strings.Contains(r.Line, "(v/c ") {
			continue
		}
		end := time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)
		for _, later := range moon[i+1:] {
			if later.Numeral == 0 && later.Kind == TimelineKindIngress && later.Instant.After(r.Instant) {
				end = later.Instant
				break
			}
		}
		out = append(out, VoidPeriod{Start: r.Instant, End: end, From: astrolog.TimelineRow{Date: r.Date, Time: r.Time}})
	}
	return out
}
