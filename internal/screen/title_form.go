package screen

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/ask"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
)

// The title form, copied from the old screen (play c4607bad ui/title_form.go,
// its session branch): an untitled chart picked asks for a title first.
//
//	the chart list ──Enter on an untitled chart──▶ the form opens over it
//	    the form ──Esc──▶ the list as it was; nothing opens
//	    the form ──Enter with no title──▶ the pick, as without the form
//	    the form ──Enter with a title──▶ the session's copy is retitled
//	        written ──▶ the pick, under the new title
//	        refused ──▶ the form stays open, with the refusal
//
// ctrl+r in the list opens the same form as a rename, holding what the
// chart states now, and it differs only at the ends:
//
//	the chart list ──ctrl+r──▶ the form (rename)
//	    ──Esc, Enter with no title, or nothing changed──▶ the list as it was
//	    written ──▶ the list, read again, the cursor on the chart; an open
//	                chart takes the new title in place; nothing opens
//
// A chart the session holds starts the form from its copy, which is read
// first: the newest ctrl+r wins, and Esc in the list fences the read.
//
// The write changes the session's copy of the chart, never the charts
// folder. It is a writer: Esc while it runs closes the form, and its result
// is still said in the Log once, without opening the chart. For a chart of a
// batch of ticked charts Esc is the empty title: the chart opens under its
// file name and the batch goes on.

// kindChartTitle is the form's kind on the statechart.
const kindChartTitle state.PopupKind = "chart-title"

// titleForm is the form's value on the stack.
type titleForm struct {
	fields  dialog.Form
	refusal string // the last Enter's refusal; the form stays open and says it
	saving  bool   // the write runs: only Esc acts, the name on screen is the one written
	chart   store.NamedChart
	batch   bool // asked after other ticked charts opened: Esc skips this one
	rename  bool // opened by ctrl+r: a write returns to the list
	// proposed is the nearest atlas city the place name was filled with, for
	// a file that states no place.
	proposed string
	chain    pickChain

	cfg Config // lent when it draws (Lend)
	// do is what this key asks of the screen (takeRequest).
	do titleDo
}

// titleDo is what a key of the form asks of the screen.
type titleDo int

const (
	titleStay  titleDo = iota
	titleBack          // Esc
	titleSkip          // Enter with no title: the pick as it is
	titleWrite         // Enter with a title and a place
)

func (titleForm) Kind() state.PopupKind { return kindChartTitle }
func (titleForm) Over() bool            { return false }

// Listed: a form types `?`.
func (titleForm) Listed() bool { return false }

func (p titleForm) Box(_ door.Facts, w, h int) string { return renderTitleForm(p, p.cfg, w, h) }

// noTitleRefusal is said when Enter has a place name typed and no title: a
// place name is written only with a title, so the typing is kept.
const noTitleRefusal = "Add a title to save the place name."

// emptyPlaceRefusal is said when the chart states no place and none was typed:
// Astrolog cannot be asked to write an empty one.
const emptyPlaceRefusal = "Add a place to save this title."

// titlePlaceField is the form's Place field.
const titlePlaceField = 1

// The form's labels, padded so the values start in one column.
const (
	titleLabel  = "Title:       "
	placeLabel  = "Place name:  "
	coordsLabel = "Coordinates: "
)

// newTitleForm is the form's fields for c: the Title empty with the chart's
// current name as its hint, the Place name holding the file's own place label.
func newTitleForm(c store.NamedChart) dialog.Form {
	return dialog.NewForm(dialog.Field{Label: titleLabel, Placeholder: c.Name}, dialog.Field{Label: placeLabel, Value: c.PlaceLabel})
}

// titleFixed is the form's coordinates line: the file's, shown and never
// changed.
func titleFixed(c store.NamedChart) []dialog.FixedLine {
	return []dialog.FixedLine{{Label: coordsLabel, Value: question.CoordinateWords(c.Place.Lon, c.Place.Lat), Note: "from the file, not changed here"}}
}

// openTitleForm opens the form over the list for c.
func (m Model) openTitleForm(ch pickChain, c store.NamedChart, batch bool) Model {
	return m.pushTitleForm(titleForm{fields: newTitleForm(c), chart: c, batch: batch, chain: ch})
}

// currentTitle is the title c's file states, "" for an untitled chart, whose
// name is only its file stem standing in.
func currentTitle(c store.NamedChart) string {
	if c.Untitled {
		return ""
	}
	return c.Name
}

