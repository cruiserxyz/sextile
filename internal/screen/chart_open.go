package screen

import (
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/ask"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
)

// Opening a chart, copied from the old screen (play c4607bad ui/copy_open.go,
// startup_perimeter.go applyChartPicked to refuseAnchor, startup_resolve.go
// resolveChartCmdIn, chart_modal.go openTickedCharts and nextTicked). A chart
// picked from the charts folder is first copied into the session, and only the
// copy is read and opened; the charts folder's file is only read. A chart the
// session holds already is read from the session. The copy is a writer: once
// started it finishes, and its copy stands though the pick was given up. The
// list's read and the chart's read are reads: the newest wins, and Esc in the
// list fences them. A read changes the sitting only by ChartOpened, under the
// sitting it was asked for.

// chartRows are the engine rows of the chart list and the picks, made at the
// first use (withChartRows): the list's read, the copy into the session, the
// read of the picked chart, the title write, and the read of a copy a rename
// starts from (title_form.go).
type chartRows struct {
	load  *ask.Row[uint64, chartsLoaded, tea.Msg]
	copy  *ask.Row[string, chartCopied, tea.Msg]
	read  *ask.Row[chartReadKey, chartRead, tea.Msg]
	title *ask.Row[uint64, titleWritten, tea.Msg]
	seed  *ask.Row[string, renameSeed, tea.Msg]
}

func (m Model) withChartRows() Model {
	if m.charts.load != nil {
		return m
	}
	cfg := func(p ask.Policy, name string) ask.Config {
		return ask.Config{Policy: p, Priority: astrolog.PriorityFocused, Name: name}
	}
	m.charts = chartRows{
		load: ask.NewRow(m.eng, cfg(ask.Hard, "list"), func(l ask.Landing[uint64, chartsLoaded]) tea.Msg { return chartsLoadedMsg{l} }),
		copy: ask.NewRow(m.eng, cfg(ask.Every, "copy"), func(l ask.Landing[string, chartCopied]) tea.Msg { return chartCopiedMsg{l} }),
		read: ask.NewRow(m.eng, cfg(ask.Hard, "pick read"), func(l ask.Landing[chartReadKey, chartRead]) tea.Msg { return chartReadMsg{l} }),
		title: ask.NewRow(m.eng, cfg(ask.Every, "title"), func(l ask.Landing[uint64, titleWritten]) tea.Msg {
			return titleWrittenMsg{l}
		}),
		seed: ask.NewRow(m.eng, cfg(ask.Hard, "rename seed"), func(l ask.Landing[string, renameSeed]) tea.Msg { return renameSeededMsg{l} }),
	}
	return m
}

// chartMsg is an answer of one of the chart rows.
type chartMsg interface{ chartMsg() }

type (
	chartsLoadedMsg struct {
		l ask.Landing[uint64, chartsLoaded]
	}
	chartCopiedMsg struct {
		l ask.Landing[string, chartCopied]
	}
	chartReadMsg struct {
		l ask.Landing[chartReadKey, chartRead]
	}
	titleWrittenMsg struct {
		l ask.Landing[uint64, titleWritten]
	}
	renameSeededMsg struct {
		l ask.Landing[string, renameSeed]
	}
)

func (chartsLoadedMsg) chartMsg() {}
func (chartCopiedMsg) chartMsg()  {}
func (chartReadMsg) chartMsg()    {}
func (titleWrittenMsg) chartMsg() {}
func (renameSeededMsg) chartMsg() {}

// currentOf says whether a chart row's answer landed current: not fenced by
// the quit, nor by a newer want of its row.
func currentOf(msg chartMsg) bool {
	switch msg := msg.(type) {
	case chartsLoadedMsg:
		return msg.l.Current
	case chartCopiedMsg:
		return msg.l.Current
	case chartReadMsg:
		return msg.l.Current
	case titleWrittenMsg:
		return msg.l.Current
	case renameSeededMsg:
		return msg.l.Current
	}
	return false
}

