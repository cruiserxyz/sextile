package screen

import (
	"fmt"
	"github.com/cruiserxyz/sextile/internal/ui/term"

	"github.com/charmbracelet/x/ansi"
)

// TabID is the typed identity of one named content choice inside a panel
// . Like PanelID it is a string so it reads in logs and goldens.
type TabID string

const (
	TabStatus TabID = "status"
	// TabStatusSession is the Status panel's Details tab that lists the saved
	// sessions; its first tab, Credits, is the report tab (TabDetailsReport).
	TabStatusSession TabID = "status-session"
	TabChart         TabID = "chart"
	TabBodies        TabID = "bodies"
	TabAspects       TabID = "aspects"
	// TabAspectsCross is the id of the first pair tab, which every comparison
	// has; the other pairs are "aspects-pair-<left>-<right>"
	// (aspectsPairTabID).
	TabAspectsCross TabID = "aspects-cross"
	// Details declares the report on every subject (specs/details-timeline-
	// tab.md C11) and, where the Timeline is offered, the dated-event Timeline
	// for the floating slot's month.
	TabDetailsReport   TabID = "report"
	TabDetailsTimeline TabID = "timeline"
	// tabTemplatePrefix starts a template tab's id: tpl:<template id>.
	tabTemplatePrefix       = "tpl:"
	TabLog            TabID = "log"
)

// Tab is one entry of a panel's derived tab list: the typed identity and the
// title the strip prints.
type Tab struct {
	ID    TabID
	Title string
}

// tabStrip is the resolved title-border content of one panel: the Jump-digit
// prefix (`[4] `, empty for Log), the derived tab list and the effective
// active index. A one-tab strip renders byte-identical to the pre-tab title
// (prefix + title in one styled run).
type tabStrip struct {
	prefix string
	tabs   []Tab
	active int
	// origin is the panel Details was entered from: its title is drawn in the
	// focus colour, as the mark on its border is.
	origin bool
}

// The tab titles a one-tab panel prints; the
// prefix (`[1] `, `[2] `, …) is kept separate so the strip can style the
// prefix and each tab title independently.
const (
	tabTitleStatus  = "Status"
	tabTitleCredits = "Credits"
	tabTitleSession = "Session"
	tabTitleChart   = "Chart"
	tabTitleBodies  = "Positions"
	tabTitleAspects = "Aspects"
	// The comparing Aspects panel has no fixed title: each pair tab is titled
	// `② in ①` … (pairTabTitle).
	// tabTitleInfluence is the Details report where the Timeline is the first
	// tab: Astrolog's own menu name for its -j chart.
	tabTitleInfluence = "Influence"
	tabTitleLog       = "Log"
)

// aspectsStripPrefix is the Aspects strip's Jump-digit prefix.
const aspectsStripPrefix = "[4] "

// pendingMark ends a panel's active title, in every mode, while the rows
// under it are the same subject at another version, dimmed, and their
// replacement is still to come (decisions 0025, 0026).
const pendingMark = " …"

// pending is the strip with its active title marked pendingMark.
func (s tabStrip) pending() tabStrip { return s.marked(pendingMark) }

// marked is the strip with mark after its active title.
func (s tabStrip) marked(mark string) tabStrip {
	if s.active < 0 || s.active >= len(s.tabs) {
		return s
	}
	s.tabs = append([]Tab(nil), s.tabs...)
	s.tabs[s.active].Title += mark
	return s
}

// unreadMark ends Details' active title while a part of what the tab draws
// could not be read, as it stands in the Moon's row for a word not known; the
// Log says which part and why.
const unreadMark = " ?"

// unread is the strip with its active title marked unreadMark.
func (s tabStrip) unread() tabStrip { return s.marked(unreadMark) }

// detailsPrefix is Details' strip prefix and the head of every report title:
// `0` is Details' digit as `1` to `4` are the ring's (D14, D16), and the Log
// keeps none.
const detailsPrefix = "[0] "

// focusedPanelTitle is a ring panel's own title, which the Details caption
// shows until a report names a subject.
func focusedPanelTitle(p PanelID) string {
	switch p {
	case PanelBodies:
		return tabTitleBodies
	case PanelAspects:
		return tabTitleAspects
	}
	return tabTitleChart
}

// bodiesTitle is the Bodies panel's title: the active pair's tab title while
// a pair is on screen ("② in ①", the cursor's bodies read in the base's
// houses), else "Positions"; on ①'s own row it stays "Positions", which lists ①'s
// own bodies whichever pair is chosen.
func (m Model) bodiesTitle() string {
	strip := m.aspectsStrip()
	if isAspectsPairTab(strip.activeID()) && !m.sit.Scene().OnBaseRow() {
		return strip.tabs[strip.active].Title
	}
	return tabTitleBodies
}

