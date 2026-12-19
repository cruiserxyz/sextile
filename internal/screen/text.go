package screen

import (
	"context"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/ask"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
)

// The chart's text: Bodies (and Aspects, once built) draw one surface of the
// statechart, asked through the engine's text row. One answer carries the
// positions and the aspects together, so the surface lands whole (decision
// 0025).

const surfaceText state.Surface = "text"

// textDebounce is the rest before a burst's trailing run (the old screen's
// 50 ms).
const textDebounce = 50 * time.Millisecond

// floatingChart names the floating chart on the text surface's landings.
const floatingChart = "~ Now"

// textQuestion is what the text row asks: the chart under the cursor, alone
// or in the comparison the scene makes. chart names
// it (slotIdentity, Now as floatingChart); at and place are its moment, in
// whole Unix seconds as every call sends it, and its place, Now's being the
// sitting's target; label and record what its reports print and the file it
// is cast from; lens the lens it is cast under; under the sitting it was asked
// in. While comparing, set, pair and pairSets are the scene's comparisonSig.
// nowAt is Now's target whenever the question reads it (Now alone, or any
// comparison), the moment its frame commits; zero for an open chart alone.
type textQuestion struct {
	chart    string
	anchored bool
	at       int64
	place    location.PlaceInfo
	label    store.ReportLabel
	record   string
	lens     string
	under    uint64
	// unresolved names the chart file with no house system yet, when the scene
	// needs one: nothing is cast for it.
	unresolved string
	// clock is the clock the question is made with: it pins every time the
	// calls print, so a question of another clock is another question.
	clock astrolog.Clock

	comparing           bool
	set, pair, pairSets string
	nowAt               state.Instant
	// of is what the answer is of, by identity: the chart, or the cursor's
	// chart in its comparison (comparisonOf). An older frame is drawn under a
	// failure of the same of only, so no rows stand under another's name.
	of string
}

// textWanted is the question the text row owes now: the chart under the
// Chart panel's cursor, and how to cast it, alone or in its comparison. false
// before the charts are set up.
func (m Model) textWanted() (textQuestion, ask.Run[chartFrame], bool) {
	slot := m.cursorSlot()
	if slot == nil {
		return textQuestion{}, nil, false
	}
	own := m.sit.OwnLens(slot)
	q := textQuestion{lens: lensKey(own), under: m.sit.ID(), clock: m.clock().Clock()}
	now, place := m.sit.Target(), m.sit.Place()
	q.chart, q.at, q.place, q.nowAt = floatingChart, now.Unix(), place, state.InstantOf(now)
	if !slot.Floating {
		q.chart, q.anchored = slotIdentity(slot), true
		q.at, q.place, q.label, q.record, q.nowAt = slot.Time.Unix(), slot.Location, slot.Chart.Label, slot.Chart.Record, state.Instant{}
	}
	sc := m.sit.Scene()
	q.of = q.chart
	if sc.Comparing {
		q.of = comparisonOf(sc)
	}
	if file, why, bad := m.sit.Unresolved(sc); bad {
		// nothing is cast: it reads no time and no place, and is of the file
		// alone, so no rows cast before stand under its failure
		q.unresolved, q.of = file, file
		q.at, q.place, q.nowAt = 0, location.PlaceInfo{}, state.Instant{}
		return q, func(context.Context) (chartFrame, error) {
			return chartFrame{}, &unresolvedHouses{file: file, why: why}
		}, true
	}
	if sc.Comparing {
		// A comparison without Now reads no moment of Now: a step asks it
		// nothing (decision 0122).
		q.comparing, q.nowAt = true, state.Instant{}
		if sc.ShowsNow() {
			q.nowAt = state.InstantOf(now)
		}
		q.set, q.pair, q.pairSets = m.comparisonSig(sc)
		frame, focus, plan := m.overlayInputs(sc, now)
		q.lens = plan.lensKey()
		focusedNatal, cast := !sc.Cursor.Floating, castScene{comparing: true, focus: sc.Focus, count: len(sc.Shown), of: q.of}
		if sc.Pair != nil {
			cast.pair = comparisonWords(slotCaption(sc.Pair.Left), slotCaption(sc.Pair.Right))
		}
		return q, func(ctx context.Context) (chartFrame, error) {
			f := &resultFetcher{cache: plan.cache, hold: plan.hold, gen: plan.gen, run: plan.hold.newRun()}
			fr, err := overlayFrame(f, ctx, frame, focus, now, place, focusedNatal, plan.lenses.frame, plan)
			fr.fresh, fr.cast, fr.crossRun = f.fresh, cast, f.drew
			return fr, err
		}, true
	}
	alone := castScene{count: 1, of: q.of}
	if slot.Floating {
		return q, func(ctx context.Context) (chartFrame, error) {
			r, err := question.FirstCallTransits(ctx, nil, now, place, own)
			return chartFrame{Result: r, cast: alone, casts: castsOf(floatingKey(now, place), own, r, err)}, err
		}, true
	}
	chart := store.AnchorChart{When: slot.Time, Place: slot.Location, Label: slot.Chart.Label, Record: slot.Chart.Record}
	return q, func(ctx context.Context) (chartFrame, error) {
		r, err := question.FirstCallNatalPositions(ctx, nil, chart, own)
		return chartFrame{Result: r, cast: alone, casts: castsOf(anchoredKey(chart), own, r, err)}, err
	}, true
}