// pickChain is what a pick carries from one step to the next: the list it
// began in, the sitting it opens into, and the ticked charts still to open
// after it, those that open as they are, then those that ask for a title. It
// rides in each step's answer, so it ends when its pick is given up.
type pickChain struct {
	list        uint64
	sitting     uint64
	queue, late []store.NamedChart
}

// chartsLoaded is the charts folder's read for the list of invocation inv.
type chartsLoaded struct {
	inv uint64
	lib question.Library
	err error
}

// chartCopied is a copy taken into the session. note is set when the copy
// stands though a step after its commit point failed.
type chartCopied struct {
	chain pickChain
	chart store.NamedChart // the row picked
	copy  store.CopyEntry
	note  *store.AfterCommitError
}

// chartReadKey is what a read reads: the file in the folder, or the bytes a
// copy committed.
type chartReadKey struct {
	dir, file string
	bytes     bool
}

// chartRead is one read of the picked chart.
type chartRead struct {
	chain  pickChain
	chart  store.NamedChart
	picked question.PickedChart
}

// onChartMsg is an answer of a chart row: the one dispatch the model makes
// for them.
func (m Model) onChartMsg(msg chartMsg) (tea.Model, tea.Cmd) {
	m.readers--
	if m.isQuitting() && !currentOf(msg) {
		// begun before the quit, ended after it: the old screen ended at
		// the key and never saw it (a copy or a title it wrote stays in the
		// session folder, unopened, as there)
		return m.finishQuit()
	}
	switch msg := msg.(type) {
	// The charts folder is scanned again after a listing, a chart read and a
	// title written, as the old screen does (ui/model.go:635-705): what
	// changed there since is asked about.
	case chartsLoadedMsg:
		m = m.onChartsLoaded(msg.l).scanPoolChanges()
	case chartCopiedMsg:
		m = m.onChartCopied(msg.l)
	case chartReadMsg:
		m = m.onChartRead(msg.l)
		if msg.l.Err == nil {
			m = m.scanPoolChanges()
		}
	case titleWrittenMsg:
		m = m.onTitleWritten(msg.l)
		if msg.l.Err == nil {
			m = m.scanPoolChanges()
		}
	case renameSeededMsg:
		m = m.onRenameSeeded(msg.l)
	}
	if m.isQuitting() {
		return m.finishQuit()
	}
	return m.listenOwed()
}

// listenOwed keeps one reader out while the engine owes an answer.
func (m Model) listenOwed() (Model, tea.Cmd) {
	if m.readers == 0 && !m.isQuitting() && m.eng.Pending() > 0 {
		return m.listen()
	}
	return m.keepListening()
}

// sayChart is a Log line of the charts: one line, no closing full stop.
func (m Model) sayChart(line string) Model {
	return m.say(door.GroupChart, closeLine(oneLine(line), ""))
}

// sayChartError is sayChart for a line that says something failed.
func (m Model) sayChartError(line string) Model {
	return m.sayError(door.GroupChart, closeLine(oneLine(line), ""))
}

// act applies t, in this same input.
func (m Model) act(f func(*door.Act)) Model {
	m, _ = m.apply(door.ActOf(f))
	return m
}

// openChartList is ctrl+o: the list opens over the screen with a loading
// line, and the charts folder is read. Before a city is chosen it does
// nothing (blocked).
func (m Model) openChartList() (tea.Model, tea.Cmd) {
	if m, no := m.refused(keys.BindingOpenCharts); no {
		return m, nil
	}
	m = m.withChartRows().act(func(t *door.Act) { t.Push(chartList{}) })
	m = m.loadList(m.st.Popups()[len(m.st.Popups())-1].Invocation)
	return m.listenOwed()
}

// loadList reads the charts folder for the list of invocation inv, at its
// opening and after a rename: a newer read fences an older one. The row of a
// file the session holds a copy of has the copy's title and place (seededRow):
// a rename retitles the copy alone, and the chart picked there is the copy.
func (m Model) loadList(inv uint64) Model {
	h := m.opt.Session
	m.charts.load.Identity(inv, func(ctx context.Context) (chartsLoaded, error) {
		lib, err := question.LoadChartLibraryIn(store.ChartsDir())
		for i, c := range lib.Charts {
			if h == nil {
				break
			}
			if cp, ok := h.CopyOf(filepath.Base(c.Source.File)); ok && c.Source.Kind == store.ChartKindFile {
				lib.Charts[i] = seededRow(ctx, h.Dir(), cp.File, c)
			}
		}
		return chartsLoaded{inv: inv, lib: lib, err: err}, nil
	})
	return m
}

