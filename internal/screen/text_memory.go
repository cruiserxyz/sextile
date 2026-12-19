package screen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/sitting"
)

// The chart text's memory, copied from the old screen (play c4607bad
// internal/ui/memory.go): the text surface keeps its last frames in memory,
// keyed by the whole question each was asked for, at most memoryBound, the
// least recently used dropped first. A question it holds is not asked: its
// frame lands at once, in the Update that wanted it, through the same code an
// answer lands by, so Bodies, the moment and the header follow as they would.
// It lives in the Model and nowhere else, and never outlives the program.
//
// The question holds what makes a frame another one: the chart, the moment
// and place, the lens, the comparison, the clock it is printed in and the
// sitting it was asked under. What the question does not hold empties the
// memory: an open chart opened, removed or read again.
//
// Only a frame that drew without complaint is remembered: a failure, or a
// frame with a column that failed, is asked again.

// memoryBound is how many frames the memory holds.
const memoryBound = 64

type memEntry struct {
	q textQuestion
	f chartFrame
	// stations are the frame's station marks once its probe answered
	// (stations.go): a frame from memory brings them and asks nothing.
	stations *stationMarks
}

// textMemory is the memory. It is a value: every operation returns the new
// memory and leaves the one it was called on as it was, so a Model copied
// before an Update never sees what the Update remembered.
type textMemory struct {
	entries []memEntry // the least recently used first
	// charts are the open charts the entries were cast beside (chartsOf).
	charts string
	// checked says charts was read once: before, nothing is held of other
	// charts.
	checked bool
}

func (mem textMemory) index(q textQuestion) int {
	return slices.IndexFunc(mem.entries, func(e memEntry) bool { return e.q == q })
}

// has says the memory holds q, without counting as a use.
func (mem textMemory) has(q textQuestion) bool { return mem.index(q) >= 0 }

// use is q's frame, q now the most recently used.
func (mem textMemory) use(q textQuestion) (chartFrame, textMemory, bool) {
	i := mem.index(q)
	if i < 0 {
		return chartFrame{}, mem, false
	}
	e := mem.entries[i]
	mem.entries = append(slices.Delete(slices.Clone(mem.entries), i, i+1), e)
	return e.f, mem, true
}

// mark keeps sm with q's frame, when the memory holds it.
func (mem textMemory) mark(q textQuestion, sm stationMarks) textMemory {
	i := mem.index(q)
	if i < 0 {
		return mem
	}
	mem.entries = slices.Clone(mem.entries)
	mem.entries[i].stations = &sm
	return mem
}

// marked is the station marks kept with q's frame.
func (mem textMemory) marked(q textQuestion) (stationMarks, bool) {
	i := mem.index(q)
	if i < 0 || mem.entries[i].stations == nil {
		return stationMarks{}, false
	}
	return *mem.entries[i].stations, true
}

// put keeps f under q as the most recently used, dropping the least recently
// used past memoryBound.
func (mem textMemory) put(q textQuestion, f chartFrame) textMemory {
	// the same question's frame again keeps the marks kept with it
	var kept *stationMarks
	if i := mem.index(q); i >= 0 {
		kept = mem.entries[i].stations
	}
	entries := slices.DeleteFunc(slices.Clone(mem.entries), func(e memEntry) bool { return e.q == q })
	entries = append(entries, memEntry{q: q, f: f, stations: kept})
	if len(entries) > memoryBound {
		entries = slices.Clone(entries[len(entries)-memoryBound:])
	}
	mem.entries = entries
	return mem
}

// chartsOf names the sitting's open charts as their files and records say
// them: a chart opened, removed or read again names them otherwise. Their
// order is not named: a reorder keeps what was cast, and a question that a
// reorder
// changes, a new base, is another question.
func chartsOf(s sitting.Sitting) string {
	slots := s.Slots()
	if slots == nil {
		return ""
	}
	var lines []string
	for _, c := range slots.All()[:slots.AnchoredCount()] {
		lines = append(lines, fmt.Sprintf("%v|%q|%v|%v|%v\n", c.Chart.Source, c.Chart.Record, c.Chart.Label, state.InstantOf(c.Time), c.Location))
	}
	slices.Sort(lines)
	return strings.Join(lines, "")
}

// chartsChecked empties the memory when the open charts are not the ones its
// frames were cast beside, and with it the void months and what the prefetch
// found failing.
func (m Model) chartsChecked() Model {
	c := chartsOf(m.sit)
	if c == m.mem.charts {
		m.mem.checked = true
		return m
	}
	if m.mem.checked {
		m = m.forgetMemory()
	}
	m.mem = textMemory{charts: c, checked: true}
	m.pre.failed = nil
	return m
}

// forgetMemory empties what the screen remembered: the chart text's frames,
// the narrowed Aspects lists, and what the prefetch found failing. A resize or
// an Esc that takes Details off the screen goes through it as a chart pick
// does. The Moon's lane stays: its answer is of the frame still drawn. So do
// the void months, kept while Sextile runs (voidHold).
func (m Model) forgetMemory() Model {
	m.mem = textMemory{charts: m.mem.charts, checked: m.mem.checked}
	m.shownAspectsMem = &shownAspectsMemory{}
	m.pre.failed = nil
	return m
}

// remembered keeps a frame that landed under the question it was asked for.
func (m Model) remembered(msg textMsg) Model {
	if msg.err != nil {
		return m
	}
	for _, c := range msg.res.columns {
		if c.Err != nil {
			return m
		}
	}
	m = m.chartsChecked()
	m.mem = m.mem.put(msg.q, msg.res)
	return m
}

// adoptText lands q's remembered frame at once as
// the answer of a new want: the text row fences what it had out, so no answer
// of an earlier run can land after it, and the surface asked anew is answered
// in the same Update.
func (m Model) adoptText(q textQuestion, f chartFrame) Model {
	w := m.text.Answered()
	m.st, _ = state.Step(m.st, state.Want{Surface: surfaceText, W: w, Identity: true})
	a := state.Answer{Surface: surfaceText, W: w, OK: true, Items: bodyItems(f.Result), NowRow: -1, Chart: q.chart, Of: q.of}
	m = m.onText(textMsg{answer: a, res: f, anchored: q.anchored, q: q})
	return m.releaseReader()
}
