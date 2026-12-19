package templatetab

import (
	"strconv"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/templates"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

var (
	berlin = location.PlaceInfo{Name: "Berlin", Lat: 52.52, Lon: 13.4, TZ: "Europe/Berlin"}
	venus  = aspect.Object{Number: 4, Name: "Venus"}
	mars   = aspect.Object{Number: 5, Name: "Mars"}
)

// shipped is the tab over the shipped templates and rules, the chart text on
// surface "text".
func shipped(t *testing.T) Config {
	t.Helper()
	ts, set, err := Shipped()
	if err != nil {
		t.Fatal(err)
	}
	return Config{Text: "text", Templates: ts, Rules: set}
}

// facts is the tab as Bodies finds it: Bodies in focus, its cursor on row,
// the chart text Venus then Mars, the tab's last answer.
func facts(t *testing.T, row int, answer any) door.Facts {
	t.Helper()
	at := time.Date(2026, 11, 20, 2, 45, 0, 0, time.UTC)
	slots, err := store.NewSlots(at, berlin)
	if err != nil {
		t.Fatal(err)
	}
	s := sitting.Apply(sitting.New(), sitting.ChartsSetUp{Slots: slots, Lens: question.Hellenistic})
	s = sitting.Apply(s, sitting.MomentLanded{At: at})
	st := landedOn(state.PanelBodies, row)
	text := question.Result{Positions: []aspect.Position{{Object: venus, Longitude: 200}, {Object: mars, Longitude: 100}}}
	answers := map[state.Surface]any{"text": text}
	if answer != nil {
		answers[Surface] = answer
	}
	return door.NewFacts(s, st, answers, 132, 40)
}

// The tab is offered on Venus, titled by the template, and not on Mars.
func TestTheTabIsOfferedOnTheTemplatesBody(t *testing.T) {
	c := shipped(t)
	if title, ok := c.Title(facts(t, 0, nil)); !ok || title != "Details" {
		t.Errorf("on Venus the tab is %q, offered %v", title, ok)
	}
	if _, ok := c.Title(facts(t, 1, nil)); ok {
		t.Error("on Mars a template tab is offered")
	}
}

// Lines asked for Venus and answered once the cursor left Venus draw
// nothing: another body's facts never stand under this one's tab.
func TestLinesOfAnotherBodyDrawNothing(t *testing.T) {
	c := shipped(t)
	_, _, k, ok := c.inputs(facts(t, 0, nil))
	if !ok {
		t.Fatal("fixture: no inputs on Venus")
	}
	lines := Lines{k: k, lines: []templates.Line{{Label: "magnitude", Value: "−4.3"}}}
	if got := c.draw(facts(t, 0, lines), 60, 5); got == "" {
		t.Fatal("Venus's lines on Venus draw nothing")
	}
	other := k
	other.object = mars.Number
	if got := c.draw(facts(t, 0, Lines{k: other, lines: lines.lines}), 60, 5); got != "" {
		t.Errorf("lines of another body drawn under Venus's tab: %q", got)
	}
}

// Only Bodies in focus offers the tab: the same cursor row under another
// panel's focus offers nothing.
func TestOnlyBodiesInFocusOffersTheTab(t *testing.T) {
	c := shipped(t)
	f := facts(t, 0, nil)
	at := time.Date(2026, 11, 20, 2, 45, 0, 0, time.UTC)
	slots, _ := store.NewSlots(at, berlin)
	s := sitting.Apply(sitting.New(), sitting.ChartsSetUp{Slots: slots, Lens: question.Hellenistic})
	st, _ := state.Step(state.New(map[state.Surface][]state.Anchor{"text": nil}, nil), state.FocusTo{Panel: state.PanelChart})
	answer, _ := door.Answer[question.Result](f, "text")
	if _, ok := c.Title(door.NewFacts(s, st, map[state.Surface]any{"text": answer}, 132, 40)); ok {
		t.Error("with the Chart panel in focus the template's tab is offered")
	}
}

// landedOn is the statechart with panel in focus and the text surface landed,
// its cursor on row.
func landedOn(panel state.Panel, row int) state.State {
	st := state.New(map[state.Surface][]state.Anchor{"text": {state.AnchorNow}}, nil)
	items := make([]string, row+1)
	for i := range items {
		items[i] = strconv.Itoa(i)
	}
	for _, e := range []state.Event{state.FocusTo{Panel: panel}, state.Want{Surface: "text", W: 1},
		state.Answer{Surface: "text", W: 1, OK: true, Items: items, NowRow: row}} {
		st, _ = state.Step(st, e)
	}
	return st
}
