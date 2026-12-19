package screen

import (
	"context"
	"fmt"
	"github.com/cruiserxyz/sextile/internal/ui/drawn"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/astrologstyle"
	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/ask"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/settings"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
	"github.com/cruiserxyz/sextile/internal/ui/pane"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
	"github.com/cruiserxyz/sextile/internal/ui/term"
	"github.com/cruiserxyz/sextile/internal/ui/window"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// Options is what the screen is started with.
type Options struct {
	Config Config
	// Session is the open session, its lock already held; nil for none.
	Session *store.SessionHandle
	// Settings are the settings in force, read by main before the start
	// (settings.Read); the zero value is every setting built in.
	Settings settings.Settings
	// Flags are the start's flags, which the settings popup shows as "a flag"
	// (settings.Flags); the zero value is none given.
	Flags settings.Flags
	// Now is the clock.
	Now func() time.Time
	// Wait is how long timers wait, nil for a real timer. The judge, which
	// holds the clock still, ends the wait at once.
	Wait func(time.Duration) <-chan time.Time
	// Unlisted are features no key reaches (decision 0033), handed in by their
	// own tests only; the listed ones are in features.go. One named as a
	// listed one takes its place.
	Unlisted []door.Feature
	// NoLane says the speed lane asks nothing (the station probe, the Moon's
	// void): a test whose count of asks is the chart text's alone, or whose
	// frames are made by hand, as the old screen's tests had neither.
	NoLane bool
	// AskRunner starts the ask engine's work; nil is goroutines and timers.
	// The judge hands in its own, to decide what runs when (decision 0045).
	AskRunner ask.Runner
	// Provenance keeps, for each frame drawn, every astrological value drawn
	// whole with the command it was read from (Drawn): the judge's provenance
	// check. Nothing else reads it.
	Provenance bool
	// Reports reads a Details report, its text and the same text in
	// Astrolog's colours; nil is Astrolog (question.ComputeRawReport).
	Reports func(ctx context.Context, when time.Time, place location.PlaceInfo, lens question.Lens, req question.RawReportRequest) (report astrologstyle.Report, command string, err error)
	// Clipboard takes what Copy copies; nil is the terminal's clipboard on the
	// standard output (toClipboard).
	Clipboard func(text string) error
	// SwitchRefused is why the session a switch chose could not be opened, so
	// this one was opened again; the screen says it as it starts.
	SwitchRefused error
	// StartNote is what the start says about a session it did not open
	// (--session, `last`); the screen says it in the notice and the Log.
	StartNote string
}

// Model is the screen at step 0: it starts as the old screen does, draws the
// Chart and Bodies panels and quits writing the session back.
type Model struct {
	opt Options
	// drawn is the provenance of the frame last drawn, when Options.Provenance.
	drawn         *drawnLog
	width, height int
	sit           sitting.Sitting

	// st is the statechart (decisions 0038 to 0040); eng asks, text is its
	// chart text row and textAsk the question last asked of it, once
	// textAsked; textFrame is the answer Bodies draws, current or a leading
	// frame; results the casts the comparisons remember (columns.go).
	st        state.State
	eng       *ask.Engine[tea.Msg]
	text      *textRow
	textAsk   textQuestion
	textAsked bool
	textFrame *chartFrame
	results   resultCache
	// givenUp is the latest cast of each chart and the latest cross lists any
	// comparison run made, for the runs after a given-up one (columns.go
	// castHold).
	givenUp *castHold
	// mem is the chart text's memory and pre its prefetch (text_memory.go,
	// text_prefetch.go).
	mem textMemory
	pre prefetch
	// stationsRow asks the station probe; stations are the marks of the last
	// frame it was asked for.
	stationsRow *stationRow
	stations    stationMarks
	// wheel asks the wheel picture and publish publishes it (wheel.go);
	// wheelAsk is the question last asked, once wheelAsked; wheelShows the
	// charts the Log last said the picture shows.
	wheel      *wheelRow
	publish    *publishRow
	wheelAsk   wheelQuestion
	wheelAsked bool
	wheelShows string
	// shownAspects asks the Aspects list of a chart's shown planets
	// (shown_aspects.go); shownAspectsAsk is the question last asked, once
	// shownAspectsAsked.
	shownAspects      *shownAspectsRow
	shownAspectsAsk   shownAspectsQuestion
	shownAspectsAsked bool
	shownAspectsMem   *shownAspectsMemory
	// viewerEnd is the end of the terminal viewer the screen watches, the one
	// the last publish showed in; nil when it watches none.
	viewerEnd <-chan error
	// published counts the publishes asked, so the preview never shows an
	// older one after a newer.
	published uint64
	// views are the tabs' own state (door.View), replaced whole on a change.
	views map[state.Surface]any
	// voidRow asks whether the Moon is void at the frame's moment.
	voidRow *voidRow
	void    moonVoid
	// voidOwed is the frame whose void ask waits for the popups to close.
	voidOwed *textQuestion
	// voids are the void months this screen holds (features.go).
	voids *voidHold
	// readers counts the engine readers out; engineDone carries the quit
	// until every answer is in (quit, finishQuit).
	readers    int
	stopReader context.CancelFunc // stops the reader out (releaseReader)
	engineDone bool
	// popups are the open popups' values by invocation, their order the
	// statechart's (stack); answered the
	// surfaces' accepted answers, each with the want it answers, replaced
	// whole when one lands (take); acts the doors' rows.
	popups   map[uint64]door.Popup
	answered map[state.Surface]accepted
	acts     acts
	// listed is the listed features, made once for this screen's options.
	listed []door.Feature
	// keyMap is the main table's keys.
	keyMap keys.KeyMap

	// what start waits for: each true once its answer is in, or when it is
	// not asked (a refused start)
	probed, prefsRead, atlasRead, objectsRead, aspectsRead bool

	// candidate is the place the settings file gives Now, nil for none: read
	// at start, taken by the charts' set-up and then cleared, so the floating
	// slot's place is the only one after it
	candidate *location.Candidate
	atlas     []location.Indexed
	// clock is how the screen spells a time, and the clock every question
	// that prints one is made with; held the settings in force, which the
	// settings popup reads (door.Facts.Settings).
	held settings.Settings
	lens question.Lens
	// casts is what Astrolog said for each chart's cast, by the chart and the
	// houses asked: an answer, set where a text answer lands, replaced and
	// never edited in place.
	casts map[castKey]string

	// reportRow asks Details' report and reportMem keeps the reports read
	// (details.go); reportAsked is the question last asked, when
	// reportHasAsked.
	reportRow      *reportRow
	reportAsked    reportQuestion
	reportHasAsked bool
	reportMem      *reportMemory
	// loading is the active Details tab's wait, for its label.
	loading loadingState
	// nowTickGen names the latest minute timer armed (now_tick.go).
	nowTickGen uint64
	// switchGen numbers the switches begun, so a wait's end cancels only its own.
	switchGen uint64
	// sessionPos is the charts folder's position, read while the Status
	// panel's Details shows it.
	sessionPos store.PositionRead
	// sessionsListed is the sessions list, read with the position.
	sessionsListed []store.SessionInfo
	// restore is the restore's and the changed-charts scan's (session_restore.go).
	restore restoreState

	// log is what the Log has said this run (log.go).
	log logBuffer
	// writeErr is the session write's failure at quit, for the caller.
	writeErr error

	// charts are the chart list's and the picks' rows (chart_open.go).
	charts chartRows
}

// New is the screen.
func New(opt Options) Model {
	if opt.Now == nil {
		opt.Now = time.Now
	}
	if opt.Session != nil {
		opt.Session.SetClock(opt.Now) // the session's `left:` is the screen's time
	}
	if opt.Reports == nil {
		opt.Reports = question.ComputeRawReport
	}
	voids := newVoidHold()
	m := Model{opt: opt, held: opt.Settings, lens: question.Hellenistic, keyMap: keys.DefaultKeys(), voids: voids, givenUp: newCastHold(), listed: listed(opt, voids, newCycleHold())}
	m.st = newStatechart(m.features())
	m.st, _ = state.Step(m.st, state.Line{Surface: surfaceText, Win: window.TopWindow()})
	m.eng, m.text = newEngine(opt.AskRunner)
	if opt.Provenance {
		m.drawn = &drawnLog{}
	}
	m.pre.row = newPrefetchRow(m.eng)
	m.stationsRow = newStationRow(m.eng)
	m.wheel, m.publish = newWheelRows(m.eng)
	m.shownAspects, m.shownAspectsMem = newShownAspectsRow(m.eng), &shownAspectsMemory{}
	m.voidRow = newVoidRow(m.eng)
	m.reportRow, m.reportMem = newReportRow(m.eng), &reportMemory{}
	m.acts.writers = newWriterRow(m.eng)
	m.sit = sitting.New()
	return m
}

// WriteErr is the session write's failure at quit, nil when it was written.
func (m Model) WriteErr() error { return m.writeErr }

type (
	probedMsg    struct{ err error }
	ephemerisMsg struct{ err error }
	prefsMsg     struct {
		candidate *location.Candidate // nil: no place is set
		settings  settings.Settings
	}
	atlasMsg struct {
		index []location.Indexed
		err   error
	}
	objectsMsg struct {
		rows []aspect.RegistryObject
		err  error
	}
	aspectsMsg struct {
		rows []aspect.RegistryAspect
		err  error
	}
)

// Init runs the old screen's order: Astrolog, then the ephemeris, then the
// settings, the atlas and both registries together.
func (m Model) Init() tea.Cmd {
	return tea.Sequence(m.startCmds()...) // a nil command, as the absent start notice, is dropped by Sequence
}

// startCmds are the start's commands, in order: the window title first.
func (m Model) startCmds() []tea.Cmd { return m.startCmdsWithin(question.StartLimit) }

// startCmdsWithin is startCmds with limit in place of question.StartLimit.
func (m Model) startCmdsWithin(limit time.Duration) []tea.Cmd {
	ask := question.AskAtStart(limit)
	var notice tea.Cmd
	if err := m.opt.SwitchRefused; err != nil {
		text := switchRefusedWords(err)
		notice = func() tea.Msg { return startNoticeMsg{text: text} }
	}
	if text := m.opt.StartNote; text != "" {
		notice = func() tea.Msg { return startNoticeMsg{text: text, log: true} }
	}
	return []tea.Cmd{
		tea.SetWindowTitle(windowTitle),
		func() tea.Msg { return probedMsg{question.ProbeAstrolog()} },
		func() tea.Msg { return ephemerisMsg{ask.Ephemeris()} },
		tea.Batch(
			func() tea.Msg {
				msg := prefsMsg{settings: m.held}
				if c, ok := m.held.Place(); ok {
					msg.candidate = &c
				}
				return msg
			},
			func() tea.Msg {
				path, err := location.AtlasPath()
				if err != nil {
					return atlasMsg{err: err}
				}
				entries, err := location.LoadAtlas(path)
				if err != nil {
					return atlasMsg{err: err}
				}
				return atlasMsg{index: location.NewIndex(entries)}
			},
			func() tea.Msg {
				rows, err := ask.Aspects()
				return aspectsMsg{rows, err}
			},
			func() tea.Msg {
				rows, err := ask.Objects()
				return objectsMsg{rows, err}
			},
		),
		notice,
	}
}

// Update is one input: its own handling, then Details' reconciler, which asks
// what the new state owes.
//
// The prefetch's part comes last (text_prefetch.go).
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// Once the session is written at the end, nothing changes the screen or
	// asks for work: a key still queued before the program ends would change
	// what was written, and nothing would write it again.
	if m.isEnded() {
		return m, nil
	}
	msg = m.enter(msg)
	if k, ok := msg.(tea.KeyMsg); ok && isBurst(k) {
		return m.burst(k)
	}
	wasReady := m.st.Start() == state.Ready
	notice := m.st.Notice().Gen
	next, cmd := m.update(msg)
	nm, ok := next.(Model)
	if !ok {
		return next, cmd
	}
	nm, more := nm.reconcileDetails()
	nm, rest := nm.prefetchAfter(msg, wasReady)
	nm, seen := nm.sayKept()
	nm = nm.reconcileMode()
	nm, left := nm.leave()
	nm = nm.withStanding().withAsked()
	if CheckRooted {
		if err := nm.Rooted(); err != nil {
			panic(fmt.Sprintf("not rooted after %T: %v", msg, err))
		}
	}
	return nm, batch(nm.noticeTimer(notice), cmd, more, rest, seen, left)
}

