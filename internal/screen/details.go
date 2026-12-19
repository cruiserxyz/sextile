package screen

import (
	"context"
	"errors"
	"fmt"
	"github.com/cruiserxyz/sextile/internal/ui/drawn"
	"slices"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/astrologstyle"
	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/screen/ask"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/features/templatetab"
	"github.com/cruiserxyz/sextile/internal/screen/features/timeline"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/pane"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
	"github.com/cruiserxyz/sextile/internal/ui/window"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// Details (step 2), copied from the old screen (play c4607bad
// internal/ui/details.go, subject.go, tabs.go): the panel reports on the
// focused ring panel and its cursor. Its tabs are derived on every call; only
// the choice per focused panel is kept. The report is a surface of the
// statechart, asked through its own engine row; the Aspects panel's Details is
// the chart text's own aspect list; the Status panel's two tabs are read from
// the screen; the Timeline is the listed feature's tab.

// surfaceReport is Details' report: the chart's influence report, or a body's.
const surfaceReport state.Surface = "report"

// detailsDebounce is the rest before a run of equal keys' trailing report;
// the run's first key asks at once.
const detailsDebounce = 150 * time.Millisecond

// detailsPlace is what a scroll offset belongs to: the focused panel, the
// active tab and the report's subject.
type detailsPlace struct {
	tab     TabID
	subject detailsSubject
}

// detailsScrollStep is how far ctrl+pgup/pgdown, pgup/pgdown and a wheel notch
// move Details.
const detailsScrollStep = 2

func (m Model) detailsPlaceNow() detailsPlace {
	return detailsPlace{tab: m.detailsActive(), subject: m.detailsSubjectNow()}
}

// detailsSpan is how many lines the active tab scrolls over and how many it
// shows; zero for a tab with nothing to scroll (the Timeline until step 7).
func (m Model) detailsSpan() (total, height int) {
	lay := m.layout()
	if lay == nil || m.detailsActive() == TabDetailsTimeline {
		return 0, 0
	}
	r, ok := lay.rects[PanelDetails]
	if !ok {
		return 0, 0
	}
	body, _, blank, notice := m.detailsTextBody()
	if blank || notice != "" {
		return 0, r.h - 2
	}
	v := m.detailsViewOf(body)
	if v.Line {
		return len(v.Lines), r.h - 3
	}
	return len(v.Lines), r.h - 2
}

// detailsScrolls says Details holds more than it shows. On the Timeline,
// built at step 7, the old screen's list is longer than any Details panel,
// so it scrolls wherever Details is on screen (decision 0048).
func (m Model) detailsScrolls() bool {
	if !m.detailsShown() {
		return false
	}
	if m.detailsActive() == TabDetailsTimeline {
		return true
	}
	total, height := m.detailsSpan()
	return total > height
}

// scrollDetails moves the active tab by delta lines, clamped to what it can
// show; a feature's tab with a window of its own moves it (the Timeline by
// rows: old scrollDetailsTab). Dimmed content takes no scrolling (decision
// 0035).
func (m Model) scrollDetails(delta int) Model {
	if m.detailsActive() == TabDetailsTimeline {
		return m.scrollTab(delta)
	}
	if m.detailsDimmed() {
		return m
	}
	total, height := m.detailsSpan()
	if height <= 0 {
		return m
	}
	m = m.placeScroll()
	top, of := m.detailsTop()
	return m.setTop(window.ClampOffset(top+delta, total, height), of)
}

// scrollTab hands delta to the Scroll of the tab Details shows, drawn in the
// Details panel as it stands.
func (m Model) scrollTab(delta int) Model {
	lay := m.layout()
	if lay == nil {
		return m
	}
	r, ok := lay.rects[PanelDetails]
	if !ok || r.h <= 2 {
		return m
	}
	focused := len(m.st.Popups()) == 0 && m.st.Focus().Details.Attached
	f := m.facts().WithPanel(r.w-2, r.h-2).WithDrawing(nil, focused)
	s := m.detailsSurface()
	for _, ft := range m.features() {
		if ft.Tab == nil || ft.Tab.Surface != s || ft.Tab.Scroll == nil {
			continue
		}
		t := &door.Act{}
		ft.Tab.Scroll(f, delta, t)
		m, _ = m.apply(t)
		return m
	}
	return m
}

// placeScroll starts the offset again from the top, and drops the query,
// when what Details shows is another subject, tab or panel; and holds the
// offset inside what the geometry can scroll (a resize).
func (m Model) placeScroll() Model {
	top, of := m.detailsTop()
	if p := m.detailsPlaceNow().state(); p != of {
		top, of = 0, p
		m = m.withReportSearch(detailsSearch{}) // the query was about the old subject
	}
	total, height := m.detailsSpan()
	return m.setTop(window.ClampOffset(top, total, height), of)
}

// setTop hands the first line and its place to the statechart.
func (m Model) setTop(top int, of state.DetailsPlace) Model {
	m.st, _ = state.Step(m.st, state.DetailsTop{Top: top, Of: of})
	return m
}

// state is the place as the statechart keeps it.
func (p detailsPlace) state() state.DetailsPlace {
	return state.DetailsPlace{Tab: string(p.tab), Panel: string(p.subject.panel), Chart: p.subject.chart,
		Pair: p.subject.pair, Object: p.subject.object}
}

// detailsTop is Details' first text line and its place: the statechart's.
func (m Model) detailsTop() (int, state.DetailsPlace) {
	return m.st.Focus().Details.Top, m.st.Focus().Details.TopOf
}

// detailsSubject is what a report is about: the panel, the chart, the object
// and, for a body's report over a pair or the Aspects panel on a pair tab, the
// pair. A floating chart is the one chart "floating" whatever its moment.
type detailsSubject struct {
	panel  PanelID
	chart  string
	object int
	pair   string
}

// reportQuestion is everything a report's argv is made from, as plain
// comparable values. A body's report while a pair is on screen is the pair's:
// cross, against Now (-rt) or, synastry,
// against another open chart (-r0); natal is the pair's base, other its right
// chart, pairSets the pair's body sets.
type reportQuestion struct {
	subject detailsSubject
	kind    question.RawReportKind
	object  aspect.Object
	when    state.Instant
	place   location.PlaceInfo
	label   store.ReportLabel
	record  string
	lens    string
	clock   astrolog.Clock

	// cross is a body over a pair, synastry one of two open charts; ofBase says
	// the body is the base's, the pair's left chart.
	cross, synastry, ofBase  bool
	natalWhen, otherWhen     state.Instant
	natalPlace, otherPlace   location.PlaceInfo
	natalLabel, otherLabel   store.ReportLabel
	natalRecord, otherRecord string
	pairSets                 string
}

// reportAnswer is a landed report: what it is about and its text, as Details
// shows it.
type reportAnswer struct {
	subject detailsSubject
	body    astrologstyle.Report
	// calls are the call the report was read from, the memory's included;
	// none for a comparison's, which the large Log names in words.
	calls []string
	// noStars says the report leaves out fixed stars the chart shows.
	noStars bool
}

type reportRow = ask.Row[reportQuestion, reportAnswer, tea.Msg]

// reportMsg is an answer of the report row that counts.
type reportMsg struct {
	answer state.Answer
	res    reportAnswer
	err    error
}

// newReportRow is the report's row: a newer question cancels the run in
// flight; the first key of a run asks at once, the rest after a rest.
func newReportRow(e *ask.Engine[tea.Msg]) *reportRow {
	return ask.NewRow(e, ask.Config{Policy: ask.Hard, Debounce: detailsDebounce, Leading: true, Priority: astrolog.PriorityFocused, Name: "details", Surface: surfaceReport},
		func(l ask.Landing[reportQuestion, reportAnswer]) tea.Msg {
			a := l.Answer(surfaceReport)
			a.NowRow = -1
			return reportMsg{answer: a, res: l.Value, err: l.Err}
		})
}

// reportMemory keeps the reports read so far by their question: one asked
// again is drawn from it, with no Astrolog run. Shared by
// every copy of the Model; its values never change.
type reportMemory struct {
	mu   sync.Mutex
	keep map[reportQuestion]reportAnswer
}

func (r *reportMemory) get(q reportQuestion) (reportAnswer, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	a, ok := r.keep[q]
	return a, ok
}

func (r *reportMemory) put(q reportQuestion, a reportAnswer) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.keep == nil || len(r.keep) >= reportMemorySize {
		r.keep = map[reportQuestion]reportAnswer{}
	}
	r.keep[q] = a
}

