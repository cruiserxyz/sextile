package screen

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/features/timeline"
)

// The cursor keeps its line (decision 0109), read off what Details paints:
// the Timeline tab's own drawing, its viewport and its rows.

// painted is the Timeline as Details draws it now: the row under the cursor,
// the line of the list it is drawn on, and the drawn lines.
type painted struct {
	row   question.TimelineRow
	line  int
	lines []string
	// edge says the window is at the list's start or end, where the cursor
	// may be drawn nearer that edge (decision 0109)
	edge bool
}

// paintTimeline draws the Timeline tab as detailsBox does, and reads the
// cursor's line off the viewport the drawing used; it fails when the cursor
// is not among the lines drawn, or its line does not show its row.
func paintTimeline(t *testing.T, m Model) painted {
	t.Helper()
	lay := m.layout()
	if lay == nil {
		t.Fatal("no layout")
	}
	r := lay.rects[PanelDetails]
	focused := m.st.Focus().Details.Attached
	facts := m.facts().WithDrawing(m.opt.Config, focused)
	for _, f := range m.features() {
		if f.Tab == nil || f.Tab.Surface != timeline.Surface || f.Tab.Scrolled == nil || f.Tab.Count == nil {
			continue
		}
		body, vp := f.Tab.Scrolled(facts, r.w-2, r.h-2)
		pos, ok := f.Tab.Count(facts)
		row, ok2 := timeline.CursorRow(m.facts())
		if !ok || !ok2 {
			t.Fatal("the Timeline has no cursor")
		}
		line := pos.Cursor - vp.Offset
		lines := strings.Split(ansi.Strip(body), "\n")
		if line < 0 || line >= vp.Visible || line >= len(lines) {
			t.Fatalf("the cursor's row %d is not drawn: window %d, %d lines", pos.Cursor, vp.Offset, vp.Visible)
		}
		if want := rowText(row); !strings.Contains(lines[line], want) {
			t.Fatalf("line %d is %q, not the cursor's row %q", line, lines[line], want)
		}
		return painted{row: row, line: line, lines: lines, edge: vp.Offset == 0 || vp.Offset+vp.Visible >= vp.Total}
	}
	t.Fatal("no Timeline tab")
	return painted{}
}

// rowText is what a row's drawn line shows of it: a day's date, an event's
// first three words after its clock (a long line is cut at its end).
func rowText(r question.TimelineRow) string {
	if r.Group != nil {
		return r.Date
	}
	f := strings.Fields(r.Line)
	for i, w := range f {
		if strings.Contains(w, ":") {
			return strings.Join(f[i+1:min(i+4, len(f))], " ")
		}
	}
	return r.Line
}

// timelineOn is the screen started at start with Details on the Timeline,
// its list and Moon rows in.
func timelineOn(t *testing.T, start time.Time) (*driver, *time.Time) {
	t.Helper()
	clk := start
	d := clockScreen(t, start, Options{Reports: fromText(fakeReport)})
	d.m.opt.Now = func() time.Time { return clk }
	d.m = d.m.attachDetails()
	d.m = d.m.reask()
	d.settle()
	return d, &clk
}

// A key that moves Now sends the cursor to the event nearest the new Now,
// on the line it was on: the Moon phase jump inside the month (no new list),
// and a day step after the cursor was placed.
func TestANowKeyBringsTheCursorToNowOnItsLine(t *testing.T) {
	zone := berlinZone(t)
	d, _ := timelineOn(t, time.Date(2026, 11, 14, 10, 0, 0, 0, zone))
	before := paintTimeline(t, d.m)
	if before.edge {
		t.Fatal("fixture: the window starts at the list's edge")
	}
	d.key("p")
	after := paintTimeline(t, d.m)
	target := d.m.sit.Target()
	if after.row.Group != nil || after.row.Instant.Before(target.Truncate(time.Minute)) || after.row.Instant.After(target) {
		t.Errorf("after p to %v the cursor is on %q (%v), not the phase's row", target, after.row.Line, after.row.Instant)
	}
	if after.edge {
		t.Fatal("fixture: after p the window is at the list's edge")
	}
	if after.line != before.line {
		t.Errorf("after p the cursor is drawn on line %d, was %d", after.line, before.line)
	}
	d.key("down")
	d.key("down")
	placed := paintTimeline(t, d.m)
	d.key("d")
	stepped := paintTimeline(t, d.m)
	target = d.m.sit.Target()
	if stepped.row.Group != nil || stepped.row.Instant.Before(target) {
		t.Errorf("after d to %v the cursor is on %q (%v), not the first event from it", target, stepped.row.Line, stepped.row.Instant)
	}
	if stepped.edge {
		t.Fatal("fixture: after d the window is at the list's edge")
	}
	if stepped.line != placed.line {
		t.Errorf("after d the cursor is drawn on line %d, was %d", stepped.line, placed.line)
	}
}

