package screen

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// The frame around the panels: focus, the Status panel's line, the key bar,
// the window title and the two display colours. Focus lives in the
// statechart's focus region; everything here reads it.

// ringPanels is the focus ring, in screen order: digits, Tab, the arrows and
// a click move focus among them.
var ringPanels = []PanelID{PanelStatus, PanelChart, PanelBodies, PanelAspects}

var toStatePanel = map[PanelID]state.Panel{
	PanelStatus: state.PanelStatus, PanelChart: state.PanelChart,
	PanelBodies: state.PanelBodies, PanelAspects: state.PanelAspects,
	PanelDetails: state.PanelDetails,
}

// focused is the ring panel that holds focus.
func (m Model) focused() PanelID {
	for id, p := range toStatePanel {
		if p == m.st.Focus().Panel {
			return id
		}
	}
	return PanelChart
}

// focusTo moves focus to a ring panel; any other is no move.
func (m Model) focusTo(id PanelID) Model {
	if p, ok := toStatePanel[id]; ok {
		m.st, _ = state.Step(m.st, state.FocusTo{Panel: p})
	}
	return m
}

// ringStep is the ring panel step away from the focused one, by +1 or -1;
// the focused one when it is off the ring.
func (m Model) ringStep(step int) PanelID {
	cur := m.focused()
	for i, id := range ringPanels {
		if id == cur {
			return ringPanels[(i+step+len(ringPanels))%len(ringPanels)]
		}
	}
	return cur
}

// panelDigits is the one table behind the panel digits. Pressed on the panel
// it already focuses, a digit steps that panel's tabs: only Aspects has more
// than one, while comparing.
var panelDigits = map[keys.BindingID]PanelID{
	keys.BindingFocusSession: PanelStatus,
	keys.BindingFocusChart:   PanelChart,
	keys.BindingFocusBodies:  PanelBodies,
	keys.BindingFocusAspects: PanelAspects,
}

// onKey hands a key to whoever takes it (takeKey, from the facts read once
// for this key). Ctrl+C alone quits from anywhere.
func (m Model) onKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	f := m.inputFacts()
	switch takeKey(f, msg, m.leader()) {
	case takeQuit:
		return m.quit()
	case takeLeader:
		return m.leaderKey(msg)
	case takeKeybindings:
		return m.openKeybindings(false)
	case takePopup:
		return m.popupKey(f.top, msg)
	case takeNothing:
		return m, nil
	case takeReportLine:
		return m.detailsSearchKey(msg)
	case takeLeaderArm:
		m.st, _ = state.Step(m.st, state.LeaderArm{Over: f.top.inv})
		return m, nil
	case takeTimelineLine:
		return m.timelineKey(msg)
	case takeDetails:
		return m.detailsKey(msg)
	case takeLog:
		return m.logKey(msg)
	case takeConsole:
		return m.consoleKey(msg)
	}
	return m.mainDispatch(msg)
}

