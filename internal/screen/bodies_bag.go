package screen

import (
	"github.com/cruiserxyz/sextile/internal/astrologstyle"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
)

// bodiesMarks are what the Bodies panel draws beside the frame's rows: the
// station marks and the Moon's lane of that frame, the cursor's row, the
// window's first display row and the chart's marked planets.
type bodiesMarks struct {
	stations map[int]panel.Station
	moonLane map[int]string
	cursor   int
	top      int
	marked   map[int]bool
}

// bodiesBag is what the Bodies panel is drawn from: the frame's chart under the
// cursor and, while its scene
// compared, one column per shown chart and the base's houses, with its speed
// lane: the station marks and the Moon's void (stations.go, moon_void.go).
func bodiesBag(f chartFrame, marks bodiesMarks, houseForm panel.HouseForm, colStart, innerWidth, innerHeight int, focused bool, cfg Config) panel.BodiesBag {
	styles := f.BodyStyles
	if f.framedStyles != nil {
		// The cursor chart's cells show its bodies in the base's zodiac, so a
		// position's colour (its sign's) is that cast's; the body's and its
		// house's stay its own cast's.
		styles = make(astrologstyle.Bodies, len(f.BodyStyles))
		for o, st := range f.BodyStyles {
			if fr, ok := f.framedStyles[o]; ok {
				st.Position = fr.Position
			}
			styles[o] = st
		}
	}
	return panel.BodiesBag{
		Positions:      f.Positions,
		Source:         f.Source,
		Nodes:          f.Nodes,
		Cusps:          f.Cusps,
		BodyStyles:     styles,
		NatalPositions: f.natalPositions,
		NatalCusps:     f.natalCusps,
		Framed:         f.framedPositions,
		HouseForm:      houseForm,
		Stations:       marks.stations,
		MoonLane:       marks.moonLane,
		Cursor:         marks.cursor,
		Selected:       marks.marked,
		HasSelections:  panel.AnyRowMarked(f.Positions, f.Cusps, marks.marked),
		Top:            marks.top,
		Columns:        f.columns,
		ColumnsOK:      f.cast.comparing && len(f.columns) > 0,
		Comparing:      f.cast.comparing,
		Focus:          f.cast.focus,
		ColStart:       colStart,
		InnerW:         innerWidth,
		InnerH:         innerHeight,
		Focused:        focused,
		Style:          cfg,
	}
}

// cursorMarks is the chart under the cursor's marked planets, by object
// number; nil while it has none.
func (m Model) cursorMarks() map[int]bool {
	slots := m.sit.Slots()
	if slots == nil {
		return nil
	}
	var marked map[int]bool
	for _, o := range slots.SelectedObjects(m.sit.Cursor()) {
		if marked == nil {
			marked = map[int]bool{}
		}
		marked[o.Number] = true
	}
	return marked
}
