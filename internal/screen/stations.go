package screen

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/ask"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// The station marks of Bodies' speed lane: once the chart text has landed, the
// probe of
// question.StationMarks is asked for that frame's own chart at its own moment,
// place and lens, by the old argv (positions only, one UT day
// later). Its answer is taken only while the text still answers the question
// it was asked for: a probe that lands after the cursor's chart or moment
// changed is dropped, and so is one that lands out of order. With no slow
// body the rule makes no call at all. The marks are kept with their frame in
// the text memory: a frame from memory brings its marks and asks nothing, as
// the old screen's cached frame did.

// stationAsk is one probe: the text question whose frame it marks, with
// what the probe needs of that frame.
type stationAsk struct {
	q textQuestion
}

// stationMarks are the marks of the frame of q, the probe's command, and why
// the probe failed, "" when it did not.
type stationMarks struct {
	q        textQuestion
	marks    map[int]question.Station
	commands []string
	failed   string
}

type stationsMsg struct {
	ask      stationAsk
	marks    map[int]question.Station
	commands []string
	err      error
}

type stationRow = ask.Row[stationAsk, stationsMsg, tea.Msg]

// stationProbe is the probe the row runs; a test puts a stub in its place.
var stationProbe = question.StationMarks

func newStationRow(e *ask.Engine[tea.Msg]) *stationRow {
	return ask.NewRow(e, ask.Config{Policy: ask.Hard, Priority: astrolog.PriorityText, Name: "stations"},
		func(l ask.Landing[stationAsk, stationsMsg]) tea.Msg {
			v := l.Value
			v.ask, v.err = l.Attempt.Question, l.Err
			return v
		})
}

// stationCandidates says a frame's bodies need a probe (question.StationCandidates);
// a test's probe stub replaces it with its own.
var stationCandidates = question.StationCandidates

// askStations asks the probe for the frame of q that has just landed: q's own
// chart, at the moment the frame was cast for, as the old screen probed
// inside the cast. A frame whose chart is no longer open asks none.
func (m Model) askStations(q textQuestion, positions []aspect.Position) Model {
	slot := m.slotOf(q)
	if slot == nil || m.stationsRow == nil || m.opt.NoLane {
		return m
	}
	if sm, ok := m.mem.marked(q); ok {
		m.stations = sm
		return m
	}
	at, place := slot.Time, slot.Location
	if !q.anchored {
		at, place = q.nowAt.Time(), m.sit.Place()
	}
	lens := m.sit.OwnLens(slot)
	if !stationCandidates(positions, lens.Registry) {
		// no body near a station: no probe, as the old frame asked none
		m.stations = stationMarks{q: q}
		m.mem = m.mem.mark(q, m.stations)
		return m
	}
	pos := append([]aspect.Position(nil), positions...)
	m.stationsRow.Identity(stationAsk{q: q}, func(ctx context.Context) (stationsMsg, error) {
		marks, cmds, err := stationProbe(ctx, nil, pos, at, place, lens)
		return stationsMsg{marks: marks, commands: cmds}, err
	})
	return m
}

// slotOf is the slot q was asked for: the floating chart for a question of
// Now, else the open chart of q's identity; nil when none is open.
func (m Model) slotOf(q textQuestion) *store.Slot {
	slots := m.sit.Slots()
	if slots == nil {
		return nil
	}
	for _, s := range slots.All() {
		if q.anchored && !s.Floating && slotIdentity(s) == q.chart || !q.anchored && s.Floating {
			return s
		}
	}
	return nil
}

// onStations takes a probe's marks while the text answers the question it was
// asked for; a failed probe marks its bodies unknown, says why in the large
// Log, and is not remembered, so the frame asks again when it comes back.
func (m Model) onStations(msg stationsMsg) Model {
	if msg.ask.q != m.textAsk {
		return m
	}
	m.stations = stationMarks{q: msg.ask.q, marks: msg.marks, commands: msg.commands}
	if msg.err != nil {
		m.stations.failed = failureReason(msg.err, answerFallback)
		return m
	}
	m.mem = m.mem.mark(msg.ask.q, m.stations)
	return m
}

// stationsNow are the marks of the frame Bodies draws, nil when none was
// probed for it.
func (m Model) stationsNow() map[int]question.Station {
	if m.stations.q != m.textAsk || m.textFrame == nil {
		return nil
	}
	return m.stations.marks
}

// panelStations are marks as the panel draws them.
func panelStations(marks map[int]question.Station) map[int]panel.Station {
	if len(marks) == 0 {
		return nil
	}
	out := make(map[int]panel.Station, len(marks))
	for n, s := range marks {
		switch s {
		case question.StationRetro:
			out[n] = panel.StationRetro
		case question.StationDirect:
			out[n] = panel.StationDirect
		case question.StationUnknown:
			out[n] = panel.StationUnknown
		}
	}
	return out
}
