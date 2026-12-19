// Package state is the new screen's statechart (sextile-control decisions 0038
// to 0040): parallel regions, each one typed value changed only by Step. What
// the screen draws and accepts is computed from the regions (Interactive,
// Route, Bar), never stored beside them. It knows no keys, no Astrolog and no
// terminal: the screen classifies an input, the engine reports answers, and
// both arrive here as events.
package state

import (
	"time"

	"github.com/cruiserxyz/sextile/internal/ui/window"
)

// Start is the start-up region.
type Start int

const (
	Joining Start = iota
	Ready
	Refused // the start cannot be made; Refusal says why
)

// End is the start region's parallel part for the run's end: running, ending
// once a quit began (the engine drains), ended once the session is written;
// leaving while a switch to another session waits for what is owed and writes
// this one, the screen still up.
type End int

const (
	Running End = iota
	Ending
	Ended
	Leaving
)

// Panel is a place focus can be.
type Panel int

const (
	PanelStatus Panel = iota
	PanelChart
	PanelBodies
	PanelAspects
	PanelLog
	PanelDetails
)

// Focus is the focus region.
type Focus struct {
	Panel   Panel
	Details Details
	// Chart is the Chart panel's window: the line its cursor is drawn on
	// (decision 0109). The list starts at its top.
	Chart window.Window
	// Log is the Log panel's window: the line its cursor is drawn on while
	// the Log has the keys (decision 0109).
	Log window.Window
	// LogCursor is the Log panel's line the cursor is on, counted in the
	// panel's lines; lines are only added, so it stays on its line.
	LogCursor int
	// Console and ConsoleCursor are the console's (the large Log's) window
	// and cursor line, as Log and LogCursor are the panel's.
	Console       window.Window
	ConsoleCursor int
}

// Details is the focus region's Details part: attached or not, the tab chosen
// per focused panel (a panel with none is on its first), and the Chart's tab
// to put back when Details detaches. HasRestore tells the Chart's empty
// choice, the report, from nothing to put back.
type Details struct {
	Attached   bool
	Tab        map[Panel]string
	Restore    string
	HasRestore bool
	// Top is the first text line the active tab shows, for the place TopOf
	// names: another place is read from the top.
	Top   int
	TopOf DetailsPlace
}

// DetailsPlace is what Details' first line belongs to: the active tab and the
// report's subject (the panel, the chart, the object, the pair).
type DetailsPlace struct {
	Tab, Panel, Chart, Pair string
	Object                  int
}

// Mode is the input region's mode.
type Mode int

const (
	Normal  Mode = iota
	Typing       // a filter or search line holds the keys
	Console      // the console holds the keys
	Log          // the Log panel holds the keys, beside the panel ring
)

// Repeat is the input region's other part, in parallel with Mode: which key
// repeats, and the surfaces its hold has changed (decisions 0027, 0031: a hold
// is known from its first repeat, and the surfaces it changed stay dimmed until
// it ends).
type Repeat struct {
	Key      string
	Last     time.Time
	Interval time.Duration // between this hold's repeats
	Held     bool
	Changed  map[Surface]bool
}

// PopupKind names a kind of popup.
type PopupKind string

// Popup is one invocation of a popup: a landing closes only the invocation it
// was asked from.
type Popup struct {
	Kind       PopupKind
	Invocation uint64
}

// Leader is the comma menu's region (the old key bar's leader state, play
// c4607bad leader.go): whether the leader key waits for the next key, and the
// keys typed since it was pressed (`, c` waits for `d`). It holds the keys
// ahead of every popup that lets it open, and it has no timeout. Over is the
// invocation of the popup it was pressed over, 0 for none: it offers that
// popup's own commands only (old leader.go leaderOverPopup), and any change
// of the popups ends it, so it never stands over a place it was not pressed in.
type Leader struct {
	Pending bool
	Seq     []string
	Over    uint64
}

// Notice is the key bar's notice region: a command's answer, drawn in the
// key bar's right-hand slot until its timer ends it, three seconds. Gen counts
// the notices given, so the end of
// one never ends the next.
type Notice struct {
	Text string
	Gen  uint64
}

// Surface names a surface: a region of the surface kind.
type Surface string

// ContentKind is a surface's content state.
type ContentKind int

const (
	Empty ContentKind = iota
	Waiting
	Landed
	Failed
)

// Content is a surface's content region. Want is the want it waits for,
// landed with or failed for. Leading is true while it waits showing an older
// want's frame, dimmed.
type Content struct {
	Kind    ContentKind
	Want    uint64
	Leading bool
	// For is what a Failed want was of (Answer.Of).
	For string
}

// CursorKind is how a surface's cursor was last placed.
type CursorKind int

const (
	Unplaced  CursorKind = iota
	Following            // follows the moment
	Placed               // the user put it on an item
	Pressed              // Enter jumped to an item's moment
)

