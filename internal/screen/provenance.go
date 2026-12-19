package screen

import (
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/drawn"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// DrawnValue is one astrological value of the frame last drawn, for the
// judge's provenance check (design paper § 12): where it stands on the
// screen, what was drawn, the object it was drawn for, the command its value
// was read from, and the question the screen's state asks of that chart now
// (its moment, place and zodiac). Only a bright frame's values are listed: a
// dimmed frame says itself that it is not current.
type DrawnValue struct {
	Panel string
	// Y and X are the frame's row and cell the value starts at.
	Y, X          int
	Text, Heading string
	// Object is the object's registry name and number; Named the name the
	// screen gives it (panel.BodyName), which its row must show.
	// An Aspects cell's objects are Object and Other, as the cell prints
	// them, and Aspect the three letters Astrolog lists their aspect with.
	Object string
	Other  string
	Aspect string
	Named  string
	Number int
	// Column is the comparing column, -1 alone; an Aspects cell's is its
	// place in the list by power, from 0.
	Column int
	// Listed is how many aspects the list an Aspects cell stands in holds.
	Listed int
	Source string
	// When, Lat and Lon are the moment and place the state asks the chart
	// at; Zodiac the switches its zodiac casts with. A pair's cell has two:
	// Object's chart and, under the Other names, Other's.
	When               time.Time
	Lat, Lon           float64
	OtherWhen          time.Time
	OtherLat, OtherLon float64
	Zodiac             []string
	// Mode is a Timeline row's search (daily, moon, void-month, transits,
	// returns), From and To the range it covers; a pair's Aspects cell says
	// "with Now" or "two charts"; empty for the rest.
	Mode     string
	From, To time.Time
	// At is a Timeline row's own instant, as its search printed it.
	At time.Time
	// Kind is "" for a value with provenance, "none-yet: <why>" for a value
	// drawn from no command yet (a house, a day row): listed, not checked.
	Kind string
}

// drawnLog is what the frame last drawn holds, where it stands: its values,
// for the judge's provenance check, and its marks (drawn.Mark) and Aspects'
// cells, for the screen's rules. View fills it; a nil log takes nothing.
type drawnLog struct {
	values []DrawnValue
	marks  []placedMark
	// aspects are Aspects' cells, each Line and Col the frame's own.
	aspects []panel.AspectCell
}

// placedMark is a mark in the frame: its panel, and the row and cell it
// starts at.
type placedMark struct {
	panel PanelID
	kind  drawn.Kind
	y, x  int
	text  string
}

// says lists what b, the body of the panel at r, declares, and is its text.
// A body is drawn as renderTabbedBox draws it: its last lines, each cut to
// the width inside the border.
func (d *drawnLog) says(id PanelID, r panelRect, b drawn.Body, cfg Config) string {
	if d == nil {
		return b.Text
	}
	above := max(0, strings.Count(b.Text, "\n")+1-(r.h-2))
	for _, mk := range b.Marks {
		room := r.w - 2 - mk.Col
		if mk.Line < above || r.h < 3 || room < 1 {
			continue
		}
		d.marks = append(d.marks, placedMark{id, mk.Kind, r.y + 1 + mk.Line - above, r.x + 1 + mk.Col, term.CutRight(mk.Text, room, cfg)})
	}
	return b.Text
}

// Drawn is the values of the frame last drawn; nil unless Options.Provenance.
func (m Model) Drawn() []DrawnValue {
	if m.drawn == nil {
		return nil
	}
	out := append([]DrawnValue(nil), m.drawn.values...)
	for i := range out {
		out[i].Text, out[i].Heading = m.plain(out[i].Text), m.plain(out[i].Heading)
	}
	return out
}

// addAspects lists Aspects' drawn cells, r its panel and f its frame, each
// text cut to the width inside the border, as the panel cuts it; a bright
// list's are values too.
func (d *drawnLog) addAspects(m Model, r panelRect, f chartFrame, cells []panel.AspectCell, cfg Config) {
	if d == nil {
		return
	}
	pair := m.sit.Scene().Pair
	listed := len(f.Aspects)
	if pair != nil {
		listed = len(f.cross.Aspects)
	}
	for _, c := range cells {
		room := r.w - 2 - c.Col
		if room <= 0 {
			continue
		}
		c.Text = term.CutRight(c.Text, room, cfg)
		c.Line, c.Col = r.y+1+c.Line, r.x+1+c.Col
		d.aspects = append(d.aspects, c)
		if !m.aspectsBright() {
			continue
		}
		v := DrawnValue{Panel: "Aspects", Y: c.Line, X: c.Col, Text: c.Text, Object: c.First.Name, Other: c.Second.Name, Aspect: c.Kind.Abbrev, Column: c.Rank, Listed: listed, Source: f.AspectsSource}
		switch slot := m.cursorSlot(); {
		case pair != nil:
			// the cell prints the right chart's body first
			v.Source, v.Mode = f.cross.Source, "two charts"
			if pair.Right.Floating {
				v.Mode = "with Now"
			}
			v.When, v.Lat, v.Lon, _ = m.askedOf(pair.Right)
			v.OtherWhen, v.OtherLat, v.OtherLon, _ = m.askedOf(pair.Left)
			v.Zodiac, _ = astrolog.ZodiacSwitches(m.sit.PairLens(m.sit.Scene()).Zodiac)
		case slot != nil:
			v.When, v.Lat, v.Lon, v.Zodiac = m.askedOf(slot)
		}
		d.values = append(d.values, v)
	}
}

// cover drops the values, marks and cells a popup at x, y, w cells wide and h rows high
// stands over: they are not drawn.
func (d *drawnLog) cover(x, y, w, h int) {
	if d == nil {
		return
	}
	under := func(ty, tx int, text string) bool {
		return ty >= y && ty < y+h && tx < x+w && tx+ansi.StringWidth(text) > x
	}
	d.values = slices.DeleteFunc(d.values, func(v DrawnValue) bool {
		return under(v.Y, v.X, v.Text)
	})
	d.marks = slices.DeleteFunc(d.marks, func(mk placedMark) bool { return under(mk.y, mk.x, mk.text) })
	d.aspects = slices.DeleteFunc(d.aspects, func(c panel.AspectCell) bool { return under(c.Line, c.Col, c.Text) })
}

// DrawnJSON is Drawn as JSON: the judge reads it without importing the
// screen (its judgeself build holds no package of the program). Its moments
// are Unix seconds: JSON's own form of a time has no year before 0.
func (m Model) DrawnJSON() ([]byte, error) {
	type wire struct {
		DrawnValue
		When, OtherWhen, From, To, At int64
	}
	var out []wire
	for _, v := range m.Drawn() {
		out = append(out, wire{v, v.When.Unix(), v.OtherWhen.Unix(), v.From.Unix(), v.To.Unix(), v.At.Unix()})
	}
	return json.Marshal(out)
}

// addBodies lists Bodies' drawn cells, r its panel: the body starts one row
// and one cell inside the border. A cell's chart is the cursor's alone, the
// shown chart of its column comparing.
func (d *drawnLog) addBodies(m Model, r panelRect, cells []panel.DrawnCell) {
	if d == nil || len(cells) == 0 {
		return
	}
	sc := m.sit.Scene()
	cols := m.shownColumns(sc, time.Time{})
	for _, c := range cells {
		slot := m.cursorSlot()
		if c.Column >= 0 {
			if c.Column >= len(sc.Shown) {
				slot = nil
			} else {
				slot = sc.Shown[c.Column]
			}
		}
		v := DrawnValue{Panel: "Bodies", Y: r.y + 1 + c.Line, X: r.x + 1 + c.Col, Text: c.Text, Heading: c.Heading, Object: c.Object.Name, Named: panel.RowName(c.Object), Number: c.Object.Number, Column: c.Column, Source: c.Source}
		if slot != nil {
			v.When, v.Lat, v.Lon, v.Zodiac = m.askedOf(slot)
			// A column is cast in the zodiac its identity names: in a pair,
			// the base's (inPairZodiac).
			if c.Column >= 0 && c.Column < len(cols) {
				v.Zodiac, _ = astrolog.ZodiacSwitches(cols[c.Column].zodiac)
			}
		}
		d.values = append(d.values, v)
	}
}

// askedOf is the moment, place and zodiac switches the state asks slot's
// chart at: Now at the target and the place, an anchored chart at its own.
func (m Model) askedOf(slot *store.Slot) (time.Time, float64, float64, []string) {
	own := m.sit.OwnLens(slot)
	z, _ := astrolog.ZodiacSwitches(own.Zodiac)
	if slot.Floating {
		p := m.sit.Place()
		return m.sit.Target(), p.Lat, p.Lon, z
	}
	return slot.Time, slot.Location.Lat, slot.Location.Lon, z
}

// addTimeline lists the Timeline's drawn rows, r its panel, with the inputs
// each row's search must have been asked with: a sky row's local day, a
// transit or return row's month, and for those its natal chart's moment and
// place (the scene's slot of the row's numeral).
func (d *drawnLog) addTimeline(m Model, r panelRect, cells []panel.DrawnCell) {
	if d == nil || len(cells) == 0 {
		return
	}
	target, place := m.sit.Target(), m.sit.Place()
	zone, err := question.PlaceZone(target, place)
	if err != nil {
		zone = time.UTC
	}
	year, month := question.TimelineMonth(target, zone)
	monthFrom := time.Date(year, month, 1, 0, 0, 0, 0, zone)
	set := m.sit.Scene().Set
	for _, c := range cells {
		v := DrawnValue{Panel: "Timeline", Y: r.y + 1 + c.Line, X: r.x + 1 + c.Col, Text: c.Text, Heading: c.Heading,
			Object: c.Object.Name, Number: c.Object.Number, Column: c.Numeral, Source: c.Source, Kind: c.Kind, At: c.At}
		// every row's search must lie in the month the target's Timeline
		// lists: the state's, never the row's own
		v.From, v.To = monthFrom, monthFrom.AddDate(0, 1, 0)
		switch c.Search {
		case "sky", "moon-sky":
			v.Mode = "daily"
			if c.Search == "moon-sky" {
				v.Mode = "moon-daily"
			}
		case "transit", "moon-transit", "return":
			v.Mode = map[string]string{"transit": "transits", "moon-transit": "moon-transits", "return": "returns"}[c.Search]
			if n := c.Numeral; n >= 1 && n <= len(set) && set[n-1] != nil {
				v.When, v.Lat, v.Lon = set[n-1].Time, set[n-1].Location.Lat, set[n-1].Location.Lon
			}
		}
		d.values = append(d.values, v)
	}
}
