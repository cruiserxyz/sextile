package settings

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/features/choosers"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	file "github.com/cruiserxyz/sextile/internal/settings"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

type plainStyle struct{}

func (plainStyle) UseColor() bool                  { return false }
func (plainStyle) UseASCII() bool                  { return false }
func (plainStyle) FocusColour() lipgloss.Color     { return term.DefaultFocusColour }
func (plainStyle) CursorRowColour() lipgloss.Color { return term.DefaultCursorRowColour }

var testChrome = dialog.Chrome{
	TopEdge: func(width int, title string, _ lipgloss.Color, left, right, dash string) string {
		return left + dash + title + strings.Repeat(dash, max(width-3-len([]rune(title)), 0)) + right
	},
	Dim: func(s string) string { return s },
}

var (
	up    = tea.KeyMsg{Type: tea.KeyUp}
	down  = tea.KeyMsg{Type: tea.KeyDown}
	enter = tea.KeyMsg{Type: tea.KeyEnter}
	esc   = tea.KeyMsg{Type: tea.KeyEsc}
)

// home is a sandbox: HOME, the settings folder under it, a preferences.yaml
// and settings.toml of the given text. It returns the config folder.
func home(t *testing.T, settingsText string) string {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("NO_COLOR", "")
	t.Setenv("SEXTILE_COLOR", "")
	t.Setenv("SEXTILE_CHARTS_DIR", "")
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("SEXTILE_DEV_CHARTS_DIR", "")
	t.Setenv("XDG_STATE_HOME", "")
	if err := os.MkdirAll(file.Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(file.Dir(), "preferences.yaml"), "version: 1\nhouse_display: marked\n")
	write(t, file.Path(), settingsText)
	return h
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// held is the facts of a screen with charts holding the settings file as it
// is now.
func held(t *testing.T) door.Facts {
	t.Helper()
	slots, err := store.NewSlots(time.Date(2026, 12, 10, 7, 0, 0, 0, time.UTC),
		location.PlaceInfo{Name: "Berlin", Country: "DE", Lat: 52.52, Lon: 13.405, TZ: "Europe/Berlin"})
	if err != nil {
		t.Fatal(err)
	}
	return heldBy(t, sitting.Apply(sitting.New(), sitting.ChartsSetUp{Slots: slots}))
}

// heldBy is held with the sitting sit.
func heldBy(t *testing.T, sit sitting.Sitting) door.Facts {
	t.Helper()
	s, _, err := file.Read()
	if err != nil {
		t.Fatal(err)
	}
	return door.NewFacts(sit, state.State{}, nil, 132, 40).WithSettings(s)
}

// With no charts (no city) `,cs` pushes the popup with its cursor on Now's
// city, then the city chooser over it, the computer's zone typed as its
// search (decision 0015).
func TestWithNoChartsSettingsOpensOnNowsCity(t *testing.T) {
	home(t, "version = 1\n")
	f := heldBy(t, sitting.New())
	act := door.ActOf(func(a *door.Act) {
		Feature(Config{Zone: func() string { return "America/New_York" }}).Commands[0].Run(f, a)
	})
	ops := act.Ops()
	if len(ops) != 2 {
		t.Fatalf("`,cs` did %d things, want two pushes", len(ops))
	}
	under, ok := ops[0].(door.PushOp)
	if !ok || under.Popup.Kind() != Kind {
		t.Fatalf("first `,cs` did %#v", ops[0])
	}
	if p := under.Popup.(popup); p.rows[p.cursor].Key != file.KeyPlace {
		t.Errorf("the cursor is on %q, want Default city", p.rows[p.cursor].Words)
	}
	over, ok := ops[1].(door.PushOp)
	if !ok || over.Popup.Kind() != choosers.KindCity {
		t.Fatalf("then `,cs` did %#v", ops[1])
	}
	lent := over.Popup.(door.Lender).Lend(door.Lent{Style: plainStyle{}, Chrome: testChrome})
	if box := ansi.Strip(lent.Box(f, 132, 40)); !strings.Contains(box, "New York") {
		t.Errorf("the chooser's search is not New York:\n%s", box)
	}
}

// opened is the popup `,cs` pushes, for the file as it is now, lent a plain
// style.
func opened(t *testing.T, c Config) (popup, door.Facts) {
	t.Helper()
	f := held(t)
	act := door.ActOf(func(a *door.Act) { Feature(c).Commands[0].Run(f, a) })
	ops := act.Ops()
	if len(ops) != 1 {
		t.Fatalf("`,cs` did %d things, want one push", len(ops))
	}
	push, ok := ops[0].(door.PushOp)
	if !ok || push.Popup.Kind() != Kind {
		t.Fatalf("`,cs` did %#v", ops[0])
	}
	return push.Popup.(door.Lender).Lend(door.Lent{Style: plainStyle{}, Chrome: testChrome}).(popup), f
}

func (p popup) key(f door.Facts, k tea.KeyMsg) (popup, []door.Op) {
	act := &door.Act{}
	next := p.Update(f, 1, k, act)
	return next.(popup), act.Ops()
}

func (p popup) bar() string {
	var parts []string
	for _, e := range p.KeyBar(keys.Context{}).Table {
		if e.Bar && (e.When == nil || e.When(keys.Context{})) {
			parts = append(parts, e.Title+": <"+e.BarKey+">")
		}
	}
	return " " + strings.Join(parts, " | ")
}

// The popup draws the box of decisions 0083 and 0086 for a known file: its
// group under its rule, the five defaults and Default city under "Basic", each
// name right-aligned before its value, no word
// of where a value comes from, no row of a group that left the popup, then a
// blank line and the file's path with the home folder as `~`.
func TestThePopupDrawsTheDecidedRows(t *testing.T) {
	home(t, "version = 1\n[place]\nname = \"Berlin\"\ncountry = \"DE\"\nzone = \"Europe/Berlin\"\n[clock]\ndates = \"month-first\"\n[symbols.aspects]\nQuintile = \"Q\"\n")
	p, f := opened(t, Config{})
	box := ansi.Strip(p.Box(f, 132, 40))
	rows := strings.Split(box, "\n")
	if !strings.Contains(rows[0], "Settings") {
		t.Fatalf("the title is not Settings:\n%s", box)
	}
	var lines []string
	for _, l := range rows[1 : len(rows)-1] {
		lines = append(lines, strings.TrimRight(strings.TrimSuffix(strings.TrimPrefix(l, "│"), "│"), " "))
	}
	want := []string{
		"                     ─── Basic",
		"  ▶    Houses shown as Angularity at a glance",
		"                 Clock 24 hours",
		"                 Dates Month first",
		"                Houses Whole Sign",
		"                Zodiac Tropical",
		"      Nodes and Lilith Mean Node, mean Lilith",
		"               Aspects Astrolog's own",
		"                Bodies Astrolog's own",
		"          Default city Berlin, DE",
		"          Commands key ,",
		"          Focus colour 10",
		"     Cursor row colour 4",
		"",
		"   ~/.config/sextile/settings.toml",
	}
	if got := strings.Join(lines, "\n"); got != strings.Join(want, "\n") {
		t.Fatalf("the box is\n%s\nwant the lines\n%s", got, strings.Join(want, "\n"))
	}
	for _, gone := range []string{"built in", "your file", "this session", "Astrolog  ", "Leader key", "Sign for", "Charts folder", "Changed here", "Kept with", "Unsupported"} {
		if strings.Contains(box, gone) {
			t.Errorf("the box still shows %q:\n%s", gone, box)
		}
	}
	if b := p.bar(); b != " Change: <enter> | Close: <esc>" {
		t.Errorf("the bar on the first row: %q", b)
	}
}

type colourStyle struct{ plainStyle }

func (colourStyle) UseColor() bool { return true }

// cells are the drawn cells of one line with the SGR state each is drawn
// in: the sequences in force, in order, since the last reset.
type cell struct {
	text string
	sgr  string
}

func cellsOf(line string) []cell {
	var out []cell
	sgr := ""
	for len(line) > 0 {
		if strings.HasPrefix(line, "\x1b[") {
			end := strings.IndexByte(line, 'm')
			seq := line[:end+1]
			if seq == "\x1b[0m" || seq == "\x1b[m" {
				sgr = ""
			} else {
				sgr += seq
			}
			line = line[end+1:]
			continue
		}
		_, size := utf8.DecodeRuneInString(line)
		out = append(out, cell{text: line[:size], sgr: sgr})
		line = line[size:]
	}
	return out
}

// With colours on the box is drawn by role, cell by cell (decision 0083): a
// name in the key colour and its value in none.
func TestThePopupDrawsNamesInTheKeyColour(t *testing.T) {
	home(t, "version = 1\n")
	p, f := opened(t, Config{})
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(prev) })
	p = p.Lend(door.Lent{Style: colourStyle{}, Chrome: testChrome}).(popup)
	p.cursor = 0 // off the rows read below: the cursor's band is not a role
	keySGR := term.SGROf(term.KeyStyle)
	if keySGR == "" {
		t.Fatal("the key style starts no sequence: the test would prove nothing")
	}
	seen := map[string]bool{}
	for _, l := range strings.Split(p.Box(f, 132, 40), "\n") {
		plain := ansi.Strip(l)
		for _, r := range p.rows[1:] {
			at := strings.Index(plain, " "+r.Words+" "+r.Value)
			if at < 0 {
				continue
			}
			seen[r.Words] = true
			cells := cellsOf(l)
			start := len([]rune(plain[:at])) + 1
			name := cells[start : start+len([]rune(r.Words))]
			value := cells[start+len([]rune(r.Words))+1 : start+len([]rune(r.Words))+1+len([]rune(r.Value))]
			for _, c := range name {
				if c.sgr != keySGR {
					t.Fatalf("%s: the name cell %q is drawn in %q, want the key colour %q", r.Words, c.text, c.sgr, keySGR)
				}
			}
			for _, c := range value {
				if c.sgr != "" {
					t.Fatalf("%s: the value cell %q is drawn in %q, want plain", r.Words, c.text, c.sgr)
				}
			}
		}
	}
	for _, r := range p.rows[1:] {
		if !seen[r.Words] {
			t.Errorf("the row %q was not found in the box", r.Words)
		}
	}
}

