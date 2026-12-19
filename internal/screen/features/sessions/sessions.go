// Package sessions is the sessions list (`<leader> e`), its name line and
// its delete question. The list is read without taking any session's lock,
// so what it shows is a snapshot: every act on a row is checked again by the
// store when it is done (a session open in another window is refused there,
// truthfully, and the screen says why). Opening a row is a switch: this
// session is written as a quit writes it, then the chosen one opens whole.
package sessions

import (
	"errors"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/screen/yesno"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
	"github.com/cruiserxyz/sextile/internal/ui/menu"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// The popups' kinds on the statechart.
const (
	KindList   state.PopupKind = "sessions"
	KindName   state.PopupKind = "session-name"
	KindDelete state.PopupKind = "session-delete"
)

// The popups' titles.
const (
	TitleList   = "Sessions"
	TitleName   = "Name session"
	TitleDelete = "Delete session"
)

// The rows above the sessions.
const (
	RowNew    = "+ New, unnamed session"
	RowSaveAs = "+ Save this session as…"
)

// Config is what the feature is given by the screen: how a name is cut for a
// Log line, and the store's calls, which a test may replace. The session this
// window holds is read from the facts at each key, never held here.
type Config struct {
	Ident func(string) string
	// List reads the sessions (store.ListSessions); Delete moves one to the
	// trash (store.DeleteSession); Rename names one no window holds
	// (store.RenameSession in the charts folder).
	List   func() ([]store.SessionInfo, error)
	Delete func(identity string) (string, error)
	Rename func(identity, name string) error
}

// Feature is the sessions list. The screen runs it by its id, after its own
// gate (the charts set up, no popup but Keybindings over the screen).
func Feature(c Config) door.Feature {
	return door.Feature{Name: "sessions", Commands: []door.Command{{ID: keys.BindingSessions, Run: c.open}},
		Popups: []door.PopupDecl{
			{Kind: KindList, Title: TitleList, Leave: door.Close},
			{Kind: KindName, Title: TitleName, Input: door.TextInput, Leave: door.Cancel},
			{Kind: KindDelete, Title: TitleDelete, Leave: door.Cancel},
		}}
}

// open reads the sessions and shows the list, the cursor on its first row.
func (c Config) open(f door.Facts, t *door.Act) {
	t.Push(c.read(f.Session(), list{c: c}))
}

// rowKind is what a row of the list is.
type rowKind int

const (
	rowNew rowKind = iota
	rowSaveAs
	rowSession
)

// row is one row of the list.
type row struct {
	kind rowKind
	info store.SessionInfo
}

// list is the open list: its rows as last read, with the session this window
// held then (here), the cursor, and the foot an act it refused leaves.
type list struct {
	c      Config
	here   string
	rows   []row
	cursor int
	foot   string

	style  term.Style
	chrome dialog.Chrome
}

// read is the list read again from the store, the cursor kept on the same
// session where it is still listed. A list that cannot be read keeps the new
// session's row and says why in the foot.
func (c Config) read(h *store.SessionHandle, l list) list {
	was := ""
	if l.cursor < len(l.rows) && l.rows[l.cursor].kind == rowSession {
		was = l.rows[l.cursor].info.Identity
	}
	l.rows, l.here = []row{{kind: rowNew}}, ""
	if h != nil {
		l.here = h.Identity()
	}
	if h != nil && h.Name() == "" {
		l.rows = append(l.rows, row{kind: rowSaveAs})
	}
	infos, err := c.List()
	if err != nil {
		l.foot = "The sessions could not be read: " + firstLine(err.Error())
	}
	for _, in := range infos {
		l.rows = append(l.rows, row{kind: rowSession, info: in})
	}
	l.cursor = min(l.cursor, len(l.rows)-1)
	for i, r := range l.rows {
		if was != "" && r.kind == rowSession && r.info.Identity == was {
			l.cursor = i
		}
	}
	return l
}

// open says whether r is the session this window holds.
func (l list) open(r row) bool {
	return r.kind == rowSession && l.here != "" && r.info.Identity == l.here
}

func (list) Kind() state.PopupKind { return KindList }
func (list) Over() bool            { return false }
func (list) Listed() bool          { return true }

func (l list) Lend(le door.Lent) door.Popup {
	l.style, l.chrome = le.Style, le.Chrome
	return l
}

// The binding ids of the list's own keys: Ctrl+D deletes, Ctrl+R renames.
const (
	bindingDelete = keys.BindingSlotDelete
	bindingRename = keys.BindingRename
)

// under is the row under the cursor.
func (l list) under() row { return l.rows[l.cursor] }

// enterWord is what Enter does on the row under the cursor, "" for nothing.
func (l list) enterWord() string {
	r := l.under()
	switch {
	case r.kind == rowNew:
		return "New session"
	case r.kind == rowSaveAs:
		return "Name"
	case l.open(r):
		return "Close"
	case r.info.Unreadable:
		return ""
	}
	return "Open"
}

// bindings is the list's table: Enter by its row, Delete and Rename on a
// session's row.
func (l list) bindings() []keys.BindingEntry {
	enter, onSession := l.enterWord(), l.under().kind == rowSession && !l.under().info.Unreadable
	return keys.TitledLocal([]keys.BindingEntry{
		{ID: keys.BindingListUp, Binding: key.NewBinding(key.WithKeys("up")), Title: "Move row up", BarKey: "up"},
		{ID: keys.BindingListDown, Binding: key.NewBinding(key.WithKeys("down")), Title: "Move row down", BarKey: "down"},
		keys.BindingEntry{ID: keys.BindingConfirm, Binding: key.NewBinding(key.WithKeys("enter")), Title: enter, BarKey: "enter", Bar: true}.
			ShownWhen(func(keys.Context) bool { return enter != "" }),
		keys.BindingEntry{ID: bindingDelete, Binding: key.NewBinding(key.WithKeys("ctrl+d")), Title: "Delete", BarKey: "ctrl+d", Bar: true}.
			ShownWhen(func(keys.Context) bool { return onSession }),
		keys.BindingEntry{ID: bindingRename, Binding: key.NewBinding(key.WithKeys("ctrl+r")), Title: "Rename", BarKey: "ctrl+r", Bar: true}.
			ShownWhen(func(keys.Context) bool { return onSession }),
		{ID: keys.BindingClose, Binding: key.NewBinding(key.WithKeys("esc")), Title: "Close", BarKey: "esc", Bar: true, Pinned: true},
	})
}

func (l list) KeyBar(main keys.Context) keys.Context {
	return keys.Context{Owner: keys.OwnerSessions, Style: main.Style, Leader: main.Leader, Table: l.bindings(),
		Popup: keys.PopupFacts{Rows: len(l.rows)}}
}

// Update is one key: up and down move, Esc closes, Enter opens the row's
// session (a switch), makes a new one, names this one or closes on the open
// one; Ctrl+D asks before deleting a session, Ctrl+R names it.
func (l list) Update(_ door.Facts, inv uint64, k tea.KeyMsg, t *door.Act) door.Popup {
	moved := l.cursor
	switch keys.MatchBinding(k, l.bindings()) {
	case keys.BindingListUp:
		l.cursor = max(l.cursor-1, 0)
	case keys.BindingListDown:
		l.cursor = min(l.cursor+1, len(l.rows)-1)
	case keys.BindingClose:
		t.Close(inv)
	case keys.BindingConfirm:
		l.foot = ""
		r := l.under()
		switch {
		case r.kind == rowNew:
			t.Switch(door.NewSession)
		case r.kind == rowSaveAs:
			t.Push(newName(l.c, inv, l.here, ""))
		case l.open(r):
			t.Close(inv)
		case !r.info.Unreadable:
			t.Switch(r.info.Identity)
		}
	case bindingDelete:
		l = l.askDelete(inv, t)
	case bindingRename:
		if r := l.under(); r.kind == rowSession && !r.info.Unreadable {
			l.foot = ""
			t.Push(newName(l.c, inv, r.info.Identity, r.info.Name))
		}
	}
	if l.cursor != moved {
		l.foot = ""
	}
	return l
}

// askDelete asks before the session under the cursor goes to the trash. The
// open session and scratch have no delete: the foot says why.
func (l list) askDelete(inv uint64, t *door.Act) list {
	r := l.under()
	switch {
	case r.kind != rowSession || r.info.Unreadable:
		return l
	case l.open(r):
		l.foot = "The open session is not deleted: open another one first."
		return l
	case r.info.Identity == store.ScratchIdentity:
		l.foot = "Scratch is not deleted."
		return l
	}
	l.foot = ""
	name := l.c.title(r.info)
	t.Push(askDelete.Ask(TitleDelete, func(door.Facts) []string {
		return []string{"", "Delete session " + name + "?", "", "It goes to the trash in the sessions folder."}
	}, func(f door.Facts, took string, t *door.Act) {
		if took == yesno.Yes {
			l.c.deleteNow(f, inv, r.info, t)
		}
	}))
	return l
}

// askDelete is the delete question: the keys of the change question (Yes,
// No, Esc is No), No lit.
var askDelete = yesno.Table(KindDelete, keys.OwnerChartTitle, keys.VariantTitleConfirm, true,
	[]dialog.Button{{Label: yesno.Yes, Key: "y"}, {Label: yesno.No, Key: "n"}}, 1, 1)

// deleteNow moves the session to the trash and says where, or why not; the
// list under the question is read again.
func (c Config) deleteNow(f door.Facts, inv uint64, in store.SessionInfo, t *door.Act) {
	name := c.title(in)
	where, err := c.Delete(in.Identity)
	if err != nil {
		t.SayError(door.GroupSession, "session "+c.Ident(name)+" was not deleted, "+notDeleted(err))
		t.Notice("Session " + name + " was not deleted.")
	} else {
		t.Say(door.GroupSession, "session "+c.Ident(name)+" was moved to the trash")
		t.Say(door.GroupSession, where)
		t.Notice("Session " + name + " is in the trash.")
	}
	t.Replace(inv, c.read(f.Session(), list{c: c}))
}

// notDeleted is why a delete was refused, in the Log's words.
func notDeleted(err error) string {
	var held *store.LockHeldError
	if errors.As(err, &held) {
		return "it is open in another window"
	}
	return firstLine(err.Error())
}

// title is what the list calls a session: its name, else what it is.
func (c Config) title(in store.SessionInfo) string {
	switch {
	case in.Name != "":
		return in.Name
	case in.Identity == store.ScratchIdentity:
		return "scratch"
	case in.Unreadable:
		return in.Identity
	}
	return "unnamed session"
}

// rowText is a row's words: the name, then the charts and when it was left.
func (l list) rowText(r row) (name, facts string) {
	switch r.kind {
	case rowNew:
		return RowNew, ""
	case rowSaveAs:
		return RowSaveAs, ""
	}
	name = cleanControls(l.c.title(r.info))
	if l.open(r) {
		name += " (this window)"
	}
	switch {
	case r.info.Unreadable:
		return name, "could not be read"
	case r.info.Left.IsZero():
		return name, charts(r.info.Charts)
	}
	return name, charts(r.info.Charts) + ", left " + r.info.Left.Local().Format(leftLayout)
}

// leftLayout is when a session was left, in the user's time.
const leftLayout = "Jan 2 2006, 15:04"

// charts is a count of charts in words.
func charts(n int) string {
	switch n {
	case 0:
		return "no charts"
	case 1:
		return "1 chart"
	}
	return fmt.Sprintf("%d charts", n)
}

func (l list) Box(_ door.Facts, w, h int) string {
	cfg := l.style
	nameW := 0
	for _, r := range l.rows {
		n, _ := l.rowText(r)
		nameW = max(nameW, ansi.StringWidth(n))
	}
	width := 0
	for _, r := range l.rows {
		n, f := l.rowText(r)
		width = max(width, menu.RowWidth(menu.RowSpec{Left: menu.KeyRow(n, f, nameW, false, false, cfg)}, cfg)+1)
	}
	b := dialog.Box{Title: TitleList, Fit: dialog.Fit{Width: width, Rows: len(l.rows)}, Whole: true, Zone: true, Message: l.foot}
	return dialog.Render(b, cfg, w, h, l.chrome, func(width, height int) string {
		out := make([]string, 0, len(l.rows))
		for i, r := range l.rows {
			n, f := l.rowText(r)
			at := i == l.cursor
			out = append(out, menu.Row(menu.RowSpec{Left: menu.KeyRow(n, f, nameW, at, false, cfg), Cursor: at}, cfg, width))
		}
		if height < len(out) {
			from := min(max(l.cursor-height+1, 0), len(out)-height)
			out = out[from : from+height]
		}
		return strings.Join(out, "\n")
	})
}

// name is the name line: the session it names, the list under it, the
// field and the last refusal.
type name struct {
	c        Config
	listInv  uint64
	identity string
	fields   dialog.Form
	refusal  string

	style  term.Style
	chrome dialog.Chrome
}

// newName is the name line for identity, holding its name now.
func newName(c Config, listInv uint64, identity, now string) name {
	return name{c: c, listInv: listInv, identity: identity, fields: dialog.NewForm(dialog.Field{Label: "Name: ", Value: now})}
}

func (name) Kind() state.PopupKind { return KindName }
func (name) Over() bool            { return false }

// Listed: a line types `?`.
func (name) Listed() bool { return false }

func (n name) Lend(l door.Lent) door.Popup {
	n.style, n.chrome = l.Style, l.Chrome
	return n
}

func (n name) typed() string { return n.fields.Value(0) }

// Typed is what the line holds.
func (n name) Typed() string { return n.typed() }

func (n name) KeyBar(main keys.Context) keys.Context {
	return keys.Context{Owner: keys.OwnerSessionName, Style: main.Style, Leader: main.Leader, Table: nameBindings(strings.TrimSpace(n.typed()) != "")}
}

// nameBindings is the name line's table.
func nameBindings(typed bool) []keys.BindingEntry {
	save := keys.BindingEntry{ID: keys.BindingConfirm, Binding: key.NewBinding(key.WithKeys("enter")), Title: "Name", BarKey: "enter", Bar: true}
	cancel := keys.BindingEntry{ID: keys.BindingClose, Binding: key.NewBinding(key.WithKeys("esc")), Title: "Cancel", BarKey: "esc", Bar: true, Pinned: true}
	return keys.TitledLocal([]keys.BindingEntry{save.ShownWhen(func(keys.Context) bool { return typed }), cancel})
}

// Update is one key while the line is on top. Enter names the session: this
// window's own through its handle, another through the store; a name in use
// or not allowed is refused in the line, never written over.
func (n name) Update(f door.Facts, inv uint64, k tea.KeyMsg, t *door.Act) door.Popup {
	switch keys.MatchBinding(k, nameBindings(true)) {
	case keys.BindingConfirm:
		if strings.TrimSpace(n.typed()) == "" {
			return n
		}
		clean, err := store.CleanName(n.typed())
		if err == nil {
			if h := f.Session(); h != nil && h.Identity() == n.identity {
				err = h.Rename(clean)
			} else {
				err = n.c.Rename(n.identity, clean)
			}
		}
		if err != nil {
			n.refusal = refusal(err)
			return n
		}
		t.Say(door.GroupSession, "session named "+n.c.Ident(clean))
		t.Close(inv)
		t.Replace(n.listInv, n.c.read(f.Session(), list{c: n.c}))
		return n
	case keys.BindingClose:
		t.Close(inv)
		return n
	}
	before := n.typed()
	n.fields, _ = n.fields.UpdateKey(k)
	if n.typed() != before {
		n.refusal = ""
	}
	return n
}

// refusal is the line's words for a name not written.
func refusal(err error) string {
	switch {
	case errors.Is(err, store.ErrNameTaken):
		return "Another session has that name."
	case errors.Is(err, store.ErrNameInvalid):
		return "A name is 1 to 60 characters."
	}
	var held *store.LockHeldError
	if errors.As(err, &held) {
		return "That session is open in another window."
	}
	return "Not named: " + firstLine(err.Error())
}

func (n name) Box(_ door.Facts, w, h int) string {
	return dialog.RenderForm(n.fields, dialog.FormView{Title: TitleName, Refusal: n.refusal}, n.style, w, h, n.chrome)
}

// firstLine is an error's first line.
func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// cleanControls is a name with its control characters made visible as a
// space, so a name never moves the screen.
func cleanControls(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s)
}
