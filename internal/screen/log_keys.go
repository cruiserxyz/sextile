package screen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
	"github.com/cruiserxyz/sextile/internal/ui/menu"
	"github.com/cruiserxyz/sextile/internal/ui/window"
)

// The Log takes the keys with `,L`: the statechart's Log mode, beside the
// panel ring, so no panel's focus changes and no work starts or waits. While
// it holds them the Log moves a cursor over its lines, copies the line
// (Enter) or all of them (`,y`); every key it does not own gives the keys
// back and then runs from the main screen (play log_focus.go).

// logEmptyLine is what the Log with the keys shows with no line yet.
const logEmptyLine = "(no messages yet)"

// logOnScreen says the Log panel is drawn with room for a line.
func (m Model) logOnScreen() bool {
	lay := m.layout()
	if lay == nil {
		return false
	}
	r, ok := lay.rects[PanelLog]
	return ok && r.h > 2
}

// logVisible is how many lines the Log panel shows.
func (m Model) logVisible() int {
	if lay := m.layout(); lay != nil {
		if r, ok := lay.rects[PanelLog]; ok {
			return max(r.h-2, 0)
		}
	}
	return 0
}

// logHasKeys says the Log holds the keys.
func (m Model) logHasKeys() bool { return m.st.Mode() == state.Log }

// focusLog is `,L`: the Log takes the keys, its cursor on the newest line.
// With the Log already holding them, or no Log on screen, it opens the
// console.
func (m Model) focusLog() (tea.Model, tea.Cmd) {
	if m.logHasKeys() || !m.logOnScreen() {
		return m.openConsole(), nil
	}
	m.st, _ = state.Step(m.st, state.SetMode{Mode: state.Log})
	v := m.panelList(m.style())
	if len(v.lines) == 0 {
		m.st, _ = state.Step(m.st, state.LogLine{Win: window.TopWindow()})
		return m, nil
	}
	return m.holdLine(v, len(v.lines)-1, 0), nil
}

// logBindings is the Log's table while it holds the keys.
func logBindings() []keys.BindingEntry {
	return keys.TitledLocal([]keys.BindingEntry{
		{ID: keys.BindingListUp, Binding: key.NewBinding(key.WithKeys("up", "k")), Title: "Move row up", BarKey: "up", When: func(c keys.Context) bool { return c.Log.Lines > 0 }},
		{ID: keys.BindingListDown, Binding: key.NewBinding(key.WithKeys("down", "j")), Title: "Move row down", BarKey: "down", When: func(c keys.Context) bool { return c.Log.Lines > 0 }},
		{ID: keys.BindingConfirm, Binding: key.NewBinding(key.WithKeys("enter")), Title: "Copy line", BarKey: "enter", Bar: true, When: func(c keys.Context) bool { return c.Log.Lines > 0 }},
		keys.PlaceEntry(keys.OwnerLog, keys.VariantDefault, keys.BindingCopy),
		{ID: keys.BindingConsole, Binding: key.NewBinding(key.WithKeys("l")), Title: "Log console", BarKey: "l"},
		{ID: keys.BindingPageUp, Binding: key.NewBinding(key.WithKeys("pgup")), Title: "Page list up", BarKey: "pgup", When: func(c keys.Context) bool { return c.Log.Lines > 0 }},
		{ID: keys.BindingPageDown, Binding: key.NewBinding(key.WithKeys("pgdown")), Title: "Page list down", BarKey: "pgdown", When: func(c keys.Context) bool { return c.Log.Lines > 0 }},
		{ID: keys.BindingPageHome, Binding: key.NewBinding(key.WithKeys("home", "g")), Title: "First row", BarKey: "home/g", When: func(c keys.Context) bool { return c.Log.Lines > 0 }},
		{ID: keys.BindingPageEnd, Binding: key.NewBinding(key.WithKeys("end", "G")), Title: "Last row", BarKey: "end/G", When: func(c keys.Context) bool { return c.Log.Lines > 0 }},
		{ID: keys.BindingClose, Binding: key.NewBinding(key.WithKeys("esc", "q")), Title: "Back", BarKey: "esc", Bar: true, Pinned: true},
	})
}

// logKey is a key while the Log holds the keys.
func (m Model) logKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	id := keys.MatchBinding(msg, keys.Available(m.keyFacts(), logBindings()))
	switch id {
	case keys.BindingClose:
		return m.leaveLog(), nil
	case keys.BindingListUp:
		return m.moveLog(-1), nil
	case keys.BindingListDown:
		return m.moveLog(+1), nil
	case keys.BindingPageUp, keys.BindingPageDown, keys.BindingPageHome, keys.BindingPageEnd:
		return m.pageLog(pageOpOf[id]), nil
	case keys.BindingConfirm:
		return m.copyLogLines(m.panelLines()[m.logCursor():m.logCursor()+1], false)
	case keys.BindingConsole:
		return m.openConsole(), nil
	}
	return m.leaveLog().mainDispatch(msg)
}

// leaveLog gives the keys back to the main screen.
func (m Model) leaveLog() Model {
	m.st, _ = state.Step(m.st, state.SetMode{Mode: state.Normal})
	return m
}

// logCursor is the Log's cursor, inside its lines.
func (m Model) logCursor() int {
	return min(m.st.Focus().LogCursor, max(len(m.panelLines())-1, 0))
}

