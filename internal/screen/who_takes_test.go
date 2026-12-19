package screen

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// takerLook is what the screen shows of who has the keys: the popup on top,
// the open line as drawn, the focused panel, Details on screen or not, and
// the key bar's first words.
type takerLook struct {
	popup, line, focus, details, bar string
}

func lookOfTaker(m Model) takerLook {
	l := takerLook{popup: "none", line: "none", focus: string(m.focused()), details: "off", bar: "-"}
	if top, ok := m.topPopup(); ok {
		l.popup = string(top.p.Kind())
	}
	view := ansi.Strip(m.View())
	for _, row := range strings.Split(view, "\n") {
		if j := strings.Index(row, "█"); j >= 0 {
			if i := strings.LastIndex(row[:j], "/"); i >= 0 {
				l.line = row[i : j+len("█")]
				break
			}
		}
	}
	if m.layout() != nil && m.detailsShown() {
		l.details = "on"
	}
	rows := strings.Split(view, "\n")
	bar := strings.TrimSpace(rows[len(rows)-1])
	if bar == "" {
		bar = "no bar"
	}
	l.bar = strings.TrimRight(bar[:min(len(bar), 24)], " ")
	return l
}

func (a takerLook) effect(b takerLook) string {
	var out []string
	if a.popup != b.popup {
		out = append(out, "popup "+a.popup+" -> "+b.popup)
	}
	if a.line != b.line {
		out = append(out, "line "+a.line+" -> "+b.line)
	}
	if a.focus != b.focus {
		out = append(out, "focus "+a.focus+" -> "+b.focus)
	}
	if a.details != b.details {
		out = append(out, "details "+a.details+" -> "+b.details)
	}
	if len(out) == 0 && a.bar != b.bar {
		out = append(out, "bar only")
	}
	if len(out) == 0 {
		return "nothing"
	}
	return strings.Join(out, "; ")
}

type takerWorld struct {
	model func() Model
	send  func(tea.Msg)
}

// baseWorld is the started screen the Timeline's line is opened on (Thread 5's
// typingLines), Details on its Timeline, not attached.
func baseWorld(t *testing.T) takerWorld {
	probeStub(t, nil)
	d := clockScreen(t, berlinAt(t, 2026, time.October, 25, 9, 0), Options{NoLane: true, Reports: fromText(fakeReport)})
	return takerWorld{model: func() Model { return d.m }, send: func(msg tea.Msg) { d.send(msg).settle() }}
}

func modelWorld(t *testing.T, m Model) takerWorld {
	return takerWorld{model: func() Model { return m }, send: func(msg tea.Msg) { m = deliver(t, m, msg) }}
}

// takerConditions are the overlapping conditions, each reached by the keys a
// user would press.
var takerConditions = []struct {
	name string
	open func(t *testing.T) takerWorld
}{
	{"the leader armed", func(t *testing.T) takerWorld {
		w := baseWorld(t)
		w.send(keyMsg(","))
		return w
	}},
	{"Keybindings open, the leader pressed over it", func(t *testing.T) takerWorld {
		w := baseWorld(t)
		w.send(runes("?"))
		w.send(keyMsg(","))
		return w
	}},
	{"the Timeline's line open, the leader armed", func(t *testing.T) takerWorld {
		w := takerWorld(typingLines[0].open(t))
		w.send(keyMsg(","))
		return w
	}},
	{"the report's search open, the leader pressed", func(t *testing.T) takerWorld {
		w := takerWorld(typingLines[1].open(t))
		w.send(keyMsg(","))
		return w
	}},
	{"the Timeline's line open, a popup opened from the comma menu", func(t *testing.T) takerWorld {
		w := takerWorld(typingLines[0].open(t))
		w.send(keyMsg(","))
		w.send(runes("a"))
		return w
	}},
	{"Details attached", func(t *testing.T) takerWorld {
		w := baseWorld(t)
		w.send(keyMsg("enter"))
		return w
	}},
	{"Details hidden, a narrow screen", func(t *testing.T) takerWorld {
		w := baseWorld(t)
		w.send(tea.WindowSizeMsg{Width: 80, Height: 24})
		return w
	}},
	{"Details attached, the screen too small", func(t *testing.T) takerWorld {
		w := baseWorld(t)
		w.send(keyMsg("enter"))
		w.send(tea.WindowSizeMsg{Width: 60, Height: 20})
		return w
	}},
	{"a quit during the join", func(t *testing.T) takerWorld {
		w := modelWorld(t, joining(t, &holdRunner{}))
		w.send(keyMsg("q"))
		return w
	}},
}

