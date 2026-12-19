// Package templatetab is a body template's Details tab (step 8; old
// ui/template_tab.go): while Bodies has the focus and its cursor is on a body
// a shipped template lists, Details gains a tab titled by the template, whose
// lines come from the facts question asks Astrolog for, the rules they cite
// and the template.
package templatetab

import (
	"context"
	"errors"
	"fmt"

	"github.com/charmbracelet/lipgloss"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/rules"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/templates"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
	"github.com/cruiserxyz/sextile/internal/ui/term"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// Surface is the tab's surface.
const Surface state.Surface = "template"

// Config is what the tab reads from: the chart text's surface (its answer is
// the frame Bodies draws), the facts question (nil: question.BodyNowFacts),
// and the templates and rules (Load).
type Config struct {
	Text      state.Surface
	Facts     func(context.Context, question.BodyFactsRequest) (question.BodyFactsResult, error)
	Templates []templates.Template
	Rules     rules.Set
}

// Shipped are the program's templates and rules, loaded through the one
// loader; an error says the shipped files do not load.
func Shipped() ([]templates.Template, rules.Set, error) {
	set, err := rules.Load()
	if err != nil {
		return nil, set, err
	}
	ts, err := templates.Shipped(Registry{}, set)
	return ts, set, err
}

// Registry is question's fact registry as the template loader reads it.
type Registry struct{}

func (Registry) FactKind(key string) (templates.Kind, bool) {
	spec, ok := question.FactSpecFor(key)
	if !ok {
		return 0, false
	}
	k := kindOf(spec.Kind)
	return k, k != 0
}

func (Registry) FactMax(key string) int {
	spec, _ := question.FactSpecFor(key)
	return spec.Max
}

// kindOf is a fact kind as the renderer knows it.
func kindOf(k question.FactKind) templates.Kind {
	switch k {
	case question.FactValue:
		return templates.KindValue
	case question.FactInstant:
		return templates.KindInstant
	case question.FactSpan:
		return templates.KindSpan
	case question.FactList:
		return templates.KindList
	case question.FactCategory:
		return templates.KindCategory
	}
	return 0
}

// section adapts one moment's facts to the renderer.
type section map[string]question.BodyFact

func (s section) Fact(key string) (templates.Fact, bool) {
	f, ok := s[key]
	if !ok {
		return templates.Fact{}, false
	}
	return templates.Fact{At: f.At, Kind: kindOf(f.Kind), Absent: f.Absent, Text: f.Text, Term: f.Term, Items: f.Items, Num: f.Num}, true
}

// key is everything the tab's lines depend on.
type key struct {
	template string
	object   int    // the Astrolog number of the Bodies row's object
	listsBy  string // the id the template lists the object by
	when     int64
	lon, lat float64
	tz       string
	houses   recipe.HouseSystem
	zodiac   recipe.Zodiac
	nodes    recipe.NodeForm
	view     string
}

// Lines are the tab's answer: the rendered lines for their key.
type Lines struct {
	k     key
	lines []templates.Line
	calls []string
}

// Rendered are the lines as the template rendered them.
func (l Lines) Rendered() []templates.Line { return l.lines }

// Cursor is the template and the object under the Bodies cursor, while
// Bodies has the focus; with the id the template lists the object by.
func (c Config) Cursor(f door.Facts) (templates.Template, aspect.Object, string, bool) {
	if f.Focus() != state.PanelBodies {
		return templates.Template{}, aspect.Object{}, "", false
	}
	res, ok := door.Answer[question.Result](f, c.Text)
	if !ok {
		return templates.Template{}, aspect.Object{}, "", false
	}
	row, _ := f.Cursor(c.Text)
	obj, ok := panel.ObjectAtCursor(res.Positions, res.Cusps, row)
	if !ok {
		return templates.Template{}, aspect.Object{}, "", false
	}
	t, subject, ok := templates.ForObject(c.Templates, obj)
	return t, obj, subject, ok
}

// inputs are the request and key for the tab: the sitting's moment and
// place (@now binds Now), in its frame.
func (c Config) inputs(f door.Facts) (templates.Template, question.BodyFactsRequest, key, bool) {
	t, obj, subject, ok := c.Cursor(f)
	if !ok {
		return t, question.BodyFactsRequest{}, key{}, false
	}
	s := f.Sitting()
	at, place, lens := s.Moment(), s.Place(), s.Lens()
	lens.Zodiac = s.ShownZodiac()
	if at.IsZero() || place.TZ == "" {
		return t, question.BodyFactsRequest{}, key{}, false
	}
	k := key{template: t.ID, object: obj.Number, listsBy: subject, when: at.UnixNano(), lon: place.Lon, lat: place.Lat, tz: place.TZ,
		houses: lens.Houses, zodiac: lens.Zodiac, nodes: lens.Objects.Nodes, view: s.View()}
	return t, question.BodyFactsRequest{Object: obj, When: at, Place: place, Lens: lens}, k, true
}

// Title is the tab's title while it is offered: the template's.
func (c Config) Title(f door.Facts) (string, bool) {
	t, _, _, ok := c.Cursor(f)
	return t.Tab, ok
}

// Feature is the tab.
func Feature(c Config) door.Feature {
	if c.Facts == nil {
		c.Facts = question.BodyNowFacts
	}
	return door.Feature{
		Name: "templatetab",
		Tab: &door.Tab{
			Surface: Surface,
			Panel:   state.PanelDetails,
			Ask:     c.ask,
			Draw:    c.draw,
			Calls:   c.calls,
		},
	}
}

// ask is the facts for the Bodies cursor's body, rendered: the lines land
// under their key; a failure lands no lines and says why in the Log.
func (c Config) ask(f door.Facts) (door.SurfaceAsk, bool) {
	t, req, k, ok := c.inputs(f)
	if !ok {
		return door.SurfaceAsk{}, false
	}
	return door.SurfaceAsk{Key: k, Run: func(ctx context.Context) func(*door.Act) {
		res, err := c.Facts(ctx, req)
		var r templates.Rendered
		if err == nil {
			r, err = templates.RenderIn(t, k.listsBy, map[string]templates.Section{"now": section(res.Now)}, c.Rules, k.view)
		}
		return func(a *door.Act) {
			if err != nil {
				a.SayError(door.GroupDetails, fmt.Sprintf("the %s tab is empty, %s", t.ID, reason(err)))
				a.Land(nil, -1, Lines{k: k})
				return
			}
			a.Land(nil, -1, Lines{k: k, lines: r.Lines, calls: res.Calls})
		}
	}}, true
}

// reason is a failure as the Log says it.
func reason(err error) string {
	var missing *question.MissingEventError
	if errors.As(err, &missing) {
		return "Astrolog's list of events has no " + missing.Event
	}
	return err.Error()
}

// Calls are the searches the lines were made from.
func (l Lines) Calls() []string { return l.calls }

// shown is the lines draw draws: the answer's, only while they are the
// lines of the body under the cursor now.
func (c Config) shown(f door.Facts) (Lines, bool) {
	l, ok := door.Answer[Lines](f, Surface)
	if !ok {
		return Lines{}, false
	}
	_, _, k, ok := c.inputs(f)
	if !ok || k.template != l.k.template || k.object != l.k.object {
		return Lines{}, false
	}
	return l, true
}

// calls are the facts' calls the lines shown were made from.
func (c Config) calls(f door.Facts) []string {
	if l, ok := c.shown(f); ok && l.lines != nil {
		return l.calls
	}
	return nil
}

// draw is the lines in the panel's columns, only while they are the lines
// of the body under the cursor now: lines of another body draw nothing.
func (c Config) draw(f door.Facts, width, height int) string {
	l, ok := c.shown(f)
	if !ok || height <= 0 {
		return ""
	}
	var style term.Style = plain{}
	if s := f.Style(); s != nil {
		style = s
	}
	body, _ := panel.RenderDetailsReport(panel.ReportBag{Lines: panel.TemplateBodyLines(l.lines, width, style), InnerW: width, InnerH: height, Style: style})
	return body.Text
}

// plain is the style outside a screen's Draw (a test's): no colour.
type plain struct{}

func (plain) UseColor() bool                  { return false }
func (plain) UseASCII() bool                  { return false }
func (plain) FocusColour() lipgloss.Color     { return "" }
func (plain) CursorRowColour() lipgloss.Color { return "" }