// noticeTime is how long the key bar keeps a notice.
const noticeTime = 3 * time.Second

// noticeOverMsg ends notice gen's time.
type noticeOverMsg struct{ gen uint64 }

// notify gives the key bar text as its notice.
func (m Model) notify(text string) Model {
	m.st, _ = state.Step(m.st, state.Notify{Text: text})
	return m
}

// noticeTimer is the timer of a notice given since was: nil when none was.
func (m Model) noticeTimer(was uint64) tea.Cmd {
	n := m.st.Notice()
	if n.Gen == was {
		return nil
	}
	return longTimer(m.opt.Wait, noticeTime, func(time.Time) tea.Msg { return noticeOverMsg{gen: n.Gen} })
}

// isBurst says k is several typed runes read at once: key repeat or a macro
// faster than a read arrives as one key whose runes are `jjjj`. A bracketed
// paste is text, not a burst: a text line types it and every other owner
// ignores it, so a pasted `q` never quits.
func isBurst(k tea.KeyMsg) bool { return k.Type == tea.KeyRunes && !k.Paste && len(k.Runes) > 1 }

// burst sends each rune of k through Update on its own, as if typed slowly:
// a key that hands the keyboard to another owner
// hands it the rest. A quit ends the burst; nothing after it acts.
func (m Model) burst(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	var cur tea.Model = m
	for _, r := range k.Runes {
		var cmd tea.Cmd
		cur, cmd = cur.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}, Alt: k.Alt})
		cmds = append(cmds, cmd)
		if nm, ok := cur.(Model); !ok || nm.inputClosed() {
			break
		}
	}
	return cur, batch(cmds...)
}

