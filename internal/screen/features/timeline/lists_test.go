package timeline

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/astrologstyle"
	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// The Timeline's lists (item 7a) with their searches faked: what is asked,
// what lands, and how it is grouped and drawn.

var berlin = location.PlaceInfo{Name: "Berlin", Lat: 52.52, Lon: 13.4, TZ: "Europe/Berlin"}

// utc is a minute of November 2026 in UTC; Berlin is an hour ahead.
func utc(d, h, mi int) time.Time { return time.Date(2026, time.November, d, h, mi, 0, 0, time.UTC) }

// novSitting is Now in Berlin on 20 November 2026 at 03:45 local, an open
// chart above it.
func novSitting(t *testing.T) sitting.Sitting {
	t.Helper()
	return novSittingIn(t, question.Hellenistic)
}

// novSittingIn is novSitting under lens.
func novSittingIn(t *testing.T, lens question.Lens) sitting.Sitting {
	t.Helper()
	slots, err := store.NewSlots(utc(20, 2, 45), berlin)
	if err != nil {
		t.Fatal(err)
	}
	when := time.Date(1995, 9, 23, 16, 0, 0, 0, time.UTC)
	if err := slots.AddAnchored(store.SessionChart{ID: "anna", Name: "Anna", When: when, Place: berlin}, when, berlin); err != nil {
		t.Fatal(err)
	}
	s := sitting.Apply(sitting.New(), sitting.ChartsSetUp{Slots: slots, Lens: lens})
	return sitting.Apply(s, sitting.CursorTo{Index: 1})
}

// row is a row as the parser leaves it: Berlin's wall clock in its columns.
func row(at time.Time, kind question.TimelineKind, line string) question.TimelineRow {
	local := at.In(time.FixedZone("CET", 3600))
	r := question.TimelineRow{Instant: at, Line: line, Kind: kind, Weekday: local.Format("Mon"),
		Date: fmt.Sprintf("%2d/%2d/%d", local.Month(), local.Day(), local.Year()), Time: strings.ToLower(local.Format("3:04PM"))}
	// the event's columns, as the parser cuts them: the body, then the rest
	if f := strings.Fields(line); len(f) > 3 {
		r.Body, r.Rest = f[3], strings.Join(f[4:], " ")
	}
	return r
}

// lists is a faked pair of lists and the void owner's periods, counting the
// searches.
type lists struct {
	sky, moon []question.TimelineRow
	voids     []question.VoidPeriod
	skyErr    error
	moonErr   error
	// the parts of the two lists that failed, and what they left out
	skyFailed, moonFailed []question.TimelineFailure
	left                  question.LeftOut
	searches              int
}

func (l *lists) config() Config {
	return Config{
		Search: func(_ context.Context, req question.TimelineRequest) (question.TimelineResult, error) {
			l.searches++
			if req.Moon {
				return question.TimelineResult{Rows: l.moon, Failures: l.moonFailed, LeftOut: l.left}, l.moonErr
			}
			return question.TimelineResult{Rows: l.sky, Failures: l.skyFailed, LeftOut: l.left}, l.skyErr
		},
		Voids: func(context.Context, time.Time, time.Time, *time.Location, question.VoidFrame) (question.VoidList, error) {
			return question.VoidList{Known: true, Periods: l.voids}, nil
		},
	}
}

// landed is what the tab's question for s lands: its verbs, and its rows.
func landed(t *testing.T, c Config, s sitting.Sitting) ([]door.Op, Rows) {
	t.Helper()
	q, ok := c.ask(door.NewFacts(s, state.State{}, nil, 132, 40))
	if !ok {
		t.Fatal("the Timeline asked nothing")
	}
	ops := door.ActOf(q.Run(context.Background())).Ops()
	for _, op := range ops {
		if l, ok := op.(door.LandOp); ok {
			return ops, l.Value.(Rows)
		}
	}
	t.Fatalf("nothing landed: %v", ops)
	return nil, Rows{}
}

// facts is s with rows as the Timeline's answer, the cursor on row cur.
func facts(s sitting.Sitting, rows Rows) door.Facts {
	return door.NewFacts(s, state.State{}, map[state.Surface]any{Surface: rows}, 132, 40)
}