// Enter on "Houses shown as" writes the next form at once: exactly one line
// of settings.toml changes, preferences.yaml stays byte for byte, the popup
// puts the form in force (one Display, with the clock as it was), and the row
// shows the new value from the settings the screen then holds.
func TestEnterChangesHousesShownAsInOneLine(t *testing.T) {
	before := "version = 1\n# mine\n[chart]\nhouses = \"Koch\"   # kept\nhouses_shown_as = \"number\"\n\n[clock]\nhours = 24\n"
	home(t, before)
	prefs := read(t, filepath.Join(file.Dir(), "preferences.yaml"))
	p, f := opened(t, Config{})
	p, ops := p.key(f, enter)
	if len(ops) != 1 || ops[0] != (door.DisplayOp{Display: door.Display{HouseForm: "marked"}}) {
		t.Fatalf("Enter did %v, want the one Display of the new form", ops)
	}
	f = held(t)
	after := read(t, file.Path())
	if want := strings.Replace(before, `houses_shown_as = "number"`, `houses_shown_as = "marked"`, 1); after != want {
		t.Fatalf("settings.toml after Enter:\n%s\nwant\n%s", after, want)
	}
	if r := p.rowsIn(f)[0]; r.Value != "Number + angularity" || r.Origin != "your file" || p.foot != "" {
		t.Fatalf("the row after Enter: %+v, foot %q", r, p.foot)
	}
	if read(t, filepath.Join(file.Dir(), "preferences.yaml")) != prefs {
		t.Fatal("preferences.yaml changed")
	}
	// Clock and Dates take theirs: 24 to 12 hours, month first to day first.
	p, _ = p.key(f, down)
	p, ops = p.key(f, enter)
	if len(ops) != 1 || ops[0] != (door.DisplayOp{Display: door.Display{HouseForm: "marked", Hours12: true}}) {
		t.Fatalf("Enter on Clock did %v", ops)
	}
	f = held(t)
	p, _ = p.key(f, down)
	p, ops = p.key(f, enter)
	if len(ops) != 1 || ops[0] != (door.DisplayOp{Display: door.Display{HouseForm: "marked", Hours12: true, DayFirst: true}}) {
		t.Fatalf("Enter on Dates did %v", ops)
	}
	f = held(t)
	s, _, err := file.Read()
	if rows := p.rowsIn(f); err != nil || !s.Hours12() || !s.DayFirst() || rows[1].Value != "12 hours" || rows[2].Value != "Day first" {
		t.Fatalf("clock and dates: %v %v %v, rows %+v", err, s.Hours12(), s.DayFirst(), rows[:3])
	}
}

