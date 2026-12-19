package screen

import (
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// The popup stack and the comma menu, copied from the old screen (play
// c4607bad popup_stack.go, leader.go, model.go:743-794) onto the statechart's
// Popups and Leader regions and the door's Push, Replace and Close. Only the
// top popup takes keys; the mouse is ignored while any popup is open (the
// router); the stack is drawn from the lowest popup drawn over the one below
// it upward, each centred above the key bar.

// topPopup is the popup that owns the keys, nil on the main screen.
func (m Model) topPopup() (openPopup, bool) {
	if len(m.st.Popups()) == 0 {
		return openPopup{}, false
	}
	top := m.st.Popups()[len(m.st.Popups())-1].Invocation
	return openPopup{inv: top, p: m.popups[top]}, true
}

// live is p with what the screen lends it at this moment, when it is a
// door.Lender: the style, the chrome, today, and why each command cannot run.
func (m Model) live(p door.Popup) door.Popup {
	if l, ok := p.(door.Lender); ok {
		return l.Lend(m.lent())
	}
	return p
}

// lent is what the screen lends a popup now.
func (m Model) lent() door.Lent {
	return door.Lent{Style: m.style(), Chrome: popupChrome(m.style()), Now: m.opt.Now(), Blocked: m.blocked, Leader: m.leader(), Facts: m.facts()}
}

// overlay is the frame with the open popups drawn over it. A popup drawn over
// the one below it shows the one below too; any other stands alone over the
// screen. Every popup is centred in the band above the key bar.
func (m Model) overlay(composed string) string {
	stack := m.stack()
	from := len(stack) - 1
	for from > 0 && stack[from].p.Over() {
		from--
	}
	shown := composed
	f := m.facts()
	for _, p := range stack[max(from, 0):] {
		if box := m.live(p.p).Box(f, m.width, m.height); box != "" {
			shown = term.Centered(shown, box, m.width, dialog.Band(m.height))
			m.drawn.cover(term.CenteredAt(box, m.width, dialog.Band(m.height)))
		}
	}
	return shown
}

// popupKey is a key for the popup on top. Enter on a Keybindings row runs the
// row once the popup has closed; what a key of the chart list or the title
// form asks of the screen runs once the key's transaction is applied, and the
// chart list closed by its key ends what it began.
func (m Model) popupKey(top openPopup, msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	t := &door.Act{}
	p := m.live(top.p).Update(m.facts(), top.inv, m.popupKeyFor(top, msg), t)
	var chosen, refusedRow *keys.Row
	if kb, ok := p.(kbPopup); ok {
		chosen, refusedRow, kb.chosen, kb.refused, kb.off, kb.blocked = kb.chosen, kb.refused, nil, nil, nil, nil
		p = kb
	}
	p, request := takeRequest(top.inv, p)
	m = m.install(top.inv, p)
	m, quit := m.apply(t)
	if quit {
		return m.quit()
	}
	for _, o := range t.Ops() {
		if s, ok := o.(door.SwitchOp); ok {
			return m.beginSwitch(s.Identity)
		}
		if g, ok := o.(door.GoToOp); ok {
			return m.timeMoved(sitting.JumpTo{At: g.At}, true, true)
		}
	}
	if m.st.Bare() != "" && slices.ContainsFunc(t.Ops(), func(o door.Op) bool {
		w, ok := o.(door.SettingsWrittenOp)
		return ok && placeWritten(w)
	}) {
		// the first city on a screen with no charts: they are cast at it
		if c, ok := m.held.Place(); ok {
			return m.cast(&c)
		}
	}
	if top.p.Kind() == kindOpenChart && !m.isOpen(top.inv) {
		m = m.chartListClosed()
	}
	if chosen != nil {
		return m.runRow(*chosen)
	}
	if refusedRow != nil {
		m, _ = m.refused(refusedRow.ID)
	}
	if request != nil {
		return request(m).releaseReader().listenOwed()
	}
	return m.keepListening()
}

// leaderKey is the key after the leader: Esc closes the menu, `?` closes it
// and opens Keybindings, a sequence that names a command runs it, the first
// key of a longer one waits for the next, and anything else closes the menu.
// Every path consumes the key: a mistyped `, y` must not step the chart a
// year.
func (m Model) leaderKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.st.Leader().Over != 0 {
		return m.leaderOverPopup(msg)
	}
	if msg.String() == "esc" {
		m.st, _ = state.Step(m.st, state.LeaderClear{})
		return m, nil
	}
	if msg.String() == "?" {
		m.st, _ = state.Step(m.st, state.LeaderClear{})
		return m.openKeybindings(false)
	}
	seq := append(slices.Clone(m.st.Leader().Seq), msg.String())
	switch outcome, id := leaderMap().Resolve(seq); outcome {
	case keys.ResolveAction:
		m.st, _ = state.Step(m.st, state.LeaderClear{})
		if m.logHasKeys() && !keys.RunsIn(id, keys.OwnerLog) || m.consoleHasKeys() && !keys.RunsIn(id, keys.OwnerConsole) {
			m = m.leaveLog() // a command not the Log's or the console's runs from the main screen
		}
		return m.runCommand(id)
	case keys.ResolvePrefix:
		m.st, _ = state.Step(m.st, state.LeaderType{Key: msg.String()})
		return m, nil
	}
	m.st, _ = state.Step(m.st, state.LeaderClear{})
	return m, nil
}