// takerInputs are a handful of keys, a wheel turn over Details and a click
// on the Aspects panel (where the layout has them).
var takerInputs = []struct {
	name string
	msg  func(Model) (tea.Msg, bool)
}{
	{"a", func(Model) (tea.Msg, bool) { return runes("a"), true }},
	{"esc", func(Model) (tea.Msg, bool) { return keyMsg("esc"), true }},
	{"enter", func(Model) (tea.Msg, bool) { return keyMsg("enter"), true }},
	{"2", func(Model) (tea.Msg, bool) { return runes("2"), true }},
	{"?", func(Model) (tea.Msg, bool) { return runes("?"), true }},
	{",", func(Model) (tea.Msg, bool) { return keyMsg(","), true }},
	{"the wheel", func(m Model) (tea.Msg, bool) {
		lay := m.layout()
		if lay == nil {
			return nil, false
		}
		r, ok := lay.rects[PanelDetails]
		return tea.MouseMsg{X: r.x + 2, Y: r.y + 3, Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress}, ok
	}},
	{"a click", func(m Model) (tea.Msg, bool) {
		lay := m.layout()
		if lay == nil {
			return nil, false
		}
		r, ok := lay.rects[PanelAspects]
		return tea.MouseMsg{X: r.x + 2, Y: r.y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress}, ok
	}},
}

// takerStarts is each condition as it stands: the popup on top, the open line,
// the focus, Details on screen, the bar's first words.
var takerStarts = map[string]takerLook{
	"the leader armed": {popup: "none", line: "none", focus: "chart", details: "on", bar: "o open  s save  l city"},
	"Keybindings open, the leader pressed over it":                 {popup: "keybindings", line: "none", focus: "chart", details: "on", bar: "Run: <enter> | Filter: t"},
	"the Timeline's line open, the leader armed":                   {popup: "none", line: "/mo█", focus: "chart", details: "on", bar: "o open  s save  l city"},
	"the report's search open, the leader pressed":                 {popup: "none", line: "/mo█", focus: "bodies", details: "on", bar: "Apply: <enter> | Back: <"},
	"the Timeline's line open, a popup opened from the comma menu": {popup: "aspects", line: "none", focus: "chart", details: "on", bar: "Tick: <space> | Close: <"},
	"Details attached":                       {popup: "none", line: "none", focus: "chart", details: "on", bar: "Jump: <enter> | Moon pha"},
	"Details hidden, a narrow screen":        {popup: "none", line: "none", focus: "chart", details: "off", bar: "Details: <enter> | Moon"},
	"Details attached, the screen too small": {popup: "none", line: "none", focus: "chart", details: "off", bar: "no bar"},
	"a quit during the join":                 {popup: "none", line: "none", focus: "chart", details: "on", bar: "Details: <enter> | Step"},
}

