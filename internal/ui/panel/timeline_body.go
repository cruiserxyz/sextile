package panel

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/ui/menu"
	"github.com/cruiserxyz/sextile/internal/ui/pane"
	"github.com/cruiserxyz/sextile/internal/ui/term"
	"github.com/cruiserxyz/sextile/internal/ui/window"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// TimelineSearch is what the panel's last row needs: the query, whether the
// line is open, and how many rows the list holds before the filter.
type TimelineSearch struct {
	Show  bool
	Open  bool
	Query string
	Total int
}

// TimelineBag is everything RenderTimeline draws from, resolved by ui: the rows
// as shown, which of them are marked (Marked[i] for Rows[i]; AnyMarked says
// the list has any mark at all, which opens the selection column), the nearest event, whether the list has a row
// cursor shown (ShowCursor: the recorded cursor, attached or not) and whether its panel's border shows focus (Focused: the
// one fact that lights the cursor row), the row cursor and window, the search line, and whether the body
// dims while its tab waits.
type TimelineBag struct {
	Rows       []question.TimelineRow
	Marked     []bool
	AnyMarked  bool
	Nearest    int
	ShowCursor bool
	Focused    bool
	Cursor     int
	RowOffset  int
	Search     TimelineSearch
	// Lead says the list has the narrow lead column (the Timeline): the day
	// row's mark sits in it, and every other row leaves it blank. MoonSGR is
	// the Moon's colour in Bodies, for the day rows and the Moon rows.
	Lead    bool
	MoonSGR string
	InnerW  int
	InnerH  int
	Style   term.Style
	// Evidence, when set, gets one DrawnCell per row drawn, for the judge's
	// provenance check.
	Evidence *[]DrawnCell
}

// DisplayRow is a row as the panel shows it, copies it and filters it:
// AlignRow's layout, with a comparing transit or return row's numeral
// standing in its empty weekday column, where a weekday's second letter would
// sit (` ① ` against `Sat`), so every row keeps its width and the columns of
// numbered and sky rows line up by construction (C11, P4; operator,
// 2026-10-04). A transit row never carries a weekday (astrolog.TimelineRow);
// were one ever to, the numeral goes in front rather than be lost.
func DisplayRow(r question.TimelineRow, cfg term.Style) string {
	return DisplayRowPad(r, cfg, false)
}

// DisplayRowPad is DisplayRow with the Julian mark's four cells
// reserved on a row that has none, so a list holding both keeps its columns.
func DisplayRowPad(r question.TimelineRow, cfg term.Style, pad bool) string {
	if r.Numeral > 0 {
		glyph := NumeralForColour(r.Numeral, cfg)
		if r.Weekday != "" {
			return glyph + " " + AlignRowPad(r, pad)
		}
		r.Weekday = " " + glyph
	}
	return AlignRowPad(r, pad)
}

// leadWidth is the lead column: a mark and a space.
const leadWidth = 2

// Guide glyphs of a Moon row's date column.
func guideGlyph(g question.Guide) string {
	switch g {
	case question.GuideLine:
		return "│"
	case question.GuideLast:
		return "└"
	case question.GuideVoid:
		return "┊"
	}
	return " "
}

// DayMark is a day row's mark: `▸` closed, `▾` open.
func DayMark(open bool) string {
	if open {
		return "▾"
	}
	return "▸"
}

// NearestMarker is the mark for Now: `»`.
const NearestMarker = "»"

// withNearestMarker puts the mark for Now in the first cell of the lead column of
// a row DisplayTimelineRow drew, the cell a day row's own mark stands in, in the
// focus colour with colours on. restore is the SGR of the run the row is in,
// written again after the mark's own reset.
func withNearestMarker(body string, cfg term.Style, restore string) string {
	cells := []rune(body)
	if len(cells) < 2 {
		return body
	}
	mark := NearestMarker
	if cfg.UseColor() {
		mark = lipgloss.NewStyle().Foreground(cfg.FocusColour()).Render(mark) + restore
	}
	return mark + string(cells[1:])
}

// DisplayTimelineRow is a Timeline row as the panel draws it: DisplayRowPad
// behind the lead column of two cells, whose first is the mark for Now
// (withNearestMarker). A day row puts its mark there, its date in the date
// column of every row, no time, and its summary at the event column; a Moon row
// holds its guide in its date column and keeps its time and event columns where
// every row has them.
func DisplayTimelineRow(r question.TimelineRow, cfg term.Style, pad bool) string {
	switch {
	case r.Group != nil:
		g := r.Group
		mark := ""
		if r.Julian {
			mark = " Jul"
		} else if pad {
			mark = "    "
		}
		return fmt.Sprintf("%s %-3s %10s%s %7s %5s %s", DayMark(g.Open), g.Weekday, g.Date, mark, "", "", g.Summary(func(n int) string { return NumeralForColour(n, cfg) }))
	case r.Guide != question.GuideNone:
		r.Weekday = ""
		r.Date = fmt.Sprintf("%-10s", guideGlyph(r.Guide))
		return "  " + DisplayRowPad(r, cfg, pad)
	}
	return "  " + DisplayRowPad(r, cfg, pad)
}

// AnyJulian says whether any of the rows is dated on the Julian branch.
func AnyJulian(rows []question.TimelineRow) bool {
	for _, r := range rows {
		if r.Julian {
			return true
		}
	}
	return false
}

