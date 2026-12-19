package screen

import (
	"fmt"

	"github.com/charmbracelet/lipgloss"

	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// Geometry constants mined from legacy_sextile UI-surface composition.
const (
	// MinPanelWidth is the narrowest terminal any layout draws on (the
	// tooSmallView gate); it is no longer the left column's width.
	MinPanelWidth = 66
	// leftBaseWidth is the left column with one chart shown; it grows by
	// leftColumnStep for every further chart shown (the specification
	// C5), and Details needs detailsMinWidth beside it or it goes first. At
	// 132 columns one chart leaves Details 65 cells inside its border: the
	// Chart panel's table keeps a place of coordinates whole, and Astrolog's
	// wider reports are cut at Details' edge.
	leftBaseWidth   = 65
	leftColumnStep  = 12
	detailsMinWidth = 67
	AspectsHeight   = 6
	LogHeight       = 6
	KeyBarHeight    = 1
	// MinTerminalHeight is the shortest window any layout draws on: four title
	// lines, a panel of three rows, and the key bar. No row is reserved for a
	// status bar (the specification C15). Below it tooSmallView is drawn.
	MinTerminalHeight = 15
	MaxLogLines       = 200
)

// The Chart panel grows with the list, and stops (operator, 2026-10-04: "the
// charts panel may increase to max 7 rows and adapt the bodies panel height
// accordingly. >7 introduces scrolling" and "max a lower resolution to 5/7"):
// at most chartRowsTall rows — six charts and now — on a terminal at least
// chartTallTerminal rows tall, chartRowsShort on a shorter one. Bodies takes
// whatever height is left; it scrolls and remembers its row per chart. A workspace of two charts
// and now fits whole at either size, as it always has.
const (
	chartTallTerminal = 40
	chartRowsTall     = 7
	chartRowsShort    = 5
)

// chartPanelLines is how many slot rows the Chart panel gets for a workspace of
// `lines` slots on a terminal `height` rows tall.
func chartPanelLines(height, lines int) int {
	limit := chartRowsShort
	if height >= chartTallTerminal {
		limit = chartRowsTall
	}
	return min(lines, limit)
}

// leftColumnWidth is the two-column layout's left width for `shown` charts
// (one when alone).
func leftColumnWidth(shown int) int {
	return leftBaseWidth + leftColumnStep*(max(shown, 1)-1)
}

// dualColumnMinWidth is the narrowest terminal that still shows Details beside
// the left column for `shown` charts.
func dualColumnMinWidth(shown int) int {
	return leftColumnWidth(shown) + detailsMinWidth
}

// panelRect is a single panel's rectangle in cell coordinates.
type panelRect struct {
	x, y, w, h int
}

// tooSmallView is the friendly fallback for terminals below the minimum.
func tooSmallView(width, height int, cfg Config) string {
	requiredHeight := MinTerminalHeight
	msg := fmt.Sprintf(
		"The window is too small\n\nnow:      %d×%d\nneeded:   %d×%d or more\n\nMake it larger, and Sextile goes on.",
		width, height, MinPanelWidth, requiredHeight,
	)

	box := noticeBoxStyle(cfg).Padding(1, 2).Render(msg)

	w, h := width, height
	if w <= 0 {
		w = 40
	}
	if h <= 0 {
		h = 10
	}
	if lipgloss.Width(box) > w || lipgloss.Height(box) > h {
		return "" // a window smaller than the notice prints nothing
	}
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, box)
}

// noticeBoxStyle is the frame of a whole-screen notice. Padding is the
// caller's.
func noticeBoxStyle(cfg Config) lipgloss.Style {
	style := lipgloss.NewStyle().Border(lipgloss.RoundedBorder())
	if cfg.UseColor() {
		style = style.BorderForeground(term.TooSmallFrameColour)
	}
	return style
}

// statusHeight is the Status panel open: its one line and two borders.
const statusHeight = 3

// detailsBelowMin is the least height Details gets below its panel. With less,
// the panel folds to its title line as well.
const detailsBelowMin = 5

// leftStack is the order of the panels down the left column, at every size.
var leftStack = []PanelID{PanelStatus, PanelChart, PanelBodies, PanelAspects}

// layoutInput is everything that decides where a panel is drawn.
type layoutInput struct {
	width, height int
	focus         PanelID // one of the left column's panels
	detailsOpen   bool    // Enter went into Details
	charts        int     // rows of the Chart panel: the charts and now
	shown         int     // charts shown side by side in Bodies
}