// The Moon's rows come under a day row for each day; Now's day is open, the
// other closed; the day a void starts says "v/c from" its time, and the void
// owner, not a mark, decides it: the period starts on a row with no mark.
func TestTheMoonsRowsGroupUnderDaysNowsDayOpen(t *testing.T) {
	l := &lists{
		sky: []question.TimelineRow{
			row(utc(19, 9, 0), question.TimelineKindAspect, "Thu 11/19/2026 10:00am     Sun (Sco) Squ [Aqu] Mars"),
			row(utc(20, 11, 0), question.TimelineKindAspect, "Fri 11/20/2026 12:00pm     Sun (Sco) Tri [Pis] Saturn"),
		},
	}
	m19 := row(utc(19, 5, 0), question.TimelineKindAspect, "Thu 11/19/2026  6:00am    Moon (Leo) Tri [Sag] Jupiter")
	m20a := row(utc(20, 1, 46), question.TimelineKindAspect, "Fri 11/20/2026  2:46am    Moon (Vir) Sex [Can] Jupiter")
	m20b := row(utc(20, 5, 52), question.TimelineKindIngress, "Fri 11/20/2026  6:52am    Moon (Vir) --> Libra")
	m20b.Sign = "Libra"
	l.moon = []question.TimelineRow{m19, m20a, m20b}
	l.voids = []question.VoidPeriod{{Start: m20a.Instant, End: m20b.Instant, From: astrolog.TimelineRow{Date: m20a.Date, Time: m20a.Time}}}
	_, rows := landed(t, l.config(), novSitting(t))
	var days []question.TimelineRow
	for _, r := range rows.shown {
		if r.Group != nil {
			days = append(days, r)
		}
	}
	if len(days) != 2 {
		t.Fatalf("%d day rows, want 2: %+v", len(days), rows.shown)
	}
	if days[0].Group.Open || !days[1].Group.Open {
		t.Errorf("open: 19th %v, 20th %v; want only Now's day, the 20th", days[0].Group.Open, days[1].Group.Open)
	}
	if got := days[1].Group.VoidFrom; got != "2:46am" {
		t.Errorf("the 20th says v/c from %q, want 2:46am from the owner's period", got)
	}
	children := 0
	for _, r := range rows.shown {
		if r.Parent == days[1].Date {
			children++
			if r.Guide != question.GuideVoid && r.Guide != question.GuideLast {
				t.Errorf("%q in the void has guide %v", r.Line, r.Guide)
			}
		}
	}
	if children != 2 {
		t.Errorf("Now's open day shows %d Moon rows, want 2", children)
	}
	if l.searches != 2 {
		t.Errorf("%d searches, want the Timeline and the Moon list", l.searches)
	}
}

// Two events printed alike are two rows: each is known by its identity.
func TestTwoEventsWithEqualTextAreTwoRows(t *testing.T) {
	line := "Fri 11/20/2026 12:00pm     Sun (Sco) Tri [Pis] Saturn"
	a, b := row(utc(20, 11, 0), question.TimelineKindAspect, line), row(utc(21, 11, 0), question.TimelineKindAspect, line)
	if itemOf(a) == itemOf(b) {
		t.Fatalf("two events of equal text share the item %q", itemOf(a))
	}
	l := &lists{sky: []question.TimelineRow{a, b}}
	ops, _ := landed(t, l.config(), novSitting(t))
	for _, op := range ops {
		if land, ok := op.(door.LandOp); ok && land.Items[0] == land.Items[1] {
			t.Errorf("the landed items are equal: %q", land.Items)
		}
	}
}

// A step inside the month asks the same question; `»` follows the moment.
// A step into December asks another.
func TestAStepInsideTheMonthAsksNothingAndMovesTheNearest(t *testing.T) {
	l := &lists{sky: []question.TimelineRow{
		row(utc(19, 9, 0), question.TimelineKindAspect, "Thu 11/19/2026 10:00am     Sun (Sco) Squ [Aqu] Mars"),
		row(utc(21, 9, 0), question.TimelineKindAspect, "Sat 11/21/2026 10:00am     Sun (Sag) Squ [Aqu] Mars"),
		row(utc(22, 9, 0), question.TimelineKindAspect, "Sun 11/22/2026 10:00am     Sun (Sag) Tri [Pis] Saturn"),
	}}
	c := l.config()
	s := novSitting(t)
	key := func(s sitting.Sitting) any {
		q, _ := c.ask(door.NewFacts(s, state.State{}, nil, 132, 40))
		return q.Key
	}
	_, rows := landed(t, c, s)
	before := c.draw(facts(s, rows), 120, 10)
	later := utc(21, 10, 0) // past the 21st's event: » goes to the 22nd
	stepped := sitting.Apply(s, sitting.StepTime{Unit: sitting.Day, By: 1, To: later})
	stepped = sitting.Apply(stepped, sitting.MomentLanded{At: later})
	if key(stepped) != key(s) {
		t.Error("a step inside November asks again")
	}
	after := c.draw(facts(stepped, rows), 120, 10)
	if before == after || !strings.Contains(after, "»") {
		t.Errorf("» did not move:\n%s\n--\n%s", before, after)
	}
	dec := sitting.Apply(s, sitting.StepTime{Unit: sitting.Month, By: 1, To: time.Date(2026, 12, 20, 2, 45, 0, 0, time.UTC)})
	if key(dec) == key(s) {
		t.Error("a step into December asks nothing")
	}
}

