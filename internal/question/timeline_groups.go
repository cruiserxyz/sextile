package question

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/cruiserxyz/sextile/internal/astrolog"
)

// Row groups are the list's one grouping mechanism: a parent row and its child
// rows, the parent open or closed, the children able to arrive after the list is
// drawn. The Timeline is the only list that uses it. Its parent is a day row,
// its children are the Moon list's rows of that day: Sextile's arrangement of
// rows another search already holds, never a row Astrolog printed.

// Guide says how a child row's date column is drawn.
type Guide uint8

const (
	GuideNone Guide = iota
	// GuideLine runs down a day's Moon rows.
	GuideLine
	// GuideLast ends it, on the day's last Moon row.
	GuideLast
	// GuideVoid is the dotted line from the Moon row Astrolog marks `(v/c …)`
	// to the Moon's next sign change.
	GuideVoid
)

// RowGroup is a parent row's group. Its counts are of the children, so a count
// is always one the children show.
type RowGroup struct {
	// Weekday and Date are Astrolog's printed columns of the day.
	Weekday, Date string
	// Aspects counts the Moon's sky aspects of the day.
	Aspects int
	// Contacts counts, per selected chart (its numeral, in numeral order), the
	// transiting Moon's contacts to that chart.
	Contacts []GroupContact
	// Sign and SignTime are the Moon's sign change of the day, the time as
	// Astrolog printed it.
	Sign, SignTime string
	// VoidFrom is the time, as Astrolog printed it, of the row a void of course
	// starts at that day.
	VoidFrom string
	// Children are the day's Moon rows in time order, each with its guide.
	Children []TimelineRow
	// Open says the children are among the list's rows.
	Open bool
}

// GroupContact is one chart's count.
type GroupContact struct{ Numeral, N int }

// Summary is the day row's words: `Moon  5 aspects · ① 2 · → Leo 5:18am · v/c
// from 10:24pm`. numeral spells a chart's numeral; a part with nothing in it is
// left out.
func (g RowGroup) Summary(numeral func(int) string) string {
	var parts []string
	if g.Aspects > 0 {
		parts = append(parts, plural(g.Aspects, "aspect"))
	}
	for _, c := range g.Contacts {
		parts = append(parts, fmt.Sprintf("%s %d", numeral(c.Numeral), c.N))
	}
	if g.Sign != "" {
		parts = append(parts, "→ "+g.Sign+" "+g.SignTime)
	}
	if g.VoidFrom != "" {
		parts = append(parts, astrolog.VoidMark+" from "+g.VoidFrom)
	}
	return "Moon  " + strings.Join(parts, " · ")
}

