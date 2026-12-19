package screen

import (
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/store"
)

// writeLast is the write publishLast makes, which a test may replace.
var writeLast = store.WriteLast

// publishLast makes the open session the one the next start opens, once its
// restore has answered (sextile-control workbench/sprints/sessions.md § 8
// item 6): at a plain start, after a switch and after a fallback alike. It
// writes only a change: with no `last` the start opens scratch, so scratch
// alone never writes one. A failure is said in the Log, the Session tab and
// the notice; the session itself is unharmed.
func (m Model) publishLast() Model {
	h := m.opt.Session
	if h == nil {
		return m
	}
	id := h.Identity()
	was, err := store.ReadLast()
	if err == nil && (was == id || was == "" && id == store.ScratchIdentity) {
		return m
	}
	if err := writeLast(id); err != nil {
		text := "The next start may not open this session: " + cleanControls(rootCause(err).Error()) + "."
		m.restore.said = append(m.restore.said[:len(m.restore.said):len(m.restore.said)], text)
		return m.sayError(door.GroupSession, text).notify(text)
	}
	return m
}
