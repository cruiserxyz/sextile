package screen

import (
	"slices"
	"strconv"
	"strings"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// pairBodies is the bodies each chart of the active pair shows, in Astrolog's
// numbers, ascending. A chart's set holds the bodies
// marked in it, or every body of the lens when none is, less the bodies its own
// cast reported it has no data for at its date. An empty set is a chart that
// shows no body, never "nothing marked".
//
// The zero value is a pair with no narrowing: nothing is marked in either chart
// and every body of the lens has data, so the pair is cast with the lens as it
// is.
//
// A pair with a mark in either chart cannot be cast before the sets are known:
// pending says so, and the pair's calls wait for them.
type pairBodies struct {
	first, second []int
	set           bool
	pending       bool
}

// pairAsk is what a pair's sets are made from before any call reports: the
// bodies the lens draws and each chart's marks.
type pairAsk struct {
	visible       []int
	first, second []int
}

// resolve is the pair value, given the names of the bodies each chart's own
// cast could not place. When the lens's bodies are not known and a chart has
// no mark, its set cannot be told and the pair is not narrowed.
func (a pairAsk) resolve(reg aspect.Registry, goneFirst, goneSecond []string) pairBodies {
	side := func(sel []int, gone []string) (base []int, ok bool) {
		switch {
		case len(sel) > 0 && a.visible == nil:
			base = slices.Clone(sel)
		case len(sel) > 0:
			for _, n := range sel {
				if slices.Contains(a.visible, n) {
					base = append(base, n)
				}
			}
		case a.visible != nil:
			base = slices.Clone(a.visible)
		default:
			return nil, false
		}
		for _, name := range gone {
			if o, known := reg.ByName(name); known {
				base = slices.DeleteFunc(slices.Clone(base), func(n int) bool { return n == o.Number })
			}
		}
		return base, true
	}
	var out pairBodies
	var ok1, ok2 bool
	out.first, ok1 = side(a.first, goneFirst)
	out.second, ok2 = side(a.second, goneSecond)
	if !ok1 || !ok2 {
		// A side with no mark cannot be told while the lens's bodies are
		// unknown: with a mark anywhere the pair waits for them.
		return pairBodies{pending: len(a.first) > 0 || len(a.second) > 0}
	}
	full := func(sel []int, set []int) bool {
		return len(sel) == 0 && slices.Equal(set, a.visible)
	}
	if full(a.first, out.first) && full(a.second, out.second) {
		return pairBodies{}
	}
	out.set = true
	return out
}

// lens is l as a call for the pair casts it: the pair's bodies on the lens,
// and the union of both sets as the band every call of the pair starts from.
// The zero value leaves l as it is.
func (b pairBodies) lens(l question.Lens) question.Lens {
	if !b.set {
		return l
	}
	l.Pair = &recipe.PairBodies{First: slices.Clone(b.first), Second: slices.Clone(b.second)}
	l.Objects.Only = recipe.NewObjectSet(append(slices.Clone(b.first), b.second...)...)
	return l
}

// key is the value as comparable text: the base's numbers, a bar, the cursor
// chart's. The zero value is a bar alone.
func (b pairBodies) key() string {
	join := func(nums []int) string {
		parts := make([]string, len(nums))
		for i, n := range nums {
			parts[i] = strconv.Itoa(n)
		}
		return strings.Join(parts, ",")
	}
	if b.pending {
		return "|pending"
	}
	if !b.set {
		return "|"
	}
	return join(b.first) + "|" + join(b.second) + "|set"
}

// pairAskOf is what the active pair's sets are made from: the bodies the
// sitting's lens draws and each chart's marks. ok is false outside a pair.
func (m Model) pairAskOf(sc sitting.Scene) (pairAsk, bool) {
	if !sc.Comparing || sc.Pair == nil {
		return pairAsk{}, false
	}
	var ask pairAsk
	if visible, err := m.sit.Lens().VisibleObjectNumbers(); err == nil {
		ask.visible = visible
	}
	shown := func(s *store.Slot) []int {
		return m.sit.ShownObjects(sc.IndexOf(s), recipe.ObjectPolicy{}).Only.Members()
	}
	ask.first, ask.second = shown(sc.Pair.Left), shown(sc.Pair.Right)
	return ask, true
}

// goneNames is the names of the bodies the remembered cast of a chart could
// not place at its date. A chart not cast yet has none.
func (m Model) goneNames(s *store.Slot) (names []string, landed bool) {
	if s == nil {
		return nil, false
	}
	key := anchoredKey(anchorOf(s))
	for _, e := range m.results {
		if s.Floating && e.key.floating || !s.Floating && e.key.equal(key) {
			return e.res.Unavailable, true
		}
	}
	return nil, false
}

// pairBodiesOf is the pair value of the scene's active pair: first is the base
// (the pair's left chart), second the cursor's chart. Outside a pair it is the
// zero value.
func (m Model) pairBodiesOf(sc sitting.Scene) pairBodies {
	ask, ok := m.pairAskOf(sc)
	if !ok {
		return pairBodies{}
	}
	gone1, landed1 := m.goneNames(sc.Pair.Left)
	gone2, landed2 := m.goneNames(sc.Pair.Right)
	if (len(ask.first) > 0 || len(ask.second) > 0) && !(landed1 && landed2) {
		return pairBodies{pending: true}
	}
	return ask.resolve(m.sit.Lens().Registry, gone1, gone2)
}
