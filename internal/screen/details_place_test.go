package screen

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/state"
)

// Where Details stands (root it deep, Thread 6): the tab each focused panel
// shows and the one put back after Enter and Esc, then the report's first
// line and the loading label while a report waits and through a resize. The
// frame right after each message.

// detailsBodyLine is the first line Details draws inside its frame, "blank"
// when it draws none.
func detailsBodyLine(m Model) string {
	r, ok := m.layout().rects[PanelDetails]
	if !ok || r.h == 0 {
		return "no Details"
	}
	lines := strings.Split(m.View(), "\n")
	for y := r.y + 1; y < r.y+r.h-1 && y < len(lines); y++ {
		if s := strings.TrimSpace(ansi.Strip(ansi.Cut(lines[y], r.x+1, r.x+r.w-1))); s != "" {
			return s
		}
	}
	return "blank"
}

// 4. The tab per focused panel and the tab put back. The Chart offers the
// Timeline and the Influence report (the Timeline first, so the Chart's empty
// choice draws as the Timeline); Bodies, Aspects and Status keep their own.
// Enter from the Chart keeps the tab it found, Esc and Left put it back, a
// tab chosen while attached included;
// another panel's choice never moves the Chart's.
func TestDetailsTabPerPanelAndTheTabPutBack(t *testing.T) {
	m := pressAll(t, settle(t, detailsScreen(t, &asked{})))
	type beat struct {
		key, focus string
		attached   bool
		tab        TabID
		body       string
	}
	for i, b := range []beat{
		{"", "chart", false, TabDetailsTimeline, "blank"}, // the empty choice
		{"enter", "chart", true, TabDetailsTimeline, "blank"},
		{"esc", "chart", false, TabDetailsTimeline, "blank"}, // the empty choice put back
		{"0", "chart", false, TabDetailsReport, "Chart for the chart"},
		{"enter", "chart", true, TabDetailsReport, "Chart for the chart"},
		{"esc", "chart", false, TabDetailsReport, "Chart for the chart"},
		{"0", "chart", false, TabDetailsTimeline, "blank"},
		{"3", "bodies", false, TabDetailsReport, "Chart for Sun"},
		{"0", "bodies", false, TabDetailsReport, "Chart for Sun"},
		{"2", "chart", false, TabDetailsTimeline, "blank"},
		{"enter", "chart", true, TabDetailsTimeline, "blank"},
		{"3", "bodies", true, TabDetailsReport, "Chart for Sun"},
		{"esc", "bodies", false, TabDetailsReport, "Chart for Sun"},
		{"2", "chart", false, TabDetailsTimeline, "blank"},
		{"4", "aspects", false, TabDetailsReport, "blank"},
		{"0", "aspects", false, TabDetailsReport, "blank"},
		{"1", "status", false, TabDetailsReport, "|  _) |"},
		{"0", "status", false, TabStatusSession, "Sessions in ~/.local/share/sextile/sessions"},
		{"2", "chart", false, TabDetailsTimeline, "blank"},
		{"0", "chart", false, TabDetailsReport, "Chart for the chart"},
		{"0", "chart", false, TabDetailsTimeline, "blank"},
		{"enter", "chart", true, TabDetailsTimeline, "blank"},
		{"left", "chart", false, TabDetailsTimeline, "blank"},
		{"1", "status", false, TabStatusSession, "Sessions in ~/.local/share/sextile/sessions"},
		{"2", "chart", false, TabDetailsTimeline, "blank"},
		{"0", "chart", false, TabDetailsReport, "Chart for the chart"},
		{"enter", "chart", true, TabDetailsReport, "Chart for the chart"},
		{"0", "chart", true, TabDetailsTimeline, "blank"},
		{"esc", "chart", false, TabDetailsReport, "Chart for the chart"}, // the tab Enter found, put back
	} {
		if b.key != "" {
			m = pressAll(t, m, b.key)
		}
		got := beat{b.key, string(m.focused()), m.st.Focus().Details.Attached, m.detailsActive(), detailsBodyLine(m)}
		if got != b {
			t.Errorf("beat %d (%q): %+v, want %+v", i+1, b.key, got, b)
		}
	}
}