// batch is the commands that are not nil, as one.
func batch(cmds ...tea.Cmd) tea.Cmd {
	var out []tea.Cmd
	for _, c := range cmds {
		if c != nil {
			out = append(out, c)
		}
	}
	switch len(out) {
	case 0:
		return nil
	case 1:
		return out[0]
	}
	return tea.Batch(out...)
}

func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// The too-small gate comes before everything: below
	// the minimum no key or mouse event reaches anything, ctrl+c and q
	// included. Every state stays as it was; a larger window shows it again.
	if m.tooSmall() {
		switch msg.(type) {
		case tea.KeyMsg, tea.MouseMsg:
			return m, nil
		}
	}
	msg = deleteFromKeypadNumericMode(msg)
	// While a switch leaves no key or click does work; ctrl+c still quits,
	// and the quit takes over from the switch.
	if m.isLeaving() {
		switch k := msg.(type) {
		case tea.KeyMsg:
			if k.String() != "ctrl+c" {
				return m, nil
			}
		case tea.MouseMsg:
			return m, nil
		}
	}
	switch msg := msg.(type) {
	case EndMsg:
		return m.quit()
	case SwitchMsg:
		return m.beginSwitch(msg.Identity)
	case startNoticeMsg:
		if msg.log {
			m = m.say(door.GroupSession, msg.text)
		}
		return m.notify(msg.text), nil
	case switchOverMsg:
		return m.onSwitchOver(msg)
	case noticeOverMsg:
		m.st, _ = state.Step(m.st, state.NoticeOver{Gen: msg.gen})
		return m, nil
	case tea.WindowSizeMsg:
		wasShown := m.detailsShown()
		m.width, m.height = msg.Width, msg.Height
		m = m.settleBodiesColStart()
		if wasShown && !m.detailsShown() {
			// Details off the screen forgets what was computed (old
			// suspendDetails from the resize)
			m = m.forgetMemory()
		}
	case tea.KeyMsg:
		return m.onKey(msg)
	case tea.MouseMsg:
		return m.onMouse(msg), nil
	case probedMsg:
		m.probed = true
		if msg.err != nil {
			return m.refuse(m.astrologRefusal("Astrolog was not found", nil))
		}
	case ephemerisMsg:
		if msg.err != nil {
			return m.refuse(m.astrologRefusal("Astrolog's files for the planets could not be checked", msg.err))
		}
	case prefsMsg:
		m.prefsRead = true
		m.candidate = msg.candidate
		m = m.applySettings(msg.settings)
		m = m.reportLeftovers()
	case atlasMsg:
		m.atlasRead, m.atlas = true, msg.index
		if msg.err != nil {
			return m.refuse(m.astrologRefusal("atlas.as, Astrolog's city list, could not be read", nil))
		}
	case objectsMsg:
		m.objectsRead = true
		if msg.err != nil {
			return m.refuse(m.astrologRefusal("Astrolog's list of bodies could not be read", msg.err))
		}
		m.lens.Registry = aspect.Registry(msg.rows)
	case aspectsMsg:
		m.aspectsRead = true
		if msg.err != nil {
			return m.refuse(m.astrologRefusal("Astrolog's list of aspects could not be read", msg.err))
		}
		m.lens.AspectRegistry = question.NewAspectRegistry(msg.rows)
	case wheelMsg:
		m.readers--
		m = m.onWheel(msg)
		if m.isQuitting() {
			return m.finishQuit()
		}
		return m.keepListening()
	case shownAspectsMsg:
		m.readers--
		m = m.onShownAspects(msg)
		if m.isQuitting() {
			return m.finishQuit()
		}
		return m.keepListening()
	case publishedMsg:
		m.readers--
		m = m.onPublished(msg)
		if m.isQuitting() {
			return m.finishQuit()
		}
		m, watch := m.watchViewer(msg)
		nm, cmd := m.keepListening()
		return nm, batch(cmd, watch)
	case viewerEndedMsg:
		return m.onViewerEnded(msg), nil
	case stationsMsg:
		m.readers--
		m = m.onStations(msg)
		if m.isQuitting() {
			return m.finishQuit()
		}
		return m.keepListening()
	case voidMsg:
		m.readers--
		m = m.onVoid(msg)
		if m.isQuitting() {
			return m.finishQuit()
		}
		return m.keepListening()
	case textMsg:
		m.readers--
		m = m.onText(msg)
		if m.isQuitting() {
			return m.finishQuit()
		}
		return m.keepListening()
	case loadingTickMsg:
		return m.onLoadingTick(msg)
	case nowTickMsg:
		return m.onNowTick(msg)
	case prefetchIdleMsg:
		return m.onPrefetchIdle(msg)
	case prefetchMsg:
		m.readers--
		m, cmd := m.onPrefetched(msg)
		if m.isQuitting() {
			return m.finishQuit()
		}
		next, more := m.keepListening()
		return next, batch(cmd, more)
	case reportMsg:
		m.readers--
		m = m.onReport(msg)
		if m.isQuitting() {
			return m.finishQuit()
		}
		return m.keepListening()
	case landingMsg:
		m.readers--
		if m.isQuitting() && !msg.l.Current {
			// asked before the quit, ended after it: the old screen ended
			// at the key and never saw it
			return m.finishQuit()
		}
		m, quit := m.onLanding(msg)
		if quit {
			return m.quit()
		}
		if m.isQuitting() {
			return m.finishQuit()
		}
		return m.keepListening()
	case readerStoppedMsg, answerDroppedMsg:
		m.readers--
		if m.isQuitting() {
			return m.finishQuit()
		}
		return m.keepListening()
	case engineEndMsg:
		m.readers--
		m.engineDone = true
		return m.finishQuit()
	case engineClosedMsg:
		return m.finishQuit()
	case chartMsg:
		return m.onChartMsg(msg)
	case sessionMsg:
		return m.onSessionMsg(msg)
	}
	return m.maybeAsk()
}

