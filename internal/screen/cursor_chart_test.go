package screen

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/store"
)

// Bodies shows the chart under the Chart panel's cursor, one chart alone,
// ported from the old screen's recompute_test.go and slot_list_test.go: the
// screen is started on a real session, driven by its keys, and every chart is
// cast by the real Astrolog.

// textWant is the text surface's newest want.
func textWant(d *driver) uint64 { return d.m.st.Surfaces()[surfaceText].Content.Want }

// frameCommand is the Astrolog command of the frame Bodies draws.
func frameCommand(t *testing.T, d *driver) string {
	t.Helper()
	if d.m.textFrame == nil || len(d.m.textFrame.Commands) == 0 {
		t.Fatal("Bodies draws no frame with a command")
	}
	return d.m.textFrame.Commands[0]
}

// annaCommand says whether command casts Anna as the old single-chart compute
// does: her file's record, its moment then its title and place, then the
// lens's bodies.
func annaCommand(command string) bool {
	qb := strings.Index(command, "-qb Sep 23 1995 6:00pm DT 1E 11:34E 48:08N")
	zi := strings.Index(command, "-zi Anna 'Munich, Germany'")
	lens := strings.Index(command, " -R 11 -R 17 -R 18 -R 25 -R 28")
	return qb >= 0 && zi > qb && lens > zi
}

// natalCommand is the command the single-chart compute gives the chart under
// the cursor, under the sitting's lens.
func natalCommand(t *testing.T, d *driver) string {
	t.Helper()
	s := d.m.cursorSlot()
	c := store.AnchorChart{When: s.Time, Place: s.Location, Label: s.Chart.Label, Record: s.Chart.Record}
	r, err := question.FirstCallNatalPositions(context.Background(), nil, c, d.m.sit.Lens())
	if err != nil {
		t.Fatal(err)
	}
	return r.Commands[0]
}

// bright says Bodies draws its frame as current.
func bright(d *driver) bool { return state.LookOf(d.m.st, surfaceText) == state.LookBright }

// Opening a chart casts it: Bodies draws its positions, asked as the old
// single-chart compute asks them.
func TestOpeningAChartCastsIt(t *testing.T) {
	d, _ := removeScreen(t)
	now := frameCommand(t, d)
	if annaCommand(now) || d.m.st.Start() != state.Ready {
		t.Fatalf("the start did not cast Now: %q", now)
	}
	pool(t, "anna.as", annaPool)
	d.pickFromList("anna.as")
	if chartAt(d, "Anna") != d.m.sit.Cursor() {
		t.Fatalf("the cursor is not on Anna: %d", d.m.sit.Cursor())
	}
	if got := frameCommand(t, d); !annaCommand(got) || got != natalCommand(t, d) || !bright(d) {
		t.Fatalf("Bodies does not draw Anna's chart as current: %q", got)
	}
	if line := bodiesLine(d.m, "Sun"); line == "" {
		t.Error("Bodies draws no rows for Anna")
	}
	shown, ok := door.Answer[question.Result](d.m.facts(), surfaceText)
	if !ok || !annaCommand(shown.Commands[0]) {
		t.Error("the answer a feature reads is not the frame Bodies draws")
	}
}

// Up and down recast whenever the chart under the cursor changes: onto Anna
// her chart, back onto Now Now's transits again.
func TestUpAndDownCastTheChartUnderTheCursor(t *testing.T) {
	d, _ := removeScreen(t, annaPlain)
	now := frameCommand(t, d)
	d.key("up")
	if got := frameCommand(t, d); !annaCommand(got) || !bright(d) {
		t.Fatalf("up onto Anna: Bodies draws %q", got)
	}
	w := textWant(d)
	d.key("down")
	if textWant(d) == w {
		t.Fatal("down onto Now asked nothing")
	}
	if got := frameCommand(t, d); got != now || !bright(d) {
		t.Errorf("back on Now: Bodies draws %q, want Now's transits %q", got, now)
	}
}

// A K/J move or a Space that leaves the chart under the cursor the same asks
// nothing.
func TestAMoveOrASpaceKeepingTheChartAsksNothing(t *testing.T) {
	d, _ := removeScreen(t, annaPlain, bobPlain)
	d.cursorOn("Anna")
	w, cmd := textWant(d), frameCommand(t, d)
	for _, k := range []string{"J", " ", "K", " "} {
		d.send(keyMsg(k))
		if d.m.eng.Pending() != 0 || textWant(d) != w {
			t.Fatalf("%q asked the chart text again (pending %d, want %d → %d)", k, d.m.eng.Pending(), w, textWant(d))
		}
		d.settle()
	}
	if chartAt(d, "Anna") != d.m.sit.Cursor() || frameCommand(t, d) != cmd || !bright(d) {
		t.Error("the cursor left Anna, or Bodies changed its chart")
	}
}

