package screen

import (
	"context"
	"errors"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/ask"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// The Moon's lane in Bodies: v/c while the Moon is void
// of course at the moment of the chart under the cursor, nothing when it is
// not, a faint dot while the answer is on its way and a question mark when it
// failed. The answer is the void owner's (question.AskVoidAt) over the months
// the screen holds (voidHold, shared with the Timeline): it is asked once
// a frame has landed and taken only for the frame it was asked for.

// voidAsk is the question of the frame q: is the Moon void at its moment.
type voidAsk struct {
	q textQuestion
}

type voidMsg struct {
	ask voidAsk
	ans question.VoidAnswer
	err error
}

type voidRow = ask.Row[voidAsk, question.VoidAnswer, tea.Msg]

// moonVoid is the lane's state: the question last asked and its answer.
type moonVoid struct {
	asked  voidAsk
	out    bool // asked, not answered
	ans    question.VoidAnswer
	failed bool
	why    string // why it failed, "" when the Log has said it
}

func newVoidRow(e *ask.Engine[tea.Msg]) *voidRow {
	return ask.NewRow(e, ask.Config{Policy: ask.Hard, Priority: astrolog.PriorityText, Name: "moon void"},
		func(l ask.Landing[voidAsk, question.VoidAnswer]) tea.Msg {
			return voidMsg{ask: l.Attempt.Question, ans: l.Value, err: l.Err}
		})
}

// errNotHeld is voidHold.only's answer for a month the screen does not hold.
var errNotHeld = errors.New("screen: the void month is not held")

// voidFrameOf is the frame every month of the void search shares for lens,
// in the clock of q.
func voidFrameOf(q textQuestion, lens question.Lens) question.VoidFrame {
	return question.VoidFrame{Houses: lens.Houses, Zodiac: lens.Zodiac, Clock: q.clock,
		Registry: lens.Registry, AspectRegistry: lens.AspectRegistry}
}

// askVoid asks whether the Moon is void at the moment of the frame of q that
// has just landed, for the chart under the cursor. With a popup over the
// screen (Keybindings aside) the ask is owed instead.
func (m Model) askVoid(q textQuestion) Model {
	slot := m.cursorSlot()
	// one ask per frame; a failed one is not asked again
	if slot == nil || m.voidRow == nil || m.opt.NoLane || m.void.asked == (voidAsk{q: q}) {
		return m
	}
	if !m.running() {
		m.voidOwed = &q
		return m
	}
	m.voidOwed = nil
	at, place := slot.Time, slot.Location
	if !q.anchored {
		at, place = q.nowAt.Time(), m.sit.Place()
	}
	zone, err := time.LoadLocation(place.TZ)
	if err != nil {
		m.void = moonVoid{asked: voidAsk{q: q}, failed: true, why: failureReason(err, answerFallback)}
		return m
	}
	frame := voidFrameOf(q, m.sit.MonthsLens())
	if ans, err := question.AskVoidAt(context.Background(), at, zone, frame, m.voids.only); err == nil {
		// the months it needs are held: answered now, nothing asked
		m.void = moonVoid{asked: voidAsk{q: q}, ans: ans}
		return m
	}
	m.void = moonVoid{asked: voidAsk{q: q}, out: true}
	hold := m.voids
	m.voidRow.Identity(voidAsk{q: q}, func(ctx context.Context) (question.VoidAnswer, error) {
		return question.AskVoidAt(astrolog.WithClock(ctx, q.clock), at, zone, frame, hold.searcher)
	})
	return m
}

// askOwedVoid asks the void owed for the frame still shown, once nothing is
// over the screen: the act that closes the last popup asks it (reask).
func (m Model) askOwedVoid() Model {
	if m.voidOwed == nil || !m.running() {
		return m
	}
	q := *m.voidOwed
	if q != m.textAsk || m.st.Surfaces()[surfaceText].Content.Kind != state.Landed {
		return m
	}
	return m.askVoid(q)
}

// onVoid takes an answer for the question last asked.
func (m Model) onVoid(msg voidMsg) Model {
	if msg.ask != m.void.asked {
		return m
	}
	m.void.out = false
	m.void.ans, m.void.failed = msg.ans, msg.err != nil
	off := errors.Is(msg.err, astrolog.ErrExpressionsOff)
	if msg.err != nil && !off {
		m.void.why = failureReason(msg.err, answerFallback)
	}
	return m.saidExpressionsOff(off, door.GroupMoon, panel.MoonExpressionsOffLog)
}

// voidDecided says the Moon's lane draws a decided word, void or not, for
// the frame Bodies draws.
func (m Model) voidDecided() bool {
	return m.void.asked.q == m.textAsk && !m.void.out && !m.void.failed &&
		(m.void.ans.State == question.VoidYes || m.void.ans.State == question.VoidNo)
}

// moonRowDrawn says Bodies draws a row for the Moon in f, where its lane's
// word stands.
func (m Model) moonRowDrawn(f *chartFrame) bool {
	moon, ok := m.sit.Lens().Registry.ByName("Moon")
	return ok && f != nil && slices.ContainsFunc(f.Positions, func(p aspect.Position) bool { return p.Object.Number == moon.Number })
}

// moonLane is the Moon's lane for the frame Bodies draws; nil with no Moon in
// the registry or no frame.
func (m Model) moonLane() map[int]string {
	moon, ok := m.sit.Lens().Registry.ByName("Moon")
	if !ok || m.textFrame == nil {
		return nil
	}
	word := panel.MoonLanePending
	switch {
	case m.void.asked.q != m.textAsk || m.void.out:
	case m.void.failed:
		word = panel.MoonLaneFailed
	case m.void.ans.State == question.VoidYes:
		word = panel.MoonLaneVoid
	case m.void.ans.State == question.VoidNo:
		word = panel.MoonLaneNone
	}
	return map[int]string{moon.Number: word}
}
