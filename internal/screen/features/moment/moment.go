// Package moment is Go to a moment: ctrl+d or `,d` opens a date and a time,
// typed as digits, and Enter moves Now there. Nothing else moves: the place is
// Now's, and no chart is written.
//
//	main ──ctrl+d / ,d──▶ the popup, on Now's date and time at Now's place
//	    ──Esc──▶ closed, nothing changed
//	    ──Enter, the parts as they opened──▶ closed, Now as it was
//	    ──Enter, another moment──▶ closed, Now is there (door.Act.GoTo)
//	    ──Enter, no moment──▶ nothing; the line under the parts says why
package moment

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// Kind is the popup's kind.
const Kind state.PopupKind = "go-to-moment"

// Config is what the screen gives the feature: Show is a moment at Now's place
// in the Chart panel's words.
type Config struct {
	Show func(f door.Facts, at time.Time) string
}

// Feature is Go to a moment. The screen runs it by its id, after its own gate
// (blocked).
func Feature(c Config) door.Feature {
	return door.Feature{Name: "moment", Commands: []door.Command{
		{ID: keys.BindingGoToMoment, Run: func(f door.Facts, t *door.Act) {
			now := f.Sitting()
			was := partsOf(question.WallAt(now.Target(), now.Place()).Fields)
			t.Push(Popup{c: c, was: was, from: now.Target(), field: field{parts: was}})
		}},
	}, Popups: []door.PopupDecl{{Kind: Kind, Title: dialog.TitleMoment, Input: door.DigitInput, Leave: door.Cancel}}}
}

// Popup is the popup's value: the date and time being typed, and Now's as they
// were last the same.
type Popup struct {
	c     Config
	field field
	was   parts
	// from is the Now that was is read from. left says Now went on from it
	// under changed parts: they are no longer Now's, whatever they read. Lend
	// works it out from from each time, so no drawing has to be kept for it.
	from time.Time
	left bool

	answer answer
	style  term.Style
	chrome dialog.Chrome
}

// answer is what the parts are now. The line under them, the key bar and
// Enter all read this one, so what is shown is what Enter does.
type answer struct {
	// at is the moment; zero when the parts are none, and reason says why.
	at     time.Time
	reason reason
	// still says the parts are Now's own: Enter only closes.
	still bool
	// twice says the place's clock showed this time twice; at is the first.
	twice bool
}

func (Popup) Kind() state.PopupKind { return Kind }
func (Popup) Over() bool            { return false }

// Listed: a popup that is typed into takes `?`, as the other forms do.
func (Popup) Listed() bool { return false }

// Lend is the popup with the screen's style, and the answer to its parts at
// Now's place. While the parts are Now's, they follow Now; once Now moved on
// under changed parts, they never are again.
func (p Popup) Lend(l door.Lent) door.Popup {
	p.style, p.chrome = l.Style, l.Chrome
	now, place := l.Facts.Sitting().Target(), l.Facts.Sitting().Place()
	is := partsOf(question.WallAt(now, place).Fields)
	switch {
	case p.left:
	case p.field.parts == p.was:
		p.field.parts, p.was, p.from = is, is, now
	case is != p.was || now.Sub(p.from).Abs() >= time.Minute:
		p.left = true
	}
	p.answer = p.answerAt(now, place)
	return p
}

// isStill says the parts are the ones Now had, however they came to be.
func (p Popup) isStill() bool {
	_, gap := p.field.parts.empty()
	return !p.left && !gap && p.field.parts.fields() == p.was.fields()
}

// answerAt is the answer to the parts with Now at now.
func (p Popup) answerAt(now time.Time, place location.PlaceInfo) answer {
	if e, ok := p.field.parts.empty(); ok {
		return answer{reason: emptyPart(p.field.parts, e)}
	}
	if p.isStill() {
		return answer{at: now, still: true}
	}
	m := question.MomentAt(p.field.parts.fields(), place)
	if m.Fault != question.MomentOK {
		return answer{reason: reasonOf(p.field.parts, m, place)}
	}
	return answer{at: m.At, twice: m.Twice}
}

// KeyBar is the bar over the popup: Go while the parts are a moment.
func (p Popup) KeyBar(main keys.Context) keys.Context {
	return keys.Context{Owner: keys.OwnerMoment, Style: main.Style, Leader: main.Leader, Table: bindings(),
		Moment: keys.MomentFacts{Goes: !p.answer.at.IsZero()}}
}

// bindings is the popup's table. Typing, Backspace and the separators are the
// field's (field.typed).
func bindings() []keys.BindingEntry {
	return keys.TitledLocal([]keys.BindingEntry{
		keys.Confirm("Go").ShownWhen(func(c keys.Context) bool { return c.Moment.Goes }),
		{ID: keys.BindingNextField, Binding: key.NewBinding(key.WithKeys("tab", "right")), Title: "Next part", BarTitle: "Next", BarKey: "tab", Bar: true},
		{ID: keys.BindingPrevField, Binding: key.NewBinding(key.WithKeys("shift+tab", "left")), Title: "Previous part", BarKey: "shift+tab"},
		{ID: keys.BindingListUp, Binding: key.NewBinding(key.WithKeys("up")), Title: "One more", BarTitle: "Change", BarKey: "up/down", Bar: true},
		{ID: keys.BindingListDown, Binding: key.NewBinding(key.WithKeys("down")), Title: "One less", BarKey: "down"},
		keys.CloseOn("Cancel"),
	})
}

