package screen

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/sitting"
)

// The now tick, copied from the old screen (play c4607bad internal/ui/
// live_tick.go): while Now follows the clock a timer ends at the next minute
// boundary of the screen's clock, and Now is moved to the clock as `n` moves
// it, Details' filter kept. Once a step has moved Now off the clock no timer
// runs; `n` arms it again.

// nowTickMsg ends the minute timer armed as gen. A tick whose gen is not the
// latest armed is a timer since replaced, and does nothing.
type nowTickMsg struct{ gen uint64 }

// untilNextMinute is how long the clock has to run to its next minute
// boundary: more than zero, at most a minute.
func (m Model) untilNextMinute() time.Duration {
	now := m.opt.Now()
	return now.Truncate(time.Minute).Add(time.Minute).Sub(now)
}

// armNowTick starts the timer for the next minute boundary and retires any
// earlier one by number. It starts nothing before the charts are set up or
// while Now does not follow the clock.
func (m Model) armNowTick() (Model, tea.Cmd) {
	if !m.sit.HasCharts() || !m.sit.FollowsClock() {
		return m, nil
	}
	m.nowTickGen++
	gen := m.nowTickGen
	return m, longTimer(m.opt.Wait, m.untilNextMinute(), func(time.Time) tea.Msg { return nowTickMsg{gen: gen} })
}

// onNowTick moves Now, still following the clock, to the clock and arms the
// next tick. The move is the ordinary one of `n` (timeMoved), so a key after
// it asks again and its answer is the one that lands. A retired tick, or one
// that ends after a step, does nothing and arms nothing.
func (m Model) onNowTick(msg nowTickMsg) (tea.Model, tea.Cmd) {
	if msg.gen != m.nowTickGen {
		return m, nil
	}
	if m.isLeaving() {
		return m.armNowTick() // a cancelled switch finds Now still following the clock
	}
	if m.inputClosed() || !m.sit.HasCharts() || !m.sit.FollowsClock() {
		return m, nil
	}
	m, next := m.armNowTick()
	now := m.opt.Now()
	if now.Equal(m.sit.Target()) {
		return m, next
	}
	moved, cmd := m.timeMoved(sitting.Now{At: now}, false, false)
	return moved, batch(next, cmd)
}
