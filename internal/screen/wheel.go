package screen

import (
	"context"
	"errors"
	"fmt"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/preview"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/screen/ask"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/store"
)

// The wheel picture (workbench/sprints/the-wheel-image.md): `, x` sends the
// statechart's wheel region a press; while the region follows, the wheel
// surface wants the picture of what the screen shows (the chart under the
// cursor alone, or the active pair as a bi-wheel), asked through its own row
// with the text question as its identity, and each picture the surface takes
// is published through a second row. The region's press number fences both:
// the preview shows only the picture of the press it follows.

// wheelQuestion is what the wheel row asks: the chart text's question (the
// wheel draws what the screen shows, and changes when it does; a pair's sets
// are in it), the marks of a chart drawn alone, and the picture's format.
type wheelQuestion struct {
	text   textQuestion
	marks  string
	format recipe.ImageFormat
}

// wheelPicture is a picture of the wheel and what it shows: its bytes and the
// charts it draws as the Log names them.
type wheelPicture struct {
	bytes []byte
	shows string
}

type (
	wheelRow   = ask.Row[wheelQuestion, wheelPicture, tea.Msg]
	publishRow = ask.Row[wheelPress, publishedMsg, tea.Msg]
)

// wheelMsg is an answer of the wheel row.
type wheelMsg struct {
	answer state.Answer
	pic    wheelPicture
	err    error
}

// wheelPress is a publish's question: the press it shows a picture of, and
// the publish's own number, rising with each one asked.
type wheelPress struct{ seq, n uint64 }

// publishedMsg is an answer of the publish row: the address of press seq's
// picture ("" for the terminal way) and what it shows, or why it was not
// shown.
type publishedMsg struct {
	seq   uint64
	addr  string
	shows string
	ended <-chan error
	err   error
}

// viewerEndedMsg is the end of the terminal viewer whose end channel is
// ended: err is nil when it was closed, else why it never showed the picture.
type viewerEndedMsg struct {
	ended <-chan error
	err   error
}

// watchViewer starts watching the viewer a publish showed in, once per
// viewer: a press that reuses a live viewer, or a publish fenced before it
// landed, leaves the next publish of that viewer to start the watch.
func (m Model) watchViewer(msg publishedMsg) (Model, tea.Cmd) {
	if msg.ended == nil || msg.err != nil || msg.ended == m.viewerEnd {
		return m, nil
	}
	m.viewerEnd = msg.ended
	ended := msg.ended
	return m, func() tea.Msg { return viewerEndedMsg{ended: ended, err: <-ended} }
}

// onViewerEnded stops the following, whatever press it is, when the viewer the
// screen watches ends; one that never showed the picture is said, even after a
// refresh found it closed first. The end of a viewer since replaced does
// nothing. The watched channel stays, so a refresh of the ended viewer landing
// late does not watch it again.
func (m Model) onViewerEnded(msg viewerEndedMsg) Model {
	if msg.ended != m.viewerEnd {
		return m
	}
	if w := m.st.Wheel(); w.Kind == state.WheelOpening || w.Kind == state.WheelOpen {
		m = m.stopWheel(w.Seq)
	}
	if msg.err != nil {
		m = m.sayError(door.GroupWheel, "the picture did not open in an image viewer, "+msg.err.Error())
	}
	return m
}

// wheelRender and wheelPublish are what the rows run; a test puts stubs in
// their place.
var (
	wheelRender  = question.Wheel
	wheelPublish = preview.Publish
	wheelOpen    = preview.Open
	wheelClose   = preview.Close
	wheelEnd     = preview.Reset
)

