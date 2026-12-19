package screen

import (
	"fmt"

	"github.com/cruiserxyz/sextile/internal/screen/state"
)

// CheckRooted makes Update ask Rooted after every message and panic with its
// error. Only tests set it (their TestMain); the program never does.
var CheckRooted bool

// Rooted says whether the screen agrees with the statechart that owns its
// state, the first disagreement as the error: the statechart's own
// invariants; a popup value for every open popup, of its invocation and kind,
// and no value without one; for every landed surface the answer of the want
// that landed; every surface the screen names registered.
func (m Model) Rooted() error {
	if err := state.Valid(m.st); err != nil {
		return fmt.Errorf("the statechart: %w", err)
	}
	if len(m.popups) != len(m.st.Popups()) {
		return fmt.Errorf("%d popup values for %d open popups", len(m.popups), len(m.st.Popups()))
	}
	for i, p := range m.st.Popups() {
		v, ok := m.popups[p.Invocation]
		if !ok {
			return fmt.Errorf("popup %d is %s invocation %d, with no value", i, p.Kind, p.Invocation)
		}
		if v.Kind() != p.Kind {
			return fmt.Errorf("popup %d is %s invocation %d, its value %s", i, p.Kind, p.Invocation, v.Kind())
		}
	}
	for id, sf := range m.st.Surfaces() {
		if sf.Content.Kind != state.Landed {
			continue
		}
		a, ok := m.answered[id]
		if !ok {
			return fmt.Errorf("%s landed want %d with no answer", id, sf.Content.Want)
		}
		if a.want != sf.Content.Want {
			return fmt.Errorf("%s landed want %d, its answer is want %d's", id, sf.Content.Want, a.want)
		}
	}
	named := []state.Surface{surfaceText, surfaceReport}
	for _, f := range m.features() {
		if f.Tab != nil {
			named = append(named, f.Tab.Surface)
		}
	}
	for id := range m.answered {
		named = append(named, id)
	}
	for id := range m.views {
		named = append(named, id)
	}
	for _, id := range m.st.Shows() {
		named = append(named, id)
	}
	for _, id := range named {
		if _, ok := m.st.Surfaces()[id]; !ok {
			return fmt.Errorf("the surface %s is not registered", id)
		}
	}
	return nil
}

// accepted is a surface's accepted answer: its value and the want it answers.
type accepted struct {
	want  uint64
	value any
}

// take steps the statechart with an answer and, when the surface takes it
// (landed, or leading with an older want's frame), stores v as the surface's
// answer, the answer of a's want: the one place an answer is accepted and
// stored, so a landed surface always holds the answer of the want it landed.
func (m Model) take(a state.Answer, v any) (Model, state.Outcome) {
	var out state.Outcome
	m.st, out = state.Step(m.st, a)
	if out != state.OutcomeLanded && out != state.OutcomeLeading {
		return m, out
	}
	answered := make(map[state.Surface]accepted, len(m.answered)+1)
	for k, x := range m.answered {
		answered[k] = x
	}
	answered[a.Surface] = accepted{want: a.W, value: v}
	m.answered = answered
	return m, out
}

// answers are the surfaces' accepted answers, as the doors read them.
func (m Model) answers() map[state.Surface]any {
	out := make(map[state.Surface]any, len(m.answered))
	for k, a := range m.answered {
		out[k] = a.value
	}
	return out
}
