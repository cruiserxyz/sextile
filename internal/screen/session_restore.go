package screen

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/screen/ask"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/features/choosers"
	"github.com/cruiserxyz/sextile/internal/settings"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/term"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// The restore puts the last quit's charts back: the core
// builds the charts, their selections and marks from the session and hands
// them to the sitting whole, the cursor on Now. A chart that cannot stand is
// dropped alone and the rest come back in order. Once the first chart is
// asked, each restored chart file is read again: a slot that names a pool
// file is copied into the session first, and a
// copy is read to see whether it changed while Sextile was closed.

// restoreState is the core's part of the restore and of the changed-charts
// scan: its engine rows, the scan's sticky question, the charts found to
// differ from their pool files, and the pool names copies replaced.
type restoreState struct {
	admits *ask.Row[string, admitted, tea.Msg]
	reads  []fileRow
	scan   *ask.Row[uint64, scanned, tea.Msg]
	// asked numbers the reads and the scans, so each want is its own run.
	asked uint64
	// scanAsked is the scan whose answer counts, 0 for none: an answer already
	// taken when a newer scan was asked, or when the last copy went, is not it.
	scanAsked uint64
	// askPending says the next scan that lands asks the question: it sticks
	// until a current scan has asked, so a newer scan never takes the start's
	// question away.
	askPending bool
	// told is what the restore says once (session_told.go); said is the
	// group it said, for Details' Session tab.
	told restoreTold
	said []string
	// differing is the scan's answer: each copy whose pool file casts
	// another chart, with the origin checksum it was judged against.
	differing []differingCopy
}

// fileRow is the reads of one chart file: the newest wins.
type fileRow struct {
	file string
	row  *ask.Row[uint64, rechecked, tea.Msg]
}

// sessionMsg is a message of the restore's and the scan's rows.
type sessionMsg interface{ sessionMsg() }

type (
	admittedMsg  struct{ l ask.Landing[string, admitted] }
	recheckedMsg struct {
		l ask.Landing[uint64, rechecked]
	}
	scannedMsg struct{ l ask.Landing[uint64, scanned] }
)

func (admittedMsg) sessionMsg()  {}
func (recheckedMsg) sessionMsg() {}
func (scannedMsg) sessionMsg()   {}

// onSessionMsg lands one answer of the restore's or the scan's rows.
func (m Model) onSessionMsg(msg sessionMsg) (tea.Model, tea.Cmd) {
	m.readers--
	switch msg := msg.(type) {
	case admittedMsg:
		// Applied after the quit too: the store holds the copy already, and
		// the session the quit writes names it.
		m = m.onAdmitted(msg.l.Value).paid(msg.l.Value.rec.Source.File)
	case recheckedMsg:
		if msg.l.Current {
			r := msg.l.Value
			m = m.onRechecked(r)
			m = m.paid(r.rec.Source.File)
			if _, held := m.opt.Session.CopyByFile(r.row.Source.File); r.found && held {
				// The chart this read changed or confirmed: a scan that began
				// before it may have judged the old content.
				m = m.startDiffs(false)
			}
		}
	case scannedMsg:
		if msg.l.Current && msg.l.Err == nil && msg.l.Attempt.Question == m.restore.scanAsked {
			m = m.onScanned(msg.l.Value)
		}
	}
	if m.isQuitting() {
		return m.finishQuit()
	}
	return m.keepListening()
}