// leaderMap is the map that ships: one binding per command record.
func leaderMap() *keys.LeaderNode {
	root, err := keys.NewLeaderMap(leaderBindings())
	if err != nil {
		return &keys.LeaderNode{}
	}
	return root
}

// leaderBindings are the shipped map's sequences: each command record's
// letter, and its second key for a two-key row.
func leaderBindings() []keys.LeaderBinding {
	out := []keys.LeaderBinding{} // never nil: nil is "no map given" (keys.menuEntries)
	for _, c := range keys.Commands() {
		seq := []string{c.Letter}
		if c.Then != "" {
			seq = append(seq, c.Then)
		}
		out = append(out, keys.LeaderBinding{Seq: seq, ID: c.ID})
	}
	return out
}

// runCommand runs a command by its id, as its comma sequence, its Ctrl key
// and its Keybindings row do: the commands built so far (quit, the two doors
// to Keybindings, the chart list, Copy in a main panel) and a feature's
// command that names the id, only while nothing blocks it (blocked: Facts
// cannot say what the gate reads, the focus among them). Any other command's feature is not built: it
// does nothing (decision 0048).
func (m Model) runCommand(id keys.BindingID) (tea.Model, tea.Cmd) {
	switch id {
	case keys.BindingQuit:
		return m.quit()
	case keys.BindingHelp:
		return m.openKeybindings(false)
	case keys.BindingActions:
		return m.openKeybindings(true)
	case keys.BindingOpenCharts:
		return m.openChartList()
	case keys.BindingRenderWheel:
		if m, no := m.refused(id); no {
			return m, nil
		}
		return m.pressWheel().keepListening()
	case keys.BindingLogConsole:
		return m.focusLog()
	case keys.BindingConsole:
		return m.openConsole(), nil
	case keys.BindingCopy:
		if m.consoleHasKeys() {
			return m.copyLogLines(m.log.lines, true)
		}
		if m.logHasKeys() {
			return m.copyLogLines(m.panelLines(), true)
		}
		if p := m.focused(); p == PanelChart || p == PanelBodies || p == PanelAspects {
			if m, no := m.refused(id); no {
				return m, nil
			}
			return m.copyPanel(p)
		}
	}
	for _, ft := range m.features() {
		for _, c := range ft.Commands {
			if c.ID == id && c.ID != 0 {
				if m, no := m.refused(id); no {
					return m, nil
				}
				t := &door.Act{}
				c.Run(m.facts(), t)
				return m.applyKey(t)
			}
		}
	}
	return m, nil
}

