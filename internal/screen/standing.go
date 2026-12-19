package screen

import (
	"slices"
	"strings"

	"github.com/cruiserxyz/sextile/internal/ui/panel"
)

// standingPanels are the panels that have a standing line, in the order the
// large Log lists them.
func standingPanels() []PanelID {
	return []PanelID{PanelStatus, PanelChart, PanelBodies, PanelAspects, PanelDetails}
}

// standingLines are the large Log's standing lines: one per panel drawn
// unfolded on screen, saying what it shows now, from what the panel draws
// from. A panel folded to its one line, or with no room, has none; the Log
// and the console have none.
func (m Model) standingLines() []string {
	lay := m.layout()
	if lay == nil {
		return nil
	}
	var out []string
	for _, id := range standingPanels() {
		if r, ok := lay.rects[id]; !ok || r.h <= 0 || lay.folded[id] {
			continue
		}
		if l := m.standingLine(id); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// standingLine is panel id's standing line: its name, then what it shows.
// A panel whose rows are another version's, dimmed, ends " …" as its
// title does, so the line never names a subject not drawn yet.
func (m Model) standingLine(id PanelID) string {
	old := ""
	if m.rowsOld(id) {
		old = pendingMark
	}
	if id != PanelStatus && (m.st.Bare() != "" || m.sit.Scene().Cursor == nil) {
		return standingName(id) + ": no chart"
	}
	switch id {
	case PanelStatus:
		return tabTitleStatus + ": " + m.sessionLine()
	case PanelChart:
		return tabTitleChart + ": " + m.standingCharts()
	case PanelBodies:
		if t := m.bodiesTitle(); t != tabTitleBodies {
			return tabTitleBodies + ": " + m.namesForNumerals(t) + "'s houses" + old
		}
		return tabTitleBodies + ": " + m.chartCaption() + old
	case PanelAspects:
		strip := m.aspectsStrip()
		t := tabTitleAspects
		if strip.active >= 0 && strip.active < len(strip.tabs) {
			t = strip.tabs[strip.active].Title
		}
		if t == tabTitleAspects {
			return tabTitleAspects + ": " + m.chartCaption() + old
		}
		return tabTitleAspects + ": " + m.namesForNumerals(t) + old
	case PanelDetails:
		strip := m.detailsStrip()
		if strip.active < 0 || strip.active >= len(strip.tabs) {
			return ""
		}
		tab := strip.tabs[strip.active]
		title := m.namesForNumerals(tab.Title)
		switch tab.ID {
		case TabDetailsTimeline:
			month := ""
			if slots := m.sit.Slots(); slots != nil {
				month = slots.Floating().Time.Format("January 2006") + ", "
			}
			return "Details, Timeline: " + month + title
		case TabStatusSession:
			return "Details: " + tabTitleSession
		}
		if strings.HasPrefix(tab.Title, tabTitleInfluence) {
			return "Details, " + title + ": " + m.chartCaption()
		}
		return "Details: " + title
	}
	return ""
}

// standingCharts is what the Chart panel shows: the selected charts in
// order, or the cursor's chart when none is selected, then that chart's
// zodiac and the house system Astrolog said it used (else the one asked).
func (m Model) standingCharts() string {
	sc := m.sit.Scene()
	names := []string{}
	for _, s := range sc.Set {
		names = append(names, slotCaption(s))
	}
	if len(names) == 0 {
		names = []string{slotCaption(sc.Cursor)}
	}
	s := sc.Cursor
	lens := m.sit.OwnLens(s)
	zodiac := lens.ZodiacName()
	if !s.Floating && !lens.ZodiacChosen && s.Chart.Clock.ZodiacSet {
		zodiac = "Tropical"
		if s.Chart.Clock.Zodiac.IsSidereal() {
			zodiac = "Sidereal"
		}
	}
	houses := askedHouses(s, lens)
	if used, ok := m.castHouses(s, lens.Houses); ok {
		houses = used
	}
	return strings.Join(names, " and ") + ", " + strings.ToLower(zodiac) + ", " + houses
}

// namesForNumerals spells each selected chart's numeral in a title as the
// chart's name: "② in ①" is "Anna in Now".
func (m Model) namesForNumerals(title string) string {
	sc := m.sit.Scene()
	cfg := m.style()
	for i, s := range sc.Set {
		title = strings.ReplaceAll(title, panel.NumeralForColour(i+1, cfg), slotCaption(s))
	}
	return title
}

// withStanding hands the large Log the standing lines when they differ from
// the ones it holds: the one place they are written.
func (m Model) withStanding() Model {
	if lines := m.standingLines(); !slices.Equal(lines, m.log.standing) {
		m = m.logStanding(lines)
	}
	return m
}

// standingBroken says how the held standing lines differ from the panels on
// screen: a line for each panel drawn unfolded, named by the panel, and
// none for any other; "" when they agree.
func (m Model) standingBroken() string {
	want := m.standingLines()
	if !slices.Equal(want, m.log.standing) {
		return "the standing lines are " + strings.Join(m.log.standing, " | ") + ", the panels on screen say " + strings.Join(want, " | ")
	}
	lay := m.layout()
	if lay == nil {
		return ""
	}
	for _, id := range standingPanels() {
		r, ok := lay.rects[id]
		drawn := ok && r.h > 0 && !lay.folded[id]
		has := slices.ContainsFunc(want, func(l string) bool { return strings.HasPrefix(l, standingName(id)) })
		if drawn != has {
			return "panel " + string(id) + " drawn " + boolWord(drawn) + ", its standing line " + boolWord(has)
		}
	}
	return ""
}

// standingName is the word a panel's standing line starts with.
func standingName(id PanelID) string {
	switch id {
	case PanelStatus:
		return tabTitleStatus
	case PanelChart:
		return tabTitleChart
	case PanelBodies:
		return tabTitleBodies
	case PanelAspects:
		return tabTitleAspects
	}
	return "Details"
}

func boolWord(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}
