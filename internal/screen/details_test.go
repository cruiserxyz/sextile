package screen

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/state"
)

// asked records the reports Details read, in order.
type asked struct {
	mu   sync.Mutex
	reqs []question.RawReportRequest
	fail bool
	long int    // lines after the first, numbered
	text string // the whole report, when set
}

func (a *asked) read(_ context.Context, _ time.Time, _ location.PlaceInfo, _ question.Lens, req question.RawReportRequest) (string, string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.reqs = append(a.reqs, req)
	if a.fail {
		return "", "", errors.New("astrolog stopped")
	}
	name := "the chart"
	if req.Kind == question.RawReportBody {
		name = req.Object.Name
	}
	if a.text != "" {
		return a.text, "astrolog -fake", nil
	}
	text := "Astrolog 8.00 chart for " + name + "\nits second line\n"
	for i := range a.long {
		text += fmt.Sprintf("line %d of %s\n", i+1, name)
	}
	return text, "astrolog -fake", nil
}

func (a *asked) all() []question.RawReportRequest {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]question.RawReportRequest(nil), a.reqs...)
}

// detailsScreen is a started screen at 132x40, its chart text landed (the
// Sun, the Moon, Mars), Details' reports read by a.
func detailsScreen(t *testing.T, a *asked) Model {
	t.Helper()
	o := offline(Options{})
	o.Reports = fromText(a.read)
	m := New(o)
	m.width, m.height = 132, 40
	m.sit = textScreen().sit
	return answer(wantText(m, 1), 1, false, chartOf(sun, moon, mars))
}

// pressAll sends keys and delivers every answer they asked for.
func pressAll(t *testing.T, m Model, ks ...string) Model {
	t.Helper()
	for _, k := range ks {
		m = deliver(t, m, keyMsg(k))
		m = settle(t, m)
	}
	return m
}

// settle delivers answers until no surface waits.
func settle(t *testing.T, m Model) Model {
	t.Helper()
	for i := 0; i < 10 && !state.Settled(m.st); i++ {
		m = deliver(t, m, nextAnswer(m.eng)())
	}
	if !state.Settled(m.st) {
		t.Fatalf("Details did not settle: %+v", m.st.Surfaces())
	}
	return m
}

func detailsTitle(m Model) string {
	for _, line := range strings.Split(ansi.Strip(m.View()), "\n") {
		if i := strings.Index(line, "[0] "); i >= 0 {
			return strings.TrimRight(strings.Trim(line[i:], "─╮╭ "), "─")
		}
	}
	return ""
}

// The tabs follow the focused panel as the old screen's do (old tabs.go
// panelTabs): the floating chart's Timeline first and the report as
// Influence; Status's Credits and Session; Bodies' row's body.
func TestDetailsTabsFollowTheFocus(t *testing.T) {
	a := &asked{}
	m := settle(t, detailsScreen(t, a))
	for _, tc := range []struct {
		key   string
		title string
	}{
		{"2", "[0] Now - Influence"},
		{"1", "[0] Credits - Session"},
		{"3", "[0] Sun"},
		{"4", "[0] Aspects"},
	} {
		m = pressAll(t, m, tc.key)
		if got := detailsTitle(m); !strings.HasPrefix(got, tc.title) {
			t.Errorf("after %s Details is titled %q, want %q", tc.key, got, tc.title)
		}
	}
}

// Each report asks the question its subject owes, once: the Chart's
// influence report with no object, a body's report for the body under the
// cursor; asked again, it is drawn from memory. Its first line reads "Chart"
// for Astrolog's "Astrolog 8.00 chart" (old details.go:190).
func TestDetailsAsksTheReportItsSubjectOwes(t *testing.T) {
	a := &asked{}
	m := settle(t, detailsScreen(t, a))
	if n := len(a.all()); n != 0 {
		t.Fatalf("with the Timeline shown %d reports were read", n)
	}
	m = pressAll(t, m, "0") // the Influence tab
	m = pressAll(t, m, "3") // Bodies: the Sun
	m = pressAll(t, m, "2") // back on the Chart, which keeps its Influence tab
	reqs := a.all()
	if len(reqs) != 2 || reqs[0].Kind != question.RawReportChart || reqs[0].Object.Name != "" || reqs[1].Kind != question.RawReportBody || reqs[1].Object.Name != "Sun" {
		t.Fatalf("the reports read: %+v", reqs)
	}
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "Chart for the chart") || strings.Contains(view, "Astrolog 8.00 chart") {
		t.Fatalf("the Influence report is not drawn as Details shows it:\n%s", view)
	}
}

