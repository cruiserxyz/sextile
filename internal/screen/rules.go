package screen

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/ui/drawn"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
)

// RuleBreak is one rule of the screen broken after one message: the rule's
// name (I1, "frame") and what was seen.
type RuleBreak struct{ Rule, Said string }

// RuleSkips are the breaks known on trunk and not yet fixed, keyed
// "<rule> <recording-or-sequence> <step>", each valued with its reason and
// its item. It may only shrink. The caller looks a break up in it, since only
// the caller knows the recording and the step.
var RuleSkips = map[string]string{}

// BrokenRules is every rule of the screen that m, the model after msg, breaks;
// before is the model msg was given to. It changes nothing. Only tests call
// it; the program never does.
//
//   - view: drawing the frame does not panic;
//   - frame: the frame fits the window it is drawn for;
//   - I1: while the screen runs, a surface waits only while the engine owes
//     the answer to its own want (owed): a success, a failure or a cancel
//     clears the waiting mark. The Moon's dot in Bodies is held to the same
//     (moonWaitsForNothing). A quit fences the engine and keeps the last frame until the program
//     ends (TestTheFramesWhileTheEngineDrainsAfterAQuitDuringTheJoin), so an
//     ending screen is not held.
//   - I2: a ready screen with no charts says why (state.Bare), and each chart
//     panel on screen draws that reason, never the waiting mark: nothing is
//     waited for. Read while no popup covers the panels.
//   - I11: a panel says what the statechart does: Bodies, Aspects and
//     Details declare the waiting mark, a reason, a failure or old
//     rows exactly when the state is so (panelSays), and every mark declared
//     stands in the frame where it was placed. A title ends " …" exactly
//     while its panel's rows are old and new ones are owed.
//   - I4: the tab follows the entry: when an entered Timeline aspect row
//     comes into force (Enter, or its frame arriving), Aspects shows the tab
//     the row selects (enteredMark), not one left over from before.
//   - I3: the lit thing is in view: while Aspects shows the tab of the
//     entered row and that tab's list holds the row's cell, the frame draws
//     that cell lit, and no other cell of Aspects is ever lit.
//   - I12: a counter counts a row of its list: every `N of M` in a bottom edge,
//     a popup's too, has N from 1 to M, or reads 0 of 0.
//   - I10: no dead end: a ready screen with no charts (state.Bare) offers the
//     way to a city on screen: with no popup open, the key bar drawn names
//     Settings, which the screen does not refuse. A popup is left by Esc.
//   - I7: stale is shown as stale: a surface drawn bright holds the answer to
//     the question the screen would ask now (the chart text, and each tab
//     that asks while shown); a changed question is asked, which dims it.
//   - I13: a part not read is shown: Details' title ends in unreadMark exactly
//     while the tab on screen declares a part of its answer unread, and in
//     pendingMark instead while its rows wait for newer ones.
//   - I14: a frame kept after a failure is of what failed: the same chart under
//     the cursor, and the same charts and pair, so no rows stand under another
//     chart's or pair's name.
//   - L6: the large Log lists no call that writes: a save (=o) and the wheel
//     (-Xo) are Notes, never Ask lines; pasted, either would write a file
//     where the user stands.
//   - L3: the large Log lists what is drawn, both ways: every call of an
//     answer a panel on screen draws has its line, held, under an action;
//     every held line's answer is drawn (askBroken).
//   - plain: the same screen drawn under --accessible holds only ASCII and
//     letters (a typed name's and a city's are drawn as they are spelled):
//     every symbol has a plain form (term.Plain). Asked of every model,
//     whatever look it runs in;
//   - colour: a frame with colours off holds no colour code.
func (m Model) BrokenRules(before Model, msg tea.Msg) []RuleBreak {
	var out []RuleBreak
	frame, log, err := drawnSafely(m)
	if err != nil {
		return append(out, RuleBreak{"view", fmt.Sprintf("after %T: %v", msg, err)})
	}
	if said := frameOutsideWindow(frame, m.width, m.height); said != "" {
		out = append(out, RuleBreak{"frame", fmt.Sprintf("after %T: %s", msg, said)})
	}
	accessible := m
	accessible.opt.Config.Accessible = true
	if plain, _, err := drawnSafely(accessible); err != nil || symbolIn(plain) != "" {
		out = append(out, RuleBreak{"plain", fmt.Sprintf("after %T: %s %v", msg, symbolIn(plain), err)})
	}
	if code := colourCode.FindString(frame); code != "" && !m.style().UseColor() {
		out = append(out, RuleBreak{"colour", fmt.Sprintf("after %T: %q with colours off", msg, code)})
	}
	if m.eng != nil && !m.inputClosed() {
		var waiting []string
		for id, sf := range m.st.Surfaces() {
			if sf.Content.Kind == state.Waiting && !m.owed(id, sf.Content.Want) {
				waiting = append(waiting, fmt.Sprint(id))
			}
		}
		if len(waiting) > 0 {
			slices.Sort(waiting)
			out = append(out, RuleBreak{"I1", fmt.Sprintf("after %T: %s waiting, and its answer is not owed", msg, strings.Join(waiting, ", "))})
		}
		if m.moonWaitsForNothing() {
			out = append(out, RuleBreak{"I1", fmt.Sprintf("after %T: the Moon's lane waits, and its answer is not owed", msg)})
		}
	}
	if m.st.Start() == state.Ready && !m.sit.HasCharts() && len(m.st.Popups()) == 0 {
		if said := noChartsUnsaid(frame, m.layout(), m.st.Bare()); said != "" {
			out = append(out, RuleBreak{"I2", fmt.Sprintf("after %T: %s", msg, said)})
		}
	}
	for _, said := range m.marksBroken(frame, log) {
		out = append(out, RuleBreak{"I11", fmt.Sprintf("after %T: %s", msg, said)})
	}
	if said := m.unreadUnsaid(frame); said != "" {
		out = append(out, RuleBreak{"I13", fmt.Sprintf("after %T: %s", msg, said)})
	}
	if said := m.deadEnd(frame); said != "" {
		out = append(out, RuleBreak{"I10", fmt.Sprintf("after %T: %s", msg, said)})
	}
	if said := miscounted(frame); said != "" {
		out = append(out, RuleBreak{"I12", fmt.Sprintf("after %T: %s", msg, said)})
	}
	if said := m.litOutOfView(frame, log); said != "" {
		out = append(out, RuleBreak{"I3", fmt.Sprintf("after %T: %s", msg, said)})
	}
	if stale := m.staleBright(); len(stale) > 0 {
		out = append(out, RuleBreak{"I7", fmt.Sprintf("after %T: %s bright with the answer to a question no longer asked", msg, strings.Join(stale, ", "))})
	}
	if said := m.standingBroken(); said != "" && m.st.Start() == state.Ready {
		out = append(out, RuleBreak{"L5", fmt.Sprintf("after %T: %s", msg, said)})
	}
	if said := m.askNamesAWrite(); said != "" {
		out = append(out, RuleBreak{"L6", fmt.Sprintf("after %T: %s", msg, said)})
	}
	if said := m.askBroken(); said != "" {
		out = append(out, RuleBreak{"L3", fmt.Sprintf("after %T: %s", msg, said)})
	}
	if said := m.keptOfAnother(); said != "" {
		out = append(out, RuleBreak{"I14", fmt.Sprintf("after %T: %s", msg, said)})
	}
	if said := m.tabNotFollowing(before); said != "" {
		out = append(out, RuleBreak{"I4", fmt.Sprintf("after %T: %s", msg, said)})
	}
	return out
}

