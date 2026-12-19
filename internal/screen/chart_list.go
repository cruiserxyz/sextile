package screen

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
	"github.com/cruiserxyz/sextile/internal/ui/menu"
	"github.com/cruiserxyz/sextile/internal/ui/pane"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// The chart list (ctrl+o), copied from the old screen (play c4607bad
// ui/chart_modal.go, startup_perimeter.go applyChartsLoaded, startup_resolve.go
// loadChartsCmd, failures.go refusedReason): the charts in the charts folder,
// filtered as typed and ticked with Space. A file that cannot be read is
// listed with its reason below the charts, and a chart that will not open is
// marked, its reason under the list while the cursor is on it: the cursor and
// Enter see the readable charts only. The list is read each time it opens; it
// shows a loading line until the read is in. Enter is the screen's to act on
// (chart_open.go): it opens the chart under the cursor, or the ticked ones.

// kindOpenChart is the chart list's kind on the statechart.
const kindOpenChart state.PopupKind = "open-chart"

// chartList is the list's value on the stack.
//
// Its invariants, as the old picker's: Matches derives from FilterText
// (refilter) and is never set directly; the cursor stays on a match; the
// window scrolls with the cursor over the rows the charts actually get
// (chartBlockHeight), so the row Enter opens is the row marked on screen.
type chartList struct {
	menu.FuzzyList[store.NamedChart]

	charts  []store.NamedChart // the charts the folder holds; nil until read
	drops   []store.ChartDrop  // the files that could not be read
	loaded  bool               // the read is in (loading and empty are not the same)
	loadErr error              // the read failed
	// refused is why each listed chart file will not open, by file name: its
	// row carries a red ! and, under the cursor, refusedReason; Enter on it
	// says failureReason in the Log.
	refused map[string]error

	// fit is the list's size, decided once, when the first read of this
	// opening is in, for everything the folder holds then: a chart that
	// appears later does not resize the box. Zero until then.
	fit dialog.Fit

	// ticked is the chart files ticked with Space, in the order they were
	// ticked. They live as long as the list is open.
	ticked []string

	// cfg and now are the screen's, lent when it draws (Lend): now is today,
	// for the age beside each name.
	cfg Config
	now time.Time
	// clock spells the charts' dates: the settings the screen holds, read when it draws.
	clock question.ClockPref
	// enter is Enter taken on this key: the screen opens the charts once the
	// key's transaction is applied (takeRequest); rename is ctrl+r, which
	// opens the title form on the chart under the cursor.
	enter, rename bool
	// land is the file the cursor lands on when the next read is in (a
	// renamed chart); "" for none.
	land string
	// seed is the want of the newest ctrl+r's read of a copy, 0 for none:
	// only its answer opens the form, though an older one was decided first.
	seed uint64
}

func (chartList) Kind() state.PopupKind { return kindOpenChart }
func (chartList) Over() bool            { return false }

// Listed: `?` opens Keybindings over the list, as over every list popup.
func (chartList) Listed() bool { return true }

func (p chartList) Box(f door.Facts, w, h int) string {
	p.clock = clockOf(f.Settings())
	return renderChartList(p, p.cfg, w, h)
}

// maxChartResults caps a filtered result set: a generous ceiling for a
// curated chart folder.
const maxChartResults = 200

// refilter recomputes the matches from what was typed. An empty filter shows
// the whole folder, sorted; a filter runs store.FilterCharts.
func (p *chartList) refilter() {
	if !p.loaded {
		p.Clear()
		return
	}
	if p.FilterText == "" {
		p.SetMatches(p.charts, false)
		return
	}
	found, truncated := store.FilterCharts(p.charts, p.FilterText, maxChartResults)
	p.SetMatches(p.tickedFirst(found), truncated)
}

// tickedFirst puts the ticked charts at the top of a search's matches, in the
// order they were ticked, whether they match or not.
func (p *chartList) tickedFirst(found []store.NamedChart) []store.NamedChart {
	top := p.tickedCharts()
	if len(top) == 0 {
		return found
	}
	out := top
	for _, c := range found {
		if !p.isTicked(c) {
			out = append(out, c)
		}
	}
	return out
}

func (p *chartList) isTicked(c store.NamedChart) bool {
	return slices.Contains(p.ticked, c.Source.File)
}

// tickedCharts is the ticked charts the folder still lists and can open, in
// tick order.
func (p *chartList) tickedCharts() []store.NamedChart {
	var out []store.NamedChart
	for _, f := range p.ticked {
		for _, c := range p.charts {
			if c.Source.File != f {
				continue
			}
			if _, refused := p.refused[f]; !refused {
				out = append(out, c)
			}
			break
		}
	}
	return out
}

