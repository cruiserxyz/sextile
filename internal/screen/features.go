package screen

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/features/choosers"
	"github.com/cruiserxyz/sextile/internal/screen/features/moment"
	"github.com/cruiserxyz/sextile/internal/screen/features/remove"
	"github.com/cruiserxyz/sextile/internal/screen/features/save"
	"github.com/cruiserxyz/sextile/internal/screen/features/sessions"
	settingspopup "github.com/cruiserxyz/sextile/internal/screen/features/settings"
	"github.com/cruiserxyz/sextile/internal/screen/features/templatetab"
	"github.com/cruiserxyz/sextile/internal/screen/features/timeline"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
)

// listed is every feature a key reaches, for a screen started with opt. A
// feature folder under features/ that is not here is unlisted (decision
// 0033): only its own tests hand it in (Options.Unlisted), and the judge
// never sees it. unlisted_test.go names the step that lists each one.
func listed(opt Options, voids *voidHold, cycles *cycleHold) []door.Feature {
	template := shippedTemplate
	if template.Facts == nil {
		template.Facts = cycles.facts
	}
	return []door.Feature{
		// The Timeline and its Moon rows, from step 7 (item 7a).
		timeline.Feature(timeline.Config{Search: voids.timelineSearch, Voids: voids.timelineVoids, Text: surfaceText,
			Reason: func(err error) string { return failureReason(err, answerFallback) }}),
		// A body template's Details tab, from step 8.
		templatetab.Feature(template),
		// Delete on the Chart panel, from step 3: the core gates it (runCommand).
		remove.Feature(remove.Config{
			Session: opt.Session,
			Style:   opt.Config,
			Ident:   func(s string) string { return logIdent(s, opt.Config) },
			Text:    surfaceText,
		}),
		// Save on Now and the folder row of Keybindings, from Sprint I: the
		// core gates both (runCommand).
		save.Feature(save.Config{
			Session: opt.Session,
			Reason:  failureReason,
			Quote:   func(s string) string { return quoted(s, opt.Config) },
		}),
		// Go to a moment: the core gates it (runCommand).
		moment.Feature(moment.Config{Show: func(f door.Facts, at time.Time) string {
			return momentLine(placeCells(clockOf(f.Settings()), at, f.Sitting().Place(), nil))
		}}),
		// The houses, zodiac, Nodes and Lilith, aspects and bodies choosers,
		// from step 4: the core gates each (runCommand).
		choosers.Feature(choosers.Config{
			Write: func(sit sitting.Sitting) error { return writeSitting(opt.Session, sit) },
			Ident: func(s string) string { return logIdent(s, opt.Config) },
		}),
		// The settings popup, and from Sprint II its five default rows: the
		// holds a default makes go through the session's one writer.
		settingspopup.Feature(settingspopup.Config{
			Flags:        opt.Flags,
			Write:        func(sit sitting.Sitting) error { return writeSitting(opt.Session, sit) },
			CommandsKeys: commandsKeys(keys.DefaultKeys()),
		}),
		// The sessions list, its name line and delete question, from Sprint
		// III: the core gates it (runCommand).
		sessions.Feature(sessions.Config{
			Ident:  func(s string) string { return quoted(s, opt.Config) },
			List:   store.ListSessions,
			Delete: store.DeleteSession,
			Rename: func(identity, name string) error { return store.RenameSession(store.ChartsDir(), identity, name) },
		}),
	}
}

// voidHold is the void owner's months a screen holds (question.SearchVoidMonth),
// each asked once and held by its key: a month the screen moves within is not
// searched again, and a failed ask is not held. The Timeline's marks and guide,
// the Moon's lane and the phase jumps read it. It is the screen's own, made
// with it, and kept while Sextile runs: a month depends on its key alone
// (question.VoidKey) and on the settings Astrolog read it with, so no close,
// resize or chart change empties it, and a month once known is never asked of
// Astrolog again (operator, 2026-12-08) while those settings are the same.
type voidHold struct {
	mu     sync.Mutex
	engine astrolog.Engine // the months' own
	months map[question.VoidKey]question.VoidMonth
}

func newVoidHold() *voidHold {
	return &voidHold{months: map[question.VoidKey]question.VoidMonth{}}
}

// cycleHold is the cycle searches a screen holds (question.SearchCycle, about
// two seconds each), beside the void months and with their lifetime: made
// with the screen, kept while Sextile runs. A search depends on its body, its
// 13-year span and the frame, body set and form of the Nodes it is cast in;
// a step or a Bodies move inside the span reuses it, and a failed search is
// not held.
type cycleHold struct {
	mu     sync.Mutex
	cycles map[cycleKey]question.CycleResult
}

// cycleKey is what a cycle search depends on.
type cycleKey struct {
	object int
	span   question.CycleSpan
	frame  string
}

func newCycleHold() *cycleHold {
	return &cycleHold{cycles: map[cycleKey]question.CycleResult{}}
}

// bodyFacts runs a template's facts (question.BodyNowFacts); tests see the
// cycle each call is handed.
var bodyFacts = question.BodyNowFacts