// maybeAsk asks for the first chart once everything it needs is in, with the
// session's charts restored around Now, the cursor on Now (old
// startup_perimeter.go:150-176). From then on every applied act asks the
// text again when the chart under the cursor changed (reask). Now's place
// comes from the stored city only (decision 0015): with none, nothing that
// depends on the place is asked.
func (m Model) maybeAsk() (tea.Model, tea.Cmd) {
	if m.st.Start() != state.Joining || m.sit.HasCharts() || !m.probed || !m.prefsRead || !m.atlasRead || !m.objectsRead || !m.aspectsRead {
		return m, nil
	}
	c := m.candidate
	m.candidate = nil
	return m.cast(c)
}

// cast sets the charts up at Now's city c, read from the settings file: at
// the start, and on a ready screen with no charts once a city is chosen. With
// no city, or one that cannot be found, the screen is ready with no charts,
// and the settings popup opens on Now's city (decision 0015).
func (m Model) cast(c *location.Candidate) (tea.Model, tea.Cmd) {
	bare := func(why, line string) (tea.Model, tea.Cmd) {
		m = m.say(door.GroupCity, line)
		if m.st.Start() != state.Joining {
			// a city chosen on the bare screen: it stays bare, Settings open
			return m, nil
		}
		m.st, _ = state.Step(m.st, state.StartDone{OK: true, Bare: why})
		return m.runCommand(keys.BindingSettings)
	}
	if c == nil {
		return bare("No city is set, so no chart is cast.", "The default city is not set yet")
	}
	res, err := location.Resolve([]location.Candidate{*c}, m.atlas)
	if err != nil {
		return bare("The default city cannot be found, so no chart is cast.", "The default city cannot be found: "+err.Error())
	}
	now := m.opt.Now()
	slots, err := store.NewSlots(now, res.Place)
	if err != nil {
		return bare("The charts cannot be set up, so no chart is cast.", "the charts cannot be set up: "+err.Error())
	}
	if m.st.Bare() != "" {
		// the Log said why the screen was bare; it now says the city is set
		m = m.say(door.GroupCity, "The default city is "+res.Place.Display())
	}
	m.st, _ = state.Step(m.st, state.ChartsCast{})
	var owed []store.SessionChart
	var focus store.Focus
	var marks []sitting.BodyMarked
	up := sitting.ChartsSetUp{Slots: slots, Lens: m.lens}
	m, up = m.fileDefaults(up)
	if m.opt.Session != nil {
		sess := m.opt.Session.Session()
		m, owed, marks = m.restoreSession(slots, sess)
		m, up = m.restoreChoices(up, sess)
		focus = sess.Focus
	}
	// The focus is found before any restored file is renamed to its copy.
	up.Cursor = focusCursor(slots, focus)
	m, _ = m.apply(door.ActOf(func(t *door.Act) {
		t.Sitting(up)
		for _, a := range marks {
			t.Sitting(a)
		}
	}))
	m = m.restoreFocus(focus)
	m = m.askText()
	// The restored charts' copies and reads, and the scan, go with the first
	// frame, never before it.
	m = m.askRestore(owed)
	m, tick := m.armNowTick()
	nm, cmd := m.listen()
	return nm, batch(cmd, tick)
}