// colourCode is an escape that sets a foreground or background colour.
var colourCode = regexp.MustCompile(`\x1b\[(?:\d+;)*(?:[34][0-8]|9[0-7]|10[0-7])(?:;\d+)*m`)

// symbolIn is the first character of frame that is neither ASCII nor a
// letter, with the line it stands in; "" when there is none.
func symbolIn(frame string) string {
	for _, line := range strings.Split(ansi.Strip(frame), "\n") {
		for _, r := range line {
			if r >= 0x80 && !unicode.IsLetter(r) && !unicode.IsMark(r) {
				return fmt.Sprintf("%q in %q", r, strings.TrimSpace(line))
			}
		}
	}
	return ""
}

// deadEnd says how a ready screen with no charts offers no way to a city:
// "" while it has charts, or a popup is open, or the key bar of frame names
// Settings and the screen runs it, or the window is too small, where the way
// on is a larger window.
func (m Model) deadEnd(frame string) string {
	if m.st.Bare() == "" || m.tooSmall() {
		return ""
	}
	if why := m.blocked(keys.BindingSettings); why != "" {
		return "no charts, and Settings is refused: " + why
	}
	if len(m.st.Popups()) > 0 {
		return ""
	}
	lines := strings.Split(ansi.Strip(frame), "\n")
	if !strings.Contains(lines[len(lines)-1], "Settings") {
		return "no charts, and neither a popup nor the key bar offers Settings"
	}
	return ""
}