// Selecting charts into a comparison and changing the lens each ask anew:
// the comparison's transits are of every selected open chart.
func TestASelectionAndALensChangeAskAnew(t *testing.T) {
	c := (&lists{}).config()
	s := novSitting(t)
	key := func(s sitting.Sitting) any {
		q, _ := c.ask(door.NewFacts(s, state.State{}, nil, 132, 40))
		return q.Key
	}
	base := key(s)
	compared := sitting.Apply(s, sitting.SelectionToggled{Index: 0})
	compared = sitting.Apply(compared, sitting.SelectionToggled{Index: 1})
	if !compared.Scene().Comparing {
		t.Fatal("fixture: no comparison")
	}
	if key(compared) == base {
		t.Error("a comparison asks the sky's list alone")
	}
	if in, _ := key(compared).(inputs); !strings.Contains(in.natals, "Anna") {
		t.Errorf("the comparison's question does not name its charts: %q", in.natals)
	}
	req, _, _ := request(compared)
	if len(req.Natals) != 1 || req.Natals[0].Numeral != 1 {
		t.Errorf("the comparison's natals are %+v, want Anna as ①", req.Natals)
	}
	if key(sitting.Apply(s, sitting.Now{At: utc(20, 2, 45)})) != base {
		t.Error("the same inputs ask again")
	}
}

// A failed search lands no list for its inputs, never an older one, and the
// Log says so.
func TestAFailedSearchLandsNoList(t *testing.T) {
	l := &lists{skyErr: errors.New("astrolog exec: exit status 3")}
	ops, rows := landed(t, l.config(), novSitting(t))
	if rows.Len() != 0 {
		t.Errorf("a failed search drew %d rows", rows.Len())
	}
	said := false
	for _, op := range ops {
		if s, ok := op.(door.SayOp); ok && strings.HasPrefix(s.Say.Line, "the events could not be read, ") {
			said = true
		}
	}
	if !said {
		t.Errorf("the failure is not said: %v", ops)
	}
}

// coloured is a screen's style with colours on.
type coloured struct{ plain }

func (coloured) UseColor() bool { return true }

// With colours on the Timeline draws as the old screen did: the day rows'
// lead mark in the Moon's colour, read from the chart text's body styles.
func TestTheTimelineDrawsInTheScreensColours(t *testing.T) {
	m20 := row(utc(20, 1, 46), question.TimelineKindAspect, "Fri 11/20/2026  2:46am    Moon (Vir) Sex [Can] Jupiter")
	l := &lists{
		sky:  []question.TimelineRow{row(utc(20, 11, 0), question.TimelineKindAspect, "Fri 11/20/2026 12:00pm     Sun (Sco) Tri [Pis] Saturn")},
		moon: []question.TimelineRow{m20},
	}
	c := l.config()
	c.Text = "text"
	lens := question.Hellenistic
	lens.Registry = aspect.Registry{{Object: aspect.Object{Number: 1, Name: "Moon"}}}
	s := novSittingIn(t, lens)
	_, rows := landed(t, c, s)
	moon, ok := s.Lens().Registry.ByName("Moon")
	if !ok {
		t.Fatal("fixture: the registry names no Moon")
	}
	text := question.Result{BodyStyles: astrologstyle.Bodies{moon: {Body: "\x1b[38;5;12m"}}}
	f := door.NewFacts(s, state.State{}, map[state.Surface]any{Surface: rows, "text": text}, 132, 40).WithDrawing(coloured{}, true)
	body := c.draw(f, 120, 10)
	if !strings.Contains(body, "38;5;12") {
		t.Errorf("no row is drawn in the Moon's colour:\n%q", body)
	}
	if plainBody := c.draw(door.NewFacts(s, state.State{}, map[state.Surface]any{Surface: rows, "text": text}, 132, 40), 120, 10); strings.Contains(plainBody, "38;5;12") {
		t.Error("the Moon's colour drawn with colours off")
	}
}