// quit ends the sitting. The engine is closed off the update loop: it cancels
// every run but a writer's and waits for the writers to end. Every answer still
// coming, a writer's included, reaches Update through the readers already out,
// in the engine's order, each applied as its transaction; then finishQuit
// writes the session and ends the program. No answer is lost to the quit.
func (m Model) quit() (tea.Model, tea.Cmd) {
	// No picture is shown after the key: the preview ends here, its viewer
	// and file with it, and a publish on its way finds it ended.
	if m.st.Wheel().Seq > 0 {
		_ = wheelEnd()
	}
	if m.isQuitting() {
		return m, nil
	}
	m = m.cancelSwitch() // a quit from outside while leaving: the quit takes over
	m.st, _ = state.Step(m.st, state.Quit{})
	// The sitting ends at the key, as the old screen's did: from here no run
	// begins and nothing asked lands as current. The wait for the writers
	// that had begun is the command's.
	m.eng.Stop()
	e := m.eng
	return m, func() tea.Msg {
		e.Close()
		return engineClosedMsg{}
	}
}

// finishQuit ends the program once quitting, no reader is out and the engine
// has reported its end; with none out and no end reported yet, it starts one
// reader to drain what is left.
func (m Model) finishQuit() (tea.Model, tea.Cmd) {
	if !m.isQuitting() {
		return m, nil
	}
	if m.readers > 0 {
		return m, nil
	}
	if !m.engineDone {
		return m.listen()
	}
	m = m.writeAtEnd()
	return m, tea.Quit
}

