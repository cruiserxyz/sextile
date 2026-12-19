package screen

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
)

// A command answers in the key bar's notice (Sprint IIa item 5: as the old
// screen did), for about three seconds; its end is the statechart's.

// barSays is the key bar as drawn, plain.
func barSays(m Model) string { return ansi.Strip(m.keyBar()) }

// The folder row says which way the folder now stands, the folder named
// first, and the notice's end takes it away.
func TestTheFolderRowSaysHowTheFolderStands(t *testing.T) {
	m, _ := folderRowWorld(t, store.PositionAsk)
	m.width, m.height = 132, 40
	m = pressFolderRow(t, m)
	want := "charts folder: " + protectedLine
	if !strings.Contains(barSays(m), want) {
		t.Fatalf("the key bar says %q, want %q", barSays(m), want)
	}
	next, _ := m.Update(noticeOverMsg{gen: m.st.Notice().Gen})
	if m = next.(Model); strings.Contains(barSays(m), want) {
		t.Errorf("the notice outlived its end: %q", barSays(m))
	}
}

// A command the gate refuses says why: a feature's own key with no city.
func TestARefusedCommandSaysWhy(t *testing.T) {
	sessionSandbox(t)
	m := New(offline(Options{Unlisted: []door.Feature{commandFeature(keys.BindingSaveChart, "!")}}))
	m.width, m.height = 132, 40
	m.st, _ = state.Step(m.st, state.StartDone{OK: true})
	m, _ = keysIn(t, m, "!")
	if want := "Needs a city with a time zone"; !strings.Contains(barSays(m), want) {
		t.Errorf("with no city the key bar says %q, want %q", barSays(m), want)
	}
}

// Before the start is done no city is known yet: a refused command says the
// charts are still being set up, never that a city is missing.
func TestARefusedCommandWhileStartingSaysNothingOfACity(t *testing.T) {
	sessionSandbox(t)
	m := New(offline(Options{Unlisted: []door.Feature{commandFeature(keys.BindingSaveChart, "!")}}))
	m.width, m.height = 132, 40
	m, _ = keysIn(t, m, "!")
	if m.st.Start() == state.Ready {
		t.Fatal("premise: the start is done")
	}
	if strings.Contains(barSays(m), "city") {
		t.Errorf("while starting the key bar says %q, which speaks of a city", barSays(m))
	}
	if want := "The charts are still being set up"; !strings.Contains(barSays(m), want) {
		t.Errorf("while starting the key bar says %q, want %q", barSays(m), want)
	}
}

// The old screen's own keys pressed while starting say why in the key bar,
// where the old screen said nothing (decision 0126): Open chart, as the
// charts are not set up, and Aspects, as the chart is still loading.
func TestTheKeysPressedWhileStartingSayWhy(t *testing.T) {
	t.Logf("holds the recordings %q and %q (decision 0126)", "01-open-chart~race-start", "13-aspects-chooser~race-start")
	for _, c := range []struct{ key, want string }{
		{"ctrl+o", "The charts are still being set up"},
		{"ctrl+a", "The chart is still loading"},
	} {
		sessionSandbox(t)
		m := New(offline(Options{}))
		m.width, m.height = 132, 40
		m, _ = keysIn(t, m, c.key)
		if m.st.Start() == state.Ready {
			t.Fatal("premise: the start is done")
		}
		if !strings.Contains(barSays(m), c.want) {
			t.Errorf("%s while starting: the key bar says %q, want %q", c.key, barSays(m), c.want)
		}
		if len(m.popups) != 0 {
			t.Errorf("%s while starting opened %v", c.key, kinds(m))
		}
	}
}

// Save off Now says why in the old screen's words.
func TestSaveOffNowSaysOnlyNow(t *testing.T) {
	d := startRestored(t)
	d.m = withCharts(t, d.m, "Anna")
	d.key("1")
	for range 10 {
		if d.m.blocked(keys.BindingSaveChart) == whyOnlyNow {
			break
		}
		d.key("down")
	}
	if d.m.blocked(keys.BindingSaveChart) != whyOnlyNow {
		t.Fatal("premise: no chart but Now under the cursor")
	}
	d.key("ctrl+s")
	if want := "Only Now can be saved. Move the cursor to Now."; !strings.Contains(barSays(d.m), want) {
		t.Errorf("Save off Now: the key bar says %q, want %q", barSays(d.m), want)
	}
}

// Enter on a Keybindings row whose command the gate refuses says why, as the
// command's own key does, and leaves the list open (the fourth gate site).
func TestKeybindingsEnterOnARefusedRowSaysWhy(t *testing.T) {
	m := New(offline(Options{}))
	m.width, m.height = 132, 40
	m.st, _ = state.Step(m.st, state.StartDone{OK: true})
	var tm tea.Model = m
	press := func(msg tea.KeyMsg) {
		tm, _ = tm.Update(msg)
	}
	press(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("?")})
	if len(tm.(Model).popups) != 1 {
		t.Fatalf("? opened %v", kinds(tm.(Model)))
	}
	for _, r := range "open chart" {
		press(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	press(tea.KeyMsg{Type: tea.KeyEnter})
	got := tm.(Model)
	if got.st.Notice().Text != "Needs a city with a time zone" {
		t.Errorf("Enter on Open chart before a city: notice %q, want the gate's why", got.st.Notice().Text)
	}
	if len(got.popups) != 1 {
		t.Errorf("Enter on a refused row closed the list: %v", kinds(got))
	}
}