// openRenameForm is ctrl+r on c in the list inv: both fields hold what the
// file states now, as values to edit; an untitled chart's Title is empty and
// hints its current name, as the pick's form does. A row that is no chart
// file has nothing to rename.
func (m Model) openRenameForm(inv uint64, c store.NamedChart) Model {
	if c.Source.Kind != store.ChartKindFile {
		return m
	}
	f := newTitleForm(c)
	f.Fields[0].Value = currentTitle(c)
	return m.pushTitleForm(titleForm{fields: f, chart: c, rename: true, chain: pickChain{list: inv, sitting: m.sit.ID()}})
}

// pushTitleForm opens the form p. Opening it is a pick: a read still running
// from an earlier pick, or for an earlier rename, lands nowhere. A file that
// states no place gets the nearest atlas city as its place name.
func (m Model) pushTitleForm(p titleForm) Model {
	m = m.withChartRows()
	m.charts.read.Fence()
	m.charts.copy.Fence()
	m = m.unseeded(p.chain.list)
	c := p.chart
	if c.PlaceLabel == "" && m.atlas != nil {
		if near, ok := location.NearestIn(m.atlas, c.Place.Lon, c.Place.Lat); ok {
			p.proposed = near.Display()
			p.fields.Fields[titlePlaceField].Value = p.proposed
		}
	}
	return m.act(func(t *door.Act) { t.Push(p) })
}

// chartTitleBindings is the form's table. Esc goes back to the list, or, for
// a chart of a batch of ticked charts, opens it under the name the list
// shows; Enter with an empty title opens the chart without one.
func chartTitleBindings() []keys.BindingEntry {
	back := keys.CloseOn("Back")
	back.TitleFn = func(c keys.Context) string {
		if c.Picker.InBatch {
			return "Use the file name"
		}
		return "Back"
	}
	return keys.TitledLocal([]keys.BindingEntry{
		{ID: keys.BindingNextField, Binding: key.NewBinding(key.WithKeys("tab")), Title: "Next field", BarKey: "tab", Bar: true},
		{ID: keys.BindingPrevField, Binding: key.NewBinding(key.WithKeys("shift+tab")), Title: "Previous field", BarKey: "shift+tab"},
		keys.Confirm("Save title"),
		back,
	})
}

// Lend is the form with the screen's style.
func (p titleForm) Lend(l door.Lent) door.Popup {
	p.cfg, _ = l.Style.(Config)
	return p
}

// KeyBar is the bar's context over the form: c is the main screen's.
func (p titleForm) KeyBar(c keys.Context) keys.Context {
	return keys.Context{Owner: keys.OwnerChartTitle, Style: c.Style, Leader: c.Leader, Table: chartTitleBindings(),
		Picker: keys.PickerFacts{InBatch: p.batch}}
}

// Update is one key while the form is on top.
func (p titleForm) Update(_ door.Facts, _ uint64, msg tea.KeyMsg, _ *door.Act) door.Popup {
	id := keys.MatchBinding(msg, chartTitleBindings())
	if id == keys.BindingClose {
		p.do = titleBack
		return p
	}
	if p.saving {
		return p
	}
	switch id {
	case keys.BindingNextField:
		p.fields = p.fields.NextField()
	case keys.BindingPrevField:
		p.fields = p.fields.PrevField()
	case keys.BindingConfirm:
		return p.confirm()
	default:
		p.fields, _ = p.fields.UpdateKey(msg)
	}
	return p
}

// values are the typed title and place, the place the file's own when none
// was typed.
func (p titleForm) values() (title, place string) {
	title = strings.TrimSpace(p.fields.Value(0))
	place = strings.TrimSpace(p.fields.Value(titlePlaceField))
	if place == "" {
		place = p.chart.PlaceLabel
	}
	return title, place
}

// confirm is Enter: an empty title skips, a refusal stays in the form, a
// filled form asks the write.
func (p titleForm) confirm() titleForm {
	title := strings.TrimSpace(p.fields.Value(0))
	typed := strings.TrimSpace(p.fields.Value(titlePlaceField))
	if title == "" {
		if typed != "" && typed != p.proposed && typed != p.chart.PlaceLabel {
			p.refusal = noTitleRefusal
			p.fields.Focus = 0
			return p
		}
		p.do = titleSkip
		return p
	}
	_, place := p.values()
	if p.rename && title == currentTitle(p.chart) && place == p.chart.PlaceLabel {
		p.do = titleBack // nothing to rename: nothing is written
		return p
	}
	if place == "" {
		p.refusal = emptyPlaceRefusal
		p.fields.Focus = titlePlaceField
		return p
	}
	for _, l := range []struct {
		what  string
		s     string
		field int
	}{{"title", title, 0}, {"place", place, titlePlaceField}} {
		if err := question.CheckLabelLength(l.what, l.s); err != nil {
			p.refusal = err.Error()
			p.fields.Focus = l.field
			return p
		}
	}
	p.refusal = ""
	p.do = titleWrite
	return p
}

