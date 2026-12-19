// Package door is what a feature of the new screen gets (design paper § 5):
// Facts, what it may read, built once per input; and *Act, what it may do, a
// transaction the screen applies whole after the feature returns. A feature
// never holds the screen's state. The verbs are frozen (decision 0044): a
// feature that needs another is a change of the design paper.
package door

import (
	"context"
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/screen/ask"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/settings"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
	"github.com/cruiserxyz/sextile/internal/ui/pane"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
	"github.com/cruiserxyz/sextile/internal/ui/term"
	"github.com/cruiserxyz/sextile/internal/ui/window"
)

// Facts is what a feature may read. Answers are never changed in place, so
// they are shared; the sitting is read through its methods, which copy.
type Facts struct {
	sit           sitting.Sitting
	st            state.State
	answers       map[state.Surface]any
	width, height int
	settings      settings.Settings
	// views are the tabs' own state (View), by surface.
	views map[state.Surface]any
	// style and focused are what a tab's Draw draws with (WithDrawing).
	style   term.Style
	focused bool
	// panelW and panelH are the inner size of the panel a tab is in (WithPanel).
	panelW, panelH int
	// atlas is the places a city is chosen from, read at the start.
	atlas []location.Indexed
	// session is the session this window holds, nil for none.
	session *store.SessionHandle
}

// NewFacts is the screen's facts for one input. answers is never changed
// after: the screen replaces the map when an answer lands. width and height
// are the terminal's.
func NewFacts(sit sitting.Sitting, st state.State, answers map[state.Surface]any, width, height int) Facts {
	return Facts{sit: sit, st: st, answers: answers, width: width, height: height}
}

// WithSettings is f with the settings in force, which the screen holds and
// replaces when a write landed.
func (f Facts) WithSettings(s settings.Settings) Facts {
	f.settings = s
	return f
}

// WithAtlas is f with the atlas the screen read at the start; it is never
// changed after.
func (f Facts) WithAtlas(atlas []location.Indexed) Facts {
	f.atlas = atlas
	return f
}

// Atlas is the places a city is chosen from.
func (f Facts) Atlas() []location.Indexed { return f.atlas }

// WithSession is f with the session this window holds.
func (f Facts) WithSession(h *store.SessionHandle) Facts {
	f.session = h
	return f
}

// Session is the session this window holds, nil for none: read at each
// input, so a feature holds no copy of it.
func (f Facts) Session() *store.SessionHandle { return f.session }

// WithViews is f with the tabs' own state, which the screen holds and
// replaces when a tab sets its view. views is never changed after.
func (f Facts) WithViews(views map[state.Surface]any) Facts {
	f.views = views
	return f
}

// View is the tab of surface s's own state (its marks, its filter, its open
// days, design paper § 5: "a value of its own type in View, owned by the
// tab"), if it is a T; false before the tab set one.
func View[T any](f Facts, s state.Surface) (T, bool) {
	v, ok := f.views[s].(T)
	return v, ok
}

// WithDrawing is f as a tab's Draw reads it: the screen's style and whether
// the panel the tab is drawn in has the focus.
func (f Facts) WithDrawing(style term.Style, focused bool) Facts {
	f.style, f.focused = style, focused
	return f
}

// WithPanel is f with the inner size of the panel a tab's keys act in.
func (f Facts) WithPanel(width, height int) Facts {
	f.panelW, f.panelH = width, height
	return f
}

// Panel is the inner size of the panel a tab is in; zero when unknown.
func (f Facts) Panel() (width, height int) { return f.panelW, f.panelH }

// Style is the style a tab draws in; nil outside a Draw.
func (f Facts) Style() term.Style { return f.style }

// Focused is whether the panel a tab is drawn in has the focus.
func (f Facts) Focused() bool { return f.focused }

// Interactive is whether surface s takes its keys now: landed, and not held
// by a repeating key (state.Interactive).
func (f Facts) Interactive(s state.Surface) bool { return state.Interactive(f.st, s) }

// Focus is the panel in focus.
func (f Facts) Focus() state.Panel { return f.st.Focus().Panel }

