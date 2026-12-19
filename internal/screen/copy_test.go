package screen

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
)

// Copy in the Chart panel: `,y` copies every row with no chart selected, the
// selected rows in slot order with any, each row as the panel shows it
// without the panel's width; the Log counts them (changelog 0.1.4, old
// TestCopyAllChartPanel and its selected case in log_focus_test.go).
func TestCopyInTheChartPanelTakesTheSelectedChartsOrAll(t *testing.T) {
	d, _ := chartsScreen(t, true, nil)
	d.m.st, _ = state.Step(d.m.st, state.StartDone{OK: true})
	d.m = withCharts(t, d.m, "Anna", "Bruno")
	var got []string
	d.m.opt.Clipboard = func(text string) error { got = append(got, text); return nil }
	d.m = d.m.focusTo(PanelChart)
	comma := func() { d.key(runes(","), runes("y")) }

	comma()
	if len(got) != 1 {
		t.Fatalf(",y with nothing selected sent %d copies", len(got))
	}
	rows := strings.Split(got[0], "\n")
	if len(rows) != 3 || !strings.HasPrefix(rows[0], "Anna ") || !strings.HasPrefix(rows[1], "Bruno ") || !strings.HasPrefix(rows[2], "~ ") {
		t.Fatalf(",y with nothing selected copied %q, want Anna's, Bruno's and Now's rows", rows)
	}
	for _, r := range rows {
		if r != strings.TrimRight(r, " ") || strings.Contains(r, "\x1b") {
			t.Errorf("a copied row is not plain: %q", r)
		}
	}
	if last := d.m.Reports()[len(d.m.Reports())-1]; last != "3 rows copied" {
		t.Errorf("the Log says %q, want \"3 rows copied\"", last)
	}
	if n := d.m.st.Notice().Text; n != "Copied" {
		t.Errorf("the key bar says %q, want \"Copied\"", n)
	}

	// Select Bruno (the second row): only its row goes, with its mark.
	up := tea.KeyMsg{Type: tea.KeyUp}
	d.key(up, up, up, tea.KeyMsg{Type: tea.KeyDown}, spaceKey)
	comma()
	if len(got) != 2 || strings.Contains(got[1], "\n") || !strings.Contains(got[1], "Bruno ") {
		t.Fatalf(",y with Bruno selected copied %q, want Bruno's row alone", got[len(got)-1])
	}
	if last := d.m.Reports()[len(d.m.Reports())-1]; last != "1 row copied" {
		t.Errorf("the Log says %q, want \"1 row copied\"", last)
	}

	// Now and Anna as well, in that order: the three go in slot order.
	d.key(tea.KeyMsg{Type: tea.KeyDown}, spaceKey, up, up, spaceKey)
	comma()
	three := strings.Split(got[2], "\n")
	if len(three) != 3 || !strings.Contains(three[0], "Anna ") || !strings.Contains(three[1], "Bruno ") || !strings.Contains(three[2], "~ ") {
		t.Errorf(",y with all three selected copied %q, want Anna's, Bruno's and Now's rows", three)
	}
}

// A copy the clipboard refuses says so in the Log and on the key bar, and
// counts nothing as copied.
func TestACopyThatFailsSaysSo(t *testing.T) {
	d, _ := chartsScreen(t, true, nil)
	d.m.st, _ = state.Step(d.m.st, state.StartDone{OK: true})
	d.m = withCharts(t, d.m, "Anna")
	d.m.opt.Clipboard = func(string) error { return errors.New("no terminal") }
	d.m = d.m.focusTo(PanelChart)
	d.key(runes(","), runes("y"))
	if last := d.m.Reports()[len(d.m.Reports())-1]; last != "the rows were not copied, the clipboard is unavailable" {
		t.Errorf("the Log says %q", last)
	}
	if n := d.m.st.Notice().Text; n != "Copy failed: the clipboard is unavailable." {
		t.Errorf("the key bar says %q", n)
	}
}

// The row copied is the row the panel shows: the same words, in the same
// order, as the panel draws Anna's row at a width that cuts nothing.
func TestTheCopiedRowIsTheRowShown(t *testing.T) {
	d, _ := chartsScreen(t, true, nil)
	d.m.st, _ = state.Step(d.m.st, state.StartDone{OK: true})
	d.m = withCharts(t, d.m, "Anna")
	var got string
	d.m.opt.Clipboard = func(text string) error { got = text; return nil }
	d.m = d.m.focusTo(PanelChart)
	d.key(runes(","), runes("y"))
	shown := ""
	for _, l := range strings.Split(d.m.View(), "\n") {
		if strings.Contains(ansi.Strip(l), "Tue Jan  1, 1980") {
			shown = l
			break
		}
	}
	first := strings.Split(got, "\n")[0]
	if shown == "" || !strings.Contains(strings.Join(strings.Fields(plainRows(shown)[0]), " "), strings.Join(strings.Fields(first), " ")) {
		t.Errorf("copied %q; the panel shows %q", first, shown)
	}
}

