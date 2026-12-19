package screen

import (
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
	"github.com/cruiserxyz/sextile/internal/ui/menu"
	"github.com/cruiserxyz/sextile/internal/ui/term"
	"github.com/cruiserxyz/sextile/internal/ui/window"
)

// The console is the large Log: `l` from the Log with the keys, or `,L` where
// no Log panel is on screen. It draws the whole buffer as it is, every lane
// in the order said, through the Log's list code (log_keys.go logList), over
// the right column (Details and the Log) or, in one column, the main area
// (play console.go). The statechart's Console mode holds the keys and
// remembers whether the Log had them.

// consoleCommandsLine is said once, above the first command.
const consoleCommandsLine = "Run a command in an empty folder."

// askIndent is the cells an Ask line stands in, under its action's title.
const askIndent = "  "

// consoleHasKeys says the console is open: it holds the keys.
func (m Model) consoleHasKeys() bool { return m.st.Mode() == state.Console }

// consoleRect is the console's rectangle: the right column when Details and
// the Log stand beside the panels, else the whole main area.
func (m Model) consoleRect() (panelRect, bool) {
	lay := m.layout()
	if lay == nil {
		return panelRect{}, false
	}
	h := m.height - KeyBarHeight
	if d, ok := lay.rects[PanelDetails]; ok && lay.beside {
		return panelRect{x: d.x, y: 0, w: d.w, h: h}, true
	}
	return panelRect{x: 0, y: 0, w: m.width, h: h}, true
}

// consoleList is the console's list: every line of the buffer, an Ask line
// under its action's title (once per action) and the commands under one
// sentence (once), the standing lines after the last line below a dividing
// line.
func (m Model) consoleList(cfg Config) logList {
	r, _ := m.consoleRect()
	room := r.w - 2 - ansi.StringWidth(menu.RowPrefix(true, false, false, false, cfg))
	v := logList{console: true, lines: m.log.lines, visible: max(r.h-2, 0)}
	var action uint64
	asked, commands := false, false
	for _, l := range v.lines {
		var rows []string
		if l.Lane == LaneAsk {
			if !l.Words && !commands {
				rows, commands = append(rows, logPieces(consoleCommandsLine, room)...), true
			}
			if (!asked || l.Action != action) && l.Of != "" {
				rows = append(rows, logPieces(l.Of, room)...)
			}
			asked, action = true, l.Action
		}
		v.head = append(v.head, len(rows))
		if l.Lane == LaneAsk {
			rows = append(rows, askRows(l, room, cfg)...)
		} else {
			rows = append(rows, renderPanelLine(l, room-logGroupCells-1, cfg)...)
		}
		v.rows = append(v.rows, rows)
	}
	if len(m.log.standing) > 0 {
		v.tail = []string{strings.Repeat("─", max(room, 1))}
		for _, s := range m.log.standing {
			v.tail = append(v.tail, logPieces(s, room)...)
		}
	}
	return v
}

// askRows draws an Ask line in room cells: two cells in, a failed call behind
// "!", its words or command carried on below under themselves, never cut.
func askRows(l LogLine, room int, cfg Config) []string {
	mark := ""
	if l.Failed {
		mark = term.RenderErrorMark("!", cfg) + " "
	}
	w := ansi.StringWidth(mark)
	rows := logPieces(l.Text, room-len(askIndent)-w)
	for i, p := range rows {
		at := strings.Repeat(" ", w)
		if i == 0 {
			at = mark
		}
		rows[i] = askIndent + at + p
	}
	return rows
}

// openConsole opens the console, its cursor on the newest line.
func (m Model) openConsole() Model {
	m.st, _ = state.Step(m.st, state.SetMode{Mode: state.Console})
	if !m.consoleHasKeys() {
		return m
	}
	v := m.consoleList(m.style())
	if len(v.lines) == 0 {
		m.st, _ = state.Step(m.st, state.ConsoleLine{Win: window.TopWindow()})
		return m
	}
	return m.holdLine(v, len(v.lines)-1, 0)
}

// consoleBindings is the console's table while it holds the keys.
func consoleBindings() []keys.BindingEntry {
	some := func(c keys.Context) bool { return c.Console.Lines > 0 }
	return keys.TitledLocal([]keys.BindingEntry{
		{ID: keys.BindingListUp, Binding: key.NewBinding(key.WithKeys("up", "k")), Title: "Move row up", BarKey: "up", When: some},
		{ID: keys.BindingListDown, Binding: key.NewBinding(key.WithKeys("down", "j")), Title: "Move row down", BarKey: "down", When: some},
		{ID: keys.BindingConfirm, Binding: key.NewBinding(key.WithKeys("enter")), Title: "Copy line", BarKey: "enter", Bar: true, When: some},
		{ID: keys.BindingPageUp, Binding: key.NewBinding(key.WithKeys("pgup")), Title: "Page list up", BarKey: "pgup", When: some},
		{ID: keys.BindingPageDown, Binding: key.NewBinding(key.WithKeys("pgdown")), Title: "Page list down", BarKey: "pgdown", When: some},
		{ID: keys.BindingPageHome, Binding: key.NewBinding(key.WithKeys("home", "g")), Title: "First row", BarKey: "home/g", When: some},
		{ID: keys.BindingPageEnd, Binding: key.NewBinding(key.WithKeys("end", "G")), Title: "Last row", BarKey: "end/G", When: some},
		{ID: keys.BindingClose, Binding: key.NewBinding(key.WithKeys("esc", "q")), Title: "Close", BarKey: "esc", Bar: true, Pinned: true},
	})
}

// consoleKey is a key while the console holds the keys: its own keys; `l`
// back to the Log when it was opened from there; a panel's digit leaves for
// that panel; every other key does nothing, for its effect could not be seen.
func (m Model) consoleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if _, ok := panelDigits[keys.MatchBinding(msg, mainBindings(m.keyMap))]; ok {
		m.st, _ = state.Step(m.st, state.SetMode{Mode: state.Normal})
		return m.mainDispatch(msg)
	}
	if msg.String() == "l" && m.st.Back() == state.Log {
		m.st, _ = state.Step(m.st, state.LeaveConsole{})
		return m, nil
	}
	switch id := keys.MatchBinding(msg, keys.Available(m.keyFacts(), consoleBindings())); id {
	case keys.BindingClose:
		m.st, _ = state.Step(m.st, state.LeaveConsole{})
	case keys.BindingListUp:
		return m.moveLog(-1), nil
	case keys.BindingListDown:
		return m.moveLog(+1), nil
	case keys.BindingPageUp, keys.BindingPageDown, keys.BindingPageHome, keys.BindingPageEnd:
		return m.pageLog(pageOpOf[id]), nil
	case keys.BindingConfirm:
		if c := m.cursorOf(m.list()); c < len(m.log.lines) {
			return m.copyLogLines(m.log.lines[c:c+1], false)
		}
	}
	return m, nil
}

// consoleBox is the console drawn in r.
func (m Model) consoleBox(r panelRect, cfg Config) string {
	return m.listBox(m.consoleList(cfg), r, tabStrip{tabs: []Tab{{Title: dialog.TitleLogConsole}}}, cfg)
}