// Cursor is a surface's cursor memory, in parallel with its content: it
// survives every content state and is read by the anchors when content lands
// (decision 0036).
type Cursor struct {
	Kind       CursorKind
	Item       string         // the object or event under it
	Row        int            // its row when content last landed
	Moment     int64          // Pressed: the moment Enter jumped to
	Follows    Instant        // Following: the instant it follows
	Remembered map[string]int // the row last had, per chart
	// Win is the line the cursor is drawn on (decision 0109), set only by a
	// Line; Col is the first column a comparing list shows, set only by a
	// Columns. Rows that arrive, open or close change neither.
	Win window.Window
	Col int
}

// SurfaceState is one surface region.
type SurfaceState struct {
	Content Content
	// Kept is the content the surface had when it began to wait: a want
	// withdrawn puts it back.
	Kept    Content
	Cursor  Cursor
	Anchors []Anchor // its order, declared once
	Chart   string   // the chart its content was landed for
	// Drawn is what the content drawn is of, its last landed or leading
	// answer's: what a failure keeps when it is of the same.
	Drawn string
	// Floor is the want of the surface's last identity change (another
	// chart, another place): no answer to an older want leads after it.
	Floor uint64
	// Unasked says its question changed and was not asked: its panel leaves
	// the screen once the picture that waits lands. Its content is drawn
	// dimmed until it is asked again.
	Unasked bool
}

// WheelSurface is the surface of the wheel picture: its want is the picture
// the screen asks for while the wheel is open.
const WheelSurface Surface = "wheel"

// WheelKind is the wheel region's state.
type WheelKind int

const (
	WheelClosed  WheelKind = iota // no picture asked, nothing published
	WheelOpening                  // the picture follows the cursor; no address named
	WheelOpen                     // as WheelOpening, at an address the Log named
	WheelStopped                  // the viewer was closed or a publish failed
)

// Wheel is the wheel region. Seq counts the presses that opened it, so an
// answer to an older press cannot change what a newer one asked; Addr is the
// address the picture is served at, set only in WheelOpen.
type Wheel struct {
	Kind WheelKind
	Seq  uint64
	Addr string
}

// State is every region.
type State struct {
	start Start
	// bare is why a Ready screen has no charts, "" when it has them.
	bare string
	// refusal is the words of a Refused start.
	refusal string
	end     End
	// switchTo is the session a switch leaves for: set while Leaving, and kept
	// once the switch ended the run; "" for a quit.
	switchTo string
	popups   []Popup
	invoked  uint64
	leader   Leader
	mode     Mode
	// line is the surface whose line has the keys while Mode is Typing.
	line Surface
	// back is the mode the console gives the keys back to: Log when it was
	// opened from the Log with the keys, else Normal.
	back     Mode
	repeat   Repeat
	notice   Notice
	focus    Focus
	surfaces map[Surface]SurfaceState
	wheel    Wheel
	// shows says which surface a panel shows its rows from (Bodies: the Text
	// surface). A panel with none draws its rows from the sitting (the Chart
	// panel's charts), which never wait: it takes its content input itself.
	shows map[Panel]Surface
}

// New is the statechart at start: joining, no popup, normal input, focus on
// the Chart panel, the given surfaces empty with their anchor orders.
func New(surfaces map[Surface][]Anchor, shows map[Panel]Surface) State {
	s := State{focus: Focus{Panel: PanelChart, Chart: window.TopWindow(), Log: window.TopWindow(), Console: window.TopWindow()}, surfaces: map[Surface]SurfaceState{}, shows: map[Panel]Surface{}}
	for id, anchors := range surfaces {
		s.surfaces[id] = SurfaceState{Anchors: append([]Anchor(nil), anchors...)}
	}
	for p, id := range shows {
		s.shows[p] = id
	}
	return s
}

// clone gives s maps of its own, so a Step never changes the state it was
// given.
func (s State) clone() State {
	s.popups = append([]Popup(nil), s.popups...)
	s.leader.Seq = append([]string(nil), s.leader.Seq...)
	surfaces := make(map[Surface]SurfaceState, len(s.surfaces))
	for id, sf := range s.surfaces {
		if sf.Cursor.Remembered != nil {
			r := make(map[string]int, len(sf.Cursor.Remembered))
			for k, v := range sf.Cursor.Remembered {
				r[k] = v
			}
			sf.Cursor.Remembered = r
		}
		surfaces[id] = sf
	}
	s.surfaces = surfaces
	shows := make(map[Panel]Surface, len(s.shows))
	for p, id := range s.shows {
		shows[p] = id
	}
	s.shows = shows
	if s.focus.Details.Tab != nil {
		tab := make(map[Panel]string, len(s.focus.Details.Tab))
		for p, t := range s.focus.Details.Tab {
			tab[p] = t
		}
		s.focus.Details.Tab = tab
	}
	if s.repeat.Changed != nil {
		c := make(map[Surface]bool, len(s.repeat.Changed))
		for k, v := range s.repeat.Changed {
			c[k] = v
		}
		s.repeat.Changed = c
	}
	return s
}
