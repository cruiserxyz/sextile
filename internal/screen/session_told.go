package screen

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/store"
)

// toldKind is one kind of what a restore could not stand up as written.
type toldKind int

const (
	toldGone        toldKind = iota // set aside at open: its copy was gone
	toldNotCopied                   // set aside: its file could not be copied
	toldNotRestored                 // left out: it could not stand (an index built by hand)
	toldUnusable                    // left as restored: its read has no usable chart
	toldUnread                      // left as restored: its file did not read
	toldNotInFolder                 // left as restored: its copy is not there to read
	toldShownNew                    // its file changed while closed: the new version is shown
)

// toldChart is one chart a restore says: its title, the charts-folder file it
// came from, and for toldUnusable what it lacks.
type toldChart struct {
	kind  toldKind
	title string
	file  string
	why   string
}

// restoreTold is what a restore says once. While telling, each chart's
// outcome is kept rather than said; when the last copy or read the restore
// owes has answered, one Log group says them all, a heading for each kind and
// a line for each chart by title and file, and the notice counts them. What
// lands after that is said as it lands.
type restoreTold struct {
	telling bool
	// owing are the files whose copy or read the restore still waits for: a
	// set, so two charts of one file wait for one answer.
	owing  []string
	charts []toldChart
}

// owe notes that the restore waits for an answer about file.
func (m Model) owe(file string) Model {
	if m.restore.told.telling && !slices.Contains(m.restore.told.owing, file) {
		m.restore.told.owing = append(slices.Clone(m.restore.told.owing), file)
	}
	return m
}

// paid notes that file's copy or read has answered, and says the restore
// once nothing is owed.
func (m Model) paid(file string) Model {
	if i := slices.Index(m.restore.told.owing, file); i >= 0 {
		m.restore.told.owing = slices.Delete(slices.Clone(m.restore.told.owing), i, i+1)
	}
	return m.tellIfDone()
}

// tell keeps what a restore found about one chart, or says it at once when
// the restore has already been said.
func (m Model) tell(c toldChart) Model {
	if m.restore.told.telling {
		m.restore.told.charts = append(slices.Clone(m.restore.told.charts), c)
		return m
	}
	cfg := m.style()
	switch c.kind {
	case toldNotCopied:
		return m.sayError(door.GroupSession, quoted(c.title, cfg)+" was not restored, its file could not be copied, it is set aside")
	case toldUnusable:
		return m.sayError(door.GroupSession, "one chart was not opened, it has "+c.why)
	case toldUnread:
		return m.say(door.GroupSession, "the file of "+logIdent(c.title, cfg)+" could not be read")
	case toldNotInFolder:
		return m.say(door.GroupSession, logIdent(c.file, cfg)+" is not in the charts folder")
	case toldShownNew:
		return m.say(door.GroupSession, changedInItsFile(c.title, cfg))
	}
	return m.sayError(door.GroupSession, quoted(c.title, cfg)+" was not restored")
}

// tellIfDone says the restore when it is telling and owes nothing more;
// then the session is the one the next start opens (publishLast), and a
// failure to note it is said last, so the notice shows it.
func (m Model) tellIfDone() Model {
	t := m.restore.told
	if !t.telling || len(t.owing) > 0 {
		return m
	}
	m.restore.told = restoreTold{}
	return m.tellGroup(t.charts).publishLast()
}

// tellGroup says the restore's one group: a heading per kind, its charts,
// and the notice counting them; nothing when every chart stood up.
func (m Model) tellGroup(charts []toldChart) Model {
	if len(charts) == 0 {
		return m
	}
	cfg := m.style()
	var words []string
	counts := map[string]int{}
	for _, h := range toldHeadings(charts) {
		failed := h.kind <= toldUnread
		line := func(text string) {
			m.restore.said = append(slices.Clone(m.restore.said), text)
			if failed {
				m = m.sayError(door.GroupSession, text)
			} else {
				m = m.say(door.GroupSession, text)
			}
		}
		line(h.heading())
		for _, c := range h.charts {
			text := "  " + quoted(c.title, cfg)
			if c.file != "" {
				text += ", " + logIdent(c.file, cfg)
			}
			line(text)
		}
		w := h.word()
		if counts[w] == 0 {
			words = append(words, w)
		}
		counts[w] += len(h.charts)
	}
	for i, w := range words {
		words[i] = fmt.Sprintf("%d %s", counts[w], w)
	}
	return m.notify("The session is back, " + strings.Join(words, ", ") + ".")
}

// toldHeading is one heading of the restore's group and its charts.
type toldHeading struct {
	kind   toldKind
	why    string
	charts []toldChart
}

// toldHeadings groups the charts by kind, in the kinds' order, and the
// charts that lack something by what they lack; each in the order found.
func toldHeadings(charts []toldChart) []toldHeading {
	var hs []toldHeading
	for _, c := range charts {
		i := slices.IndexFunc(hs, func(h toldHeading) bool { return h.kind == c.kind && h.why == c.why })
		if i < 0 {
			hs = append(hs, toldHeading{kind: c.kind, why: c.why})
			i = len(hs) - 1
		}
		hs[i].charts = append(hs[i].charts, c)
	}
	slices.SortStableFunc(hs, func(a, b toldHeading) int { return int(a.kind) - int(b.kind) })
	return hs
}

// heading is the line above the charts of one kind.
func (h toldHeading) heading() string {
	one := len(h.charts) == 1
	n := fmt.Sprintf("%d charts", len(h.charts))
	if one {
		n = "one chart"
	}
	pick := func(single, plural string) string {
		if one {
			return n + " " + single
		}
		return n + " " + plural
	}
	switch h.kind {
	case toldGone:
		return pick("is set aside, its copy is gone", "are set aside, their copies are gone")
	case toldNotCopied:
		return pick("is set aside, its file could not be copied", "are set aside, their files could not be copied")
	case toldNotRestored:
		return pick("was not restored", "were not restored")
	case toldUnusable:
		return n + " " + pick("was not opened, it has ", "were not opened, they have ") + h.why
	case toldUnread:
		return pick("is kept as it was, its file could not be read", "are kept as they were, their files could not be read")
	case toldNotInFolder:
		return pick("is not in the charts folder", "are not in the charts folder")
	}
	return pick("changed in its file, the new version is shown", "changed in their files, the new versions are shown")
}

// word is what the notice counts the charts of one heading as.
func (h toldHeading) word() string {
	switch h.kind {
	case toldGone, toldNotCopied:
		return "set aside"
	case toldNotRestored:
		return "not restored"
	case toldUnusable:
		return "not opened"
	case toldUnread, toldNotInFolder:
		return "not read"
	}
	return "with a new version"
}

// toldOf is a remembered chart as the restore names it: its title and the
// charts-folder file it came from.
func (m Model) toldOf(kind toldKind, rec store.SessionChart) toldChart {
	c := toldChart{kind: kind, title: rec.Name}
	if rec.Source.File != "" {
		c.file = filepath.Base(m.originName(rec.Source.File))
	}
	return c
}
