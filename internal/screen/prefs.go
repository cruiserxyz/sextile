package screen

import (
	"slices"
	"strings"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/settings"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
)

// applySettings takes the settings in force at start (Options.Settings):
// Now's place comes with the message, the rest is applied here. The lens's
// house system, zodiac and Node take the file's value only where it sets one;
// the clock and the settings are held, and every question that prints a time
// is made with that clock; each note is one report.
func (m Model) applySettings(s settings.Settings) Model {
	if hs, ok := s.Houses(); ok {
		m.lens.Houses = hs
	}
	if z, ok := s.Zodiac(); ok {
		m.lens.Zodiac = z
	}
	if f, ok := s.Nodes(); ok {
		m.lens.Objects.Nodes = f
	}
	m.held = s
	for _, n := range s.Notes {
		m = m.say(door.GroupSettings, n)
	}
	return m
}

// display puts what the settings popup changed in force at once: the form of
// the houses and the clock. The file took the value before this runs; the
// held settings, the one owner of both, take the keys written as they were
// written (settings.Written), with no second read that could fail and leave
// them behind. The chart text, the reports and the lists are asked again with
// a new clock (their questions carry it), and no cast made with the old one
// is kept.
func (m Model) display(d door.Display) Model {
	var pairs [][2]string
	if word, _ := m.held.HousesShownAs(); d.HouseForm != "" && d.HouseForm != word {
		pairs = append(pairs, [2]string{"chart.houses_shown_as", d.HouseForm})
	}
	if d.Hours12 != m.held.Hours12() {
		pairs = append(pairs, [2]string{"clock.hours", map[bool]string{true: "12", false: "24"}[d.Hours12]})
	}
	if d.DayFirst != m.held.DayFirst() {
		pairs = append(pairs, [2]string{"clock.dates", map[bool]string{true: "day-first", false: "month-first"}[d.DayFirst]})
	}
	if len(pairs) == 0 {
		return m
	}
	was := m.clock()
	keys := make([]string, len(pairs))
	for i, kv := range pairs {
		keys[i] = kv[0]
	}
	if w, err := settings.Written(pairs); err == nil {
		m.held = m.held.Take(w, keys...)
	} else {
		m = m.takeSettings(keys...)
	}
	if m.clock() != was {
		m.results = nil
		m.givenUp.empty()
		m = m.staleReport()
	}
	return m
}

// clockOf is the clock the settings spell times in.
func clockOf(s settings.Settings) question.ClockPref {
	return question.ClockPref{Hours12: s.Hours12(), DayFirst: s.DayFirst()}
}

// clock is the clock in force: the held settings' (their one owner).
func (m Model) clock() question.ClockPref { return clockOf(m.held) }

// houseForm is how Bodies shows the houses: the held settings' form, the
// default where they set none.
func (m Model) houseForm() panel.HouseForm {
	word, _ := m.held.HousesShownAs()
	f, _ := parseHouseForm(word)
	return f
}

// staleWant is the want of a report that waits for the chart text of its new
// clock: no run answers it, so it stays dimmed until the real question is asked.
const staleWant = ^uint64(0)

// staleReport marks the report the screen keeps waiting, whether Details
// shows it now or its tab is hidden (it would show again on return), and
// whether or not its new question can be asked yet (it waits for the chart
// text); it cancels the run of the old clock.
func (m Model) staleReport() Model {
	if m.st.Start() != state.Ready {
		return m
	}
	if k := m.st.Surfaces()[surfaceReport].Content.Kind; k != state.Landed && k != state.Waiting {
		return m
	}
	m.reportRow.Fence()
	m.reportHasAsked = false
	m.st, _ = state.Step(m.st, state.Want{Surface: surfaceReport, W: staleWant, Identity: true})
	return m
}