// facts is the template tab's facts, the held cycle search handed in when
// the hold has the request's; a search made for them is held.
func (h *cycleHold) facts(ctx context.Context, req question.BodyFactsRequest) (question.BodyFactsResult, error) {
	zone, err := question.PlaceZone(req.When, req.Place)
	if err != nil {
		return bodyFacts(ctx, req)
	}
	l := req.Lens
	key := cycleKey{object: req.Object.Number, span: question.CycleSpanFor(req.When, zone),
		frame: fmt.Sprintf("%v|%v|%v", l.Houses, l.Zodiac, l.Objects)}
	h.mu.Lock()
	if c, ok := h.cycles[key]; ok {
		req.Cycle = &c
	}
	h.mu.Unlock()
	res, err := bodyFacts(ctx, req)
	if err == nil && req.Cycle == nil && res.Cycle.Span == key.span {
		h.mu.Lock()
		h.cycles[key] = res.Cycle
		h.mu.Unlock()
	}
	return res, err
}

// voidSearch asks Astrolog for a month the hold lacks; tests count it.
var voidSearch = question.SearchVoidMonth(nil)

// held is the month of key, when the hold has it.
func (h *voidHold) held(key question.VoidKey) (question.VoidMonth, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, ok := h.months[key]
	return m, ok
}

// all is every month held.
func (h *voidHold) all() []question.VoidMonth {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]question.VoidMonth, 0, len(h.months))
	for _, m := range h.months {
		out = append(out, m)
	}
	return out
}

// month is req's month, held or searched; asked says it was searched.
func (h *voidHold) month(ctx context.Context, req astrolog.VoidRequest) (res astrolog.VoidResult, asked bool, err error) {
	key, engine := question.VoidKeyFor(req), astrolog.EngineNow()
	h.mu.Lock()
	if h.engine != engine {
		h.engine, h.months = engine, map[question.VoidKey]question.VoidMonth{}
	}
	m, ok := h.months[key]
	h.mu.Unlock()
	if ok {
		return astrolog.VoidResult{Rows: m.Rows, Command: m.Command}, false, nil
	}
	m, err = voidSearch(ctx, req)
	if err != nil {
		return astrolog.VoidResult{Command: m.Command}, true, err
	}
	same := astrolog.EngineNow() == engine // through the search
	h.mu.Lock()
	if same && h.engine == engine {
		h.months[key] = m
	}
	h.mu.Unlock()
	return astrolog.VoidResult{Rows: m.Rows, Command: m.Command}, true, nil
}

// searcher is the owner's searcher over the hold, asking for a month it lacks.
func (h *voidHold) searcher(ctx context.Context, req astrolog.VoidRequest) (question.VoidMonth, error) {
	res, _, err := h.month(ctx, req)
	return question.VoidMonth{Key: question.VoidKeyFor(req), Rows: res.Rows, Command: res.Command}, err
}

// only is the owner's searcher over the months already held, asking Astrolog
// nothing.
func (h *voidHold) only(_ context.Context, req astrolog.VoidRequest) (question.VoidMonth, error) {
	key := question.VoidKeyFor(req)
	m, ok := h.held(key)
	if !ok {
		return question.VoidMonth{}, errNotHeld
	}
	return question.VoidMonth{Key: key, Rows: m.Rows, Command: m.Command}, nil
}

// timelineSearch is one list of the Timeline (question.Timeline), its void
// marks from the hold and the default sets read once.
func (h *voidHold) timelineSearch(ctx context.Context, req question.TimelineRequest) (question.TimelineResult, error) {
	req.Voids = h.month
	return question.TimelineWith(ctx, req, nil, defaultSets)
}

// timelineVoids are the void owner's periods over a span, from the hold: the
// Timeline's guide and its days' "v/c from".
func (h *voidHold) timelineVoids(ctx context.Context, from, to time.Time, zone *time.Location, frame question.VoidFrame) (question.VoidList, error) {
	return question.AskVoidsIn(ctx, from, to, zone, frame, h.searcher)
}

// defaultSets are Astrolog's default object sets, which a Timeline search's
// body band is read against: read once
// per process, as they are the binary's, and again after a failed read.
func defaultSets(ctx context.Context) (astrolog.DefaultSets, error) {
	defaultSetsMu.Lock()
	defer defaultSetsMu.Unlock()
	if defaultSetsRead {
		return defaultSetsHeld, nil
	}
	sets, err := astrolog.ReadDefaultSets(ctx)
	if err != nil {
		return astrolog.DefaultSets{}, err
	}
	defaultSetsHeld, defaultSetsRead = sets, true
	return sets, nil
}

var (
	defaultSetsMu   sync.Mutex
	defaultSetsRead bool
	defaultSetsHeld astrolog.DefaultSets
)

// shippedTemplate is the template tab over the shipped templates and rules,
// loaded once. A template that does not load fails the templates package's
// tests, so a build that passed its checks has them; if not, no tab is
// offered and templatesLoadErr says why.
var shippedTemplate, templatesLoadErr = loadTemplates()

func loadTemplates() (templatetab.Config, error) {
	ts, set, err := templatetab.Shipped()
	return templatetab.Config{Text: surfaceText, Templates: ts, Rules: set}, err
}
