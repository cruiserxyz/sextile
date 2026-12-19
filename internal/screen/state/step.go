package state

import (
	"cmp"
	"fmt"
	"time"

	"github.com/cruiserxyz/sextile/internal/ui/window"
)

// Event is what changes the statechart. One event reaches every region in one
// Step (statechart semantics).
type Event interface{ event() }

// StartDone ends the start-up join: ready, or refused with Refusal's words.
// Bare is why a ready screen has no charts (no city, say), "" when it has
// them. A run that is already ending is not refused.
type StartDone struct {
	OK      bool
	Bare    string
	Refusal string
}

// ChartsCast says the charts are set up: a ready screen that had none (no
// city) has them from here.
type ChartsCast struct{}

// KeyIn is a key as it arrived, before routing: the repeat tracking reads it.
type KeyIn struct {
	Key string
	At  time.Time
}

// Quit begins the run's end: a quit, from a key or from outside.
type Quit struct{}

// EndDone ends the run: the session is written. It ends a switch still
// leaving as a quit: the run ended from outside.
type EndDone struct{}

// Switch begins leaving for another session, by its identity: only from a
// running, started screen.
type Switch struct{ Identity string }

// SwitchWritten ends the run for the switch: what was owed is applied and the
// session's write committed.
type SwitchWritten struct{}

// SwitchCancelled ends the leaving without the switch: something owed never
// came, or the write failed. The screen runs on.
type SwitchCancelled struct{}

// Quiet is the screen's timer: no key since Last. It ends a hold once the
// hold's key has been quiet for a little longer than its repeat interval.
type Quiet struct{ At time.Time }

// SetMode changes the input mode and names the line that has the keys (a
// filter line or the console opens or closes). The Log and the console take
// the keys only with no popup open, and hold no typed line; the console
// remembers whether the Log had them.
type SetMode struct {
	Mode Mode
	Line Surface
}

// FocusTo moves focus to a panel.
type FocusTo struct{ Panel Panel }

// Attach attaches or detaches Details.
type Attach struct {
	On bool
	// Restore is the Chart's tab to put back at the detach, when HasRestore.
	Restore    string
	HasRestore bool
}

// ChartLine sets the line the Chart panel's cursor is drawn on: what a key
// that moved the cursor or paged the list leaves.
type ChartLine struct{ Win window.Window }

// LogLine moves the Log panel's cursor to a line, drawn on the window's line.
type LogLine struct {
	Cursor int
	Win    window.Window
}

// ConsoleLine moves the console's cursor to a line, drawn on the window's line.
type ConsoleLine struct {
	Cursor int
	Win    window.Window
}

// LeaveConsole gives the keys back from the console to where they were: the
// Log when it had them, else the main screen.
type LeaveConsole struct{}

// DetailsTop sets Details' first text line, for a place: the reconciler's,
// once the line is held inside what the geometry can scroll.
type DetailsTop struct {
	Top int
	Of  DetailsPlace
}

// DetailsTab chooses Details' tab for a focused panel.
type DetailsTab struct {
	Panel Panel
	Tab   string
}

// Show says which surface a panel shows its rows from now: Details shows its
// active tab's (step 2). An empty Surface is none: the panel draws from the
// sitting or the screen, and takes its content input itself.
type Show struct {
	Panel   Panel
	Surface Surface
}

// Unasked marks a landed surface whose question changed and is not asked,
// because its panel leaves the screen once the picture that waits lands
// (decision 0122): it is drawn dimmed until a Want asks it again.
type Unasked struct{ Surface Surface }

// Withdraw takes back a surface's want: what it waited for is no longer
// asked (its tab is hidden), and it shows again what it had before.
type Withdraw struct{ Surface Surface }

// Open opens a popup; its invocation is the next one.
type Open struct{ Kind PopupKind }

// Close closes one invocation of a popup, never another.
type Close struct{ Invocation uint64 }

// Replace changes the kind of one invocation of a popup, never another; it
// stays where it is in the stack, under the same invocation.
type Replace struct {
	Invocation uint64
	Kind       PopupKind
}

