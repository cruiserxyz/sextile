package screen

import (
	"fmt"

	"github.com/cruiserxyz/sextile/internal/screen/features/timeline"
	"github.com/cruiserxyz/sextile/internal/screen/state"
)

// Which `/` line has the keys (0121 § 9 point 3): the statechart's Input
// mode names it, reconciled after every input from what the views keep (the
// Timeline's filter left open, the report's search); the views keep that.

// typingLine is the surface whose line has the keys, "" when none. Under
// CheckRooted it also asks the views and panics on a difference, with both.
func (m Model) typingLine() state.Surface {
	line := state.Surface("")
	if m.st.Mode() == state.Typing {
		line = m.st.Line()
	}
	if CheckRooted {
		if today := m.lineFromViews(); today != line {
			panic(fmt.Sprintf("the line with the keys: the statechart's %q, the views' %q", line, today))
		}
	}
	return line
}

// lineFromViews is the line the views say has the keys: the Timeline's
// filter while the Timeline is active in attached, shown Details, or the
// report's search while it is open.
func (m Model) lineFromViews() state.Surface {
	switch {
	case m.st.Focus().Details.Attached && m.detailsShown() && m.detailsActive() == TabDetailsTimeline && timeline.Typing(m.facts()):
		return timeline.Surface
	case m.detailsSearchOpen():
		return surfaceReport
	}
	return ""
}

// reconcileMode steps SetMode when the line the views say has the keys is not
// the one the statechart names. It runs after every input.
func (m Model) reconcileMode() Model {
	line := m.lineFromViews()
	mode := state.Normal
	switch {
	case line != "":
		mode = state.Typing
	case m.logHasKeys() && m.logOnScreen(), m.consoleHasKeys():
		return m // the Log keeps the keys while it is drawn, the console while open
	}
	if m.st.Mode() != mode || m.st.Line() != line {
		m.st, _ = state.Step(m.st, state.SetMode{Mode: mode, Line: line})
	}
	return m
}