// reportMemorySize bounds the memory: past it, it starts again.
const reportMemorySize = 64

// slotIdentity is a chart's identity as a subject sees it.
func slotIdentity(s *store.Slot) string {
	switch {
	case s == nil:
		return ""
	case s.Floating:
		return "floating"
	}
	return fmt.Sprintf("%s|%s|%s|%v|%v", s.Chart.ID, s.Chart.Name, s.Chart.Label, state.InstantOf(s.Time), s.Location)
}

// cursorSlot is the chart under the Chart panel's cursor; nil before the
// charts are set up.
func (m Model) cursorSlot() *store.Slot {
	slots := m.sit.Slots()
	if slots == nil {
		return nil
	}
	all := slots.All()
	if c := m.sit.Cursor(); c >= 0 && c < len(all) {
		return all[c]
	}
	return nil
}

// bodyAtCursor is the object under the Bodies cursor in the frame Bodies
// draws.
func (m Model) bodyAtCursor() (aspect.Object, bool) {
	f := m.textFrame
	if f == nil {
		return aspect.Object{}, false
	}
	return panel.ObjectAtCursor(f.Positions, f.Cusps, m.st.Surfaces()[surfaceText].Cursor.Row)
}

// detailsCaption is the report tab's caption, from the focused panel and its
// cursor alone.
func (m Model) detailsCaption() string {
	switch m.focused() {
	case PanelStatus:
		return tabTitleCredits
	case PanelBodies:
		if o, ok := m.bodyAtCursor(); ok {
			title := panel.BodyName(o)
			if word := nodeFormTitle(o, m.sit.PairLens(m.sit.Scene()).Objects.Nodes); word != "" {
				title = word
			}
			// While a pair is on screen the report is the pair's, and says so.
			if sc := m.sit.Scene(); sc.Pair != nil {
				title += " " + pairTabTitle(sc.Numeral(sc.Pair.Left), sc.Numeral(sc.Pair.Right), m.style())
			}
			return title
		}
		return tabTitleBodies
	case PanelAspects:
		// The panel's own tab: what its border names.
		strip := m.aspectsStrip()
		return strip.tabs[strip.active].Title
	}
	return m.chartCaption()
}

