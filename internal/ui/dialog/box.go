// Package dialog is the box every popup is drawn in, sized once at open, and
// the form fields typed into it. It knows nothing of charts or the model; the
// terminal is described by term.Style, and what the frame borrows from the
// panels (the top edge, the ASCII border, the faint style) arrives as Chrome.
package dialog

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/ui/pane"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// modal_box.go holds the centred-modal chrome that the atlas picker, the chart
// picker and (from an earlier change) the aspect chooser and body selector all draw.
//
// It is an EXTRACTION, not a new design: the math below was character-identical
// in renderAtlasModal and renderChartModal, differing only in the border
// colour. chart_modal.go said so itself — "the box-layout math is duplicated
// rather than shared so the tested atlas render is untouched; a future simplify
// pass can converge them" — and an earlier step froze the atlas render, which is
// what made converging safe. The goldens in atlas_lift_golden_test.go and
// chart_box_golden_test.go are byte-identical across this move; that is the
// acceptance, not a review of the diff.
//
// What deliberately does NOT live here is the LIST. The two pickers filter
// different things in different ways — an empty filter browses the whole chart
// library but only hints at the atlas, and the chart list reserves rows for
// unreadable files — so each caller passes its own list renderer.

// Counter is a list's `N of M` as the box needs it: the widest text it can
// draw, which sets the least width the frame needs, and the function that
// writes the counter into the finished box's bottom edge. The caller owns how
// a position reads; the box only reserves its room and asks for it to be drawn.
type Counter struct {
	Widest func() string
	Draw   func(box string) string
}

// Chrome is what the box borrows from its caller to dress the frame: the top
// edge with the popup's title and the faint rendering of a placeholder. They
// stay with the panels that share them.
type Chrome struct {
	TopEdge func(width int, title string, frame lipgloss.Color, leftCorner, rightCorner, dash string) string
	Dim     func(text string) string
}

// Box is one centred modal's chrome: a titled frame, a search line, a
// rule, a caller's list, and a footer, inside a border with no empty row
// at its top or its bottom.
type Box struct {
	// Title names the popup in its frame's top edge, drawn by the function
	// that draws a panel's title (the specification C1, C2).
	// Required: a popup with no name cannot say which popup it is.
	Title string

	// Tight puts no padding between the frame and the content: a popup whose
	// rows are full-width bars (the Keybindings cursor row) draws its own
	// margin inside them.
	Tight bool

	// TopRight is words at the right end of the top edge, in the frame's
	// style: `(Type to filter)`.
	TopRight string

	// Position is the list's `N of M`, drawn into the bottom edge. Nil for a
	// popup with no list (the forms).
	Position *Counter

	// Scroll reports the list's scroll geometry for the list height the box
	// resolved, and the list row its track starts on (below a pinned block).
	// Nil: the popup has no list that scrolls.
	Scroll func(listHeight int) (v pane.Viewport, firstRow int)

	// Filter draws the one filter form in place of the search line
	// (filter.go): the note on the top edge, and the rule and the filter
	// line at the foot while something is typed.
	Filter *Filter

	// Fit is what the content needs. The box is as wide as the widest line
	// it draws and as tall as its rows, and no wider or taller, up to what
	// the terminal gives (operator, 2026-10-27: "make the popup windows
	// adjust their size to what they actually need. everywhere. as a rule").
	// Required: a popup that does not say what it needs would be given a
	// size by a constant, which is the thing this rule removes.
	Fit Fit

	// Inputs are a form's fields (form.go), one line per entry above a rule,
	// each rendered at the resolved content width. A box with none has no
	// line to type into above its content.
	Inputs []input

	// Zone lets the popup say a message below its content: a blank row, then
	// the message's rows. With no Foot the box has no row for it until there
	// is one: it grows by the message's rows and shrinks back when the message
	// goes (operator, 2026-11-14: no popup keeps an empty row). With a Foot the
	// zone keeps its two rows from the moment the box opens.
	Zone bool

	// Message is what the zone says now. Without a Foot it takes the rows it
	// needs and the box grows by them. With a Foot it takes the zone's rows,
	// and any it needs beyond them from the foot of the content, which shows
	// fewer rows meanwhile.
	Message string

	// MessageLines caps the rows a message may take: the rest is cut with the
	// repository's truncation mark. Zero means no cap.
	MessageLines int

	// Foot is the zone's row while no message is shown: plain text, cut to
	// the content width, under the zone's blank row. A message replaces it.
	// A popup with a Foot keeps the zone's two rows; empty keeps none.
	Foot string

	// KeepRows is the rows of the content a message may not take: what stays
	// on screen whatever is said (a pinned block, and the list's cursor row).
	// Zero means one row.
	KeepRows int

	// Fixed is the rows of Fit.Rows that do not scroll: a pinned block above the
	// list, or rows held beside it. The box gives them first. When the
	// terminal leaves fewer than MinListRows rows for the list after them, the
	// box takes over the band. The popup's navigation asks ListRows with the
	// same number.
	Fixed int

	// Whole says the content cannot scroll (a question, a form's info): when
	// it needs more rows than the box has, the box takes over the band.
	Whole bool

	// Wrapped draws the content with its cut text wrapped. It is used only in
	// a takeover; elsewhere the list callback draws, and cuts as it always did.
	Wrapped *Wrapped
}