// 5. The report's first line and the loading label while a report waits, and
// through a resize. The Sun's report scrolled to its fifth line; down asks
// the Moon's, held: Details draws no line, from the top; after a second and a
// half the label reads "loading."; ctrl+pgdown and a resize there and back
// change nothing; the Moon's report lands at its top. Scrolled to its end at
// 24 rows, a resize to 40 clamps the first line to the new end, and back at
// 24 it stays.
func TestDetailsFirstLineAndLoadingLabelWhileAReportWaits(t *testing.T) {
	a := &asked{long: 60}
	gate := make(chan struct{})
	var holding atomic.Bool
	o := offline(Options{})
	o.Reports = fromText(func(ctx context.Context, when time.Time, place location.PlaceInfo, lens question.Lens, req question.RawReportRequest) (string, string, error) {
		if holding.Load() {
			select {
			case <-gate:
			case <-ctx.Done():
				return "", "", ctx.Err()
			}
		}
		return a.read(ctx, when, place, lens, req)
	})
	t0 := time.Date(2026, 11, 20, 3, 0, 0, 0, time.UTC)
	now := t0
	o.Now = func() time.Time { return now }
	m := New(o)
	m.width, m.height = 132, 40
	m.sit = textScreen().sit
	m = settle(t, answer(wantText(m, 1), 1, false, chartOf(sun, moon, mars)))
	m = pressAll(t, m, "4", "3")
	label := func() string {
		r := m.layout().rects[PanelDetails]
		edge := string([]rune(strings.Split(ansi.Strip(m.View()), "\n")[r.y+r.h-1])[r.x:])
		if i := strings.Index(edge, "loading"); i >= 0 {
			return strings.TrimRight(edge[i:], "─╯")
		}
		return "no label"
	}
	look := func() string {
		return firstReportLine(m) + ", " + [...]string{"blank", "bright", "dimmed", "error"}[state.LookOf(m.st, surfaceReport)] + ", " + label()
	}
	ctrlPgDown := tea.KeyMsg{Type: tea.KeyCtrlPgDown}
	for i, b := range []struct {
		do   func()
		look string
	}{
		{func() {
			for range 3 {
				m = deliver(t, m, ctrlPgDown)
			}
		}, "line 5 of Sun, bright, no label"},
		{func() { holding.Store(true); m = deliver(t, m, keyMsg("down")) }, ", dimmed, no label"},
		{func() { now = t0.Add(1500 * time.Millisecond) }, ", dimmed, loading."},
		{func() { m = deliver(t, m, ctrlPgDown) }, ", dimmed, loading."},
		{func() { m = deliver(t, m, tea.WindowSizeMsg{Width: 132, Height: 24}) }, ", dimmed, loading."},
		{func() { m = deliver(t, m, tea.WindowSizeMsg{Width: 132, Height: 40}) }, ", dimmed, loading."},
		{func() { holding.Store(false); close(gate); m = settle(t, m) }, "Chart for Moon, bright, no label"},
		{func() { m = deliver(t, m, tea.WindowSizeMsg{Width: 132, Height: 24}) }, "Chart for Moon, bright, no label"},
		{func() {
			for range 40 {
				m = deliver(t, m, ctrlPgDown)
			}
		}, "line 46 of Moon, bright, no label"},
		{func() { m = deliver(t, m, tea.WindowSizeMsg{Width: 132, Height: 40}) }, "line 30 of Moon, bright, no label"},
		{func() { m = deliver(t, m, tea.WindowSizeMsg{Width: 132, Height: 24}) }, "line 30 of Moon, bright, no label"},
	} {
		b.do()
		if got := look(); got != b.look {
			t.Errorf("beat %d: %s, want %s", i+1, got, b.look)
		}
	}
}
