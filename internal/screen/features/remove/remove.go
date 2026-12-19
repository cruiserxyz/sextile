// Package remove is Delete on a chart of the Chart panel, copied from the old
// screen (play c4607bad ui/remove_chart.go). The chart leaves the panel at
// once when nothing is set up in it, and after a question when something is:
// bodies marked in it, the chart selected for a comparison, or the chart as
// the base. Its copy in the session goes to the session's trash when it is
// unchanged (store.SessionHandle.LeaveUnchanged), in the same input as the
// removal, so no reopening, quit or index write can see the chart half moved;
// any other copy stays. The screen is true either way, so the Log says
// nothing of the copy unless the move failed, and then nothing is removed.
package remove

import (
	"errors"
	"fmt"
	"strings"

	"github.com/cruiserxyz/sextile/internal/astrologstyle"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/screen/yesno"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
	"github.com/cruiserxyz/sextile/internal/ui/term"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// Kind is the question's kind on the statechart.
const Kind state.PopupKind = "remove-chart"

// Config is what the feature is given by the screen: the session, nil for a
// window that holds none; the screen's style; how a chart's name is cut for
// a line (the Log's width); and the surface whose answer is the chart Bodies
// draws, a question.Result.
type Config struct {
	Session *store.SessionHandle
	Style   term.Style
	Ident   func(string) string
	Text    state.Surface
}

// Feature is Delete on the Chart panel. The screen runs it by its id, after
// its own gate (an open chart under the cursor, the Chart panel focused).
func Feature(c Config) door.Feature {
	return door.Feature{Name: "remove", Commands: []door.Command{{ID: keys.BindingSlotDelete, Run: c.run}},
		Popups: []door.PopupDecl{{Kind: Kind, Title: Title, Leave: door.Cancel}}}
}

// facts is what is set up in the chart under the cursor.
type facts struct {
	title string
	// isBase: the chart is the first selected one. inComparison: it is
	// selected and is not the base.
	isBase, inComparison bool
	// marks are the marked bodies Astrolog lists, in its order; kept counts
	// the marks it does not list.
	marks []aspect.Object
	kept  int
}

// any says whether the chart holds something set up.
func (f facts) any() bool { return f.isBase || f.inComparison || len(f.marks)+f.kept > 0 }

// factsOf reads anchored chart i.
func factsOf(slots *store.Slots, i int) facts {
	slot := slots.All()[i]
	f := facts{title: slot.Chart.Name}
	if slots.SlotSelected(i) {
		f.isBase = slots.Baseline() == slot
		f.inComparison = !f.isBase
	}
	f.marks = slots.SelectedObjects(i)
	f.kept = len(slots.KeptMarks(i))
	return f
}

// labelWidth is the label column: the longest label and three spaces.
const labelWidth = 9

// markLines is how many lines the marks take, the "+ N more" line included.
const markLines = 5

// Title is the question's label: never a question, and it names no chart.
const Title = "Remove chart"

// body is the question's words: a blank line, the rows (Chart, with its role
// in brackets, and Marked, one body to a line as Bodies draws it, in styles),
// a blank line and the closing line. A mark Astrolog does not list counts in
// "+ N more".
func (c Config) body(f facts, styles astrologstyle.Bodies) []string {
	color := c.Style.UseColor()
	row := func(label, value string) string {
		return panel.RenderDim(label, color) + strings.Repeat(" ", labelWidth-len(label)) + value
	}
	title := c.Ident(f.title)
	switch {
	case f.isBase:
		title += " " + panel.RenderDim("(base)", color)
	case f.inComparison:
		title += " " + panel.RenderDim("(comparison)", color)
	}
	lines := []string{"", row("Chart", title)}
	total := len(f.marks) + f.kept
	shown := f.marks
	if total > markLines || f.kept > 0 {
		shown = shown[:min(len(shown), markLines-1)]
	}
	for i, o := range shown {
		text := panel.BodyLabel(o, c.Style)
		if color {
			text = panel.RenderSGR(styles[o].Body, text)
		}
		label := ""
		if i == 0 {
			label = "Marked"
		}
		lines = append(lines, row(label, text))
	}
	if more := total - len(shown); more > 0 {
		label := ""
		if len(shown) == 0 {
			label = "Marked"
		}
		lines = append(lines, row(label, fmt.Sprintf("+ %d more", more)))
	}
	return append(lines, "", "Remove it?")
}

// ask is the removal question: the keys of the change question (Yes,
// No, Esc is No), No lit.
var ask = yesno.Table(Kind, keys.OwnerChartTitle, keys.VariantTitleConfirm, true,
	[]dialog.Button{{Label: yesno.Yes, Key: "y"}, {Label: yesno.No, Key: "n"}}, 1, 1)

// run is Delete: the chart under the cursor leaves the panel and the cursor
// stays on the index it held, which the chart below has now taken, Now when
// it was the last open chart. A chart with something set up asks first.
func (c Config) run(f door.Facts, t *door.Act) {
	sit := f.Sitting()
	slots := sit.Slots()
	i := sit.Cursor()
	if slots == nil || i < 0 || i >= slots.AnchoredCount() {
		return
	}
	chart := slots.All()[i].Chart
	ff := factsOf(slots, i)
	if !ff.any() {
		c.removeNow(sit.ID(), i, chart, t)
		return
	}
	var styles astrologstyle.Bodies
	if shown, ok := door.Answer[question.Result](f, c.Text); ok {
		styles = shown.BodyStyles
	}
	body := c.body(ff, styles)
	under := sit.ID()
	t.Push(ask.Ask(Title, func(door.Facts) []string { return body }, func(f door.Facts, took string, t *door.Act) {
		c.answer(f, took, under, i, chart, t)
	}))
}

// answer: No leaves everything as it was; Yes removes the chart, and its marks
// and selection with it. The chart is found again, so charts that changed
// under the question remove nothing the question did not name.
func (c Config) answer(f door.Facts, took string, under uint64, i int, chart store.SessionChart, t *door.Act) {
	sit := f.Sitting()
	slots := sit.Slots()
	if took != yesno.Yes || slots == nil || sit.ID() != under {
		return
	}
	if i >= slots.AnchoredCount() || !slots.All()[i].Chart.SameChartAs(chart) {
		i = slots.FindAnchored(chart)
	}
	if i < 0 {
		return
	}
	c.removeNow(under, i, chart, t)
}

// removeNow takes chart i off the panel once its copy was dealt with: an
// unchanged copy goes to the session's trash, any other stays. A move that
// failed before its commit point is said, and the chart stays.
func (c Config) removeNow(under uint64, i int, chart store.SessionChart, t *door.Act) {
	if file := chart.Source.File; file != "" && c.Session != nil {
		if _, held := c.Session.CopyByFile(file); held {
			_, err := c.Session.LeaveUnchanged(file)
			var note *store.AfterCommitError
			if errors.As(err, &note) {
				err = nil // past the commit point the move stands
			}
			if err != nil {
				t.SayError(door.GroupSession, strings.ReplaceAll("the copy "+file+" stays in the session, the move to the trash failed: "+err.Error(), "\n", " "))
				return
			}
		}
	}
	t.Sitting(sitting.ChartRemoved{Index: i, Chart: chart, Sitting: under})
}
