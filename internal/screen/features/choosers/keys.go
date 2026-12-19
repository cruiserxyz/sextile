package choosers

import (
	"github.com/charmbracelet/bubbles/key"

	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// keys.go is the choosers' key tables and the key-to-action mapping (old
// ui/keys.go, ui/popup_stack.go listAction, ui/body_modal_model.go
// chooserCloseBindings), and the list's `N of M` in the box's bottom edge:
// the list entries and the counter
// are every popup's (keys.ListUp, dialog.Position).

// Action is one thing a chooser does for a key: the key resolves through the
// chooser's table to an Action, so the chooser's state never reads the table.
type Action int

const (
	// Type is any key the table does not name: the filter text, or nothing.
	Type Action = iota
	// Confirm is Enter on a finder's row.
	Confirm
	// Keep closes the aspects or bodies chooser by Enter, the ticks in force.
	Keep
	// Dismiss is Esc: a finder closes, a tick list keeps its ticks.
	Dismiss
	Up
	Down
	PageUp
	PageDown
	PageHome
	PageEnd
	// Toggle ticks or unticks the row under the cursor.
	Toggle
)

// listAction is the action a table entry stands for.
func listAction(id keys.BindingID) Action {
	switch id {
	case keys.BindingClose:
		return Dismiss
	case keys.BindingConfirm:
		return Confirm
	case keys.BindingListUp:
		return Up
	case keys.BindingListDown:
		return Down
	case keys.BindingPageUp:
		return PageUp
	case keys.BindingPageDown:
		return PageDown
	case keys.BindingPageHome:
		return PageHome
	case keys.BindingPageEnd:
		return PageEnd
	case keys.BindingToggle:
		return Toggle
	}
	return Type
}

func toggle() keys.BindingEntry {
	return keys.BindingEntry{ID: keys.BindingToggle, Binding: key.NewBinding(key.WithKeys(" ")), Title: "Tick", BarKey: "space", Bar: true}
}

func moves(c keys.Context) bool   { return c.Popup.Rows > 1 }
func hasRows(c keys.Context) bool { return c.Popup.Rows > 0 }

// closeEither is the closing half of the aspects and bodies tables: Enter and
// Esc are one entry, Close, since both leave the ticks in force.
var closeEither = keys.BindingEntry{ID: keys.BindingClose, Binding: key.NewBinding(key.WithKeys("enter", "esc")), Title: "Close", BarKey: "enter/esc", Bar: true, Pinned: true}

// finderBindings is the table the houses, zodiac and Nodes and Lilith
// choosers share. Ctrl+H is not in it: inside the search line it is a
// backspace.
func finderBindings() []keys.BindingEntry {
	return keys.TitledLocal(append([]keys.BindingEntry{keys.ListUp().ShownWhen(moves), keys.ListDown(), keys.Confirm("Choose").ShownWhen(hasRows), keys.CloseOn("Cancel")}, keys.PageEntries()...))
}

// tickBindings is the aspects and bodies choosers' table.
func tickBindings() []keys.BindingEntry {
	return keys.TitledLocal(append([]keys.BindingEntry{keys.ListUp().ShownWhen(moves), keys.ListDown(), toggle().ShownWhen(hasRows), closeEither}, keys.PageEntries()...))
}

// counter is the `N of M` a chooser's box carries in its bottom edge, in the
// focus colour, as every popup list draws it.
func counter(cfg term.Style) func(cursor, total int) *dialog.Counter {
	return func(cursor, total int) *dialog.Counter {
		return &dialog.Counter{
			Widest: func() string { return dialog.Position{Cursor: max(total, 1), Total: max(total, 1)}.String() },
			Draw: func(box string) string {
				return dialog.WithPositionCounter(box, dialog.Position{Cursor: cursor, Total: total}, cfg, true)
			},
		}
	}
}