// logList is the Log's list as one view draws it, the panel (the Log mode)
// or the console (the Console mode): one list code serves both. Its window
// counts in rows, its cursor in lines.
type logList struct {
	console bool
	lines   []LogLine
	rows    [][]string // each line's rows, its heading rows first
	head    []int      // how many of a line's rows head it, above its words
	tail    []string   // rows after the last line: the console's standing area
	visible int
}

// starts is the row each line starts on, and the rows drawn in all.
func (v logList) starts() (start []int, total int) {
	for _, r := range v.rows {
		start = append(start, total)
		total += len(r)
	}
	return start, total + len(v.tail)
}

// panelList is the Log panel's list.
func (m Model) panelList(cfg Config) logList {
	v := logList{lines: m.panelLines(), rows: m.logPanelRows(cfg), visible: m.logVisible()}
	v.head = make([]int, len(v.lines))
	if len(v.rows) != len(v.lines) {
		v.rows = make([][]string, len(v.lines))
		for i := range v.rows {
			v.rows[i] = []string{""}
		}
	}
	return v
}

// list is the list with the keys: the console's in the Console mode, else
// the panel's.
func (m Model) list() logList {
	if m.consoleHasKeys() {
		return m.consoleList(m.style())
	}
	return m.panelList(m.style())
}

// cursorOf is v's cursor, inside its lines.
func (m Model) cursorOf(v logList) int {
	c := m.st.Focus().LogCursor
	if v.console {
		c = m.st.Focus().ConsoleCursor
	}
	return min(c, max(len(v.lines)-1, 0))
}

// firstOf is v's first row drawn.
func (m Model) firstOf(v logList) int {
	start, total := v.starts()
	if len(start) == 0 {
		return 0
	}
	win, cur := m.st.Focus().Log, m.cursorOf(v)
	if v.console {
		win = m.st.Focus().Console
	}
	return win.First(start[cur]+v.head[cur], total, v.visible)
}

// holdLine puts v's cursor on line next, the window from first moved as far
// as the line needs: its heading and words whole, the standing area after
// the last line, as far as the window holds them, the cursor's row always.
func (m Model) holdLine(v logList, next, first int) Model {
	start, total := v.starts()
	if len(start) == 0 {
		return m
	}
	end, vis := total, max(v.visible, 1)
	if next+1 < len(start) {
		end = start[next+1]
	}
	row := start[next] + v.head[next]
	first = min(max(first, end-vis), start[next])
	first = max(first, row-vis+1)
	win := window.TopWindow().At(row, first)
	if v.console {
		m.st, _ = state.Step(m.st, state.ConsoleLine{Cursor: next, Win: win})
	} else {
		m.st, _ = state.Step(m.st, state.LogLine{Cursor: next, Win: win})
	}
	return m
}

// lineAt is v's line drawn on row.
func (v logList) lineAt(row int) int {
	start, _ := v.starts()
	i, _ := slices.BinarySearch(start, row+1)
	return min(max(i-1, 0), max(len(start)-1, 0))
}

// moveLog moves the cursor of the list with the keys delta lines.
func (m Model) moveLog(delta int) Model {
	v := m.list()
	if len(v.lines) == 0 {
		return m
	}
	return m.holdLine(v, min(max(m.cursorOf(v)+delta, 0), len(v.lines)-1), m.firstOf(v))
}

// pageLog pages the window of the list with the keys by rows; the cursor
// lands on the line drawn on the row the page reaches, and a page down that
// reaches the cursor's own line again moves on to the next.
func (m Model) pageLog(op menu.PageOp) Model {
	v := m.list()
	if len(v.lines) == 0 {
		return m
	}
	start, total := v.starts()
	cur := m.cursorOf(v)
	row, first := menu.PageCursor(start[cur]+v.head[cur], m.firstOf(v), total, v.visible, op)
	next := v.lineAt(row)
	if op == menu.PageDown && next == cur && cur+1 < len(start) {
		next = cur + 1
	}
	return m.holdLine(v, next, first)
}

// logCopyText is a Log line as copied: its group's column, then its words;
// an Ask line its Text, untouched.
func logCopyText(l LogLine) string {
	if l.Lane == LaneAsk {
		return l.Text
	}
	return groupCell(l.Group) + " " + l.Text
}

// copyLogLines copies Log lines: all of them (`,y`) say so in the Log, the
// cursor's line (Enter) only in the key bar.
func (m Model) copyLogLines(lines []LogLine, all bool) (tea.Model, tea.Cmd) {
	if len(lines) == 0 {
		return m.notify("Nothing to copy"), nil
	}
	text := make([]string, len(lines))
	for i, l := range lines {
		text[i] = logCopyText(l)
	}
	clip := m.opt.Clipboard
	if clip == nil {
		clip = toClipboard
	}
	if err := clip(strings.Join(text, "\n")); err != nil {
		lost := "the lines were not copied, the clipboard is unavailable"
		if !all {
			lost = "the line was not copied, the clipboard is unavailable"
		}
		return m.sayError(door.GroupSextile, lost).notify("Copy failed: the clipboard is unavailable."), nil
	}
	if !all {
		return m.notify("Copied"), nil
	}
	noun := "lines"
	if len(lines) == 1 {
		noun = "line"
	}
	return m.say(door.GroupSextile, fmt.Sprintf("%d %s copied", len(lines), noun)).notify("Copied"), nil
}
