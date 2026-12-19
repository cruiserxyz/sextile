// Package yesno is the question popup (decision 0052), copied from the old
// screen (play c4607bad ui/question.go): its buttons, the lit one and the
// keys that take them. Enter takes the lit button, each button's own key
// takes it, Esc takes the button Esc names (the answer that changes nothing),
// the arrows and h l move the lit button, and every other key does nothing.
// A question whose body holds a list scrolls it, and Yes waits until the
// list's last line has been shown. The answer runs once a button was taken,
// after the question has closed.
package yesno

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// The labels of the buttons.
const (
	Yes    = "Yes"
	Always = "Always"
	No     = "No"
)

// Head and Tail count a scrolling body's fixed lines before and after its
// list.
const (
	Head = 1
	Tail = 2
)

// Question is one question: a table (buttons, which Esc and the opening take,
// whose keys) given its words and its answer by Ask.
type Question struct {
	Buttons []dialog.Button
	Esc     int
	Open    int
	Lit     int

	// kind names it on the statechart; Owner and Variant say whose key table
	// it is.
	kind    state.PopupKind
	Owner   keys.Owner
	Variant keys.Variant
	// over: drawn over the popup below it, which stays in view.
	over bool
	// Scrolls: the lines between Head and Tail of the body scroll with the
	// arrows when they do not fit.
	Scrolls bool
	scroll  int
	reached bool
	// fits: the list is on screen whole, so no key scrolls it (Lend).
	fits bool

	title  string
	body   func(door.Facts) []string
	answer func(f door.Facts, took string, t *door.Act)

	// style and chrome are lent by the screen when it draws (Lend).
	style  term.Style
	chrome dialog.Chrome
}

// Table is a question's table: its kind, whose keys, whether it is drawn over
// the popup below, its buttons, the one Esc takes and the one lit at opening.
func Table(kind state.PopupKind, owner keys.Owner, variant keys.Variant, over bool, buttons []dialog.Button, esc, open int) Question {
	return Question{kind: kind, Owner: owner, Variant: variant, over: over, Buttons: buttons, Esc: esc, Open: open}
}

// Ask is the table opened as a question with these words and this answer.
func (q Question) Ask(title string, body func(door.Facts) []string, answer func(door.Facts, string, *door.Act)) Question {
	q.Lit, q.title, q.body, q.answer = q.Open, title, body, answer
	return q
}

// Lend is q with the screen's style and box chrome, for drawing, and whether
// its list fits, for its keys.
func (q Question) Lend(l door.Lent) door.Popup {
	q.style, q.chrome = l.Style, l.Chrome
	if q.Scrolls {
		_, h := l.Facts.Size()
		cut, _, _ := listBounds(len(q.body(l.Facts))-Head-Tail, h)
		q.fits = !cut
	}
	return q
}

// KeyBar is the bar over the question: its buttons' keys.
func (q Question) KeyBar(main keys.Context) keys.Context {
	return keys.Context{Owner: q.Owner, Variant: q.Variant, Style: main.Style, Leader: main.Leader, Table: q.Keys()}
}

func (q Question) Kind() state.PopupKind { return q.kind }
func (q Question) Over() bool            { return q.over }

// Listed: a question types `?` as nothing; Keybindings does not open over it.
func (q Question) Listed() bool { return false }

// Keys is the question's key table, drawn from its buttons.
func (q Question) Keys() []keys.BindingEntry { return keys.TitledLocal(q.bindings()) }

// Box draws the question and its buttons.
func (q Question) Box(f door.Facts, w, h int) string {
	body := q.body(f)
	if q.Scrolls {
		body = q.window(body, h)
	}
	return dialog.RenderChoice(dialog.Choice{Title: q.title, Body: body, Buttons: q.Buttons, Lit: q.Lit}, q.style, w, h, q.chrome)
}

// listRows is how many lines of a scrolling list fit on a terminal h rows
// high: what the frame, the title, the fixed lines and the buttons leave.
func listRows(h int) int { return max(h-12, 3) }

// listBounds is the one place that says how a scrolling list is cut: whether
// it is cut at all, how many of its lines show at once, and how far it may
// scroll. Drawing and the keys both read it.
func listBounds(n, h int) (cut bool, visible, maxScroll int) {
	rows := listRows(h)
	if n <= rows {
		return false, n, 0
	}
	visible = rows - 2
	return true, visible, n - visible
}

func (q Question) clampScroll(n, h int) int {
	_, _, mx := listBounds(n, h)
	return min(max(q.scroll, 0), mx)
}