func newWheelRows(e *ask.Engine[tea.Msg]) (*wheelRow, *publishRow) {
	w := ask.NewRow(e, ask.Config{Policy: ask.Polite, Debounce: textDebounce, Leading: true, Priority: astrolog.PriorityLater, Name: "wheel", Surface: state.WheelSurface},
		func(l ask.Landing[wheelQuestion, wheelPicture]) tea.Msg {
			return wheelMsg{answer: l.Answer(state.WheelSurface), pic: l.Value, err: l.Err}
		})
	p := ask.NewRow(e, ask.Config{Policy: ask.Hard, Priority: astrolog.PriorityLater, Name: "wheel publish"},
		func(l ask.Landing[wheelPress, publishedMsg]) tea.Msg {
			v := l.Value
			v.seq, v.err = l.Attempt.Question.seq, l.Err
			return v
		})
	return w, p
}

// pressWheel is `, x`: the region opens the wheel, opens it again, or
// closes it, and the screen follows what it says.
func (m Model) pressWheel() Model {
	was := m.st.Wheel()
	m.st, _ = state.Step(m.st, state.WheelPress{})
	now := m.st.Wheel()
	switch {
	case was.Kind == state.WheelOpen && now.Kind == state.WheelClosed:
		m = m.closePreview()
		m.wheelShows = ""
		return m.say(door.GroupWheel, "the picture is no longer served")
	case now.Kind == state.WheelOpening && now.Seq != was.Seq:
		preview.UseWay(m.held.WheelShown())
		wheelOpen(now.Seq)
		m.wheelShows, m.wheelAsked = "", false
		return m.askWheel()
	}
	return m
}

// wheelWanted is the picture the wheel owes now, and how to ask for it;
// false when there is none to ask: no chart yet, a chart with no house
// system, or a pair whose sets wait for each chart's own cast.
func (m Model) wheelWanted() (wheelQuestion, ask.Run[wheelPicture], bool) {
	tq, _, ok := m.textWanted()
	if !ok || tq.unresolved != "" {
		return wheelQuestion{}, nil, false
	}
	format := recipe.ImagePNG
	if preview.Way() != "terminal" && m.held.WheelFormat() != "png" {
		format = recipe.ImageSVG
	}
	q := wheelQuestion{text: tq, format: format}
	sc := m.sit.Scene()
	now, place := m.sit.Target(), m.sit.Place()
	at := func(s *store.Slot) question.At {
		if s.Floating {
			return question.AtMoment(astrolog.SlotJD(now), place, store.ReportLabel{})
		}
		return question.AtChart(anchorOf(s))
	}
	charts, lens := []question.At{at(sc.Cursor)}, m.sit.ShownLens(m.sit.Cursor())
	shows := slotLabel(sc.Numeral(sc.Cursor), sc.Cursor, m.opt.Config)
	if sc.Comparing && sc.Pair != nil {
		sets := m.pairBodiesOf(sc)
		if sets.pending {
			return wheelQuestion{}, nil, false
		}
		l, r := sc.Pair.Left, sc.Pair.Right
		charts, lens = []question.At{at(l), at(r)}, sets.lens(m.sit.PairLens(sc))
		shows = slotLabel(sc.Numeral(r), r, m.opt.Config) + " in " + slotLabel(sc.Numeral(l), l, m.opt.Config)
	} else if len(lens.Objects.Only) > 0 {
		// A chart's own wheel draws only its shown bodies, as its own tab
		// shows them.
		q.marks = fmt.Sprint(lens.Objects.Only.Members())
	}
	clock := tq.clock
	return q, func(ctx context.Context) (wheelPicture, error) {
		img, _, err := wheelRender(astrolog.WithClock(ctx, clock), charts, lens, format)
		return wheelPicture{bytes: img, shows: shows}, err
	}, true
}

