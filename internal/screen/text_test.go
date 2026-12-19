package screen

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/term"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

var (
	sun     = aspect.Object{Number: 1, Name: "Sun"}
	moon    = aspect.Object{Number: 2, Name: "Moon"}
	mercury = aspect.Object{Number: 3, Name: "Mercury"}
	venus   = aspect.Object{Number: 4, Name: "Venus"}
	mars    = aspect.Object{Number: 5, Name: "Mars"}
)

// chartOf is an answer listing objects, each at its own longitude, with one
// aspect, so a test can tell whether the aspects came with the positions.
func chartOf(objects ...aspect.Object) question.Result {
	r := question.Result{Aspects: []aspect.Aspect{{}}}
	for i, o := range objects {
		r.Positions = append(r.Positions, aspect.Position{Object: o, Longitude: float64(10 + 30*i)})
	}
	return r
}

// textScreen is a screen joining, its charts set up as the start sets them
// before it asks the first chart, colour on, 132 by 40.
func textScreen() Model {
	m := New(offline(Options{Config: Config{Color: ColorAlways}}))
	m.width, m.height = 132, 40
	berlin := location.PlaceInfo{Name: "Berlin", Country: "DE", Lat: 52.52, Lon: 13.4, TZ: "Europe/Berlin"}
	slots, err := store.NewSlots(time.Date(2026, 11, 20, 2, 45, 0, 0, time.UTC), berlin)
	if err != nil {
		panic(err)
	}
	m.sit = sitting.Apply(m.sit, sitting.ChartsSetUp{Slots: slots})
	return m
}

func wantText(m Model, w uint64) Model {
	m.st, _ = state.Step(m.st, state.Want{Surface: surfaceText, W: w})
	return m
}

func answer(m Model, w uint64, leading bool, r question.Result) Model {
	a := state.Answer{Surface: surfaceText, W: w, OK: true, Leading: leading, Items: bodyItems(r), NowRow: -1, Chart: floatingChart}
	next, _ := m.Update(textMsg{answer: a, res: chartFrame{Result: r}})
	return next.(Model)
}

// bodiesLine is the first line of the Bodies panel naming the object, as
// drawn (with its colours); "" when no line names it.
func bodiesLine(m Model, name string) string {
	lines := strings.Split(m.View(), "\n")
	for _, line := range lines[:len(lines)-KeyBarHeight] { // the key bar names "Moon phase"
		if strings.Contains(ansi.Strip(line), name) {
			return line
		}
	}
	return ""
}

// The text surface waits with the faint mark, then lands whole: its frame
// drawn bright, the sitting's chart set, the start ended.
func TestTextWaitsThenLandsWhole(t *testing.T) {
	m := wantText(textScreen(), 1)
	if bodiesLine(m, "Sun") != "" || !strings.Contains(ansi.Strip(m.View()), "…") {
		t.Fatal("a waiting text surface drew rows, or no faint mark")
	}
	if m.st.Start() != state.Joining {
		t.Fatal("the start ended before the chart was in")
	}
	m = answer(m, 1, false, chartOf(sun, moon))
	line := bodiesLine(m, "Sun")
	if line == "" || strings.Contains(line, term.SGRFaint) {
		t.Fatalf("the landed frame is not drawn bright: %q", line)
	}
	if m.st.Start() != state.Ready || m.textFrame == nil || len(m.textFrame.Aspects) != 1 || len(m.textFrame.Positions) != 2 {
		t.Fatal("the landed answer is not the chart drawn, with its aspects")
	}
	if m.st.Start() != state.Ready {
		t.Fatal("the start did not end with the first chart")
	}
}

// An older want's answer to another question lands as the leading frame:
// drawn, dimmed, and not the sitting's chart; the current answer brightens.
func TestTextLeadingFrameIsDimmed(t *testing.T) {
	m := wantText(wantText(textScreen(), 1), 2)
	m = answer(m, 1, true, chartOf(sun, moon))
	if line := bodiesLine(m, "Moon"); line == "" || !strings.Contains(line, term.SGRFaint) {
		t.Fatalf("the leading frame is not drawn dimmed: %q", line)
	}
	if firstIn(m) {
		t.Fatal("a leading frame became the sitting's chart")
	}
	m = answer(m, 2, false, chartOf(sun, mars))
	if line := bodiesLine(m, "Mars"); line == "" || strings.Contains(line, term.SGRFaint) {
		t.Fatalf("the current answer is not drawn bright: %q", line)
	}
}

// An older want's answer to its own question never lands.
func TestTextOlderAnswerNeverLands(t *testing.T) {
	m := wantText(wantText(textScreen(), 1), 2)
	m = answer(m, 1, false, chartOf(sun, moon))
	if bodiesLine(m, "Moon") != "" || firstIn(m) || m.st.Start() != state.Joining {
		t.Fatal("an older want's answer landed, or ended the start")
	}
	m = answer(m, 2, false, chartOf(sun, mars))
	m = answer(m, 1, false, chartOf(sun, moon))
	if bodiesLine(m, "Moon") != "" || bodiesLine(m, "Mars") == "" {
		t.Fatal("an older want's answer replaced the landed chart")
	}
}