// restoreSession is the charts the session names put on slots, which holds Now
// alone: every chart that can stand, in order, then the selections and marks
// as they were written. It returns the restored chart files that owe a read
// and the marks, as the sitting actions that set them once the charts are set
// up.
// The store refuses an index with a chart that cannot stand or more selections
// than are allowed, so through it both lines are said only of a session built
// by hand.
func (m Model) restoreSession(slots *store.Slots, sess store.Session) (Model, []store.SessionChart, []sitting.BodyMarked) {
	var owed []store.SessionChart
	m.restore.told = restoreTold{telling: true}
	if h := m.opt.Session; h != nil {
		for _, entry := range h.SetAsideAtOpen() {
			m = m.tell(m.toldOf(toldGone, entry.Chart))
		}
	}
	for _, entry := range sess.Slots {
		if !addable(entry) {
			m = m.tell(m.toldOf(toldNotRestored, entry.Chart))
			continue
		}
		rec := entry.Chart
		if err := slots.AddAnchored(rec, rec.When, rec.Place); err != nil {
			m = m.tell(m.toldOf(toldNotRestored, rec))
			continue
		}
		if rec.Source.Kind == store.ChartKindFile && rec.Source.File != "" {
			owed = append(owed, rec)
		}
	}
	m, marks := m.applySessionSelections(slots, sess)
	return m, owed, marks
}

// addable reports whether a remembered chart can come back: it could stand on
// its own, and its place carries a time zone or it is a chart file, cast from
// the file.
func addable(e store.SessionSlot) bool {
	return e.Usable && (e.Chart.Place.HasTimezone() || e.Chart.Source.Kind == store.ChartKindFile)
}

// applySessionSelections marks what the session marked: every selection
// cleared, then set as written, at most store.MaxSelectedSlots; the count
// turned off, the reader's included, is one line. Marks of a dropped chart go
// with it. Now with no chart beside it comes back unselected.
func (m Model) applySessionSelections(slots *store.Slots, sess store.Session) (Model, []sitting.BodyMarked) {
	floating := len(slots.All()) - 1
	for i := 0; i <= floating; i++ {
		slots.SetSlotSelected(i, false)
	}
	refused := sess.DroppedSelections
	var said []string // kept names already said in this restore
	var marks []sitting.BodyMarked
	apply := func(i int, selected bool, names []string) {
		if selected && !slots.SetSlotSelected(i, true) {
			refused++
		}
		var more []sitting.BodyMarked
		m, more = m.selectObjects(slots, i, names, &said)
		marks = append(marks, more...)
	}
	i := 0
	for _, entry := range sess.Slots {
		if !addable(entry) || i >= slots.AnchoredCount() {
			continue
		}
		apply(i, entry.Selected, entry.Bodies)
		i++
	}
	apply(floating, sess.FloatingSelected && slots.AnchoredCount() > 0, sess.FloatingBodies)
	if refused > 0 {
		m = m.sayError(door.GroupChart, fmt.Sprintf("%d of the selections were not kept, six charts at most can be selected", refused))
	}
	return m, marks
}

// selectObjects is the marks chart i's names set, one action a name: a mark
// carries its state, so a name the file carries twice marks once. A name that
// resolves to no object is kept on the chart verbatim, written back by the
// next quit, and said once.
func (m Model) selectObjects(slots *store.Slots, i int, names []string, said *[]string) (Model, []sitting.BodyMarked) {
	var marks []sitting.BodyMarked
	for _, name := range names {
		o, ok := m.resolveMarkName(name)
		if !ok {
			if !slices.Contains(*said, name) {
				m = m.say(door.GroupBodies, name+" is not known to this Astrolog, the session keeps its name")
				*said = append(*said, name)
			}
			slots.KeepMark(i, name)
			continue
		}
		marks = append(marks, sitting.BodyMarked{Index: i, Object: o, Marked: true})
	}
	return m, marks
}

// resolveMarkName is the object a session name stands for in this Astrolog's
// registry: the registry's own name, else the 0.1.2 wire name's alias.
func (m Model) resolveMarkName(name string) (aspect.Object, bool) {
	reg := m.lens.Registry
	if o, ok := reg.ByName(name); ok {
		return o, true
	}
	if legacy, ok := aspect.LegacyName(name); ok {
		return reg.ByName(legacy)
	}
	return aspect.Object{}, false
}