// EndMsg ends the program from outside it: a kill signal, or the terminal
// closed. The sitting ends as at ctrl+c, and the session is written.
type EndMsg struct{}

// EndOutside writes the session of a program whose loop ended before its
// quit had written it: the terminal went away under the screen, or a second
// signal would not wait. The engine is stopped and the writers that had begun
// are waited for, as at quit; the session is written as the screen last held
// it, without the answers still coming. Once the quit has written, it does
// nothing. It returns the Model, as Update does.
func (m Model) EndOutside() tea.Model {
	if m.isEnded() {
		return m
	}
	m.eng.Close()
	return m.writeAtEnd()
}

// writeAtEnd writes the session back as it was read: an index that could
// not be read was never opened, so nothing is written to it.
func (m Model) writeAtEnd() Model {
	m.st, _ = state.Step(m.st, state.EndDone{})
	if m.opt.Session != nil {
		m.writeErr = writeSessionAtQuit(m.opt.Session, m.sessionToWrite())
	}
	return m
}

// View draws the screen: the panels, Details and the Log, or the console
// where Details and the Log stand.
func (m Model) View() string { return m.plain(term.PaintGlyphRoom(m.viewFrame())) }

// plain is s as --accessible draws it, s itself without it: the last step of
// every frame and of every copy.
func (m Model) plain(s string) string {
	if m.style().UseASCII() {
		return term.Plain(s)
	}
	return s
}