// LeaderArm presses the leader key: the comma menu waits, nothing typed,
// over popup invocation Over (0 for the screen under every popup).
type LeaderArm struct{ Over uint64 }

// LeaderType is a key typed while the comma menu waits that begins a longer
// sequence: it is kept, and the menu goes on waiting.
type LeaderType struct{ Key string }

// LeaderClear ends the comma menu: a sequence ran, matched nothing, or Esc.
type LeaderClear struct{}

// Want says a surface's inputs changed: it waits for want W. Identity marks a change of what the surface
// is about (another chart, another place: the engine's Identity): an older
// want's answer, queued before it, never leads after it.
type Want struct {
	Surface  Surface
	W        uint64
	Identity bool
}

// Answer is a surface's whole answer for a want, as the engine delivers it:
// the engine has already dropped cancelled and superseded runs and an older
// attempt of the same question. Leading marks an older want's answer to
// another question (decision 0025's leading frame, landed dimmed). Items are
// the content's rows, by identity; NowRow is the first row at or after the
// floating moment (-1 when the surface has none); Chart is the chart the
// content was cast for.
type Answer struct {
	Surface Surface
	W       uint64
	OK      bool
	Leading bool
	Items   []string
	NowRow  int
	Chart   string
	// Of is what the content is of, where it is more than the chart (a
	// comparison: its charts and pair); "" is the chart alone.
	Of     string
	Moment int64
}

// of is what the answer's content is of.
func (a Answer) of() string { return cmp.Or(a.Of, a.Chart) }

// MoveCursor is a content command that places the cursor on a row; Press
// places it and jumps to the row's moment. Both are routed only to an
// interactive surface.
type MoveCursor struct {
	Surface Surface
	Row     int
	Item    string
}

// Follow makes a surface's cursor follow the instant At: a key that moved Now
// asks it (decision 0109). The cursor is drawn on the row nearest that
// instant until a key places it.
type Follow struct {
	Surface Surface
	At      Instant
}

type Press struct {
	Surface Surface
	Row     int
	Item    string
	Moment  int64
}

// Line sets the line a surface's cursor is drawn on. It is not gated by
// Interactive: the wheel, `/` and Enter on a Timeline event set a window
// where the cursor may not move.
type Line struct {
	Surface Surface
	Win     window.Window
}

// Columns sets the first column a surface's comparing list shows; a resize
// sets it whatever the content's state.
type Columns struct {
	Surface Surface
	Col     int
}

// WheelPress is the wheel command: it opens the wheel, opens its viewer
// again, or closes a wheel served at an address.
type WheelPress struct{}

// WheelPublished is a publish's success for press Seq: the address the picture
// is served at, "" for a viewer that has none.
type WheelPublished struct {
	Seq  uint64
	Addr string
}

// WheelStop ends the following for press Seq: its viewer was closed, or its
// publish failed.
type WheelStop struct{ Seq uint64 }

// Notify gives the key bar a notice: a command's answer. It replaces the one
// shown.
type Notify struct{ Text string }

// NoticeOver is the end of a notice's time: it ends notice Gen only.
type NoticeOver struct{ Gen uint64 }

func (Notify) event()          {}
func (NoticeOver) event()      {}
func (StartDone) event()       {}
func (ChartsCast) event()      {}
func (KeyIn) event()           {}
func (Quiet) event()           {}
func (SetMode) event()         {}
func (FocusTo) event()         {}
func (Attach) event()          {}
func (Show) event()            {}
func (Withdraw) event()        {}
func (Unasked) event()         {}
func (Open) event()            {}
func (Close) event()           {}
func (Replace) event()         {}
func (LeaderArm) event()       {}
func (LeaderType) event()      {}
func (LeaderClear) event()     {}
func (Want) event()            {}
func (Answer) event()          {}
func (MoveCursor) event()      {}
func (Press) event()           {}
func (Follow) event()          {}
func (Line) event()            {}
func (Quit) event()            {}
func (DetailsTab) event()      {}
func (DetailsTop) event()      {}
func (ChartLine) event()       {}
func (LogLine) event()         {}
func (ConsoleLine) event()     {}
func (LeaveConsole) event()    {}
func (EndDone) event()         {}
func (Switch) event()          {}
func (SwitchWritten) event()   {}
func (SwitchCancelled) event() {}
func (Columns) event()         {}
func (WheelPress) event()      {}
func (WheelPublished) event()  {}
func (WheelStop) event()       {}