// restoreRows are the restore's and the scan's engine rows, made once.
func (m Model) restoreRows() Model {
	if m.restore.admits != nil {
		return m
	}
	m.restore.admits = ask.NewRow(m.eng, ask.Config{Policy: ask.Every, Priority: astrolog.PriorityFocused, Name: "admit"},
		func(l ask.Landing[string, admitted]) tea.Msg { return admittedMsg{l} })
	m.restore.scan = ask.NewRow(m.eng, ask.Config{Policy: ask.Hard, Priority: astrolog.PriorityFocused, Name: "scan"},
		func(l ask.Landing[uint64, scanned]) tea.Msg { return scannedMsg{l} })
	return m
}

// askRestore asks what the restored charts owe, with the first frame, in the
// old order: the scan, then a copy of each slot that names a pool file, or a
// read of each copy.
func (m Model) askRestore(owed []store.SessionChart) Model {
	h := m.opt.Session
	if h == nil {
		return m.tellIfDone()
	}
	m = m.startDiffs(true)
	for _, rec := range owed {
		if _, ok := h.CopyByFile(rec.Source.File); ok {
			m = m.recheck(rec)
			continue
		}
		m = m.admit(rec)
	}
	return m.tellIfDone()
}

// admitted is a pool chart's copy taken at restore.
type admitted struct {
	rec  store.SessionChart
	sit  uint64
	copy store.CopyEntry
	err  error
}

// admit takes the copy of the pool chart a restored slot names (a writer).
func (m Model) admit(rec store.SessionChart) Model {
	m = m.owe(rec.Source.File).restoreRows()
	h, sit := m.opt.Session, m.sit.ID()
	m.restore.admits.Want(rec.Source.File, func(context.Context) (admitted, error) {
		cp, err := h.Admit(filepath.Base(rec.Source.File), func(path string) error {
			return question.CheckStaged(context.Background(), path)
		})
		var note *store.AfterCommitError
		if errors.As(err, &note) {
			err = nil // the copy is in the session; the store finishes the rest
		}
		return admitted{rec: rec, sit: sit, copy: cp, err: err}, nil
	})
	return m
}

// onAdmitted points the restored chart at its copy and reads it. A chart that
// could not be copied is taken out, with one line; the pool file is untouched.
func (m Model) onAdmitted(a admitted) Model {
	idx, slot := m.chartHolding(a.rec)
	if idx < 0 || a.sit != m.sit.ID() || !holdsSnapshot(slot, a.rec) {
		return m
	}
	if a.err != nil {
		m = m.putAside(m.savedEntry(a.rec))
		// The cursor on the chart set aside goes to Now, as for a chart not back.
		onIt, now := m.sit.Cursor() == idx, m.sit.Slots().AnchoredCount()-1
		m, _ = m.apply(door.ActOf(func(t *door.Act) {
			t.Sitting(sitting.ChartRemoved{Index: idx, Chart: slot.Chart, Sitting: a.sit})
			if onIt {
				t.Sitting(sitting.CursorTo{Index: now})
			}
		}))
		m = m.tell(m.toldOf(toldNotCopied, a.rec))
		if onIt {
			m = m.ownTab()
		}
		return m.startDiffs(false)
	}
	moved := slot.Chart
	moved.Source.File = a.copy.File
	m, _ = m.apply(door.ActOf(func(t *door.Act) {
		t.Sitting(sitting.ChartReplaced{Was: slot.Chart, Chart: moved, Sitting: a.sit})
		t.Sitting(sitting.FramesRekeyed{From: filepath.Base(a.rec.Source.File), To: a.copy.File})
	}))
	rec := a.rec
	rec.Source.File = a.copy.File
	return m.recheck(rec)
}

// rechecked is the read of a restored copy: the row it yields today and what
// the read says.
type rechecked struct {
	rec   store.SessionChart
	sit   uint64
	row   store.NamedChart
	found bool
	read  question.PickedChart
	err   error
}

