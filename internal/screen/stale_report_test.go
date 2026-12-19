package screen

import (
	"errors"
	"strings"
	"testing"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/settings"
)

// panelLine is the first line of the panel whose title starts with title, as
// drawn (without colours), its borders trimmed; "" when no panel has it.
func panelLine(m Model, title string) string {
	lines := strings.Split(popupText(m), "\n")
	for i, line := range lines[:len(lines)-1] {
		at := strings.Index(line, "╭─"+title)
		if at < 0 {
			continue
		}
		col := len([]rune(line[:at]))
		body := []rune(lines[i+1])
		end := col + 1
		for end < len(body) && body[end] != '│' {
			end++
		}
		return strings.TrimSpace(string(body[col+1 : end]))
	}
	return ""
}

// A report waits for the chart text of a new clock (staleWant), and that
// chart text fails: right after the failure, and again once the settings
// popup is closed, the Log says the chart was not cast, once (the answer
// names no chart open, so the line says "Chart"); the report is
// answered failed for the want that waited, so Details shows its error and
// not the report of the old clock, and the old clock is never asked again;
// Bodies and Aspects show the waiting mark.
func TestAReportWaitingForANewClockFailsWithItsChartText(t *testing.T) {
	spy := &clockSpy{}
	m := popupScreen(t, angularityText, settings.Flags{}, spy.read)
	q, _, _ := m.textWanted()
	m.textAsk, m.textAsked = q, true // the chart text asked as a running screen has it
	m = pressAll(t, m, "0")
	held := holdClock(t, m)
	if c := held.st.Surfaces()[surfaceReport].Content; c.Kind != state.Waiting || c.Want != staleWant {
		t.Fatalf("fixture: the report does not wait for the new clock's chart text: %+v", c)
	}
	if c := held.st.Surfaces()[surfaceText].Content; c.Kind != state.Waiting {
		t.Fatalf("fixture: the chart text does not wait for the new clock: %+v", c)
	}
	w := held.st.Surfaces()[surfaceText].Content.Want
	failed := deliver(t, held, textMsg{answer: state.Answer{Surface: surfaceText, W: w}, err: errors.New("no cast")})
	closed := deliver(t, failed, keyMsg("esc"))
	for _, c := range []struct {
		when string
		m    Model
	}{{"right after the failure", failed}, {"the popup closed", closed}} {
		if got := c.m.Reports(); len(got) != 1 || got[0] != tabTitleChart+" was not cast, "+answerFallback {
			t.Errorf("%s: the Log is %q, want the one line of the failure", c.when, got)
		}
		if got := c.m.st.Surfaces()[surfaceReport].Content; got != (state.Content{Kind: state.Failed, Want: staleWant}) {
			t.Errorf("%s: the report is %+v, want failed for the want that waited", c.when, got)
		}
		if look := state.LookOf(c.m.st, surfaceReport); look != state.LookError {
			t.Errorf("%s: the report is drawn %v, want its error", c.when, look)
		}
		if look := state.LookOf(c.m.st, surfaceText); look != state.LookError {
			t.Errorf("%s: the chart text is drawn %v, want its error", c.when, look)
		}
		if got := panelLine(c.m, "[0] Now - Influence"); got != "Couldn't read the report." {
			t.Errorf("%s: Details shows %q, want the report's error", c.when, got)
		}
		if strings.Contains(popupText(c.m), "clock 24h") {
			t.Errorf("%s: the report of the old clock is drawn", c.when)
		}
		for _, p := range []string{"[3] Positions", "[4] Aspects"} {
			if got := panelLine(c.m, p); got != "Couldn't cast Now." {
				t.Errorf("%s: %s shows %q, want the failure of the chart", c.when, p, got)
			}
		}
		if _, owed := c.m.reportWanted(); owed {
			t.Errorf("%s: a report is owed", c.when)
		}
		if got := spy.seen(); len(got) != 1 || got[0] != (astrolog.Clock{}) {
			t.Errorf("%s: reports were asked with %v, want the 24-hour clock once", c.when, got)
		}
	}
}
