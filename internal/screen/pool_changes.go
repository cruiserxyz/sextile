package screen

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/screen/yesno"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
)

// Charts changed in the charts folder (decision 0057, old ui/copy_open.go
// 148-378): the scan of the session's copies against their pool files, the
// mark on a chart whose pool file casts another chart, and the question that
// takes the new versions.

// poolChange is one copy whose pool file holds other bytes: the version read,
// and what differs in the parsed chart. What is the copy against the pool file
// now (the mark's rule); Outside is the version the copy was taken from
// against the pool file now (the question's rule).
type poolChange struct {
	Copy        store.CopyEntry
	Pool        store.PoolRead
	Title       string
	What        []string // "moment", "place", "name"
	Outside     []string
	Moved       bool // the pool file changed since the copy was taken
	CopyChanged bool // the copy itself was changed in the session
}

// scanned is one scan's answer.
type scanned []poolChange

// differingCopy is a copy the scan found to cast another chart than its pool
// file, judged against the origin it had then.
type differingCopy struct{ file, originSum string }

// scanPoolChanges looks for charts changed in the charts folder, again: a
// pick's landing calls it once the chart it opened stands. The question is
// not asked by it; a scan of the start that has not landed yet still asks.
func (m Model) scanPoolChanges() Model { return m.startDiffs(false) }

// startDiffs starts a scan of the copies against their pool files; the
// newest wins. ask says the question comes with its result.
func (m Model) startDiffs(ask bool) Model {
	h := m.opt.Session
	if h == nil {
		return m
	}
	// A session that holds no copy has nothing to scan: no question runs, so
	// none runs beside the first frame. An older scan still out judged copies
	// the session no longer holds: it is fenced, and nothing is asked.
	if len(h.Session().Copies) == 0 {
		if m.restore.scan != nil {
			m.restore.scan.Fence()
		}
		m.restore.askPending, m.restore.differing, m.restore.scanAsked = false, nil, 0
		return m
	}
	m = m.restoreRows()
	m.restore.askPending = m.restore.askPending || ask
	m.restore.asked++
	m.restore.scanAsked = m.restore.asked
	m.restore.scan.Want(m.restore.asked, func(ctx context.Context) (scanned, error) {
		return scanPool(ctx, h)
	})
	return m
}

// scanPool is every copy whose pool file holds other bytes, and what changed
// in its chart (nothing, for bytes alone); a copy whose chart cannot be
// compared is left out.
func scanPool(ctx context.Context, h *store.SessionHandle) (scanned, error) {
	var out scanned
	for _, ch := range h.PoolChanges() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		title, what, err := question.ChartDifferences(ctx, h.CopyPath(ch.Copy.File), ch.Pool.Bytes, ch.Copy.OriginFile)
		if err != nil {
			continue
		}
		outside := what
		if ch.Moved && ch.OriginPath != "" && ch.CopyChanged {
			if _, o, err := question.ChartDifferences(ctx, ch.OriginPath, ch.Pool.Bytes, ch.Copy.OriginFile); err == nil {
				outside = o
			}
		}
		if !ch.Moved || ch.OriginPath == "" {
			// Nothing changed outside, or the version the copy was taken from
			// is no longer in the session (a restore by hand): no question.
			outside = nil
		}
		out = append(out, poolChange{Copy: ch.Copy, Pool: ch.Pool, Title: title, What: what, Outside: outside, Moved: ch.Moved, CopyChanged: ch.CopyChanged})
	}
	return out, ctx.Err()
}

// onScanned marks the charts that differ and, when the question is owed, asks
// once whether to take the new versions. No is lit.
func (m Model) onScanned(changes scanned) Model {
	m.restore.differing = nil
	for _, ch := range changes {
		if len(ch.What) > 0 {
			m.restore.differing = append(m.restore.differing, differingCopy{file: ch.Copy.File, originSum: ch.Copy.OriginSum})
		}
	}
	if !m.restore.askPending {
		return m
	}
	m.restore.askPending = false
	q, ok := poolQuestion(changes, m.opt.Session, m.style())
	if !ok {
		return m
	}
	m, _ = m.apply(door.ActOf(func(t *door.Act) { t.Push(q) }))
	return m
}

// withDiffers is slots with the mark set on every open chart whose copy the
// newest scan found to differ from its pool file. A copy refreshed since (its
// origin moved on) carries no mark.
func (m Model) withDiffers(slots *store.Slots) *store.Slots {
	h := m.opt.Session
	if slots == nil || h == nil {
		return slots
	}
	for _, s := range slots.All() {
		if s.Floating {
			continue
		}
		cp, held := h.CopyByFile(s.Chart.Source.File)
		s.Chart.Differs = held && slices.Contains(m.restore.differing, differingCopy{file: cp.File, originSum: cp.OriginSum})
	}
	return slots
}

// kindPoolChanged is the question's kind on the statechart.
const kindPoolChanged state.PopupKind = "pool-changed"

// questionPoolChanged is the question of a pool file that changed outside:
// Yes and No, No lit, Esc is No, drawn over what is below it, with the keys
// of the change question; its list scrolls when the charts do not fit.
var questionPoolChanged = func() yesno.Question {
	q := yesno.Table(kindPoolChanged, keys.OwnerChartTitle, keys.VariantTitleConfirm, true,
		[]dialog.Button{{Label: yesno.Yes, Key: "y"}, {Label: yesno.No, Key: "n"}}, 1, 1)
	q.Scrolls = true
	return q
}()