// Before the start is done the Chart panel draws no row, and Copy copies none:
// the key bar says the chart is still loading.
func TestCopyCopiesNothingTheChartPanelDoesNotShow(t *testing.T) {
	d, _ := chartsScreen(t, true, nil)
	d.m = withCharts(t, d.m, "Anna")
	copied := false
	d.m.opt.Clipboard = func(string) error { copied = true; return nil }
	d.m = d.m.focusTo(PanelChart)
	d.key(runes(","), runes("y"))
	if copied {
		t.Error("Copy copied rows the Chart panel does not show")
	}
	if n := d.m.st.Notice().Text; !strings.Contains(n, "still loading") {
		t.Errorf("the key bar says %q", n)
	}
}

// textCopyScreen is a screen with a chart's text drawn bright (the Sun, the
// Moon, Mars), its clipboard read into got.
func textCopyScreen(got *[]string) Model {
	m := answer(wantText(textScreen(), 1), 1, false, chartOf(sun, moon, mars))
	m.opt.Clipboard = func(text string) error { *got = append(*got, text); return nil }
	return m
}

// Copy in Bodies takes every row it draws, each body once, plain; in Aspects
// the active tab's aspects; the Log counts them (old TestCopyAllBodies,
// TestCopyAllAspects).
func TestCopyInBodiesAndAspectsTakesWhatThePanelShows(t *testing.T) {
	var got []string
	m := textCopyScreen(&got).focusTo(PanelBodies)
	m = pressAll(t, m, ",", "y")
	if len(got) != 1 {
		t.Fatalf(",y in Bodies sent %d copies", len(got))
	}
	rows := strings.Split(got[0], "\n")
	for i, name := range []string{"Sun", "Moon", "Mars"} {
		if i >= len(rows) || !strings.Contains(rows[i], name) || strings.Contains(rows[i], "\x1b") || rows[i] != strings.TrimRight(rows[i], " ") {
			t.Fatalf(",y in Bodies copied %q, want the Sun, the Moon and Mars, plain", rows)
		}
	}
	if last := m.Reports()[len(m.Reports())-1]; last != fmt.Sprintf("%d rows copied", len(rows)) {
		t.Errorf("the Log says %q for %d rows", last, len(rows))
	}
	// The copy line is the panel's own: its group is the panel's name, not
	// the chosen objects' Bodies.
	if lines := m.LogLines(); len(lines) == 0 || lines[len(lines)-1].Group != door.GroupPositions {
		t.Errorf("the copy line's Log group is not Positions: %+v", lines[len(lines)-1:])
	}
	m = pressAll(t, m.focusTo(PanelAspects), ",", "y")
	if len(got) != 2 || strings.Contains(got[1], "\n") || got[1] == "" {
		t.Fatalf(",y in Aspects copied %q, want the one aspect", got[1:])
	}
	if last := m.Reports()[len(m.Reports())-1]; last != "1 aspect copied" {
		t.Errorf("the Log says %q", last)
	}
}

// While Bodies and Aspects show the dimmed rows of another chart, the new ones
// owed, Copy copies nothing: the key bar says the chart is still loading.
func TestCopyCopiesNoDimmedRows(t *testing.T) {
	var got []string
	m := answer(wantText(wantText(textScreen(), 1), 2), 1, true, chartOf(sun, moon))
	m.opt.Clipboard = func(text string) error { got = append(got, text); return nil }
	for _, p := range []PanelID{PanelBodies, PanelAspects} {
		m = m.focusTo(p)
		m = deliver(t, m, keyMsg(","))
		m = deliver(t, m, keyMsg("y"))
		if len(got) != 0 {
			t.Fatalf("panel %v copied dimmed rows %q", p, got)
		}
		if n := m.st.Notice().Text; !strings.Contains(n, "still loading") {
			t.Errorf("panel %v: the key bar says %q", p, n)
		}
	}
}

// Copy over a chart that could not be cast copies nothing, and does not say
// the chart is loading: the panels say it could not be cast.
func TestCopyOverAChartThatCannotBeCast(t *testing.T) {
	m := answer(wantText(textScreen(), 1), 1, false, chartOf(sun, moon))
	m = wantText(m, 2)
	next, _ := m.Update(textMsg{answer: state.Answer{Surface: surfaceText, W: 2, Chart: floatingChart}, err: context.DeadlineExceeded})
	m = next.(Model)
	for _, p := range []PanelID{PanelBodies, PanelAspects} {
		m.st, _ = state.Step(m.st, state.FocusTo{Panel: toStatePanel[p]})
		if why := m.copyBlocked(); why != whyNothingToCopy {
			t.Errorf("copy in %v over a failed chart: %q, want %q", p, why, whyNothingToCopy)
		}
	}
}