// window is the body with its list cut to what fits from the scroll position
// on, each cut said in a line of its own, so no chart is hidden without a sign.
func (q Question) window(body []string, h int) []string {
	if len(body) < Head+Tail {
		return body
	}
	list := body[Head : len(body)-Tail]
	cut, visible, _ := listBounds(len(list), h)
	if !cut {
		return body
	}
	from := q.clampScroll(len(list), h)
	to := min(from+visible, len(list))
	out := slices.Clone(body[:Head])
	out = append(out, fmt.Sprintf("%d earlier", from))
	out = append(out, list[from:to]...)
	if to < len(list) {
		out = append(out, fmt.Sprintf("%d more below. Yes waits for the end of the list", len(list)-to))
	} else {
		out = append(out, "That is the end of the list")
	}
	return append(out, body[len(body)-Tail:]...)
}

// shownAll says whether the last line of a scrolling list has been on screen:
// Yes takes exactly the charts the operator could see.
func (q Question) shownAll(f door.Facts) bool {
	if !q.Scrolls || q.reached {
		return true
	}
	_, h := f.Size()
	n := len(q.body(f)) - Head - Tail
	cut, visible, _ := listBounds(n, h)
	return !cut || q.clampScroll(n, h)+visible >= n
}

// Update takes one key: it moves the lit button or the list, or takes a
// button, closes the question and hands the label to the answer.
func (q Question) Update(f door.Facts, inv uint64, msg tea.KeyMsg, t *door.Act) door.Popup {
	_, h := f.Size()
	if q.Scrolls {
		n := len(q.body(f)) - Head - Tail
		switch keys.MatchBinding(msg, q.bindings()) {
		case keys.BindingScrollUp:
			q.scroll = max(q.clampScroll(n, h)-1, 0)
			return q
		case keys.BindingScrollDown:
			q.scroll = q.clampScroll(n, h) + 1
			q.scroll = q.clampScroll(n, h)
			_, visible, _ := listBounds(n, h)
			q.reached = q.reached || q.scroll+visible >= n
			return q
		}
	}
	lit, took := q.take(msg)
	if took == Yes && !q.shownAll(f) {
		return q // the list goes on: Yes waits until its last line has been shown
	}
	if took == "" {
		q.Lit = lit
		return q
	}
	t.Close(inv)
	q.answer(f, took, t)
	return q
}

// bindings is the question's key table, drawn from its buttons.
func (q Question) bindings() []keys.BindingEntry {
	out := []keys.BindingEntry{
		{ID: keys.BindingChoosePrev, Binding: key.NewBinding(key.WithKeys("left", "h")), Title: "Choose left", BarTitle: "Choose", BarKey: "left/right", Bar: true},
		{ID: keys.BindingChooseNext, Binding: key.NewBinding(key.WithKeys("right", "l")), Title: "Choose right", BarKey: "right"},
		{ID: keys.BindingConfirm, Binding: key.NewBinding(key.WithKeys("enter")), Title: "Take", BarKey: "enter", Bar: true},
	}
	if q.Scrolls && !q.fits {
		out = append(out,
			keys.BindingEntry{ID: keys.BindingScrollUp, Binding: key.NewBinding(key.WithKeys("up", "k")), Title: "Scroll up", BarKey: "up/down", Bar: true},
			keys.BindingEntry{ID: keys.BindingScrollDown, Binding: key.NewBinding(key.WithKeys("down", "j")), Title: "Scroll down"})
	}
	var esc keys.BindingEntry
	for i, b := range q.Buttons {
		ks := []string{b.Key}
		id := map[string]keys.BindingID{Yes: keys.BindingYes, No: keys.BindingNo, Always: keys.BindingToggle}[b.Label]
		if i == q.Esc {
			id = keys.BindingClose
			if b.Key != "esc" {
				ks = append(ks, "esc")
			}
			esc = keys.BindingEntry{ID: id, Binding: key.NewBinding(key.WithKeys(ks...)), Title: b.Label, BarKey: strings.Join(ks, "/"), Bar: true, Pinned: true}
			continue
		}
		out = append(out, keys.BindingEntry{ID: id, Binding: key.NewBinding(key.WithKeys(ks...)), Title: b.Label, BarKey: b.Key, Bar: true})
	}
	return append(out, esc)
}

// take is a key pressed while the question shows: the lit button after it,
// and the label of the button it took, "" when it took none.
func (q Question) take(msg tea.KeyMsg) (int, string) {
	lit := q.Lit
	switch keys.MatchBinding(msg, q.bindings()) {
	case keys.BindingChoosePrev:
		return max(lit-1, 0), ""
	case keys.BindingChooseNext:
		return min(lit+1, len(q.Buttons)-1), ""
	case keys.BindingConfirm:
		return lit, q.Buttons[lit].Label
	case keys.BindingYes:
		return lit, Yes
	case keys.BindingNo:
		return lit, No
	case keys.BindingToggle:
		return lit, Always
	case keys.BindingClose:
		return lit, q.Buttons[q.Esc].Label
	}
	return lit, ""
}
