package screen

import (
	"context"
	"errors"
	"fmt"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/ui/drawn"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/astrologstyle"
	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// The text row's answer and the comparison's cast: one run casts the whole
// scene, and its answer
// carries the scene it was cast for, so a frame drawn while the next one is on
// its way is drawn as it was cast.

// chartFrame is one answer of the text row. Its Result is the chart under the
// cursor: the positions Bodies lists, their styles and cusps, the chart's own
// aspects, and every Astrolog command of the run, in the order they ran.
// While comparing it also carries the active pair's cross list, the base's
// positions and cusps (the house frame), and one column per shown chart.
type chartFrame struct {
	question.Result
	// cross is the active pair's cross list; zero on the chart's own tab.
	// crossSynastry says the pair is two open charts (-r0), whose
	// applying/separating verdict is not shown.
	cross         question.OverlayAspects
	crossSynastry bool
	// crossRun is the run whose cross list the frame drew, 0 for none: taking
	// the frame in takes that list out of the hold (castHold.forgetRun).
	crossRun uint64
	// crossWithheld says the pair's filter could not run because Astrolog's
	// settings file turns its expressions off (astrolog.ErrExpressionsOff):
	// the frame keeps its casts, and cross is empty without being an answer.
	crossWithheld bool
	// natalPositions and natalCusps are the base's, while the cursor is not
	// the frame: Bodies places each body in the base's houses beside its own.
	natalPositions []aspect.Position
	natalCusps     aspect.Cusps
	// framedPositions are the cursor chart's bodies as the base's zodiac
	// places them, when its own is another; nil places them as cast.
	framedPositions []aspect.Position
	// framedStyles are Astrolog's colours for framedPositions (their signs),
	// beside them.
	framedStyles astrologstyle.Bodies
	// columns are one per shown chart, cast for columnsFor.
	columns    []panel.BodyColumn
	columnsFor columnsFor
	// fresh is what this run cast, for the memory (resultCache).
	fresh resultCache
	// cast is the scene the frame was cast for.
	cast castScene
	// casts are what Astrolog reported for each chart this run cast, for the
	// rows' tags (castFact).
	casts []castFact
}

// castScene is what a frame holds of its own scene: whether it compared, the
// cursor's column, how many charts it showed, and what it is of.
type castScene struct {
	comparing    bool
	focus, count int
	// of is what the frame is of (textQuestion.of), and pair its pair in
	// words, "" with none open.
	of, pair string
}

// shownCount is how many charts Bodies shows side by side (at least one): the
// drawn frame's own, else the scene's.
func (m Model) shownCount() int {
	if f := m.drawnFrame(); f != nil {
		return max(f.cast.count, 1)
	}
	return max(len(m.sit.Scene().Shown), 1)
}

// drawnFrame is the frame Bodies draws, bright or dimmed; nil while it draws
// none. A failed chart keeps its own older frame, dimmed (state.FailedKeeps).
func (m Model) drawnFrame() *chartFrame {
	switch look := state.LookOf(m.st, surfaceText); {
	case m.textFrame == nil:
		return nil
	case look == state.LookBright || look == state.LookDimmed:
		return m.textFrame
	case look == state.LookError && state.FailedKeeps(m.st, surfaceText):
		return m.textFrame
	}
	return nil
}

// inPlaceOfRows is what Bodies and Aspects say while they have no rows to
// draw, fitted to the inner width w: that the chart under the cursor could
// not be cast, when no older frame of it is kept; why the ready screen has no
// charts (bareReason); else that it waits, for the start or for an answer.
func (m Model) inPlaceOfRows(w int, cfg Config) drawn.Body {
	switch {
	case state.LookOf(m.st, surfaceText) == state.LookError && m.drawnFrame() == nil:
		return drawn.Says(drawn.Failed, ansi.Wordwrap("Couldn't cast "+m.chartCaption()+".", max(w, 1), ""), cfg)
	case m.st.Bare() != "":
		return m.bareReason(w, cfg)
	case m.st.Start() != state.Ready:
		return drawn.Waits(drawn.Starting, cfg)
	}
	return drawn.Waits(drawn.Waiting, cfg)
}

// bareReason is why the ready screen has no charts (state.Bare).
func (m Model) bareReason(w int, cfg Config) drawn.Body {
	return drawn.Says(drawn.Reason, ansi.Wordwrap(m.st.Bare(), max(w, 1), ""), cfg)
}

// comparisonSig is what the scene adds to the text row's question beside the
// cursor's chart: the shown set in numeral order, each chart named by what its
// column is cast from and in (columnID, the key its own cast is held under),
// the active pair and the pair's body sets. Equal signatures cast the same
// comparison: whatever recasts a chart's column asks the comparison again.
// Now's moment is left to the question's nowAt, so a time step stays the same
// question asked again.
func (m Model) comparisonSig(sc sitting.Scene) (set, pair, pairSets string) {
	cols := m.shownColumns(sc, time.Time{})
	ids := make([]string, len(cols))
	for i, c := range cols {
		ids[i] = fmt.Sprintf("%s|%+v|%v|%v|%v|%v|%v", slotIdentity(sc.Shown[i]), c.key, c.houses, c.housesChosen, c.zodiac, c.zodiacChosen, c.nodes)
	}
	if sc.Pair != nil {
		pair = pairOf(sc)
		pairSets = m.pairBodiesOf(sc).key()
	}
	return strings.Join(ids, ";"), pair, pairSets
}

// pairOf is the open pair by identity, "" with none.
func pairOf(sc sitting.Scene) string {
	if sc.Pair == nil {
		return ""
	}
	return slotIdentity(sc.Pair.Left) + ">" + slotIdentity(sc.Pair.Right)
}

// comparisonOf is what a comparison's frame is of, each by identity: the
// cursor's chart, whose column has the focus, the charts shown, in order, and
// the open pair.
func comparisonOf(sc sitting.Scene) string {
	ids := make([]string, len(sc.Shown))
	for i, s := range sc.Shown {
		ids[i] = slotIdentity(s)
	}
	return fmt.Sprintf("%q in %q, %q", slotIdentity(sc.Cursor), ids, pairOf(sc))
}

// overlayPlan is what a comparison's run casts beyond the frame chart and the
// cursor's own.
type overlayPlan struct {
	// synastry, when non-zero, is the open chart on the pair's right side
	// (-r0); zero is Now on the right (-rt).
	synastry store.AnchorChart
	// crossLeft is the cross call's left chart, the base.
	crossLeft store.AnchorChart
	// houseFrame says the frame's positions and cusps ride along.
	houseFrame bool
	// noCross skips the cross call: the chart's own tab.
	noCross bool
	// shown asks for one column per shown chart; cache is the memory the run
	// starts from.
	shown columnsFor
	cache resultCache
	// hold is the latest cast of each chart any run made, in generation gen
	// (castHold).
	hold *castHold
	gen  uint64
	// pair, when set, is what the active pair's sets are made from.
	pair *pairAsk
	// lenses are the lenses each cast of the run is made in; nil casts every
	// chart in the lens overlayFrame is given.
	lenses *planLenses
}

// planLenses is the lens of each kind of cast a comparison makes: the frame
// chart and the comparison in the frame's, the cursor's Bodies in the
// cursor's, the sky in Now's own. The form of the Nodes and Lilith is the
// frame's in every one.
type planLenses struct{ frame, own, sky question.Lens }

// lensKey names every lens a comparison's run casts in, each shown column's
// included: a chart in another system is another question.
func (p overlayPlan) lensKey() string {
	var parts []string
	if p.lenses != nil {
		parts = append(parts, lensKey(p.lenses.frame), lensKey(p.lenses.own), lensKey(p.lenses.sky))
	}
	for _, c := range p.shown {
		parts = append(parts, fmt.Sprintf("%v/%v/%v/%v/%v", c.houses, c.housesChosen, c.zodiac, c.zodiacChosen, c.nodes))
	}
	return strings.Join(parts, ";")
}

// lensKey names a lens by what changes a cast.
func lensKey(l question.Lens) string {
	return fmt.Sprintf("%v|%v|%v|%v|%v|%v", l.Houses, l.HousesChosen, l.Zodiac, l.ZodiacChosen, l.Objects, l.Aspects)
}

// errPairBodiesUnknown is the failure of a pair with a mark whose sets cannot
// be made: the pair is not cast without them.
var errPairBodiesUnknown = errors.New("the bodies each chart shows are not known")

// overlayInputs is what a comparison's run is asked for, read from the scene:
// frame is the chart whose cast gives the house frame (the scene's frame; ①
// when that is Now), focus the cursor's own chart when it is another open
// chart, and the plan.
func (m Model) overlayInputs(sc sitting.Scene, now time.Time) (frame, focus store.AnchorChart, plan overlayPlan) {
	frame, frameSlot := anchorOf(sc.Frame), sc.Frame
	if sc.Frame.Floating {
		// Now on its own tab frames itself: the chart cast as the frame is ①,
		// unused but kept in the memory for the other tabs, so it is cast in
		// ①'s own lens, the one its column asks for.
		frame, frameSlot = anchorOf(sc.Baseline), sc.Baseline
	}
	// Only the form of the Nodes and Lilith comes from the base: every call of
	// the comparison is cast in it, the cursor's own too.
	nodes := m.sit.PairLens(sc).Objects.Nodes
	sky := sc.Slots.Floating()
	lenses := planLenses{frame: m.sit.OwnLens(frameSlot), own: m.sit.OwnLens(sc.Cursor), sky: m.sit.OwnLens(&sky)}
	lenses.frame.Objects.Nodes, lenses.own.Objects.Nodes, lenses.sky.Objects.Nodes = nodes, nodes, nodes
	plan.lenses = &lenses
	if sc.Cursor != sc.Frame && !sc.Cursor.Floating {
		focus = anchorOf(sc.Cursor)
	}
	plan.houseFrame = sc.Cursor != sc.Frame
	if sc.Pair == nil {
		plan.noCross = true
	} else {
		plan.crossLeft = anchorOf(sc.Pair.Left)
		if ask, ok := m.pairAskOf(sc); ok {
			plan.pair = &ask
		}
		if !sc.Pair.Right.Floating {
			plan.synastry = anchorOf(sc.Pair.Right)
		}
	}
	plan.shown, plan.cache = m.shownColumns(sc, now), m.results
	plan.hold, plan.gen = m.givenUp, m.givenUp.generation()
	return frame, focus, plan
}

// overlayFrame casts a comparison, in the old screen's order: the frame
// chart, the cursor's own chart when it is another open chart, Now (skipped
// for a pair of two open charts), the cross list (-rt for a chart and Now, -r0
// for two open charts), then the columns, every cast through f. Bodies lists
// the chart under the cursor; the base's houses ride along when the cursor is
// not the frame. Each chart is cast in its own lens: the frame chart and the
// comparison in the frame's, the cursor's Bodies in the cursor's, the sky in
// Now's own (plan.lenses; lens when it is nil), and each column in its own
// houses.
func overlayFrame(f *resultFetcher, ctx context.Context, chart, focus store.AnchorChart, now time.Time, place location.PlaceInfo, focusedNatal bool, lens question.Lens, plan overlayPlan) (chartFrame, error) {
	frameLens, ownLens, skyLens := lens, lens, lens
	if plan.lenses != nil {
		frameLens, ownLens, skyLens = plan.lenses.frame, plan.lenses.own, plan.lenses.sky
	}
	// Every cast says which objects it left out and why; the frame names each
	// once. Its commands are the casts' in the order they ran.
	var commands, calls, leftNames, leftLines []string
	note := func(r question.Result) {
		leftNames, leftLines = unionNames(leftNames, r.Unavailable), unionNames(leftLines, r.LeftOutLines)
	}
	natal, err := f.natal(ctx, chart, frameLens)
	if err != nil {
		return chartFrame{}, err
	}
	note(natal)
	commands, calls = append(commands, natal.Commands...), append(calls, natal.Calls...)
	own := natal
	if !focus.IsZero() {
		if own, err = f.natal(ctx, focus, ownLens); err != nil {
			return chartFrame{}, err
		}
		note(own)
		commands, calls = append(commands, own.Commands...), append(calls, own.Calls...)
	}
	// A pair of two open charts never reads Now: only a cursor on Now (its
	// Bodies) or a pair with Now (its -rt) needs it.
	var transit question.Result
	if (plan.synastry.IsZero() && !plan.noCross) || !focusedNatal {
		if transit, err = f.transit(ctx, now, place, skyLens); err != nil {
			return chartFrame{}, err
		}
		note(transit)
		commands, calls = append(commands, transit.Commands...), append(calls, transit.Calls...)
	}
	bodies := transit
	if focusedNatal {
		bodies = own
	}
	var cross question.OverlayAspects
	left := chart
	if !plan.crossLeft.IsZero() {
		left = plan.crossLeft
	}
	crossLens := frameLens
	if plan.pair != nil && !plan.noCross {
		// Each chart learns from its own cast which bodies it has no data for;
		// the pair's sets are made from the two answers.
		leftRes, rightRes := natal, transit
		if !anchoredKey(left).equal(anchoredKey(chart)) {
			if leftRes, err = f.natal(ctx, left, frameLens); err != nil {
				return chartFrame{}, err
			}
		}
		if !plan.synastry.IsZero() {
			if rightRes, err = f.natal(ctx, plan.synastry, frameLens); err != nil {
				return chartFrame{}, err
			}
		}
		note(leftRes)
		note(rightRes)
		sets := plan.pair.resolve(frameLens.Registry, leftRes.Unavailable, rightRes.Unavailable)
		if sets.pending {
			return chartFrame{}, errPairBodiesUnknown
		}
		crossLens = sets.lens(frameLens)
	}
	switch {
	case plan.noCross:
		// The chart's own tab: its own aspects only.
	case plan.synastry.IsZero():
		cross, err = f.cross(crossEntry{left: anchoredKey(left), right: floatingKey(now, place), lens: crossLens}, func() (question.OverlayAspects, error) {
			return question.OverlayCrossAspects(ctx, crossLens, left, now, place)
		})
	default:
		// Two open charts: Astrolog's plain relationship list, the cursor's
		// chart as chart 1, its rows turned back.
		cross, err = f.cross(crossEntry{left: anchoredKey(left), right: anchoredKey(plan.synastry), lens: crossLens}, func() (question.OverlayAspects, error) {
			return question.SynastryCrossAspects(ctx, crossLens, left, plan.synastry)
		})
	}
	commands = append(commands, cross.Commands...)
	crossWithheld := false
	if errors.Is(err, astrolog.ErrExpressionsOff) {
		// Only the pair's filter is in doubt, never the casts: the frame keeps
		// them, and the pair's rows are withheld rather than shown unfiltered.
		cross, err, crossWithheld = question.OverlayAspects{}, nil, true
	}
	if err != nil {
		return chartFrame{}, err
	}
	columns, columnCommands, columnCalls := f.columns(ctx, plan.shown, place, frameLens)
	commands, calls = append(commands, columnCommands...), append(calls, columnCalls...)
	out := chartFrame{Result: bodies, cross: cross, crossSynastry: !plan.synastry.IsZero(), crossWithheld: crossWithheld, columns: columns, columnsFor: plan.shown}
	if plan.houseFrame {
		out.natalPositions, out.natalCusps = natal.Positions, natal.Cusps
		// The placing is a comparison, so it is done in the frame's zodiac:
		// when the cursor chart's own zodiac is another, its bodies are cast
		// once more in the frame's and placed from there.
		moving := skyLens
		if focusedNatal {
			moving = ownLens
		}
		if moving.Zodiac != frameLens.Zodiac && (!focusedNatal || !focus.IsZero()) {
			moving = inPairZodiac(moving, frameLens)
			var framed question.Result
			if focusedNatal {
				framed, err = f.natal(ctx, focus, moving)
			} else {
				framed, err = f.transit(ctx, now, place, moving)
			}
			if err != nil {
				return chartFrame{}, err
			}
			note(framed)
			commands, calls = append(commands, framed.Commands...), append(calls, framed.Calls...)
			out.framedPositions, out.framedStyles = framed.Positions, framed.BodyStyles
		}
	}
	out.Commands, out.Unavailable, out.LeftOutLines = commands, leftNames, leftLines
	// The frame's calls are every cast it draws, the memory's included; the
	// comparison's are not among them (the large Log names it in words).
	out.Calls = calls
	for _, e := range f.fresh {
		out.casts = append(out.casts, castFact{key: e.key, asked: e.lens.Houses, used: e.res.HousesUsed})
	}
	return out, nil
}

// unionNames is a with the members of b it lacks added, in order.
func unionNames(a, b []string) []string {
	out := append([]string(nil), a...)
	for _, n := range b {
		found := false
		for _, have := range out {
			if have == n {
				found = true
				break
			}
		}
		if !found {
			out = append(out, n)
		}
	}
	return out
}

// landColumns takes in a drawn frame's casts: they join the memory, which is
// then held to the charts this frame showed; a column whose cast failed is
// said once.
func (m Model) landColumns(f chartFrame) Model {
	m.results = m.results.merged(f.fresh)
	if len(f.columnsFor) > 0 {
		m.results = m.results.pruned(f.columnsFor)
	}
	for _, c := range f.columns {
		if c.Err != nil {
			m = m.sayError(door.GroupAstrolog, c.Label+" was not cast, "+failureReason(c.Err, answerFallback))
		}
	}
	return m
}

// settleBodiesColStart records the comparing window for the cursor's column
// at the current width, so the next cursor move travels from it (old
// bodies_model.go): after a cursor move and a resize.
func (m Model) settleBodiesColStart() Model {
	sc := m.sit.Scene()
	if !sc.Comparing {
		return m
	}
	w := 0
	if lay := m.layout(); lay != nil {
		w = lay.rects[PanelBodies].w
	}
	room := panel.ColumnRoom(w-2, m.focused() == PanelBodies, false, m.style())
	col, _, _, _ := panel.ColumnWindow(len(sc.Shown), sc.Focus, room, m.bodiesFirstColumn())
	return m.setBodiesFirstColumn(col)
}