func plural(n int, noun string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", noun)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// IsLunarReturn says the row is a chart's Lunar Return as Astrolog labels it.
func IsLunarReturn(r TimelineRow) bool {
	return r.Transit && r.Kind == TimelineKindAspect && strings.Contains(r.Line, "(Lunar Return)")
}

// IsPhaseRow says Astrolog labels the row a Sun-Moon phase.
func IsPhaseRow(r TimelineRow) bool {
	return astrolog.IsPhaseRow(astrolog.TimelineRow{Kind: r.Kind, Phase: r.Phase})
}

// rowIdentity names a row by its instant (as nanoseconds, never a time.Time,
// whose == also compares the zone), its line and its numeral.
type rowIdentity struct {
	at      int64
	line    string
	numeral int
}

func identityOf(r TimelineRow) rowIdentity {
	return rowIdentity{r.Instant.UnixNano(), r.Line, r.Numeral}
}

// PrintedRows counts the rows Astrolog printed in rows: every row but the day
// rows. It is the one count of a list's rows, so a count and its total agree.
func PrintedRows(rows []TimelineRow) int {
	n := 0
	for _, r := range rows {
		if r.Group == nil {
			n++
		}
	}
	return n
}

// GroupRows is rows with the Moon list's rows grouped by day: a day row before
// each day that has Moon rows to count, and the day's Moon rows woven in by
// time where open says so. A Moon row the list already shows, a phase and a
// Lunar Return are ordinary rows and no child. A day with no child has no day
// row. moon is the Moon list for the same inputs, in its order; voids are the
// void owner's periods over the same days (VoidsIn), the one source of the
// void guide and of a day's "v/c from".
func GroupRows(rows, moon []TimelineRow, voids []VoidPeriod, open func(date string) bool) []TimelineRow {
	shown := make(map[rowIdentity]bool, len(rows))
	for _, r := range rows {
		shown[identityOf(r)] = true
	}
	within := voidRanges(voids)
	type day struct {
		group    *RowGroup
		first    time.Time
		julian   bool
		children []TimelineRow
	}
	var days []*day
	byDate := map[string]*day{}
	for _, r := range moon {
		if shown[identityOf(r)] || IsPhaseRow(r) || IsLunarReturn(r) {
			continue
		}
		d := byDate[r.Date]
		if d == nil {
			d = &day{group: &RowGroup{Date: r.Date}, first: r.Instant}
			byDate[r.Date] = d
			days = append(days, d)
		}
		if d.group.Weekday == "" {
			d.group.Weekday = r.Weekday
		}
		d.julian = d.julian || r.Julian
		if r.Instant.Before(d.first) {
			d.first = r.Instant
		}
		r.Parent, r.Guide = r.Date, GuideLine
		if within.at(r.Instant) {
			r.Guide = GuideVoid
		}
		d.children = append(d.children, r)
		g := d.group
		switch {
		case r.Numeral > 0:
			g.addContact(r.Numeral)
		case r.Kind == TimelineKindAspect:
			g.Aspects++
		case r.Kind == TimelineKindIngress && g.Sign == "":
			g.Sign, g.SignTime = r.Sign, r.Time
		}
	}
	if len(days) == 0 {
		return rows
	}
	// The day a void starts on says so, from the owner's row that starts it
	// (a phase row too, which is no child).
	for _, v := range voids {
		if d := byDate[v.From.Date]; d != nil && d.group.VoidFrom == "" {
			d.group.VoidFrom = v.From.Time
		}
	}
	type item struct {
		row  TimelineRow
		rank int
	}
	items := make([]item, 0, len(rows)+len(days))
	for _, r := range rows {
		items = append(items, item{r, 1})
		if d := byDate[r.Date]; d != nil && r.Instant.Before(d.first) {
			d.first = r.Instant
		}
	}
	for _, d := range days {
		d.group.Children = d.children
		d.group.Children[len(d.children)-1].Guide = GuideLast
		d.group.Open = open(d.group.Date)
		items = append(items, item{TimelineRow{Instant: d.first, Line: "day " + d.group.Date, Weekday: d.group.Weekday, Date: d.group.Date, Julian: d.julian, Group: d.group}, 0})
		if d.group.Open {
			for _, c := range d.children {
				items = append(items, item{c, 1})
			}
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		if !items[i].row.Instant.Equal(items[j].row.Instant) {
			return items[i].row.Instant.Before(items[j].row.Instant)
		}
		return items[i].rank < items[j].rank
	})
	out := make([]TimelineRow, len(items))
	for i, it := range items {
		out[i] = it.row
	}
	return out
}

func (g *RowGroup) addContact(numeral int) {
	for i := range g.Contacts {
		if g.Contacts[i].Numeral == numeral {
			g.Contacts[i].N++
			return
		}
	}
	g.Contacts = append(g.Contacts, GroupContact{numeral, 1})
	slices.SortFunc(g.Contacts, func(a, b GroupContact) int { return a.Numeral - b.Numeral })
}

// voidRanges are the void owner's periods as the guide draws them: from the
// row that starts a void to the Moon's sign change, both rows included.
type voidRanges []VoidPeriod

func (v voidRanges) at(t time.Time) bool {
	for _, p := range v {
		if !t.Before(p.Start) && !t.After(p.End) {
			return true
		}
	}
	return false
}
