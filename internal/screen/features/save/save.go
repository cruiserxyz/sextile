// Package save is Save, copied from the old screen (play c4607bad
// ui/save_modal.go, ui/originals_ui.go, lookup/savechart.go): ctrl+s or `,s`
// on Now opens a one-field prompt; Enter writes the chart Now shows into the
// charts folder, through store's door, and opens it as Ctrl+O would, copied
// into the session first. Before a write the charts folder's position is
// read: a protected folder refuses under the prompt, a folder at ask asks
// first (Yes, Always, No), and a folder that does not exist asks before it is
// created (decisions 0062 and 0077). The row "Protect the charts folder, or
// not" of Keybindings is here too.
//
//	main ──ctrl+s / ,s──▶ the prompt
//	    the prompt ──Esc──▶ closed; a write already running still lands
//	    the prompt ──Enter──▶ a refusal under it, a question over it, or the write
//	        written ──▶ the prompt closes, one line, the chart opens
//	        refused ──▶ the prompt stays, with the typed name and the refusal
package save

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// The popups' kinds.
const (
	KindPrompt     state.PopupKind = "save"
	KindFirstWrite state.PopupKind = "save-first-write"
	KindFolder     state.PopupKind = "save-folder"
)

// Config is what the screen gives the feature: the charts folder ("" is
// store.ChartsDir() as the prompt opens), the session, nil for a window that
// holds none; how Astrolog makes a chart's record (nil: astrolog.ChartRecord);
// the clause a chart line gives a failure, and a chart's title as a line
// quotes it.
type Config struct {
	Dir     string
	Session *store.SessionHandle
	Record  func(ctx context.Context, c astrolog.ChartToSave) ([]byte, error)
	Reason  func(err error, fallback string) string
	Quote   func(title string) string
}

// Feature is Save and the folder row. The screen runs each by its id, after
// its own gate (blocked): Save only on Now, the folder row once the start is
// over.
func Feature(c Config) door.Feature {
	if c.Record == nil {
		c.Record = astrolog.ChartRecord
	}
	return door.Feature{Name: "save", Commands: []door.Command{
		{ID: keys.BindingSaveChart, Run: func(_ door.Facts, t *door.Act) { t.Push(newPrompt(c)) }},
		{ID: keys.BindingOriginals, Run: c.pressOriginals},
	}, Popups: []door.PopupDecl{
		{Kind: KindPrompt, Title: dialog.TitleSaveChart, Input: door.TextInput, Leave: door.Cancel},
		{Kind: KindFirstWrite, Leave: door.Cancel},
		{Kind: KindFolder, Leave: door.Cancel},
	}}
}

// dir is the charts folder this act is about.
func (c Config) dir() string {
	if c.Dir != "" {
		return c.Dir
	}
	return store.ChartsDir()
}

// Prompt is the save prompt: the name typed, the charts folder it was opened
// on, the last refusal, and whether a write runs.
type Prompt struct {
	c Config
	// dest is the charts folder captured when the prompt opened: the one the
	// astrologer was shown is the one written.
	dest    string
	fields  dialog.Form
	refusal string
	saving  bool

	style  term.Style
	chrome dialog.Chrome
}

// newPrompt is the prompt's one field. Always empty, and with no placeholder:
// every save creates a new file.
func newPrompt(c Config) Prompt {
	return Prompt{c: c, dest: c.dir(), fields: dialog.NewForm(dialog.Field{Label: "Save as: "})}
}

// Typed is the name typed so far; Refusal the refusal under it, "" for none;
// Saving whether a write runs.
func (p Prompt) Typed() string   { return p.fields.Value(0) }
func (p Prompt) Refusal() string { return p.refusal }
func (p Prompt) Saving() bool    { return p.saving }

func (Prompt) Kind() state.PopupKind { return KindPrompt }
func (Prompt) Over() bool            { return false }

// Listed: a form types `?`.
func (Prompt) Listed() bool { return false }

// Lend is the prompt with the screen's style and box chrome.
func (p Prompt) Lend(l door.Lent) door.Popup {
	p.style, p.chrome = l.Style, l.Chrome
	return p
}

// KeyBar is the bar over the prompt: Save while a name is typed and no write
// runs, and Cancel.
func (p Prompt) KeyBar(main keys.Context) keys.Context {
	return keys.Context{Owner: keys.OwnerSaveChart, Style: main.Style, Leader: main.Leader, Table: bindings(),
		Save: keys.SaveFacts{HasName: !p.saving && strings.TrimSpace(p.Typed()) != ""}}
}

// bindings is the prompt's table.
func bindings() []keys.BindingEntry {
	save := keys.BindingEntry{ID: keys.BindingConfirm, Binding: key.NewBinding(key.WithKeys("enter")), Title: "Save", BarKey: "enter", Bar: true}
	cancel := keys.BindingEntry{ID: keys.BindingClose, Binding: key.NewBinding(key.WithKeys("esc")), Title: "Cancel", BarKey: "esc", Bar: true, Pinned: true}
	return keys.TitledLocal([]keys.BindingEntry{save.ShownWhen(func(c keys.Context) bool { return c.Save.HasName }), cancel})
}

// Update is one key while the prompt is on top.
func (p Prompt) Update(f door.Facts, inv uint64, k tea.KeyMsg, t *door.Act) door.Popup {
	shut := protectedRefusal(refusalSaving, p.dest)
	switch keys.MatchBinding(k, bindings()) {
	case keys.BindingConfirm:
		if p.saving || strings.TrimSpace(p.Typed()) == "" {
			return p
		}
		// A name Astrolog could not read back is refused here, before any
		// spawn, with the typed text left in the field.
		if err := astrolog.CheckLabelLength("name", p.Typed()); err != nil {
			p.refusal = err.Error()
			return p
		}
		return p.confirm(f, inv, t)
	case keys.BindingClose:
		// A write already handed to Astrolog finishes, and its result is said
		// when it lands.
		t.Close(inv)
		return p
	}
	// Nothing is typed while a write runs: the name on screen is the one
	// being saved.
	if p.saving {
		return p
	}
	before := p.Typed()
	p.fields, _ = p.fields.UpdateKey(k)
	if p.refusal == shut && p.Typed() != before {
		p.refusal = "" // the folder's refusal ends once the field has changed
	}
	return p
}

// Box draws the prompt through the form: the name field, the destination
// beneath it, and a refusal when there is one.
func (p Prompt) Box(_ door.Facts, w, h int) string {
	return dialog.RenderForm(p.fields, dialog.FormView{
		Title:   dialog.TitleSaveChart,
		Info:    []string{p.destLine()},
		Refusal: p.refusal,
	}, p.style, w, h, p.chrome)
}

// destLine is the line beneath the input: the charts folder with its path
// elided to its last part, then the file the typed name would become. The
// file name is the part being decided, so it is never cut; the Log's line
// after the write carries the full path.
func (p Prompt) destLine() string {
	lead := "…"
	if p.style != nil {
		lead = term.CutMark(p.style)
	}
	dir := lead + "/" + filepath.Base(p.dest)
	if file := slugFile(p.Typed()); file != "" {
		return dir + "/" + file
	}
	return dir
}

// slugFile is the file name the typed name would become, "" when it has none.
func slugFile(typed string) string {
	slug := store.Slugify(typed)
	if slug == "" {
		return ""
	}
	return slug + store.ChartFileExt
}

// firstLine trims a multi-line error down to the sentence a prompt can show.
func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
