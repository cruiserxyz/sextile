package screen

import (
	"context"
	"fmt"
	"maps"
	"slices"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/screen/ask"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/sitting"
)

// The doors (design paper § 5, decision 0044): a feature reads Facts and
// returns a transaction, *door.Act, which apply carries out whole and in
// order, inside the same Update as the input that made it (decision 0041:
// route, resolve, decide and apply, then effects).

// landing is the engine's runs' answer type: how a run lands, as a
// transaction to apply.
type landing = func(*door.Act)

// actRow is a row whose runs land as transactions.
type actRow = ask.Row[any, landing, tea.Msg]

// landingMsg is an answer of an act row that counts. surface is empty for
// a one-shot ask.
type landingMsg struct {
	surface state.Surface
	l       ask.Landing[any, landing]
}

// openPopup is one invocation on the stack: the statechart holds its kind and
// invocation, the screen its value.
type openPopup struct {
	inv uint64
	p   door.Popup
}

// clockedKey is a tab's question with the clock it is asked with: part of its
// identity.
type clockedKey struct {
	key   any
	clock astrolog.Clock
}

// tabRow is a listed tab's engine row and the question last asked for it.
type tabRow struct {
	row   *actRow
	key   any
	asked bool
	under uint64         // the sitting the question was asked under
	clock astrolog.Clock // the clock it was asked with
}

// features is every feature the screen has: those listed (features.go) and,
// in tests only, the ones handed in, which take the place of a listed one of
// the same name.
func (m Model) features() []door.Feature {
	out := slices.DeleteFunc(slices.Clone(m.listed), func(l door.Feature) bool {
		return slices.ContainsFunc(m.opt.Unlisted, func(u door.Feature) bool { return u.Name == l.Name })
	})
	return append(out, m.opt.Unlisted...)
}

func (m Model) facts() door.Facts {
	return door.NewFacts(m.sit, m.st, m.answers(), m.width, m.height).WithSettings(m.held).WithViews(m.views).WithAtlas(m.atlas).WithSession(m.opt.Session)
}

// acts is the engine side of the doors: the writers' row for one-shot asks
// and each tab's row.
type acts struct {
	writers *actRow
	tabs    map[state.Surface]tabRow
}

func newWriterRow(e *ask.Engine[tea.Msg]) *actRow {
	return ask.NewRow(e, ask.Config{Policy: ask.Every, Priority: astrolog.PriorityFocused, Name: "writers"},
		func(l ask.Landing[any, landing]) tea.Msg { return landingMsg{l: l} })
}

// keepListening keeps one engine reader out while an answer is owed, so it
// reaches Update: while the engine owes one (a row's question, a writer's
// run, an answer not yet taken), or while a surface waits. With nothing owed
// no reader is out, so a settled screen runs no command (the judge waits for
// every command to return).
func (m Model) keepListening() (Model, tea.Cmd) {
	// While a switch leaves, only what the engine owes keeps a reader: no
	// surface is asked again, so one still waiting waits for nothing.
	if m.readers > 0 || m.isQuitting() || !(m.eng.Pending() > 0 || (waiting(m.st) && !m.isLeaving())) {
		return m, nil
	}
	return m.listen()
}

// apply carries out a transaction in order, then starts its effects: the
// asks it made, and a question for every tab whose question changed (decision
// 0041, step 4). An op that names something gone (a closed invocation) does
// nothing.
func (m Model) apply(t *door.Act) (Model, bool) {
	return m.applyLanded(t, nil)
}

// landed is a surface answer being applied: its Land op lands it.
type landed struct {
	surface state.Surface
	answer  state.Answer
}