// askText asks the text row for the chart under the cursor when its question
// changed, and makes the surface wait for it.
// Another chart, another comparison or another pair is a new identity: the run
// out for the one left is cancelled and its answer fenced. Now at another
// moment is the same question asked again: a frame on its way still leads,
// dimmed.
//
// A question the memory holds is not asked: its frame lands at once, in this
// Update, as the answer of a run would (text_memory.go). A question asked of
// Astrolog ends the prefetch's idle period first (text_prefetch.go).
//
// A question that does not read Now draws no frame of Now, so nothing will
// land to commit Now's moment: it commits here, at the target, and Now's row
// and the Timeline move with the key.
func (m Model) askText() Model {
	q, run, ok := m.textWanted()
	if ok && !q.readsNow() {
		m = m.nowUndrawn()
	}
	if !ok || (m.textAsked && q == m.textAsk) {
		return m
	}
	m = m.chartsChecked()
	if m.textAsked {
		if f, mem, hit := m.mem.use(q); hit {
			m.mem, m.textAsk = mem, q
			return m.adoptText(q, f)
		}
	}
	m = m.stopPrefetch()
	was := m.textAsk
	was.at, was.nowAt = q.at, q.nowAt
	identity := !m.textAsked || q.anchored && !q.comparing || was != q
	want := m.text.Want
	if identity {
		want = m.text.Identity
	}
	w := want(q, func(ctx context.Context) (chartFrame, error) { return run(astrolog.WithClock(ctx, q.clock)) })
	m.textAsk, m.textAsked = q, true
	if q.unresolved != "" {
		m.textFrame = nil // Now's date moves from here on, and these rows do not
	}
	m.st, _ = state.Step(m.st, state.Want{Surface: surfaceText, W: w, Identity: identity})
	return m
}

type textRow = ask.Row[textQuestion, chartFrame, tea.Msg]

// textMsg is an answer of the text row that counts, with the question it
// answers. anchored says it was cast for an anchored chart under the cursor,
// not Now.
type textMsg struct {
	answer   state.Answer
	res      chartFrame
	err      error
	anchored bool
	q        textQuestion
}

// readsNow says the question reads Now, at nowAt: Now alone, or a comparison
// with Now among its charts.
// The zero instant is no moment.
func (q textQuestion) readsNow() bool { return q.nowAt.IsSet() }

// newStatechart is the screen's regions at start: the text surface, shown
// by Bodies, its cursor landing by decision 0039; Details' report, which
// Details shows as its active tab says (reask); and each feature's tab
// surface, shown by its panel, with the same anchors unless it declares its
// own.
func newStatechart(features []door.Feature) state.State {
	anchors := []state.Anchor{state.AnchorRemembered, state.AnchorSame, state.AnchorClamped}
	surfaces := map[state.Surface][]state.Anchor{surfaceText: anchors, surfaceReport: anchors, state.WheelSurface: nil, surfaceAspects: nil}
	shows := map[state.Panel]state.Surface{state.PanelBodies: surfaceText}
	for _, f := range features {
		if f.Tab != nil {
			surfaces[f.Tab.Surface] = anchors
			if f.Tab.Anchors != nil {
				surfaces[f.Tab.Surface] = f.Tab.Anchors
			}
			if f.Tab.Panel != state.PanelDetails {
				shows[f.Tab.Panel] = f.Tab.Surface
			}
		}
	}
	return state.New(surfaces, shows)
}

// newEngine is the screen's ask engine, run by run (nil: goroutines and
// timers), with its text row: polite, the first frame of a burst at once, at
// the door's first rank.
func newEngine(run ask.Runner) (*ask.Engine[tea.Msg], *textRow) {
	e := ask.NewRun[tea.Msg](run)
	e.Stamp(func(msg tea.Msg, a ask.Action, ticket uint64) tea.Msg {
		return actedMsg{msg: msg, act: a, ticket: ticket}
	})
	e.Mint(startTitle)
	r := ask.NewRow(e, ask.Config{Policy: ask.Polite, Debounce: textDebounce, Leading: true, Priority: astrolog.PriorityText, Name: "text", Surface: surfaceText},
		func(l ask.Landing[textQuestion, chartFrame]) tea.Msg {
			a := l.Answer(surfaceText)
			q := l.Attempt.Question
			a.Items, a.NowRow, a.Chart, a.Of = bodyItems(l.Value.Result), -1, q.chart, q.of
			return textMsg{answer: a, res: l.Value, err: l.Err, anchored: q.anchored, q: q}
		})
	return e, r
}

// bodyItems are Bodies' rows by identity, in the order drawn.
func bodyItems(r question.Result) []string {
	n := panel.BodyRowCount(r.Positions, r.Cusps)
	items := make([]string, 0, n)
	for i := range n {
		o, _ := panel.ObjectAtCursor(r.Positions, r.Cusps, i)
		items = append(items, fmt.Sprintf("%d %s", o.Number, o.Name))
	}
	return items
}

