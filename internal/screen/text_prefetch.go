package screen

import (
	"context"
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/ask"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/sitting"
)

// The chart text's prefetch, copied from the old screen (play c4607bad
// internal/ui/prefetch.go, its third part): while nothing happens after a
// time step and the chart text reads Now, the frame one more step of the same
// kind on is cast ahead, so pressing the key again lands from memory
// (text_memory.go). Only the next key of the kind last pressed is cast, and
// only for the frame on screen (decision 0122). It is not a surface: it
// never touches the text surface's want, draws nothing and says nothing; all
// it leaves is an entry in the memory. The user's own request always wins:
//
//   - an idle period starts prefetchRest after a key, or once the start is
//     over, and takes ONE snapshot of the frames the memory lacks; one rest
//     is timed at a time, and a key during it times a new one when it ends;
//   - it casts them one at a time, on its own row at the door's last rank
//     (astrolog.PriorityLater), which the chart text stops to run;
//   - the next key, or the text asked of Astrolog, ends the period and
//     cancels its cast;
//   - a cast that fails is left alone until the memory is emptied;
//   - the period ends when every frame of its snapshot was attempted once.

// prefetchRest is how long no key must have come before an idle period
// starts.
const prefetchRest = 300 * time.Millisecond

// prefetchPolls bounds how often a rest waits for a busy screen before the
// period is given up: 50 rests, fifteen seconds.
const prefetchPolls = 50

// idleTimer ends a rest. It is longTimer, as the old screen's was: a timer
// the judge holds and never waits for, as it held the old screen's.
var idleTimer = longTimer

// prefetchIdleMsg ends a rest of the period seq; polls counts the rests that
// waited for a busy screen.
type prefetchIdleMsg struct {
	seq   uint64
	polls int
}

// prefetchAsk is a cast of the period seq: the question the text row would
// ask, one key away.
type prefetchAsk struct {
	q   textQuestion
	seq uint64
}

// prefetchCand is one frame to cast ahead and how.
type prefetchCand struct {
	q   textQuestion
	run ask.Run[chartFrame]
}

type prefetchRow = ask.Row[prefetchAsk, chartFrame, tea.Msg]

// prefetchMsg is a cast of the prefetch, landed.
type prefetchMsg struct {
	ask prefetchAsk
	f   chartFrame
	err error
}

// prefetch is the period's state, the Model's own value; row is shared, as
// the text row is.
type prefetch struct {
	row *prefetchRow
	// seq names the idle period: every key and every stop moves it on, and a
	// message of an older one does nothing.
	seq uint64
	// out says a cast is out; queue is the rest of the snapshot.
	out bool
	// resting says a rest's timer is out: a key then times none of its own.
	resting bool
	queue   []prefetchCand
	// failed are the questions whose cast failed, left alone until the memory
	// is emptied.
	failed []textQuestion
	// step is the last time step, the one cast ahead; nil after any other
	// move of Now, or before the first step.
	step *timeStep
}

func newPrefetchRow(e *ask.Engine[tea.Msg]) *prefetchRow {
	return ask.NewRow(e, ask.Config{Policy: ask.Hard, Priority: astrolog.PriorityLater, Name: "prefetch"},
		func(l ask.Landing[prefetchAsk, chartFrame]) tea.Msg {
			return prefetchMsg{ask: l.Attempt.Question, f: l.Value, err: l.Err}
		})
}

// stopPrefetch cancels the cast out and ends the idle period.
func (m Model) stopPrefetch() Model {
	if m.pre.out {
		m.pre.row.Fence()
	}
	m.pre.out, m.pre.queue = false, nil
	m.pre.seq++
	return m
}

// prefetchRefused says nothing may be cast ahead now: no charts, a start that
// failed or is not over, a popup over the screen, or the quit.
func (m Model) prefetchRefused() bool {
	return !m.sit.HasCharts() || len(m.st.Popups()) > 0 || m.st.Start() != state.Ready || m.inputClosed()
}

// armIdle times a rest of the period now, unless one is timed already.
func (m Model) armIdle(polls int) (Model, tea.Cmd) {
	if m.pre.resting {
		return m, nil
	}
	m.pre.resting = true
	seq := m.pre.seq
	return m, idleTimer(m.opt.Wait, prefetchRest, func(time.Time) tea.Msg { return prefetchIdleMsg{seq: seq, polls: polls} })
}