// A late answer for a chart the cursor has left is never drawn as current:
// leaving Anna for Now before her answer lands draws Now's chart, and Anna's
// answer delivered after it changes nothing.
func TestALateAnswerForAChartLeftIsNeverDrawn(t *testing.T) {
	d, _ := removeScreen(t, annaPlain)
	now := frameCommand(t, d)
	d.key("up")
	anna := *d.m.textFrame
	annaWant, annaChart := textWant(d), d.m.st.Surfaces()[surfaceText].Chart
	d.key("down")
	if got := frameCommand(t, d); got != now {
		t.Fatalf("back on Now: %q", got)
	}
	// Anna's answer, as if its run ended only now.
	a := state.Answer{Surface: surfaceText, W: annaWant, OK: true, Items: bodyItems(anna.Result), NowRow: -1, Chart: annaChart}
	d.send(textMsg{answer: a, res: anna, anchored: true})
	if got := frameCommand(t, d); got != now || !bright(d) {
		t.Errorf("Anna's late answer was drawn: %q", got)
	}

	// The same race through the engine: up and straight down, every answer
	// delivered as it comes. Leaving Anna cancels her cast: Bodies never draws
	// her chart once the cursor is on Now, not even dimmed as a leading frame.
	d.send(keyMsg("up")).send(keyMsg("down"))
	for d.m.eng.Pending() > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		msg, ok := d.m.eng.Next(ctx)
		cancel()
		if !ok {
			t.Fatal("an answer owed never came")
		}
		d.send(msg)
		if annaCommand(frameCommand(t, d)) {
			t.Fatal("Anna's chart is drawn with the cursor on Now")
		}
	}
	if got := frameCommand(t, d); got != now || !bright(d) {
		t.Errorf("after the race Bodies draws %q", got)
	}
}

// Bodies' row is remembered per chart: leaving a chart keeps its row, coming
// back puts it back (old slot_list_test.go TestBodiesCursorIsRememberedPerSlot).
// Bodies' own keys are not built: the row is placed as they would place it.
func TestBodiesRowIsRememberedPerChart(t *testing.T) {
	d, _ := removeScreen(t, annaPlain, bobPlain)
	d.cursorOn("Anna")
	place := func(row int) {
		d.m.st, _ = state.Step(d.m.st, state.MoveCursor{Surface: surfaceText, Row: row, Item: bodyItems(d.m.textFrame.Result)[row]})
	}
	row := func() int { return d.m.st.Surfaces()[surfaceText].Cursor.Row }
	place(4)
	d.key("down") // Bob
	place(7)
	d.key("up")
	if row() != 4 {
		t.Errorf("back on Anna: row %d, want 4", row())
	}
	d.key("down")
	if row() != 7 {
		t.Errorf("back on Bob: row %d, want 7", row())
	}
}

// Details' report on the Chart panel waits for the chart text: while the
// cursor's chart is cast nothing is asked, and the report that follows is the
// new chart's.
func TestTheChartReportWaitsForTheText(t *testing.T) {
	d, _ := removeScreen(t, annaPlain, bobPlain)
	d.cursorOn("Anna")
	if c := d.m.st.Surfaces()[surfaceReport].Content; c.Kind != state.Landed || d.m.reportAsked.subject.chart != slotIdentity(d.m.cursorSlot()) {
		t.Fatalf("fixture: Anna's report is not in (%v)", c.Kind)
	}
	d.m.mem = textMemory{} // Bob was cast on the way to Anna: his text must be out
	d.send(keyMsg("down")) // Bob
	if _, owed := d.m.reportWanted(); owed {
		t.Error("the report is owed while the chart text is out")
	}
	if c := d.m.st.Surfaces()[surfaceReport].Content; c.Kind == state.Waiting {
		t.Error("the report was asked before the chart text landed")
	}
	d.settle()
	if c := d.m.st.Surfaces()[surfaceReport].Content; c.Kind != state.Landed || d.m.reportAsked.subject.chart != slotIdentity(d.m.cursorSlot()) {
		t.Errorf("after the text the report is %v for %q, want Bob's landed", c.Kind, d.m.reportAsked.subject.chart)
	}
}