// recheck reads a restored copy from the session folder, never the pool; the
// row it answers with is the one the session remembers.
func (m Model) recheck(rec store.SessionChart) Model {
	h, sit := m.opt.Session, m.sit.ID()
	if h == nil {
		return m
	}
	m = m.owe(rec.Source.File)
	cp, _ := h.CopyByFile(rec.Source.File)
	dir, origin := h.Dir(), cp.OriginFile
	m, row := m.fileRow(rec.Source.File)
	m.restore.asked++
	row.Want(m.restore.asked, func(ctx context.Context) (rechecked, error) {
		r := store.NamedChart{ID: rec.ID, Name: rec.Name, Place: rec.Place, Source: rec.Source}
		p, err := question.ResolvePickedChartIn(ctx, dir, r)
		if errors.Is(err, fs.ErrNotExist) {
			return rechecked{rec: rec, sit: sit}, nil
		}
		if errors.Is(err, context.Canceled) {
			return rechecked{}, err
		}
		return rechecked{rec: rec, sit: sit, row: rowOfRead(r, p, origin), found: true, read: p, err: err}, nil
	})
	return m
}

// fileRow is the reads' row of file, made at its first read.
func (m Model) fileRow(file string) (Model, *ask.Row[uint64, rechecked, tea.Msg]) {
	if i := slices.IndexFunc(m.restore.reads, func(r fileRow) bool { return r.file == file }); i >= 0 {
		return m, m.restore.reads[i].row
	}
	row := ask.NewRow(m.eng, ask.Config{Policy: ask.Hard, Priority: astrolog.PriorityFocused, Name: "read " + m.restoredName(file)},
		func(l ask.Landing[uint64, rechecked]) tea.Msg { return recheckedMsg{l} })
	m.restore.reads = append(slices.Clone(m.restore.reads), fileRow{file: file, row: row})
	return m, row
}

// restoredName names a restored chart's read row by what does not change
// from one run to the next: the charts-folder file its copy was taken from
// (a copy's own name is random), else the file itself.
func (m Model) restoredName(file string) string {
	if m.opt.Session != nil {
		if c, ok := m.opt.Session.CopyByFile(file); ok {
			return c.OriginFile
		}
	}
	return file
}

// rowOfRead is the row corrected to the read made of it: the read's title and
// place replace the row's. An untitled read is named by the stem of the pool
// file the copy was taken from.
func rowOfRead(row store.NamedChart, p question.PickedChart, stemFile string) store.NamedChart {
	if p.Record == "" {
		return row
	}
	row.Place = p.Place
	if p.Label.Name != "" {
		row.Name, row.Untitled = p.Label.Name, false
		return row
	}
	if !row.Untitled {
		base := filepath.Base(stemFile)
		row.Name = strings.TrimSuffix(base, filepath.Ext(base))
	}
	row.Untitled = true
	return row
}

