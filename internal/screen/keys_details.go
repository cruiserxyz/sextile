package screen

import (
	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/features/timeline"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
)

// Attached Details' keys, copied from the old screen (play c4607bad
// internal/ui/keys.go:300 and timeline.go:1248).

// timelineSearchKey is `/`, the timeline's search line (the specification).
// It is not a keys.KeyMap field: only attached Details answers it.
var timelineSearchKey = key.NewBinding(key.WithKeys("/"))

// enterTitleOnTimeline names what Enter does on the row under the cursor: it
// opens or closes a day row and jumps to any other row.
func enterTitleOnTimeline(c keys.Context) string {
	switch {
	case c.Details.OnDayRow && c.Details.DayOpen:
		return "Close"
	case c.Details.OnDayRow:
		return "Open"
	}
	return "Jump"
}

// detailsBindings is attached Details' table: the keys Details answers itself,
// ahead of the main screen's. ↑↓ move the row cursor on the
// timeline tab and scroll the report a line on the report tab (timeline C26).
// The timeline's own keys — the jump, the row marks, the filter — exist on the
// timeline tab only; the step keys and now/back work on both tabs (D37).
func detailsBindings(k keys.KeyMap) []keys.BindingEntry {
	return keys.Titled([]keys.BindingEntry{
		{ID: keys.BindingListUp, Group: keys.GroupLocal, Binding: key.NewBinding(key.WithKeys("up", "k")), Title: "Move row up", BarKey: "up", When: func(c keys.Context) bool { return c.Details.Moves }},
		{ID: keys.BindingListDown, Group: keys.GroupLocal, Binding: key.NewBinding(key.WithKeys("down", "j")), Title: "Move row down", BarKey: "down"},
		{ID: keys.BindingConfirm, Group: keys.GroupLocal, Binding: key.NewBinding(key.WithKeys("enter")), Title: "Jump", TitleFn: enterTitleOnTimeline, BarKey: "enter", Bar: true, When: func(c keys.Context) bool { return c.Details.OnTimeline }},
		{ID: keys.BindingMoonPhase, Group: keys.GroupNavigation, Binding: k.MoonPhase, Title: "Next Moon phase", BarTitle: "Moon phase", BarKey: "p/P", BarWhen: func(c keys.Context) bool { return c.Main.MoonPhases }, Kept: true, Bar: true},
		{ID: keys.BindingMoonPhasePrev, Group: keys.GroupNavigation, Binding: k.MoonPhasePrev, Title: "Previous Moon phase", BarKey: "P"},
		keys.PlaceEntry(keys.OwnerDetails, keys.VariantDefault, keys.BindingCopy),
		{ID: keys.BindingToggle, Group: keys.GroupLocal, Binding: k.Select, Title: "Mark", BarKey: "space", Bar: true, When: func(c keys.Context) bool {
			return c.Details.OnTimelineRows && c.Details.CanMark && !(c.Details.OnDayRow && !c.Details.DayOpen)
		}},
		{ID: keys.BindingSearch, Group: keys.GroupLocal, Binding: timelineSearchKey, Title: "Filter", BarKey: "/", Bar: true, When: func(c keys.Context) bool { return c.Details.Filterable }},
		{ID: keys.BindingTabNext, Group: keys.GroupLocal, Binding: k.TabNext, Title: "Next tab", BarTitle: "Switch tab", BarKey: "[ ]", Bar: true, When: func(c keys.Context) bool { return c.Details.HasSeveralTabs }},
		{ID: keys.BindingTabPrev, Group: keys.GroupLocal, Binding: k.TabPrev, Title: "Previous tab", BarKey: "["},
		{ID: keys.BindingDetailsTab, Group: keys.GroupNavigation, Binding: k.DetailsTab, BarKey: "0"},
		{ID: keys.BindingFocusSession, Group: keys.GroupNavigation, Binding: k.FocusSession, Title: "Focus Status", BarTitle: "Focus", BarKey: "1-4", Bar: true},
		{ID: keys.BindingFocusChart, Group: keys.GroupNavigation, Binding: k.FocusChart, Title: "Focus Chart", BarKey: "2"},
		{ID: keys.BindingFocusBodies, Group: keys.GroupNavigation, Binding: k.FocusBodies, Title: "Focus Positions", BarKey: "3"},
		{ID: keys.BindingFocusAspects, Group: keys.GroupNavigation, Binding: k.FocusAspects, Title: "Focus Aspects", BarKey: "4"},
		{ID: keys.BindingScrollUp, Group: keys.GroupNavigation, Binding: k.ScrollUp, Title: "Scroll Details up", BarTitle: "Scroll Details", BarKey: "ctrl+pgup/pgdown", When: func(c keys.Context) bool { return c.Details.Scrolls }},
		{ID: keys.BindingScrollDown, Group: keys.GroupNavigation, Binding: k.ScrollDown, Title: "Scroll Details down", BarKey: "ctrl+pgdown", When: func(c keys.Context) bool { return c.Details.Scrolls }},
		// ⇞ ⇟ Home End move the timeline's row cursor (a tab with no row cursor
		// scrolls two lines on ⇞ ⇟, as it always did). Their keys are not in the
		// bar: it is full, and docs/REFERENCE.md is their reference.
		{ID: keys.BindingPageUp, Group: keys.GroupNavigation, Title: "Page list up", Binding: k.PageUp, BarKey: "pgup"},
		{ID: keys.BindingPageDown, Group: keys.GroupNavigation, Title: "Page list down", Binding: k.PageDown, BarKey: "pgdown"},
		{ID: keys.BindingPageHome, Group: keys.GroupNavigation, Title: "First row", Binding: k.CursorHome, BarKey: "home/g", When: func(c keys.Context) bool { return c.Details.OnTimelineRows }},
		{ID: keys.BindingPageEnd, Group: keys.GroupNavigation, Title: "Last row", Binding: k.CursorEnd, BarKey: "end/G", When: func(c keys.Context) bool { return c.Details.OnTimelineRows }},
		{ID: keys.BindingTimeStepYear, Group: keys.GroupNavigation, Binding: k.TimeStepYear, Title: "Step a year forward", BarTitle: "Step", BarKey: "y o w d h m s", Bar: true},
		{ID: keys.BindingTimeStepYearBack, Group: keys.GroupNavigation, Binding: k.TimeStepYearBack, Title: "Step a year back", BarKey: "Y"},
		{ID: keys.BindingTimeStepMonth, Group: keys.GroupNavigation, Binding: k.TimeStepMonth, Title: "Step a month forward", BarKey: "o"},
		{ID: keys.BindingTimeStepMonthBack, Group: keys.GroupNavigation, Binding: k.TimeStepMonthBack, Title: "Step a month back", BarKey: "O"},
		{ID: keys.BindingTimeStepWeek, Group: keys.GroupNavigation, Binding: k.TimeStepWeek, Title: "Step a week forward", BarKey: "w"},
		{ID: keys.BindingTimeStepWeekBack, Group: keys.GroupNavigation, Binding: k.TimeStepWeekBack, Title: "Step a week back", BarKey: "W"},
		{ID: keys.BindingTimeStepDay, Group: keys.GroupNavigation, Binding: k.TimeStepDay, Title: "Step a day forward", BarKey: "d"},
		{ID: keys.BindingTimeStepDayBack, Group: keys.GroupNavigation, Binding: k.TimeStepDayBack, Title: "Step a day back", BarKey: "D"},
		{ID: keys.BindingTimeStepHour, Group: keys.GroupNavigation, Binding: k.TimeStepHour, Title: "Step an hour forward", BarKey: "h"},
		{ID: keys.BindingTimeStepHourBack, Group: keys.GroupNavigation, Binding: k.TimeStepHourBack, Title: "Step an hour back", BarKey: "H"},
		{ID: keys.BindingTimeStepMinute, Group: keys.GroupNavigation, Binding: k.TimeStepMinute, Title: "Step a minute forward", BarKey: "m"},
		{ID: keys.BindingTimeStepMinuteBack, Group: keys.GroupNavigation, Binding: k.TimeStepMinuteBack, Title: "Step a minute back", BarKey: "M"},
		{ID: keys.BindingTimeStepSecond, Group: keys.GroupNavigation, Binding: k.TimeStepSecond, Title: "Step a second forward", BarKey: "s"},
		{ID: keys.BindingTimeStepSecondBack, Group: keys.GroupNavigation, Binding: k.TimeStepSecondBack, Title: "Step a second back", BarKey: "S"},
		{ID: keys.BindingJumpNow, Group: keys.GroupNavigation, Binding: k.JumpNow, BarKey: "n"},
		// q and Left leave as Esc does; the shared closeOn stays Esc-only, so a
		// popup or form that types q is unaffected (time-keys-everywhere rule 4).
		// The number keys, Tab and Shift+Tab move the focus and Details follows it.
		{ID: keys.BindingClose, Group: keys.GroupLocal, Binding: key.NewBinding(key.WithKeys("esc", "q", "left")), HelpKey: keys.Spell("esc", "left") + "/q", Title: "Back", TitleFn: func(c keys.Context) string { return "Back to " + c.Details.Back }, BarKey: "esc", Bar: true, Pinned: true},
		// Right does nothing in Details: Left leaves it, and the panels the arrows
		// would switch are not what the operator is reading.
		{ID: keys.BindingNextView, Group: keys.GroupNavigation, Binding: key.NewBinding(key.WithKeys("right")), BarKey: "right"},
		// Every other main key — the popups, ⌃x, Keybindings, quit — is not listed:
		// it falls through to the main screen's dispatch unless detailsRefused
		// names it (passDetailsKeyToMain).
	})
}