// viewFrame is the frame before the space after each wide-drawn glyph takes
// that glyph's style (term.PaintGlyphRoom, as the old screen's View).
func (m Model) viewFrame() string {
	if m.drawn != nil {
		m.drawn.values = m.drawn.values[:0]
	}
	if m.width <= 0 || m.height <= 0 {
		return ""
	}
	if m.tooSmall() {
		return tooSmallView(m.width, m.height, m.style())
	}
	// Before the first chart is in, the panels stand empty: no row in Chart,
	// a faint mark in Bodies. Nothing is shown as if it were known.
	slots := m.withDiffers(m.sit.Slots())
	charts := 0
	if slots != nil {
		charts = len(slots.All())
	}
	lay := m.layout()
	rows := make([]string, m.height)
	paste := func(r panelRect, box string) {
		for i, line := range strings.Split(box, "\n") {
			y := r.y + i
			if y < 0 || y >= len(rows) {
				continue
			}
			if r.x == 0 {
				rows[y] = line
				continue
			}
			if w := ansi.StringWidth(rows[y]); w < r.x {
				rows[y] += strings.Repeat(" ", r.x-w)
			}
			rows[y] += line
		}
	}
	cfg := m.style()
	focus := m.focused()
	// Exactly one frame is drawn focused, the one that owns the keyboard: a
	// popup owns it over everything, attached Details over the ring panels,
	// and the panel Details was entered from keeps a mark.
	origin := PanelNone
	detailsFocused := false
	switch {
	case len(m.st.Popups()) > 0, m.consoleHasKeys():
		focus = PanelNone
	case m.st.Focus().Details.Attached && lay.rects[PanelDetails].h > 0:
		origin, focus, detailsFocused = focus, PanelNone, true
	}
	strips := map[PanelID]tabStrip{
		PanelStatus:  {prefix: "[1] ", tabs: []Tab{{Title: tabTitleStatus}}},
		PanelChart:   {prefix: "[2] ", tabs: []Tab{{Title: tabTitleChart}}},
		PanelBodies:  {prefix: "[3] ", tabs: []Tab{{Title: m.bodiesTitle()}}},
		PanelAspects: m.aspectsStrip(),
	}
	for _, id := range []PanelID{PanelBodies, PanelAspects} {
		if m.rowsOld(id) {
			strips[id] = strips[id].pending()
		}
	}
	bodyRows, bodyCursor := 0, 0
	if f := m.textFrame; f != nil && state.LookOf(m.st, surfaceText) == state.LookBright {
		bodyRows, bodyCursor = panel.BodyRowCount(f.Positions, f.Cusps), m.st.Surfaces()[surfaceText].Cursor.Row
	}
	for _, id := range ringPanels {
		r, ok := lay.rects[id]
		if !ok {
			continue
		}
		if lay.folded[id] {
			paste(r, foldedLine(id, r.w, strips[id], foldedFacts{sessionLine: m.sessionLine(), chartCaption: m.chartCaption(), cursor: m.sit.Cursor(), charts: charts, bodyCursor: bodyCursor, bodyRows: bodyRows}, cfg))
			continue
		}
		on := focus == id
		if id == origin {
			st := strips[id]
			st.origin = true
			strips[id] = st
		}
		switch id {
		case PanelStatus:
			paste(r, renderTabbedBox(strips[id], r.w, r.h, on, cfg, m.sessionLine()))
		case PanelChart:
			body := ""
			if m.chartRowsShown() {
				now := slots.Floating().Time
				body = chartSlotsBodyLayout(slots, m.sit.Cursor(), on, m.clock(), now, m.sit.Place(), m.sit.Lens(), r.w-2, cfg, m.rowTag, m.floatingTitle(), placeWitnessOf(m.atlas, nil))
			}
			body, first := m.chartWindowed(body, r.h-2)
			box := renderTabbedBox(strips[id], r.w, r.h, on, cfg, body)
			chartLines := chartPanelLines(m.height, max(charts, 1))
			box = pane.WithScrollIndicator(box, pane.Viewport{Total: max(charts, chartLines), Visible: r.h - 2, Offset: first}, cfg, on)
			box = dialog.WithPositionCounter(box, dialog.Position{Cursor: m.sit.Cursor(), Total: charts}, cfg, on)
			paste(r, box)
		case PanelBodies:
			paste(r, m.bodiesBox(r, strips[id], on, cfg))
		case PanelAspects:
			paste(r, m.aspectsBox(r, strips[id], on, cfg))
		}
		if id == origin {
			box := strings.Join(rows[r.y:min(r.y+r.h, len(rows))], "\n")
			paste(r, pane.WithOriginMark(box, cfg))
		}
	}
	// The console stands where Details and the Log stand beside the panels,
	// over the whole main area in one column.
	if r, ok := m.consoleRect(); ok && m.consoleHasKeys() {
		paste(r, m.consoleBox(r, cfg))
	} else {
		if r, ok := lay.rects[PanelDetails]; ok && r.h > 0 {
			paste(r, m.detailsBox(r, detailsFocused, cfg))
		}
		if r, ok := lay.rects[PanelLog]; ok && r.h > 0 {
			paste(r, m.logBox(r, cfg))
		}
	}
	for i, line := range strings.Split(m.keyBar(), "\n") {
		if y := m.height - KeyBarHeight + i; y >= 0 && y < len(rows) {
			rows[y] = line
		}
	}
	for i, row := range rows {
		if w := ansi.StringWidth(row); w < m.width {
			rows[i] = row + strings.Repeat(" ", m.width-w)
		}
	}
	return m.overlay(strings.Join(rows, "\n"))
}

// rowsOld is whether Bodies or Aspects shows rows of another version, dimmed,
// while the new ones are owed: the statechart's look of the surfaces the panel
// reads, with rows drawn. Rows kept after a failure are owed nothing.
func (m Model) rowsOld(id PanelID) bool {
	text := state.LookOf(m.st, surfaceText)
	switch id {
	case PanelBodies:
		return text == state.LookDimmed && m.drawnFrame() != nil
	case PanelAspects:
		return text != state.LookError && m.lens.AspectRegistry.Refusal() == "" && m.aspectsFrame() != nil && !m.aspectsBright()
	}
	return false
}

