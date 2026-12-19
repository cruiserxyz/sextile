// Package timeline is the Timeline, a Details tab: the month's events of the
// sky and, while
// comparing, of every selected open chart, one row per event and each row
// Astrolog's own line; the Moon's rows grouped under day rows, Now's day
// open; the void guide and a day's "v/c from" from the void owner; `»` on the
// nearest event. Its keys are up, down and Enter (step 7b brings the rest).
package timeline

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/screen/ask"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/pane"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// Surface is the Timeline's surface.
const Surface state.Surface = "timeline"

// Config is how the lists are asked.
type Config struct {
	// Search is one list's searches (question.Timeline): the Timeline, or the
	// Moon list when the request says Moon.
	Search func(ctx context.Context, req question.TimelineRequest) (question.TimelineResult, error)
	// Text is the chart text's surface, whose answer holds the Moon's colour.
	Text state.Surface
	// Voids are the void owner's periods over a span (question.AskVoidsIn
	// over the months the screen holds).
	Voids func(ctx context.Context, from, to time.Time, zone *time.Location, frame question.VoidFrame) (question.VoidList, error)
	// Reason is an error in the Log's words; nil is the error's own.
	Reason func(error) string
}

// inputs is every input of the searches: the month in the
// place's zone, the zone, the selected open charts a comparison merges, each
// with its numeral, moment, place, identity and marks, and the lens the
// searches carry. Two equal inputs are the same searches; a step inside the
// month is the same inputs.
type inputs struct {
	// names are the selected charts' names by numeral (names[0] is ①), as
	// the rows were asked for.
	names            [store.MaxSelectedSlots]string
	year             int
	month            time.Month
	zone             string
	natals           string
	objects, aspects string
	nodes            recipe.NodeForm
	skyMarks         string
	houses           recipe.HouseSystem
	zodiac           recipe.Zodiac
}

// Rows is a landed list, shared by every Facts that holds it and changed by
// no one: the Timeline's rows, the Moon list's and the voids over the month,
// for one set of inputs.
type Rows struct {
	in       inputs
	timeline []question.TimelineRow
	// moonDone says the Moon list was asked; moon and voids are empty when
	// it failed, and the Timeline shows no day rows.
	moonDone bool
	moon     []question.TimelineRow
	voids    []question.VoidPeriod
	// left is what the searches left out for lack of data.
	left question.LeftOut
	// unread are the parts of the list that could not be read: its title is
	// marked while there is one (Tab.Unread), and the Log says each.
	unread []unreadPart
	// shown are the rows drawn, the Moon's rows grouped by day with Now's
	// day open, and moment is the moment they were grouped for.
	shown  []question.TimelineRow
	moment time.Time
}

// Len is the number of rows drawn.
func (r Rows) Len() int { return len(r.shown) }

// At is drawn row i.
func (r Rows) At(i int) question.TimelineRow { return r.shown[i] }

// Feature is the Timeline's tab.
func Feature(c Config) door.Feature {
	return door.Feature{Name: "timeline", Tab: &door.Tab{
		Surface: Surface,
		Panel:   state.PanelDetails,
		Policy:  ask.Hard,
		// the event Enter jumped to, else the nearest event while the cursor
		// follows Now, else the same event, else the same row
		Anchors:  []state.Anchor{state.AnchorPressed, state.AnchorNow, state.AnchorSame, state.AnchorClamped},
		Ask:      func(f door.Facts) (door.SurfaceAsk, bool) { return c.ask(f) },
		Key:      key,
		Draw:     c.draw,
		Scrolled: c.drawScrolled,
		Drawn:    c.drawn,
		Count:    count,
		Scroll:   scroll,
		Unread:   unread,
	}}
}