// repeatWindow is the longest a terminal waits before its first repeat; a
// second press of the same key sooner than this is the hold's first repeat.
const repeatWindow = 700 * time.Millisecond

// quietFloor is the least a hold waits after its last repeat before it ends.
const quietFloor = 100 * time.Millisecond

// QuietAfter is when a Quiet event should be sent after a key: the screen
// arms its timer for it.
func QuietAfter(r Repeat) time.Duration {
	return max(quietFloor, 2*r.Interval)
}

// Outcome is what a Step says happened, beside the new state: an answer
// landed, led, failed or was fenced off; the event named a surface or panel
// the statechart does not hold, or is of no known type. OutcomeNone is an
// event with none of these to say.
type Outcome int

const (
	OutcomeNone Outcome = iota
	OutcomeLanded
	OutcomeLeading
	OutcomeFailed
	OutcomeFenced
	OutcomeInvalid
)

// PanicOnInvalid makes Step panic on an Invalid outcome, naming the event.
// Only the tests of the screen and the judge set it, beside the screen's
// CheckRooted; the program never does.
var PanicOnInvalid bool

// Step is the statechart's one transition function: the new state, never a
// change to s, and what happened.
func Step(s State, e Event) (State, Outcome) {
	s, out := step(s, e)
	if PanicOnInvalid && out == OutcomeInvalid {
		panic(fmt.Sprintf("the statechart does not know the event %T %+v", e, e))
	}
	return s, out
}