func (m Model) applyLanded(t *door.Act, at *landed) (Model, bool) {
	quit, cursor := false, m.sit.Cursor()
	var asks []door.Ask
	for _, op := range t.Ops() {
		switch o := op.(type) {
		case door.SittingOp:
			m.sit = sitting.Apply(m.sit, o.Action)
			switch o.Action.(type) {
			case sitting.ChartOpened, sitting.ChartRemoved:
				// A chart opened or removed starts the comparison's memory
				// anew, as the old screen's reset of its chart did (old
				// shown.go clearChartKeepingHold, remove_chart.go:159).
				m.results = nil
				m.givenUp.empty()
			}
		case door.AskOp:
			asks = append(asks, o.Ask)
		case door.PushOp:
			m = m.install(onTop, o.Popup)
		case door.ReplaceOp:
			m = m.install(o.Invocation, o.Popup)
		case door.CloseOp:
			if _, ok := m.popups[o.Invocation]; ok {
				m.st, _ = state.Step(m.st, state.Close{Invocation: o.Invocation})
				m.popups = maps.Clone(m.popups)
				delete(m.popups, o.Invocation)
			}
		case door.DisplayOp:
			m = m.display(o.Display)
		case door.SettingsWrittenOp:
			m = m.settingsWritten(o)
		case door.ViewOp:
			views := make(map[state.Surface]any, len(m.views)+1)
			for k, v := range m.views {
				views[k] = v
			}
			views[o.Surface] = o.Value
			m.views = views
		case door.SayOp:
			m = m.said(o.Say).notify(o.Say.Line)
		case door.NoticeOp:
			m = m.notify(o.Text)
		case door.SayOnceOp:
			m = m.sayOnce(o.Say.Group, o.Say.Line)
		case door.FocusOp:
			m.st, _ = state.Step(m.st, state.FocusTo{Panel: o.Panel})
		case door.LineOp:
			m.st, _ = state.Step(m.st, state.Line{Surface: o.Surface, Win: o.Win})
		case door.ChartLineOp:
			m.st, _ = state.Step(m.st, state.ChartLine{Win: o.Win})
		case door.PointOp:
			m.st, _ = state.Step(m.st, state.MoveCursor{Surface: o.Surface, Row: o.Row, Item: o.Item})
		case door.FollowOp:
			m.st, _ = state.Step(m.st, state.Follow{Surface: o.Surface, At: state.InstantOf(o.At)})
		case door.QuitOp:
			quit = true
		case door.LandOp:
			if at != nil {
				var out state.Outcome
				m, out = m.take(at.answer, o.Value)
				if CheckRooted && out != state.OutcomeLanded {
					// onLanding's probe said landed, against the state before
					// the verbs ahead of this Land
					panic(fmt.Sprintf("the Land of %s was decided landed and stepped %d", at.surface, out))
				}
				at = nil
			}
		}
	}
	for _, a := range asks {
		run := a.Run
		m.acts.writers.Want(a.Key, func(ctx context.Context) (landing, error) { return run(ctx), nil })
	}
	if m.sit.Cursor() != cursor {
		m = m.settleBodiesColStart()
	}
	return m.reask(), quit
}

// isOpen says the popup inv is open.
func (m Model) isOpen(inv uint64) bool {
	_, ok := m.popups[inv]
	return ok
}

// stack is the open popups in the statechart's order, the lowest first.
func (m Model) stack() []openPopup {
	out := make([]openPopup, 0, len(m.st.Popups()))
	for _, p := range m.st.Popups() {
		out = append(out, openPopup{inv: p.Invocation, p: m.popups[p.Invocation]})
	}
	return out
}

// reask asks the chart text again when the chart under the cursor changed,
// and each tab whose question changed, and makes its surface wait for it, in
// this same transaction: the next input finds it dimmed (decisions
// 0026, 0035). A question asked under another sitting fences older answers
// (the statechart's Identity).
func (m Model) reask() Model {
	if m.textAsked {
		m = m.askText()
	}
	m = m.askOwedVoid()
	m = m.askWheel()
	m = m.askShownAspects()
	if s := m.detailsSurface(); s != m.st.Shows()[state.PanelDetails] {
		m.st, _ = state.Step(m.st, state.Show{Panel: state.PanelDetails, Surface: s})
	}
	for _, f := range m.features() {
		tab := f.Tab
		if tab == nil || tab.Ask == nil {
			continue
		}
		// A Details tab asks only once the start is over and while it is the
		// one Details shows (a hidden tab asks for nothing; chosen, it catches
		// up).
		if tab.Panel == state.PanelDetails && (m.st.Start() != state.Ready || tab.Surface != m.detailsSurface() || !m.detailsShown()) {
			continue
		}
		q, ok := tab.Ask(m.facts())
		tr, clock := m.acts.tabs[tab.Surface], m.clock().Clock()
		if !ok || (tr.asked && tr.key == q.Key && tr.under == m.sit.ID() && tr.clock == clock) {
			continue
		}
		if tab.Panel == state.PanelDetails && !m.detailsAsked() {
			// Details folds once the picture that waits lands: the tab is
			// not asked, and what it shows is drawn dimmed until then
			m.st, _ = state.Step(m.st, state.Unasked{Surface: tab.Surface})
			continue
		}
		if tr.row == nil {
			s := tab.Surface
			tr.row = ask.NewRow(m.eng, ask.Config{Policy: tab.Policy, Priority: astrolog.PriorityText, Name: "tab " + string(s), Surface: s},
				func(l ask.Landing[any, landing]) tea.Msg { return landingMsg{surface: s, l: l} })
		}
		// A question of another sitting or another clock is another question:
		// a run in flight for it is fenced, not reused, and its answer never
		// lands as current.
		identity := !tr.asked || tr.under != m.sit.ID() || tr.clock != clock
		run := q.Run
		want := tr.row.Want
		if identity {
			want = tr.row.Identity
		}
		w := want(clockedKey{q.Key, clock}, func(ctx context.Context) (landing, error) {
			return run(astrolog.WithClock(ctx, clock)), nil
		})
		tr.key, tr.asked, tr.under, tr.clock = q.Key, true, m.sit.ID(), clock
		m.acts.tabs = cloneTabs(m.acts.tabs)
		m.acts.tabs[tab.Surface] = tr
		m.st, _ = state.Step(m.st, state.Want{Surface: tab.Surface, W: w, Identity: identity})
	}
	return m
}

