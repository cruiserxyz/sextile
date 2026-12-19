package timeline

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/menu"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
	"github.com/cruiserxyz/sextile/internal/ui/term"
	"github.com/cruiserxyz/sextile/internal/ui/window"
)

// The Timeline's keys (item 7b; old ui/timeline.go updateDetailsKey,
// jumpToTimelineRow, day_rows.go, the filter and the marks): Enter on an
// event lands Now on the last second of its minute (an S/R station's first)
// and walks the Chart cursor to the row's chart; Enter on a day opens or
// closes it; Space marks a row, or a day's rows; `/` filters; the page keys,
// Home and End move the cursor. Its own state is its view (door.View), which
// belongs to one list, but for the filter, which is the tab's: a mark, a lens
// or another chart asks for another list under the same filter.

// view is the Timeline's own state.
type view struct {
	in inputs
	// open are the days Enter opened; closedNow is Now's day when Enter
	// closed it.
	open      map[string]bool
	closedNow string
	// marks are the rows Space marked, by item.
	marks map[string]bool
	// query is the filter and searching says its line takes the keys;
	// hidden are the days Enter closed under the query.
	query     string
	searching bool
	hidden    map[string]bool
	// opened and before are the query and the cursor's item when the line
	// opened: Esc goes back to them.
	opened, before string
	// entered is the row Enter jumped to, by item, and landed where it put
	// the moment: the row holds while the moment is still there.
	entered string
	landed  time.Time
}

// listHeight is how many rows the list shows in a panel of inner height h:
// the filter's line takes the last one while it is there.
func (v view) listHeight(h int, focused bool) int {
	if v.searching && focused || v.query != "" {
		return h - 1
	}
	return h
}

// line is the line the cursor is drawn on (decision 0109): the statechart's,
// which outlives a list of other inputs.
func (v view) line(f door.Facts) window.Window { return f.Line(Surface) }

// setLine sets the line the cursor is drawn on.
func (v view) setLine(w window.Window, t *door.Act) { t.Line(Surface, w) }

// window is the first row drawn: the cursor on its line (window.Window). A
// cursor no key has placed is drawn centred, and that line is the one Details
// keeps when it takes the keys.
func (v view) window(f door.Facts, cur, total, visible int) int {
	return v.line(f).First(cur, total, visible)
}

// cursorIn is the cursor's row in shown: while it follows an instant (a key
// moved Now), the event nearest that instant among the rows shown, else the
// last row; else the row of its item; else, its item gone, the row of the
// day it was under (a Moon row whose day closed); else its row clamped.
func cursorIn(f door.Facts, rows Rows, shown []question.TimelineRow) int {
	if len(shown) == 0 {
		return 0
	}
	if at, ok := f.Follows(Surface); ok {
		if i := nearest(shown, at); i >= 0 {
			return i
		}
		return len(shown) - 1
	}
	row, item := f.Cursor(Surface)
	for i, r := range shown {
		if itemOf(r) == item {
			return i
		}
	}
	if day := dayOfItem(rows, item); day != "" {
		for i, r := range shown {
			if itemOf(r) == day {
				return i
			}
		}
	}
	return min(max(row, 0), len(shown)-1)
}

// dayOfItem is the day row's item a Moon row's item is under, "" for any
// other item; read from the rows with every day open.
func dayOfItem(rows Rows, item string) string {
	if item == "" || !rows.moonDone {
		return ""
	}
	for _, r := range question.GroupRows(rows.timeline, rows.moon, rows.voids, func(string) bool { return true }) {
		if r.Group == nil && r.Parent != "" && itemOf(r) == item {
			return "day " + r.Parent
		}
	}
	return ""
}

// viewOf is the view of the list landed, fresh when the view is of other
// inputs. The filter stays, its line as it is, unless the time or the place
// moved to another month or zone: only those and Backspace end it.
func viewOf(f door.Facts, rows Rows) view {
	v, ok := door.View[view](f, Surface)
	if !ok {
		return view{in: rows.in}
	}
	if v.in == rows.in {
		return v
	}
	fresh := view{in: rows.in}
	if was, is := v.in, rows.in; was.year == is.year && was.month == is.month && was.zone == is.zone {
		fresh.query, fresh.searching, fresh.opened, fresh.before = v.query, v.searching, v.opened, v.before
	}
	return fresh
}

