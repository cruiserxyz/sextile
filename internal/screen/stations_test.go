package screen

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// A station probe's and a void search's answer each come through an engine
// reader, which is given back when it lands: with nothing more owed no reader
// is counted out, so the next ask is listened for.
func TestALaneAnswerGivesItsReaderBack(t *testing.T) {
	for _, msg := range []tea.Msg{stationsMsg{}, voidMsg{}} {
		d := clockScreen(t, restoreNow, offline(Options{}))
		d.m.readers = 1
		next, _ := d.m.Update(msg)
		if got := next.(Model).readers; got != 0 {
			t.Errorf("after a %T landed with nothing owed, %d readers are counted out, want 0", msg, got)
		}
	}
}