// A failure is said, and draws no rows.
func TestTextFailureIsReported(t *testing.T) {
	failed := func(m Model, w uint64, chart string) Model {
		next, _ := m.Update(textMsg{answer: state.Answer{Surface: surfaceText, W: w, Chart: chart}, err: context.DeadlineExceeded})
		return next.(Model)
	}
	cannot := func(m Model) int { return strings.Count(ansi.Strip(m.View()), "Couldn't cast Now.") }
	m := failed(wantText(textScreen(), 1), 1, floatingChart)
	if !strings.Contains(strings.Join(m.Reports(), "\n"), "Now was not cast, Astrolog took too long") {
		t.Fatalf("reports %q: the failure is not said", m.Reports())
	}
	if firstIn(m) || m.st.Start() != state.Joining || bodiesLine(m, "Sun") != "" {
		t.Fatal("a failed chart was drawn or ended the start")
	}
	// Bodies and Aspects each say it (old subject.go failedCastLine)
	if n := cannot(m); n != 2 {
		t.Errorf("a chart that cannot be cast is named in %d panels, want Bodies and Aspects", n)
	}
	// A failure of the chart drawn: its older rows stay, faint, and no
	// panel says it could not be cast over them.
	m = failed(wantText(answer(wantText(textScreen(), 1), 1, false, chartOf(sun, moon)), 2), 2, floatingChart)
	if line := bodiesLine(m, "Moon"); line == "" || !strings.Contains(line, term.SGRFaint) || cannot(m) != 0 {
		t.Fatalf("a failure of the chart drawn: Moon %q, %d panels say it failed", line, cannot(m))
	}
	// A failure of another chart: no rows of the chart drawn under its name.
	m = failed(wantText(answer(wantText(textScreen(), 1), 1, false, chartOf(sun, moon)), 2), 2, "another")
	if line := bodiesLine(m, "Moon"); line != "" || cannot(m) != 2 {
		t.Fatalf("a failure of another chart: Moon %q, %d panels say it failed", line, cannot(m))
	}
}

// Decision 0039: Bodies' cursor stays on the same body, else on the same row
// kept within the list.
func TestBodiesCursorKeepsTheSameBody(t *testing.T) {
	m := answer(wantText(textScreen(), 1), 1, false, chartOf(sun, moon, mars))
	m.st, _ = state.Step(m.st, state.MoveCursor{Surface: surfaceText, Row: 1, Item: bodyItems(chartOf(sun, moon))[1]})
	m = answer(wantText(m, 2), 2, false, chartOf(sun, mercury, moon))
	if c := m.st.Surfaces()[surfaceText].Cursor; c.Row != 2 {
		t.Fatalf("the cursor is on row %d, want 2 (the Moon)", c.Row)
	}
	if !strings.Contains(ansi.Strip(m.View()), "3 of 3") {
		t.Fatal("the counter does not show the cursor on the Moon")
	}
	m = answer(wantText(m, 3), 3, false, chartOf(sun, venus))
	if c := m.st.Surfaces()[surfaceText].Cursor; c.Row != 1 {
		t.Fatalf("the Moon gone, the cursor is on row %d, want 1 (the same row, kept within)", c.Row)
	}
}

// The chart text is asked through the engine's text row, and its answer
// comes back as the message the screen lands.
func TestTheChartTextIsAskedThroughTheEngine(t *testing.T) {
	m := textScreen()
	asked := chartOf(sun, moon)
	w := m.text.Want(textQuestion{at: 1}, func(context.Context) (chartFrame, error) { return chartFrame{Result: asked}, nil })
	m = wantText(m, w)
	msg := nextAnswer(m.eng)()
	next, _ := m.Update(msg.(tea.Msg))
	m = next.(Model)
	if !firstIn(m) || bodiesLine(m, "Moon") == "" {
		t.Fatal("the engine's answer did not land")
	}
	m.eng.Close()
	if msg := nextAnswer(m.eng)(); msg != (engineEndMsg{}) {
		t.Fatalf("after the end of the sitting the engine gave %T", msg)
	}
}

// firstIn says the first chart is in: the start is ready with charts set up.
func firstIn(m Model) bool { return m.st.Start() == state.Ready && m.sit.HasCharts() }

// Decisions 0025 and 0026: while Bodies and Aspects show the chart's rows of
// another version, dimmed, their new rows owed, each active title ends " …",
// as Details' does; once the new rows land, the mark goes.
func TestAWaitingBodiesAndAspectsTitleEndsInTheMark(t *testing.T) {
	titles := func(m Model) (bodies, aspects string) {
		for _, line := range strings.Split(ansi.Strip(m.View()), "\n") {
			for _, p := range []struct {
				prefix string
				to     *string
			}{{"[3] ", &bodies}, {"[4] ", &aspects}} {
				if i := strings.Index(line, p.prefix); i >= 0 && *p.to == "" {
					rest := line[i:]
					if j := strings.Index(rest, "─"); j >= 0 {
						rest = rest[:j]
					}
					*p.to = strings.TrimSpace(rest)
				}
			}
		}
		return bodies, aspects
	}
	m := answer(wantText(textScreen(), 1), 1, false, chartOf(sun, moon))
	if b, a := titles(m); strings.HasSuffix(b, "…") || strings.HasSuffix(a, "…") || b == "" || a == "" {
		t.Fatalf("landed: Bodies %q, Aspects %q", b, a)
	}
	m = wantText(m, 2)
	if b, a := titles(m); !strings.HasSuffix(b, " …") || !strings.HasSuffix(a, " …") {
		t.Fatalf("owed: Bodies %q, Aspects %q, not marked", b, a)
	}
	m = answer(m, 2, false, chartOf(sun, moon))
	if b, a := titles(m); strings.HasSuffix(b, "…") || strings.HasSuffix(a, "…") {
		t.Fatalf("landed again: Bodies %q, Aspects %q, still marked", b, a)
	}
}