// dayOpen says the view shows the day's Moon rows: Enter opened it, or it is
// Now's day and Enter did not close it.
func (v view) dayOpen(date, now string) bool {
	return v.open[date] || date == now && date != v.closedNow
}

// shownRows are the rows the view shows for the moment drawn: the Moon's rows
// grouped under the open days, and under a query only the rows that match
// with their days as headings.
func shownRows(f door.Facts, rows Rows, v view) []question.TimelineRow {
	s := f.Sitting()
	at := s.Moment()
	if !rows.moonDone || len(rows.moon) == 0 {
		return filterFlat(rows.timeline, v.query)
	}
	now := nowDay(at, s.Place(), rows.timeline, rows.moon)
	if v.query == "" {
		return question.GroupRows(rows.timeline, rows.moon, rows.voids, func(date string) bool { return v.dayOpen(date, now) })
	}
	all := question.GroupRows(rows.timeline, rows.moon, rows.voids, func(string) bool { return true })
	var lines []string
	var at2 []int
	for i, r := range all {
		if r.Group == nil {
			lines = append(lines, panel.DisplayRow(plainRow(r), plainStyle))
			at2 = append(at2, i)
		}
	}
	kept, _, _ := menu.Filter{Query: v.query}.Apply(lines, 0)
	keep := make(map[int]bool, len(kept))
	headed := map[string]bool{}
	for _, k := range kept {
		keep[at2[k]] = true
		if p := all[at2[k]].Parent; p != "" {
			headed[p] = true
		}
	}
	out := make([]question.TimelineRow, 0, len(kept)+len(headed))
	for i, r := range all {
		switch {
		case r.Group != nil && headed[r.Date]:
			g := *r.Group
			g.Open = !v.hidden[r.Date]
			r.Group = &g
			out = append(out, r)
		case keep[i] && !v.hidden[r.Parent]:
			out = append(out, r)
		}
	}
	return out
}

// filterFlat is rows under a query, with no day rows.
func filterFlat(rows []question.TimelineRow, query string) []question.TimelineRow {
	if query == "" {
		return rows
	}
	lines := make([]string, len(rows))
	for i, r := range rows {
		lines[i] = panel.DisplayRow(r, plainStyle)
	}
	kept, _, _ := menu.Filter{Query: query}.Apply(lines, 0)
	out := make([]question.TimelineRow, 0, len(kept))
	for _, i := range kept {
		out = append(out, rows[i])
	}
	return out
}

// plainRow is the row as Astrolog printed it: no guide.
func plainRow(r question.TimelineRow) question.TimelineRow {
	r.Guide = question.GuideNone
	return r
}

// plainStyle is the style the filter reads rows in: their words, no colour.
var plainStyle term.Style = plain{}

// scroll moves the window by delta rows for the scroll keys and the wheel:
// the cursor counts as placed and is held inside the
// window.
func scroll(f door.Facts, delta int, t *door.Act) {
	rows, ok := door.Answer[Rows](f, Surface)
	if !ok {
		return
	}
	v := viewOf(f, rows)
	shown := shownRows(f, rows, v)
	_, h := f.Panel()
	visible := v.listHeight(h, f.Focused())
	total := len(shown)
	if total == 0 || visible <= 0 {
		return
	}
	row := cursorIn(f, rows, shown)
	top := window.ClampOffset(v.window(f, row, total, visible)+delta, total, visible)
	r := min(max(row, top), min(top+visible, total)-1)
	v.setLine(v.line(f).At(r, top), t)
	t.View(Surface, v)
	t.Point(Surface, r, itemOf(shown[r]))
}