// Wrapped is a popup's content drawn without cutting: the rows it needs at a
// width, and the drawing of them.
type Wrapped struct {
	Rows func(width int) int
	Draw func(width, height int) string
}

// ZoneRows is the rows a message zone with a Foot keeps: the blank row above the
// message and the message's own row.
const ZoneRows = 2

// Fit is a popup's own account of its size.
type Fit struct {
	// Width is the cells of the widest line the list area draws, over every
	// entry the popup can show and not only the filtered ones: a box that
	// changed width while the operator typed would jump under the cursor.
	// The search line and the title are the box's to account for.
	Width int

	// Rows is the rows the list area draws now: the filtered entries, a
	// pinned block and the notes. It is the CURRENT count, so the box is as
	// tall as what it shows; it never exceeds what the terminal gives.
	Rows int
}

// input is one input line of a form: the line, and the cells it needs.
type input struct {
	// Width is the label, the room to type and the cursor.
	Width int
	// Render draws the line at width; wrap says it may take more rows than one
	// instead of cutting.
	Render func(width int, wrap bool) string
}

const (
	// SearchRoom is how many cells the search line leaves for typing
	// after its prompt: a filter is a word or two, and the line is a floor
	// under the box, not content (chosen 2026-10-27).
	SearchRoom = 24

	// FieldRoom is how many cells a form's field leaves for its value.
	// A chart's name or a session's name is a few words; a longer one scrolls
	// in its field (fieldLine shows the tail). Wider than the search room
	// because the line under a form echoes what was typed as a file name
	// (chosen 2026-10-27).
	FieldRoom = 40

	// ProseWidth is where a sentence in a popup wraps. A box is as wide
	// as its widest line, so prose needs a width to be measured against, or
	// one long sentence would make the box as wide as the terminal.
	ProseWidth = 60

	// modalSideMargin is the columns of the panels that stay visible on each
	// side of a box, in a takeover and out of it.
	modalSideMargin = 1

	// KeyBarRows is the rows of the key bar. No box covers them: the band a
	// popup is placed in is every row above.
	KeyBarRows = 1

	// MinListRows is the fewest rows of a list that a box with rows pinned
	// beside it may leave to the list before it takes over the band.
	MinListRows = 5

	// bandMargin is the rows left free above and below a box that is not a
	// takeover.
	bandMargin = 1

	// ChromeWidth is what the border and the padding add to the content.
	ChromeWidth = 2 + 2*modalHPadding

	modalHPadding = 2
)

// modalContentCap is the widest content a box can have in this terminal.
func modalContentCap(termW int) int {
	return max(termW-2*modalSideMargin-ChromeWidth, 10)
}

// TitleBudget is the cells a popup's title may take before it is cut.
func TitleBudget(termW int) int {
	return min(modalContentCap(termW), ProseWidth)
}

// modalWidthFloor is the content width the frame itself needs: the title in
// the top edge (with the focus mark colourless frames carry) and the widest
// counter in the bottom one. Neither is content, but a box narrower than them
// would cut a name or a count.
func modalWidthFloor(b Box, cfg term.Style) int {
	mark := 0
	if !cfg.UseColor() {
		mark = 1
	}
	chrome := b.chromeWidth()
	floor := min(ansi.StringWidth(b.Title), ProseWidth) + mark + 4 - chrome
	if b.Position != nil {
		floor = max(floor, ansi.StringWidth(b.Position.Widest())+4-chrome)
	}
	if b.TopRight != "" {
		floor = max(floor, min(ansi.StringWidth(b.Title), ProseWidth)+mark+ansi.StringWidth(b.TopRight)+6-chrome)
	}
	return floor
}

