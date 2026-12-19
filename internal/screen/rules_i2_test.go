package screen

import (
	"fmt"
	"maps"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/ui/drawn"
)

// noCityScreen is the ready screen with no city, Details attached, in a
// window of 132 by 40.
func noCityScreen(t *testing.T) Model {
	t.Helper()
	var tm tea.Model = New(Options{})
	for _, msg := range []tea.Msg{probedMsg{}, ephemerisMsg{}, prefsMsg{},
		atlasMsg{index: []location.Indexed{}}, objectsMsg{}, aspectsMsg{}} {
		tm, _ = tm.Update(msg)
	}
	m := tm.(Model)
	m.width, m.height = 132, 40
	return m.attachDetails()
}

// framed is a blank frame of the layout's window with text written at the
// top left of each named panel's body.
func framed(lay *screenLayout, w, h int, text map[PanelID]string) string {
	rows := make([][]rune, h)
	for y := range rows {
		rows[y] = []rune(strings.Repeat(" ", w))
	}
	for id, s := range text {
		r := lay.rects[id]
		copy(rows[r.y+1][r.x+1:], []rune(s))
	}
	out := make([]string, h)
	for y, r := range rows {
		out[y] = string(r)
	}
	return strings.Join(out, "\n")
}

// I2 holds on the ready screen with no city: every chart panel says why.
func TestTheNoCityScreenKeepsRuleI2(t *testing.T) {
	m := noCityScreen(t)
	for _, b := range m.BrokenRules(m, nil) {
		if b.Rule == "I2" {
			t.Errorf("I2 broken on the no-city screen: %s", b.Said)
		}
	}
}

// I2's reading of the frame fails by name for a panel drawing the waiting
// mark, for a panel saying something else, and for a screen with no reason;
// it passes for panels that say the reason, wrapped or cut.
func TestRuleI2FailsByName(t *testing.T) {
	m := noCityScreen(t)
	lay, why := m.layout(), m.st.Bare()
	if why == "" {
		t.Fatal("fixture: the no-city screen has no reason")
	}
	said := map[PanelID]string{PanelBodies: why[:20], PanelAspects: why, PanelDetails: why}
	if got := noChartsUnsaid(framed(lay, m.width, m.height, said), lay, why); got != "" {
		t.Errorf("panels that say the reason: %q", got)
	}
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{"the waiting mark", drawn.Wait, fmt.Sprintf("%s draws the waiting mark", PanelAspects)},
		{"another sentence", "Loading", fmt.Sprintf("%s does not say why", PanelAspects)},
		{"nothing", "", fmt.Sprintf("%s does not say why", PanelAspects)},
	} {
		text := map[PanelID]string{PanelBodies: why, PanelAspects: tc.body, PanelDetails: why}
		if got := noChartsUnsaid(framed(lay, m.width, m.height, text), lay, why); !strings.Contains(got, tc.want) {
			t.Errorf("%s in Aspects: %q, want %q", tc.name, got, tc.want)
		}
	}
	folded := *lay
	folded.rects = maps.Clone(lay.rects)
	r := folded.rects[PanelAspects]
	r.h = 1
	folded.rects[PanelAspects] = r
	text := map[PanelID]string{PanelBodies: why, PanelAspects: why, PanelDetails: why}
	if got := noChartsUnsaid(framed(&folded, m.width, m.height, text), &folded, why); got != "" {
		t.Errorf("Aspects folded to its title: %q, want no break (it has no body)", got)
	}
	if got := noChartsUnsaid("", lay, ""); !strings.Contains(got, "no reason") {
		t.Errorf("a ready screen with no charts and no reason: %q", got)
	}
}