// Each search asks for its chart's shown planets: the sky for Now's marks,
// each natal's transits for that chart's own, and a chart with none for all.
func TestEachSearchAsksForItsChartsShownPlanets(t *testing.T) {
	s := novSitting(t)
	s = sitting.Apply(s, sitting.SelectionToggled{Index: 0})
	s = sitting.Apply(s, sitting.SelectionToggled{Index: 1})
	floating := len(s.Slots().All()) - 1
	s = sitting.Apply(s, sitting.BodyMarked{Index: 0, Object: aspect.Object{Number: 5, Name: "Mars"}, Marked: true})
	s = sitting.Apply(s, sitting.BodyMarked{Index: floating, Object: aspect.Object{Number: 1, Name: "Sun"}, Marked: true})
	req, _, ok := request(s)
	if !ok || len(req.Natals) == 0 {
		t.Fatalf("fixture: no natal searched: %+v", req.Natals)
	}
	if got := req.Lens.Objects.Only.Members(); !slices.Equal(got, []int{1}) {
		t.Errorf("the sky is searched for %v, want Now's marks [1]", got)
	}
	if got := req.Natals[0].Objects.Only.Members(); !slices.Equal(got, []int{5}) {
		t.Errorf("chart ① is searched for %v, want its marks [5]", got)
	}
}

// A part of the list that could not be read is said in the Log, each once, and
// the tab declares it (Tab.Unread), so its title is marked: the rows that were
// read never pass for all of them.
func TestAPartNotReadIsDeclaredAndSaid(t *testing.T) {
	boom := errors.New("astrolog exec: exit status 3")
	failed := func(numeral int, src astrolog.TimelineSource) question.TimelineFailure {
		return question.TimelineFailure{Numeral: numeral, Search: src.Switch(), Err: boom}
	}
	s := sitting.Apply(sitting.Apply(novSitting(t), sitting.SelectionToggled{Index: 0}), sitting.SelectionToggled{Index: 1})
	for name, c := range map[string]struct {
		lists lists
		said  []string
	}{
		"all read": {lists{}, nil},
		"Anna's transits, in two parts, her returns": {
			lists{skyFailed: []question.TimelineFailure{failed(1, astrolog.TimelineTransit), failed(1, astrolog.TimelineTransit), failed(1, astrolog.TimelineReturn)}},
			[]string{"the transits to Anna", "Anna's returns"}},
		"the sky":              {lists{skyFailed: []question.TimelineFailure{failed(0, astrolog.TimelineSky)}}, []string{"the events of the sky"}},
		"the Moon's transits":  {lists{moonFailed: []question.TimelineFailure{failed(1, astrolog.TimelineTransit)}}, []string{"the Moon's transits to Anna"}},
		"the whole Moon list":  {lists{moonErr: boom}, []string{"the Moon's rows"}},
		"the Moon, turned off": {lists{moonErr: astrolog.ErrExpressionsOff}, nil},
		"everything":           {lists{skyErr: boom}, []string{"the events"}},
	} {
		t.Run(name, func(t *testing.T) {
			ops, rows := landed(t, c.lists.config(), s)
			var said, want []string
			for _, op := range ops {
				if o, ok := op.(door.SayOp); ok && strings.Contains(o.Say.Line, "could not be read, ") {
					said = append(said, o.Say.Line)
				}
			}
			for _, w := range c.said {
				want = append(want, w+" could not be read, "+boom.Error())
			}
			if !slices.Equal(said, want) {
				t.Errorf("the Log says %q, want %q", said, want)
			}
			if got := Feature(c.lists.config()).Tab.Unread(facts(s, rows)); got != (len(want) > 0) {
				t.Errorf("the tab declares a part unread: %v, want %v", got, len(want) > 0)
			}
		})
	}
}

// The large Log names the bodies the searches left out for lack of data, with
// Astrolog's own line, each once though the Moon's list left them out too.
func TestTheWordsNameTheBodiesLeftOut(t *testing.T) {
	l := &lists{left: question.LeftOut{Bodies: []string{"Chiron", "Io"}, Lines: []string{"jd 1705442.5 outside"}}}
	s := novSitting(t)
	_, rows := landed(t, l.config(), s)
	want := []string{"The Timeline leaves out Chiron, Io, Astrolog has no data in November 2026", "Astrolog said: jd 1705442.5 outside"}
	if got := Words(facts(s, rows), rows, rows.Name); !slices.Equal(got, want) {
		t.Errorf("the words are %q, want %q", got, want)
	}
}
