package screen

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/cruiserxyz/sextile/internal/screen/door"
)

// keptLine is the Log's line for a session index something else wrote, which
// Sextile's write replaced and kept in .revisions (decision 0115).
const keptLine = "Session: the session was changed by something else. Sextile's version was saved, the other one kept in .revisions."

// sayKept says keptLine once for each index the session kept and the Log has
// not said: those kept by this window's writes, and at the first input those
// kept at an earlier quit. A write at this window's own quit is said at the
// next start, where the Log is seen. The names are marked said by the command
// it returns, off the input, which a write holding the session would hold up.
func (m Model) sayKept() (Model, tea.Cmd) {
	h := m.opt.Session
	if m.isEnded() || h == nil {
		return m, nil
	}
	names := h.Unseen()
	if len(names) == 0 {
		return m, nil
	}
	for range names {
		m = m.say(door.GroupSession, keptLine)
	}
	h.Said(names)
	// A name that cannot be marked keeps .new on disk and is said again at the
	// next start.
	return m, func() tea.Msg { _ = h.Seen(names); return nil }
}