// mainDispatch is what a main key does.
func (m Model) mainDispatch(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	t := &door.Act{}
	id := keys.MatchBinding(msg, mainBindings(m.keyMap))
	if next, cmd, ok := m.timeKey(id); ok {
		return next, cmd // a step key or n (time_step.go)
	}
	if next, cmd, ok := m.phaseKey(id); ok {
		return next, cmd // p or P (moon_phase.go)
	}
	if m.chartPage(id, t) {
		// a page key on the Chart list (chart_window.go)
		return m.applyKey(t)
	}
	if next, ok := m.bodiesKey(id, t); ok {
		// a key of the Bodies rows (bodies_cursor.go)
		return next.applyKey(t)
	}
	switch id {
	case keys.BindingAttach:
		// Details opens during the start too, as the old screen's does
		// (only where the layout has it) .
		return m.attachDetails(), nil
	case keys.BindingDetailsTab:
		// `0` is Details' digit, and Details is not in the ring: it cycles
		// Details' tabs from anywhere and never focuses it; where Details
		// is not on screen it opens it below the panel in focus (old
		// model.go:862).
		if !m.detailsShown() {
			return m.attachDetails(), nil
		}
		return m.cycleDetailsTab(+1), nil
	case keys.BindingTabNext, keys.BindingTabPrev:
		// From the Status panel `[` `]` step the Details under it (Credits
		// and Session); from Chart, Bodies and Aspects they choose the
		// comparison's tab, the chart's own or its pair, and never the base
		// (decision 0064).
		step := +1
		if id == keys.BindingTabPrev {
			step = -1
		}
		switch m.focused() {
		case PanelStatus:
			if m.detailsShown() {
				return m.cycleDetailsTab(step), nil
			}
		default:
			m.choosePair(step, t)
		}
	case keys.BindingScrollUp, keys.BindingScrollDown:
		step := detailsScrollStep
		if id == keys.BindingScrollUp {
			step = -step
		}
		return m.scrollDetails(step), nil
	case keys.BindingPageUp, keys.BindingPageDown:
		// The page keys page the focused list where it has a cursor (the
		// Bodies rows above); elsewhere they scroll Details (old
		// model.go:883).
		if !m.mainPages() {
			step := detailsScrollStep
			if id == keys.BindingPageUp {
				step = -step
			}
			return m.scrollDetails(step), nil
		}
	case keys.BindingQuit:
		t.Quit()
	case keys.BindingHelp:
		return m.openKeybindings(false)
	case keys.BindingActions:
		return m.openKeybindings(true)
	case keys.BindingOpenCharts:
		return m.openChartList()
	case keys.BindingSelect:
		m.selectKey(t)
	case keys.BindingSlotMoveUp, keys.BindingSlotMoveDown, keys.BindingSlotCycleUp, keys.BindingSlotCycleDown:
		m.chartKey(id, t)
	case keys.BindingSlotDelete:
		// Remove is a feature's command, run by its id behind its gate.
		return m.runCommand(id)
	case keys.BindingSaveChart, keys.BindingOpenAtlas, keys.BindingHouses, keys.BindingZodiac,
		keys.BindingAspects, keys.BindingBodies, keys.BindingRenderWheel, keys.BindingCopy,
		keys.BindingSessions, keys.BindingLogConsole, keys.BindingNodes, keys.BindingGoToMoment:
		// A command's Ctrl key runs it as its comma sequence does: by its
		// id, behind its gate.
		return m.runCommand(id)
	case keys.BindingNextView:
		t.Focus(toStatePanel[m.ringStep(+1)])
	case keys.BindingPrevView:
		t.Focus(toStatePanel[m.ringStep(-1)])
	default:
		if p, ok := panelDigits[id]; ok {
			if p == PanelAspects && m.focused() == PanelAspects {
				m.choosePair(+1, t)
			}
			t.Focus(toStatePanel[p])
		}
	}
	if len(t.Ops()) > 0 {
		return m.applyKey(t)
	}
	m, handled, quit := m.featureKey(msg)
	if quit {
		return m.quit()
	}
	if handled {
		return m.keepListening()
	}
	return m, nil
}

// choosePair adds to t the step of the comparison's tab, the chart's own or
// its pair with the base; nothing before the start is over or with no pair to
// choose.
func (m Model) choosePair(step int, t *door.Act) {
	if m.running() && len(m.sit.Scene().Pairs) > 0 {
		t.Sitting(sitting.PairChosen{Step: step})
	}
}

// selectKey is Space where its gate lets it act: on Chart it selects or
// deselects the chart under the cursor; on Bodies it marks or unmarks the
// planet under Bodies' cursor for the chart under the Chart cursor. Elsewhere
// it adds nothing to t.
func (m Model) selectKey(t *door.Act) {
	slots := m.sit.Slots()
	if slots == nil || m.blocked(keys.BindingSelect) != "" {
		return
	}
	cur := m.sit.Cursor()
	switch m.focused() {
	case PanelChart:
		t.Sitting(sitting.SelectionToggled{Index: cur})
	case PanelBodies:
		if o, ok := m.bodyAtCursor(); ok {
			t.Sitting(sitting.BodyMarked{Index: cur, Object: o, Marked: !slots.ObjectSelected(cur, o.Number)})
		}
	}
}

// chartKey is a key of the Chart panel's rows: K and J move the chart under
// the cursor, up and down move the
// cursor, stopping at both ends. Each acts only where its gate lets it
// (blocked): with the Chart panel focused, and K / J on an open chart with a
// neighbour. Elsewhere the key adds nothing to t.
func (m Model) chartKey(id keys.BindingID, t *door.Act) {
	slots := m.sit.Slots()
	if m.focused() != PanelChart || slots == nil {
		return
	}
	cur := m.sit.Cursor()
	switch id {
	case keys.BindingSlotMoveUp, keys.BindingSlotMoveDown:
		by := +1
		if id == keys.BindingSlotMoveUp {
			by = -1
		}
		if m.blocked(id) == "" {
			t.Sitting(sitting.ChartMoved{Index: cur, By: by})
		}
	case keys.BindingSlotCycleUp, keys.BindingSlotCycleDown:
		by := +1
		if id == keys.BindingSlotCycleUp {
			by = -1
		}
		if next := min(max(cur+by, 0), len(slots.All())-1); next != cur {
			t.Sitting(sitting.CursorTo{Index: next})
			t.ChartLine(m.chartWindowTo(next))
		}
	}
}

