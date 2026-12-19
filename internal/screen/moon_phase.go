package screen

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
)

// p and P on every tab step Now to the next and the previous Moon phase (old
// ui/moon_phase.go stepPhase): where Enter on the phase's Timeline row would
// put it, from the void months already held (voidHold), never asked.
// With no phase to go to, because its month is not held, nothing happens and
// nothing is said.

// phaseKey is p or P; false for any other key.
func (m Model) phaseKey(id keys.BindingID) (tea.Model, tea.Cmd, bool) {
	dir := 0
	switch id {
	case keys.BindingMoonPhase:
		dir = +1
	case keys.BindingMoonPhasePrev:
		dir = -1
	default:
		return m, nil, false
	}
	at, ok := m.phaseTarget(dir)
	if !ok {
		return m, nil, true
	}
	next, cmd := m.timeMoved(sitting.JumpTo{At: at}, false, true)
	return next, cmd, true
}

// phaseTarget is where p (dir +1) or P (dir -1) puts Now, from Now's target.
func (m Model) phaseTarget(dir int) (time.Time, bool) {
	if m.sit.Slots() == nil {
		return time.Time{}, false
	}
	zone, err := time.LoadLocation(m.sit.Place().TZ)
	if err != nil {
		return time.Time{}, false
	}
	// The months the Timeline searched.
	lens := m.sit.MonthsLens()
	frame := question.VoidFrame{Houses: lens.Houses, Zodiac: lens.Zodiac, Clock: m.clock().Clock(),
		Registry: lens.Registry, AspectRegistry: lens.AspectRegistry}
	return question.NextPhase(m.sit.Target(), dir, zone, frame, m.voids.all())
}