// Up and down move between rows and stop at the ends; Enter on Default city
// writes nothing itself and opens the city chooser over the
// popup, Change on the bar; Esc closes.
func TestTheCityRowOpensItsChooser(t *testing.T) {
	before := "version = 1\n"
	home(t, before)
	p, f := opened(t, Config{})
	p, _ = p.key(f, up)
	if p.cursor != 0 {
		t.Fatalf("up on the first row moved to %d", p.cursor)
	}
	for range len(p.rows) {
		p, _ = p.key(f, down)
	}
	if p.rows[p.cursor].Words != "Cursor row colour" || p.cursor != len(p.rows)-1 {
		t.Fatalf("downs past the end reached %q", p.rows[p.cursor].Words)
	}
	for p.rows[p.cursor].Words != "Default city" {
		p, _ = p.key(f, up)
	}
	if b := p.bar(); b != " Change: <enter> | Close: <esc>" {
		t.Fatalf("the bar on Default city: %q", b)
	}
	p, ops := p.key(f, enter)
	if len(ops) != 1 || read(t, file.Path()) != before {
		t.Fatalf("Enter on Default city did %v, file %q", ops, read(t, file.Path()))
	}
	if push, ok := ops[0].(door.PushOp); !ok || push.Popup.Kind() != choosers.KindCity {
		t.Fatalf("Enter on Default city did %#v", ops[0])
	}
	_, ops = p.key(f, esc)
	if c, ok := ops[0].(door.CloseOp); len(ops) != 1 || !ok || c.Invocation != 1 {
		t.Fatalf("Esc did %v", ops)
	}
}

