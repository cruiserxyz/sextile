package screen

import (
	"github.com/charmbracelet/bubbles/key"

	"github.com/cruiserxyz/sextile/internal/ui/keys"
)

// The main screen's key table, the old screen's whole (play c4607bad
// internal/ui/keys.go:31): the bar advertises it (decision 0032), the
// statechart drops its content entries while the focused panel takes none
// (decision 0035), and the screen handles the keys it has built.
//
// Each key that runs an action of its own is an entry of its own, with its own
// title; the bar names a pair under one word (BarTitle). Keys that run the same
// action are one entry. The commands' entries are made from their records.
func mainBindings(k keys.KeyMap) []keys.BindingEntry {
	return keys.Titled(append([]keys.BindingEntry{
		{ID: keys.BindingNextView, Group: keys.GroupNavigation, Binding: k.NextView, Title: "Next panel", BarKey: "right", Help: true},
		{ID: keys.BindingPrevView, Group: keys.GroupNavigation, Binding: k.PrevView, Title: "Previous panel", BarKey: "left", Help: true},
		// Enter opens Details: the title names the tab it will show (Timeline or
		// Report, by attachTab) and the bar offers it only while Details is on screen.
		{ID: keys.BindingAttach, Group: keys.GroupLocal, Binding: k.Attach, Title: "Timeline", TitleFn: func(c keys.Context) string { return c.Attach.Title }, BarKey: "enter", Bar: true, Help: true, When: func(c keys.Context) bool { return c.Attach.CanAttach }, Palette: true},
		// The Moon phase key comes after Enter, unpinned: it shows on a bar of usual
		// width and gives way to the pinned Commands, Keybindings and Quit when
		// the room is short.
		{ID: keys.BindingMoonPhase, Group: keys.GroupNavigation, Binding: k.MoonPhase, Title: "Next Moon phase", BarTitle: "Moon phase", BarKey: "p/P", BarWhen: func(c keys.Context) bool { return c.Main.MoonPhases }, Kept: true, Help: true, Bar: true},
		{ID: keys.BindingMoonPhasePrev, Group: keys.GroupNavigation, Binding: k.MoonPhasePrev, Title: "Previous Moon phase", BarKey: "P", Help: true},
		// Select, Step day and Move are shown only where they act: a key the
		// bar does not show does nothing and says nothing
		// (the specification Part B, § Bar conditions).
		{ID: keys.BindingSelect, Group: keys.GroupLocal, Binding: k.Select, Title: "Select", BarKey: "space", Bar: true, Help: true, When: func(c keys.Context) bool { return c.Main.Selects }, Palette: true},
		{ID: keys.BindingTimeStepDay, Group: keys.GroupNavigation, Binding: k.TimeStepDay, Title: "Step a day forward", BarTitle: "Step a day", BarKey: "d/D", Bar: true, Help: true, When: func(c keys.Context) bool { return c.Main.HasWorkspace }},
		{ID: keys.BindingTimeStepDayBack, Group: keys.GroupNavigation, Binding: k.TimeStepDayBack, Title: "Step a day back", BarKey: "D", Help: true, When: func(c keys.Context) bool { return c.Main.HasWorkspace }},
		{ID: keys.BindingSlotCycleUp, Group: keys.GroupNavigation, Binding: k.SlotCycleUp, Title: "Go to the chart above", BarKey: "up", Help: true, When: func(c keys.Context) bool { return c.Main.Moves }},
		{ID: keys.BindingSlotCycleDown, Group: keys.GroupNavigation, Binding: k.SlotCycleDown, Title: "Go to the chart below", BarKey: "down", Help: true, When: func(c keys.Context) bool { return c.Main.Moves }},
		// The list keys act on an anchored chart under the Chart panel's cursor,
		// and K / J only where it has a neighbour to swap with, so each is on
		// the bar exactly while it does something (D29). The Keybindings popup
		// lists them while the Chart panel has the focus and a chart is open.
		{ID: keys.BindingSlotMoveUp, Group: keys.GroupLocal, Binding: k.SlotMoveUp, Title: "Move chart up", BarKey: "K", Bar: true, Help: true, When: func(c keys.Context) bool { return c.Main.CanMoveUp }, HelpWhen: func(c keys.Context) bool { return c.Main.HoldsAChart && c.Main.ChartFocused }, Palette: true},
		{ID: keys.BindingSlotMoveDown, Group: keys.GroupLocal, Binding: k.SlotMoveDown, Title: "Move chart down", BarKey: "J", Bar: true, Help: true, When: func(c keys.Context) bool { return c.Main.CanMoveDown }, HelpWhen: func(c keys.Context) bool { return c.Main.HoldsAChart && c.Main.ChartFocused }, Palette: true},
		{ID: keys.BindingSlotDelete, Group: keys.GroupLocal, Binding: k.SlotDelete, Title: "Remove chart", BarKey: "del", Bar: true, Help: true, When: func(c keys.Context) bool { return c.Main.CanRemove }, HelpWhen: func(c keys.Context) bool { return c.Main.HoldsAChart && c.Main.ChartFocused }, Palette: true},
		{ID: keys.BindingFocusSession, Group: keys.GroupNavigation, Binding: k.FocusSession, Title: "Focus Status", BarTitle: "Focus panel", BarKey: "1-4", Bar: true, Help: true},
		{ID: keys.BindingFocusChart, Group: keys.GroupNavigation, Binding: k.FocusChart, Title: "Focus Chart", BarKey: "2", Help: true},
		{ID: keys.BindingFocusBodies, Group: keys.GroupNavigation, Binding: k.FocusBodies, Title: "Focus Positions", BarKey: "3", Help: true},
		{ID: keys.BindingFocusAspects, Group: keys.GroupNavigation, Binding: k.FocusAspects, Title: "Focus Aspects", BarKey: "4", Help: true},
		// Ctrl+PgUp/PgDn scroll the Details report from anywhere, so the bar names
		// them only while Details is on screen with more than it can show. Both
		// carry the condition: a key that cannot act does not match.
		{ID: keys.BindingScrollUp, Group: keys.GroupNavigation, Binding: k.ScrollUp, Title: "Scroll Details up", BarTitle: "Scroll Details", BarKey: "ctrl+pgup/pgdown", Help: true, When: func(c keys.Context) bool { return c.Main.DetailsScrolls }},
		{ID: keys.BindingScrollDown, Group: keys.GroupNavigation, Binding: k.ScrollDown, Title: "Scroll Details down", BarKey: "ctrl+pgdown", Help: true, When: func(c keys.Context) bool { return c.Main.DetailsScrolls }},
		{ID: keys.BindingDetailsTab, Group: keys.GroupNavigation, Binding: k.DetailsTab, Title: "Next Details tab", BarKey: "0", Help: true},
		{ID: keys.BindingTabPrev, Group: keys.GroupLocal, Binding: k.TabPrev, Title: "Previous tab", BarKey: "[", Help: true},
		{ID: keys.BindingTabNext, Group: keys.GroupLocal, Binding: k.TabNext, Title: "Next tab", BarKey: "]", Help: true},
		// The paging keys move the focused list's cursor (Chart, Bodies). Where the
		// focused panel owns no cursor, ⇞ ⇟ scroll Details as they always did, so
		// they are offered while Details has more than it shows; Home and End
		// have nothing to fall back to.
		{ID: keys.BindingPageUp, Group: keys.GroupNavigation, Binding: k.PageUp, Title: "Page list up", BarKey: "pgup", Help: true, When: func(c keys.Context) bool { return c.Main.Pages || c.Main.DetailsScrolls }},
		{ID: keys.BindingPageDown, Group: keys.GroupNavigation, Binding: k.PageDown, Title: "Page list down", BarKey: "pgdown", Help: true, When: func(c keys.Context) bool { return c.Main.Pages || c.Main.DetailsScrolls }},
		{ID: keys.BindingPageHome, Group: keys.GroupNavigation, Binding: k.CursorHome, Title: "First row", BarKey: "home/g", Help: true, When: func(c keys.Context) bool { return c.Main.Pages }},
		{ID: keys.BindingPageEnd, Group: keys.GroupNavigation, Binding: k.CursorEnd, Title: "Last row", BarKey: "end/G", Help: true, When: func(c keys.Context) bool { return c.Main.Pages }},
		{ID: keys.BindingTimeStepYear, Group: keys.GroupNavigation, Binding: k.TimeStepYear, Title: "Step a year forward", BarKey: "y/Y", Help: true},
		{ID: keys.BindingTimeStepYearBack, Group: keys.GroupNavigation, Binding: k.TimeStepYearBack, Title: "Step a year back", BarKey: "Y", Help: true},
		{ID: keys.BindingTimeStepMonth, Group: keys.GroupNavigation, Binding: k.TimeStepMonth, Title: "Step a month forward", BarKey: "o/O", Help: true},
		{ID: keys.BindingTimeStepMonthBack, Group: keys.GroupNavigation, Binding: k.TimeStepMonthBack, Title: "Step a month back", BarKey: "O", Help: true},
		{ID: keys.BindingTimeStepWeek, Group: keys.GroupNavigation, Binding: k.TimeStepWeek, Title: "Step a week forward", BarKey: "w/W", Help: true},
		{ID: keys.BindingTimeStepWeekBack, Group: keys.GroupNavigation, Binding: k.TimeStepWeekBack, Title: "Step a week back", BarKey: "W", Help: true},
		{ID: keys.BindingTimeStepHour, Group: keys.GroupNavigation, Binding: k.TimeStepHour, Title: "Step an hour forward", BarKey: "h/H", Help: true},
		{ID: keys.BindingTimeStepHourBack, Group: keys.GroupNavigation, Binding: k.TimeStepHourBack, Title: "Step an hour back", BarKey: "H", Help: true},
		{ID: keys.BindingTimeStepMinute, Group: keys.GroupNavigation, Binding: k.TimeStepMinute, Title: "Step a minute forward", BarKey: "m/M", Help: true},
		{ID: keys.BindingTimeStepMinuteBack, Group: keys.GroupNavigation, Binding: k.TimeStepMinuteBack, Title: "Step a minute back", BarKey: "M", Help: true},
		{ID: keys.BindingTimeStepSecond, Group: keys.GroupNavigation, Binding: k.TimeStepSecond, Title: "Step a second forward", BarKey: "s/S", Help: true},
		{ID: keys.BindingTimeStepSecondBack, Group: keys.GroupNavigation, Binding: k.TimeStepSecondBack, Title: "Step a second back", BarKey: "S", Help: true},
		{ID: keys.BindingJumpNow, Group: keys.GroupNavigation, Binding: k.JumpNow, Title: "Now", BarKey: "n", Help: true, Palette: true},
		{ID: keys.BindingOriginals, Group: keys.GroupGlobal, Binding: key.NewBinding(), Title: "Protect the charts folder, or not", Help: true, Palette: true},
		// Esc while a leader is pending. Not in the bar and not in the Keybindings popup: the
		// pending indicator is what tells the operator a leader is armed.
		{ID: keys.BindingCancelLeader, Group: keys.GroupGlobal, Binding: k.CancelLeader, Title: "Leave the command list", BarKey: "esc", When: func(c keys.Context) bool { return c.Leader.Pending }},
		{ID: keys.BindingForceQuit, Group: keys.GroupGlobal, Binding: k.ForceQuit, Title: "Quit from anywhere", BarKey: "ctrl+c", Help: true},
		// The comma is the key bar's word for the commands: it shows the leader
		// as configured. ⌃p opens the same popup.
		{ID: keys.BindingActions, Group: keys.GroupGlobal, Binding: k.Actions, Title: "Commands", BarKey: ",", BarKeyFn: func(c keys.Context) string { return c.Leader.Key }, Bar: true, Pinned: true, Help: true, Opens: true},
		{ID: keys.BindingHelp, Group: keys.GroupGlobal, Binding: k.Help, Title: "Keybindings", BarKey: "?", Bar: true, Pinned: true, Help: true, Palette: true, Opens: true},
		{ID: keys.BindingQuit, Group: keys.GroupGlobal, Binding: k.Quit, Title: "Quit", BarKey: "q", Bar: true, Pinned: true, Help: true, Palette: true},
	}, keys.CommandEntries()...))
}
