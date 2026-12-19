package screen

import (
	"strings"
	"testing"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/ui/term"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// What Bodies draws right after each want and each answer of the text
// surface, while a leading frame stands and when a later answer replaces it:
// the frame drawn, dimmed or bright, the surface's content, the sitting's
// first chart and the start. The sequences are those the text row delivers:
// a leading answer is a finished run of an older want, never a failure and
// never one from below the row's floor.

// leadingLook is the frame of m in one line: each of the probe objects Bodies
// draws, dimmed or bright; the text surface's content; whether the sitting
// has its first chart; the start.
func leadingLook(m Model) string {
	var drawn []string
	for _, o := range []aspect.Object{moon, venus, mars} {
		switch line := bodiesLine(m, o.Name); {
		case line == "":
		case strings.Contains(line, term.SGRFaint):
			drawn = append(drawn, o.Name+" dimmed")
		default:
			drawn = append(drawn, o.Name+" bright")
		}
	}
	if len(drawn) == 0 {
		drawn = []string{"none"}
	}
	c := m.st.Surfaces()[surfaceText].Content
	content := [...]string{"Empty", "Waiting", "Landed", "Failed"}[c.Kind]
	if c.Leading {
		content += " leading"
	}
	first := "no first chart"
	if firstIn(m) {
		first = "first chart"
	}
	return "drawn " + strings.Join(drawn, ", ") + "; " + content + "; " + first + "; " + [...]string{"Joining", "Ready", "Refused"}[m.st.Start()]
}

// beat is one message to the screen: a new want of the text surface, or an
// answer for want w (leading or current) listing r; and the frame right after.
type beat struct {
	want    uint64
	answer  uint64
	leading bool
	r       question.Result
	look    string
}

func TestALeadingFrameAndWhatReplacesIt(t *testing.T) {
	moonChart, venusChart, marsChart := chartOf(sun, moon), chartOf(sun, venus), chartOf(sun, mars)
	for _, c := range []struct {
		name  string
		beats []beat
	}{
		{
			name: "a later leading frame, then the answer",
			beats: []beat{
				{want: 1, look: "drawn none; Waiting; no first chart; Joining"},
				{want: 2, look: "drawn none; Waiting; no first chart; Joining"},
				{answer: 1, leading: true, r: moonChart, look: "drawn Moon dimmed; Waiting leading; no first chart; Joining"},
				{want: 3, look: "drawn Moon dimmed; Waiting; no first chart; Joining"},
				{answer: 2, leading: true, r: venusChart, look: "drawn Venus dimmed; Waiting leading; no first chart; Joining"},
				{answer: 3, r: marsChart, look: "drawn Mars bright; Landed; first chart; Ready"},
			},
		},
		{
			name: "an older leading frame after a newer one",
			beats: []beat{
				{want: 1, look: "drawn none; Waiting; no first chart; Joining"},
				{want: 2, look: "drawn none; Waiting; no first chart; Joining"},
				{want: 3, look: "drawn none; Waiting; no first chart; Joining"},
				{answer: 2, leading: true, r: venusChart, look: "drawn Venus dimmed; Waiting leading; no first chart; Joining"},
				{answer: 1, leading: true, r: moonChart, look: "drawn Moon dimmed; Waiting leading; no first chart; Joining"},
				{answer: 3, r: marsChart, look: "drawn Mars bright; Landed; first chart; Ready"},
			},
		},
		{
			name: "a leading frame after the answer",
			beats: []beat{
				{want: 1, look: "drawn none; Waiting; no first chart; Joining"},
				{want: 2, look: "drawn none; Waiting; no first chart; Joining"},
				{answer: 2, r: marsChart, look: "drawn Mars bright; Landed; first chart; Ready"},
				{answer: 1, leading: true, r: moonChart, look: "drawn Mars bright; Landed; first chart; Ready"},
			},
		},
		{
			name: "a leading frame after a landed chart, then the new answer",
			beats: []beat{
				{want: 1, look: "drawn none; Waiting; no first chart; Joining"},
				{answer: 1, r: marsChart, look: "drawn Mars bright; Landed; first chart; Ready"},
				{want: 2, look: "drawn Mars dimmed; Waiting; first chart; Ready"},
				{want: 3, look: "drawn Mars dimmed; Waiting; first chart; Ready"},
				{answer: 2, leading: true, r: venusChart, look: "drawn Venus dimmed; Waiting leading; first chart; Ready"},
				{answer: 3, r: moonChart, look: "drawn Moon bright; Landed; first chart; Ready"},
			},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := textScreen()
			for i, b := range c.beats {
				if b.want != 0 {
					m = wantText(m, b.want)
				} else {
					a := state.Answer{Surface: surfaceText, W: b.answer, OK: true, Leading: b.leading, Items: bodyItems(b.r), NowRow: -1, Chart: floatingChart}
					m = deliver(t, m, textMsg{answer: a, res: chartFrame{Result: b.r}})
				}
				if got := leadingLook(m); got != b.look {
					t.Errorf("beat %d (want %d, answer %d, leading %v): %s, want %s", i+1, b.want, b.answer, b.leading, got, b.look)
				}
			}
		})
	}
}