// A report that cannot be read leaves one faint line naming its subject, and
// the screen says why.
func TestAFailedReportSaysSo(t *testing.T) {
	a := &asked{fail: true}
	m := pressAll(t, settle(t, detailsScreen(t, a)), "3")
	if !strings.Contains(ansi.Strip(m.View()), "Couldn't read the Sun's report.") {
		t.Fatalf("no failure line:\n%s", ansi.Strip(m.View()))
	}
	if said(m, "the report was not read, "+answerFallback) != 1 {
		t.Fatalf("the failure was not said: %q", m.Reports())
	}
}

// Enter attaches Details and Esc leaves it (old timeline.go:1185): the bar
// names the way back, focus never moves, a tab chosen before stays, and the
// Chart's tab is put back as Enter found it.
func TestEnterAttachesAndEscLeaves(t *testing.T) {
	a := &asked{}
	m := pressAll(t, settle(t, detailsScreen(t, a)), "0") // the Chart on Influence
	m = pressAll(t, m, "enter")
	if !m.st.Focus().Details.Attached || m.focused() != PanelChart {
		t.Fatalf("Enter: attached %v, focus %s", m.st.Focus().Details.Attached, m.focused())
	}
	if m.detailsActive() != TabDetailsReport {
		t.Fatalf("Enter from the Chart on Influence shows %s: a tab chosen stays", m.detailsActive())
	}
	if bar := ansi.Strip(m.keyBar()); !strings.Contains(bar, "Back to Chart") {
		t.Fatalf("the bar while attached: %q", bar)
	}
	m = pressAll(t, m, "]", "esc")
	if m.st.Focus().Details.Attached || m.detailsActive() != TabDetailsReport {
		t.Fatalf("Esc: attached %v, tab %s, want the Influence tab Enter found", m.st.Focus().Details.Attached, m.detailsActive())
	}
}