// key is the tab's own keys, routed only while its surface is interactive.
func key(f door.Facts, k tea.KeyMsg, t *door.Act) bool {
	rows, ok := door.Answer[Rows](f, Surface)
	if !ok {
		return false
	}
	v := viewOf(f, rows)
	if v.searching {
		return v.searchKey(f, rows, k, t)
	}
	shown := shownRows(f, rows, v)
	row := cursorIn(f, rows, shown)
	_, h := f.Panel()
	visible := v.listHeight(h, true)
	total := len(shown)
	// step moves the cursor by delta rows, the window by no more than it takes
	// to keep its margin
	step := func(delta int) {
		if total == 0 {
			return
		}
		r := min(max(row+delta, 0), total-1)
		old := v.window(f, row, total, visible)
		top := menu.KeepVisible(old, r, total, visible)
		if moved := r - row; moved != 0 && visible > 0 {
			toward := menu.ScrollToShow(old, r, total, visible) - old
			if moved > 0 {
				top = max(top, old+min(max(toward, 0), moved))
			} else {
				top = min(top, old+max(min(toward, 0), moved))
			}
		}
		v.setLine(v.line(f).At(r, window.ClampOffset(top, total, visible)), t)
		t.View(Surface, v)
		t.Point(Surface, r, itemOf(shown[r]))
	}
	// page is a paging key by the shared rule
	page := func(op menu.PageOp) {
		if total == 0 || visible <= 0 {
			return
		}
		r, top := menu.PageCursor(row, v.window(f, row, total, visible), total, visible, op)
		v.setLine(v.line(f).At(r, top), t)
		t.View(Surface, v)
		t.Point(Surface, r, itemOf(shown[r]))
	}
	switch {
	case k.Type == tea.KeyUp || k.String() == "k":
		step(-1)
	case k.Type == tea.KeyDown || k.String() == "j":
		step(+1)
	case k.Type == tea.KeyPgUp:
		page(menu.PageUp)
	case k.Type == tea.KeyPgDown:
		page(menu.PageDown)
	case k.Type == tea.KeyHome:
		page(menu.PageHome)
	case k.Type == tea.KeyEnd:
		page(menu.PageEnd)
	case k.Type == tea.KeySpace || k.String() == " ":
		if row < len(shown) {
			v = v.toggleMark(shown[row])
			t.View(Surface, v)
		}
	case k.String() == "/":
		// the filter's line takes a row: the cursor keeps the line it is on
		v.setLine(v.line(f).At(row, v.window(f, row, total, visible)), t)
		v.searching, v.opened = true, v.query
		if row < len(shown) {
			v.before = itemOf(shown[row])
		}
		t.View(Surface, v)
	case k.Type == tea.KeyEnter:
		if row >= len(shown) {
			return true
		}
		r := shown[row]
		if r.Group != nil {
			t.View(Surface, v.toggleDay(f, rows, r.Date))
			t.Point(Surface, row, itemOf(r))
			return true
		}
		enter(f, r, t)
		v.entered, v.landed = itemOf(r), landedFor(r)
		t.View(Surface, v)
	default:
		return false
	}
	return true
}

// toggleMark marks or unmarks a row; on a day row, all of its Moon rows, as
// one: marked when any was not (a closed day is not marked: old rule).
func (v view) toggleMark(r question.TimelineRow) view {
	marks := make(map[string]bool, len(v.marks)+1)
	for k, b := range v.marks {
		marks[k] = b
	}
	if r.Group != nil {
		if !r.Group.Open {
			return v
		}
		all := len(r.Group.Children) > 0
		for _, c := range r.Group.Children {
			all = all && marks[itemOf(c)]
		}
		for _, c := range r.Group.Children {
			if all {
				delete(marks, itemOf(c))
			} else {
				marks[itemOf(c)] = true
			}
		}
	} else if marks[itemOf(r)] {
		delete(marks, itemOf(r))
	} else {
		marks[itemOf(r)] = true
	}
	v.marks = marks
	return v
}

// toggleDay is Enter on a day row: an open day closes, a closed day opens;
// under a query only the query's view of the day.
func (v view) toggleDay(f door.Facts, rows Rows, date string) view {
	if v.query != "" {
		hidden := make(map[string]bool, len(v.hidden)+1)
		for k, b := range v.hidden {
			hidden[k] = b
		}
		if hidden[date] {
			delete(hidden, date)
		} else {
			hidden[date] = true
		}
		v.hidden = hidden
		return v
	}
	s := f.Sitting()
	now := nowDay(s.Moment(), s.Place(), rows.timeline, rows.moon)
	open := make(map[string]bool, len(v.open)+1)
	for k, b := range v.open {
		open[k] = b
	}
	if v.dayOpen(date, now) {
		delete(open, date)
		if date == now {
			v.closedNow = date
		}
	} else {
		open[date] = true
		if date == v.closedNow {
			v.closedNow = ""
		}
	}
	v.open = open
	return v
}