// reportStale says the report waits only for its new clock's question, which
// the chart text (or a pair's casts) still holds back.
func (m Model) reportStale() bool {
	if m.st.Surfaces()[surfaceReport].Content.Want != staleWant {
		return false
	}
	if m.st.Surfaces()[surfaceText].Content.Kind == state.Waiting {
		return true
	}
	sc := m.sit.Scene()
	return m.focused() == PanelBodies && sc.Pair != nil && m.pairBodiesOf(sc).pending
}

// takeSettings holds keys as the settings file holds them now, after a write
// of the popup or of `,cd` landed, and every other setting as it was: what is
// in force changes by what Sextile wrote, never by an outside edit made
// meanwhile. A file that cannot be read leaves the held ones, and is said.
func (m Model) takeSettings(keys ...string) Model {
	if len(keys) == 0 {
		return m
	}
	// an absent file is read as empty settings: a key it no longer sets is
	// not held set
	s, _, err := settings.Read()
	if err != nil {
		return m.notify("Your settings were written, but the file could not be read back.")
	}
	m.held = m.held.Take(s, keys...)
	return m
}

// settingsWritten holds o's keys as the file read after the write has them,
// and sets the sitting's defaults from what is then held, never from what a
// chooser chose: held settings, defaults and file agree after every outcome.
func (m Model) settingsWritten(o door.SettingsWrittenOp) Model {
	m.held = m.held.Take(o.Read, o.Keys...)
	var a sitting.DefaultChosen
	if placeWritten(o) && m.sit.HasCharts() {
		if c, ok := m.held.Place(); ok {
			if res, err := location.Resolve([]location.Candidate{c}, m.atlas); err == nil {
				m.sit = sitting.Apply(m.sit, sitting.PlaceChosen{Place: res.Place})
			}
		}
	}
	for _, k := range o.Keys {
		switch k {
		case "chart.houses":
			h, _ := m.held.Houses()
			a.Houses = &h
		case "chart.zodiac":
			z, _ := m.held.Zodiac()
			a.Zodiac = &z
		case "chart.nodes", "chart.lilith":
			n, _ := m.held.Nodes()
			a.Nodes = &n
		case "chart.aspects", "chart.bodies":
			var d fileSets
			m, d = m.defaultsOf(m.held, m.sit.Lens())
			if k == "chart.aspects" {
				a.Aspects = &d.Aspects
			} else {
				a.Bodies = &d.Bodies
			}
		}
	}
	if a != (sitting.DefaultChosen{}) {
		m.sit = sitting.Apply(m.sit, a)
	}
	return m
}

// placeWritten says o wrote Now's city: Now moves to the city the file then
// holds, the open charts keep theirs.
func placeWritten(o door.SettingsWrittenOp) bool {
	return slices.ContainsFunc(o.Keys, func(k string) bool { return strings.HasPrefix(k, "place.") })
}

// houseFormInfo is what the Shown as part and the settings file know about a form.
type houseFormInfo struct {
	form panel.HouseForm
	// value is the word the settings file carries (settings.HouseForms).
	value string
	title string
}

// houseForms lists the forms in the order the Shown as part shows them. The
// reference page (docs/REFERENCE.md, House display) says each in words.
var houseForms = []houseFormInfo{
	{panel.HouseAngularity, "angularity", "Angularity at a glance"},
	{panel.HouseQuadrants, "quadrants", "True quadrants"},
	{panel.HouseNumber, "number", "Plain number"},
	{panel.HouseMarked, "marked", "Number + angularity"},
}

// parseHouseForm reads the word the settings file carries.
func parseHouseForm(s string) (panel.HouseForm, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, i := range houseForms {
		if i.value == s {
			return i.form, true
		}
	}
	return panel.HouseAngularity, false
}

// style is the terminal style in force: the start's, with the colours the
// held settings set (their one owner), read at each use.
func (m Model) style() Config {
	c := m.opt.Config
	c.FocusColourName, c.CursorRowColourName = m.held.FocusColour(), m.held.CursorRowColour()
	return c
}