// Settings are the settings in force, as the screen holds them: the file's
// values over the built-in ones, updated after each write that landed.
func (f Facts) Settings() settings.Settings { return f.settings }

// Size is the terminal's size: a popup's list height follows it (step 1).
func (f Facts) Size() (width, height int) { return f.width, f.height }

// Sitting is the consultation.
func (f Facts) Sitting() sitting.Sitting { return f.sit }

// Cursor is a surface's cursor: its row and the item under it.
func (f Facts) Cursor(s state.Surface) (row int, item string) {
	c := f.st.Surfaces()[s].Cursor
	return c.Row, c.Item
}

// Line is the line surface s's cursor is drawn on (decision 0109): the
// statechart's, set by Act.Line.
func (f Facts) Line(s state.Surface) window.Window { return f.st.Surfaces()[s].Cursor.Win }

// Follows is the instant surface s's cursor follows (Act.Follow), while no
// key has placed it since.
func (f Facts) Follows(s state.Surface) (time.Time, bool) {
	c := f.st.Surfaces()[s].Cursor
	if c.Kind != state.Following {
		return time.Time{}, false
	}
	return c.Follows.Time(), c.Follows.IsSet()
}

// Open is whether the popup of invocation inv is still open.
func (f Facts) Open(inv uint64) bool {
	return slices.ContainsFunc(f.st.Popups(), func(p state.Popup) bool { return p.Invocation == inv })
}

// Answer is the answer a surface last accepted, if it is a T.
func Answer[T any](f Facts, s state.Surface) (T, bool) {
	v, ok := f.answers[s].(T)
	return v, ok
}

// Popup is one popup's value: its edit state lives in it, and Update returns
// it changed. inv is its invocation, so what it asks can close or replace it,
// and nothing else. Over, Listed and Box were added at step 1 with the popup
// stack (design paper § 5): drawing was left out of decision 0044's freeze.
type Popup interface {
	Kind() state.PopupKind
	Update(f Facts, inv uint64, k tea.KeyMsg, t *Act) Popup
	// Over is a popup drawn over the one below it; any other stands alone
	// over the screen.
	Over() bool
	// Listed: `?` opens Keybindings over it. A form or a question types `?`.
	Listed() bool
	// Box is the popup drawn for a terminal of width x height, ready to be
	// centred above the key bar.
	Box(f Facts, width, height int) string
}

// Lent is what the screen lends a popup each time it hands it a key or draws
// it, so nothing a popup draws with is ever stale: the screen's style, the
// popups' box chrome, today, why a command cannot run now ("" when it can),
// the key that opens the commands, and the facts.
type Lent struct {
	Style   term.Style
	Chrome  dialog.Chrome
	Now     time.Time
	Blocked func(keys.BindingID) string
	Leader  string
	Facts   Facts
}

// Lender is a popup that draws with what the screen lends: Lend is the popup
// holding it.
type Lender interface {
	Lend(Lent) Popup
}

// Barred is a popup with a key bar of its own while it is on top, and the
// keys Keybindings lists first when it is opened over it. KeyBar is that
// bar's context, made from the main screen's (its style and comma menu).
type Barred interface {
	KeyBar(main keys.Context) keys.Context
}

// Ask is a one-shot piece of work (design paper § 6): Run does it and returns
// how it lands, as a transaction. Only the writers' policy is built: under
// Every, no run is cancelled and every landing is applied, its verbs fenced
// by the identities they name (a popup invocation, the sitting's id).
type Ask struct {
	Key any // comparable: what is asked
	Run func(context.Context) func(*Act)
}

// SurfaceAsk is a tab's question for its surface, derived from the facts:
// asked again whenever Key changes. Run's landing must Land.
type SurfaceAsk struct {
	Key any // comparable
	Run func(context.Context) func(*Act)
}

