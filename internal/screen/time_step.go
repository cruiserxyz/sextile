package screen

import (
	"github.com/cruiserxyz/sextile/internal/screen/features/timeline"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
)

// The time keys, copied from the old screen (play c4607bad internal/ui/
// model.go:934-1091, :1782-1795): `y o w d h m s` step the floating chart
// forward and the capitals back, whatever chart the cursor is on; `n` returns
// it to the clock. The screen resolves the stepped moment in Astrolog's
// calendar and hands the sitting the moment (sitting.StepTime); the chart text
// asked again in apply commits it when its frame lands (text.go onText).

// timeStep is what a step key does: its unit and which way.
type timeStep struct {
	unit sitting.Unit
	by   int
}

// timeStepKeys is each step key's step: the lower case key goes forward and
// the upper case key back, each an action of its own.
var timeStepKeys = map[keys.BindingID]timeStep{
	keys.BindingTimeStepYear:       {sitting.Year, +1},
	keys.BindingTimeStepYearBack:   {sitting.Year, -1},
	keys.BindingTimeStepMonth:      {sitting.Month, +1},
	keys.BindingTimeStepMonthBack:  {sitting.Month, -1},
	keys.BindingTimeStepWeek:       {sitting.Week, +1},
	keys.BindingTimeStepWeekBack:   {sitting.Week, -1},
	keys.BindingTimeStepDay:        {sitting.Day, +1},
	keys.BindingTimeStepDayBack:    {sitting.Day, -1},
	keys.BindingTimeStepHour:       {sitting.Hour, +1},
	keys.BindingTimeStepHourBack:   {sitting.Hour, -1},
	keys.BindingTimeStepMinute:     {sitting.Minute, +1},
	keys.BindingTimeStepMinuteBack: {sitting.Minute, -1},
	keys.BindingTimeStepSecond:     {sitting.Second, +1},
	keys.BindingTimeStepSecondBack: {sitting.Second, -1},
}

// stepDelta is a step as question.StepMoment takes it: years, months and days
// of the calendar, or elapsed time.
func stepDelta(unit sitting.Unit, by int) (years, months, days int, dur time.Duration) {
	switch unit {
	case sitting.Year:
		return by, 0, 0, 0
	case sitting.Month:
		return 0, by, 0, 0
	case sitting.Week:
		return 0, 0, 7 * by, 0
	case sitting.Day:
		return 0, 0, by, 0
	case sitting.Hour:
		return 0, 0, 0, time.Duration(by) * time.Hour
	case sitting.Minute:
		return 0, 0, 0, time.Duration(by) * time.Minute
	case sitting.Second:
		return 0, 0, 0, time.Duration(by) * time.Second
	}
	return 0, 0, 0, 0
}

// timeKey runs a step key or `n` on the main screen; handled is false for any
// other key. With no charts both do nothing. A step that would land before
// Julian Day 0 changes nothing and says why.
func (m Model) timeKey(id keys.BindingID) (next tea.Model, cmd tea.Cmd, handled bool) {
	if id == keys.BindingJumpNow {
		if m.blocked(id) != "" {
			return m, nil, true
		}
		next, cmd = m.timeMoved(sitting.Now{At: m.opt.Now()}, false, true)
		nm, tick := next.(Model).armNowTick()
		return nm, batch(cmd, tick), true
	}
	s, ok := timeStepKeys[id]
	if !ok {
		return m, nil, false
	}
	if !m.sit.HasCharts() {
		return m, nil, true
	}
	years, months, days, dur := stepDelta(s.unit, s.by)
	to := question.StepMoment(m.sit.Target(), m.sit.Place(), years, months, days, dur)
	if question.TooEarly(to) {
		return m.say(door.GroupChart, question.EarliestMoment), nil, true
	}
	next, cmd = m.timeMoved(sitting.StepTime{Unit: s.unit, By: s.by, To: to}, true, true)
	return next, cmd, true
}

// timeMoved applies a move of Now's target as one transaction, the chart text
// asked again in it. A step ends the report's `/` query (old
// clearDetailsFilters); `n` keeps it. A report shown while the chart text is
// asked again waits for it. A key's move (follow)
// sends the Timeline's cursor to the event nearest the new Now, on its line;
// the minute tick's does not (decision 0109).
func (m Model) timeMoved(a sitting.Action, clearQuery, follow bool) (tea.Model, tea.Cmd) {
	if clearQuery {
		m = m.withReportSearch(detailsSearch{})
		m, _ = m.apply(door.ActOf(func(t *door.Act) { timeline.EndFilter(m.facts(), t) }))
	}
	m.pre.step = nil
	if st, ok := a.(sitting.StepTime); ok {
		m.pre.step = &timeStep{unit: st.Unit, by: st.By}
	}
	asked := m.st.Surfaces()[surfaceText].Content.Want
	report, reportOwed := m.reportAt(m.sit.Target())
	m, _ = m.apply(door.ActOf(func(t *door.Act) {
		t.Sitting(a)
		if at := targetOf(a); follow && !at.IsZero() {
			t.Follow(timeline.Surface, at)
		}
	}))
	// The report waits only when its own question moved with Now: a chart's
	// report, or a pair's without Now, is the same question.
	moved, owed := m.reportAt(m.sit.Target())
	if m.st.Surfaces()[surfaceText].Content.Want != asked && !(reportOwed && owed && moved == report) {
		m = m.staleReport()
	}
	return m.keepListening()
}

// floatingTitle is the floating chart's title on its Chart row: `~ Now` while
// it follows the clock, `~` once it has been moved.
func (m Model) floatingTitle() string {
	if m.sit.FollowsClock() {
		return "~ Now"
	}
	return "~"
}

// targetOf is where a move of Now's target puts it.
func targetOf(a sitting.Action) time.Time {
	switch a := a.(type) {
	case sitting.StepTime:
		return a.To
	case sitting.JumpTo:
		return a.At
	case sitting.Now:
		return a.At
	}
	return time.Time{}
}
