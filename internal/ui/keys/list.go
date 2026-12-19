package keys

import "github.com/charmbracelet/bubbles/key"

// list.go is the entries every popup list shares: the screen's popups and the
// choosers take them from here, so a list key changes in one place.

// ListUp and ListDown move a popup list's cursor. A search line types every
// printable key, so a popup list moves with the arrows only; j and k are
// letters there.
func ListUp() BindingEntry {
	return BindingEntry{ID: BindingListUp, Binding: key.NewBinding(key.WithKeys("up")), Title: "Move row up", BarKey: "up"}
}

func ListDown() BindingEntry {
	return BindingEntry{ID: BindingListDown, Binding: key.NewBinding(key.WithKeys("down")), Title: "Move row down", BarKey: "down"}
}

// Confirm is a popup's Enter, under its own word.
func Confirm(title string) BindingEntry {
	return BindingEntry{ID: BindingConfirm, Binding: key.NewBinding(key.WithKeys("enter")), Title: title, BarKey: "enter", Bar: true}
}

// CloseOn is a popup's Esc, under its own word.
func CloseOn(title string) BindingEntry {
	return BindingEntry{ID: BindingClose, Binding: key.NewBinding(key.WithKeys("esc")), Title: title, BarKey: "esc", Bar: true, Pinned: true}
}

// PageEntries are the paging keys of an owner with a cursor over a list: ⇞ ⇟
// Home End. Nothing here types, so g and G are not among them in a popup with
// a filter box, where they are filter text. Their keys stay off the bar (it
// is full).
func PageEntries() []BindingEntry {
	return []BindingEntry{
		{ID: BindingPageUp, Title: "Page list up", Binding: key.NewBinding(key.WithKeys("pgup")), BarKey: "pgup"},
		{ID: BindingPageDown, Title: "Page list down", Binding: key.NewBinding(key.WithKeys("pgdown")), BarKey: "pgdown"},
		{ID: BindingPageHome, Title: "First row", Binding: key.NewBinding(key.WithKeys("home")), BarKey: "home"},
		{ID: BindingPageEnd, Title: "Last row", Binding: key.NewBinding(key.WithKeys("end")), BarKey: "end"},
	}
}