// detailsRefused are the main screen's keys that do nothing while Details has
// focus: each would move, select, reorder or remove something in a main panel
// underneath it (operator, 2026-10-24). Every other main key works from Details
// exactly as on the main screen.
var detailsRefused = map[keys.BindingID]string{
	keys.BindingSelect:        "selects a chart or a body in the focused panel",
	keys.BindingSlotCycleUp:   "moves the Chart or Positions cursor",
	keys.BindingSlotCycleDown: "moves the Chart or Positions cursor",
	keys.BindingPageHome:      "moves the Chart or Positions cursor",
	keys.BindingPageEnd:       "moves the Chart or Positions cursor",
	keys.BindingSlotMoveUp:    "reorders the charts",
	keys.BindingSlotMoveDown:  "reorders the charts",
	keys.BindingSlotDelete:    "removes a chart",
	keys.BindingAttach:        "Details is open already",
}

// detailsKey owns the keyboard while Details is attached (old
// timeline.go:1248): Details resolves each key from its own table. A key it
// does not name goes on to the main screen unless detailsRefused names it.
// The number keys move the focus and Details goes with it; Left leaves
// Details and Right does nothing. The rough Timeline takes its own row keys
// (decision 0053); a key of a feature not built yet does nothing where it
// lands (decision 0048).
func (m Model) detailsKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	onTimeline := m.detailsActive() == TabDetailsTimeline
	id := keys.MatchBinding(msg, detailsBindings(m.keyMap))
	if onTimeline {
		switch id {
		case keys.BindingToggle, keys.BindingSearch, keys.BindingPageUp, keys.BindingPageDown, keys.BindingPageHome, keys.BindingPageEnd:
			// the Timeline's own keys (step 7b)
			return m.timelineKey(msg)
		}
	}
	switch id {
	case keys.BindingClose:
		return m.detachDetails(), nil
	case keys.BindingNextView:
		return m, nil
	case keys.BindingFocusSession, keys.BindingFocusChart, keys.BindingFocusBodies, keys.BindingFocusAspects:
		return m.applyKey(door.ActOf(func(t *door.Act) { t.Focus(toStatePanel[panelDigits[id]]) }))
	case keys.BindingTabNext, keys.BindingDetailsTab:
		return m.cycleDetailsTab(+1), nil
	case keys.BindingTabPrev:
		return m.cycleDetailsTab(-1), nil
	case keys.BindingSearch:
		return m.openDetailsSearch(), nil
	case keys.BindingScrollUp, keys.BindingScrollDown, keys.BindingPageUp, keys.BindingPageDown:
		step := detailsScrollStep
		if id == keys.BindingScrollUp || id == keys.BindingPageUp {
			step = -step
		}
		return m.scrollDetails(step), nil
	case keys.BindingListUp, keys.BindingListDown, keys.BindingConfirm:
		if m.detailsActive() != TabDetailsTimeline && id != keys.BindingConfirm {
			step := 1
			if id == keys.BindingListUp {
				step = -1
			}
			return m.scrollDetails(step), nil
		}
		return m.timelineKey(msg)
	}
	if _, refused := detailsRefused[keys.MatchBinding(msg, mainBindings(m.keyMap))]; refused {
		return m, nil
	}
	return m.mainDispatch(msg)
}

