package choosers

import (
	"maps"
	"slices"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// ticks.go is the aspects and bodies choosers on the stack (old
// ui/aspect_modal_model.go, ui/body_modal_model.go): a tick is in force the
// moment it is made, so the chart behind the chooser is redrawn with it, and
// Enter and Esc both close keeping the ticks. Esc with the ticks as they were
// changes nothing.

// tickAction is the action a key stands for in a tick list: the table's
// Close is Esc's Dismiss or Enter's Keep.
func tickAction(k tea.KeyMsg) Action {
	id := keys.MatchBinding(k, tickBindings())
	if id != keys.BindingClose {
		return listAction(id)
	}
	if k.Type == tea.KeyEsc {
		return Dismiss
	}
	return Keep
}

// ticksOn is which indices are ticked. A map carries explicit false entries
// for anything ever unticked, so it is the ON set that names a selection.
func ticksOn(m map[int]bool) []int {
	var out []int
	for k, v := range m {
		if v {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

// aspectsPopup is the aspects chooser on the stack. With done set it is the
// default aspects chooser: a tick changes the list only, and its close hands
// the result to done.
type aspectsPopup struct {
	Aspects
	done   func(door.Facts, recipe.AspectPolicy, *door.Act)
	style  term.Style
	chrome dialog.Chrome
	leader string
}

func (p aspectsPopup) Kind() state.PopupKind {
	if p.done != nil {
		return KindDefaultAspects
	}
	return KindAspects
}
func (p aspectsPopup) Over() bool { return p.done != nil }
func (aspectsPopup) Listed() bool { return true }

func (p aspectsPopup) Lend(l door.Lent) door.Popup {
	p.style, p.chrome, p.leader = l.Style, l.Chrome, l.Leader
	return p
}

func (p aspectsPopup) KeyBar(main keys.Context) keys.Context {
	return keys.Context{Owner: keys.OwnerAspects, Style: main.Style, Leader: main.Leader, Table: tickBindings(),
		Popup: keys.PopupFacts{Rows: len(p.Matches)}}
}

func (p aspectsPopup) Box(_ door.Facts, w, h int) string {
	return p.Render(p.style, w, h, p.chrome, counter(p.style))
}

// openAspects is `, a`: seeded from the set the chart counts now. It does not
// open while Astrolog's list of aspects is not in.
func (c Config) openAspects(f door.Facts, t *door.Act) {
	lens := f.Sitting().Lens()
	if !lens.AspectRegistry.Ready() {
		return
	}
	t.Push(aspectsPopup{Aspects: OpenAspects(lens.AspectRegistry.Rows(), lens.Aspects)})
}

// Update is one key. A tick puts the new set in force at once; closing puts
// the set in force too, except an Esc over the set the chooser opened with.
func (p aspectsPopup) Update(f door.Facts, inv uint64, k tea.KeyMsg, t *door.Act) door.Popup {
	if k.String() == p.leader {
		return p // over a chooser the leader offers no command: it does nothing
	}
	p.Selected = maps.Clone(p.Selected)
	before := ticksOn(p.Selected)
	_, h := f.Size()
	out := p.Apply(tickAction(k), k, AspectListHeight(h, p.FilterText))
	if p.done != nil {
		if out.Confirmed {
			t.Close(inv)
			p.done(f, out.Policy, t)
		}
		return p
	}
	if out.Confirmed {
		t.Close(inv)
		if out.Dismissed && sameAspects(f.Sitting().Lens().Aspects, p.Entry) {
			return p
		}
		aspectsChosen(f, out.Policy, t)
		return p
	}
	if !slices.Equal(before, ticksOn(p.Selected)) {
		aspectsChosen(f, p.Policy(), t)
	}
	return p
}

// aspectsChosen puts policy in force. The moment it makes a choice the
// session cannot keep, the Log says so (notKept).
func aspectsChosen(f door.Facts, policy recipe.AspectPolicy, t *door.Act) {
	a := sitting.AspectsChosen{Policy: policy}
	next := sitting.Apply(f.Sitting(), a)
	if name := next.AspectsNotKept(); name != "" && f.Sitting().AspectsNotKept() == "" {
		t.Say(door.GroupAspects, notKept("aspects", name, sitting.AspectsNamed(next.Lens().AspectRegistry, name)))
	}
	t.Sitting(a)
}

// notKept is the line for a choice of aspects or bodies the session cannot
// keep, because its line cannot carry name (sitting.LineCarries): count is
// how many entries of Astrolog's list carry it.
func notKept(what, name string, count int) string {
	if count > 1 {
		return "the " + what + " are not kept in the session, two " + what + " share the name " + name
	}
	return "the " + what + " are not kept in the session, the name “" + name + "” cannot be written in it"
}

// sameAspects compares two policies by what they count: the explicit flag and
// the set, whatever its order.
func sameAspects(a, b recipe.AspectPolicy) bool {
	return a.Explicit == b.Explicit && slices.Equal(a.Selected(), b.Selected())
}

// bodiesPopup is the bodies chooser on the stack. said is that this opening
// has said the defaults are drawn for an empty choice, so it is said once.
// With done set it is the default bodies chooser: a tick changes the list
// only, restored remembers the Restore row until the next tick, and its close
// hands the result to done.
type bodiesPopup struct {
	Body
	said     bool
	done     func(door.Facts, BodiesResult, *door.Act)
	restored bool
	opened   []int // the ticks it opened with
	style    term.Style
	chrome   dialog.Chrome
	leader   string
}

func (p bodiesPopup) Kind() state.PopupKind {
	if p.done != nil {
		return KindDefaultBodies
	}
	return KindBodies
}
func (p bodiesPopup) Over() bool { return p.done != nil }
func (bodiesPopup) Listed() bool { return true }

func (p bodiesPopup) Lend(l door.Lent) door.Popup {
	p.style, p.chrome, p.leader = l.Style, l.Chrome, l.Leader
	return p
}

func (p bodiesPopup) KeyBar(main keys.Context) keys.Context {
	return keys.Context{Owner: keys.OwnerBodies, Style: main.Style, Leader: main.Leader, Table: tickBindings(),
		Popup: keys.PopupFacts{Rows: len(p.Matches) + p.LeadRows()}}
}

// Box draws the chooser. The chart's chooser with no body ticked says what the
// chart draws meanwhile (the sitting takes an empty choice as none); the
// default bodies' own chooser draws no chart and says nothing of it.
func (p bodiesPopup) Box(_ door.Facts, w, h int) string {
	if p.done == nil && len(ticksOn(p.Selected)) == 0 {
		p.Note = NoneTicked
	}
	return p.Render(p.style, w, h, p.chrome, counter(p.style))
}

// openBodies is `, b`: ticked as the chart draws now, the bodies Astrolog has
// no ephemeris file for marked, and the Restore row ticking the lens's
// default bodies.
func (c Config) openBodies(f door.Facts, t *door.Act) {
	lens := f.Sitting().Lens()
	drawn, err := lens.VisibleObjectNumbers()
	if err != nil || len(lens.Registry) == 0 {
		return
	}
	b := Open(lens.Registry, lens.Objects, drawn)
	b.Defaults = defaultDrawn(f.Sitting())
	av := astrolog.CurrentAvailability()
	b.SetAbsent(av.Absent, av.Said)
	t.Push(bodiesPopup{Body: b})
}

// defaultDrawn is what the sitting's default bodies draw on this host, as
// Astrolog's numbers; nil while that is not known.
func defaultDrawn(sit sitting.Sitting) []int {
	l := sit.Lens()
	l.Objects = sit.DefaultBodies()
	drawn, _ := l.VisibleObjectNumbers()
	return drawn
}

// Update is one key, as the aspects chooser's. At the close, ticks that are
// what the default policy draws are the default policy, not a copy of it: a
// quit then writes no `drawn:` line.
func (p bodiesPopup) Update(f door.Facts, inv uint64, k tea.KeyMsg, t *door.Act) door.Popup {
	if k.String() == p.leader {
		return p // over a chooser the leader offers no command: it does nothing
	}
	p.Selected = maps.Clone(p.Selected)
	before := ticksOn(p.Selected)
	_, h := f.Size()
	out := p.Apply(tickAction(k), k, ListHeight(h, p.FilterText))
	p.ScrollCompact(h)
	if p.done != nil {
		switch {
		case out.Restored:
			p.restored = true
		case out.Confirmed:
			t.Close(inv)
			p.done(f, BodiesResult{Restore: p.restored, Policy: out.Policy,
				Unchanged: !p.restored && slices.Equal(ticksOn(p.Selected), p.opened)}, t)
		case !slices.Equal(before, ticksOn(p.Selected)):
			p.restored = false
		}
		return p
	}
	lens := f.Sitting().Lens()
	if out.Restored {
		// The Restore row: the defaults, and the session's own choice goes
		// whole, the names it kept included, whatever the ticks were.
		p.said = false
		t.Sitting(sitting.DefaultBodies{})
		return p
	}
	if out.Confirmed {
		t.Close(inv)
		if out.Dismissed && sameObjects(lens.Objects, p.Entry) {
			return p
		}
		policy := out.Policy
		if def := defaultDrawn(f.Sitting()); len(def) > 0 && slices.Equal(policy.Selected(), def) {
			policy = f.Sitting().DefaultBodies()
		}
		p.chosen(f, policy, t)
		return p
	}
	if !slices.Equal(before, ticksOn(p.Selected)) {
		p.chosen(f, p.Policy(), t)
	}
	return p
}

// chosen puts policy in force. A policy that selects no body is no choice: the
// lens draws its default bodies, said once for this opening. The moment the
// policy makes a choice the session cannot keep, the Log says so.
func (p *bodiesPopup) chosen(f door.Facts, policy recipe.ObjectPolicy, t *door.Act) {
	a := sitting.BodiesChosen{Policy: policy}
	next := sitting.Apply(f.Sitting(), a)
	if name := next.BodiesNotKept(); name != "" && f.Sitting().BodiesNotKept() == "" {
		t.Say(door.GroupBodies, notKept("bodies", name, sitting.ObjectsNamed(next.Lens().Registry, name)))
	}
	if policy.Baseline == recipe.Explicit && len(policy.Selected()) == 0 {
		if !p.said {
			t.Say(door.GroupBodies, NoBodiesChosen)
		}
		p.said = true
	} else {
		p.said = false
	}
	t.Sitting(a)
}

// sameObjects compares two policies by what they draw: the profile, the form
// of the Nodes and the selection whatever its order; under a delta baseline
// the deltas.
func sameObjects(a, b recipe.ObjectPolicy) bool {
	if a.Baseline != b.Baseline || a.Nodes != b.Nodes || !slices.Equal(a.Selected(), b.Selected()) {
		return false
	}
	if a.Baseline != recipe.Explicit {
		return slices.Equal(a.Add.Members(), b.Add.Members()) && slices.Equal(a.Remove.Members(), b.Remove.Members())
	}
	return true
}

// BodiesResult is the default bodies chooser at its close: the Restore row,
// or the ticked bodies.
type BodiesResult struct {
	Restore bool
	Policy  recipe.ObjectPolicy // when not Restore: the ticked numbers
	// Unchanged is ticks as the list opened with and no Restore: nothing
	// was chosen.
	Unchanged bool
}

// DefaultAspects is the default aspects chooser, ticked as the sitting's
// default aspects; false while Astrolog's list of aspects is not in.
func DefaultAspects(f door.Facts, done func(door.Facts, recipe.AspectPolicy, *door.Act)) (door.Popup, bool) {
	sit := f.Sitting()
	lens := sit.Lens()
	if !lens.AspectRegistry.Ready() {
		return nil, false
	}
	a := OpenAspects(lens.AspectRegistry.Rows(), sit.DefaultAspects())
	a.Title = dialog.TitleDefaultAspects
	return aspectsPopup{Aspects: a, done: done}, true
}

// DefaultBodies is the default bodies chooser, ticked as the sitting's
// default bodies draw, its Restore row ticking the built-in set; false while
// what they draw is not known.
func DefaultBodies(f door.Facts, done func(door.Facts, BodiesResult, *door.Act)) (door.Popup, bool) {
	sit := f.Sitting()
	lens := sit.Lens()
	lens.Objects = sit.DefaultBodies()
	drawn, err := lens.VisibleObjectNumbers()
	if err != nil || len(lens.Registry) == 0 {
		return nil, false
	}
	b := Open(lens.Registry, lens.Objects, drawn)
	b.Title = dialog.TitleDefaultBodies
	builtIn := lens
	builtIn.Objects = question.Hellenistic.Objects
	builtIn.Objects.Nodes = lens.Objects.Nodes
	b.Defaults, _ = builtIn.VisibleObjectNumbers()
	av := astrolog.CurrentAvailability()
	b.SetAbsent(av.Absent, av.Said)
	return bodiesPopup{Body: b, done: done, opened: ticksOn(b.Selected)}, true
}
