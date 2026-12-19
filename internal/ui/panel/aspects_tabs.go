package panel

import (
	"github.com/cruiserxyz/sextile/internal/astrologstyle"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/ui/term"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// AspectsBag is the typed data bag every Aspects tab renderer reads. Nothing
// here may depend on the Model or the frame type: the screen's aspectsBag is
// the only function allowed to see the frame.
type AspectsBag struct {
	Rows        []aspect.Aspect       // the cursor chart's own aspects
	RowStyles   astrologstyle.Aspects // Astrolog's per-aspect SGR for Rows
	Cross       []question.OverlayAspect
	CrossStyles astrologstyle.Aspects // keyed primary/natal first, as Astrolog emitted it
	Synastry    bool                  // Cross is a pair of two open charts: no phase is shown
	Settled     bool                  // the frame on screen is the answer to what is asked now
	// CrossWithheld says the pair's rows are not shown because Astrolog's
	// expressions are off: Cross is empty and says nothing about the sky.
	CrossWithheld bool
	// Signs are the user's own marks for aspects, by Astrolog's name of the
	// aspect (the settings' [symbols.aspects]); each one to three cells.
	Signs map[string]string
	// Entered is the entered Timeline row's cell: drawn bold, kept in view.
	Entered EnteredMark
	// Listed, when asked for, takes every cell drawn.
	Listed *[]AspectCell
}

// RenderAspectsTabRows renders the cursor chart's own aspects through the
// single-chart power-sorted waterfall.
func RenderAspectsTabRows(bag AspectsBag, innerWidth, innerHeight int, cfg term.Style) string {
	if len(bag.Rows) == 0 {
		return emptyLine(bag.Settled, OwnEmptyLine)
	}
	return renderAspectWaterfall(bag.Rows, bag.RowStyles, bag.Signs, innerWidth, innerHeight, cfg, bag.Entered, bag.Listed)
}

// OwnEmptyLine and CrossEmptyLine are the whole body of a tab whose settled
// frame has no aspects: an explicit statement rather than a blank panel.
const (
	OwnEmptyLine   = "(no aspects within orb)"
	CrossEmptyLine = "(no aspects between the two charts within orb)"
)

// CrossWithheldLine is the whole body of a pair tab, and the pair's Details,
// when Astrolog's settings file turns its expressions off: the pair's filter
// cannot run, so its rows are not shown, and the panel never says there are
// none. PairExpressionsOffLog is the Log's line for the same fact, and
// MoonExpressionsOffLog its line for the Moon's rows, each said once.
const (
	CrossWithheldLine     = "(not shown: Astrolog's expressions are off)"
	PairExpressionsOffLog = "Astrolog's settings file locks its expressions off: the aspects between two charts' chosen bodies are not shown"
	MoonExpressionsOffLog = "Astrolog's settings file turns its expressions off: the Moon's rows and its void of course are not shown"
)

// emptyLine is line for a settled frame, and nothing while the frame is
// still to come or failed: a blank panel is waiting, a line is an answer.
func emptyLine(settled bool, line string) string {
	if !settled {
		return ""
	}
	return line
}

// RenderAspectsTabCross renders the active pair's cross-aspects through the
// cross waterfall over the full inner height. The tab strip already names the
// pair (`② in ①`: the left glyph of every cell is ②'s, the chart under the
// cursor, the right one ①'s, the base), so no in-body header row is spent on
// it. A pair of two open charts shows no applying/separating phase.
func RenderAspectsTabCross(bag AspectsBag, innerWidth, innerHeight int, cfg term.Style) string {
	if bag.CrossWithheld {
		return emptyLine(bag.Settled, CrossWithheldLine)
	}
	if len(bag.Cross) == 0 {
		return emptyLine(bag.Settled, CrossEmptyLine)
	}
	return renderCrossAspectWaterfall(bag.Cross, bag.CrossStyles, bag.Signs, innerWidth, innerHeight, cfg, !bag.Synastry, bag.Entered, bag.Listed)
}