// Update is one key while the popup is on top.
func (p Popup) Update(_ door.Facts, inv uint64, k tea.KeyMsg, t *door.Act) door.Popup {
	switch keys.MatchBinding(k, bindings()) {
	case keys.BindingConfirm:
		if p.answer.at.IsZero() {
			return p
		}
		t.Close(inv)
		if !p.answer.still {
			t.GoTo(p.answer.at)
		}
		return p
	case keys.BindingClose:
		t.Close(inv)
		return p
	case keys.BindingNextField:
		p.field = p.field.to(p.field.at + 1)
		return p
	case keys.BindingPrevField:
		p.field = p.field.to(p.field.at - 1)
		return p
	case keys.BindingListUp:
		p.field = p.field.changed(+1, p.was)
		return p
	case keys.BindingListDown:
		p.field = p.field.changed(-1, p.was)
		return p
	}
	switch k.Type {
	case tea.KeyBackspace, tea.KeyCtrlH: // ^H is Backspace on some terminals
		p.field = p.field.erased()
	case tea.KeySpace:
		p.field = p.field.typed(' ')
	case tea.KeyRunes:
		if k.Alt {
			return p
		}
		for _, r := range k.Runes { // a paste arrives as one key
			p.field = p.field.typed(r)
		}
	}
	return p
}

// boxWidth is the cells the popup has for its lines: a whole refusal's, from
// the moment it opens.
const boxWidth = dialog.RefusalRoom

// Box is the popup: the parts, a blank row, and the moment they are or why
// they are none.
func (p Popup) Box(f door.Facts, w, h int) string {
	box := dialog.Box{Title: dialog.TitleMoment, Whole: true, Fit: dialog.Fit{Width: boxWidth, Rows: 1}}
	width := dialog.ContentWidth(box, p.style, w)
	lines := append([]string{p.partsLine(), ""}, p.below(f, width)...)
	box.Fit = dialog.Fit{Width: width, Rows: len(lines)}
	return dialog.Render(box, p.style, w, h, p.chrome, func(width, height int) string {
		out := make([]string, height)
		for i := range min(height, len(lines)) {
			out[i] = term.FitLine(lines[i], width, p.style)
		}
		return strings.Join(out, "\n")
	})
}

// partsLine is the date and the time, the part under the cursor marked, and
// beside the date its year BC and its calendar where the digits leave them
// unsaid.
func (p Popup) partsLine() string {
	v := p.field.parts
	draw := func(q part) string { return p.marked(q, v.shown(q)) }
	date := draw(year) + "-" + draw(month) + "-" + draw(day)
	if n := note(v); n != "" {
		date += "  " + n
	}
	return p.label("Date") + "  " + date + "   " + p.label("Time") + "  " + draw(hour) + ":" + draw(minute)
}

// marked is s, part q's digits, as drawn: in reverse video under the cursor,
// in brackets there without colours.
func (p Popup) marked(q part, s string) string {
	switch {
	case q != p.field.at:
		return s
	case !p.style.UseColor():
		return "[" + s + "]"
	}
	return term.SGRReverse + s + term.SGRReset
}

// note is what the digits of the date leave unsaid: the year BC of a year
// below 1, and the Julian calendar, which ended on 4 October 1582.
func note(v parts) string {
	var out []string
	y, ok := v.number(year)
	if !ok {
		return ""
	}
	cal, d := astrolog.AstrologCalendar{}, v.fields()
	// a date still open is Julian when its last day is
	if d.Month == 0 {
		d.Month, d.Day = 12, 31
	} else if d.Day == 0 {
		d.Day = cal.DaysInMonth(y, d.Month)
	}
	if y < 1 {
		out = append(out, fmt.Sprintf("%d BC", 1-y))
	}
	if cal.Julian(d) && !cal.ReformGap(d) {
		out = append(out, "Julian")
	}
	if len(out) == 0 {
		return ""
	}
	return "(" + strings.Join(out, ", ") + ")"
}

// label is a label as the screen draws one, apart from the facts beside it.
func (p Popup) label(s string) string { return term.KeyText(s, p.style) }

// below is what stands under the parts, in lines of width.
func (p Popup) below(f door.Facts, width int) []string {
	a := p.answer
	if a.at.IsZero() {
		return p.said(a.reason, !a.reason.open, width)
	}
	out := []string{term.CutRight(p.c.Show(f, a.at), width, p.style)}
	if a.twice {
		out = append(out, p.said(cameTwice(p.field.parts), false, width)...)
	}
	return out
}

// said is r in lines of width, `[object]` in the label's colour, and in a
// failure's when failed.
func (p Popup) said(r reason, failed bool, width int) []string {
	object, draw := "["+r.object+"]", term.KeyText
	if failed {
		draw = term.FailedText
		if !p.style.UseColor() {
			width -= len(term.ErrorLinePrefix)
		}
	}
	lines := dialog.MessageLines(object+" "+r.fact, width)
	if rest, ok := strings.CutPrefix(lines[0], object); ok {
		lines[0] = draw(object, p.style) + rest
	}
	return lines
}