// onChartsLoaded puts the read into its list, while it is open.
func (m Model) onChartsLoaded(l ask.Landing[uint64, chartsLoaded]) Model {
	p, ok := m.chartListAt(l.Value.inv)
	if !ok {
		return m
	}
	return m.setPopup(l.Value.inv, p.withLoad(l.Value.lib, l.Value.err, m.style()).landed(m.height))
}

// chartListAt is the list of invocation inv, while it is open.
func (m Model) chartListAt(inv uint64) (chartList, bool) {
	p, ok := m.popups[inv].(chartList)
	return p, ok
}

// setPopup replaces the value of the open popup inv.
func (m Model) setPopup(inv uint64, p door.Popup) Model {
	return m.install(inv, p)
}

// takeRequest takes what a core popup's key asked of the screen, to run once
// the key's transaction is applied: Enter or ctrl+r in the list, a title
// form's Enter or Esc.
func takeRequest(inv uint64, p door.Popup) (door.Popup, func(Model) Model) {
	switch v := p.(type) {
	case chartList:
		if v.enter {
			v.enter = false
			return v, func(m Model) Model { return m.pickFromList(inv) }
		}
		if v.rename {
			v.rename = false
			return v, func(m Model) Model { return m.renameFromList(inv) }
		}
	case titleForm:
		if do := v.do; do != titleStay {
			v.do = titleStay
			return v, func(m Model) Model { return m.titleRequest(inv, do) }
		}
	}
	return p, nil
}

// chartListClosed is the list closed by Esc: nothing it began opens, and its
// read is no longer wanted. A copy already taken stands.
func (m Model) chartListClosed() Model {
	if m.charts.load == nil {
		return m
	}
	m.charts.load.Fence()
	m.charts.read.Fence()
	m.charts.copy.Fence()
	m.charts.seed.Fence()
	return m.releaseReader()
}

// pickFromList is Enter in the list inv: the ticked charts, or the chart under
// the cursor.
func (m Model) pickFromList(inv uint64) Model {
	p, ok := m.chartListAt(inv)
	if !ok || len(p.Matches) == 0 {
		return m
	}
	ch := pickChain{list: inv, sitting: m.sit.ID()}
	if ticked := p.tickedCharts(); len(ticked) > 0 {
		return m.openTickedCharts(ch, ticked)
	}
	c := p.Matches[p.Cursor]
	if why, refused := p.refused[c.Source.File]; refused {
		// nothing starts; the Log says why, as the list does under the cursor
		return m.sayChartError(quoted(c.Name, m.style()) + " was not opened, " + failureReason(why, pickFallback))
	}
	return m.pickChart(ch, c)
}

// openTickedCharts is Enter with charts ticked: those open, in the order they
// were ticked, and only those. A chart open already is left out without a
// word. The charts that ask for a title wait until the others are open. When
// every ticked chart is open already, the last one ticked is picked as a single
// Enter would.
func (m Model) openTickedCharts(ch pickChain, ticked []store.NamedChart) Model {
	last := ticked[len(ticked)-1]
	if !m.sit.HasCharts() {
		return m.pickChart(ch, last)
	}
	for _, c := range ticked {
		switch {
		case m.chartIsOpen(c):
		case needsTitle(c) && !m.holdsCopyOf(c):
			ch.late = append(ch.late, c)
		default:
			ch.queue = append(ch.queue, c)
		}
	}
	if len(ch.queue)+len(ch.late) == 0 {
		return m.pickChart(ch, last)
	}
	m, _ = m.nextTicked(ch)
	return m
}