// onRechecked decides what the read of a restored copy means. The copy is the
// session's own file, so whatever it holds is the chart: a read to the same
// moment, name and place only brings what a restore lacks (the report's name
// and place, the record, the clock) and says nothing; any other is shown new,
// in the chart's place, its selection and marks kept. A read that cannot
// conclude keeps the chart as restored and says why. A chart changed since the
// read was asked (by the operator) outranks it.
func (m Model) onRechecked(r rechecked) Model {
	idx, slot := m.chartHolding(r.rec)
	if idx < 0 || r.sit != m.sit.ID() || !holdsSnapshot(slot, r.rec) {
		return m
	}
	switch {
	case r.err != nil:
		m, _ = m.apply(door.ActOf(func(t *door.Act) {
			t.Sitting(sitting.FileUnreadable{File: filepath.Base(r.rec.Source.File), Why: r.err.Error(), Sitting: r.sit})
		}))
		return m.tell(m.toldOf(toldUnread, r.rec))
	case !r.found:
		return m.tell(m.toldOf(toldNotInFolder, r.rec))
	}
	cand := store.SessionChart{
		ID: r.row.ID, Name: r.row.Name, When: r.read.When, Place: r.row.Place, Source: r.row.Source,
		Label: r.read.Label, Record: r.read.Record, Clock: r.read.Clock,
	}
	if reason := cand.UnusableReason(); reason != "" {
		c := m.toldOf(toldUnusable, r.rec)
		c.why = reason
		return m.tell(c)
	}
	read := sitting.FileRead{File: filepath.Base(r.rec.Source.File), Read: r.read, Sitting: r.sit}
	if sitting.SameRemembered(r.rec.When, cand.When) && cand.Name == r.rec.Name && cand.Place == r.rec.Place {
		adopted := slot.Chart
		adopted.Label, adopted.Record, adopted.Clock = cand.Label, cand.Record, cand.Clock
		adopted.Place, adopted.When = cand.Place, cand.When
		m, _ = m.apply(door.ActOf(func(t *door.Act) {
			t.Sitting(read)
			t.Sitting(sitting.ChartReplaced{Was: slot.Chart, Chart: adopted, Sitting: r.sit})
		}))
		return m
	}
	m, _ = m.apply(door.ActOf(func(t *door.Act) {
		t.Sitting(read)
		t.Sitting(sitting.ChartReplaced{Was: slot.Chart, Chart: cand, Sitting: r.sit})
	}))
	c := m.toldOf(toldShownNew, r.rec)
	c.title = cand.Name
	return m.tell(c)
}

// holdsSnapshot reports whether a slot holds exactly the chart record a
// restore made it from.
func holdsSnapshot(slot *store.Slot, rec store.SessionChart) bool {
	c := slot.Chart
	return c.Name == rec.Name && c.ID == rec.ID && c.Source == rec.Source &&
		slot.Time.Equal(rec.When) && slot.Location == rec.Place
}

// chartHolding is the index and a copy of the open chart holding exactly the
// remembered record, or -1: found by value in the sitting now, so of two
// charts of one file the answer goes to its own.
func (m Model) chartHolding(remembered store.SessionChart) (int, *store.Slot) {
	slots := m.sit.Slots()
	if slots == nil {
		return -1, nil
	}
	all := slots.All()
	for i := 0; i < slots.AnchoredCount(); i++ {
		if holdsSnapshot(all[i], remembered) {
			return i, all[i]
		}
	}
	return -1, nil
}

// logIdentWidth is how many cells a chart name or file name may spend on a
// Log line, as the old screen cut them; a line longer than its row carries on
// below (renderPanelLine).
const logIdentWidth = 24

// logIdent cuts a chart name or file name to logIdentWidth cells, marking
// the cut.
func logIdent(s string, cfg Config) string {
	return term.CutRight(s, logIdentWidth, cfg)
}

// changedInItsFile is the line for a chart whose file changed while it was
// closed.
func changedInItsFile(name string, cfg Config) string {
	return logIdent(name, cfg) + " changed in its file, the new version is shown"
}

// quoted sets a chart's title off in curly quotation marks, cut to the
// Log's width, so a straight quote or a colon inside a title stays the title's.
func quoted(title string, cfg Config) string {
	return "“" + logIdent(title, cfg) + "”"
}

// sessionToWrite is the session a quit writes: the handle's session now with
// the sitting on it (sitting.ToWrite) and where the screen stands.
func (m Model) sessionToWrite() store.Session {
	s := m.sit.ToWrite(m.opt.Session.Session())
	s.Focus = m.focusToWrite()
	return s
}

// putAside sets aside a chart this restore could not stand up: the session
// keeps it, written back by every write, never shown as a chart. A chart the
// session cannot hold is said, as before.
func (m Model) putAside(entry store.SessionSlot) Model {
	if h := m.opt.Session; h != nil {
		if err := h.PutAside(entry); err != nil {
			return m.sayError(door.GroupSession, logIdent(entry.Chart.Name, m.style())+" could not be set aside, "+err.Error())
		}
	}
	return m
}