// request is the searches' request and its inputs for the sitting as it is:
// asked in the lens of the chart under the cursor, in the zodiac on screen
// (sitting.ShownZodiac: a pair's while one is shown),
// for the month Now is wanted in (its target, so a step into another month
// asks at once); nothing for a chart whose house system is not known.
func request(s sitting.Sitting) (question.TimelineRequest, inputs, bool) {
	if !s.HasCharts() {
		return question.TimelineRequest{}, inputs{}, false
	}
	if _, _, bad := s.UnresolvedCursor(); bad {
		return question.TimelineRequest{}, inputs{}, false
	}
	moment, place := s.Target(), s.Place()
	zone, err := question.PlaceZone(moment, place)
	if err != nil || place.TZ == "" || moment.IsZero() {
		return question.TimelineRequest{}, inputs{}, false
	}
	slots := s.Slots()
	all := slots.All()
	lens := s.Lens()
	view := s.MonthsLens()
	lens.Houses, lens.Zodiac, lens.Objects.Nodes = view.Houses, view.Zodiac, view.Objects.Nodes
	// The sky search takes the floating chart's marks, each natal its own.
	lens.Objects = s.ShownObjects(len(all)-1, lens.Objects)
	req := question.TimelineRequest{When: moment, Place: place, Lens: lens}
	year, month := question.TimelineMonth(moment, zone)
	in := inputs{year: year, month: month, zone: place.TZ, zodiac: lens.Zodiac}
	in.objects, in.aspects, in.nodes = chooserKey(lens)
	in.skyMarks = fmt.Sprint(lens.Objects.Only.Members())
	if sc := s.Scene(); sc.Comparing {
		var natals strings.Builder
		for i, slot := range sc.Set {
			if slot.Floating {
				continue
			}
			n := i + 1
			chart := store.AnchorChart{When: slot.Time, Place: slot.Location, Label: slot.Chart.Label, Record: slot.Chart.Record}
			objects := s.ShownObjects(sc.IndexOf(slot), lens.Objects)
			req.Natals = append(req.Natals, question.TimelineNatal{Numeral: n, Chart: chart, Objects: objects})
			if i < len(in.names) {
				in.names[i] = slot.Chart.Name
			}
			fmt.Fprintf(&natals, "%d|%d|%v|%v|%s|%s\x00%s|%v\x1e", n, chart.When.UnixNano(), chart.Place.Lon, chart.Place.Lat, chart.Place.TZ, slot.Chart.ID, slot.Chart.Name, objects.Only.Members())
		}
		in.natals = natals.String()
		in.houses = lens.Houses
	}
	return req, in, true
}

// chooserKey is a lens's search part in comparable form.
func chooserKey(l question.Lens) (objects, aspects string, nodes recipe.NodeForm) {
	o := l.Objects
	objects = fmt.Sprintf("%d|%v|%v|%v", int(o.Baseline), o.Add.Members(), o.Remove.Members(), o.Selected())
	aspects = fmt.Sprintf("%t|%v", l.Aspects.Explicit, l.Aspects.Selected())
	return objects, aspects, o.Nodes
}

// Name is selected chart numeral's name as the rows were asked for it, ""
// for one they were not asked for.
func (r Rows) Name(numeral int) string {
	if numeral < 1 || numeral > len(r.in.names) {
		return ""
	}
	return r.in.names[numeral-1]
}

// ask is the tab's question: the Timeline, then the Moon list and the voids
// over its month,
// in one run that lands once, so the list keeps its keys throughout. A failed
// Moon list leaves the Timeline without day rows and says so.
func (c Config) ask(f door.Facts) (door.SurfaceAsk, bool) {
	s := f.Sitting()
	req, in, ok := request(s)
	if !ok {
		return door.SurfaceAsk{}, false
	}
	moonReq := req
	moonReq.Moon = true
	frame := question.VoidFrame{Houses: req.Lens.Houses, Zodiac: req.Lens.Zodiac, Registry: req.Lens.Registry, AspectRegistry: req.Lens.AspectRegistry}
	return door.SurfaceAsk{Key: in, Run: func(ctx context.Context) func(*door.Act) {
		res, err := c.Search(ctx, req)
		if err != nil {
			// the list of these inputs is no list: nothing is drawn for them,
			// never an older one, and the surface waits no more; the title
			// says the empty list is no answer
			return func(t *door.Act) {
				c.landRows(t, Rows{in: in, moonDone: true, unread: []unreadPart{{"the events", err}}})
			}
		}
		rows := Rows{in: in, timeline: res.Rows, moonDone: true, left: res.LeftOut}
		moon, merr := c.Search(ctx, moonReq)
		var voids question.VoidList
		if merr == nil && c.Voids != nil {
			zone, _ := question.PlaceZone(req.When, req.Place)
			first := time.Date(in.year, in.month, 1, 0, 0, 0, 0, zone)
			frame.Clock = astrolog.ClockOf(ctx)
			voids, merr = c.Voids(ctx, first, first.AddDate(0, 1, 0), zone, frame)
		}
		if merr == nil {
			rows.moon, rows.voids = moon.Rows, voids.Periods
			rows.left = bothLeftOut(rows.left, moon.LeftOut)
		}
		rows.unread = unreadOf(rows, res.Failures, moon.Failures)
		off := errors.Is(merr, astrolog.ErrExpressionsOff)
		if merr != nil && !off {
			rows.unread = append(rows.unread, unreadPart{"the Moon's rows", merr})
		}
		return func(t *door.Act) {
			if off {
				t.SayOnce(door.GroupMoon, panel.MoonExpressionsOffLog)
			}
			c.landRows(t, rows.group(s.Moment(), s.Place()))
		}
	}}, true
}