// takerTable is what took each input under each condition, by its effect on
// screen, and the bar drawn after it ("" where the input has no place on
// screen).
var takerTable = map[[2]string][2]string{
	{"the leader armed", "a"}:                                                     {"popup none -> aspects", "Tick: <space> | Close: <"},
	{"the leader armed", "esc"}:                                                   {"bar only", "Details: <enter> | Moon"},
	{"the leader armed", "enter"}:                                                 {"bar only", "Details: <enter> | Moon"},
	{"the leader armed", "2"}:                                                     {"bar only", "Details: <enter> | Moon"},
	{"the leader armed", "?"}:                                                     {"popup none -> keybindings", "Run: <enter> | Filter: t"},
	{"the leader armed", ","}:                                                     {"bar only", "Details: <enter> | Moon"},
	{"the leader armed", "the wheel"}:                                             {"nothing", "o open  s save  l city"},
	{"the leader armed", "a click"}:                                               {"focus chart -> aspects", "o open  s save  l city"},
	{"Keybindings open, the leader pressed over it", "a"}:                         {"bar only", "Run: <enter> | Clear: <e"},
	{"Keybindings open, the leader pressed over it", "esc"}:                       {"popup keybindings -> none", "Details: <enter> | Moon"},
	{"Keybindings open, the leader pressed over it", "enter"}:                     {"popup keybindings -> none", "Details: <enter> | Moon"},
	{"Keybindings open, the leader pressed over it", "2"}:                         {"bar only", "Clear: <esc>"},
	{"Keybindings open, the leader pressed over it", "?"}:                         {"popup keybindings -> none", "Details: <enter> | Moon"},
	{"Keybindings open, the leader pressed over it", ","}:                         {"nothing", "Run: <enter> | Filter: t"},
	{"Keybindings open, the leader pressed over it", "the wheel"}:                 {"nothing", "Run: <enter> | Filter: t"},
	{"Keybindings open, the leader pressed over it", "a click"}:                   {"nothing", "Run: <enter> | Filter: t"},
	{"the Timeline's line open, the leader armed", "a"}:                           {"popup none -> aspects; line /mo█ -> none", "Tick: <space> | Close: <"},
	{"the Timeline's line open, the leader armed", "esc"}:                         {"bar only", "Apply: <enter> | Back: <"},
	{"the Timeline's line open, the leader armed", "enter"}:                       {"bar only", "Apply: <enter> | Back: <"},
	{"the Timeline's line open, the leader armed", "2"}:                           {"bar only", "Apply: <enter> | Back: <"},
	{"the Timeline's line open, the leader armed", "?"}:                           {"popup none -> keybindings; line /mo█ -> none", "Run: <enter> | Filter: t"},
	{"the Timeline's line open, the leader armed", ","}:                           {"bar only", "Apply: <enter> | Back: <"},
	{"the Timeline's line open, the leader armed", "the wheel"}:                   {"nothing", "o open  s save  l city"},
	{"the Timeline's line open, the leader armed", "a click"}:                     {"nothing", "o open  s save  l city"},
	{"the report's search open, the leader pressed", "a"}:                         {"line /mo█ -> /moa█", "Apply: <enter> | Back: <"},
	{"the report's search open, the leader pressed", "esc"}:                       {"line /mo█ -> none", "Copy: , y | Filter: / |"},
	{"the report's search open, the leader pressed", "enter"}:                     {"line /mo█ -> none", "Copy: , y | Filter: / |"},
	{"the report's search open, the leader pressed", "2"}:                         {"line /mo█ -> /mo2█", "Apply: <enter> | Back: <"},
	{"the report's search open, the leader pressed", "?"}:                         {"line /mo█ -> /mo?█", "Apply: <enter> | Back: <"},
	{"the report's search open, the leader pressed", ","}:                         {"nothing", "Apply: <enter> | Back: <"},
	{"the report's search open, the leader pressed", "the wheel"}:                 {"nothing", "Apply: <enter> | Back: <"},
	{"the report's search open, the leader pressed", "a click"}:                   {"nothing", "Apply: <enter> | Back: <"},
	{"the Timeline's line open, a popup opened from the comma menu", "a"}:         {"nothing", "Tick: <space> | Close: <"},
	{"the Timeline's line open, a popup opened from the comma menu", "esc"}:       {"popup aspects -> none; line none -> /mo█", "Apply: <enter> | Back: <"},
	{"the Timeline's line open, a popup opened from the comma menu", "enter"}:     {"popup aspects -> none; line none -> /mo█", "Apply: <enter> | Back: <"},
	{"the Timeline's line open, a popup opened from the comma menu", "2"}:         {"nothing", "Tick: <space> | Close: <"},
	{"the Timeline's line open, a popup opened from the comma menu", "?"}:         {"popup aspects -> keybindings", "Run: <enter> | Filter: t"},
	{"the Timeline's line open, a popup opened from the comma menu", ","}:         {"nothing", "Tick: <space> | Close: <"},
	{"the Timeline's line open, a popup opened from the comma menu", "the wheel"}: {"nothing", "Tick: <space> | Close: <"},
	{"the Timeline's line open, a popup opened from the comma menu", "a click"}:   {"nothing", "Tick: <space> | Close: <"},
	{"Details attached", "a"}:                                                     {"nothing", "Jump: <enter> | Moon pha"},
	{"Details attached", "esc"}:                                                   {"bar only", "Details: <enter> | Moon"},
	{"Details attached", "enter"}:                                                 {"nothing", "Jump: <enter> | Moon pha"},
	{"Details attached", "2"}:                                                     {"nothing", "Jump: <enter> | Moon pha"},
	{"Details attached", "?"}:                                                     {"popup none -> keybindings", "Run: <enter> | Filter: t"},
	{"Details attached", ","}:                                                     {"bar only", "o open  s save  l city"},
	{"Details attached", "the wheel"}:                                             {"nothing", "Jump: <enter> | Moon pha"},
	{"Details attached", "a click"}:                                               {"nothing", "Jump: <enter> | Moon pha"},
	{"Details hidden, a narrow screen", "a"}:                                      {"nothing", "Details: <enter> | Moon"},
	{"Details hidden, a narrow screen", "esc"}:                                    {"nothing", "Details: <enter> | Moon"},
	{"Details hidden, a narrow screen", "enter"}:                                  {"details off -> on", "Jump: <enter> | Moon pha"},
	{"Details hidden, a narrow screen", "2"}:                                      {"nothing", "Details: <enter> | Moon"},
	{"Details hidden, a narrow screen", "?"}:                                      {"popup none -> keybindings", "Run: <enter> | Filter: t"},
	{"Details hidden, a narrow screen", ","}:                                      {"bar only", "o open  s save  l city"},
	{"Details hidden, a narrow screen", "the wheel"}:                              {"not on screen", ""},
	{"Details hidden, a narrow screen", "a click"}:                                {"focus chart -> aspects", "Details: <enter> | Moon"},
	{"Details attached, the screen too small", "a"}:                               {"nothing", "no bar"},
	{"Details attached, the screen too small", "esc"}:                             {"nothing", "no bar"},
	{"Details attached, the screen too small", "enter"}:                           {"nothing", "no bar"},
	{"Details attached, the screen too small", "2"}:                               {"nothing", "no bar"},
	{"Details attached, the screen too small", "?"}:                               {"nothing", "no bar"},
	{"Details attached, the screen too small", ","}:                               {"nothing", "no bar"},
	{"Details attached, the screen too small", "the wheel"}:                       {"not on screen", ""},
	{"Details attached, the screen too small", "a click"}:                         {"not on screen", ""},
	{"a quit during the join", "a"}:                                               {"nothing", "Details: <enter> | Step"},
	{"a quit during the join", "esc"}:                                             {"nothing", "Details: <enter> | Step"},
	{"a quit during the join", "enter"}:                                           {"bar only", "Jump: <enter> | Copy: ,"},
	{"a quit during the join", "2"}:                                               {"nothing", "Details: <enter> | Step"},
	{"a quit during the join", "?"}:                                               {"popup none -> keybindings", "Run: <enter> | Filter: t"},
	{"a quit during the join", ","}:                                               {"bar only", "o open  s save  l city"},
	{"a quit during the join", "the wheel"}:                                       {"nothing", "Details: <enter> | Step"},
	{"a quit during the join", "a click"}:                                         {"focus chart -> aspects", "Details: <enter> | Step"},
}