// savedEntry is the session's entry of a restored chart, its selection and
// marks as written; a chart no longer among them is its record alone. Of
// entries for one chart, one already set aside is passed over, so twins are
// set aside one each.
func (m Model) savedEntry(rec store.SessionChart) store.SessionSlot {
	s := m.opt.Session.Session()
	aside := slices.Clone(s.Aside)
	for _, e := range s.Slots {
		c := e.Chart
		if c.Source != rec.Source || c.ID != rec.ID || !c.When.Equal(rec.When) || c.Name != rec.Name {
			continue
		}
		if i := slices.IndexFunc(aside, func(a store.SessionSlot) bool { return reflect.DeepEqual(a, e) }); i >= 0 {
			aside = slices.Delete(aside, i, i+1)
			continue
		}
		return e
	}
	return store.SessionSlot{Chart: rec, Usable: true}
}

// writeSitting writes the session with sit on it through h, the store's one
// transaction: the choosers' write at Enter. Nothing is written for a window
// that holds no session.
func writeSitting(h *store.SessionHandle, sit sitting.Sitting) error {
	if h == nil {
		return nil
	}
	return h.Write(sit.ToWrite(h.Session()))
}

// fileDefaults is up with the aspects and bodies the settings file's
// `[chart]` sets as the defaults, and as what the lens counts and draws until
// the session chooses (decision 0071).
func (m Model) fileDefaults(up sitting.ChartsSetUp) (Model, sitting.ChartsSetUp) {
	m, d := m.defaultsOf(m.held, up.Lens)
	if d.aspects {
		up.Defaults.Aspects, up.Lens.Aspects = d.Aspects, d.Aspects
	}
	if d.bodies {
		up.Defaults.Bodies, up.Lens.Objects = d.Bodies, d.Bodies
	}
	return m, up
}

// fileSets is the aspects and bodies a settings file sets as the defaults,
// and whether it sets each one that can be used.
type fileSets struct {
	sitting.Defaults
	aspects, bodies bool
}

// defaultsOf reads the aspects and bodies s sets as the defaults through
// Astrolog's registries in lens, as the session's lines are read: a name this
// Astrolog does not know, or two entries share, or that it cannot count or
// draw, is skipped and said once, and is not kept for the file. Where s sets
// none, or none of its names can be used, there is none: Astrolog's own stay.
// The start and a default changed in the settings popup both read it.
func (m Model) defaultsOf(s settings.Settings, lens question.Lens) (Model, fileSets) {
	var out fileSets
	var said []string
	skip := func(name, why string) {
		if !slices.Contains(said, name) {
			m = m.say(door.GroupSettings, name+" "+why+", the settings file's list skips it")
			said = append(said, name)
		}
	}
	if names, ok := s.Aspects(); ok {
		rows := lens.AspectRegistry.Rows()
		policy := recipe.AspectPolicy{Explicit: true, Indices: []int{}}
		for _, name := range names {
			i := slices.IndexFunc(rows, func(r aspect.RegistryAspect) bool { return r.Kind.Name == name })
			switch {
			case i < 0:
				skip(name, "is not known to this Astrolog")
			case sitting.AspectsNamed(lens.AspectRegistry, name) > 1:
				skip(name, "names two aspects in this Astrolog")
			case rows[i].CountsAnything():
				policy.Indices = append(policy.Indices, rows[i].Kind.Index)
			}
		}
		if len(names) == 0 || len(policy.Indices) > 0 {
			out.Aspects, out.aspects = policy, true
		}
	}
	if names, ok := s.Bodies(); ok {
		absent := astrolog.CurrentAvailability()
		var nums []int
		for _, name := range names {
			o, known := lens.Registry.ByName(name)
			switch {
			case !known:
				skip(name, "is not known to this Astrolog")
			case sitting.ObjectsNamed(lens.Registry, name) > 1:
				skip(name, "names two bodies in this Astrolog")
			case !absent.IsAbsent(o.Number):
				nums = append(nums, o.Number)
			}
		}
		if len(nums) > 0 {
			out.Bodies, out.bodies = recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: nums, Nodes: lens.Objects.Nodes}, true
		}
	}
	return m, out
}