// nextTicked starts the next ticked chart still to open: the next that opens
// as it is, then, once none is left, the next that asks for a title. It says
// whether it started one.
func (m Model) nextTicked(ch pickChain) (Model, bool) {
	for len(ch.queue) > 0 {
		c := ch.queue[0]
		ch.queue = ch.queue[1:]
		if m.chartIsOpen(c) {
			continue
		}
		return m.resolvePick(ch, c), true
	}
	for len(ch.late) > 0 {
		c := ch.late[0]
		ch.late = ch.late[1:]
		if m.chartIsOpen(c) {
			continue
		}
		return m.openTitleForm(ch, c, true), true
	}
	return m, false
}

// pickChart is a pick. An untitled chart asks for its title first; skipping
// the form comes back to resolvePick.
func (m Model) pickChart(ch pickChain, c store.NamedChart) Model {
	if !m.sit.HasCharts() {
		return m.closeList(ch)
	}
	if needsTitle(c) && !m.holdsCopyOf(c) {
		return m.openTitleForm(ch, c, false)
	}
	return m.resolvePick(ch, c)
}

func (m Model) closeList(ch pickChain) Model {
	return m.act(func(t *door.Act) { t.Close(ch.list) })
}

// resolvePick starts the pick of c: the copy into the session first for a
// chart of the charts folder, else the read. The list stays open until the
// read is in. A newer pick ends an older one: its copy stands, its read lands
// nowhere.
func (m Model) resolvePick(ch pickChain, c store.NamedChart) Model {
	if !m.sit.HasCharts() {
		return m.closeList(ch)
	}
	m = m.withChartRows()
	m.charts.read.Fence()
	m.charts.copy.Fence()
	if !m.takesCopy(c) {
		return m.readPick(ch, c, m.sessionDirFor(c.Source.File), nil)
	}
	h := m.opt.Session
	m.charts.copy.Want(c.Source.File, func(ctx context.Context) (chartCopied, error) {
		cp, err := h.Admit(filepath.Base(c.Source.File), func(path string) error {
			return question.CheckStaged(ctx, path)
		})
		var note *store.AfterCommitError
		if errors.As(err, &note) {
			err = nil // past the commit point the copy stands
		}
		return chartCopied{chain: ch, chart: c, copy: cp, note: note}, err
	})
	return m
}

// readPick reads c from dir, or from the bytes a copy committed when raw is
// not nil: Astrolog's read gives the chart's moment, its labels and its
// record.
func (m Model) readPick(ch pickChain, c store.NamedChart, dir string, raw []byte) Model {
	m.charts.read.Identity(chartReadKey{dir: dir, file: c.Source.File, bytes: raw != nil}, func(ctx context.Context) (chartRead, error) {
		var p question.PickedChart
		var err error
		if raw != nil {
			p, err = question.ResolvePickedChartBytes(ctx, c.Source.File, raw)
		} else {
			p, err = question.ResolvePickedChartIn(ctx, dir, c)
		}
		return chartRead{chain: ch, chart: c, picked: p}, err
	})
	return m
}

// onChartCopied goes on to read the copy, or says why the chart was not
// opened, and the next ticked chart goes on. A copy whose pick was given up
// stands, and nothing more happens.
func (m Model) onChartCopied(l ask.Landing[string, chartCopied]) Model {
	if !l.Current {
		return m
	}
	v := l.Value
	if l.Err != nil {
		if errors.Is(l.Err, store.ErrPoolUnstable) {
			m = m.sayChartError(quoted(v.chart.Name, m.style()) + " was not opened, its file kept changing while it was read")
		} else {
			m = m.sayChartError("the chart was not opened, " + failureReason(l.Err, pickFallback))
		}
		m, _ = m.nextTicked(v.chain)
		return m
	}
	c := v.chart
	c.Source.File = v.copy.File
	if v.note != nil && !v.note.Finished {
		// The copy's file need not stand yet: the chart is read from the bytes
		// that were committed.
		return m.readPick(v.chain, c, "", v.note.Bytes)
	}
	return m.readPick(v.chain, c, m.opt.Session.Dir(), nil)
}

