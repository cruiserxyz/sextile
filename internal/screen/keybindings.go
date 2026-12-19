package screen

import (
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
	"github.com/cruiserxyz/sextile/internal/ui/menu"
	"github.com/cruiserxyz/sextile/internal/ui/pane"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// The Keybindings popup (`?`, Ctrl+P, `, ?`), copied from the old screen
// (play c4607bad keybindings_popup.go and keybindings_popup_model.go) behind
// the door: every key in three groups, searchable. It is the one place keys
// are listed besides the key bar. Enter on a row runs it as its key would; a
// row that cannot run where the popup was opened is drawn struck through and
// does nothing. Its recent-commands group is not built (decision 0049); a row
// whose feature is not built is drawn as the old screen draws it and does
// nothing (decision 0048).

// kindKeybindings is the popup's kind on the statechart.
const kindKeybindings state.PopupKind = "keybindings"

// kbPopup is the popup's value. off and cfg are the screen's, lent each time
// it routes a key to the popup or draws it (Lend), so a row is never stale. chosen is Enter's row, which the screen runs once the popup
// has closed; refused is Enter's row when the gate blocks its command: the
// popup stays, and the screen says why (refused).
type kbPopup struct {
	st      keys.KbState
	off     func(keys.Row) bool
	blocked func(keys.BindingID) string
	cfg     Config
	leader  string
	chosen  *keys.Row
	refused *keys.Row
}

func (kbPopup) Kind() state.PopupKind { return kindKeybindings }

// Over: Keybindings is drawn over any popup it was opened over.
func (kbPopup) Over() bool { return true }

// Listed: `?` closes it (its Close key), it does not open another.
func (kbPopup) Listed() bool { return false }

// Lend is the popup with the screen's style and, for each row, whether it
// can run now.
func (p kbPopup) Lend(l door.Lent) door.Popup {
	p.cfg, _ = l.Style.(Config)
	p.leader = l.Leader
	blocked := l.Blocked
	p.blocked = blocked
	p.off = func(r keys.Row) bool {
		return r.Off || (r.Command && blocked != nil && blocked(r.ID) != "")
	}
	return p
}

// KeyBar is the popup's own table.
func (p kbPopup) KeyBar(main keys.Context) keys.Context {
	return keys.Context{Owner: keys.OwnerKeybindings, Style: main.Style, Leader: main.Leader, Table: keybindingsBindings(),
		Popup: keys.PopupFacts{Rows: len(p.st.Matches), Filtering: p.st.FilterText != ""}}
}

func (p kbPopup) Box(_ door.Facts, w, h int) string {
	return renderKeybindings(p.st, p.offOrNone(), p.cfg, w, h)
}

func (p kbPopup) offOrNone() func(keys.Row) bool {
	if p.off == nil {
		return func(r keys.Row) bool { return r.Off }
	}
	return p.off
}

// keybindingsBindings is the popup's table. It types into its filter, so the
// list moves with the arrows and the paging keys only.
func keybindingsBindings() []keys.BindingEntry {
	return keys.TitledLocal(append([]keys.BindingEntry{
		keys.ListUp().ShownWhen(func(c keys.Context) bool { return c.Popup.Rows > 1 }),
		keys.ListDown(),
		keys.Confirm("Run").ShownWhen(func(c keys.Context) bool { return c.Popup.Rows > 0 }),
		{ID: keys.BindingSearch, Binding: key.NewBinding(), Title: "Filter", BarKey: "type", Bar: true, BarWhen: func(c keys.Context) bool { return !c.Popup.Filtering }},
		{
			ID: keys.BindingClose, Binding: key.NewBinding(key.WithKeys("esc", "?")), Title: "Close", BarKey: "esc/?", Bar: true, Pinned: true,
			TitleFn:  func(c keys.Context) string { return map[bool]string{true: "Clear", false: "Close"}[c.Popup.Filtering] },
			BarKeyFn: func(c keys.Context) string { return map[bool]string{true: "esc", false: "esc/?"}[c.Popup.Filtering] },
		},
	}, keys.PageEntries()...))
}

// leaderOnlyBindings are actions the leader alone reaches whose last key is a
// main-screen key: `<leader> L l` opens the Log console. It claims no key of
// the main table, and the Keybindings popup reads its title here.
func leaderOnlyBindings() []keys.BindingEntry {
	return keys.Titled([]keys.BindingEntry{
		{ID: keys.BindingConsole, Group: keys.GroupGlobal, Binding: key.NewBinding(), Title: "Log console", BarKey: "l", Palette: true, Opens: true},
	})
}

// kbListHeight is how many lines of the list the popup shows: the box's own
// height, less the rule and the filter line while a filter is typed.
func kbListHeight(st keys.KbState, termH int) int {
	return dialog.FilterWindow(min(min(dialog.ListHeight(termH)+2, max(st.Rows, 1)), max(termH-4, 1)), st.FilterText)
}

// Update handles one keystroke while the popup has the keyboard.
func (p kbPopup) Update(f door.Facts, inv uint64, msg tea.KeyMsg, t *door.Act) door.Popup {
	_, termH := f.Size()
	st := p.st
	height := kbListHeight(st, termH)
	// Over the popup the leader key opens the command line only where the
	// popup offers a command, and Keybindings offers none: the key does
	// nothing at all, and is no filter text.
	if msg.String() == p.leader {
		return p
	}
	switch keys.MatchBinding(msg, keybindingsBindings()) {
	case keys.BindingClose:
		switch {
		case msg.String() == "?" && st.FilterText != "":
			// A filter is being typed: the question mark is text.
		case st.FilterText != "":
			st.FilterText = ""
			st.Refilter()
			p.st = st
			return p
		default:
			t.Close(inv)
			return p
		}
	case keys.BindingConfirm:
		if st.Cursor < 0 || st.Cursor >= len(st.Matches) {
			return p
		}
		row := st.Matches[st.Cursor]
		if p.offOrNone()(row) {
			if row.Command && p.blocked != nil && p.blocked(row.ID) != "" {
				p.refused = &row
			}
			return p
		}
		t.Close(inv)
		p.chosen = &row
		return p
	case keys.BindingListUp:
		st.MoveBy(-1, height)
		p.st = st
		return p
	case keys.BindingListDown:
		st.MoveBy(1, height)
		p.st = st
		return p
	case keys.BindingPageUp:
		st.MoveBy(-max(height-1, 1), height)
		p.st = st
		return p
	case keys.BindingPageDown:
		st.MoveBy(max(height-1, 1), height)
		p.st = st
		return p
	case keys.BindingPageHome:
		st.MoveBy(-len(st.Matches), height)
		p.st = st
		return p
	case keys.BindingPageEnd:
		st.MoveBy(len(st.Matches), height)
		p.st = st
		return p
	}
	if st.TypeKey(msg) {
		st.Refilter()
		st.Reveal(kbListHeight(st, termH))
		p.st = st
	}
	return p
}

// pressedKey is the key press Bubble Tea would deliver for the key name a
// binding carries (`ctrl+o`, `shift+tab`, `y`).
func pressedKey(name string) tea.KeyMsg {
	named := map[string]tea.KeyType{
		"tab": tea.KeyTab, "shift+tab": tea.KeyShiftTab, "enter": tea.KeyEnter, "esc": tea.KeyEsc,
		"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
		"shift+up": tea.KeyShiftUp, "shift+down": tea.KeyShiftDown,
		"pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown, "home": tea.KeyHome, "end": tea.KeyEnd,
		"delete": tea.KeyDelete, "backspace": tea.KeyBackspace,
		"ctrl+pgup": tea.KeyCtrlPgUp, "ctrl+pgdown": tea.KeyCtrlPgDown,
	}
	switch {
	case name == " ":
		return tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
	case named[name] != 0:
		return tea.KeyMsg{Type: named[name]}
	case len(name) == 6 && strings.HasPrefix(name, "ctrl+") && name[5] >= 'a' && name[5] <= 'z':
		return tea.KeyMsg{Type: tea.KeyCtrlA + tea.KeyType(name[5]-'a')}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(name)}
}

// ---- drawing, copied whole ------------------------------------------------

// kbOffMark ends a row that cannot run, for a terminal drawn without colour,
// where a line through the words cannot be seen.
const kbOffMark = "  (n/a)"

// kbRowLeft is a row's text: its key right-aligned in the key column, a
// space, its description (ending in `…` for a command that opens a chooser, a
// list or a prompt). The key takes the blue-green colour when colours are on,
// the bright form on the cursor row. A row that cannot run has its description
// struck through, and without colour it ends in (n/a).
func kbRowLeft(r keys.Row, struck, cursor bool, keyW int, cfg Config) string {
	desc := r.Desc
	if r.Opens {
		desc += "…"
	}
	if struck && cfg.UseColor() {
		desc = term.SGRStrike + desc + term.SGRNoStrike
	}
	text := menu.KeyRow(r.Key, desc, keyW, cursor, false, cfg)
	if struck && !cfg.UseColor() {
		text += kbOffMark
	}
	return text
}

// keybindingsWidth is the content width the popup needs: its widest line over
// every row, the rule, the notes and the filter line. It is read once, when
// the popup opens, and kept in the state, so the box is the size it opened at
// while the operator types.
func keybindingsWidth(st keys.KbState, off func(keys.Row) bool, cfg Config) int {
	width := max(ansi.StringWidth(keys.FilterPrompt)+dialog.SearchRoom+2, 1)
	for _, n := range st.Notes {
		width = max(width, ansi.StringWidth(n)+2)
	}
	for _, r := range st.All {
		width = max(width, menu.RowWidth(menu.RowSpec{Left: kbRowLeft(r, off(r), false, st.KeyW, cfg)}, cfg)+1)
	}
	return width
}

// kbCounter is the border text: the cursor's row of the rows that pass.
func kbCounter(st keys.KbState, cfg Config) *dialog.Counter {
	return &dialog.Counter{
		Widest: func() string { return dialog.Position{Cursor: len(st.All), Total: len(st.All)}.String() },
		Draw: func(box string) string {
			return dialog.WithPositionCounter(box, dialog.Position{Cursor: st.Cursor, Total: len(st.Matches)}, cfg, true)
		},
	}
}

// renderKeybindings draws the popup. off is read at draw time so a row is
// never stale.
func renderKeybindings(st keys.KbState, off func(keys.Row) bool, cfg Config, termW, termH int) string {
	lines := st.Lines()
	box := dialog.Render(dialog.Box{
		Title:    st.Title,
		Tight:    true,
		Filter:   &dialog.Filter{Prompt: keys.FilterPrompt, Text: st.FilterText},
		Fit:      dialog.Fit{Width: max(st.Width, 1), Rows: max(st.Rows, 1)},
		Position: kbCounter(st, cfg),
		Scroll: func(height int) (pane.Viewport, int) {
			return pane.Viewport{Total: len(lines), Visible: height, Offset: min(st.Top, max(len(lines)-height, 0))}, 0
		},
	}, cfg, termW, termH, popupChrome(cfg), func(width, height int) string {
		return kbBody(st, lines, off, cfg, width, height)
	})
	return box
}

// kbHeader is a group's header line: its words in the column where the
// descriptions start, bold, in the green of the frame.
func kbHeader(text string, keyW int, cfg Config, width int) string {
	return menu.KeyHeading(text, keyW, cfg, width)
}

// kbBody is the list area: the window of lines (the box draws the filter
// line under it).
func kbBody(st keys.KbState, lines []keys.Line, off func(keys.Row) bool, cfg Config, width, height int) string {
	window := height
	top := min(st.Top, max(len(lines)-window, 0))
	// The window never starts or ends on an empty line: a group's gap that
	// falls on its edge is skipped, and the line after it takes its place.
	var shown []keys.Line
	end := min(top+window, len(lines))
	switch {
	case top > 0 && top < len(lines) && lines[top].Kind == keys.LineBlank && end == len(lines):
		// The list ends inside the window, so skipping the gap would leave an empty
		// row at the foot: the gap is left out and the line before it fills the first
		// row.
		shown = append(slices.Clone(lines[top-1:top]), lines[top+1:end]...)
	case top < len(lines) && lines[top].Kind == keys.LineBlank:
		top++
		end = min(top+window, len(lines))
		shown = slices.Clone(lines[top:end])
	default:
		shown = slices.Clone(lines[top:end])
	}
	if end < len(lines) && len(shown) > 0 && shown[len(shown)-1].Kind == keys.LineBlank {
		shown[len(shown)-1] = lines[end]
	}
	out := make([]string, 0, height)
	for _, l := range shown {
		switch l.Kind {
		case keys.LineHeader:
			out = append(out, kbHeader(l.Text, st.KeyW, cfg, width))
		case keys.LineRow:
			r := st.Matches[l.Row]
			f := off(r)
			out = append(out, menu.Row(menu.RowSpec{Left: kbRowLeft(r, f, l.Row == st.Cursor, st.KeyW, cfg), Cursor: l.Row == st.Cursor}, cfg, width))
		case keys.LineBlank:
			out = append(out, menu.Note("", width, cfg))
		default:
			out = append(out, menu.Note(" "+l.Text, width, cfg))
		}
	}
	if st.FilterText != "" {
		for len(out) < window {
			out = append(out, menu.Note("", width, cfg))
		}
	}
	return menu.Block(out, width, height)
}

// popupChrome is what the popups' box borrows from the panels: the top edge
// that carries the popup's title and the faint rendering.
func popupChrome(cfg Config) dialog.Chrome {
	return dialog.Chrome{
		TopEdge: func(width int, title string, frame lipgloss.Color, leftCorner, rightCorner, dash string) string {
			return renderTopBorderEdge(width, tabStrip{tabs: []Tab{{Title: title}}}, frame, cfg.FocusColour(), true, true, cfg, leftCorner, rightCorner, dash)
		},
		Dim: func(text string) string { return panel.RenderDim(text, true) },
	}
}