// refused says the gate blocks command id, and gives the key bar its why.
func (m Model) refused(id keys.BindingID) (Model, bool) {
	why := m.blocked(id)
	if why == "" {
		return m, false
	}
	return m.notify(refusal(id, why)), true
}

// refusal is the key bar's notice for a command the gate refused for why: the
// old screen's words where it had a notice (save_modal.go noticeOnlyNow),
// else why as a sentence.
func refusal(id keys.BindingID, why string) string {
	if id == keys.BindingSaveChart && why == whyOnlyNow {
		return "Only Now can be saved. Move the cursor to Now."
	}
	return strings.ToUpper(why[:1]) + why[1:]
}

// runRow is Enter on a Keybindings row, once the popup has closed: a command
// by its id, a key by pressing it where the popup was opened.
func (m Model) runRow(row keys.Row) (tea.Model, tea.Cmd) {
	if row.Command {
		return m.runCommand(row.ID)
	}
	if len(row.Keys) == 0 {
		return m, nil
	}
	return m.Update(pressedKey(row.Keys[0]))
}

// openKeybindings opens the popup over whatever has the keyboard now: at its
// keys, or, with global set, scrolled to the commands with the cursor on the
// first. Opened again while it is open, it starts afresh in place.
func (m Model) openKeybindings(global bool) (tea.Model, tea.Cmd) {
	origin := keys.OwnerMain
	main := m.keyFacts()
	main.Table = mainBindings(m.keyMap)
	originTable, originCtx := main.Table, main
	if m.st.Focus().Details.Attached && m.detailsShown() {
		origin = keys.OwnerDetails
		originCtx.Owner, originCtx.Table, originCtx.Details = origin, detailsBindings(m.keyMap), m.detailsFacts()
		originTable = originCtx.Table
	}
	// Over a popup with a bar of its own, its keys come first, as the old
	// screen lists a popup's table.
	if top, ok := m.topPopup(); ok && top.p.Listed() {
		if b, ok := m.live(top.p).(door.Barred); ok {
			originCtx = b.KeyBar(main)
			origin, originTable = originCtx.Owner, originCtx.Table
		}
	}
	rows := keys.KeybindingRows(keys.KbInput{
		Origin: origin, OriginTable: originTable, OriginCtx: originCtx,
		Main: main.Table, LeaderOnly: leaderOnlyBindings(), MainCtx: main,
	})
	st := keys.NewKbState(rows, origin, nil)
	st.Width = keybindingsWidth(st, kbPopup{}.Lend(m.lent()).(kbPopup).off, m.style())
	if global {
		st.ShowGroup(keys.GroupGlobal, kbListHeight(st, m.height))
	}
	p := kbPopup{st: st}
	for _, o := range m.st.Popups() {
		if o.Kind == kindKeybindings {
			return m.applyKey(door.ActOf(func(t *door.Act) { t.Replace(o.Invocation, p) }))
		}
	}
	return m.applyKey(door.ActOf(func(t *door.Act) { t.Push(p) }))
}

// The reasons a command is blocked, as the old screen words them (play
// c4607bad actions.go). Only whether there is one is drawn at step 1: a row
// is struck through.
const (
	whyNoCity        = "needs a city with a time zone"
	whyStarting      = "the charts are still being set up"
	whyLoading       = "the chart is still loading"
	whyNoChart       = "no chart under the cursor"
	whyOnlyNow       = "only Now can be saved"
	whyNotOnOpened   = "put the cursor on an open chart"
	whyNoneAbove     = "no chart above this one"
	whyNoneBelow     = "no chart below this one"
	whyNoDetails     = "the Details panel is not shown"
	whyNothingToPick = "nothing here to select"
	whyDrawnUnread   = "the bodies could not be read"
	whyNothingToCopy = "nothing here to copy"
	whyNoSession     = "this window holds no session"
)

// running is the screen past its first chart with no popup but Keybindings
// over it: what the commands that start work ask.
func (m Model) running() bool {
	return m.st.Start() == state.Ready && m.textFrame != nil &&
		!slices.ContainsFunc(m.st.Popups(), func(p state.Popup) bool { return p.Kind != kindKeybindings })
}