// applyKey applies a key's transaction: a quit after its other verbs.
func (m Model) applyKey(t *door.Act) (tea.Model, tea.Cmd) {
	m, quit := m.apply(t)
	if quit {
		return m.quit()
	}
	return m.keepListening()
}

// onMouse handles a press: a left click on a ring panel focuses it, and the
// wheel scrolls Details. Pointing is not choosing: no other button or motion
// moves anything.
func (m Model) onMouse(msg tea.MouseMsg) Model {
	switch takeMouse(m.inputFacts(), msg) {
	case mouseWheel:
		// The wheel scrolls the panel it points at, and Details is the only
		// panel that scrolls; it never moves focus.
		if r, ok := m.layout().rects[PanelDetails]; ok && msg.X >= r.x && msg.X < r.x+r.w && msg.Y >= r.y && msg.Y < r.y+r.h {
			step := detailsScrollStep
			if msg.Button == tea.MouseButtonWheelUp {
				step = -step
			}
			return m.scrollDetails(step)
		}
	case mouseFocus:
		if lay := m.layout(); lay != nil {
			for _, id := range ringPanels {
				if r, ok := lay.rects[id]; ok && msg.X >= r.x && msg.X < r.x+r.w && msg.Y >= r.y && msg.Y < r.y+r.h {
					return m.focusTo(id)
				}
			}
		}
	}
	// nothing, a popup on top, or a click while Details holds the keys (old
	// model.go:1797)
	return m
}

// layout is this frame's layout; nil below the minimum size.
func (m Model) layout() *screenLayout { return m.layoutShowing(m.shownCount()) }

// layoutShowing is the layout with shown charts side by side in Bodies.
func (m Model) layoutShowing(shown int) *screenLayout {
	charts := 0
	if slots := m.sit.Slots(); slots != nil {
		charts = len(slots.All())
	}
	return layoutFor(layoutInput{width: m.width, height: m.height, focus: m.focused(), charts: max(charts, 1), shown: shown, detailsOpen: m.st.Focus().Details.Attached})
}

// contentBindings are the main table's content entries (state.ClassContent):
// they act on the focused panel's rows.
var contentBindings = map[keys.BindingID]bool{
	keys.BindingAttach: true, keys.BindingSelect: true,
	keys.BindingSlotCycleUp: true, keys.BindingSlotCycleDown: true,
	keys.BindingSlotMoveUp: true, keys.BindingSlotMoveDown: true, keys.BindingSlotDelete: true,
	keys.BindingPageUp: true, keys.BindingPageDown: true, keys.BindingPageHome: true, keys.BindingPageEnd: true,
}

// keyBar is the key bar: the main table as the old screen offers it, less what
// the statechart's bar drops (decision 0035).
func (m Model) keyBar() string {
	c, menu := m.barContext()
	if menu {
		return keys.MenuLine(c, m.width)
	}
	if n := m.st.Notice(); n.Text != "" {
		c.Footer, c.FooterNotice = noticeFitting(n.Text, m.width), true
	}
	return keys.RenderBar(c, m.width)
}

// barContext is the key table in force and its facts, as the bar shows it;
// menu says the comma menu is open, whose table the leader facts hold.
func (m Model) barContext() (c keys.Context, menu bool) {
	f := m.inputFacts()
	c = m.keyFacts()
	switch barOf(f) {
	case barMenu:
		return c, true
	case barPopup:
		c = m.live(f.top.p).(door.Barred).KeyBar(c)
	case barTimelineLine:
		c.Owner, c.Details = keys.OwnerDetails, m.detailsFacts()
		c.Variant, c.Table = keys.VariantTimelineSearch, timelineSearchBindings()
	case barReportLine:
		c.Owner, c.Details = keys.OwnerDetails, m.detailsFacts()
		c.Variant, c.Table = keys.VariantReportSearch, reportSearchBindings()
	case barDetails:
		c.Owner, c.Table, c.Details = keys.OwnerDetails, detailsBindings(m.keyMap), m.detailsFacts()
	case barLog:
		c.Table = logBindings()
	case barConsole:
		c.Table = consoleBindings()
	default:
		c.Table = m.mainBarTable()
	}
	return c, false
}

