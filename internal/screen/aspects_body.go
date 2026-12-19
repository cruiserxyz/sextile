package screen

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/ui/drawn"
	"github.com/cruiserxyz/sextile/internal/ui/pane"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// The Aspects panel: the text surface's frame, drawn for the
// active tab, the chart's own aspects on `Aspects` and the active pair's cross
// list on a pair tab.

// aspectsBag lifts the drawn frame into the bag the renderers read: the one
// seam between the frame and the tab renderers. settled says the frame is the
// answer to what is asked now, so an empty list may say so.
func aspectsBag(f chartFrame, settled bool, signs map[string]string) panel.AspectsBag {
	return panel.AspectsBag{
		Rows:          f.Aspects,
		RowStyles:     f.AspectStyles,
		Cross:         f.cross.Aspects,
		CrossStyles:   f.cross.AspectStyles,
		Synastry:      f.crossSynastry,
		CrossWithheld: f.crossWithheld,
		Settled:       settled,
		Signs:         signs,
	}
}

// aspectsRenderers binds each Aspects tab to the renderer that turns the
// resolved bag into the panel body; every other pair tab draws as
// TabAspectsCross.
var aspectsRenderers = map[TabID]func(panel.AspectsBag, int, int, term.Style) string{
	TabAspects:      panel.RenderAspectsTabRows,
	TabAspectsCross: panel.RenderAspectsTabCross,
}

// renderAspectsBody is the panel's contents (no border) for the active tab.
func renderAspectsBody(bag panel.AspectsBag, active TabID, innerWidth, innerHeight int, cfg Config) string {
	render, ok := aspectsRenderers[active]
	if !ok {
		render = aspectsRenderers[TabAspects]
		if isAspectsPairTab(active) {
			render = panel.RenderAspectsTabCross
		}
	}
	return render(bag, innerWidth, innerHeight, cfg)
}

// aspectsRowsHeld is how many rows the active tab needs to show everything it
// holds at innerWidth.
func aspectsRowsHeld(bag panel.AspectsBag, active TabID, innerWidth int, cfg Config) int {
	return panel.AspectRowsHeld(bag, isAspectsPairTab(active), innerWidth, cfg)
}

// aspectsBox is the Aspects panel as the statechart says to draw the text
// surface, as Bodies is drawn (bodiesBox): the frame bright or dimmed, before
// any frame a faint mark. An aspect renamed to letters no list can be read
// with is said on every tab, and no tab shows rows with an aspect missing.
func (m Model) aspectsBox(r panelRect, strip tabStrip, on bool, cfg Config) string {
	active := strip.activeID()
	body, held := "", 0
	refusal := m.lens.AspectRegistry.Refusal()
	switch f := m.aspectsFrame(); {
	case refusal != "":
		body = m.drawn.says(PanelAspects, r, drawn.Says(drawn.Reason, strings.Join(term.Wrap(refusal, max(r.w-2, 1)), "\n"), cfg), cfg)
	case m.shownAspectsFailed():
		body = m.drawn.says(PanelAspects, r, drawn.Says(drawn.Failed, ansi.Wordwrap(failedAspectsLine, max(r.w-2, 1), ""), cfg), cfg)
	case f == nil:
		body = m.drawn.says(PanelAspects, r, m.inPlaceOfRows(r.w-2, cfg), cfg)
	default:
		bag := aspectsBag(*f, m.aspectsBright(), m.held.AspectSigns())
		if mk := m.enteredMark(cfg.UseColor()); mk.Tab == string(active) {
			bag.Entered = mk
		}
		var cells []panel.AspectCell
		if m.drawn != nil {
			bag.Listed = &cells
		}
		body, held = renderAspectsBody(bag, active, r.w-2, r.h-2, cfg), aspectsRowsHeld(bag, active, r.w-2, cfg)
		m.drawn.addAspects(m, r, *f, cells, cfg)
		if !bag.Settled {
			body = m.drawn.says(PanelAspects, r, drawn.IsOld(body, cfg), cfg)
		}
	}
	box := renderTabbedBox(strip, r.w, r.h, on, cfg, body)
	return pane.WithScrollIndicator(box, pane.Viewport{Total: held, Visible: r.h - 2}, cfg, on)
}
