package screen

import (
	"fmt"
	"strings"

	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
)

// The comparison's tabs: the
// chart's own tab, then one tab per pair of the scene. The sitting holds which
// is chosen (sitting.PairChosen); this file names them.

// pairTabTitle is a pair's tab, `<right> in <left>`: `② in ①`, or `2 in 1`
// with colours off. The right chart is the one under the cursor, the one read;
// the left one is the base and gives the houses.
func pairTabTitle(left, right int, cfg Config) string {
	return panel.NumeralForColour(right, cfg) + " in " + panel.NumeralForColour(left, cfg)
}

// aspectsPairTabID is the identity of the left-vs-right tab. The first pair
// tab of a scene is TabAspectsCross instead (pairTabID).
func aspectsPairTabID(left, right int) TabID {
	return TabID(fmt.Sprintf("aspects-pair-%d-%d", left, right))
}

// pairTabID is the id of the scene's i-th pair tab.
func pairTabID(sc sitting.Scene, i int) TabID {
	if i == 0 {
		return TabAspectsCross
	}
	p := sc.Pairs[i]
	return aspectsPairTabID(sc.Numeral(p.Left), sc.Numeral(p.Right))
}

// pairTitle is the title of the scene's i-th pair tab.
func pairTitle(sc sitting.Scene, i int, cfg Config) string {
	p := sc.Pairs[i]
	return pairTabTitle(sc.Numeral(p.Left), sc.Numeral(p.Right), cfg)
}

// isAspectsPairTab says id names one of the pair tabs.
func isAspectsPairTab(id TabID) bool {
	return id == TabAspectsCross || strings.HasPrefix(string(id), "aspects-pair-")
}

// aspectsTabs is the comparison's tab list: `Aspects` (the cursor's own chart)
// first, then one tab per pair of the scene; derived on every call.
func aspectsTabs(sc sitting.Scene, cfg Config) []Tab {
	tabs := []Tab{{ID: TabAspects, Title: tabTitleAspects}}
	for i := range sc.Pairs {
		tabs = append(tabs, Tab{ID: pairTabID(sc, i), Title: pairTitle(sc, i, cfg)})
	}
	return tabs
}

// aspectsChoice is the chosen tab, spelled as the active pair's tab id; no
// active pair is the `Aspects` tab.
func aspectsChoice(sc sitting.Scene) TabID {
	if i := sc.PairIndex(); i >= 0 {
		return pairTabID(sc, i)
	}
	return TabAspects
}