// aspectsStrip is the Aspects panel's strip: `[4] `, the comparison's tabs
// and the chosen one, derived from the scene on every call. The panel's body,
// its title, Bodies' title and the
// panel's Details all read it, so none can name another tab.
func (m Model) aspectsStrip() tabStrip {
	sc := m.sit.Scene()
	tabs := aspectsTabs(sc, m.style())
	return tabStrip{prefix: aspectsStripPrefix, tabs: tabs, active: activeTabIndex(tabs, aspectsChoice(sc))}
}

// activeTabIndex resolves a stored choice against the tabs offered now: a
// choice not offered, or none, makes the first tab active without touching
// the choice, so a tab offered again is active again.
func activeTabIndex(tabs []Tab, choice TabID) int {
	for i, t := range tabs {
		if t.ID == choice {
			return i
		}
	}
	return 0
}

// stripRole tags one run of the rendered strip so the border renderer can
// style prefix, separators, the active title and inactive titles apart.
type stripRole int

const (
	roleChrome   stripRole = iota // the `[N] ` prefix, ` - ` separators, ` +N`
	roleActive                    // the active tab's title (with marker in accessible)
	roleInactive                  // any other included tab's title
)

type stripRun struct {
	text string
	role stripRole
}

const (
	tabSeparator = " - "
	// tabMarkerOpen/Close wrap the active title when color is unavailable so
	// the choice is still visible without bold.
	tabMarkerOpen  = "["
	tabMarkerClose = "]"
)

// layoutTabStrip fits a multi-tab strip into maxCells. It keeps included tabs
// in list order and always retains the active tab; when the strip overflows
// it omits non-active tabs after the active one from the end first, then
// non-active tabs before it from nearest to farthest, appending ` +N` for the
// N omitted. If even the active title plus ` +N` cannot fit, the marker goes
// and the active title itself is truncated to the remaining cells.
func layoutTabStrip(prefix string, tabs []Tab, active int, marker bool, maxCells int, cfg Config) []stripRun {
	if active < 0 || active >= len(tabs) {
		active = 0
	}
	included := make([]int, len(tabs))
	for i := range tabs {
		included[i] = i
	}
	omitted := 0
	build := func(incl []int, omit int, title string) []stripRun {
		runs := []stripRun{{text: prefix, role: roleChrome}}
		for k, i := range incl {
			if k > 0 {
				runs = append(runs, stripRun{text: tabSeparator, role: roleChrome})
			}
			t := tabs[i].Title
			if i == active {
				t = title
				if marker {
					t = tabMarkerOpen + t + tabMarkerClose
				}
				runs = append(runs, stripRun{text: t, role: roleActive})
				continue
			}
			runs = append(runs, stripRun{text: t, role: roleInactive})
		}
		if omit > 0 {
			runs = append(runs, stripRun{text: fmt.Sprintf(" +%d", omit), role: roleChrome})
		}
		return runs
	}
	activeTitle := tabs[active].Title
	for {
		runs := build(included, omitted, activeTitle)
		if stripWidth(runs) <= maxCells {
			return runs
		}
		if len(included) == 1 {
			break
		}
		// Drop from the tail while the tail is not the active tab; once the
		// active tab is last, drop its nearest predecessor.
		if last := included[len(included)-1]; last != active {
			included = included[:len(included)-1]
		} else {
			included = append(included[:len(included)-2], included[len(included)-1])
		}
		omitted++
	}
	// Only the active tab is left and it still overflows with ` +N`: drop the
	// marker and truncate the title to what remains after the prefix (and the
	// accessible brackets).
	budget := maxCells - ansi.StringWidth(prefix)
	if marker {
		budget -= ansi.StringWidth(tabMarkerOpen) + ansi.StringWidth(tabMarkerClose)
	}
	if budget < 0 {
		budget = 0
	}
	return build(included, 0, term.CutRight(activeTitle, budget, cfg))
}

func stripWidth(runs []stripRun) int {
	w := 0
	for _, r := range runs {
		w += ansi.StringWidth(r.text)
	}
	return w
}

// activeID is the effective active tab's identity; "" for an empty strip.
func (s tabStrip) activeID() TabID {
	if len(s.tabs) == 0 {
		return ""
	}
	if s.active < 0 || s.active >= len(s.tabs) {
		return s.tabs[0].ID
	}
	return s.tabs[s.active].ID
}
