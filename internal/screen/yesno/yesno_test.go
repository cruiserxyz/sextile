package yesno

import (
	"fmt"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
)

func facts(h int) door.Facts { return door.NewFacts(sitting.New(), state.State{}, nil, 100, h) }

func keyOf(s string) tea.KeyMsg {
	switch s {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "left":
		return tea.KeyMsg{Type: tea.KeyLeft}
	case "right":
		return tea.KeyMsg{Type: tea.KeyRight}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

var yesNo = Table("q", keys.OwnerMain, keys.VariantDefault, true, []dialog.Button{{Label: Yes, Key: "y"}, {Label: No, Key: "n"}}, 1, 1)

// press plays keys on a question and returns the answer taken, "" for none,
// and whether the question closed itself.
func press(q Question, f door.Facts, ks ...string) (took string, closed bool) {
	var p door.Popup = q.Ask("t", func(door.Facts) []string { return []string{"a", "b", "c"} }, func(_ door.Facts, l string, _ *door.Act) { took = l })
	for _, k := range ks {
		t := &door.Act{}
		p = p.Update(f, 7, keyOf(k), t)
		for _, op := range t.Ops() {
			if c, ok := op.(door.CloseOp); ok && c.Invocation == 7 {
				closed = true
			}
		}
	}
	return took, closed
}

// The old question's keys: it opens on the answer that loses nothing, Enter
// takes the lit button, a button's key takes it, Esc takes the answer that
// changes nothing, the arrows move the lit button, any other key does nothing.
func TestTheKeys(t *testing.T) {
	f := facts(40)
	for _, c := range []struct {
		keys []string
		want string
	}{
		{[]string{"enter"}, No},
		{[]string{"y"}, Yes},
		{[]string{"n"}, No},
		{[]string{"esc"}, No},
		{[]string{"left", "enter"}, Yes},
		{[]string{"left", "right", "enter"}, No},
		{[]string{"h", "enter"}, Yes},
		{[]string{"x"}, ""},
	} {
		took, closed := press(yesNo, f, c.keys...)
		if took != c.want || closed != (c.want != "") {
			t.Errorf("%v: took %q, closed %v; want %q", c.keys, took, closed, c.want)
		}
	}
}

// A scrolling list longer than the box: Yes waits until its last line has been
// shown, and the cut is said in lines of its own.
func TestYesWaitsForTheEndOfTheList(t *testing.T) {
	h := 20 // listRows 8: a list of 30 is cut
	var list []string
	for i := range 30 {
		list = append(list, fmt.Sprintf("chart %d", i))
	}
	body := append(append([]string{"head"}, list...), "", "tail")
	q := yesNo
	q.Scrolls = true
	var took string
	var p door.Popup = q.Ask("t", func(door.Facts) []string { return body }, func(_ door.Facts, l string, _ *door.Act) { took = l })
	f := facts(h)
	p = p.Update(f, 1, keyOf("y"), &door.Act{})
	if took != "" {
		t.Fatal("Yes was taken before the list's end was shown")
	}
	w := p.(Question).window(body, h)
	if w[1] != "0 earlier" || w[len(w)-3] != "24 more below. Yes waits for the end of the list" {
		t.Fatalf("the cut list is not said: %q", w)
	}
	for range 30 {
		p = p.Update(f, 1, keyOf("down"), &door.Act{})
	}
	p.Update(f, 1, keyOf("y"), &door.Act{})
	if took != Yes {
		t.Fatalf("Yes at the list's end took %q", took)
	}
	if took, _ := press(yesNo, f, "y"); took != Yes {
		t.Fatal("a question without a list made Yes wait")
	}
}
