// Package settings is the settings popup (decisions 0075, 0076, 0083): the
// settings it can change and those it only shows, drawn as Keybindings is,
// each name right-aligned in the key colour and its value after it, in two
// one group, read from the settings the screen holds (door.Facts.Settings).
// Enter on a row of "Basic" takes the next value, or opens its chooser, writes
// it through the settings file's one writer and, once it is written, puts it
// in force at once (door.Display).
// Where a value comes from stays in the rows (`sextile settings` prints it)
// and is not drawn.
package settings

import (
	"errors"
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	file "github.com/cruiserxyz/sextile/internal/settings"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
	"github.com/cruiserxyz/sextile/internal/ui/menu"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// Kind is the popup on the statechart.
const Kind state.PopupKind = "settings"

// Title is the popup's title (decision 0075).
const Title = "Settings"

// GroupBasic is the popup's group (decision 0083).
const GroupBasic = "Basic"

// groupOf is the popup's group of a settings row, "" for a row the popup
// does not show.
func groupOf(r file.Row) string {
	switch r.Group {
	case file.GroupChangedHere:
		return GroupBasic
	}
	return ""
}

// Config is what the screen gives the popup.
type Config struct {
	// Flags are the start's flags, for the rows set when Sextile starts.
	Flags file.Flags
	// Set writes one setting through the file's one writer (file.Set).
	Set func(key, value string) error
	// SetAll and Unset are the writer's for a default: several keys at once
	// (the Nodes and Lilith pair), and one key taken out (file.SetAll,
	// file.Unset).
	SetAll func(pairs [][2]string) error
	Unset  func(key string) error
	// Read reads the file again after a default's write (file.Read).
	Read func() (file.Settings, bool, error)
	// Write writes the session, for the holds a default makes; nil writes
	// none.
	Write func(sitting.Sitting) error
	// Zone is the computer's time zone by its IANA name (location.HostIANA),
	// typed into Now's city chooser when the popup opens with no charts.
	Zone func() string
	// CommandsKeys are the keys the Commands key may be, in the order its
	// chooser lists them: the keys no key of the screen runs.
	CommandsKeys []string
}

// Feature is the popup, run by `,cs` and its Keybindings row, and Now's city
// chooser alone, run by `,l` and Ctrl+L.
func Feature(c Config) door.Feature {
	if c.Set == nil {
		c.Set = file.Set
	}
	if c.SetAll == nil {
		c.SetAll = file.SetAll
	}
	if c.Unset == nil {
		c.Unset = file.Unset
	}
	if c.Read == nil {
		c.Read = file.Read
	}
	if c.Zone == nil {
		c.Zone = location.HostIANA
	}
	return door.Feature{Name: "settings", Commands: []door.Command{{ID: keys.BindingSettings, Run: c.open}, {ID: keys.BindingOpenAtlas, Run: c.chooseCity}},
		Popups: []door.PopupDecl{{Kind: Kind, Title: Title, Leave: door.Close}}}
}

// open pushes the popup. With no charts (no city yet) its cursor is on Now's
// city and that chooser opens over it, the computer's time zone typed as its
// search (decision 0015): a screen with no city always offers the way to one.
func (c Config) open(f door.Facts, t *door.Act) {
	p := popup{cfg: c, flags: c.Flags, path: file.HomeTilde(file.Path())}
	p.rows = p.rowsIn(f)
	if f.Sitting().HasCharts() {
		t.Push(p)
		return
	}
	p.cursor = max(slices.IndexFunc(p.rows, func(r file.Row) bool { return r.Key == file.KeyPlace }), 0)
	t.Push(p)
	p.pushCity(f, 0, t, location.PreseedFromIANA(c.Zone()))
}

// chooseCity pushes Now's city chooser alone, the one the popup's row opens: a
// choice is written as there, and what the popup's foot would say goes to the
// Log. With no charts it opens as Settings does, on the computer's zone.
func (c Config) chooseCity(f door.Facts, t *door.Act) {
	if !f.Sitting().HasCharts() {
		c.open(f, t)
		return
	}
	popup{cfg: c, flags: c.Flags}.pushCity(f, 0, t, "")
}

// inForce is what only the screen knows of the default aspects and bodies:
// how many are chosen of how many Astrolog lists, resolved at start by the
// rules the chart uses (the popup resolves no name itself). The rows show the
// default, which their chooser changes, not a session's own choice.
func inForce(f door.Facts) file.InForce {
	sit := f.Sitting()
	lens := sit.Lens()
	var in file.InForce
	in.Aspects.Of = len(lens.AspectRegistry.Rows())
	in.Aspects.Chosen = len(sit.DefaultAspects().Selected())
	in.Bodies.Of = len(lens.Registry)
	in.Bodies.Chosen = len(sit.DefaultBodies().Selected())
	return in
}

// astrologsOwn is a row of aspects or bodies whose file list took nothing at
// start (no name resolves): the file has none in force, so Astrolog's own set
// is.
func astrologsOwn(r file.Row, fromFile bool, s file.Settings) file.Row {
	var ok bool
	switch r.Key {
	case "chart.aspects":
		_, ok = s.Aspects()
	case "chart.bodies":
		_, ok = s.Bodies()
	}
	if ok && !fromFile {
		r.Value, r.Origin = "Astrolog's own", file.FromAstrolog
	}
	return r
}

// popup is the open popup: its rows, the cursor (an index into rows) and
// the foot a failed write leaves.
type popup struct {
	cfg   Config
	flags file.Flags
	// rows are the rows as the last key found them: their groups and count
	// are all the key bar needs, and the box is drawn from the facts.
	rows   []file.Row
	cursor int
	path   string
	foot   string

	style  term.Style
	chrome dialog.Chrome
}

// Rows are every setting's row for the settings the screen holds now, with
// where each value comes from: what the program keeps of a row whether or
// not the popup draws it (decision 0083).
func Rows(f door.Facts, flags file.Flags) []file.Row {
	s := f.Settings()
	in := inForce(f)
	sit := f.Sitting()
	rows := s.Rows(flags, in)
	for i, r := range rows {
		switch r.Key {
		case "chart.aspects":
			rows[i] = astrologsOwn(r, sit.DefaultAspects().Explicit, s)
		case "chart.bodies":
			rows[i] = astrologsOwn(r, sit.DefaultBodiesSet(), s)
		}
	}
	return rows
}

// rowsIn are the rows the popup shows: those of its group.
func (p popup) rowsIn(f door.Facts) []file.Row {
	var rows []file.Row
	for _, r := range Rows(f, p.flags) {
		if groupOf(r) != "" {
			rows = append(rows, r)
		}
	}
	return rows
}

func (popup) Kind() state.PopupKind { return Kind }
func (popup) Over() bool            { return false }
func (popup) Listed() bool          { return true }

func (p popup) Lend(l door.Lent) door.Popup {
	p.style, p.chrome = l.Style, l.Chrome
	return p
}

// changes says Enter changes the row under the cursor.
func (p popup) changes() bool {
	return p.cursor < len(p.rows) && groupOf(p.rows[p.cursor]) == GroupBasic
}

// bindings is the popup's table: Change only on a row it changes.
func (p popup) bindings() []keys.BindingEntry {
	changes := p.changes()
	return keys.TitledLocal([]keys.BindingEntry{
		{ID: keys.BindingListUp, Binding: key.NewBinding(key.WithKeys("up")), Title: "Move row up", BarKey: "up"},
		{ID: keys.BindingListDown, Binding: key.NewBinding(key.WithKeys("down")), Title: "Move row down", BarKey: "down"},
		keys.BindingEntry{ID: keys.BindingConfirm, Binding: key.NewBinding(key.WithKeys("enter")), Title: "Change", BarKey: "enter", Bar: true}.
			ShownWhen(func(keys.Context) bool { return changes }),
		{ID: keys.BindingClose, Binding: key.NewBinding(key.WithKeys("esc")), Title: "Close", BarKey: "esc", Bar: true, Pinned: true},
	})
}

func (p popup) KeyBar(main keys.Context) keys.Context {
	return keys.Context{Owner: keys.OwnerSettings, Style: main.Style, Leader: main.Leader, Table: p.bindings(),
		Popup: keys.PopupFacts{Rows: len(p.rows)}}
}

// Update is one key: up and down move, Esc closes, Enter changes a row of
// "Basic" and does nothing on any other.
func (p popup) Update(f door.Facts, inv uint64, k tea.KeyMsg, t *door.Act) door.Popup {
	p.rows = p.rowsIn(f)
	p.cursor = min(p.cursor, len(p.rows)-1)
	switch keys.MatchBinding(k, p.bindings()) {
	case keys.BindingListUp:
		p.cursor = max(p.cursor-1, 0)
	case keys.BindingListDown:
		p.cursor = min(p.cursor+1, len(p.rows)-1)
	case keys.BindingClose:
		t.Close(inv)
	case keys.BindingConfirm:
		if p.changes() {
			p = p.change(f, inv, t)
		}
	}
	return p
}

// change writes the next value of the row under the cursor and, once it is
// written, puts it in force (door.Display). A write that fails changes
// nothing, keeps the old value and says why in the foot (decision 0076).
func (p popup) change(f door.Facts, inv uint64, t *door.Act) popup {
	r := p.rows[p.cursor]
	if p.openDefault(f, inv, r.Key, t) {
		return p
	}
	value := next(r)
	if err := p.cfg.Set(r.Key, value); err != nil {
		p.foot = NotSaved(err)
		return p
	}
	t.Display(displayWith(f.Settings(), r.Key, value))
	p.foot = ""
	return p
}

// next is the value after the row's, as the file writes it.
func next(r file.Row) string {
	switch r.Key {
	case "clock.hours":
		if r.Value == "24 hours" {
			return "12"
		}
		return "24"
	case "clock.dates":
		if r.Value == "Month first" {
			return "day-first"
		}
		return "month-first"
	}
	forms := file.HouseForms
	i := slices.IndexFunc(forms, func(f string) bool { return file.HouseFormWords[f] == r.Value })
	return forms[(i+1)%len(forms)]
}

// displayWith is the three displayed values as s has them with the one just
// written, by its key, in place of its own.
func displayWith(s file.Settings, key, value string) door.Display {
	form, _ := s.HousesShownAs()
	d := door.Display{HouseForm: form, Hours12: s.Hours12(), DayFirst: s.DayFirst()}
	switch key {
	case "chart.houses_shown_as":
		d.HouseForm = value
	case "clock.hours":
		d.Hours12 = value == "12"
	case "clock.dates":
		d.DayFirst = value == "day-first"
	}
	return d
}

// NotSaved is the foot of a write that failed (decision 0076).
func NotSaved(err error) string {
	switch {
	case errors.Is(err, file.ErrBusy):
		return "Not saved: another Sextile window is writing your settings"
	case errors.Is(err, file.ErrForm):
		return "Not saved: your file writes this setting in a form Sextile does not change"
	}
	cause, _, _ := strings.Cut(err.Error(), "\n")
	return "Not saved: " + cause
}

// line is one line of the popup: a group's heading, a row (an index into
// rows), or the blank line and the path that end it.
type line struct {
	heading string
	row     int
	text    string
}

// lines are the popup's lines: each group's heading, then its rows; then a
// blank line and the file's path. nameW is the width of the names' column
// and at the line of the cursor's row.
func (p popup) lines() (lines []line, nameW, at int) {
	for _, r := range p.rows {
		nameW = max(nameW, ansi.StringWidth(r.Words))
	}
	group := ""
	for i, r := range p.rows {
		if g := groupOf(r); g != group {
			group = g
			lines = append(lines, line{heading: g, row: -1})
		}
		if i == p.cursor {
			at = len(lines)
		}
		lines = append(lines, line{row: i})
	}
	return append(lines, line{row: -1}, line{row: -1, text: " " + p.path}), nameW, at
}

// draw is one line as the popup shows it, width cells wide: a name in the
// key colour and its value plain (decision 0083).
func (p popup) draw(l line, nameW int, cursor bool, cfg term.Style, width int) string {
	switch {
	case l.heading != "":
		return menu.KeyHeading(menu.GroupRule+l.heading, nameW, cfg, width)
	case l.row < 0:
		return menu.Note(l.text, width, cfg)
	}
	r := p.rows[l.row]
	return menu.Row(menu.RowSpec{Left: menu.KeyRow(r.Words, r.Value, nameW, cursor, false, cfg), Cursor: cursor}, cfg, width)
}

func (p popup) Box(f door.Facts, w, h int) string {
	cfg := p.style
	p.rows = p.rowsIn(f)
	lines, nameW, at := p.lines()
	width := 0
	for _, l := range lines {
		switch {
		case l.heading != "":
			width = max(width, nameW+2+ansi.StringWidth(menu.GroupRule+l.heading)+1)
		case l.row < 0:
			width = max(width, ansi.StringWidth(l.text)+1)
		default:
			r := p.rows[l.row]
			width = max(width, menu.RowWidth(menu.RowSpec{Left: menu.KeyRow(r.Words, r.Value, nameW, false, false, cfg)}, cfg)+1)
		}
	}
	b := dialog.Box{Title: Title, Fit: dialog.Fit{Width: width, Rows: len(lines)}, Whole: true, Zone: true, Message: p.foot}
	return dialog.Render(b, cfg, w, h, p.chrome, func(width, height int) string {
		out := make([]string, 0, len(lines))
		for i, l := range lines {
			out = append(out, p.draw(l, nameW, i == at, cfg, width))
		}
		if height < len(out) {
			// the box took over the band: keep the cursor's row in view
			from := min(max(at-height+1, 0), len(out)-height)
			out = out[from : from+height]
		}
		return strings.Join(out, "\n")
	})
}
