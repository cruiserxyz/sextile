package screen

import (
	"errors"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/screen/state"
)

// failedList is d's screen with the marked planets' list asked again and
// refused by Astrolog.
func failedList(d *driver) Model {
	m := d.m
	const w = 1 << 40
	m.st, _ = state.Step(m.st, state.Want{Surface: surfaceAspects, W: w, Identity: true})
	next, _ := m.Update(shownAspectsMsg{answer: state.Answer{Surface: surfaceAspects, W: w}, err: errors.New("killed")})
	return next.(Model)
}

// A marked planets' list that could not be read is said in Aspects, in its
// Details and in the Log: the waiting mark would stand for an answer that
// never comes.
func TestAMarkedListThatFailedIsSaid(t *testing.T) {
	d := clockScreen(t, restoreNow, offline(Options{}))
	d.key("3")
	d.key(" ")
	m := failedList(d)
	for _, b := range m.BrokenRules(d.m, nil) {
		t.Errorf("%s: %s", b.Rule, b.Said)
	}
	said := strings.Join(strings.Fields(ansi.Strip(m.View())), " ")
	if !strings.Contains(said, "Couldn't read the marked") {
		t.Errorf("Aspects does not say the list failed:\n%s", ansi.Strip(m.View()))
	}
	logged := false
	for _, l := range m.log.lines {
		logged = logged || (l.Lane == LaneError && strings.HasPrefix(l.Text, "the marked planets' aspects were not read, "))
	}
	if !logged {
		t.Error("the Log does not say the list failed")
	}
	m = m.focusTo(PanelAspects)
	if _, _, blank, notice := m.detailsTextBody(); blank || notice != failedAspectsLine {
		t.Errorf("Details over Aspects: blank %v, notice %q", blank, notice)
	}
}

// A pair's tab does not read the marked planets' list: it keeps its rows
// when that list could not be read, and a body's Details still reads its
// report.
func TestAFailedMarkedListLeavesThePairAndTheReport(t *testing.T) {
	d, _ := removeScreen(t, annaSelected, bobSelected)
	d.key("up") // Bob
	d.key("3")
	d.key(" ")
	m := failedList(d)
	if !m.shownAspectsFailed() {
		t.Fatal("fixture: the chart's own tab does not say its list failed")
	}
	if _, ok := m.reportWanted(); !ok && m.detailsAsked() {
		t.Error("the report of a body waits for a list that failed")
	}
	p := &driver{t: t, m: m.focusTo(PanelAspects)}
	p.key("]")
	m = p.m
	if !isAspectsPairTab(m.aspectsStrip().activeID()) {
		t.Fatal("fixture: no pair tab")
	}
	if m.shownAspectsFailed() || m.aspectsFrame() == nil || len(m.aspectsFrame().cross.Aspects) == 0 || !m.aspectsBright() {
		t.Error("the pair's tab lost its rows to the list that failed")
	}
	for _, b := range m.BrokenRules(m, nil) {
		t.Errorf("%s: %s", b.Rule, b.Said)
	}
}

// While only the marked planets' list is on its way Aspects' rows are old, and
// its title says so as the other panels' titles do; I11 names a title that
// does not, and one marked with nothing owed.
func TestATitleIsMarkedWhileItsRowsAreOld(t *testing.T) {
	d := clockScreen(t, restoreNow, offline(Options{}))
	d.key("3")
	d.key(" ")
	settled := d.m
	m := d.m
	m.st, _ = state.Step(m.st, state.Want{Surface: surfaceAspects, W: 1 << 40, Identity: false})
	if !m.rowsOld(PanelAspects) || m.rowsOld(PanelBodies) {
		t.Fatalf("old rows: Aspects %v, Bodies %v; want the list's alone", m.rowsOld(PanelAspects), m.rowsOld(PanelBodies))
	}
	for _, tc := range []struct {
		name     string
		m        Model
		old, new string
		want     string
	}{
		{"owed", m, "", "", ""},
		{"settled", settled, "", "", ""},
		{"owed, not marked", m, "Aspects …", "Aspects──", "is marked as waiting: false"},
		{"settled, marked", settled, "Aspects──", "Aspects …", "is marked as waiting: true"},
	} {
		frame, log, err := drawnSafely(tc.m)
		if err != nil {
			t.Fatal(err)
		}
		frame = ansi.Strip(frame)
		if tc.old != "" {
			if !strings.Contains(frame, tc.old) {
				t.Fatalf("%s: no %q in the frame:\n%s", tc.name, tc.old, frame)
			}
			frame = strings.Replace(frame, tc.old, tc.new, 1)
		}
		said := strings.Join(tc.m.marksBroken(frame, log), "\n")
		if (tc.want == "") != (said == "") || !strings.Contains(said, tc.want) {
			t.Errorf("%s: %q, want %q", tc.name, said, tc.want)
		}
	}
}