// detailsFacts are attached Details' conditions for its bar.
func (m Model) detailsFacts() keys.DetailsFacts {
	f := keys.DetailsFacts{HasSeveralTabs: len(m.detailsTabs()) > 1, Back: m.detailsBack(), Scrolls: m.detailsScrolls(), Moves: m.detailsScrolls(), Filterable: m.detailsActive() == TabDetailsTimeline || m.detailsFilterable()}
	if m.detailsActive() == TabDetailsTimeline {
		f.OnTimeline = true
		if state.Interactive(m.st, m.detailsSurface()) {
			// marking is always on (decision 0064)
			f.OnTimelineRows, f.CanMark = true, true
			if r, ok := timeline.CursorRow(m.facts()); ok && r.Group != nil {
				f.OnDayRow, f.DayOpen = true, r.Group.Open
			}
		}
	}
	return f
}

// timelineSearchBindings is the bar while the Timeline's `/` line is open:
// Home, End, g and G are text or nothing there.
func timelineSearchBindings() []keys.BindingEntry {
	return keys.TitledLocal([]keys.BindingEntry{
		{ID: keys.BindingConfirm, Binding: key.NewBinding(key.WithKeys("enter")), Title: "Apply", BarKey: "enter", Bar: true},
		{ID: keys.BindingClose, Binding: key.NewBinding(key.WithKeys("esc")), Title: "Back", BarKey: "esc", Bar: true},
	})
}

