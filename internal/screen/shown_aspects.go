package screen

import (
	"context"
	"sync"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/astrologstyle"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/ask"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// A chart that shows only its marked planets draws the Aspects list of those
// planets (the old screen's withSelectedAspects): one more call, the cursor
// chart alone under its shown planets, asked through a surface of its own. A
// mark changes only that list on screen, so only that list asks (decision
// 0122): the chart text keeps its frame and Bodies keeps its rows and keys
// while the list is on its way.

// surfaceAspects is the cursor chart's Aspects list while it shows only its
// marked planets.
const surfaceAspects state.Surface = "aspects"

// shownAspectsQuestion is what the row asks: the chart text's question (the
// chart, its moment and place, its lens, the clock and the sitting), the
// narrowed lens, and the open charts it is cast beside (chartsOf): all an
// answer depends on, so the memory keys by it.
type shownAspectsQuestion struct {
	text   textQuestion
	shown  string
	charts string
}

// shownAspectsAnswer is the narrowed list: the own tab's aspects, their
// styles, the printed report Details shows for Aspects, and the calls made.
type shownAspectsAnswer struct {
	aspects []aspect.Aspect
	styles  astrologstyle.Aspects
	report  string
	colour  string // report in Astrolog's colours
	calls   []string
	source  string // the call the aspects were read from
}

type shownAspectsRow = ask.Row[shownAspectsQuestion, shownAspectsAnswer, tea.Msg]

// shownAspectsMsg is an answer of the row.
type shownAspectsMsg struct {
	answer state.Answer
	value  shownAspectsAnswer
	err    error
}

func newShownAspectsRow(e *ask.Engine[tea.Msg]) *shownAspectsRow {
	return ask.NewRow(e, ask.Config{Policy: ask.Polite, Debounce: textDebounce, Leading: true, Priority: astrolog.PriorityText, Name: "shown aspects", Surface: surfaceAspects},
		func(l ask.Landing[shownAspectsQuestion, shownAspectsAnswer]) tea.Msg {
			return shownAspectsMsg{answer: l.Answer(surfaceAspects), value: l.Value, err: l.Err}
		})
}

// shownAspectsLens is own narrowed to the cursor chart's shown planets, the
// lens its Aspects list is cast under; nil while it has no marks.
func (m Model) shownAspectsLens(own question.Lens) *question.Lens {
	own.Objects = m.sit.ShownObjects(m.sit.Cursor(), own.Objects)
	if len(own.Objects.Only) == 0 {
		return nil
	}
	return &own
}

// shownAspectsWanted is the narrowed list the screen owes now and how to ask
// for it; false while the cursor chart shows all its planets, or the chart
// text has nothing to ask.
func (m Model) shownAspectsWanted() (shownAspectsQuestion, ask.Run[shownAspectsAnswer], bool) {
	tq, _, ok := m.textWanted()
	cur := m.cursorSlot()
	if !ok || tq.unresolved != "" || cur == nil {
		return shownAspectsQuestion{}, nil, false
	}
	shown := m.shownAspectsLens(m.sit.OwnLens(cur))
	if shown == nil {
		return shownAspectsQuestion{}, nil, false
	}
	now, place := m.sit.Target(), m.sit.Place()
	// The list is the cursor's chart under its shown lens alone: the pair,
	// the comparison and the text's own lens are not in it, so another pair
	// tab asks it nothing.
	tq.comparing, tq.set, tq.pair, tq.pairSets, tq.lens, tq.of, tq.nowAt = false, "", "", "", "", "", state.Instant{}
	if cur.Floating {
		tq.nowAt = state.InstantOf(now)
	}
	q, l, clock := shownAspectsQuestion{text: tq, shown: lensKey(*shown), charts: chartsOf(m.sit)}, *shown, tq.clock
	var chart store.AnchorChart
	if !cur.Floating {
		chart = anchorOf(cur)
	}
	floating, mem := cur.Floating, m.shownAspectsMem
	return q, func(ctx context.Context) (shownAspectsAnswer, error) {
		// an answer from memory lands as a cast one does, through the
		// row's hand-in, so a question fenced meanwhile drops it
		if a, ok := mem.get(q); ok {
			return a, nil
		}
		ctx = astrolog.WithClock(ctx, clock)
		var r question.Result
		var err error
		if floating {
			r, err = question.FirstCallTransits(ctx, nil, now, place, l)
		} else {
			r, err = question.FirstCallNatalPositions(ctx, nil, chart, l)
		}
		if err != nil {
			return shownAspectsAnswer{}, err
		}
		a := shownAspectsAnswer{aspects: r.Aspects, styles: r.AspectStyles, report: r.AspectsReport, colour: r.AspectsColour, calls: r.Calls, source: r.AspectsSource}
		mem.put(q, a)
		return a, nil
	}, true
}

// shownAspectsMemory keeps the narrowed lists asked: marks taken back to a set
// asked before draw its list again without a call, as the old screen's. It is
// emptied by the chart text memory's rule (forgetMemory); a list that failed
// is not kept.
type shownAspectsMemory struct {
	mu   sync.Mutex
	keep map[shownAspectsQuestion]shownAspectsAnswer
}

func (r *shownAspectsMemory) get(q shownAspectsQuestion) (shownAspectsAnswer, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	a, ok := r.keep[q]
	return a, ok
}

func (r *shownAspectsMemory) put(q shownAspectsQuestion, a shownAspectsAnswer) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.keep == nil || len(r.keep) >= reportMemorySize {
		r.keep = map[shownAspectsQuestion]shownAspectsAnswer{}
	}
	r.keep[q] = a
}