// toggleTick ticks the chart under the cursor, or unticks it. A chart that
// will not open cannot be ticked. While a search is typed the ticked charts
// move to the top: ticking leaves the cursor on the first row below them, and
// unticking on the chart where it went.
func (p *chartList) toggleTick(height int) {
	if p.loadErr != nil || p.Cursor < 0 || p.Cursor >= len(p.Matches) {
		return
	}
	c := p.Matches[p.Cursor]
	f := c.Source.File
	if _, refused := p.refused[f]; refused {
		return
	}
	on := p.isTicked(c)
	if on {
		p.ticked = slices.DeleteFunc(slices.Clone(p.ticked), func(t string) bool { return t == f })
	} else {
		p.ticked = append(slices.Clone(p.ticked), f)
	}
	if p.FilterText == "" {
		return
	}
	p.refilter()
	p.Cursor = min(len(p.ticked), max(len(p.Matches)-1, 0))
	if on {
		for i, m := range p.Matches {
			if m.Source.File == f {
				p.Cursor = i
			}
		}
	}
	p.ScrollTo(p.Cursor, height)
}

// withLoad is the list with the folder's read in: a
// failed read shows its error, a read that succeeded replaces the charts, the
// unreadable files and the refusals whole. The filter typed so far is applied
// again; the size is decided at the first read, in cfg, without the ages (the
// old picker sized itself before it knew today).
func (p chartList) withLoad(lib question.Library, err error, cfg Config) chartList {
	p.loaded = true
	if err != nil {
		p.loadErr, p.charts, p.drops = err, nil, nil
	} else {
		p.loadErr = nil
		p.charts, p.drops = lib.Charts, lib.Drops
		p.refused = maps.Clone(lib.Refused)
	}
	p.refilter()
	if p.fit.Width == 0 {
		undated := p
		undated.now = time.Time{}
		p.fit = chartFit(undated, cfg)
	}
	return p
}

// refusedReason is why a chart file the chart guard refuses does not open, as
// the list says it under the cursor: a red ! and its reason inside the list.
func refusedReason(err error) string {
	if refused := (*question.ChartRefused)(nil); errors.As(err, &refused) {
		return "It does not open: " + refusedLine(refused) + "."
	}
	return "Its file cannot be read as a chart, so it does not open."
}

// openChartBindings is the list's table. ctrl+r (rename) is the list's own
// key, offered on a chart file under the cursor.
func openChartBindings() []keys.BindingEntry {
	return keys.TitledLocal(append([]keys.BindingEntry{
		keys.ListUp().ShownWhen(func(c keys.Context) bool { return c.Popup.Rows > 1 }), keys.ListDown(),
		{ID: keys.BindingToggle, Binding: key.NewBinding(key.WithKeys(" ")), Title: "Tick", BarKey: "space", Bar: true, When: func(c keys.Context) bool { return c.Popup.Rows > 0 }},
		openTicked(),
		{ID: keys.BindingRename, Binding: key.NewBinding(key.WithKeys("ctrl+r")), Title: "Rename", BarKey: "ctrl+r", Bar: true, When: func(c keys.Context) bool { return c.Picker.Renames }},
		keys.CloseOn("Cancel"),
	}, keys.PageEntries()...))
}

// openTicked is Enter in the list: it opens the chart under the cursor, or,
// with charts ticked, those and only those, and the bar says how many.
func openTicked() keys.BindingEntry {
	e := keys.Confirm("Open").ShownWhen(func(c keys.Context) bool { return c.Popup.Rows > 0 })
	e.TitleFn = func(c keys.Context) string {
		if c.Picker.Ticked > 0 {
			return fmt.Sprintf("Open %d", c.Picker.Ticked)
		}
		return "Open"
	}
	return e
}

// Lend is the list with the screen's style and today, for the ages.
func (p chartList) Lend(l door.Lent) door.Popup {
	p.cfg, _ = l.Style.(Config)
	p.now = l.Now
	return p
}

// KeyBar is the bar's context over the list: c is the main screen's.
func (p chartList) KeyBar(c keys.Context) keys.Context {
	return keys.Context{Owner: keys.OwnerOpenChart, Style: c.Style, Leader: c.Leader, Table: openChartBindings(),
		Popup: keys.PopupFacts{Rows: len(p.Matches)}, Picker: keys.PickerFacts{Ticked: len(p.ticked), Renames: p.renames()}}
}