// litOutOfView says how the lit cell of Aspects is not the entered row's: ""
// when the cell lit in the frame is the one the row asks, or none is asked and
// none is lit. A row asks for its cell while Aspects shows its tab, has a body
// on screen and reads a list that holds the cell; under a popup nothing is
// read.
func (m Model) litOutOfView(frame string, log *drawnLog) string {
	lay := m.layout()
	if lay == nil || m.st.Refusal() != "" || m.consoleHasKeys() || len(m.st.Popups()) > 0 {
		return ""
	}
	r, on := lay.rects[PanelAspects]
	f, mk := m.aspectsFrame(), m.enteredMark(false)
	asked := on && r.h >= 3 && f != nil && m.lens.AspectRegistry.Refusal() == "" &&
		mk.Tab == string(m.aspectsStrip().activeID()) && mk.Holds(f.Aspects, f.cross.Aspects)
	lit := 0
	lines := strings.Split(ansi.Strip(frame), "\n")
	for _, c := range log.aspects {
		if !c.Lit {
			continue
		}
		lit++
		if !asked || !mk.IsCell(c) {
			return fmt.Sprintf("Aspects lights %q, which is not the entered row's cell", c.Text)
		}
		if c.Line >= len(lines) || ansi.Cut(lines[c.Line], c.Col, c.Col+ansi.StringWidth(c.Text)) != c.Text {
			return fmt.Sprintf("the entered row's cell %q is not where Aspects lists it", c.Text)
		}
	}
	if asked && lit == 0 {
		return "Aspects shows the entered row's tab and does not draw its cell"
	}
	return ""
}

// unreadUnsaid is how the title of Details in frame and its tab's answer
// disagree about a part not read, "" when they do not, or when the title is not
// in view (a popup or the console over it, too narrow a panel).
func (m Model) unreadUnsaid(frame string) string {
	lay := m.layout()
	if lay == nil || m.st.Refusal() != "" || m.consoleHasKeys() || len(m.st.Popups()) > 0 {
		return ""
	}
	r, on := lay.rects[PanelDetails]
	lines := strings.Split(ansi.Strip(frame), "\n")
	if !on || r.y >= len(lines) || lay.folded[PanelDetails] {
		return ""
	}
	title := m.detailsTabs()[activeTabIndex(m.detailsTabs(), m.detailsTabOf(m.focused()))].Title
	top := ansi.Cut(lines[r.y], r.x, r.x+r.w)
	if !strings.Contains(top, title) || strings.Contains(top, title+pendingMark) {
		return ""
	}
	if marked, unread := strings.Contains(top, title+unreadMark), m.detailsUnread(); marked != unread {
		return fmt.Sprintf("Details' title %q is marked as partly unread: %v, a part was not read: %v", title, marked, unread)
	}
	return ""
}

// staleBright is every surface drawn bright whose question changed and was
// not asked again: the chart text, and each tab that asks while shown (a
// Details tab only while Details shows it, as reask asks).
func (m Model) staleBright() []string {
	var out []string
	if q, _, ok := m.textWanted(); ok && m.textAsked && q != m.textAsk && state.LookOf(m.st, surfaceText) == state.LookBright {
		out = append(out, string(surfaceText))
	}
	if m.st.Start() != state.Ready {
		return out
	}
	for _, f := range m.features() {
		tab := f.Tab
		if tab == nil || tab.Ask == nil || state.LookOf(m.st, tab.Surface) != state.LookBright {
			continue
		}
		if tab.Panel == state.PanelDetails && (tab.Surface != m.detailsSurface() || !m.detailsShown()) {
			continue
		}
		q, ok := tab.Ask(m.facts())
		tr := m.acts.tabs[tab.Surface]
		if ok && tr.asked && (tr.key != q.Key || tr.under != m.sit.ID() || tr.clock != m.clock().Clock()) {
			out = append(out, string(tab.Surface))
		}
	}
	return out
}