// restoreChoices is up with what the session chose: its frame records; its
// `drawn:` set as the lens's bodies; its `aspects:` as the lens's aspects; its
// view. A name this Astrolog does not list, or one it cannot draw or count
// (no ephemeris file, no orb), is kept for the next write; one it does not
// list is said once. A name two bodies or two aspects share selects neither:
// it is kept, and said once. A `drawn:` that leaves no body to draw is no choice: the
// default bodies, said. A session with no line changes nothing.
func (m Model) restoreChoices(up sitting.ChartsSetUp, sess store.Session) (Model, sitting.ChartsSetUp) {
	up.Frames, up.View = sess.Frames, sess.View
	up.AspectsOwn = sess.Aspects != nil
	var said []string
	unknown := func(name string) {
		if !slices.Contains(said, name) {
			m = m.say(door.GroupBodies, name+" is not known to this Astrolog, the session keeps its name")
			said = append(said, name)
		}
	}
	shared := func(name, what string) {
		if !slices.Contains(said, name) {
			m = m.say(door.GroupBodies, name+" names two "+what+" in this Astrolog, the session keeps its name")
			said = append(said, name)
		}
	}
	if sess.Drawn != nil {
		absent := astrolog.CurrentAvailability()
		var nums []int
		for _, name := range sess.Drawn {
			o, ok := up.Lens.Registry.ByName(name)
			switch {
			case sitting.ObjectsNamed(up.Lens.Registry, name) > 1:
				up.DrawnKept = append(up.DrawnKept, name)
				shared(name, "bodies")
			case !ok:
				up.DrawnKept = append(up.DrawnKept, name)
				unknown(name)
			case absent.IsAbsent(o.Number):
				up.DrawnKept = append(up.DrawnKept, name)
			default:
				nums = append(nums, o.Number)
			}
		}
		policy := recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: nums, Nodes: up.Lens.Objects.Nodes}
		up.BodiesOwn = len(nums) > 0 || len(up.DrawnKept) > 0
		if len(nums) == 0 {
			policy = up.Defaults.BodiesOrBuiltIn()
			policy.Nodes = up.Lens.Objects.Nodes
			up.BodiesDefaulted = len(up.DrawnKept) > 0
			if len(up.DrawnKept) == 0 {
				m = m.say(door.GroupBodies, choosers.NoBodiesChosen)
			} else {
				m = m.say(door.GroupBodies, "the bodies of the last session can't be drawn here, the usual ones are shown")
			}
		}
		up.Lens.Objects = policy
	}
	if sess.Aspects != nil {
		rows := up.Lens.AspectRegistry.Rows()
		policy := recipe.AspectPolicy{Explicit: true, Indices: []int{}}
		for _, name := range sess.Aspects {
			i := slices.IndexFunc(rows, func(r aspect.RegistryAspect) bool { return r.Kind.Name == name })
			switch {
			case i < 0:
				up.AspectsKept = append(up.AspectsKept, name)
				unknown(name)
			case sitting.AspectsNamed(up.Lens.AspectRegistry, name) > 1:
				up.AspectsKept = append(up.AspectsKept, name)
				shared(name, "aspects")
			case !rows[i].CountsAnything():
				up.AspectsKept = append(up.AspectsKept, name)
			default:
				policy.Indices = append(policy.Indices, rows[i].Kind.Index)
			}
		}
		up.Lens.Aspects = policy
	}
	return m, up
}