// renames says ctrl+r acts: on a chart file under the cursor.
func (p chartList) renames() bool {
	if p.loadErr != nil || p.Cursor < 0 || p.Cursor >= len(p.Matches) {
		return false
	}
	return p.Matches[p.Cursor].Source.Kind == store.ChartKindFile
}

// reloaded is the list read again after a rename: the filter cleared, the
// rows gone until the read is in, the cursor to land on land.
func (p chartList) reloaded(land string) chartList {
	p.ResetFilter()
	p.loaded = false
	p.Clear()
	p.land = land
	return p
}

// landed puts the cursor on the file a rename asked for, once the read is in;
// height is the terminal's.
func (p chartList) landed(height int) chartList {
	if p.land == "" {
		return p
	}
	for i, c := range p.Matches {
		if c.Source.File == p.land {
			p.Cursor = i
			p.ScrollTo(i, chartBlockHeight(p, dialog.FilterListRows(height, 0, 0, p.FilterText)))
		}
	}
	p.land = ""
	return p
}

// Update is one key while the list is on top. Esc closes it, opening nothing.
func (p chartList) Update(f door.Facts, inv uint64, msg tea.KeyMsg, t *door.Act) door.Popup {
	p.clock = clockOf(f.Settings())
	_, h := f.Size()
	block := func() int { return chartBlockHeight(p, dialog.FilterListRows(h, 0, 0, p.FilterText)) }
	switch keys.MatchBinding(msg, openChartBindings()) {
	case keys.BindingToggle:
		p.toggleTick(block())
		return p
	case keys.BindingConfirm:
		if p.loadErr != nil || len(p.Matches) == 0 {
			return p
		}
		p.enter = true // a refused chart's Enter is told in the Log (pickFromList)
		return p
	case keys.BindingRename:
		p.rename = p.renames()
		return p
	case keys.BindingListUp:
		p.MoveUp()
		p.ScrollTo(p.Cursor, block())
		return p
	case keys.BindingListDown:
		p.MoveDown()
		p.ScrollTo(p.Cursor, block())
		return p
	case keys.BindingPageUp:
		p.Page(menu.PageUp, block())
		return p
	case keys.BindingPageDown:
		p.Page(menu.PageDown, block())
		return p
	case keys.BindingPageHome:
		p.Page(menu.PageHome, block())
		return p
	case keys.BindingPageEnd:
		p.Page(menu.PageEnd, block())
		return p
	case keys.BindingClose:
		t.Close(inv)
		return p
	}
	if p.TypeKey(msg) {
		p.refilter()
		p.Cursor = 0
		if p.FilterText != "" {
			// The first match below the ticked rows, so Space ticks what was
			// typed for.
			if top := len(p.tickedCharts()); top < len(p.Matches) {
				p.Cursor = top
			}
		}
		p.Offset = 0
		p.ScrollTo(p.Cursor, block())
	}
	return p
}

// renderChartList draws the list: the charts, the unreadable files, the
// filter line while one is typed, and the position. Only readable charts are positions.
func renderChartList(p chartList, cfg Config, termW, termH int) string {
	pos := dialog.Position{Cursor: p.Cursor}
	if p.loaded && p.loadErr == nil {
		pos.Total = len(p.Matches)
	}
	return dialog.Render(dialog.Box{
		Title:    dialog.TitleOpenChart,
		Fit:      p.fitOrNow(cfg),
		Position: listCounter(&pos, cfg),
		Scroll: func(height int) (pane.Viewport, int) {
			block := chartBlockHeight(p, height)
			_, offset := p.WindowAt(p.Cursor, block)
			return pane.Viewport{Total: pos.Total, Visible: block, Offset: offset}, 0
		},
		Filter: &dialog.Filter{Prompt: dialog.FindPrompt, Text: p.FilterText},
	}, cfg, termW, termH, popupChrome(cfg), func(width, height int) string {
		return renderChartResultList(p, cfg, width, height)
	})
}

// fitOrNow is the size the list was given at its first read, or, before it,
// the size of what it shows now.
func (p chartList) fitOrNow(cfg Config) dialog.Fit {
	f := p.fit
	if f.Width == 0 {
		f = chartFit(p, cfg)
	}
	if len(p.ticked) > 0 && cfg.UseColor() {
		// With colours on a tick takes two cells before the name, added once a
		// chart is ticked, so a tick never shortens a name.
		f.Width += 2
	}
	return f
}