// timelineOffered: the Chart panel is focused with its cursor on the floating
// chart, or on a member of a selected group that holds it; the list is the
// same, the group's. An anchored chart outside the group, or in a group
// without the floating chart, has no Timeline (old tabs.go
// timelineTabOffered).
func (m Model) timelineOffered() bool {
	if m.focused() != PanelChart {
		return false
	}
	sc := m.sit.Scene()
	switch {
	case sc.Cursor == nil:
		return false
	case sc.Cursor.Floating:
		return true
	}
	return sc.Numeral(sc.Cursor) > 0 && slices.ContainsFunc(sc.Set, func(s *store.Slot) bool { return s.Floating })
}

// detailsTabs is Details' tab list for the focused panel. Template tabs come at
// step 8 (decision 0054).
func (m Model) detailsTabs() []Tab {
	caption := m.detailsCaption()
	switch {
	case m.focused() == PanelStatus:
		return []Tab{{ID: TabDetailsReport, Title: caption}, {ID: TabStatusSession, Title: tabTitleSession}}
	case m.timelineOffered():
		return []Tab{{ID: TabDetailsTimeline, Title: caption}, {ID: TabDetailsReport, Title: tabTitleInfluence}}
	}
	tabs := []Tab{{ID: TabDetailsReport, Title: caption}}
	// A body a shipped template lists gains the template's tab while its
	// Bodies row has the cursor.
	if title, ok := shippedTemplate.Title(m.facts()); ok && templatesLoadErr == nil {
		t, _, _, _ := shippedTemplate.Cursor(m.facts())
		tabs = append(tabs, Tab{ID: TabID(tabTemplatePrefix + t.ID), Title: title})
	}
	return tabs
}

// detailsActive is the active Details tab: the choice kept for the focused
// panel where it is offered now, else the first.
func (m Model) detailsActive() TabID {
	tabs := m.detailsTabs()
	return tabs[activeTabIndex(tabs, m.detailsTabOf(m.focused()))].ID
}

func (m Model) withDetailsTab(p PanelID, id TabID) Model {
	m.st, _ = state.Step(m.st, state.DetailsTab{Panel: toStatePanel[p], Tab: string(id)})
	return m
}