// Tab is a tab with a surface and keys of its own.
type Tab struct {
	Surface state.Surface
	Panel   state.Panel
	Policy  ask.Policy
	// Anchors is where its cursor lands with each answer (decision 0036);
	// none: the screen's own order.
	Anchors []state.Anchor
	Ask     func(Facts) (SurfaceAsk, bool)
	// Key handles a content key, routed to it only while its surface is
	// interactive; false when the key is not its.
	Key func(Facts, tea.KeyMsg, *Act) bool
	// Draw is the tab's body for a panel of width x height inside its border,
	// plain text: the screen dims it while the surface waits (step 2, design
	// paper § 5).
	Draw func(f Facts, width, height int) string
	// Scrolled, when set, draws the body as Draw does and says which rows of
	// it show, for the panel's scroll indicator.
	Scrolled func(f Facts, width, height int) (string, pane.Viewport)
	// Drawn, when set, is the values Draw drew, for the judge's provenance
	// check; asked only while the screen keeps provenance.
	Drawn func(f Facts, width, height int) []panel.DrawnCell
	// Count, when set, is the list's position for the panel's bottom edge:
	// the cursor's row and the rows; false when there is none.
	Count func(f Facts) (dialog.Position, bool)
	// Scroll, when set, moves the tab's window by delta rows: the scroll and
	// page keys and the wheel, which reach it whether or not it has the keys.
	Scroll func(f Facts, delta int, t *Act)
	// Calls, when set, are the Astrolog calls the answer Draw draws now was
	// made from, for the large Log; none while Draw draws none of it.
	Calls func(f Facts) []string
	// Unread, when set, says a part of the answer Draw draws could not be
	// read: the tab's title is marked, so the rows are not taken for all.
	Unread func(f Facts) bool
}

// Command is a global command: a key, the table entry it is (Keybindings'
// Enter runs a row by it; zero for a command no row lists) and what it does.
type Command struct {
	Key string
	ID  keys.BindingID
	Run func(Facts, *Act)
}

// Input says what letters do in a popup.
type Input int

const (
	// NoInput: letters type nothing, so `q` closes the popup as Esc does
	// (decision 0084).
	NoInput Input = iota
	// FilterInput: letters filter the popup's list; `q` is a letter there
	// (decision 0085).
	FilterInput
	// TextInput: letters type into a text line (a name, a title).
	TextInput
	// DigitInput: digits type into the parts of a date; a letter, `q` with
	// them, does nothing.
	DigitInput
)

// Leave says what Esc leaves behind (UI rule B4).
type Leave int

const (
	// Close: the popup's changes act at once; Esc closes and undoes nothing.
	Close Leave = iota
	// Cancel: its changes wait for Enter; Esc drops them. A question's Esc
	// takes its safe answer.
	Cancel
)

// PopupDecl declares one popup: the screen installs no popup whose kind no
// feature declared.
type PopupDecl struct {
	Kind state.PopupKind
	// Title is the popup's title word, "" for a question titled by its use.
	Title string
	Input Input
	Leave Leave
}

// Feature is one feature's entries.
type Feature struct {
	Name     string
	Tab      *Tab
	Commands []Command
	// Popups are the popups the feature opens.
	Popups []PopupDecl
}

// Op is one verb, in the order it was done.
type Op interface{ op() }

type (
	SittingOp struct{ Action sitting.Action }
	AskOp     struct{ Ask Ask }
	PushOp    struct{ Popup Popup }
	ReplaceOp struct {
		Invocation uint64
		Popup      Popup
	}
	CloseOp  struct{ Invocation uint64 }
	SayOp    struct{ Say Said }
	NoticeOp struct{ Text string }
	// SayOnceOp is SayOp for a line the Log says once a run.
	SayOnceOp struct{ Say Said }
	FocusOp   struct{ Panel state.Panel }
	PointOp   struct {
		Surface state.Surface
		Row     int
		Item    string
	}
	LineOp struct {
		Surface state.Surface
		Win     window.Window
	}
	ChartLineOp struct{ Win window.Window }
	FollowOp    struct {
		Surface state.Surface
		At      time.Time
	}
	LandOp struct {
		Items  []string
		NowRow int
		Value  any
	}
	QuitOp struct{}
	// SwitchOp leaves this session for another, by identity (NewSession for
	// a fresh one), as a quit leaves it: written first, then the other opened.
	SwitchOp struct{ Identity string }
	// GoToOp moves Now to a moment as a step in time does.
	GoToOp    struct{ At time.Time }
	DisplayOp struct{ Display Display }
	// SettingsWrittenOp is a write of the settings file tried just now: the
	// file as read after it, and the keys the write was of.
	SettingsWrittenOp struct {
		Read settings.Settings
		Keys []string
	}
	// ViewOp is a tab's own state set.
	ViewOp struct {
		Surface state.Surface
		Value   any
	}
)