// AlignRowPad lays one row out in columns: weekday (4), date (10, right),
// time (7, right), "trans" (5), first body (7, right, never cut), then the
// rest exactly as Astrolog wrote it. Only the spaces between Astrolog's words
// are Sextile's (D9). The columns come from the parser; Line is not re-read.
// The Julian mark ` Jul` follows the date of a row Astrolog's reader took on
// the Julian branch (the specification C7), or four spaces in its place when
// pad says another row of the list has it.
func AlignRowPad(r question.TimelineRow, pad bool) string {
	trans := "     "
	if r.Transit {
		trans = "trans"
	}
	mark := ""
	if r.Julian {
		mark = " Jul"
	} else if pad {
		mark = "    "
	}
	return fmt.Sprintf("%-3s %10s%s %7s %s %7s%s", r.Weekday, r.Date, mark, r.Time, trans, r.Body, r.Rest)
}

// RenderTimeline draws the window of timeline rows. A row is Astrolog's
// line, clipped at the panel edge — truncated, never wrapped, because one
// row is one event and Enter and the cursor both depend on that (V2) — and
// the cursor row carries the shared active-row treatment only while the
// panel's border shows focus, and is bold alone while something else has the
// keyboard, whether Details is attached or not.
func RenderTimeline(bag TimelineBag) (string, pane.Viewport) {
	rows, search, innerW, innerH, cfg := bag.Rows, bag.Search, bag.InnerW, bag.InnerH, bag.Style
	if innerW <= 0 || innerH <= 0 {
		return "", pane.Viewport{}
	}
	listH := innerH
	if search.Show {
		listH = innerH - 1
	}
	scroll := pane.Viewport{Total: len(rows), Visible: listH, Offset: window.ClampOffset(bag.RowOffset, len(rows), listH)}
	end := min(scroll.Offset+listH, len(rows))
	pad := AnyJulian(rows)
	out := make([]string, 0, innerH)
	for i := scroll.Offset; i < end; i++ {
		cursorRow := bag.ShowCursor && i == bag.Cursor
		body := DisplayRowPad(rows[i], cfg, pad)
		if bag.Lead {
			body = DisplayTimelineRow(rows[i], cfg, pad)
			moon := ""
			if (rows[i].Group != nil || rows[i].Guide != question.GuideNone) && bag.MoonSGR != "" && cfg.UseColor() {
				moon = bag.MoonSGR
			}
			if i == bag.Nearest {
				body = withNearestMarker(body, cfg, moon)
			}
			if moon != "" {
				body = moon + body + term.SGRReset
			}
		}
		text := menu.RowPrefix(bag.Focused, cursorRow, i < len(bag.Marked) && bag.Marked[i], bag.AnyMarked, cfg) + body
		// The cursor row is bold, with the band while Details has the keyboard;
		// no other row is bold. The nearest event carries its mark instead.
		state := menu.CursorRowState(bag.Focused, cursorRow)
		cut := term.CutRight(text, innerW, cfg)
		if bag.Evidence != nil {
			prefix := ansi.StringWidth(menu.RowPrefix(bag.Focused, cursorRow, i < len(bag.Marked) && bag.Marked[i], bag.AnyMarked, cfg))
			*bag.Evidence = append(*bag.Evidence, timelineCell(rows[i], cut, i-scroll.Offset, prefix))
		}
		out = append(out, menu.RenderRow(cut, innerW, state, cfg))
	}
	if search.Show {
		if len(rows) == 0 && search.Query != "" && listH > 0 {
			out = append(out, term.CutRight(NoRowMatches, innerW, cfg))
		}
		for len(out) < listH {
			out = append(out, "")
		}
		// With no query every row matches: the count is the total, whatever
		// closed days keep out of rows.
		shown := question.PrintedRows(rows)
		if search.Query == "" {
			shown = search.Total
		}
		out = append(out, drawSearchLine(search.Open, search.Query, shown, search.Total, innerW, cfg))
	}
	return strings.Join(out, "\n"), scroll
}

// timelineCell is row's drawn value: line the row as drawn and cut, its
// prefix prefixW cells wide. Text is what stands after the prefix, its
// spaces trimmed and Col moved past the leading ones; Heading the row's
// bodies and natal numeral ("Moon Sun natal 2"). A day row is Sextile's own
// grouping, and a row with no command was drawn from none: both are listed,
// with no Source.
func timelineCell(r question.TimelineRow, line string, at, prefixW int) DrawnCell {
	plain := ansi.Strip(line)
	content := ansi.Cut(plain, prefixW, ansi.StringWidth(plain))
	lead := len(content) - len(strings.TrimLeft(content, " "))
	c := DrawnCell{Line: at, Col: prefixW + lead, Text: strings.TrimSpace(content), Object: r.Object, Column: -1,
		At: r.Instant, Numeral: r.Numeral}
	var names []string
	for _, o := range []aspect.Object{r.Object, r.OtherObject} {
		if o.Name != "" {
			names = append(names, o.Name)
		}
	}
	if r.Numeral > 0 {
		names = append(names, fmt.Sprintf("natal %d", r.Numeral))
	}
	c.Heading = strings.Join(names, " ")
	switch {
	case r.Group != nil:
		c.Kind = "none-yet: a day row, Sextile's grouping of the Moon list"
		return c
	case r.Command == "":
		c.Kind = "none-yet: a row with no command"
		return c
	}
	c.Source = r.Command
	c.Search = r.Search.String()
	if r.Parent != "" {
		c.Search = "moon-" + c.Search
	}
	return c
}
