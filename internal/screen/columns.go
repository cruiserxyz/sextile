package screen

import (
	"context"
	"reflect"
	"slices"
	"sync"
	"time"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
)

// A comparison's Bodies columns and the memory of the charts already cast:
// one column per shown chart, and a frame casts
// again only the charts that moved.

// chartKey names one chart a Bodies column can show: an open chart by its
// moment and place, Now by the moment and place it is cast for.
type chartKey struct {
	floating bool
	when     time.Time
	place    location.PlaceInfo
	// label is the name and place its reports print: two charts with one
	// moment and place are two charts, and a renamed chart is not the chart a
	// cached cast was made for.
	label store.ReportLabel
	// record is the file's text the chart is cast from (AnchorChart.Record).
	record string
}

func anchoredKey(a store.AnchorChart) chartKey {
	return chartKey{when: a.When, place: a.Place, label: a.Label, record: a.Record}
}

func floatingKey(when time.Time, place location.PlaceInfo) chartKey {
	return chartKey{floating: true, when: when, place: place}
}

func (k chartKey) anchor() store.AnchorChart {
	return store.AnchorChart{When: k.when, Place: k.place, Label: k.label, Record: k.record}
}

func (k chartKey) equal(o chartKey) bool {
	return k.floating == o.floating && k.when.Equal(o.when) && k.place == o.place && k.label == o.label && k.record == o.record
}

// anchorOf is a chart's moment and place as the casts take them; a nil chart
// is the zero handle.
func anchorOf(s *store.Slot) store.AnchorChart {
	if s == nil {
		return store.AnchorChart{}
	}
	return store.AnchorChart{When: s.Time, Place: s.Location, Label: s.Chart.Label, Record: s.Chart.Record}
}

// columnID is one shown column's identity: what it is cast from, and how.
type columnID struct {
	key chartKey
	// label names the chart on a failure line (its numeral and name).
	label string
	// houses, zodiac and the form of the Nodes and Lilith are what the column
	// is cast in; the chosen flags say they win over the chart's file: the
	// operator chose them, or (the zodiac) the pair imposes its base's.
	houses       recipe.HouseSystem
	housesChosen bool
	zodiac       recipe.Zodiac
	zodiacChosen bool
	nodes        recipe.NodeForm
}

// columnsFor is the shown set a frame's columns were cast for, in numeral
// order.
type columnsFor []columnID

// shownColumns is the shown set of a scene as columns name them; now is Now's
// moment. Each column is cast in its chart's own house system. Its zodiac is
// its own on the own tab and the frame's while a pair is on screen: in an "X in
// Y" view every degree Bodies shows is in Y's zodiac. The form of the Nodes and
// Lilith is the base's in every column.
func (m Model) shownColumns(sc sitting.Scene, now time.Time) columnsFor {
	frame := m.sit.PairLens(sc)
	out := make(columnsFor, 0, len(sc.Shown))
	for i, s := range sc.Shown {
		key := anchoredKey(anchorOf(s))
		if s.Floating {
			key = floatingKey(now, m.sit.Place())
		}
		own := m.sit.OwnLens(s)
		id := columnID{key: key, label: slotLabel(i+1, s, m.style()), houses: own.Houses, housesChosen: own.HousesChosen, zodiac: own.Zodiac, zodiacChosen: own.ZodiacChosen, nodes: own.Objects.Nodes}
		if sc.Comparing {
			id.nodes = frame.Objects.Nodes
		}
		if sc.Pair != nil {
			l := inPairZodiac(own, frame)
			id.zodiac, id.zodiacChosen = l.Zodiac, l.ZodiacChosen
		}
		out = append(out, id)
	}
	return out
}

// inPairZodiac is l, the lens of a chart shown in a pair, cast in the base's
// zodiac (frame's). Where that is not the chart's own it is imposed, as the
// cross list imposes it after the staged files, so a zodiac the chart's file
// names does not override it; a chart already in it, the base's own among
// them, is cast as it is.
func inPairZodiac(l, frame question.Lens) question.Lens {
	if l.Zodiac != frame.Zodiac {
		l.Zodiac, l.ZodiacChosen = frame.Zodiac, true
	}
	return l
}

// slotLabel names a selected chart the way a failure line must: its numeral
// and its chart's name, or "now" for Now.
func slotLabel(n int, slot *store.Slot, cfg Config) string {
	name := slot.Chart.Name
	switch {
	case slot.Floating:
		name = "now"
	case name == "":
		name = "chart"
	}
	return panel.NumeralForColour(n, cfg) + " " + name
}

// resultEntry is one chart's cast, valid for one lens.
type resultEntry struct {
	key  chartKey
	lens question.Lens
	res  question.Result
}

// resultCache keeps the casts of the charts on screen, so a frame casts again
// only the charts that moved. It is only ever replaced, never changed in
// place, so a copy handed to a run stays valid.
type resultCache []resultEntry