// The table of who takes an input where conditions overlap (root it deep,
// Thread 7): each condition reached by keys, then one input, the frame right
// after it. What took the input is read by its effect on screen (a popup
// opened or closed, the line typed into or closed, the focus moved, Details
// shown or hidden; "bar only" when only the bar changed), and the bar drawn
// after it. Today's routing, as it is.
func TestWhoTakesAnInputWhereConditionsOverlap(t *testing.T) {
	for _, c := range takerConditions {
		t.Run(c.name, func(t *testing.T) {
			if got, want := lookOfTaker(c.open(t).model()), takerStarts[c.name]; got != want {
				t.Errorf("the condition stands as %+v, want %+v", got, want)
			}
		})
		for _, in := range takerInputs {
			t.Run(c.name+"/"+in.name, func(t *testing.T) {
				want, ok := takerTable[[2]string{c.name, in.name}]
				if !ok {
					t.Fatal("no row in takerTable")
				}
				w := c.open(t)
				before := lookOfTaker(w.model())
				msg, ok := in.msg(w.model())
				got := [2]string{"not on screen", ""}
				if ok {
					w.send(msg)
					after := lookOfTaker(w.model())
					got = [2]string{before.effect(after), after.bar}
				}
				if got != want {
					t.Errorf("took: %q, bar %q; want %q, bar %q", got[0], got[1], want[0], want[1])
				}
			})
		}
	}
}
