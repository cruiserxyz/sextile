package screen

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/screen/features/choosers"
)

// Decision 0015, ask once: without a stored city nothing that depends on the
// place is shown, and no chart is asked for. The judge sets three recordings
// aside for this test, where the old screen took the city from the time zone.
// The question is Settings opened on Default city, its chooser over it; with
// both closed the screen shows nothing of a place.
func TestNothingOfThePlaceWithoutACity(t *testing.T) {
	t.Logf("holds the recordings %q, %q and %q", "00-probe@nocity", "01-open-chart@nocity", "24-focus@nocity")
	m := New(Options{})
	var tm any = m
	steps := []any{
		probedMsg{}, ephemerisMsg{},
		prefsMsg{},
		atlasMsg{index: []location.Indexed{}},
		objectsMsg{}, aspectsMsg{},
	}
	for _, msg := range steps {
		next, cmd := tm.(Model).Update(msg)
		if cmd != nil {
			t.Fatalf("after %T a command was started: with no city nothing is asked", msg)
		}
		tm = next
	}
	got := tm.(Model)
	got.width, got.height = 132, 40
	if got.sit.HasCharts() {
		t.Error("charts were set up without a city")
	}
	if topKind(got) != string(choosers.KindCity) || len(got.popups) != 2 {
		t.Fatalf("the start asked no city: the top is %q (%d popups)", topKind(got), len(got.popups))
	}
	for range 2 {
		next, _ := got.Update(tea.KeyMsg{Type: tea.KeyEsc})
		got = next.(Model)
	}
	if len(got.popups) != 0 {
		t.Fatalf("two Esc left %d popups", len(got.popups))
	}
	// Nothing but the empty frames: their titles, the empty count, why they
	// are empty and the box lines, the Status panel's session line and the key bar,
	// which name no place. Anything else would be a fact shown. It holds after
	// each focus key and click of the 24-focus script too, and focus moves as
	// it does with a city.
	placeFree := func(m Model, after string) {
		t.Helper()
		lines := strings.Split(ansi.Strip(m.View()), "\n")
		// Details is blanked out first: its title names no place, and under
		// Status its Credits and Session name none either.
		if r, ok := m.layout().rects[PanelDetails]; ok {
			for y := r.y; y < r.y+r.h && y < len(lines); y++ {
				row := []rune(lines[y])
				for x := r.x; x < r.x+r.w && x < len(row); x++ {
					row[x] = ' '
				}
				lines[y] = string(row)
			}
		}
		view := strings.Join(lines[:len(lines)-KeyBarHeight], "\n")
		rest := strings.NewReplacer("[1] Status", "", m.sessionLine(), "", "[2] Chart", "", "[3] Positions", "", "[4] Aspects", "", "Log", "", "0 of 0", "").Replace(view)
		// The chart panels say why they are empty, wrapped to their width
		// (TestNoCityIsSaidInThePanels): those words name no place.
		// The Log says only that no city is set, which names none.
		var said []string
		for _, l := range m.panelLines() {
			said = append(said, string(l.Group), l.Text)
		}
		if len(said) > 0 && !slices.Equal(said, []string{"City", "The default city is not set yet"}) {
			t.Fatalf("after %s the Log says %q without a city", after, said)
		}
		why := append(strings.Fields(m.st.Bare()), said...)
		slices.SortFunc(why, func(a, b string) int { return len(b) - len(a) })
		for _, w := range why {
			rest = strings.ReplaceAll(rest, w, "")
		}
		for _, r := range rest {
			if !strings.ContainsRune(" \n╭╮╰╯─│├┤┈┃╶╴▸", r) {
				t.Fatalf("after %s the screen shows %q without a city:\n%s", after, r, view)
			}
		}
		// The key bar holds only the main table's words and keys.
		// Longest first, so a one-letter key never cuts a word apart.
		words := []string{"Details"} // Enter's word (keyFacts)
		for _, e := range mainBindings(m.keyMap) {
			words = append(words, "<"+e.BarKey+">", e.BarTitle, e.Title, e.BarKey)
		}
		slices.SortFunc(words, func(a, b string) int { return len(b) - len(a) })
		bar := lines[len(lines)-1]
		for _, w := range words {
			if w != "" {
				bar = strings.ReplaceAll(bar, w, "")
			}
		}
		for _, r := range bar {
			if !strings.ContainsRune(" |:,", r) {
				t.Fatalf("after %s the key bar holds %q, not one of its words:\n%s", after, r, lines[len(lines)-1])
			}
		}
	}
	placeFree(got, "the start")
	focusSteps := []struct {
		msg   tea.Msg
		focus PanelID
	}{
		{tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("1")}, PanelStatus},
		{tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("4")}, PanelAspects},
		{tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("2")}, PanelChart},
		{tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("2")}, PanelChart},
		{tea.KeyMsg{Type: tea.KeyShiftTab}, PanelStatus},
		{tea.KeyMsg{Type: tea.KeyShiftTab}, PanelAspects},
		{tea.KeyMsg{Type: tea.KeyTab}, PanelStatus},
		{tea.KeyMsg{Type: tea.KeyRight}, PanelChart},
		{tea.KeyMsg{Type: tea.KeyLeft}, PanelStatus},
		{tea.KeyMsg{Type: tea.KeyRight}, PanelChart},
		{tea.MouseMsg{X: 2, Y: 0, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft}, PanelStatus},
		{tea.MouseMsg{X: 2, Y: 4, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft}, PanelChart},
		{tea.MouseMsg{X: 90, Y: 10, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft}, PanelChart},
	}
	for _, st := range focusSteps {
		next, cmd := got.Update(st.msg)
		if cmd != nil {
			t.Fatalf("after %v a command was started: with no city nothing is asked", st.msg)
		}
		got = next.(Model)
		if got.focused() != st.focus {
			t.Fatalf("after %v focus is on %s, want %s", st.msg, got.focused(), st.focus)
		}
		placeFree(got, fmt.Sprint(st.msg))
	}
	if !strings.Contains(strings.Join(got.Reports(), "\n"), "The default city is not set yet") {
		t.Errorf("reports %q: the missing city is not said", got.Reports())
	}
}

// With no city the panels that would show a chart say why they show none,
// and none draws the waiting mark: nothing is waited for (decision 0015
// until the city question; the screen cannot lie, I2 and I10).
func TestNoCityIsSaidInThePanels(t *testing.T) {
	m := New(Options{})
	var tm tea.Model = m
	for _, msg := range []tea.Msg{probedMsg{}, ephemerisMsg{}, prefsMsg{},
		atlasMsg{index: []location.Indexed{}}, objectsMsg{}, aspectsMsg{}} {
		tm, _ = tm.Update(msg)
	}
	got := tm.(Model)
	got.width, got.height = 132, 40
	got = got.attachDetails()
	lines := strings.Split(ansi.Strip(got.View()), "\n")
	for _, p := range []PanelID{PanelBodies, PanelAspects, PanelDetails} {
		r, ok := got.layout().rects[p]
		if !ok {
			t.Fatalf("%s is not on screen", p)
		}
		var body []string
		for y := r.y + 1; y < r.y+r.h-1 && y < len(lines); y++ {
			body = append(body, string([]rune(lines[y])[r.x+1:r.x+r.w-1]))
		}
		text := strings.Join(strings.Fields(strings.Join(body, " ")), " ")
		if strings.Contains(text, "…") {
			t.Errorf("%s draws the waiting mark with nothing to wait for: %q", p, text)
		}
		if !strings.Contains(text, "No city is set, so no chart is cast.") {
			t.Errorf("%s does not say why it is empty: %q", p, text)
		}
	}
}
