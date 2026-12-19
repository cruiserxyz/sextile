package screen

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/features/timeline"
	"github.com/cruiserxyz/sextile/internal/screen/state"
)

// inputFacts is what decides who takes an input, read once per input from the
// statechart and the layout: the run's end, the leader waiting, the popup on top and what it declares, the
// line typed (Input's mode and line), Details attached and shown. It is a
// value, never stored.
type inputFacts struct {
	ending  bool
	leader  bool
	top     openPopup
	hasTop  bool
	barred  bool // the popup on top has a key bar of its own
	twins   bool // the popup on top has commands after the leader (popupTwins)
	line    state.Surface
	log     bool // the Log holds the keys
	console bool // the console holds the keys
	details bool
}

// inputFacts reads the facts for the input now.
func (m Model) inputFacts() inputFacts {
	f := inputFacts{
		ending:  m.isQuitting(),
		leader:  m.st.Leader().Pending,
		line:    m.typingLine(),
		details: m.st.Focus().Details.Attached && m.detailsShown(),
		log:     m.logHasKeys(),
		console: m.consoleHasKeys(),
	}
	f.top, f.hasTop = m.topPopup()
	if f.hasTop {
		_, f.barred = m.live(f.top.p).(door.Barred)
		f.twins = len(m.popupTwins(f.top)) > 0
	}
	return f
}

// keyTaker is who takes a key.
type keyTaker int

const (
	takeQuit         keyTaker = iota // ctrl+c, from anywhere
	takeLeader                       // the key after the leader
	takeKeybindings                  // `?` over a listed popup opens Keybindings
	takePopup                        // the popup on top
	takeNothing                      // the leader over the report's line
	takeReportLine                   // the report's search line
	takeLeaderArm                    // the leader arms the comma menu
	takeTimelineLine                 // the Timeline's filter line
	takeDetails                      // attached and shown Details
	takeLog                          // the Log, holding the keys
	takeConsole                      // the console, holding the keys
	takeMain                         // the main screen
)

func (k keyTaker) String() string {
	return [...]string{"quit", "the leader's next key", "Keybindings over a listed popup",
		"the top popup", "nothing (the leader over the report's line)", "the report's line", "the leader arming",
		"the Timeline's line", "Details", "the Log", "the console", "the main screen"}[k]
}

// takeKey is who takes key from the facts: the only place that order is
// written. leader is the leader key's string.
func takeKey(f inputFacts, key tea.KeyMsg, leader string) keyTaker {
	k := key.String()
	switch {
	case k == "ctrl+c":
		return takeQuit
	case f.leader:
		return takeLeader
	case f.hasTop && k == leader && f.twins:
		return takeLeaderArm
	case f.hasTop && k == "?" && f.top.p.Listed():
		return takeKeybindings
	case f.hasTop:
		return takePopup
	case f.line == surfaceReport && k == leader:
		return takeNothing
	case f.line == surfaceReport:
		return takeReportLine
	case k == leader:
		return takeLeaderArm
	case f.log:
		return takeLog
	case f.console:
		return takeConsole
	case f.details && f.line == timeline.Surface:
		return takeTimelineLine
	case f.details:
		return takeDetails
	}
	return takeMain
}

// mouseTaker is who takes a mouse message.
type mouseTaker int

const (
	mouseNothing mouseTaker = iota // not a press, or a button nothing takes
	mousePopup                     // a popup on top takes no mouse
	mouseWheel                     // the wheel scrolls Details where it points
	mouseHeld                      // a click while Details holds the keys does nothing
	mouseFocus                     // a click focuses the panel it lands on
)

func (k mouseTaker) String() string {
	return [...]string{"nothing", "the popup on top (nothing)", "the wheel", "attached Details (nothing)", "focus"}[k]
}

// takeMouse is who takes msg from the facts: the only place the mouse's
// order is written. The leader waiting does not stop a click focusing.
func takeMouse(f inputFacts, msg tea.MouseMsg) mouseTaker {
	switch {
	case msg.Action != tea.MouseActionPress:
		return mouseNothing
	case f.hasTop:
		return mousePopup
	case f.log || f.console:
		return mouseNothing // the Log or the console holds the keys, and a click would move a focus handed over
	case msg.Button == tea.MouseButtonWheelDown || msg.Button == tea.MouseButtonWheelUp:
		return mouseWheel
	case msg.Button != tea.MouseButtonLeft:
		return mouseNothing
	case f.details:
		return mouseHeld
	}
	return mouseFocus
}

// barOwner is whose keys the key bar shows.
type barOwner int

const (
	barMenu         barOwner = iota // the comma menu's line
	barPopup                        // the popup on top's own bar
	barReportLine                   // the report's search line
	barTimelineLine                 // the Timeline's filter line
	barDetails                      // attached and shown Details
	barLog                          // the Log, holding the keys
	barConsole                      // the console, holding the keys
	barMain                         // the main screen
)

func (b barOwner) String() string {
	return [...]string{"the comma menu", "the popup on top", "the report's line", "the Timeline's line",
		"attached Details", "the Log", "the console", "the main screen"}[b]
}

// barOf is whose keys the bar shows, from the facts: the only place the
// bar's order is written.
func barOf(f inputFacts) barOwner {
	switch {
	case f.leader:
		return barMenu
	case f.hasTop && f.barred:
		return barPopup
	case f.details && f.line == timeline.Surface:
		return barTimelineLine
	case f.details && f.line == surfaceReport:
		return barReportLine
	case f.log:
		return barLog
	case f.console:
		return barConsole
	case f.details:
		return barDetails
	}
	return barMain
}