// noticeFitting is a notice cut to its first sentence where the whole one
// leaves the bar no room.
func noticeFitting(text string, width int) string {
	if ansi.StringWidth(text) <= width-3 {
		return text
	}
	for _, sep := range []string{". ", " · "} {
		if first, _, ok := strings.Cut(text, sep); ok {
			if sep == ". " {
				first += "."
			}
			return first
		}
	}
	return text
}

// mainBarTable is the main screen's keys the bar names: the content keys only
// while the content they act on is interactive (state.Bar).
func (m Model) mainBarTable() []keys.BindingEntry {
	table := mainBindings(m.keyMap)
	items := make([]state.BarItem, len(table))
	for i, e := range table {
		items[i] = state.BarItem{Name: strconv.Itoa(int(e.ID)), Class: state.ClassGlobal}
		if contentBindings[e.ID] {
			items[i].Class = state.ClassContent
		}
	}
	kept := map[string]bool{}
	for _, b := range state.Bar(m.st, items) {
		kept[b.Name] = true
	}
	var shown []keys.BindingEntry
	for _, e := range table {
		if kept[strconv.Itoa(int(e.ID))] {
			shown = append(shown, e)
		}
	}
	return shown
}

// keyFacts are the answers to the main table's conditions.
func (m Model) keyFacts() keys.Context {
	slots, focus := m.sit.Slots(), m.focused()
	c := keys.Context{Owner: keys.OwnerMain, Style: m.style(), Leader: keys.LeaderFacts{
		Pending: m.st.Leader().Pending, Seq: m.st.Leader().Seq, Key: m.leader(),
		Bindings: leaderBindings(), Tree: leaderMap(),
	}}
	if top, ok := m.topPopup(); ok && m.st.Leader().Pending && m.st.Leader().Over == top.inv {
		// over a popup the menu names its own commands only
		c.Leader.Limited, c.Leader.Twins = true, m.popupTwins(top)
	}
	if m.logHasKeys() {
		c.Owner, c.Log.Lines = keys.OwnerLog, len(m.panelLines())
	}
	if m.consoleHasKeys() {
		c.Owner, c.Console.Lines = keys.OwnerConsole, len(m.log.lines)
	}
	c.Main.NoCity = m.st.Bare() != ""
	rows := 0
	if f := m.textFrame; f != nil && state.Interactive(m.st, surfaceText) {
		rows = panel.BodyRowCount(f.Positions, f.Cusps)
	}
	if slots != nil {
		anchored := m.sit.Cursor() >= 0 && m.sit.Cursor() < slots.AnchoredCount()
		c.Main.HasWorkspace = true
		c.Main.HoldsAChart = slots.AnchoredCount() > 0
		switch focus {
		case PanelChart:
			c.Main.Selects = slots.AnchoredCount() > 0 && slots.CanSelect(m.sit.Cursor())
			c.Main.Moves = len(slots.All()) > 1
			c.Main.Pages = len(slots.All()) >= 1
			c.Main.CanRemove = anchored
			c.Main.CanMoveUp = anchored && m.sit.Cursor()-1 >= 0
			c.Main.CanMoveDown = anchored && m.sit.Cursor()+1 < slots.AnchoredCount()
		case PanelBodies:
			_, onBody := m.bodyAtCursor()
			c.Main.Selects = rows > 0 && onBody
			c.Main.Moves = rows > 1
			c.Main.Pages = rows >= 1
		}
	}
	c.Main.ChartFocused = focus == PanelChart
	if slots != nil {
		_, next := m.phaseTarget(+1)
		_, prev := m.phaseTarget(-1)
		c.Main.MoonPhases = next || prev
	}
	c.Main.DetailsScrolls = m.detailsScrolls()
	c.Attach = keys.AttachFacts{CanAttach: m.layout() != nil, Title: "Details"}
	return c
}

// leader is the key that opens the commands: the settings' `[keys] leader`,
// one key, `,` unless the file says otherwise.
func (m Model) leader() string {
	if k := m.held.Leader(); k != "" {
		return k
	}
	return ","
}

// commandsKeys are the keys the Commands key may be (the settings popup's
// Commands key chooser): every key that types a sign, but a letter, a digit or
// a space, that no key of the main screen or of Details runs. The leader is
// taken before both (takeKey), and a letter or a digit as leader could not be
// typed into Details' search lines.
func commandsKeys(k keys.KeyMap) []string {
	var out []string
	tables := [][]keys.BindingEntry{mainBindings(k), detailsBindings(k)}
	for r := rune('!'); r <= '~'; r++ {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			continue
		}
		msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
		if !slices.ContainsFunc(tables, func(t []keys.BindingEntry) bool { return keys.MatchBinding(msg, t) != keys.BindingNone }) {
			out = append(out, string(r))
		}
	}
	return out
}

