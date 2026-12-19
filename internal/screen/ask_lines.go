package screen

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/cruiserxyz/sextile/internal/screen/features/timeline"
	"github.com/cruiserxyz/sextile/internal/screen/state"
)

// drawnAnswer is an answer a panel on screen draws: its key (the surface it
// is accepted on and the want it answers) and the calls it was made from, or,
// with words, the plain words that stand for them (a comparison, the
// Timeline).
type drawnAnswer struct {
	key   string
	calls []string
	words bool
}

// drawnAnswers are the answers the panels on screen draw now, each once, as
// the panels' own bodies decide what they draw: Bodies the frame drawFrame
// gives, the station marks probed for it and the Moon's void word decided for
// it; Aspects the same frame, but on a pair tab the comparison's list, named
// in words; Details the frame's aspect report when Aspects is focused, the
// Timeline's rows in words, the report whose subject is the one under the
// cursor, or what a feature's tab says it draws (door.Tab.Calls). A panel
// folded, out of the layout or under the console draws nothing.
func (m Model) drawnAnswers() []drawnAnswer {
	lay := m.layout()
	if lay == nil {
		return nil
	}
	if r, ok := m.consoleRect(); ok && m.consoleHasKeys() && r.x == 0 {
		// the console stands over the whole main area
		return nil
	}
	drawn := func(id PanelID) bool {
		r, ok := lay.rects[id]
		return ok && r.h > 0 && !lay.folded[id]
	}
	var out []drawnAnswer
	add := func(key string, calls []string, words bool) {
		if len(calls) > 0 && !slices.ContainsFunc(out, func(d drawnAnswer) bool { return d.key == key }) {
			out = append(out, drawnAnswer{key: key, calls: calls, words: words})
		}
	}
	f := m.drawnFrame()
	frameKey := fmt.Sprintf("%s#%d", surfaceText, m.answered[surfaceText].want)
	pairTab := isAspectsPairTab(m.aspectsStrip().activeID())
	pair := func() {
		// the pair the rows are of: another one just chosen waits for its own
		if f != nil && f.cast.pair != "" {
			add(frameKey+"/pair", []string{f.cast.pair}, true)
		}
	}
	if f != nil && drawn(PanelBodies) {
		add(frameKey, f.Calls, false)
		if m.stationsNow() != nil {
			add(fmt.Sprintf("stations#%d", m.answered[surfaceText].want), m.stations.commands, false)
			if m.stations.failed != "" {
				add(frameKey+"/stations", []string{"The search for stations failed, " + m.stations.failed}, true)
			}
		}
		if m.moonRowDrawn(f) && m.voidDecided() {
			add(fmt.Sprintf("void#%d", m.answered[surfaceText].want), m.void.ans.Calls, false)
		}
		if m.moonRowDrawn(f) && m.void.asked.q == m.textAsk && m.void.why != "" {
			add(frameKey+"/void", []string{"The Moon's void time was not read, " + m.void.why}, true)
		}
	}
	// the Aspects list: the frame's calls, and the narrowed list's while the
	// chart shows only its marked planets (shown_aspects.go)
	ownList := func() {
		if m.aspectsFrame() == nil {
			return
		}
		add(frameKey, f.Calls, false)
		if a, ok := m.answered[surfaceAspects].value.(shownAspectsAnswer); ok && m.shownAspectsAsked {
			add(fmt.Sprintf("%s#%d", surfaceAspects, m.answered[surfaceAspects].want), a.calls, false)
		}
	}
	switch {
	case f != nil && drawn(PanelAspects) && !pairTab:
		ownList()
	case drawn(PanelAspects) && pairTab:
		pair()
	}
	if drawn(PanelDetails) && !state.Covered(m.st) {
		switch m.detailsSurface() {
		case surfaceText:
			if f != nil && !pairTab {
				ownList()
			} else if pairTab {
				pair()
			}
		case surfaceReport:
			look := state.LookOf(m.st, surfaceReport)
			a, ok := m.answered[surfaceReport].value.(reportAnswer)
			if ok && a.subject == m.detailsSubjectNow() && look != state.LookBlank && look != state.LookError {
				add(fmt.Sprintf("%s#%d", surfaceReport, m.answered[surfaceReport].want), a.calls, false)
				if a.noStars {
					add(fmt.Sprintf("%s#%d/stars", surfaceReport, m.answered[surfaceReport].want), []string{noStarsLine}, true)
				}
			}
		case timeline.Surface:
			look := state.LookOf(m.st, timeline.Surface)
			rows, ok := m.answered[timeline.Surface].value.(timeline.Rows)
			if ok && look != state.LookBlank && look != state.LookError {
				// a line a kind: opening a day that shows a new kind writes its
				// line alone
				for _, w := range timeline.Words(m.facts(), rows, rows.Name) {
					add(fmt.Sprintf("%s#%d/%s", timeline.Surface, m.answered[timeline.Surface].want, w), []string{w}, true)
				}
			}
		default:
			// a feature's tab names the calls of what it draws
			s := m.detailsSurface()
			for _, ft := range m.features() {
				if ft.Tab != nil && ft.Tab.Surface == s && ft.Tab.Calls != nil && m.answered[s].value != nil {
					add(fmt.Sprintf("%s#%d", s, m.answered[s].want), ft.Tab.Calls(m.facts()), false)
				}
			}
		}
	}
	return out
}