// chartFit is the list's size for everything the folder holds: wide enough
// for the widest chart and the unreadable files' lines up to a sentence; as
// tall as every chart and the unreadable files' block, which keeps no more
// rows than the charts have (chartBlockHeight reserves them by the same rule).
func chartFit(p chartList, cfg Config) dialog.Fit {
	switch {
	case p.loadErr != nil:
		w, rows := menu.FitMessage(fmt.Sprintf("(charts unavailable: %v)", p.loadErr), dialog.SearchLineWidth(dialog.FindPrompt), dialog.ProseWidth)
		return dialog.Fit{Width: w, Rows: rows}
	case !p.loaded:
		return dialog.Fit{Width: 1, Rows: 1} // "(loading charts…)"
	}
	fit := dialog.Fit{Width: 1}
	for _, c := range p.charts {
		_, refused := p.refused[c.Source.File]
		fit.Width = max(fit.Width, menu.RowWidth(chartRow(c, false, refused, p.now, p.clock), cfg))
	}
	drops := chartDropLines(p.drops)
	for _, l := range drops {
		fit.Width = max(fit.Width, min(ansi.StringWidth(l), dialog.ProseWidth))
	}
	block := 1 // the charts, or the one line that says there are none
	switch {
	case len(p.charts) == 0 && len(drops) > 0:
		block = 0
	case len(p.charts) > 0:
		block = len(p.charts)
	}
	fit.Rows = block + len(drops)
	if len(p.charts) > 0 {
		fit.Rows = block + min(len(drops), block)
	}
	if len(p.refused) > 0 {
		fit.Rows += refusalRows
		// Wide enough that a reason fits its rows, as a sentence goes.
		for _, why := range p.refused {
			fit.Width = max(fit.Width, min(ansi.StringWidth(refusedReason(why))/(refusalRows-1)+8, dialog.ProseWidth))
		}
	}
	return fit
}

// refusalRows is what the reason a chart does not open takes under the list
// while the cursor is on it: a rule and up to three lines.
const refusalRows = 4

// cursorRefusal is why the chart under the cursor does not open, or "".
func cursorRefusal(p chartList) string {
	if p.Cursor < 0 || p.Cursor >= len(p.Matches) {
		return ""
	}
	why, ok := p.refused[p.Matches[p.Cursor].Source.File]
	if !ok {
		return ""
	}
	return refusedReason(why)
}

// refusalLines is the reason the chart under the cursor does not open, as the
// list shows it under its rows: a rule, then the reason after the red !,
// wrapped to the width.
func refusalLines(why string, cfg Config, width int) []string {
	out := []string{menu.Rule(cfg, width)}
	for i, l := range dialog.MessageLines(why, width-2) {
		if i == refusalRows-1 {
			break
		}
		lead := "  "
		if i == 0 {
			lead = term.RenderErrorMark("!", cfg) + " "
		}
		out = append(out, menu.Note(lead+l, width, cfg))
	}
	return out
}

// renderChartResultList lays the list out in two blocks: the charts, then
// the files that could not be read. The unreadable block keeps a reserved
// tail (at most half the rows when charts share the list), overflowing into
// one counted line: an astrologer whose files failed to read is never told
// they have no charts.
func renderChartResultList(p chartList, cfg Config, width, height int) string {
	if p.loadErr != nil {
		return menu.Message(fmt.Sprintf("(charts unavailable: %v)", p.loadErr), width, height)
	}
	if !p.loaded {
		return menu.Message("(loading charts…)", width, height)
	}
	block := chartBlockHeight(p, height)
	lines := make([]string, 0, height)
	lines = append(lines, chartBlock(p, cfg, width, block)...)
	// The unreadable files keep the foot of the list, whatever the filter left.
	for len(lines) < block {
		lines = append(lines, menu.Note("", width, cfg))
	}
	if why := cursorRefusal(p); why != "" {
		lines = append(lines, refusalLines(why, cfg, width)...)
		for len(lines) < block+refusalRows {
			lines = append(lines, menu.Note("", width, cfg))
		}
	}
	lines = append(lines, chartDropBlock(fitDropLines(chartDropLines(p.drops), height-len(lines)), cfg, width)...)
	return menu.Block(lines, width, height)
}

// chartBlockHeight is how many of the list's rows the charts get: the rest is
// reserved for the unreadable files, at most half the list when charts share
// it, and never all of it. Drawing and the keys both ask it, so the window
// the cursor scrolls is the window that is painted.
func chartBlockHeight(p chartList, height int) int {
	if cursorRefusal(p) != "" && height > refusalRows {
		height -= refusalRows
	}
	reserved := len(p.drops)
	if reserved > 0 && len(p.charts) > 0 {
		if half := (height + 1) / 2; reserved > half {
			reserved = half
		}
		if reserved > height-1 { // the chart block always keeps a row to speak in
			reserved = height - 1
		}
	}
	return height - min(max(reserved, 0), height)
}