// onChartRead opens the picked chart now that its moment is known: one file
// is one row, so a chart open already takes the file's record in place, and
// any other is added above Now; the cursor goes to it and the Chart panel
// takes the keyboard. A failed read, or a record that cannot be opened,
// changes nothing but the Log, and the list stays open. Either way the next
// ticked chart goes on.
func (m Model) onChartRead(l ask.Landing[chartReadKey, chartRead]) Model {
	v := l.Value
	if l.Err != nil {
		m = m.sayChartError("the chart was not opened, " + failureReason(l.Err, pickFallback))
		m, _ = m.nextTicked(v.chain)
		return m
	}
	if !m.sit.HasCharts() {
		return m.closeList(v.chain)
	}
	c, p := v.chart, v.picked
	// The casting place is the one the read found for the file as it is now.
	read := p.Place != (location.PlaceInfo{})
	if read {
		c.Place = p.Place
	}
	rec := store.SessionChart{ID: c.ID, Name: c.Name, When: p.When, Place: c.Place, Source: c.Source, Label: p.Label, Record: p.Record, Clock: p.Clock}
	// The title the read found: a file replaced since the listing is named by
	// what it holds now, and one that became untitled by its file name.
	if read && p.Label.Name != "" {
		rec.Name = p.Label.Name
	} else if read {
		base := filepath.Base(m.originName(c.Source.File))
		rec.Name = strings.TrimSuffix(base, filepath.Ext(base))
	}
	if reason := rec.UnusableReason(); reason != "" {
		m = m.sayChartError("the chart was not opened, it has " + reason)
		m, _ = m.nextTicked(v.chain)
		return m
	}
	for _, line := range fileNoteLines(rec.Name, p.Notes) {
		m = m.sayChart(line)
	}
	m = m.act(func(t *door.Act) {
		t.Sitting(sitting.FileRead{File: filepath.Base(c.Source.File), Read: p, Sitting: v.chain.sitting})
		t.Sitting(sitting.ChartOpened{Chart: rec, Sitting: v.chain.sitting})
		t.Close(v.chain.list)
		t.Focus(state.PanelChart)
	})
	m, _ = m.nextTicked(v.chain)
	return m
}

// fileNoteLines says once per kind which of a chart file's own lines Astrolog
// does not get, and what Sextile shows instead.
func fileNoteLines(name string, notes []question.FileNote) []string {
	said := map[question.FileSwitchClass]bool{}
	var out []string
	for _, n := range notes {
		if said[n.Class] || n.Class != question.SwitchLens {
			continue
		}
		said[n.Class] = true
		out = append(out, name+"'s file asks for its own bodies or aspects, yours are shown")
	}
	return out
}

// needsTitle says picking c asks for a title first: a chart file with no
// title or no place label.
func needsTitle(c store.NamedChart) bool {
	return c.Source.Kind == store.ChartKindFile && (c.Untitled || c.PlaceLabel == "")
}

// isCopy says file is a chart file this session holds: the handle decides,
// never the spelling of the name.
func (m Model) isCopy(file string) bool {
	if h := m.opt.Session; h != nil {
		_, ok := h.CopyByFile(file)
		return ok
	}
	return false
}

// takesCopy says a pick of c goes through a copy: this window holds a
// session and the row is a file of the charts folder.
func (m Model) takesCopy(c store.NamedChart) bool {
	return m.opt.Session != nil && c.Source.Kind == store.ChartKindFile && c.Source.File != "" && !m.isCopy(c.Source.File)
}

// sessionDirFor is the folder a chart file is read from: the session's for a
// copy, else the charts folder ("").
func (m Model) sessionDirFor(file string) string {
	if m.isCopy(file) {
		return m.opt.Session.Dir()
	}
	return ""
}

// originName is the file name the astrologer knows a chart by: a copy's
// charts-folder file, any other file's own name.
func (m Model) originName(file string) string {
	if h := m.opt.Session; h != nil {
		if c, ok := h.CopyByFile(file); ok {
			return c.OriginFile
		}
	}
	return file
}

// holdsCopyOf says the session holds a copy of the charts-folder chart c: a
// chart in the session opens as it is, never asked for a title.
func (m Model) holdsCopyOf(c store.NamedChart) bool {
	if h := m.opt.Session; h != nil {
		_, ok := h.CopyOf(filepath.Base(c.Source.File))
		return ok
	}
	return false
}

