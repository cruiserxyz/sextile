package screen

import (
	"strings"
	"testing"

	"github.com/cruiserxyz/sextile/internal/store"
)

// A save is a Note in the Log and never an Ask line (L6): the save says its
// line, and no Ask line holds its =o; an Ask line that did would break L6.
func TestASaveIsANoteAndNeverAnAskLine(t *testing.T) {
	w := newSaveWorld(t, store.PositionAdd, true, nil)
	w.enterName("Test Person")
	w.settle()
	if said(w.m, `"Test Person" saved as `) != 1 {
		t.Fatalf("said %q, want the save's Note", w.m.Reports())
	}
	if broken := w.m.askNamesAWrite(); broken != "" {
		t.Errorf("after the save: %s", broken)
	}
	for _, sw := range writeSwitches() {
		m := w.m.logAsk(LogLine{Text: "astrolog -i chart.as " + sw + " out", Answer: "x"})
		if broken := m.askNamesAWrite(); !strings.Contains(broken, sw) {
			t.Errorf("an Ask line holding %s: L6 said %q", sw, broken)
		}
		if m := w.m.logAsk(LogLine{Text: "Anna with Now, comparison " + sw, Words: true}); m.askNamesAWrite() != "" {
			t.Errorf("a line of words was read as a call")
		}
	}
}
