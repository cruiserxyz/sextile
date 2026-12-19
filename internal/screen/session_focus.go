package screen

import (
	"slices"
	"strings"
	"time"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
)

// A session keeps where the screen stood, by name and never by position
// (store.Focus): the chart under the cursor by its file and moment, or the
// floating slot; the focused panel; and one tab line per choice. A restore
// puts back what is still there and leaves out what is not: "if the tab is
// not present, omit; if it changed position, open it anyway."
//
// The tab lines, each `<what> <value>`:
//
//	<panel> <tab>   Details' tab chosen for that panel (a tab id)
//	baseline <chart> the left-hand chart of the pair chosen
//	pair <chart>    the comparison's pair chosen, by its right-hand chart; put
//	                back only when the chart under the cursor and the baseline
//	                came back as they were
//	attached <tab>  Details attached: "-" nothing to put back at the detach,
//	                else "+" and the Chart's tab to put back ("+" alone: its own)

// focusFloating names the floating slot in a focus.
const focusFloating = "floating"

// panelNames are the statechart's panels as a focus names them.
var panelNames = map[state.Panel]string{
	state.PanelStatus: "status", state.PanelChart: "chart", state.PanelBodies: "bodies",
	state.PanelAspects: "aspects", state.PanelLog: "log", state.PanelDetails: "details",
}

func panelNamed(name string) (state.Panel, bool) {
	for p, n := range panelNames {
		if n == name {
			return p, true
		}
	}
	return 0, false
}

// focusChartKey names a chart in a focus: its file (or, for a chart typed in, its
// id) and its moment. Two moments of one file are two charts; the tag keeps a
// file and an id of the same spelling apart.
func focusChartKey(c store.SessionChart, at time.Time) string {
	where := "file:" + c.Source.File
	if c.Source.Kind != store.ChartKindFile || c.Source.File == "" {
		where = "id:" + c.ID
	}
	return where + " " + at.UTC().Format(time.RFC3339)
}

// focusKey is the focus name of a slot: the floating slot's, or its chart's.
func focusKey(slots *store.Slots, s *store.Slot) string {
	all := slots.All()
	if len(all) > 0 && s == all[len(all)-1] {
		return focusFloating
	}
	return focusChartKey(s.Chart, s.Time)
}

// focusToWrite is where the screen stands now, as the session keeps it; with
// no charts set up (a quit before the start finished) the focus read is kept.
// Where a start stands (Now, the Chart, no tab chosen) is no focus at all.
func (m Model) focusToWrite() store.Focus {
	var f store.Focus
	sc := m.sit.Scene()
	if sc.Slots == nil || sc.Cursor == nil {
		if h := m.opt.Session; h != nil {
			return h.Session().Focus
		}
		return f
	}
	f.Chart = focusKey(sc.Slots, sc.Cursor)
	fo := m.st.Focus()
	f.Panel = panelNames[fo.Panel]
	var panels []state.Panel
	for p, t := range fo.Details.Tab {
		if t != "" {
			panels = append(panels, p)
		}
	}
	slices.Sort(panels)
	for _, p := range panels {
		f.Tabs = append(f.Tabs, panelNames[p]+" "+fo.Details.Tab[p])
	}
	if sc.Pair != nil {
		f.Tabs = append(f.Tabs, "baseline "+focusKey(sc.Slots, sc.Pair.Left), "pair "+focusKey(sc.Slots, sc.Pair.Right))
	}
	if fo.Details.Attached {
		restore := "-"
		if fo.Details.HasRestore {
			restore = "+" + fo.Details.Restore
		}
		f.Tabs = append(f.Tabs, "attached "+restore)
	}
	if f.Chart == focusFloating && f.Panel == panelNames[state.PanelChart] && len(f.Tabs) == 0 {
		return store.Focus{} // the start's own: a quit that changed nothing writes nothing
	}
	return f
}

// focusCursor is the slot a restored focus puts the cursor on: the chart it
// names if it came back, else Now.
func focusCursor(slots *store.Slots, f store.Focus) int {
	all := slots.All()
	for i := 0; i < slots.AnchoredCount(); i++ {
		if f.Chart != "" && focusKey(slots, all[i]) == f.Chart {
			return i
		}
	}
	return slots.AnchoredCount()
}

// restoreFocus puts back the rest of a focus once the charts are set up: the
// panel, Details' tabs, the comparison's pair, Details attached. What names
// something no longer there is left out; Details comes back attached, never
// as the ring's focus.
func (m Model) restoreFocus(f store.Focus) Model {
	if p, ok := panelNamed(f.Panel); ok && p != state.PanelDetails {
		m.st, _ = state.Step(m.st, state.FocusTo{Panel: p})
	}
	sc := m.sit.Scene()
	cursorBack := sc.Cursor != nil && f.Chart != "" && focusKey(sc.Slots, sc.Cursor) == f.Chart
	var baseline string
	for _, line := range f.Tabs {
		what, value, ok := strings.Cut(line, " ")
		if !ok || value == "" {
			continue
		}
		switch what {
		case "baseline":
			baseline = value
		case "pair":
			if b := m.sit.Scene().Baseline; cursorBack && b != nil && baseline == focusKey(m.sit.Scene().Slots, b) {
				m = m.restorePair(value)
			}
		case "attached":
			restore, has := strings.CutPrefix(value, "+")
			if !has && value != "-" {
				continue
			}
			m.st, _ = state.Step(m.st, state.Attach{On: true, Restore: restore, HasRestore: has})
		default:
			if p, ok := panelNamed(what); ok {
				m.st, _ = state.Step(m.st, state.DetailsTab{Panel: p, Tab: value})
			}
		}
	}
	return m
}

// restorePair chooses the comparison's pair whose right-hand chart is key, by the
// same step `]` takes, once round the tabs at most; none such leaves the
// chart's own tab.
func (m Model) restorePair(key string) Model {
	for range len(m.sit.Scene().Pairs) + 1 {
		sc := m.sit.Scene()
		if sc.Pair != nil && focusKey(sc.Slots, sc.Pair.Right) == key {
			return m
		}
		if len(sc.Pairs) == 0 {
			return m
		}
		m, _ = m.apply(door.ActOf(func(t *door.Act) { t.Sitting(sitting.PairChosen{Step: +1}) }))
	}
	return m.ownTab() // once round and not found
}

// ownTab steps the comparison back to the chart's own tab, by the step `]`
// takes.
func (m Model) ownTab() Model {
	for range len(m.sit.Scene().Pairs) + 1 {
		if m.sit.Scene().Pair == nil {
			break
		}
		m, _ = m.apply(door.ActOf(func(t *door.Act) { t.Sitting(sitting.PairChosen{Step: +1}) }))
	}
	return m
}
