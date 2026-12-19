package screen

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// Esc in the list fences the pick: an answer that was in before Esc, and is
// delivered after it, opens nothing. The copy, a writer, stands; the read
// lands nowhere. The test takes each answer before Esc and hands it in
// after, the order the program's loop can see when a run ends just before a
// key.
func TestEscDuringAPickOpensNothingThoughItsAnswerWasIn(t *testing.T) {
	for _, during := range []string{"the copy", "the read"} {
		t.Run(during, func(t *testing.T) {
			d, _ := chartsScreen(t, true, map[string]string{"anna.as": annaPool})
			d.openList()
			d.cursorTo("anna.as")
			d.key(enterKey)
			if during == "the read" {
				d.step() // the copy lands, and the read starts
			}
			// the answer the next reader returns, taken before Esc
			if len(d.cmds) == 0 {
				t.Fatal("no reader is out")
			}
			cmd := d.cmds[0]
			d.cmds = d.cmds[1:]
			in := []tea.Msg{cmd()}
			if b, ok := in[0].(tea.BatchMsg); ok {
				in = nil
				for _, c := range b {
					in = append(in, c())
				}
			}
			d.key(escKey)
			for _, msg := range in {
				d.deliver(msg)
			}
			d.settle()
			for len(d.cmds) > 0 && d.m.eng.Pending() == 0 && d.m.readers > 0 {
				d.step()
			}
			if charts(d.m) != 0 || len(d.m.popups) != 0 {
				t.Errorf("Esc during %s, its answer in before Esc: %d charts, popups %v", during, charts(d.m), kinds(d.m))
			}
			if copies(d.m) != 1 {
				t.Errorf("the copy did not stand: %d copies", copies(d.m))
			}
		})
	}
}