// itemOf is a row as the cursor knows it: by its identity, its instant, its
// chart's numeral and its line, never its text alone, so two events printed
// alike are two rows; a day row by its day.
func itemOf(r question.TimelineRow) string {
	if r.Group != nil {
		return "day " + r.Date
	}
	return fmt.Sprintf("%d|%d|%s", r.Instant.UnixNano(), r.Numeral, r.Line)
}

// landRows lands rows as the surface's answer: its rows by identity, and the
// nearest event as the row the cursor starts on.
func (c Config) landRows(t *door.Act, rows Rows) {
	items := make([]string, len(rows.shown))
	for i, r := range rows.shown {
		items[i] = itemOf(r)
	}
	for _, p := range rows.unread {
		why := p.why.Error()
		if c.Reason != nil {
			why = c.Reason(p.why)
		}
		t.SayError(door.GroupTimeline, p.what+" could not be read, "+why)
	}
	t.Land(items, nearest(rows.shown, rows.moment), rows)
}

// unread says a part of the list on screen could not be read.
func unread(f door.Facts) bool {
	rows, ok := door.Answer[Rows](f, Surface)
	return ok && len(rows.unread) > 0
}

// group is rows grouped for moment at place: the Moon's rows by day once the
// Moon list is in, Now's day open.
func (r Rows) group(moment time.Time, place location.PlaceInfo) Rows {
	r.moment = moment
	if !r.moonDone || len(r.moon) == 0 {
		r.shown = r.timeline
		return r
	}
	now := nowDay(moment, place, r.timeline, r.moon)
	r.shown = question.GroupRows(r.timeline, r.moon, r.voids, func(date string) bool { return date == now })
	return r
}

// nowDay is the date, as Astrolog printed it, of the day moment is in, read
// off the rows' own dates.
func nowDay(moment time.Time, place location.PlaceInfo, lists ...[]question.TimelineRow) string {
	zone, err := question.PlaceZone(moment, place)
	if err != nil {
		return ""
	}
	want := moment.In(zone).Format(time.DateOnly)
	for _, list := range lists {
		for _, r := range list {
			if r.Group == nil && r.Instant.In(zone).Format(time.DateOnly) == want {
				return r.Date
			}
		}
	}
	return ""
}

// landedFor is where Enter puts the moment on row r: the last second of its
// minute, an S/R station's first.
func landedFor(r question.TimelineRow) time.Time {
	if r.Kind == question.TimelineKindStation && r.Station == "S/R" {
		return r.Instant
	}
	return r.Instant.Add(59 * time.Second)
}

// nearest is the nearest event: the row whose landing
// is t, else the first event at or after t; a day row never; -1 when every row
// is earlier.
func nearest(rows []question.TimelineRow, t time.Time) int {
	for i, r := range rows {
		if r.Group == nil && landedFor(r).Equal(t) {
			return i
		}
	}
	for i, r := range rows {
		if r.Group == nil && !r.Instant.Before(t) {
			return i
		}
	}
	return -1
}

// draw is the rows through the old screen's renderer
// in the screen's style: the cursor's row while the list takes its keys, the
// day marks and guides, the Moon's colour from the chart text, and `»` on
// the nearest event for the moment drawn.
func (c Config) draw(f door.Facts, width, height int) string {
	body, _ := c.drawScrolled(f, width, height)
	return body
}