// titleRequest runs what a key of the form inv asked.
func (m Model) titleRequest(inv uint64, do titleDo) Model {
	p, ok := m.popups[inv].(titleForm)
	if !ok {
		return m
	}
	switch do {
	case titleBack:
		return m.titleBack(inv, p)
	case titleSkip:
		if p.rename {
			return m.titleBack(inv, p) // a rename began in the list, not at a pick
		}
		return m.skipTitle(inv, p)
	case titleWrite:
		return m.startTitleWrite(inv, p)
	}
	return m
}

// titleBack is Esc: the list comes back as the pick left it, and nothing is
// read. A write already running finishes, and its result is said without
// opening the chart. In a batch Esc opens the chart under its name in the
// list, as an empty title does, and the batch goes on.
func (m Model) titleBack(inv uint64, p titleForm) Model {
	if p.batch && !p.saving {
		return m.skipTitle(inv, p)
	}
	m = m.act(func(t *door.Act) { t.Close(inv) })
	if p.batch {
		var more bool
		if m, more = m.nextTicked(p.chain); !more {
			m = m.closeList(p.chain)
		}
	}
	return m
}

// skipTitle is the pick as without the form: the read of the chart as listed.
func (m Model) skipTitle(inv uint64, p titleForm) Model {
	m = m.act(func(t *door.Act) { t.Close(inv) })
	return m.resolvePick(p.chain, p.chart)
}

// titleWritten is one finished retitle, for the form of invocation inv.
type titleWritten struct {
	inv    uint64
	chain  pickChain
	chart  store.NamedChart // the row as it was picked
	rename bool
	r      question.Retitled
}

// startTitleWrite hands the typed values to the write: the session's copy is
// retitled. A window with no session writes nothing.
func (m Model) startTitleWrite(inv uint64, p titleForm) Model {
	if m.opt.Session == nil {
		p.refusal = firstLine(errNoSession.Error())
		return m.setPopup(inv, p).sayChartError("the chart was not renamed, " + failureReason(errNoSession, firstLine(errNoSession.Error())))
	}
	title, place := p.values()
	p.saving = true
	m = m.withChartRows().setPopup(inv, p)
	h, c, ch, rename := m.opt.Session, p.chart, p.chain, p.rename
	m.charts.title.Want(inv, func(ctx context.Context) (titleWritten, error) {
		r, err := question.RetitleCopy(ctx, h, c, title, place)
		return titleWritten{inv: inv, chain: ch, chart: c, rename: rename, r: r}, err
	})
	return m
}

// onTitleWritten folds a finished write back in. With its form open a
// failure keeps the form, typed values intact, with the reason as its
// refusal; a success says one line and opens the chart under the title
// Astrolog recorded, through the read a pick uses, or, for a rename, returns
// to the list read again. With its form gone the result is said once and
// opens nothing; a renamed chart that is open takes its new title.
func (m Model) onTitleWritten(l ask.Landing[uint64, titleWritten]) Model {
	v := l.Value
	failed := func(m Model) Model {
		return m.sayChartError("the chart was not renamed, " + failureReason(l.Err, firstLine(l.Err.Error())))
	}
	p, open := m.popups[v.inv].(titleForm)
	if !open || !p.saving {
		if l.Err != nil {
			return failed(m)
		}
		m = m.sayTitled(v.r)
		if v.rename {
			m = m.renamed(v.r, v.chain.sitting)
		}
		return m
	}
	p.saving = false
	if l.Err != nil {
		p.refusal = firstLine(l.Err.Error())
		if errors.Is(l.Err, store.ErrChartChanged) {
			p.refusal = fmt.Sprintf("%s changed since the list was read — reopen the picker", v.chart.Source.File)
		}
		return failed(m.setPopup(v.inv, p))
	}
	m = m.sayTitled(v.r).act(func(t *door.Act) { t.Close(v.inv) })
	if v.rename {
		m = m.renamed(v.r, v.chain.sitting)
		if l, ok := m.chartListAt(v.chain.list); ok {
			m = m.setPopup(v.chain.list, l.reloaded(m.originName(v.r.File))).loadList(v.chain.list)
		}
		return m
	}
	return m.resolvePick(v.chain, v.r.Row)
}

// renamed gives every open chart that holds the renamed file its new title,
// in place: a rename never moves a moment or
// a coordinate, so nothing else of the chart changes.
func (m Model) renamed(r question.Retitled, under uint64) Model {
	slots := m.sit.Slots()
	if slots == nil {
		return m
	}
	return m.act(func(t *door.Act) {
		for _, slot := range slots.All()[:slots.AnchoredCount()] {
			was := slot.Chart
			if was.Source.Kind != store.ChartKindFile || was.Source.File != r.File || was.ID != r.ID {
				continue
			}
			c := was
			c.Name, c.Label = r.Name, renamedLabel(slot, r)
			if r.Record != "" {
				c.Record, c.Clock = r.Record, r.Clock
			}
			t.Sitting(sitting.ChartReplaced{Was: was, Chart: c, Sitting: under})
		}
	})
}