func (SittingOp) op()         {}
func (AskOp) op()             {}
func (PushOp) op()            {}
func (ReplaceOp) op()         {}
func (CloseOp) op()           {}
func (SayOp) op()             {}
func (NoticeOp) op()          {}
func (SayOnceOp) op()         {}
func (FocusOp) op()           {}
func (PointOp) op()           {}
func (LineOp) op()            {}
func (ChartLineOp) op()       {}
func (FollowOp) op()          {}
func (LandOp) op()            {}
func (QuitOp) op()            {}
func (SwitchOp) op()          {}
func (GoToOp) op()            {}
func (ViewOp) op()            {}
func (DisplayOp) op()         {}
func (SettingsWrittenOp) op() {}

// Act is a transaction: the verbs a feature did, applied whole by the screen
// after it returns, and the facts it is read against.
type Act struct {
	ops   []Op
	facts Facts
}

// Landing is the transaction of an ask's landing: its verbs are read against
// f, the facts as it lands.
func Landing(f Facts) *Act { return &Act{facts: f} }

// Facts is what a landing reads as it lands; zero for any other transaction.
func (t *Act) Facts() Facts { return t.facts }

// Sitting changes the consultation by a named action (decision 0041).
func (t *Act) Sitting(a sitting.Action) { t.ops = append(t.ops, SittingOp{a}) }

// Ask starts a one-shot piece of work.
func (t *Act) Ask(a Ask) { t.ops = append(t.ops, AskOp{a}) }

// Push opens a popup on top.
func (t *Act) Push(p Popup) { t.ops = append(t.ops, PushOp{p}) }

// Replace changes the popup of invocation inv, wherever it is in the stack;
// nothing when it is closed.
func (t *Act) Replace(inv uint64, p Popup) { t.ops = append(t.ops, ReplaceOp{inv, p}) }

// Close closes the popup of invocation inv, wherever it is; nothing when it
// is closed already.
func (t *Act) Close(inv uint64) { t.ops = append(t.ops, CloseOp{inv}) }

// View sets the tab of surface s's own state to v, replacing what it was.
func (t *Act) View(s state.Surface, v any) { t.ops = append(t.ops, ViewOp{s, v}) }

// Group is a Log line's group, the screen word in the Log's first column
// (the rewording table's groups, play log_groups.go).
type Group string

// The Log's groups.
const (
	GroupChart    Group = "Chart"
	GroupSession  Group = "Session"
	GroupFolder   Group = "Folder"
	GroupSettings Group = "Settings"
	GroupCity     Group = "City"
	GroupBodies   Group = "Bodies"
	// GroupPositions is the Positions panel's own lines (its copy); Bodies
	// is the set of objects chosen.
	GroupPositions Group = "Positions"
	GroupAspects   Group = "Aspects"
	GroupHouses    Group = "Houses"
	GroupZodiac    Group = "Zodiac"
	GroupDetails   Group = "Details"
	GroupMoon      Group = "Moon"
	GroupTimeline  Group = "Timeline"
	GroupWheel     Group = "Wheel"
	GroupAstrolog  Group = "Astrolog"
	GroupSextile   Group = "Sextile"
)

// Said is one Log line a feature says: its group, its words, and whether it
// says that something failed (an error line, drawn in the error colour and
// never dropped).
type Said struct {
	Group Group
	Line  string
	Error bool
}

// Say says a line: the key bar shows it as its notice, and the Log holds it.
func (t *Act) Say(g Group, line string) { t.ops = append(t.ops, SayOp{Said{g, line, false}}) }