// poolQuestion is the question over the charts that changed outside, false
// when none did.
func poolQuestion(changes scanned, h *store.SessionHandle, cfg Config) (yesno.Question, bool) {
	var asked scanned
	for _, ch := range changes {
		if ch.Moved && len(ch.Outside) > 0 {
			asked = append(asked, ch)
		}
	}
	if len(asked) == 0 {
		return yesno.Question{}, false
	}
	body := func(door.Facts) []string { return poolChangedBody(asked, cfg) }
	answer := func(f door.Facts, took string, t *door.Act) {
		if took != yesno.Yes {
			return
		}
		sit := f.Sitting()
		t.Ask(door.Ask{Key: poolRefreshKey{}, Run: func(ctx context.Context) func(*door.Act) {
			return refreshPool(ctx, h, asked, sit, cfg)
		}})
	}
	return questionPoolChanged.Ask("Charts changed in your charts folder", body, answer), true
}

// whatChanged says what differs, as a person would say it.
func whatChanged(what []string) string {
	words := make([]string, len(what))
	for i, w := range what {
		words[i] = "the " + w
	}
	switch len(words) {
	case 0:
		return ""
	case 1:
		return words[0] + " changed"
	}
	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1] + " changed"
}

// poolChangedBody is the question's words: a first line, one line for each
// changed chart with what changed outside, then what Yes does
// (yesno.Head and yesno.Tail count the fixed lines).
func poolChangedBody(changes scanned, cfg Config) []string {
	lines := []string{"These charts changed in your charts folder after Sextile copied them."}
	for _, ch := range changes {
		line := fmt.Sprintf("%s, %s", logIdent(ch.Title, cfg), whatChanged(ch.Outside))
		if ch.CopyChanged {
			line += ". Your own change to it is replaced"
		}
		lines = append(lines, line)
	}
	return append(lines, "Take the new versions into this session?", "The old versions stay in the session.")
}

// poolRefreshKey names Yes's writer.
type poolRefreshKey struct{}

// refreshPool is Yes: it takes exactly the versions the question listed (the
// old ones to the session's revisions), then reads each open chart's new copy;
// its landing puts what the copy holds into the chart where it stands, its
// selection and marks kept. A pool file that changed again while the question
// was open asks again, and nothing is taken. An error before the commit point
// leaves the session as it was.
func refreshPool(ctx context.Context, h *store.SessionHandle, changes scanned, sit sitting.Sitting, cfg Config) func(*door.Act) {
	vs := make([]store.PoolVersion, len(changes))
	for i, ch := range changes {
		vs[i] = store.PoolVersion{File: ch.Copy.OriginFile, Bytes: ch.Pool.Bytes, Sum: ch.Pool.Sum}
	}
	err := h.Refresh(vs, func(path string) error { return question.CheckStaged(context.Background(), path) })
	var note *store.AfterCommitError
	if errors.As(err, &note) {
		err = nil
	}
	switch {
	case errors.Is(err, store.ErrPoolMoved):
		again, _ := scanPool(ctx, h)
		q, ok := poolQuestion(again, h, cfg)
		return func(t *door.Act) {
			if ok {
				t.Push(q)
			}
		}
	case err != nil:
		return func(t *door.Act) {
			t.SayError(door.GroupChart, "the new versions were not taken, the session is as it was")
		}
	}
	// Each open chart reads its new copy; where the copy's file need not stand
	// yet, the committed bytes are read.
	type read struct {
		c   store.NamedChart
		p   question.PickedChart
		err error
	}
	var reads []read
	slots := sit.Slots()
	for _, ch := range changes {
		src := store.ChartSource{Kind: store.ChartKindFile, File: ch.Copy.File}
		if slots.FindAnchored(store.SessionChart{Source: src}) < 0 {
			continue
		}
		c := store.NamedChart{ID: store.Slugify(strings.TrimSuffix(ch.Copy.OriginFile, filepath.Ext(ch.Copy.OriginFile))), Name: ch.Title, Source: src}
		var p question.PickedChart
		var err error
		if note != nil && !note.Finished {
			p, err = question.ResolvePickedChartBytes(ctx, c.Source.File, ch.Pool.Bytes)
		} else {
			p, err = question.ResolvePickedChartIn(ctx, h.Dir(), c)
		}
		reads = append(reads, read{c: c, p: p, err: err})
	}
	return func(t *door.Act) {
		for _, r := range reads {
			if r.err != nil {
				t.SayError(door.GroupChart, quoted(r.c.Name, cfg)+" was not read again, Astrolog could not read the file")
				continue
			}
			name := r.c.Name
			if r.p.Label.Name != "" {
				name = r.p.Label.Name
			}
			cand := store.SessionChart{ID: r.c.ID, Name: name, When: r.p.When, Place: r.p.Place, Source: r.c.Source, Label: r.p.Label, Record: r.p.Record, Clock: r.p.Clock}
			t.Sitting(sitting.FileRead{File: filepath.Base(r.c.Source.File), Read: r.p, Sitting: sit.ID()})
			t.Sitting(sitting.ChartReplaced{Was: store.SessionChart{Source: r.c.Source}, Chart: cand, Sitting: sit.ID()})
			t.Say(door.GroupSession, changedInItsFile(cand.Name, cfg))
		}
	}
}