// chromeWidth is what the border and the padding add to this box's content.
func (b Box) chromeWidth() int {
	if b.Tight {
		return 2
	}
	return ChromeWidth
}

// SearchLineWidth is the floor the search line puts under the box.
func SearchLineWidth(prompt string) int {
	return ansi.StringWidth(prompt) + SearchRoom + 1
}

// ContentWidth is the box's content width in this terminal: as wide as its
// widest line -- the content, or the floor the search line, a form's fields
// and the frame put under it -- up to what the terminal gives.
func ContentWidth(b Box, cfg term.Style, termW int) int {
	return min(needWidth(b, cfg), modalContentCap(termW))
}

// needWidth is the content width the box asks for, whatever the terminal gives.
func needWidth(b Box, cfg term.Style) int {
	need := max(b.Fit.Width, modalWidthFloor(b, cfg))
	if b.Filter != nil {
		need = max(need, filterWidth(b.Filter))
	}
	for _, in := range b.Inputs {
		need = max(need, in.Width)
	}
	return need
}

// Render draws the box around a caller's list. list is called once with
// the resolved content width and list height.
func Render(b Box, cfg term.Style, termW, termH int, chrome Chrome, list func(width, height int) string) string {
	if b.Title == "" {
		panic("renderModalBox: a popup must have a title")
	}
	hPadding := modalHPadding
	if b.Tight {
		hPadding = 0
	}
	if b.Fit.Width < 1 {
		panic("renderModalBox: a popup must say how wide its content is (modalBox.Fit)")
	}

	filter := b.Filter
	if filter != nil {
		if b.TopRight == "" {
			b.TopRight = TypeToFilter
		}
		// a row of the list shows over the rule and the filter line
		b.Fit.Rows = max(b.Fit.Rows, footRows+1)
	}

	// One rule places every box: it is as wide as its widest line and as tall
	// as its rows, inside the band above the key bar with a row free above and
	// below. A box that still does not fit takes the band, less a column of the
	// panels at each side, and wraps what it would cut.
	need := needWidth(b, cfg)
	widthCap := modalContentCap(termW)
	rows := max(b.Fit.Rows, 1)
	zoneStatic := 0
	if b.Zone && b.Foot != "" {
		zoneStatic = ZoneRows
	}
	cutsWidth := need > widthCap
	if cutsWidth && b.Wrapped != nil {
		rows = max(b.Wrapped.Rows(widthCap), 1)
	}
	marginRows := Band(termH) - 2*bandMargin - chromeRows(b, len(b.Inputs))
	tallTake := (b.Fixed > 0 && marginRows-zoneStatic-b.Fixed < MinListRows) ||
		(b.Whole && rows+zoneStatic > marginRows)
	takeover := cutsWidth || tallTake
	contentWidth := min(need, widthCap)
	if takeover {
		contentWidth = widthCap
	}

	var inputLines []string
	for _, in := range b.Inputs {
		inputLines = append(inputLines, lipgloss.NewStyle().Width(contentWidth).Render(in.Render(contentWidth, takeover)))
	}
	inputRows := 0
	for _, l := range inputLines {
		inputRows += strings.Count(l, "\n") + 1
	}
	avail := Band(termH) - chromeRows(b, inputRows)
	if !tallTake {
		avail -= 2 * bandMargin
	}
	// The message zone. With a Foot it keeps a blank row and the foot's row from
	// the moment the box opens (the Bodies box). Without one it keeps nothing:
	// the box ends on its last real row, and a message takes the rows it needs
	// below the content, so the box grows by them and shrinks back when the
	// message goes.
	var msgLines []string
	if b.Zone && b.Message != "" {
		msgLines = messageRows(b, contentWidth, cfg)
	}
	zone := 0
	switch {
	case b.Zone && b.Foot != "":
		zone = ZoneRows
	case len(msgLines) > 0:
		zone = 1 + len(msgLines)
	}
	// The content has what the terminal gives it, up to its rows; the zone is
	// the box's own rows below it.
	wanted := min(rows, max(avail-zoneStatic, 1))
	total := wanted + zone
	// Never taller than the band gives: the top edge, the input lines, their
	// rule and the bottom edge are outside the list.
	total = min(total, max(avail, 1))
	// On a terminal too short for both, the content keeps its rows and the zone
	// gives way.
	reserved := min(max(total-wanted, 0), zone)
	contentHeight := total - reserved
	var zoneLines []string
	if b.Zone {
		blank := strings.Repeat(" ", contentWidth)
		if b.Message == "" {
			quiet := []string{blank, blank}
			if b.Foot != "" {
				quiet[1] = term.FitLine(b.Foot, contentWidth, cfg)
			}
			zoneLines = append(zoneLines, quiet[len(quiet)-reserved:]...)
		} else {
			lines := msgLines
			// A blank row above the message, then the message; what it needs
			// beyond the zone's rows it takes from the foot of the content,
			// which keeps the rows it may not lose.
			takeable := max(contentHeight-max(b.KeepRows, 1), 0)
			rows := max(min(1+len(lines), reserved+takeable), 1)
			if rows < 1+len(lines) {
				keep := max(rows-1, 1)
				lines[keep-1] = term.CutRight(strings.Join(lines[keep-1:], " "), contentWidth, cfg)
				lines = lines[:keep]
			}
			if rows >= 2 {
				zoneLines = append(zoneLines, blank)
			}
			for _, l := range lines {
				l = term.FitLine(l, contentWidth, cfg)
				if cfg.UseColor() {
					l = lipgloss.NewStyle().Foreground(term.ErrorColour).Render(l)
				}
				zoneLines = append(zoneLines, l)
			}
			contentHeight = total - len(zoneLines)
		}
	}
	separator := strings.Repeat("─", contentWidth)
	listHeight := contentHeight
	if filter != nil {
		listHeight = FilterWindow(contentHeight, filter.Text)
	}
	var listBlock string
	if takeover && b.Wrapped != nil {
		listBlock = b.Wrapped.Draw(contentWidth, listHeight)
	} else {
		listBlock = list(contentWidth, listHeight)
	}
	if len(zoneLines) > 0 {
		listBlock += "\n" + strings.Join(zoneLines, "\n")
	}
	if filter != nil && filter.Text != "" {
		listBlock += "\n" + strings.Join(filterFoot(filter, cfg, contentWidth), "\n")
	}

	parts := inputLines
	if len(b.Inputs) > 0 {
		parts = append(parts, separator)
	}
	parts = append(parts, listBlock)
	body := lipgloss.JoinVertical(lipgloss.Left, parts...)

	border := lipgloss.RoundedBorder()
	leftCorner, rightCorner, dash := "╭", "╮", "─"
	// A popup always owns the keyboard, so its frame is the focus frame.
	frame := pane.BorderColour(true, cfg)
	style := lipgloss.NewStyle().
		Border(border, false, true, true, true).
		Padding(0, hPadding)
	if cfg.UseColor() {
		style = style.BorderForeground(frame)
	}
	rest := style.Render(body)
	if cfg.UseColor() {
		rest = boldFrame(rest, frame)
	}
	width := lipgloss.Width(rest)
	top := chrome.TopEdge(width, b.Title, frame, leftCorner, rightCorner, dash)
	if b.TopRight != "" {
		top = withTopRight(top, b.TopRight, frame, dash, rightCorner, cfg)
	}
	box := top + "\n" + rest

	if b.Scroll != nil {
		v, firstRow := b.Scroll(listHeight)
		// The track starts on the list's first row: below the top edge, the
		// search line and its rule.
		above := 1 + inputRows
		if len(b.Inputs) > 0 {
			above++
		}
		box = pane.WithScrollIndicatorAt(box, v, cfg, true, above+firstRow)
	}
	if b.Position != nil {
		box = b.Position.Draw(box)
	}
	if cfg.UseColor() {
		box = boldBottomEdge(box, frame)
	}
	box = term.PaintGlyphRoom(box)
	if filter != nil && filter.Text != "" {
		box = withFilterRule(box, cfg)
	}
	return box
}