// renamedLabel is the report label a chart carries after its file was
// retitled: the new title with the place text the chart's own line shows. A
// file that now carries no title sends none.
func renamedLabel(slot *store.Slot, r question.Retitled) store.ReportLabel {
	if r.Name == "" {
		return store.ReportLabel{}
	}
	return store.ReportLabel{Name: r.Name, Place: slot.Location.Display()}
}

// renameSeed is the chart row a rename's form starts from: the list's row
// with the title and place the session's copy holds now.
type renameSeed struct {
	inv uint64
	row store.NamedChart
}

// renameFromList is ctrl+r in the list inv. A chart the session holds is
// renamed in its copy, so the form starts from the copy, read first; any
// other opens on the list's row. A window with no session opens the form
// too: its write is refused (startTitleWrite).
func (m Model) renameFromList(inv uint64) Model {
	p, ok := m.chartListAt(inv)
	if !ok || !p.renames() {
		return m
	}
	picked := p.Matches[p.Cursor]
	m = m.withChartRows()
	if h := m.opt.Session; h != nil {
		if cp, ok := h.CopyOf(filepath.Base(picked.Source.File)); ok {
			p.seed = m.charts.seed.Identity(picked.Source.File, func(ctx context.Context) (renameSeed, error) {
				return renameSeed{inv: inv, row: seededRow(ctx, h.Dir(), cp.File, picked)}, nil
			})
			return m.setPopup(inv, p)
		}
	}
	return m.openRenameForm(inv, picked)
}

// unseeded is m with no read for a rename's form wanted in the list inv: an
// answer already decided lands nowhere.
func (m Model) unseeded(inv uint64) Model {
	m.charts.seed.Fence()
	if p, ok := m.chartListAt(inv); ok && p.seed != 0 {
		p.seed = 0
		m = m.setPopup(inv, p)
	}
	return m
}

// seededRow is picked with the title and place its copy in dir holds; picked
// as it is when the copy cannot be read.
func seededRow(ctx context.Context, dir, file string, picked store.NamedChart) store.NamedChart {
	p, err := question.ReadChartFileIn(ctx, dir, file)
	if err != nil {
		return picked
	}
	row := picked
	row.PlaceLabel = p.Label.Place
	row.Untitled = p.Label.Name == ""
	if !row.Untitled {
		row.Name = p.Label.Name
	}
	return row
}

// onRenameSeeded opens the rename form on the copy's own words: the newest
// ctrl+r's, while its list is open and no title form is.
func (m Model) onRenameSeeded(l ask.Landing[string, renameSeed]) Model {
	if p, ok := m.chartListAt(l.Value.inv); !ok || p.seed != l.Want || !l.Current || l.Err != nil {
		return m
	}
	if slices.ContainsFunc(m.st.Popups(), func(p state.Popup) bool { return p.Kind == kindChartTitle }) {
		return m
	}
	return m.openRenameForm(l.Value.inv, l.Value.row)
}

// sayTitled is the one line a finished title write leaves, open or late.
func (m Model) sayTitled(r question.Retitled) Model {
	return m.sayChart(m.originName(r.File) + " is now named " + strconv.Quote(r.Name))
}

// firstLine is the first line of s: the sentence a form can show.
func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// titleInfo is the form's line beneath the rule: what it asks for. With
// colour the Title field's placeholder shows the chart's current name; without
// colour no placeholder is drawn, so the line names the file.
func titleInfo(c store.NamedChart, rename bool, cfg Config) []string {
	what := "a chart title"
	switch {
	case rename:
		what = "a new title or place"
	case !c.Untitled:
		what = "a place"
	}
	if cfg.UseColor() {
		return []string{"Please enter " + what + "."}
	}
	return []string{"Please enter " + what + " for " + c.Source.File + "."}
}

// renderTitleForm draws the form.
func renderTitleForm(p titleForm, cfg Config, termW, termH int) string {
	info := titleInfo(p.chart, p.rename, cfg)
	if place := strings.TrimSpace(p.fields.Value(titlePlaceField)); p.proposed != "" && place == p.proposed {
		info = []string{"The nearest city is proposed as the place name."}
	}
	return dialog.RenderForm(p.fields, dialog.FormView{
		Title:    dialog.TitleNameChart,
		Fixed:    titleFixed(p.chart),
		Info:     info,
		WrapInfo: true,
		Refusal:  p.refusal,
	}, cfg, termW, termH, popupChrome(cfg))
}