// count is the cursor's row of the rows drawn.
func count(f door.Facts) (dialog.Position, bool) {
	rows, ok := door.Answer[Rows](f, Surface)
	if !ok {
		return dialog.Position{}, false
	}
	shown := shownRows(f, rows, viewOf(f, rows))
	return dialog.Position{Cursor: cursorIn(f, rows, shown), Total: len(shown)}, true
}

// drawScrolled is draw and the rows of the list that show.
func (c Config) drawScrolled(f door.Facts, width, height int) (string, pane.Viewport) {
	return c.drawInto(f, width, height, nil)
}

// drawn is the values draw draws, one per row shown.
func (c Config) drawn(f door.Facts, width, height int) []panel.DrawnCell {
	var cells []panel.DrawnCell
	c.drawInto(f, width, height, &cells)
	return cells
}

// drawInto is drawScrolled, each row drawn added to evidence when it is set.
func (c Config) drawInto(f door.Facts, width, height int, evidence *[]panel.DrawnCell) (string, pane.Viewport) {
	rows, ok := door.Answer[Rows](f, Surface)
	if !ok || height <= 0 {
		return "", pane.Viewport{}
	}
	s := f.Sitting()
	at := s.Moment() // the moment drawn: its open day and its nearest event
	v := viewOf(f, rows)
	shown := shownRows(f, rows, v)
	var style term.Style = plain{}
	if s := f.Style(); s != nil {
		style = s
	}
	cur := cursorIn(f, rows, shown)
	return panel.RenderTimeline(panel.TimelineBag{
		Rows:       shown,
		Marked:     marked(shown, v),
		AnyMarked:  len(v.marks) > 0,
		Nearest:    v.nearest(shown, at),
		Search:     panel.TimelineSearch{Show: v.searching && f.Focused() || v.query != "", Open: v.searching && f.Focused(), Query: v.query, Total: searchTotal(rows)},
		ShowCursor: f.Interactive(Surface) && !v.searching,
		Focused:    f.Focused(),
		Cursor:     cur,
		RowOffset:  v.window(f, cur, len(shown), v.listHeight(height, f.Focused())),
		Lead:       true,
		MoonSGR:    c.moonSGR(f),
		InnerW:     width,
		InnerH:     height,
		Style:      style,
		Evidence:   evidence,
	})
}

// searchTotal is the filter line's count of the rows Astrolog printed: the
// list with every day's Moon rows, open or not.
func searchTotal(rows Rows) int {
	return question.PrintedRows(question.GroupRows(rows.timeline, rows.moon, rows.voids, func(string) bool { return true }))
}

// marked is each shown row's mark: a day row is marked when all its Moon
// rows are.
func marked(shown []question.TimelineRow, v view) []bool {
	out := make([]bool, len(shown))
	for i, r := range shown {
		out[i] = v.marks[itemOf(r)]
		if r.Group != nil {
			out[i] = len(r.Group.Children) > 0
			for _, c := range r.Group.Children {
				out[i] = out[i] && v.marks[itemOf(c)]
			}
		}
	}
	return out
}

// nearest is the row `»` is on: the entered row while the moment is still
// where Enter put it, else the nearest event.
func (v view) nearest(shown []question.TimelineRow, at time.Time) int {
	if v.entered != "" && at.Equal(v.landed) {
		for i, r := range shown {
			if itemOf(r) == v.entered {
				return i
			}
		}
	}
	return nearest(shown, at)
}

// moonSGR is the Moon's colour as the chart text draws it.
func (c Config) moonSGR(f door.Facts) string {
	moon, ok := f.Sitting().Lens().Registry.ByName("Moon")
	if !ok {
		return ""
	}
	res, ok := door.Answer[question.Result](f, c.Text)
	if !ok {
		return ""
	}
	return term.ColourOnly(string(res.BodyStyles[moon].Body))
}

// plain is the style outside a screen's Draw (a test's): no colour.
type plain struct{}

func (plain) UseColor() bool                  { return false }
func (plain) UseASCII() bool                  { return false }
func (plain) FocusColour() lipgloss.Color     { return "" }
func (plain) CursorRowColour() lipgloss.Color { return "" }