func (c resultCache) get(key chartKey, lens question.Lens) (question.Result, bool) {
	for _, e := range c {
		if e.key.equal(key) && reflect.DeepEqual(e.lens, lens) {
			return e.res, true
		}
	}
	return question.Result{}, false
}

// merged is c with the entries of fresh added, one entry per chart.
func (c resultCache) merged(fresh resultCache) resultCache {
	out := make(resultCache, 0, len(c)+len(fresh))
	for _, e := range c {
		replaced := false
		for _, f := range fresh {
			if f.key.equal(e.key) {
				replaced = true
				break
			}
		}
		if !replaced {
			out = append(out, e)
		}
	}
	return append(out, fresh...)
}

// pruned is the entries whose chart is in the set.
func (c resultCache) pruned(set columnsFor) resultCache {
	out := make(resultCache, 0, len(set))
	for _, e := range c {
		for _, id := range set {
			if id.key.equal(e.key) {
				out = append(out, e)
				break
			}
		}
	}
	return out
}

// castHold holds the latest cast of each chart that any comparison run made,
// and the latest cross lists of the runs not taken in: a run given up for
// another question (a key while it is out) leaves what it cast and listed to
// the runs after it, which ask Astrolog only for the rest (decision 0122). A
// cross list belongs to the run that listed it: when a frame that drew it is
// taken in (landed, leading, failed, or a prefetch taken into the memory), that
// run's list goes (forgetRun); only a run given up leaves its list. Every run
// writes into it as each cast ends; a run reads it after the
// memory. A cast is true for its key (moment, place, name and file text) and
// lens, so a frame landing leaves the hold as it is. It is bounded by the
// charts' versions: a cast replaces the one of its chart in its lens, and the
// floating slot keeps its two newest moments; a cross list replaces its pair's
// in its lens, and the newest heldCrosses are kept; a renamed or edited chart is a
// new key, its old one dropped when a chart is opened or removed or a clock
// changes, which empty the hold as they empty the memory. gen counts the emptyings: a run writes only into the
// generation it began in, so a run begun before an emptying adds nothing
// after it.
type castHold struct {
	mu      sync.Mutex
	gen     uint64
	runs    uint64
	casts   resultCache
	crosses []crossEntry
}

// crossEntry is one pair's cross list: the chart read (left), the chart or
// moment it is read in (right: Now's floating key for an overlay, a second
// chart's for a synastry), the lens it was listed in (the pair's frame and
// body sets), and the run that listed it.
type crossEntry struct {
	left, right chartKey
	lens        question.Lens
	res         question.OverlayAspects
	run         uint64
}

func (e crossEntry) same(o crossEntry) bool {
	return e.left.equal(o.left) && e.right.equal(o.right) && reflect.DeepEqual(e.lens, o.lens)
}

// heldCrosses is how many cross lists the hold keeps, the newest: the pairs a
// race goes through and comes back to.
const heldCrosses = 4

func newCastHold() *castHold { return &castHold{} }