// askWheel asks for the picture the wheel owes when its question changed,
// while the region follows; the wheel surface waits for it. Another chart,
// pair, lens or format is a new identity: the picture of the one left is never
// shown. Now at another moment is the same picture asked again, as the text
// asks it: the one on its way still leads, so a held time step shows each
// picture it gets in turn.
func (m Model) askWheel() Model {
	if !state.WheelPublishes(m.st) {
		return m
	}
	q, run, ok := m.wheelWanted()
	if !ok {
		// the screen shows nothing the wheel can draw yet: a picture asked
		// for what it showed before is not drawn or shown
		if m.wheelAsked {
			m.wheel.Fence()
			m.publish.Fence()
			m.wheelAsked = false
		}
		return m
	}
	if m.wheelAsked && q == m.wheelAsk {
		return m
	}
	was := m.wheelAsk
	was.text.at, was.text.nowAt = q.text.at, q.text.nowAt
	identity := !m.wheelAsked || q.text.anchored && !q.text.comparing || was != q
	want := m.wheel.Want
	if identity {
		// a picture of what the screen showed before is not published
		m.publish.Fence()
		want = m.wheel.Identity
	}
	w := want(q, run)
	m.wheelAsk, m.wheelAsked = q, true
	m.st, _ = state.Step(m.st, state.Want{Surface: state.WheelSurface, W: w, Identity: identity})
	return m
}

// onWheel takes a picture: one the wheel surface takes (landed, or leading
// while its next is on its way) is published for the press the region
// follows; a failed one is said and stops the following.
func (m Model) onWheel(msg wheelMsg) Model {
	m, out := m.take(msg.answer, msg.pic)
	switch out {
	case state.OutcomeLanded, state.OutcomeLeading:
		m.published++
		p, pic := wheelPress{seq: m.st.Wheel().Seq, n: m.published}, msg.pic
		m.publish.Identity(p, func(context.Context) (publishedMsg, error) {
			addr, ended, err := wheelPublish(p.seq, p.n, pic.bytes)
			return publishedMsg{addr: addr, shows: pic.shows, ended: ended}, err
		})
	case state.OutcomeFailed:
		m = m.sayError(door.GroupWheel, "the picture was not drawn, "+failureReason(msg.err, "Astrolog could not render it"))
		m = m.stopWheel(m.st.Wheel().Seq)
	}
	return m
}

// stopWheel stops the following of press seq: the region stops, and the
// preview serves nothing more.
func (m Model) stopWheel(seq uint64) Model {
	m.st, _ = state.Step(m.st, state.WheelStop{Seq: seq})
	return m.closePreview()
}

// closePreview tells the preview the wheel is closed: its server stops, and a
// publish on its way shows nothing.
func (m Model) closePreview() Model {
	m.wheel.Fence()
	m.publish.Fence()
	m.wheelAsked = false
	if err := wheelClose(); err != nil {
		return m.sayError(door.GroupWheel, "the picture could not be closed, "+err.Error())
	}
	return m
}

// onPublished takes a publish's answer: an address opens the region and is
// said once; the terminal way's success leaves it opening; a failure or a
// closed viewer stops it, the failure said. A publish of an older press says
// nothing.
func (m Model) onPublished(msg publishedMsg) Model {
	w := m.st.Wheel()
	if msg.seq != w.Seq || errors.Is(msg.err, preview.ErrOlderPress) {
		return m
	}
	switch {
	case errors.Is(msg.err, preview.ErrViewerClosed), errors.Is(msg.err, preview.ErrSessionEnded):
		return m.stopWheel(msg.seq)
	case msg.err != nil:
		return m.stopWheel(msg.seq).sayError(door.GroupWheel, failureReason(msg.err, "the picture did not open in an image viewer"))
	}
	if msg.addr != "" {
		m.st, _ = state.Step(m.st, state.WheelPublished{Seq: msg.seq, Addr: msg.addr})
		if w.Kind == state.WheelOpening {
			m = m.say(door.GroupWheel, "the picture is at "+strings.TrimSuffix(msg.addr, "/"))
		}
	}
	if s := msg.shows; s != "" && s != m.wheelShows {
		m.wheelShows = s
		m = m.say(door.GroupWheel, s)
	}
	return m
}
