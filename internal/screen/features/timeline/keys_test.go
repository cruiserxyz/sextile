package timeline

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/ui/term"
	"github.com/cruiserxyz/sextile/internal/ui/window"
)

// The Timeline's keys (item 7b), pressed on the tab with its view.

// tab is the Timeline as a key finds it: a sitting, the landed rows, its view
// and the cursor's row.
type tab struct {
	s    sitting.Sitting
	rows Rows
	v    any
	row  int
	win  window.Window // the statechart's line, as Act.Line set it
	h    int           // the panel's inner height; 0 is 10
}

func (b *tab) facts() door.Facts {
	st := state.New(map[state.Surface][]state.Anchor{Surface: {state.AnchorNow}}, nil)
	items := make([]string, b.row+1)
	for i := range items {
		items[i] = strconv.Itoa(i)
	}
	for _, e := range []state.Event{state.Want{Surface: Surface, W: 1},
		state.Answer{Surface: Surface, W: 1, OK: true, Items: items, NowRow: b.row}, state.Line{Surface: Surface, Win: b.win}} {
		st, _ = state.Step(st, e)
	}
	h := b.h
	if h == 0 {
		h = 10
	}
	views := map[state.Surface]any{}
	if b.v != nil {
		views[Surface] = b.v
	}
	return door.NewFacts(b.s, st, map[state.Surface]any{Surface: b.rows}, 132, 40).WithViews(views).WithPanel(120, h)
}

// press is one key: its verbs applied to the tab as the screen applies them
// (the view set, the cursor pointed, the sitting acted on).
func (b *tab) press(t *testing.T, k tea.KeyMsg) []door.Op {
	t.Helper()
	act := &door.Act{}
	key(b.facts(), k, act)
	for _, op := range act.Ops() {
		switch o := op.(type) {
		case door.ViewOp:
			b.v = o.Value
		case door.PointOp:
			b.row = o.Row
		case door.LineOp:
			b.win = o.Win
		case door.SittingOp:
			b.s = sitting.Apply(b.s, o.Action)
		}
	}
	return act.Ops()
}

func (b *tab) shown() []question.TimelineRow {
	return shownRows(b.facts(), b.rows, viewOf(b.facts(), b.rows))
}