// detailsTabOf is Details' tab chosen for panel p, empty for none: the
// statechart's Focus.Details, which also puts the Chart's tab back when
// Details detaches.
func (m Model) detailsTabOf(p PanelID) TabID {
	return TabID(m.st.Focus().Details.Tab[toStatePanel[p]])
}

// detailsSurface is the surface the active tab shows: the report, the chart
// text (Aspects), the Timeline's, or none (the Status panel's tabs).
func (m Model) detailsSurface() state.Surface {
	if isTemplateTab(m.detailsActive()) {
		return templatetab.Surface
	}
	switch m.detailsActive() {
	case TabDetailsTimeline:
		return timeline.Surface
	case TabDetailsReport:
		switch m.focused() {
		case PanelChart, PanelBodies:
			return surfaceReport
		case PanelAspects:
			return surfaceText
		}
	}
	return ""
}

// detailsShown says the layout places Details now and the console does not
// stand over it (state.Covered).
func (m Model) detailsShown() bool {
	lay := m.layout()
	if lay == nil || state.Covered(m.st) {
		return false
	}
	_, ok := lay.rects[PanelDetails]
	return ok
}

// detailsAsked says a Details tab may be asked: Details is on screen, and
// stays on screen once the chart text that waits lands. While it waits, the
// layout counts the charts of the scene it was asked for; a picture that
// shows more charts side by side can leave Details no room, and it folds when
// that picture lands. It decides what is asked, never what is drawn: Details
// is drawn by the picture on screen (detailsShown).
func (m Model) detailsAsked() bool {
	if !m.detailsShown() {
		return false
	}
	if m.st.Surfaces()[surfaceText].Content.Kind != state.Waiting {
		return true
	}
	lay := m.layoutShowing(max(len(m.sit.Scene().Shown), 1))
	if lay == nil {
		return false
	}
	_, ok := lay.rects[PanelDetails]
	return ok
}

// detailsSubjectNow is the subject the report tab asks about now.
func (m Model) detailsSubjectNow() detailsSubject {
	sub := detailsSubject{panel: m.focused(), chart: slotIdentity(m.cursorSlot())}
	if sub.panel == PanelBodies {
		if o, ok := m.bodyAtCursor(); ok {
			sub.object = o.Number
		}
	}
	if sub.panel == PanelBodies || sub.panel == PanelAspects {
		// Another pair is another list: its scroll and query start again (old
		// subject.go, the text key holds the pair).
		if sc := m.sit.Scene(); sc.Pair != nil {
			sub.pair = slotIdentity(sc.Pair.Left) + ">" + slotIdentity(sc.Pair.Right)
		}
	}
	return sub
}

// reportWanted is the report question the screen asks now; false when none
// is owed: Details not on screen, the report tab hidden, a panel with no
// report of its own, no chart, or the chart text not landed or its
// narrowed Aspects list still on its way.
func (m Model) reportWanted() (reportQuestion, bool) {
	// The report waits for the chart text: it is the report of the chart
	// Bodies shows; and, while the chart shows only its marked planets, for
	// the Aspects list of those planets, cast under the same shown lens. A
	// list that failed holds nothing back.
	if m.st.Surfaces()[surfaceText].Content.Kind != state.Landed {
		return reportQuestion{}, false
	}
	if k := m.st.Surfaces()[surfaceAspects].Content.Kind; m.shownAspectsAsked && k != state.Landed && k != state.Failed {
		return reportQuestion{}, false
	}
	return m.reportAt(m.sit.Moment())
}