// askShownAspects asks the narrowed list when its question changed, and makes
// the surface wait for it. With no list owed, an answer on its way is not
// waited for.
func (m Model) askShownAspects() Model {
	q, run, ok := m.shownAspectsWanted()
	if !ok {
		if m.shownAspectsAsked {
			m.shownAspects.Fence()
			if m.st.Surfaces()[surfaceAspects].Content.Kind == state.Waiting {
				m.st, _ = state.Step(m.st, state.Withdraw{Surface: surfaceAspects})
			}
			m.shownAspectsAsked = false
		}
		return m
	}
	if m.shownAspectsAsked && q == m.shownAspectsAsk {
		return m
	}
	// A new list waits while the chart text is on its way: the chart, or the
	// pair the marks recast, is drawn first and its list after it, in the old
	// screen's order; a text asked and not yet sent, at a restore, waits too.
	// A text that failed holds nothing back.
	if k := m.st.Surfaces()[surfaceText].Content.Kind; k == state.Waiting || (k == state.Empty && m.textAsked) {
		return m
	}
	// Now at another moment is the same list asked again; another chart or
	// other marks are a new identity.
	was := m.shownAspectsAsk
	was.text.at, was.text.nowAt = q.text.at, q.text.nowAt
	identity := !m.shownAspectsAsked || was != q
	want := m.shownAspects.Want
	if identity {
		want = m.shownAspects.Identity
	}
	w := want(q, run)
	m.shownAspectsAsk, m.shownAspectsAsked = q, true
	m.st, _ = state.Step(m.st, state.Want{Surface: surfaceAspects, W: w, Identity: identity})
	return m
}

// onShownAspects takes an answer of the row.
func (m Model) onShownAspects(msg shownAspectsMsg) Model {
	m, out := m.take(msg.answer, msg.value)
	if out == state.OutcomeFailed {
		m = m.sayError(door.GroupAspects, "the marked planets' aspects were not read, "+failureReason(msg.err, answerFallback))
	}
	return m
}

// failedAspectsLine is what Aspects, and its Details, say in place of a
// narrowed list that could not be read.
const failedAspectsLine = "Couldn't read the marked planets' aspects."

// narrowed says the Aspects tab shown reads the narrowed list: the cursor
// chart shows only its marked planets. A pair's tab is held back with it while
// the list is on its way, and not by a list that failed, which is not in it.
func (m Model) narrowed() bool {
	return m.shownAspectsAsked &&
		(state.LookOf(m.st, surfaceAspects) != state.LookError || !isAspectsPairTab(m.aspectsStrip().activeID()))
}

// shownAspectsFailed says the list the Aspects tab shows could not be read.
// While the chart text is on its way the list is asked again after it, so it
// is waited for.
func (m Model) shownAspectsFailed() bool {
	return m.narrowed() && m.drawnFrame() != nil && state.LookOf(m.st, surfaceAspects) == state.LookError &&
		m.st.Surfaces()[surfaceText].Content.Kind != state.Waiting
}

// aspectsBright says the Aspects list is drawn bright: the chart text is, and
// the narrowed list when the chart shows only its marked planets.
func (m Model) aspectsBright() bool {
	return state.LookOf(m.st, surfaceText) == state.LookBright &&
		(!m.narrowed() || state.LookOf(m.st, surfaceAspects) == state.LookBright)
}

// aspectsFrame is the frame the Aspects list is read from: the drawn frame,
// its own tab's list the narrowed one while the cursor chart shows only its
// marked planets; nil while that list is not drawn yet, so a list of planets
// the chart does not show is never drawn. The one reading of the Aspects
// list.
func (m Model) aspectsFrame() *chartFrame {
	f := m.drawnFrame()
	if f == nil || !m.narrowed() {
		return f
	}
	switch state.LookOf(m.st, surfaceAspects) {
	case state.LookBright, state.LookDimmed:
	default:
		return nil
	}
	a, ok := m.answered[surfaceAspects].value.(shownAspectsAnswer)
	if !ok {
		return nil
	}
	g := *f
	g.Aspects, g.AspectStyles, g.AspectsReport, g.AspectsColour, g.AspectsSource = a.aspects, a.styles, a.report, a.colour, a.source
	return &g
}
