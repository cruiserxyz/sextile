package screen

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
)

// The chart list's tests drive the screen by its messages, as the program
// does: keys in, the engine's answers read by the readers the screen keeps
// out. Every chart is a constructed synthetic input, read by the real
// Astrolog (builder rules, item 6).

// Charts of the charts folder, as Astrolog writes them.
const (
	annaPool  = "@AI780\n-qb Sep 23 1995 6:00pm DT 1E 11:34E 48:08N\n-zi \"Anna\" \"Munich, Germany\"\n"
	brunoPool = "@AI780\n-qb Mar 4 1971 9:15am ST 1W 13:24E 52:31N\n-zi \"Bruno\" \"Berlin, Germany\"\n"
	cleoPool  = "@AI780\n-qb Jul 14 1983 11:30pm DT 1E 2:21E 48:51N\n-zi \"Cleo\" \"Paris, France\"\n"
	brokenAs  = "@AI780\n-qb Feb 30 1995 6:00pm DT 1E 11:34E 48:08N\n-zi \"Broken\" \"Nowhere\"\n"
	// noPlaceAs states no title and no place: picking it asks for both.
	noPlaceAs = "@AI780  ; Astrolog chart info.\n-qb Sep 23 1995 6:00pm DT 1E 11:34E 48:08N\n-zi \"\" \"\"\n"
)

// fixture is the astrolog package's test chart name.
func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "astrolog", "testdata", "charts", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// chartsDriver is a screen and the commands it gave that are not run yet: the
// readers it keeps out.
type chartsDriver struct {
	t    *testing.T
	m    Model
	cmds []tea.Cmd
}

// chartsScreen is a screen with Now set up at Berlin, holding the scratch
// session, over a charts folder holding pool (file name to bytes). With
// session false the window holds none.
func chartsScreen(t *testing.T, session bool, pool map[string]string) (*chartsDriver, string) {
	t.Helper()
	sessionSandbox(t)
	dir := store.ChartsDir()
	for name, b := range pool {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(b), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	opt := Options{Now: func() time.Time { return time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC) }}
	if session {
		opt.Session = open(t)
	}
	m := New(offline(opt))
	m.width, m.height = 132, 40
	return &chartsDriver{t: t, m: setUp(t, m)}, dir
}

// key presses each key in turn.
func (d *chartsDriver) key(ks ...tea.KeyMsg) {
	d.t.Helper()
	for _, k := range ks {
		next, cmd := d.m.Update(k)
		d.m = next.(Model)
		if cmd != nil {
			d.cmds = append(d.cmds, cmd)
		}
	}
}