// reportAt is the report question with Now at now, the chart text landed or
// not: what a move of Now would ask of the report (time_step.go timeMoved).
func (m Model) reportAt(now time.Time) (reportQuestion, bool) {
	if m.st.Start() != state.Ready || !m.detailsAsked() || m.detailsSurface() != surfaceReport {
		return reportQuestion{}, false
	}
	slot := m.cursorSlot()
	if slot == nil {
		return reportQuestion{}, false
	}
	timeOf := func(s *store.Slot) state.Instant {
		if s.Floating {
			return state.InstantOf(now)
		}
		return state.InstantOf(s.Time)
	}
	q := reportQuestion{
		subject: m.detailsSubjectNow(), kind: question.RawReportChart,
		when: timeOf(slot), place: slot.Location, label: slot.Chart.Label, record: slot.Chart.Record,
		lens: lensKey(m.sit.ShownLens(m.sit.Cursor())), clock: m.clock().Clock(),
	}
	if m.focused() == PanelBodies {
		o, ok := m.bodyAtCursor()
		if !ok {
			return reportQuestion{}, false
		}
		q.kind, q.object = question.RawReportBody, o
		if sc := m.sit.Scene(); sc.Pair != nil {
			// A pair with marks waits for each chart's own cast (old
			// buildDetailsCmd): it is never asked without its sets.
			sets := m.pairBodiesOf(sc)
			if sets.pending {
				return reportQuestion{}, false
			}
			l, r := sc.Pair.Left, sc.Pair.Right
			q.cross, q.synastry, q.ofBase, q.pairSets = true, !r.Floating, sc.Cursor == l, sets.key()
			q.lens = lensKey(m.sit.PairLens(sc))
			q.natalWhen, q.natalPlace, q.natalLabel, q.natalRecord = timeOf(l), l.Location, l.Chart.Label, l.Chart.Record
			q.otherWhen, q.otherPlace, q.otherLabel, q.otherRecord = timeOf(r), r.Location, r.Chart.Label, r.Chart.Record
		}
	}
	return q, true
}

// crossReport reads a body's report over a pair and keeps the rows where the
// body is the cursor chart's. Astrolog names the base first beside Now, and
// second beside another open chart.
func crossReport(ctx context.Context, q reportQuestion, lens question.Lens) (astrologstyle.Report, error) {
	natal := store.AnchorChart{When: q.natalWhen.Time(), Place: q.natalPlace, Label: q.natalLabel, Record: q.natalRecord}
	raw, keep, err := astrologstyle.Report{}, question.KeepSecondEnd, error(nil)
	if q.synastry {
		other := store.AnchorChart{When: q.otherWhen.Time(), Place: q.otherPlace, Label: q.otherLabel, Record: q.otherRecord}
		raw, _, err = question.SynastryCrossBodyRawReport(ctx, lens, natal, other, q.object)
	} else {
		raw, _, err = question.CrossBodyRawReport(ctx, lens, natal, q.otherWhen.Time(), q.otherPlace, q.object)
	}
	if err != nil {
		return astrologstyle.Report{}, err
	}
	if q.ofBase != q.synastry {
		keep = question.KeepFirstEnd
	}
	return raw.Each(func(s string) string {
		kept, _, _ := keep(s, q.object)
		return kept
	}), nil
}

// reconcileDetails runs after every update: it asks the
// report the screen owes now, then reask tells the statechart which surface
// Details shows and asks the listed tabs whose questions changed.
func (m Model) reconcileDetails() (Model, tea.Cmd) {
	if m.inputClosed() {
		return m, nil
	}
	m = m.refreshSessionPos().placeScroll()
	if _, owed := m.reportWanted(); !owed && m.st.Surfaces()[surfaceReport].Content.Kind == state.Waiting && !m.reportStale() {
		// The report's tab is hidden, or Details is, while its report is on its
		// way: it is not waited for any more, and is asked again (from memory
		// when it was read) once its tab is shown (a hidden report is parked as
		// stale and caught up when chosen).
		m.reportRow.Fence()
		m.st, _ = state.Step(m.st, state.Withdraw{Surface: surfaceReport})
		m.reportHasAsked = false
		m = m.releaseReader()
	}
	if q, ok := m.reportWanted(); ok && (!m.reportHasAsked || q != m.reportAsked) {
		identity := !m.reportHasAsked || q.subject != m.reportAsked.subject || q.clock != m.reportAsked.clock
		want := m.reportRow.Want
		if identity {
			want = m.reportRow.Identity
		}
		lens, mem, read := m.sit.ShownLens(m.sit.Cursor()), m.reportMem, m.opt.Reports
		req := question.RawReportRequest{Kind: q.kind, Object: q.object, Label: q.label, Record: q.record}
		when := q.when.Time()
		if q.cross {
			// A pair report is a comparison: cast with the pair's sets.
			sc := m.sit.Scene()
			lens = m.pairBodiesOf(sc).lens(m.sit.PairLens(sc))
			read = func(ctx context.Context, _ time.Time, _ location.PlaceInfo, l question.Lens, _ question.RawReportRequest) (astrologstyle.Report, string, error) {
				raw, err := crossReport(ctx, q, l)
				return raw, "", err
			}
		}
		w := want(q, func(ctx context.Context) (reportAnswer, error) {
			if a, ok := mem.get(q); ok {
				return a, nil
			}
			raw, command, err := read(astrolog.WithClock(ctx, q.clock), when, q.place, lens, req)
			if q.cross && errors.Is(err, astrolog.ErrExpressionsOff) {
				// The pair's filter cannot run: its report is withheld, in
				// the words of the pair's tab, never read unfiltered.
				return reportAnswer{subject: q.subject, body: astrologstyle.PlainReport(panel.CrossWithheldLine)}, nil
			}
			if err != nil {
				return reportAnswer{}, err
			}
			a := reportAnswer{subject: q.subject, body: raw.Each(question.DetailsReport)}
			a.noStars = q.kind == question.RawReportChart && !q.cross && len(lens.InfluenceLeavesOut()) > 0
			if command != "" {
				a.calls = []string{command}
			}
			mem.put(q, a)
			return a, nil
		})
		m.reportAsked, m.reportHasAsked = q, true
		m.st, _ = state.Step(m.st, state.Want{Surface: surfaceReport, W: w, Identity: identity})
	}
	m, listen := m.reask().keepListening()
	m, tick := m.syncLoading()
	if tick == nil {
		return m, listen
	}
	if listen == nil {
		return m, tick
	}
	return m, tea.Batch(listen, tick)
}