// A write that fails keeps the old value and says why in the foot: the
// writer's own refusal of a form it does not change, a held lock, and any
// other cause in the system's words.
func TestAFailedWriteKeepsTheValue(t *testing.T) {
	multi := "version = 1\n[chart]\nhouses_shown_as = \"\"\"\nnumber\"\"\"\n"
	home(t, multi)
	p, f := opened(t, Config{})
	p, ops := p.key(f, enter)
	if len(ops) != 0 {
		t.Fatalf("a refused write did %v", ops)
	}
	if p.foot != "Not saved: your file writes this setting in a form Sextile does not change" || p.rows[0].Value != "Plain number" || read(t, file.Path()) != multi {
		t.Fatalf("a form Sextile does not change: foot %q, row %+v", p.foot, p.rows[0])
	}
	for err, foot := range map[error]string{
		file.ErrBusy:                            "Not saved: another Sextile window is writing your settings",
		errors.New("open x: permission denied"): "Not saved: open x: permission denied",
	} {
		p, f := opened(t, Config{Set: func(string, string) error { return err }})
		if p, ops = p.key(f, enter); len(ops) != 0 || p.foot != foot || p.rows[0].Value != "Plain number" {
			t.Errorf("%v: foot %q, row %+v, did %v", err, p.foot, p.rows[0], ops)
		}
		// the foot wraps in the box: read it with the frame and the breaks out
		if box := strings.Join(strings.Fields(strings.ReplaceAll(ansi.Strip(p.Box(f, 132, 40)), "│", " ")), " "); !strings.Contains(box, foot) {
			t.Errorf("%v: the foot is not drawn:\n%s", err, box)
		}
	}
}