// chartBlock is the charts' block: the matches, or the one line that says why
// there are none. "(no saved charts yet)" is said only when the folder holds
// no chart and no unreadable file: with unreadable files the rows below are
// the whole story, so this block yields its rows to them.
func chartBlock(p chartList, cfg Config, width, height int) []string {
	if height < 1 {
		return nil
	}
	if len(p.charts) == 0 {
		if len(p.drops) > 0 {
			return nil
		}
		return []string{menu.Note("(no saved charts yet)", width, cfg)}
	}
	if len(p.Matches) == 0 {
		return []string{menu.Note("(no matches)", width, cfg)}
	}
	visible, offset := p.WindowAt(p.Cursor, height)
	lines := make([]string, 0, height)
	for i, c := range visible {
		_, refused := p.refused[c.Source.File]
		r := chartRow(c, offset+i == p.Cursor, refused, p.now, p.clock)
		r.Ticked = p.isTicked(c)
		lines = append(lines, menu.Row(r, cfg, width))
	}
	return lines
}

// chartDropLines is one row per unreadable file, in a chart row's shape so
// the two read as one list, marked with "!" where a chart row has its cursor.
func chartDropLines(drops []store.ChartDrop) []string {
	lines := make([]string, 0, len(drops))
	for _, d := range drops {
		lines = append(lines, fmt.Sprintf("! %s  —  %s", d.File, d.Reason))
	}
	return lines
}

// fitDropLines trims the unreadable block to its rows, spending the last row
// on the count it had to hide: one row still reports every unreadable file.
func fitDropLines(lines []string, budget int) []string {
	if budget < 1 || len(lines) == 0 {
		return nil
	}
	if len(lines) <= budget {
		return lines
	}
	out := make([]string, 0, budget)
	out = append(out, lines[:budget-1]...)
	return append(out, fmt.Sprintf("! …%d more could not be read", len(lines)-(budget-1)))
}

// chartDropBlock fits the unreadable rows to the width and greys them. They
// cannot be picked: no cursor, and not the row renderer's shape.
func chartDropBlock(lines []string, cfg Config, width int) []string {
	out := make([]string, 0, len(lines))
	for _, row := range lines {
		row = menu.Note(row, width, cfg)
		if cfg.UseColor() {
			row = term.ChartDropStyle.Render(row)
		}
		out = append(out, row)
	}
	return out
}

// chartRow is one chart: its name on the left, its age after it, and its
// place and date at the right edge so the dates line up down the list. A
// missing place or date is left out.
func chartRow(c store.NamedChart, cursor, refused bool, now time.Time, clock question.ClockPref) menu.RowSpec {
	tail := ""
	if age, ok := chartAge(c, now); ok {
		tail = fmt.Sprintf(" (%d)", age)
	}
	return menu.RowSpec{Left: c.Name, LeftTail: tail, Right: []string{c.Place.Display(), chartDate(c, clock)}, Cursor: cursor, Alert: refused}
}

// chartAge is the completed years from the chart's stated civil date to
// now's date. The stated date is read as Astrolog reads it, Julian before 15
// October 1582, and compared on the same calendar as now. A chart with no
// usable date, a zero now, or a date after now has no age.
func chartAge(c store.NamedChart, now time.Time) (int, bool) {
	if now.IsZero() || !hasDate(c) {
		return 0, false
	}
	by, bm, bd, ok := question.GregorianDay(c.Year, c.Month, c.Day)
	if !ok {
		return 0, false
	}
	y, m, d := now.Date()
	age := y - by
	if m < bm || (m == bm && d < bd) {
		age--
	}
	if age < 0 {
		return 0, false
	}
	return age, true
}

// hasDate says the chart file states a usable date.
func hasDate(c store.NamedChart) bool { return c.Month >= 1 && c.Month <= 12 && c.Day >= 1 }

// chartDate is the row's date as the chart file states it, in the clock's date
// order, spelled from the fields so a Julian `29 Feb 1500` stays what the file
// says. A file that states no usable date shows none.
func chartDate(c store.NamedChart, clock question.ClockPref) string {
	if !hasDate(c) {
		return ""
	}
	return question.CivilDate(c.Year, c.Month, c.Day, clock)
}
