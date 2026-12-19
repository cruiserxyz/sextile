package screen

import (
	"fmt"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"os"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
)

// toClipboard hands text to the terminal's clipboard as an OSC 52 sequence on
// the standard output as it is at the call; termenv owns the encoding.
func toClipboard(text string) error {
	termenv.NewOutput(os.Stdout).Copy(text)
	return nil
}

// copyWidth is the width a copied row is laid out in: wide enough that no
// panel cuts a row, since the clipboard has no panel edge.
const copyWidth = 400

// copyPanel is `,y` in a main panel, as the old screen's (play c4607bad
// ui/log_focus.go copyAll, copyRows): the rows the panel shows, one line each,
// to the clipboard; in the Chart panel the selected charts' rows in slot
// order, or every row when none is selected. The Log counts them and the key
// bar says Copied, as the manual says (the old screen's recording,
// walk-leader step 16, shows no confirmation). The gate has already seen rows
// that are true now (rowsCurrent).
func (m Model) copyPanel(p PanelID) (tea.Model, tea.Cmd) {
	var rows []string
	noun, lost := "row", "the rows were not copied, the clipboard is unavailable"
	var group door.Group
	switch p {
	case PanelChart:
		rows, group = m.chartCopyRows(), door.GroupChart
	case PanelBodies:
		rows, group = m.bodiesCopyRows(), door.GroupPositions
	case PanelAspects:
		rows, group, noun, lost = m.aspectsCopyRows(), door.GroupAspects, "aspect", "the aspects were not copied, the clipboard is unavailable"
	}
	if len(rows) == 0 {
		return m.notify(refusal(keys.BindingCopy, whyNothingToCopy)), nil
	}
	clip := m.opt.Clipboard
	if clip == nil {
		clip = toClipboard
	}
	if err := clip(m.plain(strings.Join(rows, "\n"))); err != nil {
		return m.sayError(group, lost).notify("Copy failed: the clipboard is unavailable."), nil
	}
	if len(rows) != 1 {
		noun += "s"
	}
	return m.say(group, fmt.Sprintf("%d %s copied", len(rows), noun)).notify("Copied"), nil
}

// rowsCurrent says panel p shows rows that answer what is asked now, the one
// test Copy's gate and Copy read: Chart once the start is done
// (chartRowsShown); Bodies and Aspects while the chart's text is drawn bright,
// never the dimmed rows of another version still shown while the new ones are
// owed; Aspects not while it shows the aspect registry's refusal.
func (m Model) rowsCurrent(p PanelID) bool {
	switch p {
	case PanelChart:
		return m.chartRowsShown()
	case PanelBodies:
		return m.drawnFrame() != nil && state.LookOf(m.st, surfaceText) == state.LookBright
	case PanelAspects:
		return m.aspectsFrame() != nil && m.aspectsBright() && m.lens.AspectRegistry.Refusal() == ""
	}
	return false
}

// chartCopyRows is the Chart panel's rows as the panel draws them, without
// colour or cursor, not cut to the panel's width, trailing spaces trimmed:
// the selected ones when any is selected.
func (m Model) chartCopyRows() []string {
	if !m.rowsCurrent(PanelChart) {
		return nil
	}
	slots := m.withDiffers(m.sit.Slots())
	cfg := m.style()
	cfg.Color = ColorNever
	now := slots.Floating().Time
	render := func(w int) string {
		return chartSlotsBodyLayout(slots, m.sit.Cursor(), false, m.clock(), now, m.sit.Place(), m.sit.Lens(), w, cfg, m.rowTag, m.floatingTitle(), placeWitnessOf(m.atlas, nil))
	}
	// The row pins its tag to the right edge, so the width decides the
	// padding. The narrowest width that still shows every word the wide
	// layout shows is the row as it is, with nothing cut and no gap.
	whole := render(copyWidth)
	w := sort.Search(copyWidth, func(i int) bool { return sameWords(render(i+1), whole) }) + 1
	rows := plainRows(render(w))
	if slots.SelectedCount() == 0 || len(rows) != len(slots.All()) {
		return rows
	}
	var chosen []string
	for i := range slots.All() {
		if slots.SlotSelected(i) {
			chosen = append(chosen, rows[i])
		}
	}
	return chosen
}

// sameWords says two renderings hold the same words in the same order, however
// the spaces between them fall.
func sameWords(a, b string) bool {
	return strings.Join(strings.Fields(ansi.Strip(a)), " ") == strings.Join(strings.Fields(ansi.Strip(b)), " ")
}

// plainRows splits a rendered body into rows with every escape sequence and
// trailing space gone and the blank rows dropped.
func plainRows(body string) []string {
	var out []string
	for _, row := range strings.Split(body, "\n") {
		if row = strings.TrimRight(ansi.Strip(row), " "); row != "" {
			out = append(out, row)
		}
	}
	return out
}

// bodiesCopyRows is the Bodies panel's rows as it draws them, every one and
// every chart's column, without colour, not cut to the panel's width, the
// blank rule row dropped.
func (m Model) bodiesCopyRows() []string {
	if !m.rowsCurrent(PanelBodies) {
		return nil
	}
	cfg := m.style()
	cfg.Color = ColorNever
	f := *m.textFrame
	marks := bodiesMarks{stations: panelStations(m.stationsNow()), moonLane: m.moonLane(), cursor: m.bodiesCursor()}
	// One row of room beyond the rows, so the rule between the planets and
	// the angles is drawn (as a blank row) and no row is windowed out.
	bag := bodiesBag(f, marks, m.houseForm(), 0, copyWidth, panel.BodyRowCount(f.Positions, f.Cusps)+1, false, cfg)
	body, _, _ := panel.RenderBodies(bag)
	return plainRows(body)
}

// aspectsCopyRows is the active Aspects tab's aspects, one a line in the
// panel's own order; none when the tab says it has none.
func (m Model) aspectsCopyRows() []string {
	if !m.rowsCurrent(PanelAspects) {
		return nil
	}
	cfg := m.style()
	cfg.Color = ColorNever
	f := *m.aspectsFrame()
	bag := aspectsBag(f, true, m.held.AspectSigns())
	// One column wide, as many rows as aspects: the cells come out one per
	// line in the panel's own order, none left off for want of room.
	n := max(len(f.Aspects), len(f.cross.Aspects))
	body := renderAspectsBody(bag, m.aspectsStrip().activeID(), panel.AspectColWidth+3, n+1, cfg)
	var out []string
	for _, row := range plainRows(body) {
		switch row {
		case panel.OwnEmptyLine, panel.CrossEmptyLine, panel.CrossWithheldLine:
		default:
			out = append(out, row)
		}
	}
	return out
}