// SayError is Say for a line that says something failed.
func (t *Act) SayError(g Group, line string) { t.ops = append(t.ops, SayOp{Said{g, line, true}}) }

// Notice puts text in the key bar's notice in place of the line said last,
// where the key bar's words differ from the line's.
func (t *Act) Notice(text string) { t.ops = append(t.ops, NoticeOp{text}) }

// SayOnce says a line the Log holds once a run.
func (t *Act) SayOnce(g Group, line string) { t.ops = append(t.ops, SayOnceOp{Said{g, line, false}}) }

// Focus moves focus to a panel.
func (t *Act) Focus(p state.Panel) { t.ops = append(t.ops, FocusOp{p}) }

// Line sets the line surface s's cursor is drawn on, whether or not it is
// interactive.
func (t *Act) Line(s state.Surface, w window.Window) { t.ops = append(t.ops, LineOp{s, w}) }

// ChartLine sets the line the Chart panel's cursor is drawn on.
func (t *Act) ChartLine(w window.Window) { t.ops = append(t.ops, ChartLineOp{w}) }

// Point puts a surface's cursor on a row; nothing unless it is interactive.
func (t *Act) Point(s state.Surface, row int, item string) {
	t.ops = append(t.ops, PointOp{s, row, item})
}

// Follow makes surface s's cursor follow the instant at: it is drawn on the
// row nearest at until a key places it (decision 0109).
func (t *Act) Follow(s state.Surface, at time.Time) {
	t.ops = append(t.ops, FollowOp{s, at})
}

// Land is a surface answer's content: its rows by identity, the first row at
// or after the moment (-1: none) and the value the tab reads back with
// Answer, which must share nothing a caller can change (unexported fields).
// The statechart decides whether it counts, and that decision gates every
// other verb of the same landing.
func (t *Act) Land(items []string, nowRow int, value any) {
	t.ops = append(t.ops, LandOp{slices.Clone(items), nowRow, value})
}

// Display is how the screen draws, the three settings of the popup's "Changed
// here" group and nothing else: the form of the houses (a word of
// settings.HouseForms), the hour form and the date order.
type Display struct {
	HouseForm string
	Hours12   bool
	DayFirst  bool
}

// Display puts the display in force at once, after the settings file took it.
func (t *Act) Display(d Display) { t.ops = append(t.ops, DisplayOp{d}) }

// SettingsWritten says a write of keys was tried just now, and hands over
// what the file holds of them: after a write that returned nil, the values it
// wrote (settings.Written; the file is not read again); after one that
// returned an error, the file as read then, handed over only when it holds the
// choice. The screen holds those keys as that read
// has them, every other setting as it was, and sets the sitting's defaults
// from what it then holds: whatever the write returned, what is in force is
// what the file says.
func (t *Act) SettingsWritten(read settings.Settings, keys ...string) {
	t.ops = append(t.ops, SettingsWrittenOp{Read: read, Keys: slices.Clone(keys)})
}

// Quit quits after the session is written.
func (t *Act) Quit() { t.ops = append(t.ops, QuitOp{}) }

// NewSession is the identity a switch names for a fresh, unnamed session:
// never a session folder's name, which always starts "s_".
const NewSession = "+new"

// Switch leaves this session for the one named identity, or for a fresh one
// (NewSession). Only a popup's key may switch: the screen begins the switch
// once the key's transaction is applied.
func (t *Act) Switch(identity string) { t.ops = append(t.ops, SwitchOp{identity}) }

// GoTo moves Now to at once a popup's key is done, as a step in time does: the
// report's search and the Timeline's filter end and its cursor follows.
func (t *Act) GoTo(at time.Time) { t.ops = append(t.ops, GoToOp{at}) }

// ActOf is the transaction f makes.
func ActOf(f func(*Act)) *Act {
	t := &Act{}
	f(t)
	return t
}

// Ops is the transaction, in order; a copy.
func (t *Act) Ops() []Op { return slices.Clone(t.ops) }