// engineEndMsg is a reader's report that the engine is closed and holds
// nothing more.
type engineEndMsg struct{}

// engineClosedMsg says the engine has closed: every run has ended.
type engineClosedMsg struct{}

// nextAnswer waits for the engine's next answer that counts, or reports that
// it has ended.
func nextAnswer(e *ask.Engine[tea.Msg]) tea.Cmd {
	return nextAnswerUntil(e, context.Background())
}

// readerStoppedMsg is a reader's report that it was stopped: nothing was owed
// any more, so no answer was coming.
type readerStoppedMsg struct{}

// nextAnswerUntil is nextAnswer that stops when ctx does.
func nextAnswerUntil(e *ask.Engine[tea.Msg], ctx context.Context) tea.Cmd {
	return func() tea.Msg {
		msg, ok := e.Next(ctx)
		switch {
		case ok:
			return msg
		case ctx.Err() != nil:
			return readerStoppedMsg{}
		}
		return engineEndMsg{}
	}
}

// listen starts one reader of the engine's answers and counts it: each reader
// reports once, with an answer or the end, so quit knows when none is out.
func (m Model) listen() (Model, tea.Cmd) {
	m.readers++
	ctx, stop := context.WithCancel(context.Background())
	m.stopReader = stop
	return m, nextAnswerUntil(m.eng, ctx)
}

// releaseReader stops the reader out once nothing is owed any more (a want
// withdrawn): no answer would ever come for it, and a command that never
// returns is a command left running.
func (m Model) releaseReader() Model {
	if m.stopReader != nil && !waiting(m.st) && m.eng.Pending() == 0 {
		m.stopReader()
	}
	return m
}

// onText applies an answer of the text row as one transaction (decision
// 0041): the statechart decides whether it still counts, against the state
// now, and that one decision gates everything it carries: the frame Bodies
// draws, its casts for the memory, the end of the start, for a frame with Now
// under the cursor the sitting's first chart, and for a frame that read Now
// Now's committed moment, the one it was asked for (a leading frame of a burst
// commits its own moment, and a chart cast alone moves nothing).
func (m Model) onText(msg textMsg) Model {
	// What Bodies lists is the text surface's answer a feature reads.
	m, out := m.take(msg.answer, msg.res.Result)
	switch out {
	case state.OutcomeLanded:
		res := msg.res
		m.textFrame = &res
		m.givenUp.forgetRun(res.crossRun)
		m = m.saidExpressionsOff(res.crossWithheld, door.GroupAspects, panel.PairExpressionsOffLog)
		m = m.landColumns(res).commitCasts(res.casts)
		m.st, _ = state.Step(m.st, state.StartDone{OK: true})
		m = m.momentLanded(msg).remembered(msg)
		m = m.askStations(msg.q, res.Positions).askVoid(msg.q)
	case state.OutcomeLeading:
		res := msg.res
		m.textFrame = &res
		m.givenUp.forgetRun(res.crossRun)
		m = m.saidExpressionsOff(res.crossWithheld, door.GroupAspects, panel.PairExpressionsOffLog)
		m = m.landColumns(res).commitCasts(res.casts)
		m = m.momentLanded(msg).remembered(msg)
	case state.OutcomeFailed:
		m.givenUp.forgetRun(msg.res.crossRun)
		m = m.sayError(door.GroupAstrolog, m.captionOf(msg.answer.Chart)+" was not cast, "+failureReason(msg.err, answerFallback))
		if m.st.Surfaces()[surfaceReport].Content.Want == staleWant {
			// the report waited for this chart text: it fails with it, and
			// does not come back in the old clock
			m.st, _ = state.Step(m.st, state.Answer{Surface: surfaceReport, W: staleWant})
		}
	}
	return m
}

// momentLanded commits the moment of an accepted frame that read Now.
func (m Model) momentLanded(msg textMsg) Model {
	if msg.q.readsNow() {
		m.sit = sitting.Apply(m.sit, sitting.MomentLanded{At: msg.q.nowAt.Time()})
	}
	return m
}

// nowUndrawn commits Now's target as its moment when no frame of Now is
// drawn: the moment then names no cast, and there is none to wait for.
func (m Model) nowUndrawn() Model {
	if at := m.sit.Target(); !at.IsZero() && !at.Equal(m.sit.Moment()) {
		m.sit = sitting.Apply(m.sit, sitting.MomentLanded{At: at})
	}
	return m
}

// unresolvedHouses is the failure of a cast for a chart that has no house
// system yet: its chart file could not be read. No guess is made and Astrolog
// is not asked.
type unresolvedHouses struct{ file, why string }

func (e *unresolvedHouses) Error() string {
	return "the house system in " + e.file + " could not be read"
}

// saidExpressionsOff puts line, the Log's one line about Astrolog's
// expressions being off, when an answer had to withhold something for it.
func (m Model) saidExpressionsOff(off bool, g door.Group, line string) Model {
	if !off {
		return m
	}
	return m.sayOnce(g, line)
}