// A day step brings the cursor to the first event from the new Now in every
// year Astrolog casts: an instant in nanoseconds ends at 1677 and 2262, and
// the first second of 1970 is a moment as any other.
func TestTheTimelineCursorFollowsAnOldNow(t *testing.T) {
	for _, to := range []time.Time{
		time.Date(-44, 3, 15, 12, 0, 0, 0, time.UTC),
		time.Date(1600, 6, 15, 12, 0, 0, 0, time.UTC),
		time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2300, 6, 15, 12, 0, 0, 0, time.UTC),
	} {
		t.Run(to.Format(time.DateOnly), func(t *testing.T) {
			d, _ := timelineOn(t, to.AddDate(0, 0, -1))
			d.key("d")
			d.settle()
			if !d.m.sit.Target().Equal(to) {
				t.Fatalf("fixture: a day on is %v, want %v", d.m.sit.Target(), to)
			}
			at, ok := d.m.facts().Follows(timeline.Surface)
			if !ok || !at.Equal(to) {
				t.Errorf("the cursor follows %v (%v), want %v", at, ok, to)
			}
			row := paintTimeline(t, d.m).row
			if row.Group != nil || row.Instant.Before(to) || row.Instant.After(to.AddDate(0, 0, 3)) {
				t.Errorf("the cursor is on %q (%v), not the first event from %v", row.Line, row.Instant, to)
			}
		})
	}
}

// The minute tick moves » only: the cursor stays on its row and its line.
func TestTheTickMovesTheNearestMarkOnly(t *testing.T) {
	zone := berlinZone(t)
	start := time.Date(2026, 11, 20, 10, 1, 30, 0, zone)
	d, clk := timelineOn(t, start)
	before := paintTimeline(t, d.m)
	mark := func(p painted) string {
		for _, l := range p.lines {
			if strings.Contains(l, "»") {
				return l
			}
		}
		return ""
	}
	*clk = time.Date(2026, 11, 20, 10, 3, 0, 0, zone)
	d.tick()
	after := paintTimeline(t, d.m)
	if mark(after) == mark(before) {
		t.Errorf("» did not move at the tick: %q", mark(after))
	}
	if after.row.Line != before.row.Line || after.line != before.line {
		t.Errorf("the tick moved the cursor: %q on line %d, was %q on line %d", after.row.Line, after.line, before.row.Line, before.line)
	}
}

// Rows that close and open around a placed cursor leave it on its line: at
// midnight the tick closes the old day's Moon rows and opens the new day's.
// A cursor on an event stays on it; a cursor on a Moon row of the closed day
// goes to that day's row, on its line.
func TestTheCursorKeepsItsLineWhenDaysCloseAndOpen(t *testing.T) {
	zone := berlinZone(t)
	start := time.Date(2026, 11, 20, 23, 59, 30, 0, zone)
	for _, c := range []struct {
		name  string
		moves []string
		onDay bool
	}{
		{"an event below", []string{"down", "down", "down"}, false},
		{"a Moon row of the day", []string{"up", "up"}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			d, clk := timelineOn(t, start)
			for _, k := range c.moves {
				d.key(k)
			}
			before := paintTimeline(t, d.m)
			if c.onDay && before.row.Parent == "" {
				t.Fatalf("fixture: the cursor is on %q, not a Moon row", before.row.Line)
			}
			*clk = time.Date(2026, 11, 21, 0, 0, 0, 0, zone)
			d.tick()
			after := paintTimeline(t, d.m)
			switch {
			case c.onDay && (after.row.Group == nil || after.row.Date != before.row.Parent):
				t.Errorf("the cursor's Moon row went; the cursor is on %q, not its day %q", after.row.Line, before.row.Parent)
			case !c.onDay && after.row.Line != before.row.Line:
				t.Errorf("the cursor moved from %q to %q", before.row.Line, after.row.Line)
			}
			if after.line != before.line {
				t.Errorf("the cursor is drawn on line %d, was %d", after.line, before.line)
			}
		})
	}
}
