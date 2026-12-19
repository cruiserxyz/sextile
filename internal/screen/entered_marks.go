package screen

import (
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/features/timeline"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// The entered row's marks (item 7b): while the
// moment is where Enter on a Timeline row put it, Aspects draws the row's
// aspect cell bold and Bodies lights the row's led body, both in Astrolog's
// colour of the aspect (decision 0064: always on); an entered station row's
// word shows in its body's speed lane. Derived at every paint, never stored,
// and nothing while the main panels draw a frame that is not the moment's.

// enteredRow is the entered Timeline row while the text frame is the
// moment's own.
func (m Model) enteredRow() (question.TimelineRow, bool) {
	if state.LookOf(m.st, surfaceText) != state.LookBright || m.answered[timeline.Surface].value == nil {
		return question.TimelineRow{}, false
	}
	r, ok := timeline.Entered(m.facts())
	if !ok || !r.Resolved {
		return question.TimelineRow{}, false
	}
	return r, true
}

// enteredMark is the cell mark of the entered aspect row on the tab the
// sitting shows, when that tab holds the row: a sky row's cell on Now's own
// `Aspects`, a chart row's on the pair that holds that chart against Now.
// The tab is the sitting's alone (Enter chooses it, sitting.RowEntered);
// the mark never picks one. Colour is the cell's own aspect colour.
func (m Model) enteredMark(colour bool) panel.EnteredMark {
	r, ok := m.enteredRow()
	if !ok || r.Kind != question.TimelineKindAspect {
		return panel.EnteredMark{}
	}
	mk := panel.EnteredMark{First: r.Object, Other: r.OtherObject, Kind: r.AspectID}
	sc := m.sit.Scene()
	switch {
	case r.Numeral == 0 && sc.Pair == nil:
		mk.Tab = string(TabAspects)
	case r.Numeral > 0 && r.Numeral <= len(sc.Set) && sc.Pair != nil:
		if p := sc.Pair; p.Left == sc.Set[r.Numeral-1] && p.Right != nil && p.Right.Floating {
			mk.Tab, mk.ChartRow = string(pairTabID(sc, sc.PairIndex())), true
		}
	}
	if mk.Tab == "" {
		return panel.EnteredMark{}
	}
	if f := m.aspectsFrame(); colour && f != nil {
		mk = mk.Coloured(f.Aspects, f.AspectStyles, f.cross.Aspects, f.cross.AspectStyles)
	}
	return mk
}

// enteredLit is the Bodies row the entered aspect row lights, and its colour
// (the mark's): the row's led body (question.LeadObject).
func (m Model) enteredLit(colour bool) (aspect.Object, panel.EnteredMark) {
	r, ok := m.enteredRow()
	if !ok || !colour {
		return aspect.Object{}, panel.EnteredMark{}
	}
	o, ok := question.LeadObject(r)
	if !ok {
		return aspect.Object{}, panel.EnteredMark{}
	}
	mk := m.enteredMark(true)
	if mk.Colour == "" {
		return aspect.Object{}, panel.EnteredMark{}
	}
	return o, mk
}

// enteredStation is the entered station row's word for its body (old
// enteredStation): the row and the Bodies row cannot disagree while it holds.
func (m Model) enteredStation() map[int]panel.Station {
	r, ok := m.enteredRow()
	if !ok {
		return nil
	}
	return stationOf(r)
}

// stationOf is a station row's word for its body; nil for any other row.
func stationOf(r question.TimelineRow) map[int]panel.Station {
	if r.Kind != question.TimelineKindStation || r.Object == (aspect.Object{}) {
		return nil
	}
	switch r.Station {
	case "S/R":
		return map[int]panel.Station{r.Object.Number: panel.StationRetro}
	case "S/D":
		return map[int]panel.Station{r.Object.Number: panel.StationDirect}
	}
	return nil
}

// leadBodiesTo puts the Bodies cursor on the row's led body, the window
// moved to show it; a row that leads to no listed body
// moves nothing.
func (m Model) leadBodiesTo(r question.TimelineRow) Model {
	o, ok := question.LeadObject(r)
	f := m.textFrame
	if !ok || f == nil {
		return m
	}
	planets, under, height := m.bodiesRows()
	for i := range planets + under {
		if got, ok := panel.ObjectAtCursor(f.Positions, f.Cusps, i); ok && got == o {
			if height >= 1 {
				top := m.bodiesFirst()
				first, last := panel.BodyDrawnRows(planets, under, height, top)
				if i < first || i > last {
					top = panel.BodyWindowStart(planets, under, i, panel.BodyDisplayRow(planets, under, height, i)-height/2, height)
				}
				m = m.setBodiesLine(m.bodiesLine().At(panel.BodyDisplayRow(planets, under, height, i), top))
			}
			if i != m.bodiesCursor() {
				next, _ := m.applyKey(door.ActOf(func(t *door.Act) { t.Point(surfaceText, i, "") }))
				m = next.(Model)
			}
			return m
		}
	}
	return m
}
