package screen

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	settingspopup "github.com/cruiserxyz/sextile/internal/screen/features/settings"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
)

func send(m Model, k tea.KeyMsg) Model {
	next, _ := m.Update(k)
	return next.(Model)
}

func runes(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

var (
	escKey   = tea.KeyMsg{Type: tea.KeyEsc}
	enterKey = tea.KeyMsg{Type: tea.KeyEnter}
	ctrlP    = tea.KeyMsg{Type: tea.KeyCtrlP}
)

func readyScreen() Model {
	m := textScreen()
	m.st, _ = state.Step(m.st, state.StartDone{OK: true})
	return m
}

func kbOf(t *testing.T, m Model) kbPopup {
	t.Helper()
	top, ok := m.topPopup()
	if !ok {
		t.Fatal("no popup is open")
	}
	kb, ok := top.p.(kbPopup)
	if !ok {
		t.Fatalf("the popup on top is %T, not Keybindings", top.p)
	}
	if n := len(m.st.Popups()); n == 0 || m.st.Popups()[n-1].Kind != kindKeybindings || m.st.Popups()[n-1].Invocation != top.inv {
		t.Fatalf("the statechart's top is %+v, the screen's %d", m.st.Popups(), top.inv)
	}
	return kb
}

func bar(m Model) string {
	rows := strings.Split(ansi.Strip(m.View()), "\n")
	return rows[len(rows)-1]
}

// `?` opens Keybindings over the main screen, at its keys: drawn, on the
// statechart, its own key bar. Esc and `?` close it.
func TestQuestionMarkOpensAndClosesKeybindings(t *testing.T) {
	for _, closer := range []tea.KeyMsg{escKey, runes("?")} {
		m := send(readyScreen(), runes("?"))
		kb := kbOf(t, m)
		if kb.st.Title != "Keybindings" || kb.st.Cursor != 0 {
			t.Fatalf("opened: title %q cursor %d", kb.st.Title, kb.st.Cursor)
		}
		view := ansi.Strip(m.View())
		if !strings.Contains(view, "Keybindings") || !strings.Contains(view, "(Type to filter)") {
			t.Fatalf("the popup is not drawn:\n%s", view)
		}
		if b := bar(m); !strings.Contains(b, "Close: <esc>/?") {
			t.Fatalf("the bar is not the popup's: %q", b)
		}
		if m = send(m, closer); len(m.popups) != 0 || len(m.st.Popups()) != 0 {
			t.Fatalf("%s left the popup open", closer)
		}
		if strings.Contains(ansi.Strip(m.View()), "(Type to filter)") {
			t.Fatal("the popup is still drawn")
		}
	}
}

// Typing filters; `?` is text while a filter is typed; Esc clears the filter
// first, then closes; the leader key is neither text nor a menu over it.
func TestKeybindingsFilter(t *testing.T) {
	m := send(readyScreen(), runes("?"))
	all := len(kbOf(t, m).st.Matches)
	for _, k := range []string{"d", "a", "y"} {
		m = send(m, runes(k))
	}
	kb := kbOf(t, m)
	if kb.st.FilterText != "day" || len(kb.st.Matches) == 0 || len(kb.st.Matches) >= all {
		t.Fatalf("filter %q: %d of %d rows", kb.st.FilterText, len(kb.st.Matches), all)
	}
	if b := bar(m); !strings.Contains(b, "Clear") {
		t.Fatalf("the bar does not offer Clear: %q", b)
	}
	if m = send(m, runes("?")); kbOf(t, m).st.FilterText != "day?" {
		t.Fatalf("? typed into the filter: %q", kbOf(t, m).st.FilterText)
	}
	if m = send(m, runes(",")); kbOf(t, m).st.FilterText != "day?" || m.st.Leader().Pending {
		t.Fatalf("the leader key over Keybindings: filter %q, menu %v", kbOf(t, m).st.FilterText, m.st.Leader().Pending)
	}
	if m = send(m, escKey); kbOf(t, m).st.FilterText != "" || len(kbOf(t, m).st.Matches) != all {
		t.Fatal("the first esc did not clear the filter")
	}
	if m = send(m, escKey); len(m.popups) != 0 {
		t.Fatal("the second esc did not close the popup")
	}
}

// Ctrl+P opens the same popup at the commands, the cursor on the first.
func TestCtrlPOpensAtTheCommands(t *testing.T) {
	m := send(readyScreen(), ctrlP)
	kb := kbOf(t, m)
	if kb.st.Cursor < 0 || kb.st.Cursor >= len(kb.st.Matches) || kb.st.Matches[kb.st.Cursor].Group != keys.GroupGlobal {
		t.Fatalf("the cursor is not on a command: %d", kb.st.Cursor)
	}
	if first := send(readyScreen(), runes("?")); kbOf(t, first).st.Cursor == kb.st.Cursor {
		t.Fatal("Ctrl+P opened where ? does")
	}
}

// cursorOn moves the popup's cursor to the row titled desc.
func cursorOn(t *testing.T, m Model, desc string) Model {
	t.Helper()
	for range len(kbOf(t, m).st.Matches) {
		kb := kbOf(t, m)
		if kb.st.Matches[kb.st.Cursor].Desc == desc {
			return m
		}
		m = send(m, tea.KeyMsg{Type: tea.KeyDown})
	}
	t.Fatalf("no row %q", desc)
	return m
}

// Enter runs a row as its key would, once the popup has closed: a key row by
// pressing its key where the popup was opened, a command by its id.
func TestEnterRunsARow(t *testing.T) {
	m := cursorOn(t, send(readyScreen(), runes("?")), "Focus Positions")
	if m = send(m, enterKey); len(m.popups) != 0 || m.focused() != PanelBodies {
		t.Fatalf("Enter on Focus Positions: %d popups, focus %s", len(m.popups), m.focused())
	}
	m = cursorOn(t, send(readyScreen(), runes("?")), "Quit")
	if m = send(m, enterKey); !m.isQuitting() {
		t.Fatal("Enter on Quit did not quit")
	}
	m = cursorOn(t, send(readyScreen(), runes("?")), "Keybindings")
	if m = send(m, enterKey); len(m.popups) != 1 || kbOf(t, m).st.Cursor != 0 {
		t.Fatal("Enter on Keybindings did not open it afresh")
	}
}

// A row that cannot run is drawn struck through and Enter on it does nothing.
func TestEnterOnARowThatCannotRun(t *testing.T) {
	m := cursorOn(t, send(readyScreen(), runes("?")), "Sessions")
	kb := m.live(kbOf(t, m)).(kbPopup)
	if !kb.off(kb.st.Matches[kb.st.Cursor]) {
		t.Fatal("Sessions is not drawn as one that cannot run")
	}
	if !regexp.MustCompile(`\x1b\[9m(?:\x1b\[[0-9;]*m)*Sessions`).MatchString(m.View()) {
		t.Fatal("Sessions is not struck through")
	}
	before := kbOf(t, m).st
	if m = send(m, enterKey); len(m.popups) != 1 || kbOf(t, m).st.Cursor != before.Cursor {
		t.Fatal("Enter on a row that cannot run changed something")
	}
}

// A command whose feature is not built closes the popup and does nothing
// else (decision 0048): no focus, no sitting, no report.
func TestEnterOnACommandNotBuilt(t *testing.T) {
	m := cursorOn(t, send(readyScreen(), runes("?")), "Wheel image")
	if kb := m.live(kbOf(t, m)).(kbPopup); kb.off(kb.st.Matches[kb.st.Cursor]) {
		t.Fatal("Wheel image cannot run in the setup")
	}
	reports, id := len(m.Reports()), m.sit.ID()
	if m = send(m, enterKey); len(m.popups) != 0 || m.focused() != PanelChart || len(m.Reports()) != reports || m.sit.ID() != id || m.isQuitting() {
		t.Fatal("a command not built did something")
	}
}

// The mouse is ignored while a popup is open.
func TestTheMouseIsIgnoredUnderKeybindings(t *testing.T) {
	m := send(readyScreen(), runes("?"))
	r := m.layout().rects[PanelBodies]
	next, _ := m.Update(tea.MouseMsg{X: r.x + 1, Y: r.y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if next.(Model).focused() != PanelChart || len(next.(Model).popups) != 1 {
		t.Fatal("a click reached the screen under Keybindings")
	}
}

// The comma menu: `,` arms it and the bar becomes the menu; Esc closes it;
// `?` closes it and opens Keybindings; the first key of a two-key sequence
// waits; a sequence that names a command not built, or nothing, closes it and
// changes nothing else. Every key is consumed: `, 3` focuses nothing.
func TestTheCommaMenu(t *testing.T) {
	m := send(readyScreen(), runes(","))
	if !m.st.Leader().Pending {
		t.Fatal(", did not open the menu")
	}
	if b := bar(m); !strings.Contains(b, "o open") || !strings.Contains(b, "esc") {
		t.Fatalf("the bar is not the menu: %q", b)
	}
	if m = send(m, escKey); m.st.Leader().Pending || len(m.popups) != 0 {
		t.Fatal("esc did not close the menu")
	}
	m = send(send(m, runes(",")), runes("?"))
	if m.st.Leader().Pending {
		t.Fatal(", ? left the menu open")
	}
	kbOf(t, m)
	m = send(send(readyScreen(), runes(",")), runes("c"))
	if !m.st.Leader().Pending || len(m.st.Leader().Seq) != 1 {
		t.Fatalf(", c: %+v", m.st.Leader())
	}
	if b := bar(m); strings.TrimRight(b, " ") != " s settings  <esc>" {
		t.Fatalf("the bar after , c: %q", b)
	}
	for _, seq := range [][]string{{",", "x"}, {",", "e"}, {",", "j"}, {",", "3"}, {",", "q"}} {
		m := readyScreen()
		reports, id := len(m.Reports()), m.sit.ID()
		for _, k := range seq {
			m = send(m, runes(k))
		}
		if m.st.Leader().Pending || len(m.popups) != 0 || m.focused() != PanelChart || len(m.Reports()) != reports || m.sit.ID() != id || m.isQuitting() {
			t.Fatalf("%v: did more than close the menu", seq)
		}
	}
}

// Ctrl+C quits with the menu open; a click still focuses a panel and leaves
// the menu waiting, as the old screen does.
func TestTheCommaMenuAndOtherInputs(t *testing.T) {
	m := send(readyScreen(), runes(","))
	if q := send(m, tea.KeyMsg{Type: tea.KeyCtrlC}); !q.isQuitting() {
		t.Fatal("ctrl+c did not quit with the menu open")
	}
	r := m.layout().rects[PanelBodies]
	next, _ := m.Update(tea.MouseMsg{X: r.x + 1, Y: r.y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if m = next.(Model); m.focused() != PanelBodies || !m.st.Leader().Pending {
		t.Fatalf("a click with the menu open: focus %s, menu %v", m.focused(), m.st.Leader().Pending)
	}
}

// A popup that pushes another is drawn alone unless the upper one is drawn
// over it; Replace keeps the invocation and changes the statechart's kind.
// withBoxes is m with the kinds of the boxPopups below declared, as a feature
// declares its popups.
func withBoxes(m Model) Model {
	var decls []door.PopupDecl
	for _, k := range []state.PopupKind{"low", "high", "alone", "lower", "list", "form"} {
		decls = append(decls, door.PopupDecl{Kind: k, Leave: door.Close})
	}
	m.opt.Unlisted = append(slices.Clone(m.opt.Unlisted), door.Feature{Name: "boxes", Popups: decls})
	return m
}

func TestTheStackDrawsAndReplaces(t *testing.T) {
	m := withBoxes(readyScreen())
	m, _ = m.apply(door.ActOf(func(t *door.Act) { t.Push(boxPopup{kind: "low", text: "LOWBOX\n      \n      \nLOWEND"}) }))
	m, _ = m.apply(door.ActOf(func(t *door.Act) { t.Push(boxPopup{kind: "high", text: "HIGH", over: true}) }))
	if v := m.View(); !strings.Contains(v, "LOWBOX") || !strings.Contains(v, "HIGH") {
		t.Fatal("a popup drawn over the one below hides it")
	}
	m, _ = m.apply(door.ActOf(func(t *door.Act) { t.Push(boxPopup{kind: "alone", text: "ALONE"}) }))
	if v := m.View(); strings.Contains(v, "LOWBOX") || strings.Contains(v, "HIGH") || !strings.Contains(v, "ALONE") {
		t.Fatal("a popup that stands alone shows the ones below")
	}
	low := m.st.Popups()[0].Invocation
	m, _ = m.apply(door.ActOf(func(t *door.Act) { t.Replace(low, boxPopup{kind: "lower", text: "X"}) }))
	if m.st.Popups()[0] != (state.Popup{Kind: "lower", Invocation: low}) || m.stack()[0].p.Kind() != "lower" {
		t.Fatalf("replace: %+v", m.st.Popups())
	}
	// `?` over a listed popup opens Keybindings over it, drawn over it.
	m = withBoxes(readyScreen())
	m, _ = m.apply(door.ActOf(func(t *door.Act) { t.Push(boxPopup{kind: "list", text: "LISTBOX", listed: true}) }))
	m = send(m, runes("?"))
	kbOf(t, m)
	if len(m.popups) != 2 || m.stack()[0].p.Kind() != "list" {
		t.Fatal("Keybindings over a listed popup")
	}
	if m = send(m, escKey); len(m.popups) != 1 || m.stack()[0].p.Kind() != "list" {
		t.Fatal("closing Keybindings did not give the keys back to the popup below")
	}
	// Over a popup that is not listed, `?` is the popup's own key.
	m = withBoxes(readyScreen())
	m, _ = m.apply(door.ActOf(func(t *door.Act) { t.Push(boxPopup{kind: "form", text: "FORM"}) }))
	if m = send(m, runes("?")); len(m.popups) != 1 || m.stack()[0].p.(boxPopup).typed != "?" {
		t.Fatal("? over a form did not reach the form")
	}
}

// boxPopup is a popup with a box of one word that types every key.
type boxPopup struct {
	kind         state.PopupKind
	text, typed  string
	over, listed bool
}

func (b boxPopup) Kind() state.PopupKind { return b.kind }
func (b boxPopup) Update(_ door.Facts, _ uint64, k tea.KeyMsg, _ *door.Act) door.Popup {
	b.typed += k.String()
	return b
}
func (b boxPopup) Over() bool                      { return b.over }
func (b boxPopup) Listed() bool                    { return b.listed }
func (b boxPopup) Box(door.Facts, int, int) string { return "[" + b.text + "]" }

// The Details scroll rows are drawn as the old screen draws them while
// Details is not built: plain where Details is on screen, whose first tab is
// longer than the panel (recording 14, step 3: "Scroll Details down"); struck
// where the layout has no Details.
func TestDetailsScrollRowsLookAsTheOldScreen(t *testing.T) {
	for _, c := range []struct {
		w, h   int
		struck bool
	}{{132, 40, false}, {66, 15, true}} {
		m := readyScreen()
		m.width, m.height = c.w, c.h
		m = send(m, runes("?"))
		kb := m.live(kbOf(t, m)).(kbPopup)
		found := false
		for _, r := range kb.st.All {
			if r.ID == keys.BindingScrollDown || r.ID == keys.BindingScrollUp {
				found = true
				if kb.off(r) != c.struck {
					t.Errorf("%dx%d: %s struck %v, the old screen %v", c.w, c.h, r.Desc, kb.off(r), c.struck)
				}
			}
		}
		if !found {
			t.Fatalf("%dx%d: no Details scroll row", c.w, c.h)
		}
	}
}

// Keybindings lists the settings popup as ", c s Settings…", right below the
// one-key rows (decision 0075), and `,l` as Choose city.
func TestKeybindingsListsSettingsAfterTheOneKeyRows(t *testing.T) {
	rows := kbOf(t, send(readyScreen(), runes("?"))).st.All
	i := slices.IndexFunc(rows, func(r keys.Row) bool { return r.ID == keys.BindingSettings })
	if i < 1 {
		t.Fatal("no Settings row")
	}
	if r := rows[i]; r.Key != ", c s" || r.Desc != "Settings" || !r.Opens {
		t.Fatalf("the Settings row: %+v", r)
	}
	if prev := rows[i-1]; prev.ID != keys.BindingLogConsole {
		t.Errorf("above Settings: %+v, want Log", prev)
	}
	view := ansi.Strip(send(send(readyScreen(), runes("?")), runes("settings")).View())
	if !regexp.MustCompile(`, c s +Settings…`).MatchString(view) {
		t.Fatalf("the row is not drawn as , c s Settings…:\n%s", view)
	}
}

// `,cs` opens the settings popup on top, its own bar drawn; `?` opens
// Keybindings over it at its keys; Esc closes Keybindings, then the popup.
func TestCommaCSOpensTheSettingsPopup(t *testing.T) {
	sessionSandbox(t)
	m := textScreen()
	m = New(offline(Options{Config: m.opt.Config, Unlisted: []door.Feature{settingspopup.Feature(settingspopup.Config{})}}))
	m.width, m.height = 132, 40
	m.sit = textScreen().sit
	m.st, _ = state.Step(m.st, state.StartDone{OK: true})
	m = send(send(send(m, runes(",")), runes("c")), runes("s"))
	top, ok := m.topPopup()
	if !ok || top.p.Kind() != settingspopup.Kind {
		t.Fatalf(", c s did not open the settings popup: %+v", m.st.Popups())
	}
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "Settings") || !strings.Contains(view, "─── Basic") {
		t.Fatalf("the popup is not drawn:\n%s", view)
	}
	if b := bar(m); !strings.HasPrefix(b, " Change: <enter> | Close: <esc>") {
		t.Fatalf("the bar over the popup: %q", b)
	}
	m = send(m, runes("?"))
	kb := kbOf(t, m)
	if !strings.Contains(kb.st.Title, "Settings") {
		t.Fatalf("Keybindings over the popup is titled %q", kb.st.Title)
	}
	if m = send(m, escKey); len(m.popups) != 1 {
		t.Fatalf("esc left %d popups, want the settings popup", len(m.popups))
	}
	if m = send(m, escKey); len(m.popups) != 0 {
		t.Fatal("esc did not close the settings popup")
	}
}

// The comma menu is drawn in its own neon (term.MenuColour, 256-colour 39),
// keys and words alike; the resting bar it replaces keeps the key bar's blue.
func TestTheCommaMenuIsNeon(t *testing.T) {
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(prev) })
	m := readyScreen()
	m.opt.Config = Config{Color: ColorAlways}
	lastRow := func(m Model) string {
		rows := strings.Split(m.View(), "\n")
		return rows[len(rows)-1]
	}
	if rest := lastRow(m); strings.Contains(rest, "38;5;39") || !strings.Contains(rest, "\x1b[") {
		t.Errorf("the resting bar is neon, or drawn without colour: %q", rest)
	}
	menu := lastRow(send(m, runes(",")))
	sgr := regexp.MustCompile("\x1b\\[[0-9;]*m")
	for _, part := range []string{"o", "open", "esc"} {
		i := strings.Index(menu, part)
		codes := sgr.FindAllString(menu[:max(i, 0)], -1)
		if i < 0 || len(codes) == 0 || !strings.Contains(codes[len(codes)-1], "38;5;39") {
			t.Errorf("%q is not in the menu's neon: %q", part, menu)
		}
	}
}