// screenLayout is each panel's rectangle, which left panels are folded to
// their title line, and whether Details stands beside the panels.
type screenLayout struct {
	rects  map[PanelID]panelRect
	folded map[PanelID]bool
	beside bool
	// blank is the empty block under the left column when the open panels need
	// fewer rows than the window has; zero height when there is none.
	blank panelRect
}

// restPair is the two panels open at rest in a window without Details beside
// them: the panel in focus and its partner, in screen order.
func restPair(focus PanelID) [2]PanelID {
	switch focus {
	case PanelStatus:
		return [2]PanelID{PanelStatus, PanelChart}
	case PanelChart:
		return [2]PanelID{PanelChart, PanelBodies}
	}
	return [2]PanelID{PanelBodies, PanelAspects}
}

// layoutFor lays out the screen. It is the one place that decides where a
// panel is drawn; nil means the window is below the minimum.
func layoutFor(in layoutInput) *screenLayout {
	if in.width < MinPanelWidth || in.height < MinTerminalHeight {
		return nil
	}
	charts := max(in.charts, 1)
	mainH := in.height - KeyBarHeight
	chartH := chartPanelLines(in.height, charts) + 2
	order := []PanelID{PanelStatus, PanelChart, PanelBodies, PanelAspects}
	l := &screenLayout{rects: map[PanelID]panelRect{}, folded: map[PanelID]bool{}}

	if in.width >= dualColumnMinWidth(in.shown) && mainH >= statusHeight+chartH+5+AspectsHeight {
		left := leftColumnWidth(in.shown)
		bodiesH := mainH - statusHeight - chartH - AspectsHeight
		y := 0
		for _, p := range []struct {
			id PanelID
			h  int
		}{{PanelStatus, statusHeight}, {PanelChart, chartH}, {PanelBodies, bodiesH}, {PanelAspects, AspectsHeight}} {
			l.rects[p.id] = panelRect{x: 0, y: y, w: left, h: p.h}
			y += p.h
		}
		l.rects[PanelDetails] = panelRect{x: left, y: 0, w: in.width - left, h: mainH - LogHeight}
		l.rects[PanelLog] = panelRect{x: left, y: mainH - LogHeight, w: in.width - left, h: LogHeight}
		l.beside = true
		return l
	}

	heights := map[PanelID]int{}
	var detailsH int
	switch {
	case in.detailsOpen:
		// The panel in focus keeps its cursor row and one row each side;
		// Details takes the rest right below it. Too short for both, and the
		// panel folds as well.
		for _, id := range order {
			heights[id] = 1
		}
		own := min(rowsHeld(in.focus, charts), 3) + 2
		if mainH-(len(order)-1)-own < detailsBelowMin {
			own = 1
		}
		heights[in.focus] = own
		detailsH = mainH - (len(order) - 1) - own
	default:
		// At rest two panels are open, the panel in focus and its partner; the
		// others are their title lines. The Chart panel grows with its charts
		// until the screen is full, and only then scrolls. Rows the pair does
		// not need stay empty at the bottom.
		for _, id := range order {
			heights[id] = 1
		}
		free := mainH - len(order) + 2 // the pair's own two title rows
		switch pair := restPair(in.focus); pair[0] {
		case PanelStatus:
			heights[PanelStatus] = statusHeight
			heights[PanelChart] = min(charts+2, free-statusHeight)
		case PanelChart:
			heights[PanelChart] = min(charts+2, free-3)
			heights[PanelBodies] = free - heights[PanelChart]
		default:
			heights[PanelAspects] = min(AspectsHeight, free-3)
			heights[PanelBodies] = free - heights[PanelAspects]
		}
	}

	y := 0
	for _, id := range order {
		h := heights[id]
		l.rects[id] = panelRect{x: 0, y: y, w: in.width, h: h}
		l.folded[id] = h == 1
		y += h
		if in.detailsOpen && id == in.focus {
			l.rects[PanelDetails] = panelRect{x: 0, y: y, w: in.width, h: detailsH}
			y += detailsH
		}
	}
	if y < mainH {
		l.blank = panelRect{x: 0, y: y, w: in.width, h: mainH - y}
	}
	return l
}

// rowsHeld is how many rows a left panel holds, for the cursor window.
func rowsHeld(id PanelID, charts int) int {
	switch id {
	case PanelStatus:
		return 1
	case PanelChart:
		return charts
	}
	return 3
}
