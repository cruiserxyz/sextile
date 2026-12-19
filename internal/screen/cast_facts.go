package screen

import (
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/store"
)

// castKey names one chart cast in one asked-for system. The record tells apart
// two chart files at one moment and place.
type castKey struct {
	floating bool
	when     state.Instant
	lat, lon float64
	label    store.ReportLabel
	record   string
	asked    recipe.HouseSystem
}

func makeCastKey(k chartKey, asked recipe.HouseSystem) castKey {
	return castKey{floating: k.floating, when: state.InstantOf(k.when), lat: k.place.Lat, lon: k.place.Lon, label: k.label, record: k.record, asked: asked}
}

// castFact is one cast a run made: the chart, the system asked for, and the
// system Astrolog's own header says it used ("" when it printed none).
type castFact struct {
	key   chartKey
	asked recipe.HouseSystem
	used  string
}

// castsOf is the cast fact of one cast: nothing for a failed one.
func castsOf(key chartKey, lens question.Lens, r question.Result, err error) []castFact {
	if err != nil {
		return nil
	}
	return []castFact{{key: key, asked: lens.Houses, used: r.HousesUsed}}
}

// commitCasts is m with what a landed answer's casts reported kept.
func (m Model) commitCasts(casts []castFact) Model {
	if len(casts) == 0 {
		return m
	}
	next := make(map[castKey]string, len(m.casts)+len(casts))
	for k, v := range m.casts {
		next[k] = v
	}
	for _, c := range casts {
		if c.used != "" {
			next[makeCastKey(c.key, c.asked)] = c.used
		}
	}
	m.casts = next
	return m
}

// askedHouses is the house system a chart is asked to be cast in, in
// Astrolog's words: the operator's choice when they made one, else the system
// the chart's file asks for, else the one the lens sent.
func askedHouses(s *store.Slot, lens question.Lens) string {
	if s != nil && !s.Floating && !lens.HousesChosen {
		if c := s.Chart.Clock; c.HousesAsked != "" {
			return c.HousesAsked
		} else if c.Houses != "" {
			return c.Houses
		}
	}
	return lens.Houses.StoredName()
}

// castHouses is the house system Astrolog's own header said it used for s's
// chart cast with sent, in its words; false before the chart has been cast.
func (m Model) castHouses(s *store.Slot, sent recipe.HouseSystem) (string, bool) {
	if s == nil || len(m.casts) == 0 {
		return "", false
	}
	key := anchoredKey(anchorOf(s))
	if s.Floating {
		key = floatingKey(s.Time, s.Location)
	}
	name, ok := m.casts[makeCastKey(key, sent)]
	return name, ok && name != ""
}