func cloneTabs(t map[state.Surface]tabRow) map[state.Surface]tabRow {
	n := make(map[state.Surface]tabRow, len(t)+1)
	for k, v := range t {
		n[k] = v
	}
	return n
}

// onLanding applies an act row's answer as one transaction. A surface's answer
// is decided against the statechart now, before any of its verbs: it counts
// only if the surface waits for exactly this want. Rejected, none of its verbs
// is applied; accepted, all are, in order, the Land among them. A one-shot's
// landing is applied whole, every verb fenced by the identity it names: Close
// and Replace touch only their own invocation while it is open, and a sitting
// action names the sitting that asked.
func (m Model) onLanding(msg landingMsg) (Model, bool) {
	t := door.Landing(m.facts())
	if msg.l.Err == nil && msg.l.Value != nil {
		msg.l.Value(t)
	}
	if msg.surface == "" {
		return m.apply(t)
	}
	var land *door.LandOp
	for _, op := range t.Ops() {
		if l, ok := op.(door.LandOp); ok {
			land = &l
			break
		}
	}
	a := msg.l.Answer(msg.surface)
	a.OK = a.OK && land != nil
	if land != nil {
		a.Items, a.NowRow = land.Items, land.NowRow
	}
	if _, out := state.Step(m.st, a); out != state.OutcomeLanded {
		m.st, _ = state.Step(m.st, a) // a failure for the current want is shown; anything else changes nothing
		return m, false
	}
	return m.applyLanded(t, &landed{surface: msg.surface, answer: a})
}

// featureKey routes a key of the main screen the built commands did not take
// (the popup on top took it before, popup_stack.go): to a feature's global
// command, or the focused panel's tab while its surface is interactive.
// handled is false when nothing took it.
func (m Model) featureKey(msg tea.KeyMsg) (Model, bool, bool) {
	f := m.facts()
	t := &door.Act{}
	for _, ft := range m.features() {
		for _, c := range ft.Commands {
			if c.Key == msg.String() {
				// A command with a row is gated as its row is.
				if c.ID != 0 {
					if m, no := m.refused(c.ID); no {
						return m, true, false
					}
				}
				c.Run(f, t)
				m, quit := m.apply(t)
				return m, true, quit
			}
		}
	}
	tg := state.Route(m.st, state.ClassContent)
	if tg.Kind != state.TargetSurface {
		return m, false, false
	}
	if lay := m.layout(); lay != nil {
		if r, ok := lay.rects[PanelDetails]; ok && r.h > 2 {
			// the Details panel is the one with a tab of keys (the Timeline)
			f = f.WithPanel(r.w-2, r.h-2)
		}
	}
	for _, ft := range m.features() {
		if ft.Tab != nil && ft.Tab.Surface == tg.Surface && ft.Tab.Key != nil && ft.Tab.Key(f, msg, t) {
			m, quit := m.apply(t)
			return m, true, quit
		}
	}
	return m, false, false
}

// waiting says some surface waits for an answer.
func waiting(st state.State) bool {
	for _, sf := range st.Surfaces() {
		if sf.Content.Kind == state.Waiting {
			return true
		}
	}
	return false
}