// typed types s, one key a rune.
func (d *chartsDriver) typed(s string) {
	for _, r := range s {
		d.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
}

// settle runs the readers while the engine owes an answer, delivering each
// answer as the program would. A reader with nothing owed is kept for later:
// running it would wait for an answer that is not coming.
func (d *chartsDriver) settle() {
	d.t.Helper()
	for range 200 {
		if len(d.cmds) == 0 || d.m.eng.Pending() == 0 {
			return
		}
		cmd := d.cmds[0]
		d.cmds = d.cmds[1:]
		d.deliver(cmd())
	}
	d.t.Fatal("the screen never settled")
}

// step runs one reader and delivers its answer: the next answer the engine
// decided.
func (d *chartsDriver) step() {
	d.t.Helper()
	if len(d.cmds) == 0 {
		d.t.Fatal("no reader is out")
	}
	cmd := d.cmds[0]
	d.cmds = d.cmds[1:]
	d.deliver(cmd())
}

func (d *chartsDriver) deliver(msg tea.Msg) {
	if b, ok := msg.(tea.BatchMsg); ok {
		d.cmds = append(d.cmds, b...)
		return
	}
	next, cmd := d.m.Update(msg)
	d.m = next.(Model)
	if cmd != nil {
		d.cmds = append(d.cmds, cmd)
	}
}

// openList is ctrl+o with the folder's read in.
func (d *chartsDriver) openList() {
	d.t.Helper()
	d.key(tea.KeyMsg{Type: tea.KeyCtrlO})
	d.settle()
	if _, ok := d.list(); !ok {
		d.t.Fatalf("no chart list is open: %v (reports %q)", kinds(d.m), d.m.Reports())
	}
}

// list is the chart list on the stack.
func (d *chartsDriver) list() (chartList, bool) {
	for _, p := range d.m.stack() {
		if l, ok := p.p.(chartList); ok {
			return l, true
		}
	}
	return chartList{}, false
}

// form is the title form on top.
func (d *chartsDriver) form() (titleForm, bool) {
	if top, ok := d.m.topPopup(); ok {
		f, ok := top.p.(titleForm)
		return f, ok
	}
	return titleForm{}, false
}

// cursorTo moves the list's cursor to the row of file, by the keys.
func (d *chartsDriver) cursorTo(file string) {
	d.t.Helper()
	l, _ := d.list()
	i := slices.IndexFunc(l.Matches, func(c store.NamedChart) bool { return c.Source.File == file })
	if i < 0 {
		d.t.Fatalf("no row for %s in %v", file, names(l.Matches))
	}
	for l.Cursor > i {
		d.key(tea.KeyMsg{Type: tea.KeyUp})
		l, _ = d.list()
	}
	for l.Cursor < i {
		d.key(tea.KeyMsg{Type: tea.KeyDown})
		l, _ = d.list()
	}
}

// tick moves to the row of file and presses Space.
func (d *chartsDriver) tick(file string) {
	d.cursorTo(file)
	d.key(spaceKey)
}

// pick moves to the row of file, presses Enter and lets the pick run.
func (d *chartsDriver) pick(file string) {
	d.t.Helper()
	d.cursorTo(file)
	d.key(enterKey)
	d.settle()
}

var spaceKey = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}

// opened is the open charts' names, in list order.
func opened(m Model) []string {
	s := m.sit.Slots()
	var out []string
	for _, c := range s.All()[:s.AnchoredCount()] {
		out = append(out, c.Chart.Name)
	}
	return out
}

func names(cs []store.NamedChart) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.Name
	}
	return out
}

// copies is how many copies the session holds.
func copies(m Model) int { return len(m.opt.Session.Session().Copies) }

// boxText is the popup on top as drawn, without colours.
func boxText(m Model) string {
	top, ok := m.topPopup()
	if !ok {
		return ""
	}
	return ansi.Strip(m.live(top.p).Box(m.facts(), m.width, m.height))
}

// testChart is a listed chart of the charts folder with a place label, so it
// does not ask for a title.
func testChart(name string) store.NamedChart {
	place := location.PlaceInfo{Name: "Test Bay", Country: "TS", Lat: 12.34, Lon: 56.78, TZ: "Etc/UTC"}
	return store.NamedChart{ID: name, Name: name, Year: 1980, Place: place, PlaceLabel: place.Name,
		Source: store.ChartSource{Kind: store.ChartKindFile, File: name + ".as"}}
}

// loadedList is a list holding charts, as a read would leave it.
func loadedList(charts ...store.NamedChart) chartList {
	p := chartList{loaded: true, charts: charts}
	p.refilter()
	return p
}

// withCharts is m with the named charts open, added as a pick adds them.
func withCharts(t *testing.T, m Model, names ...string) Model {
	t.Helper()
	for i, n := range names {
		c := store.SessionChart{ID: strings.ToLower(n), Name: n, When: time.Date(1980, 1, 1+i, 12, 0, 0, 0, time.UTC), Place: berlin,
			Source: store.ChartSource{Kind: store.ChartKindFile, File: strings.ToLower(n) + ".as"}}
		m, _ = m.apply(door.ActOf(func(a *door.Act) { a.Sitting(sitting.ChartOpened{Chart: c, Sitting: m.sit.ID()}) }))
	}
	return m
}
