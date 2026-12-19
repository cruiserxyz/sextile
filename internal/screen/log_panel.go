package screen

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/menu"
	"github.com/cruiserxyz/sextile/internal/ui/pane"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// logGroupCells is the width of the Log's group column; the message starts
// one cell after it (play log_groups.go).
const logGroupCells = 9

// panelLines are the Log panel's lines: notes and errors, in the order said.
func (m Model) panelLines() []LogLine {
	var out []LogLine
	for _, l := range m.log.lines {
		if l.Lane == LaneNote || l.Lane == LaneError {
			out = append(out, l)
		}
	}
	return out
}

// groupCell is a group padded to the group column.
func groupCell(g door.Group) string {
	return string(g) + strings.Repeat(" ", max(logGroupCells-len(g), 0))
}

// renderPanelLine draws one Log line as the panel shows it, in room cells
// of words a row: the group in its column, one space, the words, which a
// line too long for one row carries on below, under the words, and never cuts.
// The group is coloured by kind, Settings yellow, Astrolog magenta, every
// other group cyan; an error is red in its group and its words. With colours
// off an error's words follow "! ", its continuation rows under the words
// (play console.go renderPanelLine).
func renderPanelLine(l LogLine, room int, cfg Config) []string {
	cell, words, mark := groupCell(l.Group), l.Text, ""
	if l.Lane == LaneError && !cfg.UseColor() {
		mark = term.ErrorLinePrefix
	}
	ink, inkCell := lipgloss.NewStyle(), lipgloss.NewStyle()
	switch {
	case !cfg.UseColor():
	case l.Lane == LaneError:
		ink = ink.Foreground(term.ErrorColour)
		inkCell = ink
	case l.Group == door.GroupSettings:
		inkCell = inkCell.Foreground(term.LogSettingsColour)
	case l.Group == door.GroupAstrolog:
		inkCell = inkCell.Foreground(term.LogAstrologColour)
	default:
		inkCell = inkCell.Foreground(term.LogFactColour)
	}
	rows := logPieces(words, room-len(mark))
	for i, p := range rows {
		lead, at := strings.Repeat(" ", logGroupCells), strings.Repeat(" ", len(mark))
		if i == 0 {
			lead, at = inkCell.Render(cell), mark
		}
		rows[i] = lead + " " + ink.Render(at+p)
	}
	return rows
}

// logPieces are a line's words as the rows they are drawn on, none wider than
// room: broken between words, a word wider than room broken inside it.
// Wrap may leave a row one cell over room at a hyphen; Hardwrap breaks it.
func logPieces(words string, room int) []string {
	if room < 1 {
		return []string{words}
	}
	return strings.Split(ansi.Hardwrap(ansi.Wrap(words, room, ""), room, true), "\n")
}

// logRoom is the cells a Log row has for words in the panel's rectangle r:
// inside the border, after the group column and its space, and after the
// cursor column while the Log holds the keys.
func (m Model) logRoom(w int, cfg Config) int {
	room := w - 2 - logGroupCells - 1
	if m.logHasKeys() {
		room -= ansi.StringWidth(menu.RowPrefix(true, false, false, false, cfg))
	}
	return room
}

// logPanelRows is each Log line as the rows it is drawn on, in the panel's
// current width; nil before the layout.
func (m Model) logPanelRows(cfg Config) [][]string {
	lay := m.layout()
	if lay == nil {
		return nil
	}
	r, ok := lay.rects[PanelLog]
	if !ok {
		return nil
	}
	room := m.logRoom(r.w, cfg)
	var out [][]string
	for _, l := range m.panelLines() {
		out = append(out, renderPanelLine(l, room, cfg))
	}
	return out
}

// logBox is the Log panel. Without the keys it shows its newest lines, the
// scroll mark's thumb at the bottom, for what it hides is above them. With the
// keys it shows the window around its cursor, the cursor row drawn as every
// list's is, and the cursor's place among the lines (play console.go
// renderConsole).
func (m Model) logBox(r panelRect, cfg Config) string {
	lines := m.panelLines()
	strip := tabStrip{tabs: []Tab{{Title: tabTitleLog}}}
	inner := r.h - 2
	room := m.logRoom(r.w, cfg)
	if !m.logHasKeys() {
		var rows []string
		for _, l := range lines {
			rows = append(rows, renderPanelLine(l, room, cfg)...)
		}
		box := renderTabbedBox(strip, r.w, r.h, false, cfg, strings.Join(rows, "\n"))
		if inner > 0 {
			total := max(len(rows), 1)
			box = pane.WithScrollIndicator(box, pane.Viewport{Total: total, Visible: inner, Offset: max(total-inner, 0)}, cfg, false)
		}
		return box
	}
	return m.listBox(m.panelList(cfg), r, strip, cfg)
}

// listBox draws the list v with the keys in r: the window around its cursor,
// the cursor's rows drawn as every list's cursor row is (its heading rows
// not), and the cursor's place among the lines.
func (m Model) listBox(v logList, r panelRect, strip tabStrip, cfg Config) string {
	cur, first, inner := m.cursorOf(v), m.firstOf(v), r.h-2
	blank := strings.Repeat(" ", ansi.StringWidth(menu.RowPrefix(true, false, false, false, cfg)))
	var rows []string
	for i, line := range v.rows {
		for k, p := range line {
			on := i == cur && k >= v.head[i]
			prefix := blank
			if k == v.head[i] {
				prefix = menu.RowPrefix(true, on, false, false, cfg)
			}
			rows = append(rows, menu.RenderRow(prefix+p, r.w-2, menu.CursorRowState(true, on), cfg))
		}
	}
	for _, p := range v.tail {
		rows = append(rows, menu.RenderRow(blank+p, r.w-2, menu.CursorRowState(true, false), cfg))
	}
	total := len(rows)
	rows = rows[min(first, total):min(first+max(inner, 0), total)]
	if len(v.lines) == 0 {
		rows = append([]string{logEmptyLine}, rows...)
	}
	box := renderTabbedBox(strip, r.w, r.h, true, cfg, strings.Join(rows, "\n"))
	box = pane.WithScrollIndicator(box, pane.Viewport{Total: total, Visible: inner, Offset: first}, cfg, true)
	return dialog.WithPositionCounter(box, dialog.Position{Cursor: cur, Total: len(v.lines)}, cfg, true)
}