// tabNotFollowing says how the Aspects tab shown does not follow the entered
// aspect row that came into force with this message: "" when none came into
// force (none is in force, or before held the same row) or the shown tab is
// the row's.
func (m Model) tabNotFollowing(before Model) string {
	r, ok := m.enteredRow()
	if !ok || r.Kind != question.TimelineKindAspect {
		return ""
	}
	if was, ok := before.enteredRow(); ok && was == r {
		return ""
	}
	if m.aspectsFrame() == nil {
		return ""
	}
	return tabUnfollowed(m.enteredMark(false).Tab, string(m.aspectsStrip().activeID()))
}

// tabUnfollowed is the I4 break for an entered row whose tab is row ("" when
// no Aspects tab holds it) while Aspects shows shown.
func tabUnfollowed(row, shown string) string {
	switch {
	case row == "":
		return fmt.Sprintf("the entered row is on no Aspects tab; Aspects shows %s", shown)
	case row != shown:
		return fmt.Sprintf("the entered row is on %s and Aspects shows %s", row, shown)
	}
	return ""
}

// noChartPanels are the panels that draw a chart: with none they say why.
var noChartPanels = []PanelID{PanelBodies, PanelAspects, PanelDetails}

// noChartsUnsaid says how frame, drawn on lay by a ready screen with no
// charts, does not say why, given why: "" when every chart panel on screen
// with a body begins with why's first word and none draws the waiting mark
// alone. A panel folded to its title has no body to say it in, and a nil
// layout (the window below the minimum size) has no panels to read.
func noChartsUnsaid(frame string, lay *screenLayout, why string) string {
	if why == "" {
		return "the screen is ready with no charts and has no reason to say"
	}
	if lay == nil {
		return ""
	}
	first := strings.Fields(why)[0]
	lines := strings.Split(ansi.Strip(frame), "\n")
	for _, id := range noChartPanels {
		r, ok := lay.rects[id]
		if !ok || r.h < 3 {
			// off screen, or folded to its title with no body to say it in
			continue
		}
		var body []string
		for y := r.y + 1; y < r.y+r.h-1 && y < len(lines); y++ {
			line := []rune(lines[y])
			if r.x+1 >= len(line) {
				continue
			}
			body = append(body, string(line[r.x+1:min(r.x+r.w-1, len(line))]))
		}
		text := strings.Join(strings.Fields(strings.Join(body, " ")), " ")
		switch {
		case text == drawn.Wait:
			return fmt.Sprintf("%s draws the waiting mark with nothing to wait for", id)
		case !strings.HasPrefix(text, first):
			return fmt.Sprintf("%s does not say why it is empty: %q", id, text)
		}
	}
	return ""
}

// drawnSafely is m's frame and what it declares, or the panic drawing it
// raised.
func drawnSafely(m Model) (frame string, log *drawnLog, err error) {
	log = &drawnLog{}
	m.drawn = log
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("the frame panicked: %v", r)
		}
	}()
	frame = m.View()
	// the finished frame is made plain at once (Model.plain); what stands in
	// it takes the same step
	for i := range log.marks {
		log.marks[i].text = m.plain(log.marks[i].text)
	}
	for i := range log.aspects {
		log.aspects[i].Text = m.plain(log.aspects[i].Text)
	}
	return frame, log, nil
}

// owed says surface id's want is still to be answered: by the engine, or, for
// a report that waits for the chart text of its new moment, by the text, whose
// own wait is held to the same.
func (m Model) owed(id state.Surface, want uint64) bool {
	if id == surfaceReport && want == staleWant {
		return m.reportStale()
	}
	return m.eng.Owes(id, want)
}

// moonWaitsForNothing says current rows of Bodies draw the Moon's dot, the
// answer on its way, with no lookup out and none kept for when the popups
// now open close.
func (m Model) moonWaitsForNothing() bool {
	if m.opt.NoLane || !m.moonRowDrawn(m.textFrame) || state.LookOf(m.st, surfaceText) != state.LookBright {
		return false
	}
	for _, word := range m.moonLane() {
		if word != panel.MoonLanePending {
			return false
		}
	}
	out := m.void.out && m.void.asked.q == m.textAsk && m.eng.Pending() > 0
	kept := !m.running() && m.voidOwed != nil && *m.voidOwed == m.textAsk
	return !out && !kept
}