// While attached the focus keys move the focus and Details goes with it; a
// click does nothing.
func TestAttachedDetailsFollowsTheFocus(t *testing.T) {
	a := &asked{}
	m := pressAll(t, settle(t, detailsScreen(t, a)), "enter", "3")
	if !m.st.Focus().Details.Attached || m.focused() != PanelBodies || !strings.HasPrefix(detailsTitle(m), "[0] Sun") {
		t.Fatalf("after 3: attached %v, focus %s, title %q", m.st.Focus().Details.Attached, m.focused(), detailsTitle(m))
	}
	next, _ := m.Update(tea.MouseMsg{X: 5, Y: 4, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if got := next.(Model); got.focused() != PanelBodies {
		t.Fatalf("a click while attached moved focus to %s", got.focused())
	}
}

// From the Status panel `[` and `]` step the Details under it; `0` steps
// Details' tabs from anywhere.
func TestTheTabKeysStepDetails(t *testing.T) {
	a := &asked{}
	m := pressAll(t, settle(t, detailsScreen(t, a)), "1", "]")
	if m.detailsActive() != TabStatusSession || !strings.Contains(ansi.Strip(m.View()), "Sessions in ") {
		t.Fatalf("] from Status shows %s", m.detailsActive())
	}
	m = pressAll(t, m, "[", "2", "0", "0")
	if m.detailsActive() != TabDetailsTimeline {
		t.Fatalf("0 twice on the Chart shows %s, want the Timeline again", m.detailsActive())
	}
}

// A newer version of the same subject dims the report and marks its title
// until it lands; another subject is not drawn under the caption at all.
func TestTheReportWaitsDimmedOrBlank(t *testing.T) {
	a := &asked{}
	m := pressAll(t, settle(t, detailsScreen(t, a)), "3") // the Sun's report
	m = deliver(t, m, keyMsg("2"))                        // the Chart's Timeline: no report owed
	m = deliver(t, m, keyMsg("3"))                        // the Sun again: from memory, asked once more
	if title := detailsTitle(m); strings.HasSuffix(strings.TrimSpace(title), "…") {
		t.Fatalf("the same report asked again is marked waiting: %q", title)
	}
	m = settle(t, m)
	if len(a.all()) != 1 {
		t.Fatalf("the Sun's report was read %d times", len(a.all()))
	}
}

// firstReportLine is the first line Details shows under its title.
func firstReportLine(m Model) string {
	r := m.layout().rects[PanelDetails]
	lines := strings.Split(ansi.Strip(m.View()), "\n")
	return strings.TrimSpace(strings.Trim(string([]rune(lines[r.y+1])[r.x:]), "│┃"))
}

// The report scrolls by two lines on ctrl+pgdown, pgdown where the focused
// panel has no cursor, and the wheel over Details, by one on down while
// attached; never past its end; a wheel beside Details moves nothing (old
// details_scroll_test.go).
func TestDetailsScrolls(t *testing.T) {
	a := &asked{long: 60}
	m := pressAll(t, settle(t, detailsScreen(t, a)), "4", "3") // Bodies: the Sun's report
	if got := firstReportLine(m); got != "Chart for Sun" {
		t.Fatalf("the report starts at %q", got)
	}
	m = deliver(t, m, tea.KeyMsg{Type: tea.KeyCtrlPgDown})
	if got := firstReportLine(m); got != "line 1 of Sun" {
		t.Fatalf("after ctrl+pgdown the report starts at %q", got)
	}
	r := m.layout().rects[PanelDetails]
	m = deliver(t, m, tea.MouseMsg{X: r.x + 3, Y: r.y + 3, Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	m = deliver(t, m, tea.MouseMsg{X: 3, Y: 10, Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	if got := firstReportLine(m); got != "line 3 of Sun" || m.focused() != PanelBodies {
		t.Fatalf("after a wheel notch over Details and one beside it: %q, focus %s", got, m.focused())
	}
	m = pressAll(t, m, "enter", "down")
	if got := firstReportLine(m); got != "line 4 of Sun" {
		t.Fatalf("after down while attached the report starts at %q", got)
	}
	for range 40 {
		m = deliver(t, m, tea.KeyMsg{Type: tea.KeyPgDown})
	}
	total, height := m.detailsSpan()
	if m.st.Focus().Details.Top != total-height {
		t.Fatalf("pgdown stopped at %d, want the end %d", m.st.Focus().Details.Top, total-height)
	}
}

// Another subject is read from the top; pgdown on a panel with a cursor is
// that panel's, not Details'.
func TestAnotherSubjectReadsFromTheTop(t *testing.T) {
	a := &asked{long: 60}
	m := pressAll(t, settle(t, detailsScreen(t, a)), "3")
	scroll := m.st.Focus().Details.Top
	m = deliver(t, m, tea.KeyMsg{Type: tea.KeyPgDown})
	if m.bodiesCursor() == 0 || m.st.Focus().Details.Top != scroll {
		t.Fatalf("pgdown on Bodies: its cursor on row %d, Details scrolled from %d to %d", m.bodiesCursor(), scroll, m.st.Focus().Details.Top)
	}
	m = settle(t, deliver(t, m, tea.KeyMsg{Type: tea.KeyPgUp}))
	if got := firstReportLine(m); m.bodiesCursor() != 0 || got != "Chart for Sun" {
		t.Fatalf("pgup back on the Sun: row %d, the report starts at %q", m.bodiesCursor(), got)
	}
	m = deliver(t, m, tea.KeyMsg{Type: tea.KeyCtrlPgDown})
	m = pressAll(t, m, "4", "3")
	if got := firstReportLine(m); got != "Chart for Sun" {
		t.Fatalf("back on the Sun after Aspects the report starts at %q", got)
	}
}

// The loading label (old loading_overlay_test.go): nothing for the first
// second of a wait, then `loading` in Details' bottom edge, a dot more each
// half second, and gone the moment the report lands.
func TestTheLoadingLabel(t *testing.T) {
	a := &asked{}
	o := offline(Options{})
	o.Reports = fromText(a.read)
	now := time.Date(2026, 11, 20, 3, 0, 0, 0, time.UTC)
	o.Now = func() time.Time { return now }
	m := New(o)
	m.width, m.height = 132, 40
	m.sit = textScreen().sit
	m = settle(t, answer(wantText(m, 1), 1, false, chartOf(sun, moon, mars)))
	m = deliver(t, m, keyMsg("3")) // the Sun's report is asked, not delivered
	edge := func() string {
		r := m.layout().rects[PanelDetails]
		lines := strings.Split(ansi.Strip(m.View()), "\n")
		return string([]rune(lines[r.y+r.h-1])[r.x:])
	}
	for _, tc := range []struct {
		after time.Duration
		label string
	}{
		{999 * time.Millisecond, ""},
		{time.Second, "loading─"},
		{1500 * time.Millisecond, "loading."},
		{2500 * time.Millisecond, "loading..."},
		{3000 * time.Millisecond, "loading─"},
	} {
		now = time.Date(2026, 11, 20, 3, 0, 0, 0, time.UTC).Add(tc.after)
		got := edge()
		if tc.label == "" && strings.Contains(got, "loading") || tc.label != "" && !strings.HasPrefix(got, "╰─"+tc.label) {
			t.Errorf("after %v the edge is %q, want %q", tc.after, got, tc.label)
		}
	}
	m = settle(t, m)
	if strings.Contains(edge(), "loading") {
		t.Fatalf("the label stays after the report landed: %q", edge())
	}
}

// ownList is an own-chart `-aa` report of n rows: 2 header lines, the rows
// (every second one a Squ), then the footer (old details_list_filter_test.go).
func ownList(n int) string {
	var b strings.Builder
	b.WriteString("Astrolog 8.00 chart for Tue Aug 25, 2026 14:00 (DT Zone 1E)  13°25E 52°31N\n\n")
	for i := 1; i <= n; i++ {
		name := "Con"
		if i%2 == 0 {
			name = "Squ"
		}
		fmt.Fprintf(&b, "%3d:    Moon (Aqu) %s [Tau] Chiron     - orb: s0°50' - power: 11.09\n", i, name)
	}
	b.WriteString("\nSum power: 41.16 - Average power: 4.57\nCon:  3   Opp:  0   Squ:  2\n")
	return b.String()
}

// `/` on a body's report keeps the matching rows whole, the header as
// printed, the count on the last row; Enter keeps the query, `/` again and
// Esc puts back what the line opened with; `,` types nothing and opens
// nothing (old details_list_filter_test.go, search_line_test.go).
func TestTheReportFilter(t *testing.T) {
	a := &asked{text: ownList(6)}
	m := pressAll(t, settle(t, detailsScreen(t, a)), "3", "enter")
	if !m.detailsFilterable() || !strings.Contains(ansi.Strip(m.keyBar()), "Filter") {
		t.Fatalf("a body's list offers no filter: bar %q", ansi.Strip(m.keyBar()))
	}
	m = deliver(t, m, keyMsg("/"))
	for _, r := range "squ," {
		m = deliver(t, m, runes(string(r)))
	}
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "/squ█") || !strings.Contains(view, "3 of 6") || strings.Contains(view, "Con [Tau]") || !strings.Contains(view, "Chart for Tue Aug 25") {
		t.Fatalf("the filter line:\n%s", view)
	}
	if m.st.Leader().Pending {
		t.Fatal("`,` opened the comma menu over the search line")
	}
	if bar := ansi.Strip(m.keyBar()); !strings.Contains(bar, "Apply") || !strings.Contains(bar, "Back") {
		t.Fatalf("the bar while typing: %q", bar)
	}
	m = deliver(t, m, keyMsg("enter"))
	if view := ansi.Strip(m.View()); !strings.Contains(view, "/squ  3 of 6") {
		t.Fatalf("after Enter the kept query: \n%s", view)
	}
	m = deliver(t, m, keyMsg("/"))
	m = deliver(t, m, runes("x"))
	m = deliver(t, m, keyMsg("esc"))
	if q := m.detailsQuery(); q.searching || q.query != "squ" {
		t.Fatalf("Esc left %+v, want the query squ back, the line closed", q)
	}
	m = pressAll(t, m, "4", "3")
	if q := m.detailsQuery(); q.query != "" {
		t.Fatalf("another subject kept the query %q", q.query)
	}
}

// Enter attaches Details during the start too (old actions.go:112), so the
// keys after it are Details' own: q leaves Details and does not quit.
func TestEnterAttachesDuringTheStart(t *testing.T) {
	m := New(offline(Options{}))
	m.width, m.height = 132, 40
	m.sit = textScreen().sit
	m = deliver(t, m, keyMsg("enter"))
	if !m.st.Focus().Details.Attached {
		t.Fatal("Enter during the start did not attach Details")
	}
	m = deliver(t, m, runes("q"))
	if m.isQuitting() || m.st.Focus().Details.Attached {
		t.Fatalf("q in attached Details: quitting %v, attached %v", m.isQuitting(), m.st.Focus().Details.Attached)
	}
}

// Attached on the Timeline the bar offers its filter, as the old screen's
// does (old details_filter.go detailsFilterable: the Timeline, or a report
// with a list); the filter itself is step 7's (decision 0048).
func TestTheTimelineBarOffersItsFilter(t *testing.T) {
	m := pressAll(t, settle(t, detailsScreen(t, &asked{})), "enter")
	if m.detailsActive() != TabDetailsTimeline || !strings.Contains(ansi.Strip(m.keyBar()), "Filter: /") {
		t.Fatalf("on the Timeline the bar is %q", ansi.Strip(m.keyBar()))
	}
}

// Enter on a Timeline row jumps Now there and Details stays open (the plan's
// item 7b: "it keeps Details open").
func TestATimelineJumpKeepsDetails(t *testing.T) {
	m, reader := timelineScreen(t, nil)
	m = deliver(t, m, reader())
	start := m.sit.Target()
	m, _ = keysIn(t, m, "down", "enter")
	if m.sit.Target().Equal(start) || !m.st.Focus().Details.Attached {
		t.Fatalf("after Enter on a row: Now moved %v, attached %v", !m.sit.Target().Equal(start), m.st.Focus().Details.Attached)
	}
}

// A report whose tab is hidden while it is on its way is not waited for any
// more (old details.go: parked as stale): the screen owes nothing, Details is
// settled on the tab shown, and the report is asked again when its tab is.
func TestAHiddenReportIsNotWaitedFor(t *testing.T) {
	gate := make(chan struct{})
	a := &asked{}
	o := offline(Options{})
	o.Reports = fromText(func(ctx context.Context, when time.Time, place location.PlaceInfo, lens question.Lens, req question.RawReportRequest) (string, string, error) {
		select {
		case <-gate:
		case <-ctx.Done():
			return "", "", ctx.Err()
		}
		return a.read(ctx, when, place, lens, req)
	})
	m := New(o)
	m.width, m.height = 132, 40
	m.sit = textScreen().sit
	m = settle(t, answer(wantText(m, 1), 1, false, chartOf(sun, moon, mars)))
	next, reader := m.Update(keyMsg("0")) // Influence: the report is asked
	m = next.(Model)
	if reader == nil || m.Pending() != 1 || m.st.Surfaces()[surfaceReport].Content.Kind != state.Waiting {
		t.Fatalf("on Influence: reader %v, pending %d, %+v", reader != nil, m.Pending(), m.st.Surfaces()[surfaceReport].Content)
	}
	m = deliver(t, m, keyMsg("0")) // back to the Timeline before it lands
	if m.Pending() != 0 || !state.Settled(m.st) {
		t.Fatalf("back on the Timeline: pending %d, settled %v", m.Pending(), state.Settled(m.st))
	}
	cmds := []tea.Cmd{reader}
	if b, ok := reader().(tea.BatchMsg); ok { // the reader and the loading label's timer
		cmds = b
	}
	done := make(chan tea.Msg, len(cmds))
	for _, c := range cmds {
		go func() { done <- c() }()
	}
	stopped := false
	for range cmds {
		select {
		case msg := <-done:
			if _, ok := msg.(readerStoppedMsg); ok {
				stopped = true
				m = deliver(t, m, msg)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("a command out waits for an answer nothing owes")
		}
	}
	if !stopped {
		t.Fatal("the reader was not stopped")
	}
	close(gate)
	m = pressAll(t, m, "0")
	if !strings.Contains(ansi.Strip(m.View()), "Chart for the chart") {
		t.Fatalf("Influence again does not show its report:\n%s", ansi.Strip(m.View()))
	}
}

// A report that waits for new content takes no `/`, as the old screen's did
// (detailsReportFilterBlocked): the line stays shut and a letter after it is
// not typed into it.
func TestAWaitingReportTakesNoFilter(t *testing.T) {
	t.Logf("holds the recording %q (decision 0104)", "30-details-filter~race")
	a := &asked{text: ownList(6)}
	m := pressAll(t, settle(t, detailsScreen(t, a)), "3", "enter")
	if !m.detailsFilterable() {
		t.Fatal("a body's list offers no filter")
	}
	s := m.detailsSurface()
	// the report waits again, for the want it holds
	m.st, _ = state.Step(m.st, state.Want{Surface: s, W: m.st.Surfaces()[s].Content.Want})
	m = deliver(t, m, keyMsg("/"))
	if q := m.detailsQuery(); q.searching {
		t.Fatal("`/` opened the filter line on a waiting report")
	}
	m = deliver(t, m, runes("m"))
	if q := m.detailsQuery(); q.searching || q.query != "" {
		t.Errorf("a letter after `/` on a waiting report was typed into the line: %+v", q)
	}
}

// A failed report of a chart names a loaded chart, and not the Now chart:
// "Now's" is never on screen.
func TestAFailedChartReportNamesALoadedChartOnly(t *testing.T) {
	m := pressAll(t, settle(t, detailsScreen(t, &asked{fail: true})), "0") // the Influence tab
	if view := ansi.Strip(m.View()); !strings.Contains(view, "Couldn't read the report.") || strings.Contains(view, "Now's") {
		t.Errorf("a failed report of the Now chart:\n%s", view)
	}
	m = pressAll(t, settle(t, withCharts(t, m, "Kepler")), "2", "0")
	if view := ansi.Strip(m.View()); !strings.Contains(view, "Couldn't read Kepler's report.") {
		t.Errorf("a failed report of a loaded chart does not name it:\n%s", view)
	}
}

// `/` twice before typing is a loose match on a report, the letters in order
// with others between them; three times an exact match where case counts
// (play docs/REFERENCE.md, "Filter the rows of Details").
func TestTheReportFiltersLooseAndExact(t *testing.T) {
	for _, c := range []struct {
		typed, count string
	}{
		{"sqt", "0 of 6"},   // a plain filter: no row holds "sqt"
		{"/sqt", "3 of 6"},  // loose: S-q-u … [T-au]
		{"//squ", "0 of 6"}, // exact, case counts: the rows say Squ
		{"//Squ", "3 of 6"},
	} {
		a := &asked{text: ownList(6)}
		m := pressAll(t, settle(t, detailsScreen(t, a)), "3", "enter")
		m = deliver(t, m, keyMsg("/"))
		for _, r := range c.typed {
			if r == '/' {
				m = deliver(t, m, keyMsg("/"))
				continue
			}
			m = deliver(t, m, runes(string(r)))
		}
		if q := m.detailsQuery(); q.query != c.typed {
			t.Errorf("/%s: the line holds %q", c.typed, q.query)
		}
		if view := ansi.Strip(m.View()); !strings.Contains(view, c.count) {
			t.Errorf("/%s: want %s in\n%s", c.typed, c.count, view)
		}
	}
}