// reportSearchBindings is the bar while a Details report's `/` line is open.
func reportSearchBindings() []keys.BindingEntry {
	return keys.TitledLocal([]keys.BindingEntry{
		{ID: keys.BindingConfirm, Binding: key.NewBinding(key.WithKeys("enter")), Title: "Apply", BarKey: "enter", Bar: true},
		{ID: keys.BindingClose, Binding: key.NewBinding(key.WithKeys("esc")), Title: "Back", BarKey: "esc", Bar: true},
		// A letter is text here, and no scroll or paging key is read.
	})
}

// timelineKey hands a key to the Timeline (step 7b). Enter on an event keeps
// Details open (the plan's 7b); the moment moved, the report's query ends, as
// on a step.
func (m Model) timelineKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	before := m.sit.Target()
	pressed, onRow := timeline.CursorRow(m.facts())
	typing := m.typingLine() == timeline.Surface
	if onRow && pressed.Group == nil && msg.Type == tea.KeyEnter && !typing && state.Interactive(m.st, timeline.Surface) && m.detailsActive() == TabDetailsTimeline {
		// Enter on an event walks the Bodies cursor to its body first, on the
		// frame shown, before the jump sets the frame waiting; Enter on another
		// tab leads nothing
		m = m.leadBodiesTo(pressed)
	}
	m, handled, quit := m.featureKey(msg)
	if quit {
		return m.quit()
	}
	if !m.sit.Target().Equal(before) {
		m = m.withReportSearch(detailsSearch{})
		m, _ = m.apply(door.ActOf(func(t *door.Act) { timeline.EndFilter(m.facts(), t) }))
	}
	if handled {
		return m.keepListening()
	}
	return m, nil
}