func step(s State, e Event) (State, Outcome) {
	s = s.clone()
	out := OutcomeNone
	known := func(id Surface) bool {
		_, ok := s.surfaces[id]
		if !ok {
			out = OutcomeInvalid
		}
		return ok
	}
	switch e := e.(type) {
	case StartDone:
		switch {
		case s.start != Joining:
		case e.OK:
			s.start, s.bare = Ready, e.Bare
		case s.end == Running:
			s.start, s.refusal = Refused, e.Refusal
		}
	case ChartsCast:
		if s.start == Ready {
			s.bare = ""
		}
	case KeyIn:
		r := s.repeat
		if r.Key == e.Key && !r.Last.IsZero() && e.At.Sub(r.Last) <= repeatWindow {
			if r.Held {
				r.Interval = e.At.Sub(r.Last)
			} else {
				r.Held, r.Interval = true, e.At.Sub(r.Last)
			}
		} else {
			r = Repeat{Key: e.Key}
		}
		r.Last = e.At
		s.repeat = r
	case Quiet:
		if s.repeat.Held && e.At.Sub(s.repeat.Last) >= QuietAfter(s.repeat) {
			s.repeat = Repeat{}
		}
	case Quit:
		if s.end == Running {
			s.end = Ending
		}
		s = closeWheel(s)
	case WheelPress:
		if !known(WheelSurface) || s.start != Ready || s.end != Running {
			break
		}
		if s.wheel.Kind == WheelOpen {
			s = closeWheel(s)
			break
		}
		// a picture asked under the press before is not this press's
		s = closeWheel(s)
		s.wheel = Wheel{Kind: WheelOpening, Seq: s.wheel.Seq + 1}
	case WheelPublished:
		if following(s) && e.Seq == s.wheel.Seq && e.Addr != "" {
			s.wheel.Kind, s.wheel.Addr = WheelOpen, e.Addr
		}
	case WheelStop:
		if following(s) && e.Seq == s.wheel.Seq {
			s = closeWheel(s)
			s.wheel.Kind = WheelStopped
		}
	case EndDone:
		s.end, s.switchTo = Ended, ""
		s = closeWheel(s)
	case Switch:
		if s.end == Running && s.start == Ready && e.Identity != "" {
			s.end, s.switchTo = Leaving, e.Identity
			// a session left shows no wheel, nor one whose switch is cancelled
			s = closeWheel(s)
		}
	case SwitchWritten:
		if s.end == Leaving {
			s.end = Ended
		}
	case SwitchCancelled:
		if s.end == Leaving {
			s.end, s.switchTo = Running, ""
		}
	case Notify:
		s.notice = Notice{Text: e.Text, Gen: s.notice.Gen + 1}
	case NoticeOver:
		if s.notice.Gen == e.Gen {
			s.notice.Text = ""
		}
	case SetMode:
		switch {
		case e.Mode != Log && e.Mode != Console:
			s.mode, s.line = e.Mode, e.Line
		case len(s.popups) > 0:
		case e.Mode == Console && s.mode != Console:
			s.back = Normal
			if s.mode == Log {
				s.back = Log
			}
			s.mode, s.line = Console, ""
		default:
			s.mode, s.line = e.Mode, ""
		}
		if s.mode != Console {
			s.back = Normal
		}
	case LeaveConsole:
		if s.mode == Console {
			s.mode, s.back = s.back, Normal
		}
	case FocusTo:
		s.focus.Panel = e.Panel
	case Attach:
		d := &s.focus.Details
		d.Attached = e.On
		if e.On {
			d.Restore, d.HasRestore = e.Restore, e.HasRestore
		} else if d.HasRestore {
			if d.Tab == nil {
				d.Tab = map[Panel]string{}
			}
			d.Tab[PanelChart] = d.Restore
			d.Restore, d.HasRestore = "", false
		}
	case DetailsTop:
		s.focus.Details.Top, s.focus.Details.TopOf = e.Top, e.Of
	case ChartLine:
		s.focus.Chart = e.Win
	case LogLine:
		s.focus.Log, s.focus.LogCursor = e.Win, max(e.Cursor, 0)
	case ConsoleLine:
		s.focus.Console, s.focus.ConsoleCursor = e.Win, max(e.Cursor, 0)
	case DetailsTab:
		if s.focus.Details.Tab == nil {
			s.focus.Details.Tab = map[Panel]string{}
		}
		s.focus.Details.Tab[e.Panel] = e.Tab
	case Unasked:
		if sf := s.surfaces[e.Surface]; known(e.Surface) && sf.Content.Kind == Landed {
			sf.Unasked = true
			s.surfaces[e.Surface] = sf
		}
	case Withdraw:
		if sf := s.surfaces[e.Surface]; known(e.Surface) && sf.Content.Kind == Waiting {
			sf.Content = sf.Kept
			s.surfaces[e.Surface] = sf
		}
	case Show:
		if e.Panel < PanelStatus || e.Panel > PanelDetails || e.Surface != "" && !known(e.Surface) {
			out = OutcomeInvalid
			break
		}
		if e.Surface == "" {
			delete(s.shows, e.Panel)
		} else {
			s.shows[e.Panel] = e.Surface
		}
	case Open:
		if s.mode == Log || s.mode == Console {
			s.mode, s.back = Normal, Normal
		}
		s.invoked++
		s.popups = append(s.popups, Popup{Kind: e.Kind, Invocation: s.invoked})
		s.leader = Leader{}
	case Close:
		for i, p := range s.popups {
			if p.Invocation == e.Invocation {
				s.popups = append(s.popups[:i:i], s.popups[i+1:]...)
				s.leader = Leader{}
				break
			}
		}
	case Replace:
		for i, p := range s.popups {
			if p.Invocation == e.Invocation {
				s.popups[i].Kind = e.Kind
				s.leader = Leader{}
				break
			}
		}
	case LeaderArm:
		// the leader is pressed over the top popup, or over no popup
		if e.Over != topInvocation(s) {
			out = OutcomeInvalid
			break
		}
		s.leader = Leader{Pending: true, Over: e.Over}
	case LeaderType:
		if s.leader.Pending {
			s.leader.Seq = append(s.leader.Seq, e.Key)
		}
	case LeaderClear:
		s.leader = Leader{}
	case Want:
		sf := s.surfaces[e.Surface]
		if !known(e.Surface) {
			break
		}
		if e.Surface == WheelSurface && !following(s) {
			// a closed wheel asks for no picture
			break
		}
		if sf.Content.Kind != Waiting {
			sf.Kept = sf.Content
		}
		sf.Content = Content{Kind: Waiting, Want: e.W}
		sf.Unasked = false
		if e.Identity {
			sf.Floor = e.W
		}
		s.surfaces[e.Surface] = sf
		if s.repeat.Held {
			if s.repeat.Changed == nil {
				s.repeat.Changed = map[Surface]bool{}
			}
			s.repeat.Changed[e.Surface] = true
		}
	case Answer:
		sf := s.surfaces[e.Surface]
		if !known(e.Surface) {
			break
		}
		out = OutcomeFenced
		if sf.Content.Kind != Waiting {
			break
		}
		switch {
		case e.Leading:
			if e.W < sf.Content.Want && e.W >= sf.Floor && e.OK {
				sf.Content.Leading = true
				sf.Drawn = e.of()
				out = OutcomeLeading
			}
		case e.W != sf.Content.Want:
			// an older want's answer to the same question: the engine drops
			// these; a surface never lands one
		case !e.OK:
			sf.Content = Content{Kind: Failed, Want: e.W, For: e.of()}
			out = OutcomeFailed
		default:
			sf.Content = Content{Kind: Landed, Want: e.W}
			out = OutcomeLanded
			sf.Cursor = land(sf, e)
			sf.Chart, sf.Drawn = e.Chart, e.of()
		}
		s.surfaces[e.Surface] = sf
	case MoveCursor:
		if !known(e.Surface) || !Interactive(s, e.Surface) {
			break
		}
		sf := s.surfaces[e.Surface]
		sf.Cursor.Kind, sf.Cursor.Row, sf.Cursor.Item = Placed, e.Row, e.Item
		s.surfaces[e.Surface] = sf
	case Follow:
		sf := s.surfaces[e.Surface]
		if !known(e.Surface) {
			break
		}
		sf.Cursor.Kind, sf.Cursor.Follows = Following, e.At
		s.surfaces[e.Surface] = sf
	case Press:
		if !known(e.Surface) || !Interactive(s, e.Surface) {
			break
		}
		sf := s.surfaces[e.Surface]
		sf.Cursor.Kind, sf.Cursor.Row, sf.Cursor.Item, sf.Cursor.Moment = Pressed, e.Row, e.Item, e.Moment
		s.surfaces[e.Surface] = sf
	case Line:
		sf := s.surfaces[e.Surface]
		if !known(e.Surface) {
			break
		}
		sf.Cursor.Win = e.Win
		s.surfaces[e.Surface] = sf
	case Columns:
		sf := s.surfaces[e.Surface]
		if !known(e.Surface) {
			break
		}
		sf.Cursor.Col = e.Col
		s.surfaces[e.Surface] = sf
	default:
		out = OutcomeInvalid
	}
	return s, out
}

// following says the wheel follows the cursor: it is open, at an address or
// not.
func following(s State) bool {
	return s.wheel.Kind == WheelOpening || s.wheel.Kind == WheelOpen
}

// closeWheel closes the wheel: the region keeps its count of presses, and the
// wheel surface holds no want and no picture.
func closeWheel(s State) State {
	s.wheel = Wheel{Seq: s.wheel.Seq}
	if sf, ok := s.surfaces[WheelSurface]; ok {
		sf.Content, sf.Kept, sf.Chart, sf.Drawn = Content{}, Content{}, "", ""
		s.surfaces[WheelSurface] = sf
	}
	return s
}