// withTopRight writes words at the right end of a top edge, ending in a dash
// and the corner, in the frame's style, and leaves the title as it was.
func withTopRight(top, words string, frame lipgloss.Color, dash, corner string, cfg term.Style) string {
	tail := words + dash + corner
	w := ansi.StringWidth(top)
	tw := ansi.StringWidth(tail)
	if tw+2 >= w {
		return top
	}
	style := lipgloss.NewStyle()
	if cfg.UseColor() {
		style = style.Foreground(frame).Bold(true)
	}
	return ansi.Cut(top, 0, w-tw) + style.Render(tail)
}

// boldFrame draws the frame of a rendered box bold in the frame colour: the
// first and last cell of each row above the bottom edge. The open popup
// has the keyboard, and a bold green frame says so.
func boldFrame(box string, frame lipgloss.Color) string {
	edge := lipgloss.NewStyle().Foreground(frame).Bold(true)
	rows := strings.Split(box, "\n")
	for i, row := range rows {
		w := ansi.StringWidth(row)
		if w < 2 {
			continue
		}
		if i == len(rows)-1 {
			continue
		}
		rows[i] = edge.Render(ansi.Strip(ansi.Cut(row, 0, 1))) + ansi.Cut(row, 1, w-1) + edge.Render(ansi.Strip(ansi.Cut(row, w-1, w)))
	}
	return strings.Join(rows, "\n")
}