// enter is Enter on an event: Now lands on the row
// and the Chart cursor walks to the row's chart, a sky row's being Now.
// Details stays open (the plan's 7b).
func enter(f door.Facts, r question.TimelineRow, t *door.Act) {
	s := f.Sitting()
	sc := s.Scene()
	slots := s.Slots()
	if slots == nil {
		return
	}
	all := slots.All()
	target := len(all) - 1
	floatSelected := false
	for _, x := range sc.Set {
		floatSelected = floatSelected || x.Floating
	}
	if r.Numeral > 0 && r.Numeral <= len(sc.Set) && !floatSelected {
		for i, x := range all {
			if x == sc.Set[r.Numeral-1] {
				target = i
			}
		}
	}
	if target != s.Cursor() {
		t.Sitting(sitting.CursorTo{Index: target})
	}
	if floatSelected {
		var chart *store.Slot
		if r.Numeral > 0 && r.Numeral <= len(sc.Set) {
			chart = sc.Set[r.Numeral-1]
		}
		t.Sitting(sitting.RowEntered{Chart: chart})
	}
	t.Sitting(sitting.JumpTo{At: landedFor(r)})
}

// searchKey is a key while the filter's line takes them:
// letters and Space type, Backspace takes the last one back and on an empty
// line closes it, Enter closes it and keeps the query, Esc goes back to the
// query it opened with; the arrows and page keys do nothing. Closed, the
// cursor is on the row it had before `/`, else the nearest event, else the
// last row.
func (v view) searchKey(f door.Facts, rows Rows, k tea.KeyMsg, t *door.Act) bool {
	closed := false
	switch k.Type {
	case tea.KeyEnter:
		closed = true
	case tea.KeyEsc:
		closed, v.query = true, v.opened
	case tea.KeyBackspace, tea.KeyCtrlH:
		if v.query == "" {
			closed = true
		} else {
			q := []rune(v.query)
			v.query = string(q[:len(q)-1])
		}
	default:
		l := menu.FuzzyList[struct{}]{FilterText: v.query}
		if !l.TypeKey(k) {
			return true
		}
		v.query = l.FilterText
	}
	if closed {
		v.searching = false
	}
	if v.query == "" {
		v.hidden = nil
	}
	t.View(Surface, v)
	shown := shownRows(f, rows, v)
	if len(shown) == 0 {
		return true
	}
	at := -1
	for i, r := range shown {
		if itemOf(r) == v.before {
			at = i
		}
	}
	if at < 0 {
		if at = nearest(shown, f.Sitting().Moment()); at < 0 {
			at = len(shown) - 1
		}
	}
	t.Point(Surface, at, itemOf(shown[at]))
	return true
}

// Typing says the filter's line takes every key now.
func Typing(f door.Facts) bool {
	rows, ok := door.Answer[Rows](f, Surface)
	return ok && viewOf(f, rows).searching
}

// CursorRow is the row under the cursor as the view shows it.
func CursorRow(f door.Facts) (question.TimelineRow, bool) {
	rows, ok := door.Answer[Rows](f, Surface)
	if !ok {
		return question.TimelineRow{}, false
	}
	shown := shownRows(f, rows, viewOf(f, rows))
	if len(shown) == 0 {
		return question.TimelineRow{}, false
	}
	return shown[cursorIn(f, rows, shown)], true
}

// Entered is the row Enter jumped to while the moment is still where Enter
// put it: found among the rows with every day open,
// so a Moon row of a day since closed still holds, and read afresh from the
// list, never a copy taken at the press.
func Entered(f door.Facts) (question.TimelineRow, bool) {
	rows, ok := door.Answer[Rows](f, Surface)
	if !ok {
		return question.TimelineRow{}, false
	}
	v := viewOf(f, rows)
	if v.entered == "" || !f.Sitting().Moment().Equal(v.landed) {
		return question.TimelineRow{}, false
	}
	all := question.GroupRows(rows.timeline, rows.moon, rows.voids, func(string) bool { return true })
	for _, r := range all {
		if r.Group == nil && itemOf(r) == v.entered {
			return r, true
		}
	}
	return question.TimelineRow{}, false
}

// EndFilter ends the filter, its line closed and its query gone: a move of
// Now in time or place does it, so the cursor
// keeps following the moment where it can be seen.
func EndFilter(f door.Facts, t *door.Act) {
	v, _ := door.View[view](f, Surface)
	if rows, ok := door.Answer[Rows](f, Surface); ok {
		v = viewOf(f, rows)
	}
	if v.query == "" && !v.searching {
		return
	}
	v.query, v.searching, v.hidden = "", false, nil
	t.View(Surface, v)
}

// Query is the filter's query in force.
func Query(f door.Facts) string {
	rows, ok := door.Answer[Rows](f, Surface)
	if !ok {
		return ""
	}
	return viewOf(f, rows).query
}