// onReport applies an answer of the report row (decision 0041): the
// statechart decides whether it still counts, and that gates the content.
func (m Model) onReport(msg reportMsg) Model {
	m, out := m.take(msg.answer, msg.res)
	if out == state.OutcomeFailed {
		m = m.sayError(door.GroupDetails, "the report was not read, "+failureReason(msg.err, answerFallback))
	}
	return m
}

// failedNowReportLine is the line a failed report of the Now chart reads.
const failedNowReportLine = "Couldn't read the report."

// failedReportLine is the one faint line a failed report reads (old
// subject.go:430).
func failedReportLine(name string) string {
	if name == "Sun" || name == "Moon" {
		name = "the " + name
	}
	return "Couldn't read " + name + "'s report."
}

// nodeFormTitle is the Details title of the Nodes and Lilith, naming the form
// in words.
func nodeFormTitle(o aspect.Object, f recipe.NodeForm) string {
	node, lilith := f.Words()
	switch o.Name {
	case "North Node", "South Node":
		return o.Name + " (" + node + ")"
	case "Lilith":
		return o.Name + " (" + lilith + ")"
	}
	return ""
}

// detailsBack is the panel Esc returns to, as the bar names it.
func (m Model) detailsBack() string {
	switch m.focused() {
	case PanelStatus:
		return tabTitleStatus
	case PanelBodies:
		return tabTitleBodies
	case PanelAspects:
		return tabTitleAspects
	}
	return tabTitleChart
}

// attachDetails is Enter (or `0` while Details is off screen) from a ring
// panel: Details opens beside the panels or right below this one and takes
// the row keys. Focus does not move. From the Chart the tab Enter found is
// what leaving restores.
func (m Model) attachDetails() Model {
	if m.layout() == nil {
		return m
	}
	chart := m.focused() == PanelChart
	m.st, _ = state.Step(m.st, state.Attach{On: true, Restore: string(m.detailsTabOf(PanelChart)), HasRestore: chart})
	if chart {
		if tabs := m.detailsTabs(); len(tabs) > 1 && m.detailsActive() == tabs[0].ID {
			m = m.withDetailsTab(PanelChart, TabDetailsTimeline)
		}
	}
	return m
}

// detachDetails is Esc, q or Left while attached.
func (m Model) detachDetails() Model {
	wasShown := m.detailsShown()
	m.st, _ = state.Step(m.st, state.Attach{On: false})
	if wasShown && !m.detailsShown() {
		// Details leaves the screen with the keys: what it computed goes
		m = m.forgetMemory()
	}
	return m
}

// cycleDetailsTab makes Details' next (+1) or previous (-1) tab active,
// wrapping; one tab is left as it is.
func (m Model) cycleDetailsTab(step int) Model {
	tabs := m.detailsTabs()
	if len(tabs) <= 1 || m.st.Start() != state.Ready {
		return m
	}
	next := (activeTabIndex(tabs, m.detailsTabOf(m.focused())) + step + len(tabs)) % len(tabs)
	return m.withDetailsTab(m.focused(), tabs[next].ID)
}