// shownKey is the key an Ask line holds for d: d's own key and the showing,
// the same while d stays drawn and a new one when d is drawn again after it
// left the screen, so a line written at an earlier showing is never held.
func (m Model) shownKey(d drawnAnswer) (string, bool) {
	for _, k := range m.log.drawn {
		if base, _, _ := strings.Cut(k, "@"); base == d.key {
			return k, true
		}
	}
	return d.key + "@" + strconv.Itoa(m.log.showings+1), false
}

// withAsked writes the large Log's Ask lines: for an answer a panel on screen
// draws that it did not draw after the previous input, one line per call,
// each call once, under the action in force; only the lines of answers drawn
// now are held, released before the new lines go in, so the cap never drops a
// line for one that is leaving. The one place Ask lines are written.
func (m Model) withAsked() Model {
	drawn := m.drawnAnswers()
	keys := make([]string, 0, len(drawn))
	var fresh []drawnAnswer
	for _, d := range drawn {
		k, held := m.shownKey(d)
		if !held {
			m.log.showings++
			fresh = append(fresh, drawnAnswer{key: k, calls: d.calls, words: d.words})
		}
		keys = append(keys, k)
	}
	if !slices.Equal(keys, m.log.drawn) {
		m = m.logDrawn(keys)
	}
	act := m.eng.Acting()
	for _, d := range fresh {
		var said []string
		for _, c := range d.calls {
			if slices.Contains(said, c) {
				continue
			}
			said = append(said, c)
			m = m.logAsk(LogLine{Text: c, Action: act.ID, Of: act.Title, Answer: d.key, Words: d.words})
		}
	}
	return m
}

// askBroken says how the large Log's Ask lines differ from the answers on
// screen, both ways: every call of every answer drawn has its line, held and
// under an action, at this showing; and every held line is of an answer drawn
// now, at this showing; "" when they agree.
func (m Model) askBroken() string {
	var keys []string
	for _, d := range m.drawnAnswers() {
		k, held := m.shownKey(d)
		if !held {
			return "the answer " + d.key + " is drawn, the Log was not told"
		}
		keys = append(keys, k)
		for _, c := range d.calls {
			if !slices.ContainsFunc(m.log.lines, func(l LogLine) bool {
				return l.Lane == LaneAsk && l.Held && l.Answer == k && l.Text == c && l.Action != 0
			}) {
				return "the answer " + k + " is drawn, its call has no held line under an action: " + c
			}
		}
	}
	for i, l := range m.log.lines {
		if l.Lane == LaneAsk && l.Held && !slices.Contains(keys, l.Answer) {
			return "the line " + l.Text + " is held, its answer " + l.Answer + " is not drawn now"
		}
		if l.Lane == LaneAsk && l.Held && slices.ContainsFunc(m.log.lines[i+1:], func(o LogLine) bool {
			return o.Lane == LaneAsk && o.Held && o.Answer == l.Answer && o.Text == l.Text
		}) {
			return "the call " + l.Text + " is held twice for " + l.Answer
		}
	}
	return ""
}
