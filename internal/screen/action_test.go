package screen

import (
	"context"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/screen/ask"
)

// unacted is an engine message without its action: the row's own message.
func unacted(msg tea.Msg) tea.Msg {
	if a, ok := msg.(actedMsg); ok {
		return a.msg
	}
	return msg
}

// landed delivers every answer the engine owes, as settle does, and returns
// the action each landed under.
func (d *driver) landed() []ask.Action {
	d.t.Helper()
	var out []ask.Action
	for d.m.eng.Pending() > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		msg, ok := d.m.eng.Next(ctx)
		cancel()
		if !ok {
			d.t.Fatal("an answer owed never came")
		}
		if a, ok := msg.(actedMsg); ok {
			out = append(out, a.act)
		}
		d.send(msg)
	}
	return out
}

// Two presses of one key are two actions with one title, the binding's, and
// what each press asks lands under it alone.
func TestEachPressIsItsOwnAction(t *testing.T) {
	twoCharts(t)
	d := startRestored(t)
	var acts []ask.Action
	for range 2 {
		d.send(keyMsg("d"))
		a := d.m.eng.Acting()
		acts = append(acts, a)
		got := d.landed()
		if len(got) == 0 {
			t.Fatalf("pressing d asked nothing")
		}
		for _, l := range got {
			if l != a {
				t.Errorf("an answer of the press %+v landed under %+v", a, l)
			}
		}
	}
	if acts[0].ID == acts[1].ID || acts[0].Title != acts[1].Title {
		t.Errorf("two presses were %+v and %+v: want two ids, one title", acts[0], acts[1])
	}
	if acts[0].Title == noKeyTitle || acts[0].Title == "" || acts[0].Title == "d" {
		t.Errorf("d is titled %q: want its binding's title", acts[0].Title)
	}
	t.Logf("d is titled %q", acts[0].Title)
}

// The start's answers land under the start.
func TestTheStartIsAnAction(t *testing.T) {
	twoCharts(t)
	h := open(t)
	m := New(offline(Options{Session: h, Now: func() time.Time { return restoreNow }}))
	if a := m.eng.Acting(); a.ID == 0 || a.Title != startTitle {
		t.Errorf("before any input the action in force is %+v, want the start", a)
	}
}