// chartIsOpen says a chart holds c already. A charts-folder row is open when
// its copy is: an unchanged copy and its file are one chart.
func (m Model) chartIsOpen(c store.NamedChart) bool {
	src := c.Source
	if h := m.opt.Session; h != nil && src.Kind == store.ChartKindFile {
		if cp, ok := h.CopyOf(filepath.Base(src.File)); ok {
			src.File = cp.File
		}
	}
	slots := m.sit.Slots()
	return slots != nil && slots.FindAnchored(store.SessionChart{Source: src}) >= 0
}

// errNoSession is the refusal of a chart write in a window that holds no
// session.
var errNoSession = errors.New("this window no longer holds its session")

// pickFallback is what a chart read that fails for no named cause says.
const pickFallback = "Astrolog could not read the file"

// answerFallback is the reason of a failed cast or report whose error is
// none of failureReason's: the reasons table's last line.
const answerFallback = "Astrolog's answer could not be read"

// failureReason is the clause that follows a chart line's own subject: the
// causes worth naming everywhere, else the site's fallback.
func failureReason(err error, fallback string) string {
	var temp *question.PrivateTempError
	var refused *question.ChartRefused
	var houses *unresolvedHouses
	switch {
	case err == nil:
		return "Astrolog gave no answer"
	case errors.As(err, &refused):
		return refusedLine(refused)
	case errors.As(err, &temp):
		if errors.Is(err, question.ErrHomeNotAbsolute) {
			return "Sextile has no folder for its working files"
		}
		return "Sextile could not make its working folder in " + temp.Dir
	case errors.As(err, &houses):
		return pickFallback
	case errors.Is(err, question.ErrAstrologNotInstalled):
		return "Astrolog was not found"
	case len(warningTexts(err)) > 0 && astrolog.NoDataBody(warningTexts(err)[0]) != "":
		return "Astrolog has no data for " + astrolog.NoDataBody(warningTexts(err)[0]) + " at this date"
	case len(warningTexts(err)) > 0:
		return "Astrolog warned " + strconv.Quote(warningTexts(err)[0])
	case errors.Is(err, question.ErrAstrologCrashed):
		return "Astrolog stopped with an error"
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return "Astrolog took too long"
	}
	return fallback
}

// refusedLineCells is the most of a refused line the screen quotes.
const refusedLineCells = 32

// refusedLine names the line that refused a chart file and what Astrolog makes
// of it, or why Sextile does not hand it over.
func refusedLine(r *question.ChartRefused) string {
	switch {
	case r.Line > 0:
	case r.Unreadable:
		return "Astrolog cannot read its file"
	case r.Reads != "":
		return "Astrolog reads " + r.Reads + " in its file, Sextile would not"
	default:
		return "its file is empty"
	}
	line := "line " + strconv.Itoa(r.Line)
	if r.Long {
		return line + " holds a title or place longer than Astrolog can read"
	}
	text := strings.Join(strings.Fields(strings.ToValidUTF8(r.Text, "?")), " ")
	line += ", “" + ansi.Truncate(text, refusedLineCells, "…") + "”: "
	switch {
	case r.Asks != "":
		return line + "it asks for " + r.Asks
	case r.Unreadable:
		return line + "Astrolog cannot read it"
	case r.Reads != "":
		return line + "Astrolog reads " + r.Reads + " here, Sextile would not"
	}
	if !strings.ContainsAny(r.Switch[:min(1, len(r.Switch))], "-=_:/@") {
		return line + "that is not a line of a chart" // ordinary text
	}
	return line + "Sextile does not pass " + strings.ToValidUTF8(r.Switch, "?") + " to Astrolog"
}

// warningTexts are the warning lines of a refused Astrolog call, without
// terminal sequences or control bytes, empty ones dropped.
func warningTexts(err error) []string {
	var out []string
	for _, l := range question.AstrologWarnings(err) {
		l = strings.Map(func(r rune) rune {
			if r < 0x20 || r == 0x7f {
				return -1
			}
			return r
		}, ansi.Strip(l))
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}
