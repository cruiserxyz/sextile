package sitting

import (
	"maps"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/store"
)

// The defaults changed from the settings popup (decision 0086): a new default
// holds for every chart with no choice of its own, and the charts that are
// open keep what they show.

// FramesHeld records, for every anchored chart, each named field that
// inherits the sitting's default: the value the chart shows now becomes that
// chart's own. A chart file's hold is a record in the session's frames, and
// lasts as every record does; a chart with no file holds until quit.
type FramesHeld struct{ Houses, Zodiac, Nodes bool }

// DefaultChosen sets the sitting's defaults to what the settings file says
// now. A nil field is not changed. It holds the frame fields it names first,
// so the charts that are open keep what they show. Aspects and bodies follow
// in the lens while the session has no choice of its own (decision 0071: the
// session, then the file, then Astrolog's own).
type DefaultChosen struct {
	Houses  *recipe.HouseSystem
	Zodiac  *recipe.Zodiac
	Nodes   *recipe.NodeForm
	Aspects *recipe.AspectPolicy // the zero policy: the file sets none, Astrolog's own
	Bodies  *recipe.ObjectPolicy // the zero policy: the file sets none, the built-in set
}

func (FramesHeld) action()    {}
func (DefaultChosen) action() {}

// Held is what a hold of f would add to the session's frames: one record per
// chart file with a field that inherits. The command reads it to know whether
// the session has anything to write before the default changes.
func (s Sitting) Held(f FramesHeld) []store.FrameRecord {
	open, _ := s.held(f)
	return open
}

// held is the only code that decides a hold: for each anchored chart and each
// named field it inherits, the value the chart shows now. A field decided by
// the chart's record, its file or a choice held for it is not held; nor is
// anything of a chart file not read yet or whose read failed (a record would
// later beat what its file states), nor Now (a record for Now counts at every
// start, so a hold would keep every default from it).
func (s Sitting) held(f FramesHeld) (open []store.FrameRecord, volatile map[string]volatileFrame) {
	if s.slots == nil || !(f.Houses || f.Zodiac || f.Nodes) {
		return nil, nil
	}
	all := s.slots.All()
	for _, slot := range all[:s.slots.AnchoredCount()] {
		own := s.OwnLens(slot)
		file := SlotFile(slot)
		if file == "" {
			v, had := s.volatile[volatileKey(slot)]
			next := v
			if f.Houses && !v.hasHouses {
				next.houses, next.hasHouses = own.Houses, true
			}
			if f.Zodiac && !v.hasZodiac {
				next.zodiac, next.hasZodiac = own.Zodiac, true
			}
			if f.Nodes && !v.hasNodes {
				next.nodes, next.hasNodes = own.Objects.Nodes, true
			}
			if next != v || !had {
				if volatile == nil {
					volatile = maps.Clone(s.volatile)
					if volatile == nil {
						volatile = map[string]volatileFrame{}
					}
				}
				volatile[volatileKey(slot)] = next
			}
			continue
		}
		ff, read := s.files[file]
		if !read {
			continue
		}
		if _, bad := s.unresolved(slot); bad {
			continue
		}
		rec, _ := s.record(slot)
		keep := store.FrameRecord{File: file, When: s.chartMoment(slot)}
		if f.Houses && !rec.HasHouses && !ff.hasHouses {
			keep.Houses, keep.HasHouses, keep.From = own.Houses, true, store.FrameFromChosen
		}
		if f.Zodiac && !rec.HasZodiac && !slot.Chart.Clock.ZodiacSet {
			keep.Zodiac, keep.HasZodiac = own.Zodiac.RecordName(), true
		}
		if f.Nodes && !rec.HasNodes && !ff.nodesStated {
			keep.Nodes, keep.HasNodes = own.Objects.Nodes, true
		}
		if keep.HasHouses || keep.HasZodiac || keep.HasNodes {
			open = append(open, keep)
		}
	}
	return open, volatile
}

// holding is the records and the held choices with the holds of f added.
func (s Sitting) holding(f FramesHeld) ([]store.FrameRecord, map[string]volatileFrame) {
	open, volatile := s.held(f)
	records := s.records
	if len(open) > 0 {
		records = s.framesKept(open)
	}
	if volatile == nil {
		volatile = s.volatile
	}
	return records, volatile
}

// defaultsAfter is the lens and the two defaults once a is in force: the
// frame fields it names, and aspects and bodies, which reach the lens only
// while the session has no choice of its own (or its own names left nothing
// to draw, so it draws the default).
func (s Sitting) defaultsAfter(a DefaultChosen) (question.Lens, recipe.AspectPolicy, recipe.ObjectPolicy) {
	lens, defA, defB := s.lens, s.defAspects, s.defBodies
	if a.Houses != nil {
		lens.Houses = *a.Houses
	}
	if a.Zodiac != nil {
		lens.Zodiac = *a.Zodiac
	}
	if a.Nodes != nil {
		lens.Objects.Nodes = *a.Nodes
	}
	if a.Aspects != nil {
		defA = cloneAspects(*a.Aspects)
		if !s.aspectsOwn {
			lens.Aspects = cloneAspects(*a.Aspects)
		}
	}
	if a.Bodies != nil {
		defB = cloneObjects(*a.Bodies)
		if !s.bodiesOwn || s.bodiesDefaulted {
			nodes := lens.Objects.Nodes
			lens.Objects = Defaults{Bodies: defB}.BodiesOrBuiltIn()
			lens.Objects.Nodes = nodes
		}
	}
	return lens, defA, defB
}