// detailsTextBody is the text the active tab draws and its look, for the
// tabs drawn from text: the report, the Aspects list, the Status tabs. blank
// is a tab with nothing of its subject yet; notice is its one faint line.
func (m Model) detailsTextBody() (body astrologstyle.Report, dim, blank bool, notice string) {
	switch m.focused() {
	case PanelStatus:
		if m.detailsActive() == TabStatusSession {
			return astrologstyle.PlainReport(m.sessionDetails()), false, false, ""
		}
		return astrologstyle.PlainReport(m.creditsText()), false, false, ""
	case PanelAspects:
		// The frame's own report for what the panel shows: the chart's list on
		// `Aspects`, the pair's
		// -rt or -r0 list on a pair tab. A frame cast without the pair's list
		// has nothing of that tab.
		if m.shownAspectsFailed() {
			return astrologstyle.Report{}, false, false, failedAspectsLine
		}
		f := m.aspectsFrame()
		if f == nil {
			return astrologstyle.Report{}, false, true, ""
		}
		report, pairTab := astrologstyle.Report{Text: f.AspectsReport, Colour: f.AspectsColour}, isAspectsPairTab(m.aspectsStrip().activeID())
		if pairTab {
			report = astrologstyle.Report{Text: f.cross.Report, Colour: f.cross.Colour}
			if f.crossWithheld {
				report = astrologstyle.PlainReport(panel.CrossWithheldLine)
			}
		}
		if report.Text == "" {
			return astrologstyle.Report{}, false, true, ""
		}
		// the chart's own list is dimmed while its narrowed list is on its way
		text := state.LookOf(m.st, surfaceText)
		dim := text == state.LookDimmed || text == state.LookError ||
			(!pairTab && m.narrowed() && state.LookOf(m.st, surfaceAspects) != state.LookBright)
		return report.Each(question.DetailsReport), dim, false, ""
	}
	look := state.LookOf(m.st, surfaceReport)
	if look == state.LookError {
		if s := m.cursorSlot(); m.focused() == PanelChart && s != nil && s.Floating {
			// the Now chart is not named in the line
			return astrologstyle.Report{}, false, false, failedNowReportLine
		}
		return astrologstyle.Report{}, false, false, failedReportLine(m.detailsCaption())
	}
	a, ok := m.answered[surfaceReport].value.(reportAnswer)
	if !ok || a.subject != m.detailsSubjectNow() || look == state.LookBlank {
		return astrologstyle.Report{}, false, true, ""
	}
	return a.body, look == state.LookDimmed, false, ""
}

// detailsDimmed is whether the active tab's content is another version of
// its subject, its replacement owed: its body dims and its title ends ` …`.
func (m Model) detailsDimmed() bool {
	switch m.detailsActive() {
	case TabDetailsTimeline:
		return state.LookOf(m.st, timeline.Surface) == state.LookDimmed && m.answered[timeline.Surface].value != nil
	case TabDetailsReport:
		if m.focused() == PanelStatus {
			return false
		}
		_, dim, blank, notice := m.detailsTextBody()
		return dim && !blank && notice == ""
	}
	return false
}

// detailsStrip is Details' strip: `[0] `, its tabs, the active title marked
// ` …` while dimmed.
func (m Model) detailsStrip() tabStrip {
	tabs := m.detailsTabs()
	active := activeTabIndex(tabs, m.detailsTabOf(m.focused()))
	strip := tabStrip{prefix: detailsPrefix, tabs: tabs, active: active}
	if m.detailsDimmed() {
		strip = strip.pending()
	} else if m.detailsUnread() {
		strip = strip.unread()
	}
	return strip
}

// detailsUnread says the tab Details shows declares a part of its answer
// unread (door.Tab.Unread).
func (m Model) detailsUnread() bool {
	id := m.detailsSurface()
	if id == "" || m.answered[id].value == nil || m.st.Bare() != "" {
		return false
	}
	for _, f := range m.features() {
		if f.Tab != nil && f.Tab.Surface == id && f.Tab.Unread != nil {
			return f.Tab.Unread(m.facts())
		}
	}
	return false
}