// windowTitle is the terminal window's title.
const windowTitle = "Sextile"

// scratchName is what the Status line calls scratch while it has no name.
const scratchName = "scratch"

// sessionName is what the screen calls the open session: its name, read
// from the store each time so a rename shows at once; scratch, or "unnamed
// session", while it has none.
func (m Model) sessionName() string {
	h := m.opt.Session
	switch {
	case h == nil:
		return scratchName
	case h.Name() != "":
		return h.Name()
	case h.Identity() == store.ScratchIdentity:
		return scratchName
	}
	return "unnamed session"
}

// sessionLine is the Status panel's line: the session's name, an arrow and
// the folder the session is kept in.
func (m Model) sessionLine() string {
	arrow := "→"
	if m.style().UseASCII() {
		arrow = "->"
	}
	return cleanControls(m.sessionName()) + " " + arrow + " " + cleanControls(homeShort(store.SessionFolderDisplay(store.ChartsDir(), m.sessionIdentity())))
}

// sessionIdentity is the open session's identity: scratch's when none is open.
func (m Model) sessionIdentity() string {
	if m.opt.Session == nil {
		return store.ScratchIdentity
	}
	return m.opt.Session.Identity()
}

// homeShort writes the home folder of path as `~`.
func homeShort(path string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	switch {
	case path == home:
		return "~"
	case strings.HasPrefix(path, home+string(os.PathSeparator)):
		return "~" + strings.TrimPrefix(path, home)
	}
	return path
}

// foldedFacts is what a folded panel's title line says beyond its title.
type foldedFacts struct {
	sessionLine  string
	chartCaption string // the chart under the Chart panel's cursor
	cursor       int    // the Chart panel's cursor
	charts       int
	bodyCursor   int
	bodyRows     int
}

// foldedLine is a folded panel: its title line, drawn faint,
// `╶─[3] Positions──…──2 of 18─╴`. The Status panel's line stands at the right
// end, and a list panel ends in its position. With colour off the characters
// are the same, and none is faint.
func foldedLine(id PanelID, width int, strip tabStrip, f foldedFacts, cfg Config) string {
	left, right, dash := "╶─", "─╴", "─"
	title := strip.prefix
	if len(strip.tabs) > 0 {
		title += strip.tabs[min(max(strip.active, 0), len(strip.tabs)-1)].Title
	}
	end := ""
	switch id {
	case PanelStatus:
		end = f.sessionLine
	case PanelChart:
		if f.chartCaption != "" && f.chartCaption != tabTitleChart {
			title += " · " + f.chartCaption
		}
		end = dialog.Position{Cursor: f.cursor, Total: f.charts}.String()
	case PanelBodies:
		if f.bodyRows > 0 {
			end = dialog.Position{Cursor: f.bodyCursor, Total: f.bodyRows}.String()
		}
	}
	room := width - ansi.StringWidth(left) - ansi.StringWidth(right)
	title = term.CutRight(title, max(room-1, 0), cfg)
	if endRoom := room - ansi.StringWidth(title) - 1; end != "" && endRoom < ansi.StringWidth(end) {
		end = term.CutRight(end, max(endRoom, 0), cfg)
	}
	fill := max(room-ansi.StringWidth(title)-ansi.StringWidth(end), 0)
	line := left + title + strings.Repeat(dash, fill) + end + right
	if cfg.UseColor() {
		line = lipgloss.NewStyle().Faint(true).Render(line)
	}
	return line
}

// chartCaption names the chart under the Chart panel's cursor.
func (m Model) chartCaption() string {
	return slotCaption(m.cursorSlot())
}

// captionOf names the chart a text answer is for (state.Answer.Chart, the
// question's textQuestion.chart):
// Now, or the open chart whose identity (slotIdentity) is id, as slotCaption
// does; a chart no longer open is named as none is.
func (m Model) captionOf(id string) string {
	if id == floatingChart {
		return slotCaption(&store.Slot{Floating: true})
	}
	if slots := m.sit.Slots(); slots != nil {
		for _, s := range slots.All() {
			if slotIdentity(s) == id {
				return slotCaption(s)
			}
		}
	}
	return slotCaption(nil)
}

// slotCaption names a chart: "Now" for the floating chart, else its name.
func slotCaption(s *store.Slot) string {
	switch {
	case s == nil:
		return tabTitleChart
	case s.Floating:
		return "Now"
	case s.Chart.Name != "":
		return s.Chart.Name
	}
	return tabTitleChart
}