// keptOfAnother is how the older frame drawn after a failure is of another
// chart or pair than the one that failed; "" when it is not.
func (m Model) keptOfAnother() string {
	f := m.drawnFrame()
	if f == nil || m.st.Surfaces()[surfaceText].Content.Kind != state.Failed {
		return ""
	}
	sc := m.sit.Scene()
	if at := len(sc.Shown); sc.Comparing != f.cast.comparing || sc.Comparing && (f.cast.focus != sc.Focus || f.cast.count != at) {
		return fmt.Sprintf("the rows drawn have chart %d of %d in focus, the charts have %d of %d", f.cast.focus+1, f.cast.count, sc.Focus+1, at)
	}
	if f.cast.of == m.textAsk.of {
		return ""
	}
	return fmt.Sprintf("%s failed, and the rows drawn are of %s", m.textAsk.of, f.cast.of)
}

// panelSays is the mark the statechart and the frames held ask of panel id,
// "" when it draws current rows; ok is false for a panel whose marks are not
// declared yet. It is read from the state alone, never from how a panel
// decides what to draw.
func (m Model) panelSays(id PanelID) (says drawn.Kind, ok bool) {
	if id == PanelDetails {
		return m.detailsSays(), true
	}
	text, list := m.st.Surfaces()[surfaceText].Content.Kind, m.st.Surfaces()[surfaceAspects].Content.Kind
	pair := isAspectsPairTab(m.aspectsStrip().activeID())
	narrowed := id == PanelAspects && m.shownAspectsAsked && (list != state.Failed || !pair)
	switch {
	case id == PanelAspects && m.lens.AspectRegistry.Refusal() != "", m.st.Bare() != "":
		return drawn.Reason, true
	case text == state.Failed && !state.FailedKeeps(m.st, surfaceText),
		id == PanelAspects && !pair && m.listFailedNow():
		return drawn.Failed, true
	case m.textFrame == nil && m.st.Start() != state.Ready:
		return drawn.Starting, true
	case text == state.Empty && !m.textAsked:
		return "", true // nothing is asked, so nothing is on its way
	case m.textFrame == nil, text == state.Empty, narrowed && m.aspectsFrame() == nil:
		return drawn.Waiting, true
	case !state.Interactive(m.st, surfaceText), narrowed && !state.Interactive(m.st, surfaceAspects):
		return drawn.Old, true
	}
	return "", true
}

// listFailedNow says the marked planets' list failed and is not asked again:
// with a chart drawn, and its text not on its way, which the list follows. A
// pair's tab does not read that list, so its failure is not the pair's.
func (m Model) listFailedNow() bool {
	on := m.st.Surfaces()
	return m.shownAspectsAsked && m.textFrame != nil &&
		on[surfaceAspects].Content.Kind == state.Failed && on[surfaceText].Content.Kind != state.Waiting
}

// titleOf is the title of the tab id shows, without its mark.
func (m Model) titleOf(id PanelID) string {
	switch id {
	case PanelBodies:
		return m.bodiesTitle()
	case PanelAspects:
		if s := m.aspectsStrip(); s.active >= 0 && s.active < len(s.tabs) {
			return s.tabs[s.active].Title
		}
	case PanelDetails:
		tabs := m.detailsTabs()
		if i := activeTabIndex(tabs, m.detailsTabOf(m.focused())); i >= 0 && i < len(tabs) {
			return tabs[i].Title
		}
	}
	return ""
}

// keptAfterFailure says the old rows id shows are what a failed read left:
// nothing is on its way to take their place.
func (m Model) keptAfterFailure(id PanelID) bool {
	s := surfaceText
	if id == PanelDetails {
		s = m.detailsSurface()
	}
	return m.st.Surfaces()[s].Content.Kind == state.Failed
}

