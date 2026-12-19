// Package sitting is the consultation now: the session as read, the slots,
// the cursor, the place, the lens and the first chart's answer (decision
// 0041). It holds owned values: nothing in a Sitting is shared with another
// Sitting, an action, or a caller of its accessors, and nothing changes one
// but Apply, by a named action. The screen decides what an input means and
// whether it still counts; the sitting only applies it.
package sitting

import (
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// Sitting is the consultation now. Its fields are read through its methods.
type Sitting struct {
	// id names this consultation: it changes whenever the charts are set up
	// anew, so an answer asked for one never changes another (a writer's
	// landing carries the id it was asked under).
	id uint64

	slots  *store.Slots // owned: Apply and Slots copy it
	cursor int
	// lens holds the registries Astrolog answered at start, shared and never
	// changed in place, as answers are.
	lens question.Lens

	// tab is the comparison tab's memory, held by chart identity.
	tab tabMemory

	// records are the session's frame records, first-wins, and files what
	// each open chart file said about itself when it was last read, by base
	// name (frames.go). Both are replaced, never edited in place.
	records []store.FrameRecord
	files   map[string]fileFrame
	// failed are the restored chart files whose read failed and has not been
	// redone, with why.
	failed map[string]string
	// volatile are the choices for charts with no file, held until quit
	// (choices.go); replaced, never edited in place.
	volatile map[string]volatileFrame
	// drawnKept and aspectsKept are the names of the session's `drawn:` and
	// `aspects:` this Astrolog does not draw or count, kept verbatim for the
	// next write.
	drawnKept, aspectsKept []string
	// defAspects and defBodies are the policies in force while the session
	// has no choice of its own: the settings file's where it sets them, else
	// Astrolog's own. aspectsOwn and bodiesOwn say the session has a choice
	// of its own, which is the only thing its `aspects:` and `drawn:` lines
	// carry (decision 0071).
	defAspects            recipe.AspectPolicy
	defBodies             recipe.ObjectPolicy
	aspectsOwn, bodiesOwn bool
	// bodiesDefaulted says the lens draws the default bodies because the
	// session's own names left none to draw: the session's choice is then its
	// kept names alone, and the default is not written as its own.
	bodiesDefaulted bool
	// view is the chosen view's lens name, "" for the built-in one.
	view string
	// moved is each source ChartReplaced took from an open chart, to the one
	// it gave it, so a choice asked for the chart before still finds it
	// (choices.go slotOf); replaced, never edited in place.
	moved map[store.ChartSource]store.ChartSource
	// target is the moment Now is wanted at, apart from the moment it shows
	// (the floating chart's Time, which only MomentLanded moves); follows says
	// Now follows the clock: no step or jump since the start or the last Now.
	target  time.Time
	follows bool
}

// New is the sitting at start: nothing yet.
func New() Sitting { return Sitting{} }

// Slots is a copy of the charts; nil before they are set up.
func (s Sitting) Slots() *store.Slots { return s.slots.Clone() }

// ID names this consultation; a new one with every ChartsSetUp.
func (s Sitting) ID() uint64 { return s.id }

// Moment is Now's committed moment: the floating chart's time, what the
// Chart panel draws, moved only by MomentLanded; zero before the charts are set
// up.
func (s Sitting) Moment() time.Time {
	if s.slots == nil {
		return time.Time{}
	}
	return s.slots.Floating().Time
}

// Target is the moment Now is wanted at: every question about Now is asked
// for it. Zero before the charts are set up.
func (s Sitting) Target() time.Time { return s.target }

// FollowsClock says Now follows the clock: true from the start until a step
// or a jump, and again after Now.
func (s Sitting) FollowsClock() bool { return s.follows }

// HasCharts says the charts are set up.
func (s Sitting) HasCharts() bool { return s.slots != nil }

// Cursor is the Chart panel's cursor.
func (s Sitting) Cursor() int { return s.cursor }

// Place is Now's place: the floating slot's, its one owner; zero before the
// charts are set up.
func (s Sitting) Place() location.PlaceInfo {
	if s.slots == nil {
		return location.PlaceInfo{}
	}
	return s.slots.Floating().Location
}

// Lens is the lens the charts are cast under.
func (s Sitting) Lens() question.Lens { return s.lens }

// ToWrite is the session a write gives the disk: the session as the handle
// holds it now (current), with this sitting's charts on it. Every anchored
// chart in list order with its selection and marks, then Now's selection and
// marks, the frame records, the drawn set, the aspects and the view, as the
// old screen's snapshot (ui/session.go sessionSnapshot); every other field of
// current is kept as it is, those this step does not use included.
// Writing current, not the session as first read, keeps a write made
// through the same handle since. Before the charts are set up nothing of
// current changes. Whether a session is kept at all is the screen's handle's
// fact: without one nothing asks.
func (s Sitting) ToWrite(current store.Session) store.Session {
	if s.slots == nil {
		return current
	}
	out := current
	all := s.slots.All()
	floating := len(all) - 1
	out.Frames = slices.Clone(s.records)
	out.Drawn = s.drawnNames()
	out.Aspects = s.aspectNames()
	out.View = s.view
	out.FloatingSelected = s.slots.SlotSelected(floating)
	out.FloatingBodies = markNames(s.slots, floating)
	out.Slots = nil
	for i := 0; i < s.slots.AnchoredCount(); i++ {
		slot := all[i]
		if slot.Chart.Name == "" {
			continue // a nameless chart record never reaches the file
		}
		rec := slot.Chart
		rec.When, rec.Place = slot.Time, slot.Location
		out.Slots = append(out.Slots, store.SessionSlot{
			Chart:    rec,
			Usable:   true,
			Selected: s.slots.SlotSelected(i),
			Bodies:   markNames(s.slots, i),
		})
	}
	return out
}

// markNames is chart i's marks for the session file: the registry names of the
// marked objects in object number order, then the names this Astrolog does not
// list, kept verbatim. A registry name with a comma is not written: the reader
// could not read it back as one name.
func markNames(slots *store.Slots, i int) []string {
	var names []string
	for _, o := range slots.SelectedObjects(i) {
		if !strings.Contains(o.Name, ",") {
			names = append(names, o.Name)
		}
	}
	return append(names, slots.KeptMarks(i)...)
}

// Action is one thing done to the consultation, carrying every input it
// needs, resolved: Apply reads no clock, no answer and no screen. The set is
// closed; adding one is a change of the sitting-actions page.
type Action interface{ action() }

// ChartsSetUp sets up the charts at start: Now at its place, under the lens,
// the cursor on chart Cursor (a restored session leaves it on Now), with the
// session's frame records, the names of its `drawn:` and `aspects:` the lens
// could not take (kept for the next write) and its view. Defaults are the
// aspects and bodies in force while the session has no choice of its own (the
// settings file's, else Astrolog's: the zero aspect policy and the lens's
// bodies when Defaults.Bodies is the zero policy); AspectsOwn and BodiesOwn
// say the session's `aspects:` and `drawn:` line was read, so Lens holds its
// choice and not the default. Apply takes a copy of Slots, Frames, Defaults
// and the names; the caller's stay its own.
type ChartsSetUp struct {
	Slots                  *store.Slots
	Lens                   question.Lens
	Cursor                 int
	Frames                 []store.FrameRecord
	DrawnKept, AspectsKept []string
	View                   string
	Defaults               Defaults
	AspectsOwn, BodiesOwn  bool
	// BodiesDefaulted says Lens draws the default bodies in place of the
	// session's own names, none of which could be drawn (DrawnKept holds them).
	BodiesDefaulted bool
}

// Defaults are the aspects and bodies a session with no choice of its own
// has.
type Defaults struct {
	Aspects recipe.AspectPolicy
	Bodies  recipe.ObjectPolicy
}

// StepTime is a step of By units (negative: back) the screen resolved to the
// moment To: Now is wanted at To and no longer follows the clock. The sitting
// computes no calendar; a zero To changes nothing.
type StepTime struct {
	Unit Unit
	By   int
	To   time.Time
}

// Unit is a time step's unit.
type Unit int

const (
	Second Unit = iota
	Minute
	Hour
	Day
	Week
	Month
	Year
)

// JumpTo wants Now at At, no longer following the clock: Enter on an
// interactive row, its instant resolved from the answer the screen accepted.
type JumpTo struct{ At time.Time }

// Now wants Now at At, the screen's clock, following the clock again.
type Now struct{ At time.Time }

// MomentLanded commits Now's moment: the floating chart's Time becomes At,
// the moment of a chart text the screen accepted.
type MomentLanded struct{ At time.Time }

// PlaceChosen moves Now to Place, the city chosen in the settings: the open
// charts keep their own places. A place with no time zone changes nothing.
type PlaceChosen struct{ Place location.PlaceInfo }

// ChartSaved adds the chart a writer saved as an anchored chart, applied only
// to the consultation it was asked under (Sitting): a landing after the charts
// were set up anew changes nothing here.
type ChartSaved struct {
	Chart   store.SessionChart
	Sitting uint64
}

// ChartOpened is a chart read from its file after a pick, applied only to the
// consultation it was asked under. One file is one row (store.SameChartAs): a
// chart already open takes the file's record in place, keeping its position,
// selection and marks; any other is added above Now. The cursor goes to it.
type ChartOpened struct {
	Chart   store.SessionChart
	Sitting uint64
}

// CursorTo moves the Chart panel's cursor to chart Index.
type CursorTo struct{ Index int }

// SelectionToggled selects or deselects chart Index; a seventh selection is
// refused (store.MaxSelectedSlots).
type SelectionToggled struct{ Index int }

// BodyMarked marks Object on chart Index, or unmarks it when Marked is
// false: the one writer of a chart's marks. It carries the state it sets, so
// applying it twice is applying it once.
type BodyMarked struct {
	Index  int
	Object aspect.Object
	Marked bool
}

// ChartMoved moves anchored chart Index one row (By -1 up, +1 down); the
// cursor follows it. Nothing moves below Now.
type ChartMoved struct{ Index, By int }

// ChartRemoved takes a chart out, applied only to the consultation it was
// asked under: the chart at Index if it still holds Chart, else wherever
// Chart is (store.SameChartAs); nothing if it is gone.
type ChartRemoved struct {
	Index   int
	Chart   store.SessionChart
	Sitting uint64
}

// PairChosen is `[` (Step -1) or `]` (Step +1) choosing the comparison's tab:
// the chart's own aspects or its pair with the base. It never changes the base
// (decision 0064): on another row it chooses between that chart's own tab and
// its pair with ①; on ①'s own row it walks ①'s own tab and each pair with ①.
type PairChosen struct{ Step int }

// RowEntered is Enter on a Timeline row while Now is selected: a row of Chart,
// the base, chooses its pair
// with Now; a sky row (Chart nil) chooses Now's own aspects. A row of another
// chart leaves the choice: the base stays ① (decision 0064).
type RowEntered struct{ Chart *store.Slot }

// ChartReplaced gives the open chart that holds Was (store.SameChartAs) the
// record Chart, keeping its position, selection and marks: a retitle, a reread
// after its file changed, or a restore's copy taken. Applied only to the
// consultation it was asked under; nothing if Was is no longer open.
type ChartReplaced struct {
	Was, Chart store.SessionChart
	Sitting    uint64
}

func (ChartsSetUp) action()      {}
func (StepTime) action()         {}
func (JumpTo) action()           {}
func (Now) action()              {}
func (MomentLanded) action()     {}
func (PlaceChosen) action()      {}
func (ChartSaved) action()       {}
func (ChartOpened) action()      {}
func (CursorTo) action()         {}
func (SelectionToggled) action() {}
func (BodyMarked) action()       {}
func (ChartMoved) action()       {}
func (ChartRemoved) action()     {}
func (ChartReplaced) action()    {}
func (PairChosen) action()       {}
func (RowEntered) action()       {}
func (DefaultsKept) action()     {}
func (FramesKept) action()       {}

// lastID numbers consultations within the process.
var lastID atomic.Uint64

// Apply is the only code that changes a sitting.
func Apply(s Sitting, a Action) Sitting {
	switch a := a.(type) {
	case ChartsSetUp:
		s.slots, s.lens, s.cursor = a.Slots.Clone(), a.Lens, 0
		s.records, s.files, s.failed, s.volatile = slices.Clone(a.Frames), nil, nil, nil
		s.drawnKept, s.aspectsKept = slices.Clone(a.DrawnKept), slices.Clone(a.AspectsKept)
		s.view, s.moved = viewName(a.View), nil
		s.defAspects, s.defBodies = cloneAspects(a.Defaults.Aspects), cloneObjects(a.Defaults.Bodies)
		s.aspectsOwn, s.bodiesOwn, s.bodiesDefaulted = a.AspectsOwn, a.BodiesOwn, a.BodiesDefaulted
		s.id = lastID.Add(1)
		s.target, s.follows = s.slots.Floating().Time, true
		if a.Cursor > 0 && a.Cursor < len(s.slots.All()) {
			s.cursor = a.Cursor
		}
		// The charts are new: the tab starts on the chart alone (old
		// startup_perimeter.go:160 forgetTabMemory).
		s.tab = tabMemory{}
	case StepTime:
		if s.slots != nil && !a.To.IsZero() {
			s.target, s.follows = a.To, false
		}
	case JumpTo:
		if s.slots != nil && !a.At.IsZero() {
			s.target, s.follows = a.At, false
		}
	case Now:
		if s.slots != nil && !a.At.IsZero() {
			s.target, s.follows = a.At, true
		}
	case MomentLanded:
		if s.slots != nil && !a.At.IsZero() {
			s.slots = s.slots.Clone()
			s.slots.SetFloatingTime(a.At)
		}
	case PlaceChosen:
		if s.slots != nil && a.Place.HasTimezone() {
			s.slots = s.slots.Clone()
			s.slots.SetFloatingLocation(a.Place)
		}
	case ChartSaved:
		if s.slots != nil && a.Sitting == s.id {
			s.slots = s.slots.Clone()
			if err := s.slots.AddAnchored(a.Chart, a.Chart.When, a.Chart.Place); err == nil {
				s.cursor = s.slots.AnchoredCount() - 1
			}
		}
	case ChartOpened:
		if s.slots != nil && a.Sitting == s.id {
			s.slots = s.slots.Clone()
			if i := s.slots.FindAnchored(a.Chart); i >= 0 {
				if err := s.slots.ReplaceAnchored(i, a.Chart, a.Chart.When, a.Chart.Place); err == nil {
					s.cursor = i
				}
			} else if err := s.slots.AddAnchored(a.Chart, a.Chart.When, a.Chart.Place); err == nil {
				s.cursor = s.slots.AnchoredCount() - 1
			}
			s.tab = s.tab.pruned(s.slots).arrived(s.slots, s.cursor)
		}
	case CursorTo:
		if s.slots != nil && a.Index >= 0 && a.Index < len(s.slots.All()) {
			s.cursor = a.Index
			s.tab = s.tab.arrived(s.slots, s.cursor).pruned(s.slots)
		}
	case SelectionToggled:
		if s.slots != nil {
			next := s.slots.Clone()
			if _, ok := next.ToggleSlotSelection(a.Index); ok {
				s.slots = next
				s.tab = s.tab.pruned(s.slots).arrived(s.slots, s.cursor).opened(s.slots, s.cursor)
			}
		}
	case BodyMarked:
		if s.slots != nil {
			next := s.slots.Clone()
			if next.MarkObject(a.Index, a.Object, a.Marked) {
				s.slots = next
			}
		}
	case ChartMoved:
		if s.slots != nil {
			next := s.slots.Clone()
			if next.MoveAnchored(a.Index, a.By) {
				s.slots = next
				if s.cursor == a.Index {
					s.cursor += a.By
				}
				s.tab = s.tab.arrived(s.slots, s.cursor).pruned(s.slots)
			}
		}
	case ChartRemoved:
		if s.slots != nil && a.Sitting == s.id {
			i := a.Index
			if all := s.slots.All(); i < 0 || i >= s.slots.AnchoredCount() || !all[i].Chart.SameChartAs(a.Chart) {
				i = s.slots.FindAnchored(a.Chart)
			}
			next := s.slots.Clone()
			if i >= 0 && next.RemoveAnchored(i) {
				s.slots = next
				if s.cursor > i || s.cursor >= len(s.slots.All()) {
					s.cursor--
				}
				s.tab = s.tab.arrived(s.slots, s.cursor).pruned(s.slots)
			}
		}
	case ChartReplaced:
		if s.slots != nil && a.Sitting == s.id {
			if i := exactlyAnchored(s.slots, a.Was); i >= 0 {
				next := s.slots.Clone()
				if next.ReplaceAnchored(i, a.Chart, a.Chart.When, a.Chart.Place) == nil {
					s.slots = next
					s.moved = withMove(s.moved, a.Was.Source, a.Chart.Source)
					s.tab = s.tab.replaced(a.Was, a.Chart)
				}
			}
		}
	case FileRead:
		if s.slots != nil && a.Sitting == s.id && a.File != "" {
			r := a.Read
			s.failed = withFailure(s.failed, a.File, "", false)
			s.files = withFile(s.files, a.File, fileFrame{when: r.When, houses: r.Houses, hasHouses: r.HasHouses, nodes: r.Nodes, nodesStated: r.NodesStated})
		}
	case FileUnreadable:
		if s.slots != nil && a.Sitting == s.id && a.File != "" {
			s.failed = withFailure(s.failed, a.File, a.Why, true)
		}
	case FramesRekeyed:
		s.records = rekeyed(s.records, a.From, a.To)
	case PairChosen:
		if s.slots != nil {
			s.tab = s.tab.chosen(s.Scene(), a.Step)
		}
	case RowEntered:
		if s.slots != nil {
			s.tab = s.tab.entered(s.slots, a.Chart)
		}
	case HousesChosen:
		s.records, s.volatile = s.housesChosen(a)
	case ZodiacChosen:
		s.records, s.volatile = s.zodiacChosen(a)
	case NodesChosen:
		s.records, s.volatile = s.nodesChosen(a)
	case AspectsChosen:
		if p := cloneAspects(a.Policy); !s.sameAspects(p, s.lens.Aspects) {
			s.lens.Aspects, s.aspectsOwn = p, true
		}
	case BodiesChosen:
		if p := s.bodiesPolicy(a.Policy); !sameObjects(p, s.lens.Objects) {
			s.lens.Objects, s.bodiesOwn, s.bodiesDefaulted = p, true, false
		}
	case DefaultBodies:
		s.lens.Objects, s.bodiesOwn, s.bodiesDefaulted, s.drawnKept = s.DefaultBodies(), false, false, nil
	case DefaultsKept:
		if a.Aspects != nil {
			s.defAspects = cloneAspects(*a.Aspects)
		}
		if a.Bodies != nil {
			s.defBodies = cloneObjects(*a.Bodies)
		}
	case FramesKept:
		s.records = s.framesKept(a.Open)
	case FramesHeld:
		s.records, s.volatile = s.holding(a)
	case DefaultChosen:
		// the frame fields it names are held first, so the open charts keep
		// what they show; with no charts there is nothing to change
		if s.slots != nil {
			s.records, s.volatile = s.holding(FramesHeld{Houses: a.Houses != nil, Zodiac: a.Zodiac != nil, Nodes: a.Nodes != nil})
			s.lens, s.defAspects, s.defBodies = s.defaultsAfter(a)
		}
	case ViewChosen:
		s.view = viewName(a.Name)
	}
	return s
}

// Scene is what the panels show, derived from the cursor, the selected set and
// the tab's memory: the cursor's chart alone, or the selected
// set compared. Its slots are one clone of the sitting's, Slots, so its
// pointers compare with each other and with nothing else.
type Scene struct {
	// Slots is the clone every pointer of the scene points into; nil before
	// the charts are set up.
	Slots *store.Slots
	// Comparing: the cursor is on a member of a selected set of two or more,
	// and ① has a moment.
	Comparing bool
	Cursor    *store.Slot   // the chart under the cursor; nil before the charts are set up
	CursorN   int           // its numeral in the selected set, 0 when unselected
	Set       []*store.Slot // the selected set in numeral order
	Shown     []*store.Slot // alone the cursor's chart; comparing the set
	Baseline  *store.Slot   // ①: the first selected anchored chart, nil with none
	Pairs     []Pair        // comparing: the pairs the tab offers; else nil
	Pair      *Pair         // the active pair, an element of Pairs; nil is the chart's own tab
	// Frame is the chart whose houses the comparison is read in: the active
	// pair's left chart (the base), else the cursor's chart; nil alone.
	Frame *store.Slot
	Focus int // the cursor's index in Shown
}

// Pair is one comparison: the chart under the cursor (Right) read in the base
// (Left).
type Pair struct{ Left, Right *store.Slot }

// Scene derives the scene from one clone of the slots. With the base staying
// (decision 0064) the base is ①: on another row the one pair is that chart in
// ①, on ①'s own row every other selected chart in ①.
func (s Sitting) Scene() Scene {
	var sc Scene
	if s.slots == nil {
		return sc
	}
	sc.Slots = s.slots.Clone()
	all := sc.Slots.All()
	if s.cursor >= 0 && s.cursor < len(all) {
		sc.Cursor = all[s.cursor]
	}
	sc.Set = sc.Slots.SelectedInOrder()
	sc.Baseline = sc.Slots.Baseline()
	sc.CursorN = sc.Numeral(sc.Cursor)
	if len(sc.Set) < 2 || sc.CursorN == 0 || sc.Baseline == nil || (store.AnchorChart{When: sc.Baseline.Time, Place: sc.Baseline.Location}).IsZero() {
		if sc.Cursor != nil {
			sc.Shown = []*store.Slot{sc.Cursor}
		}
		return sc
	}
	sc.Comparing, sc.Shown, sc.Focus = true, sc.Set, sc.CursorN-1
	if sc.Cursor != sc.Baseline {
		sc.Pairs = []Pair{{Left: sc.Baseline, Right: sc.Cursor}}
	} else {
		for _, m := range sc.Set {
			if m != sc.Baseline {
				sc.Pairs = append(sc.Pairs, Pair{Left: sc.Baseline, Right: m})
			}
		}
	}
	switch {
	case sc.Cursor == sc.Baseline:
		// ①'s row: the pair picked there, else ①'s own aspects.
		for i := range sc.Pairs {
			if s.tab.lastSelected.is(sc.Pairs[i].Right) {
				sc.Pair = &sc.Pairs[i]
			}
		}
	case s.tab.base.set:
		// Another row: the stored base says the comparison tab is chosen.
		sc.Pair = &sc.Pairs[0]
	}
	sc.Frame = sc.Cursor
	if sc.Pair != nil {
		sc.Frame = sc.Pair.Left
	}
	return sc
}

// Numeral is a chart's 1-based numeral in the selected set, 0 when it is not
// a member.
func (sc Scene) Numeral(c *store.Slot) int {
	for i, m := range sc.Set {
		if m == c {
			return i + 1
		}
	}
	return 0
}

// PairIndex is the index of the active pair in Pairs, -1 for the chart's own
// tab.
func (sc Scene) PairIndex() int {
	for i := range sc.Pairs {
		if sc.Pair == &sc.Pairs[i] {
			return i
		}
	}
	return -1
}

// ShowsNow says Now is among the charts shown: alone under the cursor, or a
// member of the comparison. Only then does anything drawn read Now's moment.
func (sc Scene) ShowsNow() bool {
	return slices.ContainsFunc(sc.Shown, func(s *store.Slot) bool { return s.Floating })
}

// OnBaseRow says the cursor is on ① while comparing: Bodies there lists ①'s
// own bodies whichever pair is chosen.
func (sc Scene) OnBaseRow() bool { return sc.Comparing && sc.Cursor == sc.Baseline }

// IndexOf is a chart's index in the slots' list order, -1 for none.
func (sc Scene) IndexOf(c *store.Slot) int {
	if sc.Slots == nil {
		return -1
	}
	for i, m := range sc.Slots.All() {
		if m == c {
			return i
		}
	}
	return -1
}

// chartRef names a chart of the sitting by identity, never by pointer: Now, or
// an open chart by its file (store.SameChartAs). The zero value names none.
type chartRef struct {
	set, floating bool
	chart         store.SessionChart
}

func refOf(c *store.Slot) chartRef {
	if c == nil {
		return chartRef{}
	}
	return chartRef{set: true, floating: c.Floating, chart: c.Chart}
}

// is says the reference names c; the zero value names no chart.
func (r chartRef) is(c *store.Slot) bool {
	switch {
	case !r.set || c == nil:
		return !r.set && c == nil
	case r.floating:
		return c.Floating
	}
	return !c.Floating && r.chart.SameChartAs(c.Chart)
}

func (r chartRef) inSet(set []*store.Slot) bool {
	for _, m := range set {
		if r.is(m) {
			return true
		}
	}
	return false
}

// tabMemory is what the comparison tab remembers: base, set
// while the comparison tab is chosen on a row other than ①'s (with the base
// staying it is always ①); at, the chart the cursor arrived on last; and
// lastSelected, the chart whose pair with ① was picked on ①'s row.
type tabMemory struct {
	base, at, lastSelected chartRef
}

func cursorSlot(slots *store.Slots, cursor int) *store.Slot {
	all := slots.All()
	if cursor < 0 || cursor >= len(all) {
		return nil
	}
	return all[cursor]
}

// arrived is a cursor arrival: the base
// never moves with the cursor; an arrival on another chart forgets the pair
// picked on ①'s row.
func (t tabMemory) arrived(slots *store.Slots, cursor int) tabMemory {
	c := cursorSlot(slots, cursor)
	if !t.at.is(c) {
		t.lastSelected = chartRef{}
	}
	t.at = refOf(c)
	return t
}

// pruned drops a base or a pick that left the selected set (old
// pruneTabMemory): when ① left and two charts are still selected, the next ①
// is the base and the comparison stays.
// exactlyAnchored is the anchored slot holding exactly c, else the first of
// its file: of two charts of one file, the one a record names.
func exactlyAnchored(slots *store.Slots, c store.SessionChart) int {
	all := slots.All()
	for i := 0; i < slots.AnchoredCount(); i++ {
		if reflect.DeepEqual(all[i].Chart, c) {
			return i
		}
	}
	return slots.FindAnchored(c)
}

// replaced is the memory with every reference to was naming chart instead:
// a chart's file renamed to its copy is the same chart.
func (t tabMemory) replaced(was, chart store.SessionChart) tabMemory {
	for _, r := range []*chartRef{&t.base, &t.at, &t.lastSelected} {
		if r.set && !r.floating && r.chart.SameChartAs(was) {
			r.chart = chart
		}
	}
	return t
}

func (t tabMemory) pruned(slots *store.Slots) tabMemory {
	set := slots.SelectedInOrder()
	if t.base.set && !t.base.inSet(set) {
		t.base = chartRef{}
		if b := slots.Baseline(); len(set) >= 2 && b != nil {
			t.base = refOf(b)
		}
	}
	if t.lastSelected.set && !t.lastSelected.inSet(set) {
		t.lastSelected = chartRef{}
	}
	return t
}

// opened is a selection of the cursor's chart that makes a comparison (old
// selectionOpensComparison, base-stays branch): with no base stored, ① becomes
// the base, so the comparison tab is chosen. A base already stored is kept.
func (t tabMemory) opened(slots *store.Slots, cursor int) tabMemory {
	set := slots.SelectedInOrder()
	c := cursorSlot(slots, cursor)
	if c == nil || !refOf(c).inSet(set) {
		return t
	}
	if b := slots.Baseline(); !t.base.set && b != nil && len(set) >= 2 {
		t.base = refOf(b)
	}
	return t
}

// entered is Enter on a Timeline row with Now selected (RowEntered): the
// base's row stores the base, so the cursor's row (Now's) shows the pair; a
// sky row stores none, so it shows Now's own aspects.
func (t tabMemory) entered(slots *store.Slots, chart *store.Slot) tabMemory {
	switch b := slots.Baseline(); {
	case chart == nil:
		t.base = chartRef{}
	case b != nil && refOf(chart).is(b):
		t.base = refOf(b)
	}
	return t
}

// chosen is `[` / `]` on the comparison's tabs: the chart's own tab first, then
// each pair. On ①'s row the
// choice is the pick; elsewhere it is the base, set or not, and the base itself
// stays ①.
func (t tabMemory) chosen(sc Scene, step int) tabMemory {
	n := len(sc.Pairs) + 1
	if n <= 1 {
		return t
	}
	next := ((sc.PairIndex()+1+step)%n + n) % n
	if sc.OnBaseRow() {
		t.lastSelected = chartRef{}
		if next > 0 {
			t.lastSelected = refOf(sc.Pairs[next-1].Right)
		}
		return t
	}
	t.base = chartRef{}
	if next > 0 {
		t.base = refOf(sc.Baseline)
	}
	return t
}