// boldBottomEdge draws the bottom edge bold in the frame colour once the
// counter is written into it.
func boldBottomEdge(box string, frame lipgloss.Color) string {
	rows := strings.Split(box, "\n")
	last := len(rows) - 1
	rows[last] = lipgloss.NewStyle().Foreground(frame).Bold(true).Render(ansi.Strip(rows[last]))
	return strings.Join(rows, "\n")
}

// messageRows is the message as the zone lays it out: wrapped at the content
// width, and cut to MessageLines rows when the box caps them.
func messageRows(b Box, contentWidth int, cfg term.Style) []string {
	lines := MessageLines(b.Message, contentWidth)
	if b.MessageLines > 0 && len(lines) > b.MessageLines {
		lines[b.MessageLines-1] = term.CutRight(strings.Join(lines[b.MessageLines-1:], " "), contentWidth, cfg)
		lines = lines[:b.MessageLines]
	}
	return lines
}

// Band is the rows a popup is placed in: every row above the key bar.
func Band(termH int) int { return max(termH-KeyBarRows, 1) }

// chromeRows is the rows of a box that are not content: the top edge, the
// input lines, the rule under them and the bottom edge.
func chromeRows(b Box, inputRows int) int {
	n := 1 + inputRows + 1
	if len(b.Inputs) > 0 {
		n++
	}
	return n
}

// ListHeight is how many rows a box with a search line gives a caller's list
// at this terminal height: the band, less a row above and below, less the top
// edge, the search line, its rule and the bottom edge. Rows the box adds
// itself (a hint line, a foot, a pinned block) come off this number, in ListRows.
//
// Navigation needs this number as much as drawing does: scrolling happens when
// the cursor MOVES, not when the list is painted, so a key handler has to know
// how tall the window is. Render draws from the same numbers, so the two cannot
// drift apart and put the cursor outside the window that gets drawn.
func ListHeight(termH int) int {
	return max(Band(termH)-2*bandMargin-4, 1)
}

// ListRows is the rows of a list that scrolls beside fixed rows that do not
// (Box.Fixed) and zone rows below it (ZoneRows). With too few left the box
// takes over the band and the list has the two rows the margin held.
func ListRows(termH, fixed, zone int) int {
	rows := ListHeight(termH) - zone - fixed
	if fixed > 0 && rows < MinListRows {
		rows += 2 * bandMargin
	}
	return max(rows, 1)
}

// The popups' names, in their frames' top edges
// (the specification V1). Sentence case, like every title.
const (
	TitleCity        = "City"
	TitleOpenChart   = "Open chart"
	TitleNameChart   = "Name this chart"
	TitleSaveChart   = "Save chart"
	TitleMoment      = "Go to a moment"
	TitleBodies      = "Bodies"
	TitleAspects     = "Aspects"
	TitleKeybindings = "Keybindings"
	// The popups reached by a leader sequence or the finders: their frames'
	// words, named once so the popup's title over each reads the same string.
	TitleHouses = "Houses"
	TitleZodiac = "Zodiac"
	TitleNodes  = "Nodes and Lilith"

	// The default choosers, opened from the settings popup (decision 0097).
	TitleDefaultHouses  = "Default houses"
	TitleDefaultZodiac  = "Default zodiac"
	TitleDefaultNodes   = "Default Nodes and Lilith"
	TitleDefaultAspects = "Default aspects"
	TitleDefaultBodies  = "Default bodies"
	// The settings popup's choosers of how Sextile looks and is used.
	TitleCommandsKey     = "Commands key"
	TitleFocusColour     = "Focus colour"
	TitleCursorRowColour = "Cursor row colour"
	TitleLog             = "Log"
	TitleLogConsole      = "Log console"
)