// generation is the hold's generation now, for a run about to begin.
func (h *castHold) generation() uint64 {
	if h == nil {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.gen
}

// newRun names a run about to begin; no two runs share a name, and none is 0.
func (h *castHold) newRun() uint64 {
	if h == nil {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.runs++
	return h.runs
}

// empty begins a new generation with no casts.
func (h *castHold) empty() {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.gen++
	h.casts, h.crosses = nil, nil
}

// cross is the held cross list of the pair in the lens, with the run that
// listed it.
func (h *castHold) cross(want crossEntry) (crossEntry, bool) {
	if h == nil {
		return crossEntry{}, false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := len(h.crosses) - 1; i >= 0; i-- {
		if h.crosses[i].same(want) {
			return h.crosses[i], true
		}
	}
	return crossEntry{}, false
}

// forgetRun takes the list run listed out of the hold: a frame that drew it was
// taken in, and the old screen asks a pair's list again each time it comes
// back to it; only a run given up leaves its list to the runs after it. Run 0
// is no run.
func (h *castHold) forgetRun(run uint64) {
	if h == nil || run == 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.crosses = slices.DeleteFunc(h.crosses, func(e crossEntry) bool { return e.run == run })
}

// putCross holds e, written by a run begun in generation gen, in place of the
// same pair's list in the same lens; the oldest beyond heldCrosses go.
func (h *castHold) putCross(gen uint64, e crossEntry) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if gen != h.gen {
		return
	}
	out := append(slices.DeleteFunc(h.crosses, e.same), e)
	if len(out) > heldCrosses {
		// A new array, so the lists that go are not kept behind it.
		out = slices.Clone(out[len(out)-heldCrosses:])
	}
	h.crosses = out
}

// get is the held cast of the chart in the lens. Any cast held is true for
// its key, whichever run made it, so a read needs no generation.
func (h *castHold) get(key chartKey, lens question.Lens) (question.Result, bool) {
	if h == nil {
		return question.Result{}, false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.casts.get(key, lens)
}

func (h *castHold) put(gen uint64, e resultEntry) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if gen != h.gen {
		return
	}
	out := make(resultCache, 0, len(h.casts)+1)
	// Now keeps two moments, the newest put and one other, every lens of
	// each: a prefetch's next step does not push out the step on screen.
	var moments []chartKey
	if e.key.floating {
		moments = append(moments, e.key)
	}
	for i := len(h.casts) - 1; i >= 0; i-- {
		o := h.casts[i]
		if o.key.equal(e.key) && reflect.DeepEqual(o.lens, e.lens) {
			continue
		}
		if o.key.floating {
			if !slices.ContainsFunc(moments, o.key.equal) {
				if len(moments) == 2 {
					continue
				}
				moments = append(moments, o.key)
			}
		}
		out = append(out, o)
	}
	slices.Reverse(out)
	h.casts = append(out, e)
}

// resultFetcher answers a run's casts from the memory when the chart and lens
// match, then from the hold of the runs given up since (generation gen), and
// from Astrolog otherwise. A hit spawns nothing, so it carries no Commands; it
// keeps its Unavailable and its Calls. What it casts or takes from the hold is
// fresh: the memory takes it in when the frame lands.
type resultFetcher struct {
	cache resultCache
	fresh resultCache
	hold  *castHold
	gen   uint64
	// run names this run in the hold; drew is the run whose cross list the
	// frame drew, its own or a given-up one's, 0 for none.
	run, drew uint64
}

func (f *resultFetcher) hit(key chartKey, lens question.Lens) (question.Result, bool) {
	if r, ok := f.fresh.get(key, lens); ok {
		return r, true
	}
	if r, ok := f.cache.get(key, lens); ok {
		return r, true
	}
	if r, ok := f.hold.get(key, lens); ok {
		f.fresh = append(f.fresh, resultEntry{key: key, lens: lens, res: r})
		return r, true
	}
	return question.Result{}, false
}

func (f *resultFetcher) keep(key chartKey, lens question.Lens, r question.Result) {
	kept := r
	kept.Commands = nil
	e := resultEntry{key: key, lens: lens, res: kept}
	f.fresh = append(f.fresh, e)
	f.hold.put(f.gen, e)
}

// cross is a pair's cross list from the hold, or from Astrolog through list,
// held as it ends. A held list spawns nothing, so it carries no Commands.
func (f *resultFetcher) cross(want crossEntry, list func() (question.OverlayAspects, error)) (question.OverlayAspects, error) {
	if e, ok := f.hold.cross(want); ok {
		f.drew = e.run
		return e.res, nil
	}
	r, err := list()
	if err == nil {
		want.res, want.run = r, f.run
		want.res.Commands = nil
		f.hold.putCross(f.gen, want)
		f.drew = f.run
	}
	return r, err
}

// natal is an open chart's cast through the memory.
func (f *resultFetcher) natal(ctx context.Context, a store.AnchorChart, lens question.Lens) (question.Result, error) {
	key := anchoredKey(a)
	if r, ok := f.hit(key, lens); ok {
		return r, nil
	}
	r, err := question.FirstCallNatalPositions(ctx, nil, a, lens)
	if err == nil {
		f.keep(key, lens, r)
	}
	return r, err
}

// transit is Now's cast through the memory.
func (f *resultFetcher) transit(ctx context.Context, when time.Time, place location.PlaceInfo, lens question.Lens) (question.Result, error) {
	key := floatingKey(when, place)
	if r, ok := f.hit(key, lens); ok {
		return r, nil
	}
	r, err := question.FirstCallTransits(ctx, nil, when, place, lens)
	if err == nil {
		f.keep(key, lens, r)
	}
	return r, err
}

// columns casts one column per shown chart through the same two casts the
// charts alone use, each in the house system and zodiac its columnID names. A
// chart whose cast fails leaves its column blank, with the error.
func (f *resultFetcher) columns(ctx context.Context, shown columnsFor, place location.PlaceInfo, lens question.Lens) ([]panel.BodyColumn, []string, []string) {
	out := make([]panel.BodyColumn, 0, len(shown))
	var spawned, calls []string
	for _, id := range shown {
		own := lens
		own.Houses, own.HousesChosen, own.Zodiac, own.ZodiacChosen, own.Objects.Nodes = id.houses, id.housesChosen, id.zodiac, id.zodiacChosen, id.nodes
		var r question.Result
		var err error
		if id.key.floating {
			r, err = f.transit(ctx, id.key.when, place, own)
		} else {
			r, err = f.natal(ctx, id.key.anchor(), own)
		}
		col := panel.BodyColumn{Label: id.label}
		spawned, calls = append(spawned, r.Commands...), append(calls, r.Calls...)
		if err != nil {
			col.Err = err
		} else {
			col.Positions, col.Cusps, col.Source = r.Positions, r.Cusps, r.Source
		}
		out = append(out, col)
	}
	return out, spawned, calls
}