// detailsSays is panelSays for Details: the reason of a screen with no charts;
// that the report failed; that the tab's answer is of another moment or
// question than the one asked now. A tab with no answer of its subject yet
// says nothing here: the loading label is its wait.
func (m Model) detailsSays() drawn.Kind {
	if m.st.Bare() != "" {
		return drawn.Reason
	}
	id := m.detailsSurface()
	switch id {
	case "":
		return ""
	case surfaceText:
		f, pair := m.aspectsFrame(), isAspectsPairTab(m.aspectsStrip().activeID())
		switch {
		case !pair && m.listFailedNow():
			return drawn.Failed
		case f == nil, pair && f.cross.Report == "" && !f.crossWithheld, !pair && f.AspectsReport == "":
			return ""
		case !state.Interactive(m.st, surfaceText), !pair && m.shownAspectsAsked && !state.Interactive(m.st, surfaceAspects):
			return drawn.Old
		}
		return ""
	case surfaceReport:
		if m.st.Surfaces()[id].Content.Kind == state.Failed {
			return drawn.Failed
		}
		if a, ok := m.answered[id].value.(reportAnswer); !ok || a.subject != m.detailsSubjectNow() {
			return ""
		}
	default:
		if m.answered[id].value == nil {
			return ""
		}
	}
	if k := m.st.Surfaces()[id].Content.Kind; k == state.Empty || state.Interactive(m.st, id) {
		return ""
	}
	return drawn.Old
}

// marksBroken is how the frame's marks are not what the state asks: a panel
// on screen with a body that says another thing, or nothing, and a mark that
// does not stand in frame where it was placed. A popup may cover a panel, so
// what a panel says is read while none is open.
func (m Model) marksBroken(frame string, log *drawnLog) []string {
	lay := m.layout()
	if lay == nil || m.st.Refusal() != "" || m.consoleHasKeys() {
		return nil
	}
	var out []string
	lines := strings.Split(ansi.Strip(frame), "\n")
	for _, mk := range log.marks {
		if mk.y < len(lines) && ansi.Cut(lines[mk.y], mk.x, mk.x+ansi.StringWidth(mk.text)) == mk.text {
			continue
		}
		out = append(out, fmt.Sprintf("%s declares %s %q and the frame does not show it", mk.panel, mk.kind, mk.text))
	}
	if len(m.st.Popups()) > 0 {
		return out
	}
	for _, id := range noChartPanels {
		r, on := lay.rects[id]
		want, ok := m.panelSays(id)
		if !ok || !on || r.h < 3 || lay.folded[id] {
			continue
		}
		var got drawn.Kind
		for _, mk := range log.marks {
			if mk.panel == id {
				got = mk.kind
			}
		}
		if got != want {
			out = append(out, fmt.Sprintf("%s says %q where the state says %q", id, got, want))
		}
		if title := m.titleOf(id); r.y < len(lines) && title != "" {
			top := ansi.Cut(lines[r.y], r.x, r.x+r.w)
			marked, owed := strings.Contains(top, title+pendingMark), got == drawn.Old && !m.keptAfterFailure(id)
			if strings.Contains(top, title) && marked != owed {
				out = append(out, fmt.Sprintf("%s's title %q is marked as waiting: %v, its rows are old and owed: %v", id, title, marked, owed))
			}
		}
	}
	return out
}

// counterText is a counter in a bottom edge or at the end of a folded line.
var counterText = regexp.MustCompile(`(─-|─|-)(\d+) of (\d+)[─-][╯+╴-]`)

// miscounted names the first counter of the frame whose cursor is on no row
// of its list.
func miscounted(frame string) string {
	for _, c := range counterText.FindAllStringSubmatch(ansi.Strip(frame), -1) {
		n, _ := strconv.Atoi(c[2])
		of, _ := strconv.Atoi(c[3])
		if n > of || n < 1 && of > 0 || c[1] == "─-" {
			return fmt.Sprintf("a counter reads %s", strings.Trim(c[0], "─╯+╴"))
		}
	}
	return ""
}

// frameOutsideWindow says how frame does not fit a width by height window,
// or "" when it fits or the window's size is not known yet.
func frameOutsideWindow(frame string, width, height int) string {
	if width <= 0 || height <= 0 {
		return ""
	}
	lines := strings.Split(frame, "\n")
	if len(lines) > height {
		return fmt.Sprintf("%d lines in a window %d high", len(lines), height)
	}
	for i, l := range lines {
		if w := ansi.StringWidth(l); w > width {
			return fmt.Sprintf("line %d is %d wide in a window %d wide", i+1, w, width)
		}
	}
	return ""
}