// blocked is the reason the command cannot run now, "" when it can: the old
// screen's conditions, read from the new screen's state. It changes nothing.
func (m Model) blocked(id keys.BindingID) string {
	c := m.keyFacts()
	slots := m.sit.Slots()
	// before the start is done no city is known yet: there is none to miss
	noCity := whyNoCity
	if m.st.Start() == state.Joining {
		noCity = whyStarting
	}
	withoutChart := func() string {
		switch {
		case slots == nil:
			return noCity
		case m.sit.Cursor() < 0 || m.sit.Cursor() >= len(slots.All()):
			return whyNoChart
		}
		return ""
	}
	switch id {
	case keys.BindingAttach:
		if !c.Attach.CanAttach {
			return whyNoDetails
		}
	case keys.BindingSelect:
		if !c.Main.Selects {
			return whyNothingToPick
		}
	case keys.BindingSlotMoveUp:
		switch {
		case !c.Main.CanRemove:
			return whyNotOnOpened
		case !c.Main.CanMoveUp:
			return whyNoneAbove
		}
	case keys.BindingSlotMoveDown:
		switch {
		case !c.Main.CanRemove:
			return whyNotOnOpened
		case !c.Main.CanMoveDown:
			return whyNoneBelow
		}
	case keys.BindingSlotDelete:
		if !c.Main.CanRemove {
			return whyNotOnOpened
		}
	case keys.BindingJumpNow, keys.BindingGoToMoment:
		if slots == nil {
			return noCity
		}
	case keys.BindingOpenCharts:
		if slots == nil || !m.sit.Place().HasTimezone() {
			return noCity
		}
	case keys.BindingSaveChart:
		if why := withoutChart(); why != "" {
			return why
		}
		if !slots.All()[m.sit.Cursor()].Floating {
			return whyOnlyNow
		}
	case keys.BindingRenderWheel:
		return withoutChart()
	case keys.BindingHouses, keys.BindingZodiac, keys.BindingNodes:
		if !m.running() {
			return whyLoading
		}
		return withoutChart()
	case keys.BindingAspects:
		if !m.running() {
			return whyLoading
		}
	case keys.BindingBodies:
		if !m.running() {
			return whyLoading
		}
		if _, err := m.lens.VisibleObjectNumbers(); err != nil {
			return whyDrawnUnread
		}
	case keys.BindingSessions:
		if m.opt.Session == nil {
			return whyNoSession
		}
		if !m.running() {
			return whyLoading
		}
	case keys.BindingOriginals:
		if !m.running() {
			return whyLoading
		}
	case keys.BindingCopy:
		return m.copyBlocked()
	case keys.BindingSettings, keys.BindingOpenAtlas:
		// the settings and Now's city show without a city or a chart
		if m.st.Start() != state.Ready {
			return whyLoading
		}
	}
	return ""
}

// copyBlocked is why Copy cannot run now: the focused panel's rows are not
// true yet (rowsCurrent), or it has none to copy.
func (m Model) copyBlocked() string {
	p := m.focused()
	if (p == PanelBodies || p == PanelAspects) && state.LookOf(m.st, surfaceText) == state.LookError {
		// the chart could not be cast: not loading, and no rows of it are shown
		return whyNothingToCopy
	}
	switch p {
	case PanelChart, PanelBodies:
		if !m.rowsCurrent(p) {
			return whyLoading
		}
	case PanelAspects:
		if m.lens.AspectRegistry.Refusal() != "" {
			return whyNothingToCopy
		}
		if !m.rowsCurrent(p) {
			return whyLoading
		}
	default:
		return whyNothingToCopy
	}
	rows := 0
	switch p {
	case PanelChart:
		rows = len(m.sit.Slots().All())
	case PanelBodies:
		rows = len(m.textFrame.Positions)
	case PanelAspects:
		if f := m.aspectsFrame(); f != nil {
			rows = max(len(f.Aspects), len(f.cross.Aspects))
		}
	}
	if rows == 0 {
		return whyNothingToCopy
	}
	return ""
}