// detailsBox draws Details: the strip and
// the active tab's body. Its border draws focused while Details owns the
// keyboard.
func (m Model) detailsBox(r panelRect, focused bool, cfg Config) string {
	innerW, innerH := r.w-2, r.h-2
	strip := m.detailsStrip()
	if m.st.Bare() != "" {
		return renderTabbedBox(strip, r.w, r.h, focused, cfg, m.drawn.says(PanelDetails, r, m.bareReason(innerW, cfg), cfg))
	}
	if s := m.detailsSurface(); s == timeline.Surface || s == templatetab.Surface {
		// a feature's tab draws itself
		body, scroll := "", pane.Viewport{}
		var counter *dialog.Position
		for _, f := range m.features() {
			if f.Tab == nil || f.Tab.Surface != s || m.answered[s].value == nil {
				continue
			}
			facts := m.facts().WithDrawing(cfg, focused)
			switch {
			case f.Tab.Scrolled != nil:
				body, scroll = f.Tab.Scrolled(facts, innerW, innerH)
			case f.Tab.Draw != nil:
				body = f.Tab.Draw(facts, innerW, innerH)
			}
			if m.drawn != nil && f.Tab.Drawn != nil && state.LookOf(m.st, s) == state.LookBright {
				m.drawn.addTimeline(m, r, f.Tab.Drawn(facts, innerW, innerH))
			}
			if f.Tab.Count != nil {
				if p, ok := f.Tab.Count(facts); ok {
					counter = &p
				}
			}
		}
		if m.answered[s].value != nil && state.LookOf(m.st, s) == state.LookDimmed {
			body = m.drawn.says(PanelDetails, r, drawn.IsOld(body, cfg), cfg)
		}
		box := pane.WithScrollIndicator(renderTabbedBox(strip, r.w, r.h, focused, cfg, body), scroll, cfg, focused)
		if m.loadingShown() {
			// while a wait is on, the edge carries the loading label alone
			return m.withLoading(box, focused, cfg)
		}
		if counter != nil {
			box = dialog.WithPositionCounter(box, *counter, cfg, focused)
		}
		return box
	}
	body, dim, blank, notice := m.detailsTextBody()
	body = panel.ReportColours(body, cfg)
	bag := panel.ReportBag{Lines: panel.ReportLines(body.Shown()), InnerW: innerW, InnerH: innerH, Style: cfg}
	if top, of := m.detailsTop(); of == m.detailsPlaceNow().state() {
		bag.ScrollOffset = top
	}
	if v := m.detailsViewOf(body); v.Line && !blank && notice == "" {
		bag.Lines = v.Lines
		bag.Search = panel.ReportSearch{Show: true, Open: m.detailsSearchOpen(), Query: m.detailsQuery().query, Shown: v.Shown, Total: v.Total}
	}
	switch {
	case blank:
		bag.Lines = nil
	case notice != "":
		bag.Lines, bag.Is = []string{notice}, drawn.Failed
	case dim:
		bag.Is = drawn.Old
	}
	said, scroll := panel.RenderDetailsReport(bag)
	if blank {
		said = drawn.Body{}
	}
	return m.withLoading(pane.WithScrollIndicator(renderTabbedBox(strip, r.w, r.h, focused, cfg, m.drawn.says(PanelDetails, r, said, cfg)), scroll, cfg, focused), focused, cfg)
}

// withLoading draws the loading label in the bottom edge while the active
// tab waits.
func (m Model) withLoading(box string, focused bool, cfg Config) string {
	if !m.loadingShown() {
		return box
	}
	return withLoadingLabel(box, m.loadingPhase(m.detailsActive()), cfg, focused)
}

// loadingShown says the loading label is on the bottom edge.
func (m Model) loadingShown() bool {
	return m.loading.on && m.loading.tab == m.detailsActive() && m.detailsWaiting()
}

// mainPages says the focused panel owns a cursor with a row, so the page keys
// are its own; elsewhere they scroll Details.
func (m Model) mainPages() bool {
	switch m.focused() {
	case PanelChart:
		slots := m.sit.Slots()
		return slots != nil && len(slots.All()) >= 1
	case PanelBodies:
		f := m.textFrame
		return f != nil && panel.BodyRowCount(f.Positions, f.Cusps) >= 1
	}
	return false
}

// isTemplateTab says id is a body template's tab.
func isTemplateTab(id TabID) bool { return strings.HasPrefix(string(id), tabTemplatePrefix) }