// bodiesBox is the Bodies panel as the statechart says to draw the text
// surface: its frame, bright or dimmed, drawn as it was cast (its own scene's
// columns, old shown.go); before any frame, a faint mark; a chart that
// could not be cast, its own older frame dimmed, else a line saying so.
func (m Model) bodiesBox(r panelRect, strip tabStrip, on bool, cfg Config) string {
	look := state.LookOf(m.st, surfaceText)
	if m.drawnFrame() == nil {
		return renderTabbedBox(strip, r.w, r.h, on, cfg, m.drawn.says(PanelBodies, r, m.inPlaceOfRows(r.w-2, cfg), cfg))
	}
	frame := *m.textFrame
	marks := bodiesMarks{stations: panelStations(m.stationsNow()), moonLane: m.moonLane(), top: m.bodiesFirst()}
	if look == state.LookBright {
		// a bright frame is the cursor chart's own, so its marks are drawn
		marks.cursor, marks.marked = m.bodiesCursor(), m.cursorMarks()
	}
	bag := bodiesBag(frame, marks, m.houseForm(), m.bodiesFirstColumn(), r.w-2, r.h-2, on, cfg)
	bag.Forced = m.enteredStation()
	if o, mk := m.enteredLit(cfg.UseColor()); mk.Colour != "" {
		bag.Lit, bag.LitSGR = o, mk.Colour
	}
	var cells []panel.DrawnCell
	if m.drawn != nil && look == state.LookBright {
		bag.Evidence = &cells
	}
	body, rule, scroll := panel.RenderBodies(bag)
	m.drawn.addBodies(m, r, cells)
	if look != state.LookBright {
		body = m.drawn.says(PanelBodies, r, drawn.IsOld(body, cfg), cfg)
	}
	box := renderTabbedBox(strip, r.w, r.h, on, cfg, body)
	box = pane.WithPanelRule(box, rule, cfg, on)
	box = pane.WithScrollIndicator(box, scroll, cfg, on)
	// the counter says where the cursor is; a dimmed Bodies has none
	if look != state.LookBright {
		return box
	}
	cursor := m.st.Surfaces()[surfaceText].Cursor.Row
	return dialog.WithPositionCounter(box, dialog.Position{Cursor: cursor, Total: panel.BodyRowCount(frame.Positions, frame.Cusps)}, cfg, on)
}

// tooSmall is the one gate for the whole screen: a window known to be below
// the minimum draws only tooSmallView, and no key or mouse event reaches
// anything.
func (m Model) tooSmall() bool {
	return m.width > 0 && m.height > 0 && m.layout() == nil
}

// oneLine folds every line break in s into one space.
func oneLine(s string) string {
	return strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(s)
}

// closeLine ends text with stop: any closing full stops are dropped first. A
// cut mark (`...` or `…`) is not a full stop: it stays, and closes the line.
func closeLine(text, stop string) string {
	text = strings.TrimRight(text, " ")
	if strings.HasSuffix(text, "...") || strings.HasSuffix(text, "…") {
		return text
	}
	return strings.TrimRight(text, ".") + stop
}

// chartRowsShown says the Chart panel draws its rows: the start is done and
// the charts are set up. Copy copies only what it draws.
func (m Model) chartRowsShown() bool {
	return m.st.Start() == state.Ready && m.sit.HasCharts()
}

// rowTag is the Chart row's tag: the house system its chart is asked in, or
// the one Astrolog's own header said it used for that cast, starred, and the
// zodiac its chart is cast in (the file's own offset when it names one and
// none was chosen).
func (m Model) rowTag(s *store.Slot) string {
	lens := m.sit.OwnLens(s)
	asked := askedHouses(s, lens)
	house := question.HouseTag(asked)
	if used, ok := m.castHouses(s, lens.Houses); ok && used != asked {
		house = question.HouseTag(used) + "*"
	}
	return house + lens.ZodiacAbbrev()
}

// Pending is how many questions the screen still owes (ask.Engine.Pending):
// the judge's race mode counts open work by it.
func (m Model) Pending() int { return m.eng.Pending() }

// AskWaiting is how many engine readers wait with nothing to return
// (ask.Engine.Waiting): the judge, running the engine's work through its own
// runner, waits for every reader it started to return or wait before it
// decides what runs next.
func (m Model) AskWaiting() int { return m.eng.Waiting() }

// Settled says the view is finished, what a recorder or key player waits for
// (decision 0046): the statechart's own answer (state.Settled), every answer
// of the start in, and nothing the engine was asked still running or waiting
// to be taken, a writer's included. A refused start runs nothing: it cannot
// start and owes no answer, so its view is finished at once.
func (m Model) Settled() bool {
	started := m.probed && m.prefsRead && m.atlasRead && m.objectsRead && m.aspectsRead
	return state.Settled(m.st) && started && m.eng.Idle()
}

// deleteFromKeypadNumericMode turns the Delete key as st sends it into the key
// Bubble Tea knows. st, and terminals built on its key
// table, send Delete as `ESC [P` unless the program switches the keypad to
// application mode, which Bubble Tea never does; Bubble Tea has no entry for
// that sequence and passes it on as an unknown CSI message. Only that one
// message changes; its type is unexported, so it is recognised by its type
// name and its exact text.
func deleteFromKeypadNumericMode(msg tea.Msg) tea.Msg {
	if s, ok := msg.(fmt.Stringer); ok &&
		fmt.Sprintf("%T", msg) == "tea.unknownCSISequenceMsg" &&
		s.String() == "?CSI[80]?" {
		return tea.KeyMsg{Type: tea.KeyDelete}
	}
	return msg
}
