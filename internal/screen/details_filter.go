package screen

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/astrologstyle"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/ui/menu"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
)

// The report's `/` line, copied from the old screen (play c4607bad
// internal/ui/details_filter.go and search_line.go): on a report whose text
// holds one list, `/` opens a line on the panel's last row; typing keeps the
// list's records that match, whole; Enter keeps the query, Esc puts back the
// query and the scroll the line opened with.

// detailsSearch is the report's query and its line. before is what the line
// found when it opened.
type detailsSearch struct {
	query     string
	searching bool
	before    struct {
		query  string
		scroll int
	}
	// forPlace is the view the query was typed for: another subject clears it.
	forPlace detailsPlace
}

// detailsGrammar is the row grammar the report on screen declares: the
// Aspects panel's own list is own-chart rows, its pair tabs are comparison
// rows; a Bodies report is a single-chart list, or a comparison one while the
// cursor's chart is compared; the Chart report and the other tabs declare
// nothing.
func (m Model) detailsGrammar() question.ReportGrammar {
	if m.detailsActive() != TabDetailsReport {
		return question.GrammarNone
	}
	switch m.focused() {
	case PanelAspects:
		if isAspectsPairTab(m.aspectsStrip().activeID()) {
			return question.GrammarCrossAspects
		}
		return question.GrammarAspects
	case PanelBodies:
		if m.sit.Scene().Pair != nil {
			return question.GrammarCrossAspects
		}
		return question.GrammarAspects
	}
	return question.GrammarNone
}

// detailsFilterable is whether `/` has a list to act on.
func (m Model) detailsFilterable() bool {
	body, _, blank, notice := m.detailsTextBody()
	if blank || notice != "" {
		return false
	}
	_, ok := question.ReportListSpans(body.Text, m.detailsGrammar())
	return ok
}

// detailsQuery is the query that belongs to what Details shows now.
func (m Model) detailsQuery() detailsSearch {
	if m.reportSearch().forPlace != m.detailsPlaceNow() {
		return detailsSearch{}
	}
	return m.reportSearch()
}

// detailsSearchLine says the report's last row is the query line: open (only
// while Details has the keyboard) or showing a kept query, and only where the
// text has a list.
func (m Model) detailsSearchLine() bool {
	q := m.detailsQuery()
	return ((q.searching && m.st.Focus().Details.Attached) || q.query != "") && m.detailsFilterable()
}

// detailsSearchOpen is the line open and owning the keyboard.
func (m Model) detailsSearchOpen() bool {
	return m.detailsQuery().searching && m.st.Focus().Details.Attached && m.detailsShown() && m.detailsSearchLine()
}

// detailsViewOf is the report's lines under the query. With no query it is
// the report as printed, byte for byte. The query, the list and its records
// are read in the text; the lines are body.Shown(), line for line the same.
func (m Model) detailsViewOf(body astrologstyle.Report) panel.ViewLines {
	text, lines := panel.ReportLines(body.Text), panel.ReportLines(body.Shown())
	spans, ok := question.ReportListSpans(body.Text, m.detailsGrammar())
	if !ok {
		return panel.ViewLines{Lines: lines}
	}
	v := panel.ViewLines{Lines: lines, Line: m.detailsSearchLine(), Shown: len(spans.Records), Total: len(spans.Records)}
	query := m.detailsQuery().query
	if query == "" {
		return v
	}
	recs := make([]string, len(spans.Records))
	for i, r := range spans.Records {
		recs[i] = strings.Join(text[r.Start:r.End], " ")
	}
	kept, n, total := menu.Filter{Query: query}.Apply(recs, 0)
	out := make([]string, 0, len(lines))
	out = append(out, lines[spans.Header.Start:spans.Header.End]...)
	if n == 0 && total > 0 {
		out = append(out, panel.NoRowMatches)
	}
	for _, i := range kept {
		out = append(out, lines[spans.Records[i].Start:spans.Records[i].End]...)
	}
	// Every line below the list is hidden while a query filters it.
	v.Lines, v.Shown, v.Total = out, n, total
	return v
}

// openDetailsSearch is `/` on a report with a list: the line opens, prefilled
// with the kept query. A waiting report takes no `/`.
func (m Model) openDetailsSearch() Model {
	if !m.detailsFilterable() || m.detailsWaiting() {
		return m
	}
	m = m.placeScroll()
	q := m.detailsQuery()
	q.searching, q.forPlace = true, m.detailsPlaceNow()
	top, _ := m.detailsTop()
	q.before.query, q.before.scroll = q.query, top
	m = m.withReportSearch(q)
	return m
}

// detailsSearchKey is the line's own keys: letters, Space
// and Backspace edit the query; Enter closes it and the query stays, as does
// Backspace on an empty query; Esc closes it and the query and scroll it
// opened with come back. Nothing else is read.
func (m Model) detailsSearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.detailsWaiting() {
		return m, nil
	}
	q := m.reportSearch()
	switch msg.Type {
	case tea.KeyEnter:
		q.searching = false
		m = m.withReportSearch(q)
		m = m.setTop(0, m.st.Focus().Details.TopOf)
		return m.placeScroll(), nil
	case tea.KeyEsc:
		q.searching, q.query = false, q.before.query
		m = m.withReportSearch(q)
		m = m.setTop(q.before.scroll, m.st.Focus().Details.TopOf)
		return m.placeScroll(), nil
	case tea.KeyBackspace, tea.KeyCtrlH:
		if q.query == "" {
			q.searching = false
			m = m.withReportSearch(q)
			m = m.setTop(0, m.st.Focus().Details.TopOf)
			return m.placeScroll(), nil
		}
	case tea.KeyUp, tea.KeyDown, tea.KeyPgUp, tea.KeyPgDown, tea.KeyCtrlPgUp, tea.KeyCtrlPgDown:
		return m, nil
	}
	l := menu.FuzzyList[struct{}]{FilterText: q.query}
	if l.TypeKey(msg) {
		q.query = l.FilterText
		m = m.withReportSearch(q)
		return m.placeScroll(), nil
	}
	return m, nil
}

// reportSearch is the report's `/` line and query: the report tab's view, as
// the Timeline's view keeps its filter.
func (m Model) reportSearch() detailsSearch {
	q, _ := m.views[surfaceReport].(detailsSearch)
	return q
}

// withReportSearch keeps q as the report tab's view; the views are replaced
// whole on write.
func (m Model) withReportSearch(q detailsSearch) Model {
	views := make(map[state.Surface]any, len(m.views)+1)
	for k, v := range m.views {
		views[k] = v
	}
	views[surfaceReport] = q
	m.views = views
	return m
}