// prefetchAfter is the prefetch's part of every Update: a
// key or a click ends the period and starts a rest; a resize or the minute
// tick ends it; a cast out while the screen waits for an answer of its own, or
// while something refuses it, is stopped; the start's end starts the first
// rest.
func (m Model) prefetchAfter(msg tea.Msg, wasReady bool) (Model, tea.Cmd) {
	if m.inputClosed() {
		return m.stopPrefetch(), nil
	}
	switch msg.(type) {
	case tea.KeyMsg, tea.MouseMsg:
		return m.stopPrefetch().armIdle(0)
	case tea.WindowSizeMsg, nowTickMsg:
		return m.stopPrefetch(), nil
	}
	if m.pre.out && (waiting(m.st) || m.prefetchRefused()) {
		m = m.stopPrefetch()
	}
	if !wasReady && m.st.Start() == state.Ready && m.sit.HasCharts() {
		return m.armIdle(0)
	}
	return m, nil
}

// onPrefetchIdle starts the period its rest ended, unless a cast is out or
// something refuses it; a key that came during the rest starts a new one, and
// a busy screen is waited for.
func (m Model) onPrefetchIdle(msg prefetchIdleMsg) (Model, tea.Cmd) {
	m.pre.resting = false
	if m.inputClosed() {
		return m, nil
	}
	if msg.seq != m.pre.seq {
		return m.armIdle(0)
	}
	if m.pre.out || len(m.pre.queue) > 0 || m.prefetchRefused() {
		return m, nil
	}
	if waiting(m.st) {
		if msg.polls >= prefetchPolls {
			return m, nil
		}
		return m.armIdle(msg.polls + 1)
	}
	m = m.chartsChecked()
	m.pre.queue = m.prefetchSnapshot()
	return m.prefetchNext()
}

// prefetchSnapshot is the chart text one more of the last time step on, when
// the text on screen reads Now and the memory lacks it and it did not fail.
// A step before Julian Day 0 is not cast.
func (m Model) prefetchSnapshot() []prefetchCand {
	s := m.pre.step
	if s == nil {
		return nil
	}
	if q, _, ok := m.textWanted(); !ok || !q.readsNow() {
		return nil
	}
	years, months, days, dur := stepDelta(s.unit, s.by)
	to := question.StepMoment(m.sit.Target(), m.sit.Place(), years, months, days, dur)
	if question.TooEarly(to) {
		return nil
	}
	hyp := m
	hyp.sit = sitting.Apply(m.sit, sitting.StepTime{Unit: s.unit, By: s.by, To: to})
	q, run, ok := hyp.textWanted()
	if !ok || q.unresolved != "" || m.mem.has(q) || slices.Contains(m.pre.failed, q) {
		return nil
	}
	return []prefetchCand{{q: q, run: run}}
}

// prefetchNext starts the next cast of the snapshot the memory still lacks.
func (m Model) prefetchNext() (Model, tea.Cmd) {
	for len(m.pre.queue) > 0 {
		c := m.pre.queue[0]
		m.pre.queue = m.pre.queue[1:]
		if m.mem.has(c.q) || slices.Contains(m.pre.failed, c.q) {
			continue
		}
		run, clock := c.run, c.q.clock
		m.pre.row.Want(prefetchAsk{q: c.q, seq: m.pre.seq}, func(ctx context.Context) (chartFrame, error) {
			return run(astrolog.WithClock(ctx, clock))
		})
		m.pre.out = true
		return m.keepListening()
	}
	return m, nil
}

// onPrefetched files a cast in the memory, silently, and starts the next. A
// cast of an older period does nothing; a failed one is left alone.
func (m Model) onPrefetched(msg prefetchMsg) (Model, tea.Cmd) {
	if msg.ask.seq != m.pre.seq || !m.pre.out {
		return m, nil
	}
	m.pre.out = false
	m.givenUp.forgetRun(msg.f.crossRun)
	m = m.remembered(textMsg{res: msg.f, err: msg.err, q: msg.ask.q})
	if !m.mem.has(msg.ask.q) {
		m.pre.failed = append(slices.Clone(m.pre.failed), msg.ask.q)
	}
	if waiting(m.st) || m.prefetchRefused() {
		m.pre.queue = nil
		return m, nil
	}
	return m.prefetchNext()
}