func keyOf(s string) tea.KeyMsg {
	switch s {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "up":
		return tea.KeyMsg{Type: tea.KeyUp}
	case "end":
		return tea.KeyMsg{Type: tea.KeyEnd}
	case "home":
		return tea.KeyMsg{Type: tea.KeyHome}
	case "space":
		return tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

// novTab is the 19th and 20th of November with their Moon rows, Now on the
// 20th: the 19th's day row closed, the 20th's open.
func novTab(t *testing.T) *tab {
	t.Helper()
	sky19 := row(utc(19, 9, 0), question.TimelineKindAspect, "Thu 11/19/2026 10:00am     Sun (Sco) Squ [Aqu] Mars")
	station := row(utc(20, 11, 0), question.TimelineKindStation, "Fri 11/20/2026 12:00pm  Saturn (Pis) S/R")
	station.Station = "S/R"
	m19 := row(utc(19, 5, 0), question.TimelineKindAspect, "Thu 11/19/2026  6:00am    Moon (Leo) Tri [Sag] Jupiter")
	m20 := row(utc(20, 1, 46), question.TimelineKindAspect, "Fri 11/20/2026  2:46am    Moon (Vir) Sex [Can] Jupiter")
	l := &lists{sky: []question.TimelineRow{sky19, station}, moon: []question.TimelineRow{m19, m20}}
	s := novSitting(t)
	_, rows := landed(t, l.config(), s)
	return &tab{s: s, rows: rows}
}

func indexOf2(rows []question.TimelineRow, line string) int {
	for i, r := range rows {
		if strings.Contains(r.Line, line) {
			return i
		}
	}
	return -1
}

// Enter on an event lands Now on the last second of its minute, an S/R
// station on its first; Details is not closed by the tab (it says nothing of
// it); `»` stays on the entered row while the moment is there, and leaves it
// when the moment moves.
func TestEnterLandsOnItsMinute(t *testing.T) {
	b := novTab(t)
	b.row = indexOf2(b.shown(), "Squ [Aqu] Mars")
	b.press(t, keyOf("enter"))
	if want := utc(19, 9, 0).Add(59 * time.Second); !b.s.Target().Equal(want) {
		t.Errorf("an aspect lands at %v, want %v", b.s.Target(), want)
	}
	b.row = indexOf2(b.shown(), "S/R")
	b.press(t, keyOf("enter"))
	if want := utc(20, 11, 0); !b.s.Target().Equal(want) {
		t.Errorf("an S/R station lands at %v, want %v, its first second", b.s.Target(), want)
	}
	b.s = sitting.Apply(b.s, sitting.MomentLanded{At: b.s.Target()})
	v := viewOf(b.facts(), b.rows)
	if got := v.nearest(b.shown(), b.s.Moment()); got != indexOf2(b.shown(), "S/R") {
		t.Errorf("» is on row %d, want the entered station", got)
	}
	later := utc(20, 12, 0)
	b.s = sitting.Apply(b.s, sitting.MomentLanded{At: later})
	if got, want := v.nearest(b.shown(), later), nearest(b.shown(), later); got != want {
		t.Errorf("after the moment moved » is on %d, want the nearest event %d", got, want)
	}
}

// Enter on a day row opens a closed day and closes an open one, Now's too.
func TestEnterOpensAndClosesADay(t *testing.T) {
	b := novTab(t)
	count := func() int { return len(b.shown()) }
	before := count()
	b.row = 0 // the 19th's day row, closed
	if b.shown()[0].Group == nil || b.shown()[0].Group.Open {
		t.Fatalf("fixture: row 0 is %+v", b.shown()[0])
	}
	b.press(t, keyOf("enter"))
	if count() != before+1 || !b.shown()[0].Group.Open {
		t.Errorf("Enter on a closed day: %d rows, was %d", count(), before)
	}
	now := -1
	for i, r := range b.shown() {
		if r.Group != nil && strings.Contains(r.Date, "11/20") {
			now = i
		}
	}
	b.row = now
	b.press(t, keyOf("enter"))
	if b.shown()[now].Group.Open {
		t.Error("Enter on Now's open day left it open")
	}
}

// The filter line counts every row Astrolog printed, a closed day's Moon
// rows too (old astrologRowTotal): two sky rows and two Moon rows are four,
// with the 19th closed.
func TestTheFilterCountsEveryPrintedRow(t *testing.T) {
	b := novTab(t)
	if question.PrintedRows(b.rows.shown) != 3 {
		t.Fatalf("fixture: %d printed rows shown, want 3 (the 19th closed)", question.PrintedRows(b.rows.shown))
	}
	if got := searchTotal(b.rows); got != 4 {
		t.Errorf("the filter line counts %d rows, want 4", got)
	}
}

// Space marks a row and unmarks it; on an open day row it marks all its Moon
// rows; a closed day cannot be marked. The first mark sets the mark column,
// the last unmark takes it away.
func TestSpaceMarksRowsAndDays(t *testing.T) {
	b := novTab(t)
	b.row = indexOf2(b.shown(), "Squ [Aqu] Mars")
	b.press(t, keyOf("space"))
	v := viewOf(b.facts(), b.rows)
	if !v.marks[itemOf(b.shown()[b.row])] {
		t.Fatal("Space did not mark the row")
	}
	b.press(t, keyOf("space"))
	if v := viewOf(b.facts(), b.rows); len(v.marks) != 0 {
		t.Errorf("Space again left marks %v", v.marks)
	}
	b.row = 0 // the 19th, closed
	b.press(t, keyOf("space"))
	if v := viewOf(b.facts(), b.rows); len(v.marks) != 0 {
		t.Errorf("a closed day was marked: %v", v.marks)
	}
	for i, r := range b.shown() {
		if r.Group != nil && r.Group.Open {
			b.row = i
		}
	}
	b.press(t, keyOf("space"))
	got := marked(b.shown(), viewOf(b.facts(), b.rows))
	if !got[b.row] {
		t.Error("the open day row is not marked with all its rows")
	}
}

// `/` opens the filter's line; letters type into it and the list keeps the
// rows that match; Enter closes the line, keeps the query and puts the cursor
// back on the row it had; Esc goes back to the query the line opened with;
// Backspace on an empty line closes it (old filterLineKey).
func TestSlashFilters(t *testing.T) {
	b := novTab(t)
	all := len(b.shown())
	b.row = indexOf2(b.shown(), "Squ [Aqu] Mars")
	b.press(t, keyOf("/"))
	for _, r := range "Mars" {
		b.press(t, keyOf(string(r)))
	}
	if got := b.shown(); len(got) != 1 || !strings.Contains(got[0].Line, "Mars") {
		t.Errorf("the filter Mars keeps %d rows", len(got))
	}
	b.press(t, keyOf("enter"))
	v := viewOf(b.facts(), b.rows)
	if v.searching || v.query != "Mars" || !strings.Contains(b.shown()[b.row].Line, "Mars") {
		t.Errorf("Enter in the line: searching %v, query %q, cursor on %q", v.searching, v.query, b.shown()[b.row].Line)
	}
	b.press(t, keyOf("/"))
	b.press(t, keyOf("x"))
	b.press(t, keyOf("esc"))
	if v := viewOf(b.facts(), b.rows); v.searching || v.query != "Mars" {
		t.Errorf("Esc in the line: searching %v, query %q, want the query it opened with", v.searching, v.query)
	}
	b.press(t, keyOf("/"))
	for range 4 {
		b.press(t, tea.KeyMsg{Type: tea.KeyBackspace})
	}
	if v := viewOf(b.facts(), b.rows); !v.searching || len(b.shown()) != all {
		t.Errorf("an emptied line: searching %v, %d rows of %d", v.searching, len(b.shown()), all)
	}
	b.press(t, tea.KeyMsg{Type: tea.KeyBackspace})
	if v := viewOf(b.facts(), b.rows); v.searching {
		t.Error("Backspace on an empty line left it open")
	}
}

// Enter closes the line with the cursor on the row it was on when the line
// opened, not on the row nearest Now.
func TestTheLineClosesWithTheCursorWhereItWas(t *testing.T) {
	b := novTab(t)
	shown := b.shown()
	near := nearest(shown, b.facts().Sitting().Moment())
	b.row = (near + 2) % len(shown)
	if b.row == near {
		t.Fatalf("the tab has %d rows: no row apart from the nearest", len(shown))
	}
	want := itemOf(shown[b.row])
	b.press(t, keyOf("/"))
	b.press(t, keyOf("enter"))
	if got := itemOf(b.shown()[b.row]); got != want {
		t.Errorf("the cursor is on %q, want %q, where it was", got, want)
	}
}

// While the line is open the arrows do nothing.
func TestTheOpenLineTakesNoArrow(t *testing.T) {
	b := novTab(t)
	b.row = 1
	b.press(t, keyOf("/"))
	b.press(t, keyOf("down"))
	if b.row != 1 {
		t.Errorf("down in the open line moved the cursor to %d", b.row)
	}
}

// EndFilter, a move of Now, ends the filter: its line and its query.
func TestAMoveEndsTheFilter(t *testing.T) {
	b := novTab(t)
	all := len(b.shown())
	b.press(t, keyOf("/"))
	b.press(t, keyOf("M"))
	act := &door.Act{}
	EndFilter(b.facts(), act)
	for _, op := range act.Ops() {
		if o, ok := op.(door.ViewOp); ok {
			b.v = o.Value
		}
	}
	if v := viewOf(b.facts(), b.rows); v.searching || v.query != "" || len(b.shown()) != all {
		t.Errorf("after a move: searching %v, query %q, %d rows of %d", v.searching, v.query, len(b.shown()), all)
	}
}

// Home and End go to the first and the last row; up stops at the first.
func TestHomeAndEndAndTheEnds(t *testing.T) {
	b := novTab(t)
	b.press(t, keyOf("end"))
	if b.row != len(b.shown())-1 {
		t.Errorf("End: row %d of %d", b.row, len(b.shown()))
	}
	b.press(t, keyOf("home"))
	b.press(t, keyOf("up"))
	if b.row != 0 {
		t.Errorf("Home then up: row %d", b.row)
	}
}

// A list of other inputs starts a fresh view: marks and the query do not
// carry into another month's list.
func TestAnotherListStartsAFreshView(t *testing.T) {
	b := novTab(t)
	b.row = indexOf2(b.shown(), "Squ [Aqu] Mars")
	b.press(t, keyOf("space"))
	other := b.rows
	other.in.month = time.December
	b.rows = other
	if v := viewOf(b.facts(), b.rows); len(v.marks) != 0 {
		t.Errorf("December's list carries November's marks: %v", v.marks)
	}
}

// The filter is the tab's: a list of the same month and zone with other marks,
// another lens or another chart keeps it, typed or closed, and the rows' own
// marks go. Another month or zone ends it.
func TestTheFilterStaysUntilTheTimeOrThePlaceMoves(t *testing.T) {
	for _, c := range []struct {
		name  string
		turn  func(*inputs)
		query string
	}{
		{"marks in Now", func(in *inputs) { in.skyMarks += "x" }, "M"},
		{"another chart", func(in *inputs) { in.natals += "x" }, "M"},
		{"other bodies", func(in *inputs) { in.objects += "x" }, "M"},
		{"other aspects", func(in *inputs) { in.aspects += "x" }, "M"},
		{"another month", func(in *inputs) { in.month = time.December }, ""},
		{"another year", func(in *inputs) { in.year++ }, ""},
		{"another zone", func(in *inputs) { in.zone += "x" }, ""},
	} {
		for _, open := range []bool{true, false} {
			b := novTab(t)
			b.press(t, keyOf("space"))
			b.press(t, keyOf("/"))
			b.press(t, keyOf("M"))
			if !open {
				b.press(t, keyOf("enter"))
			}
			c.turn(&b.rows.in)
			v := viewOf(b.facts(), b.rows)
			if v.query != c.query || v.searching != (open && c.query != "") || len(v.marks) != 0 {
				t.Errorf("%s, line open %v: query %q, searching %v, %d marks; want query %q", c.name, open, v.query, v.searching, len(v.marks), c.query)
			}
		}
	}
}

// Two events in one minute: `»` is on the one Enter was pressed on, not the
// first of the minute, while the moment is where Enter put it.
func TestTheEnteredRowHoldsOverAnotherOfItsMinute(t *testing.T) {
	first := row(utc(20, 11, 0), question.TimelineKindAspect, "Fri 11/20/2026 12:00pm     Sun (Sco) Tri [Pis] Saturn")
	second := row(utc(20, 11, 0), question.TimelineKindAspect, "Fri 11/20/2026 12:00pm   Venus (Sag) Squ [Pis] Saturn")
	l := &lists{sky: []question.TimelineRow{first, second}}
	s := novSitting(t)
	_, rows := landed(t, l.config(), s)
	b := &tab{s: s, rows: rows, row: 1}
	b.press(t, keyOf("enter"))
	b.s = sitting.Apply(b.s, sitting.MomentLanded{At: b.s.Target()})
	v := viewOf(b.facts(), b.rows)
	if got := v.nearest(b.shown(), b.s.Moment()); got != 1 {
		t.Errorf("» is on row %d, want 1, the row Enter was pressed on", got)
	}
}

// In a panel of three rows the window follows the cursor down the least it
// takes, End shows the last rows, and outside Details a cursor no key placed
// is drawn centred.
func TestTheWindowFollowsTheCursor(t *testing.T) {
	var sky []question.TimelineRow
	for h := range 9 {
		sky = append(sky, row(utc(20, h, 0), question.TimelineKindAspect, fmt.Sprintf("Fri 11/20/2026 %2d:00am     Sun (Sco) Tri [Pis] Saturn", h+1)))
	}
	l := &lists{sky: sky}
	s := novSitting(t)
	_, rows := landed(t, l.config(), s)
	b := &tab{s: s, rows: rows, h: 3}
	window := func(focused bool) int {
		v := viewOf(b.facts(), b.rows)
		return v.window(b.facts(), b.row, len(b.shown()), v.listHeight(3, focused))
	}
	if got := window(false); got != 0 {
		t.Errorf("row 0 unplaced outside Details: window %d", got)
	}
	b.row = 4
	if got := window(false); got != 3 {
		t.Errorf("row 4 unplaced outside Details: window %d, want 3 (centred)", got)
	}
	b.row = 0
	for range 3 {
		b.press(t, keyOf("down"))
	}
	if b.row != 3 || window(true) < 1 || window(true) > 3 {
		t.Errorf("after three downs: row %d, window %d", b.row, window(true))
	}
	b.press(t, keyOf("end"))
	if b.row != 8 || window(true) != 6 {
		t.Errorf("End: row %d, window %d, want 8 and 6", b.row, window(true))
	}
	if got := window(false); got != 6 {
		t.Errorf("a placed cursor outside Details: window %d, want the kept 6", got)
	}
	b.press(t, keyOf("up"))
	if b.row != 7 || window(true) != 6 {
		t.Errorf("up from the last row: row %d, window %d, want 7 and the kept 6", b.row, window(true))
	}
}

// A cursor no key placed, drawn centred outside Details, keeps that window
// when Details takes the keys (Enter): the old screen stored the centred
// offset and kept it attached.
func TestDetailsKeepsTheCentredWindow(t *testing.T) {
	t.Logf("holds the recordings %q and %q (decision 0104)", "07-chooser~race-start", "15-zodiac-chooser~race-start")
	var sky []question.TimelineRow
	for h := range 9 {
		sky = append(sky, row(utc(20, h, 0), question.TimelineKindAspect, fmt.Sprintf("Fri 11/20/2026 %2d:00am     Sun (Sco) Tri [Pis] Saturn", h+1)))
	}
	l := &lists{sky: sky}
	s := novSitting(t)
	_, rows := landed(t, l.config(), s)
	b := &tab{s: s, rows: rows, h: 3}
	b.row = 5
	v := viewOf(b.facts(), b.rows)
	outside := v.window(b.facts(), b.row, len(b.shown()), v.listHeight(3, false))
	if outside != 4 {
		t.Fatalf("row 5 unplaced outside Details: window %d, want 4 (centred)", outside)
	}
	if got := v.window(b.facts(), b.row, len(b.shown()), v.listHeight(3, true)); got != outside {
		t.Errorf("row 5 unplaced in Details: window %d, want the centred %d", got, outside)
	}
}

// The scroll keys and the wheel move the window from outside Details too
// (old scrollTimeline): by two rows, the cursor placed and held inside it.
func TestScrollMovesTheWindowAndHoldsTheCursor(t *testing.T) {
	var sky []question.TimelineRow
	for h := range 9 {
		sky = append(sky, row(utc(20, h, 0), question.TimelineKindAspect, fmt.Sprintf("Fri 11/20/2026 %2d:00am     Sun (Sco) Tri [Pis] Saturn", h+1)))
	}
	l := &lists{sky: sky}
	s := novSitting(t)
	_, rows := landed(t, l.config(), s)
	b := &tab{s: s, rows: rows, h: 3}
	b.row = 4 // unplaced, outside Details: the window is 3, centred
	act := &door.Act{}
	scroll(b.facts(), -2, act)
	for _, op := range act.Ops() {
		switch o := op.(type) {
		case door.ViewOp:
			b.v = o.Value
		case door.PointOp:
			b.row = o.Row
		case door.LineOp:
			b.win = o.Win
		}
	}
	v := viewOf(b.facts(), b.rows)
	if got := v.window(b.facts(), b.row, len(b.shown()), 3); got != 1 || !b.win.Placed() {
		t.Errorf("scrolled up two from the centred window 3: window %d, placed %v, want 1 and placed", got, b.win.Placed())
	}
	if b.row != 3 {
		t.Errorf("the cursor on row %d, want 3, the window's last", b.row)
	}
}

// An S/D station lands on the last second of its minute and holds as the
// entered row there; when the moment moves it holds no more.
func TestAnSDStationLandsOnSecond59AndHolds(t *testing.T) {
	sd := row(utc(20, 11, 0), question.TimelineKindStation, "Fri 11/20/2026 12:00pm  Saturn (Pis) S/D")
	sd.Station = "S/D"
	l := &lists{sky: []question.TimelineRow{sd}}
	s := novSitting(t)
	_, rows := landed(t, l.config(), s)
	b := &tab{s: s, rows: rows}
	b.press(t, keyOf("enter"))
	if want := utc(20, 11, 0).Add(59 * time.Second); !b.s.Target().Equal(want) {
		t.Fatalf("S/D lands at %v, want %v", b.s.Target(), want)
	}
	b.s = sitting.Apply(b.s, sitting.MomentLanded{At: b.s.Target()})
	if r, ok := Entered(b.facts()); !ok || r.Station != "S/D" {
		t.Errorf("the S/D row does not hold at its landing: %v %+v", ok, r)
	}
	b.s = sitting.Apply(b.s, sitting.MomentLanded{At: utc(20, 12, 0)})
	if _, ok := Entered(b.facts()); ok {
		t.Error("the S/D row holds after the moment moved")
	}
}

// drawn is the tab drawn in style, its lines.
func (b *tab) drawn(style term.Style) []string {
	c := (&lists{}).config()
	f := b.facts().WithDrawing(style, true)
	return strings.Split(c.draw(f, 120, 10), "\n")
}

// Rule E6: `»` is in the left-most cell of the row nearest Now. Rule E6a:
// that row is an event, never a day row, and an event in a closed day gives
// way to the nearest shown event.
func TestTheNearestMarkIsOnAnEventRow(t *testing.T) {
	b := novTab(t)
	shown := b.shown()
	n := nearest(shown, b.s.Moment())
	if n < 0 || shown[n].Group != nil {
		t.Fatalf("the nearest row is %d: %+v", n, shown[n])
	}
	lines := b.drawn(plain{})
	for i, ln := range lines {
		if has := strings.HasPrefix(strings.TrimLeft(ln, " "), "»") && strings.Index(ln, "»") <= 2; has != (i == n) {
			t.Errorf("line %d %q: » %v, want it only on the nearest row %d", i, ln, has, n)
		}
	}
	// the 19th closed: a moment inside it takes the nearest shown event
	at := utc(19, 4, 0)
	if got := nearest(shown, at); got < 0 || shown[got].Group != nil || shown[got].Instant.Before(at) {
		t.Errorf("in a closed day the nearest is row %d", got)
	}
}

// Rule E7: a day row shows ▸ closed and ▾ open in its left-most cell.
func TestADayRowShowsItsMark(t *testing.T) {
	b := novTab(t)
	lines := b.drawn(plain{})
	for i, r := range b.shown() {
		if r.Group == nil {
			continue
		}
		want := "▸"
		if r.Group.Open {
			want = "▾"
		}
		if !strings.Contains(lines[i][:min(len(lines[i]), 6)], want) {
			t.Errorf("day row %d %q, want %q in its first cells", i, lines[i], want)
		}
	}
}

// Rule E5 with decision 0064: marking is always on; the first mark indents
// every row and the last unmark returns them.
func TestTheFirstMarkIndentsEveryRow(t *testing.T) {
	b := novTab(t)
	before := b.drawn(plain{})
	b.row = indexOf2(b.shown(), "Squ [Aqu] Mars")
	b.press(t, keyOf("space"))
	marked := b.drawn(plain{})
	for i := range before {
		if strings.TrimSpace(before[i]) == "" {
			continue
		}
		if len([]rune(marked[i])) <= len([]rune(before[i])) {
			t.Errorf("row %d not indented by the first mark:\n%q\n%q", i, before[i], marked[i])
		}
	}
	b.press(t, keyOf("space"))
	if after := b.drawn(plain{}); strings.Join(after, "\n") != strings.Join(before, "\n") {
		t.Errorf("the last unmark did not return the rows:\n%s\nwant\n%s", strings.Join(after, "\n"), strings.Join(before, "\n"))
	}
}

// `/` twice before typing is a loose match on the Timeline, the letters in
// order with others between them; three times an exact match where case
// counts (play docs/REFERENCE.md, "Filter the rows of Details").
func TestSlashTwiceIsLooseThriceExact(t *testing.T) {
	for _, c := range []struct {
		typed string
		mars  bool // Mars's rows stay
	}{
		{"Mrs", false},
		{"/Mrs", true},
		{"//mars", false},
		{"//Mars", true},
	} {
		b := novTab(t)
		b.press(t, keyOf("/"))
		for _, r := range c.typed {
			b.press(t, keyOf(string(r)))
		}
		if v := viewOf(b.facts(), b.rows); v.query != c.typed {
			t.Errorf("/%s: the line holds %q", c.typed, v.query)
		}
		kept := false
		for _, r := range b.shown() {
			kept = kept || strings.Contains(r.Line, "Mars")
		}
		if kept != c.mars {
			t.Errorf("/%s: Mars's rows kept %v, want %v (%d rows)", c.typed, kept, c.mars, len(b.shown()))
		}
	}
}
