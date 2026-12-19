package screen

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/features/choosers"
	"github.com/cruiserxyz/sextile/internal/screen/features/moment"
	"github.com/cruiserxyz/sextile/internal/screen/features/remove"
	"github.com/cruiserxyz/sextile/internal/screen/features/save"
	"github.com/cruiserxyz/sextile/internal/screen/features/sessions"
	settingspopup "github.com/cruiserxyz/sextile/internal/screen/features/settings"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
)

// The register of popups (decisions 0084 and 0085, UI rule B4), held by keys
// typed: every declared popup has an opener here, so a new popup is red until
// it is covered, and what a declaration says is what the screen does.

// world is a screen under test and the one way a key reaches it, whichever
// harness opened it: the key goes in and what it owes is delivered.
type world struct {
	model func() Model
	press func(tea.KeyMsg)
}

func ofModel(m Model) *world {
	w := &world{}
	w.model = func() Model { return m }
	w.press = func(k tea.KeyMsg) { m = send(m, k) }
	return w
}

func ofDriver(d *driver) *world {
	return &world{model: func() Model { return d.m }, press: func(k tea.KeyMsg) { d.send(k).settle() }}
}

func ofCharts(d *chartsDriver) *world {
	return &world{model: func() Model { return d.m }, press: func(k tea.KeyMsg) { d.key(k); d.settle() }}
}

// popupOpeners opens each declared popup by keys, as a user would.
var popupOpeners = map[state.PopupKind]func(*testing.T) *world{
	kindKeybindings: func(t *testing.T) *world {
		sessionSandbox(t)
		w := ofModel(readyScreen())
		w.press(runes("?"))
		return w
	},
	kindOpenChart: func(t *testing.T) *world {
		d, _ := chartsScreen(t, true, map[string]string{"anna.as": annaPool})
		d.openList()
		return ofCharts(d)
	},
	kindChartTitle: func(t *testing.T) *world {
		d, _ := chartsScreen(t, true, map[string]string{"NoPlace.as": noPlaceAs})
		d.openList()
		d.pick("NoPlace.as")
		if _, ok := d.form(); !ok {
			t.Fatalf("picking a chart with no title opened %v", kinds(d.m))
		}
		return ofCharts(d)
	},
	kindPoolChanged: func(t *testing.T) *world {
		d, _ := askedAtStart(t)
		return ofDriver(d)
	},
	remove.Kind: func(t *testing.T) *world {
		d, _ := removeScreen(t, openChart{file: "anna.as", text: annaPool, bodies: []string{"Sun"}})
		d.del("Anna")
		return ofDriver(d)
	},
	moment.Kind: func(t *testing.T) *world {
		d := startRestored(t)
		d.send(tea.KeyMsg{Type: tea.KeyCtrlD})
		return ofDriver(d)
	},
	save.KindPrompt: func(t *testing.T) *world {
		w := newSaveWorld(t, store.PositionAdd, true, nil)
		w.key(tea.KeyMsg{Type: tea.KeyCtrlS})
		return ofCharts(w.chartsDriver)
	},
	save.KindFirstWrite: func(t *testing.T) *world {
		w := newSaveWorld(t, store.PositionAsk, true, nil)
		w.enterName("Anna Return")
		return ofCharts(w.chartsDriver)
	},
	save.KindFolder: func(t *testing.T) *world {
		w := newSaveWorld(t, "", false, nil)
		w.enterName("Midsummer Transit")
		return ofCharts(w.chartsDriver)
	},
	choosers.KindHouses:  chooserOpener(choosers.KindHouses),
	choosers.KindZodiac:  chooserOpener(choosers.KindZodiac),
	choosers.KindNodes:   chooserOpener(choosers.KindNodes),
	choosers.KindAspects: chooserOpener(choosers.KindAspects),
	choosers.KindBodies:  chooserOpener(choosers.KindBodies),
	settingspopup.Kind: func(t *testing.T) *world {
		sessionSandbox(t)
		d := startRestored(t)
		d.press(typed(","), typed("c"), typed("s"))
		return ofDriver(d)
	},
	sessions.KindList: func(t *testing.T) *world {
		return ofDriver(beside(t))
	},
	sessions.KindName: func(t *testing.T) *world {
		d := unnamedOpen(t)
		d.send(keyMsg("down")).send(keyMsg("enter"))
		return ofDriver(d)
	},
	sessions.KindDelete: func(t *testing.T) *world {
		d := beside(t)
		for range 4 { // down to a session the list deletes: not this window's, not scratch
			d.send(keyMsg("down")).send(tea.KeyMsg{Type: tea.KeyCtrlD})
			if p := d.m.st.Popups(); p[len(p)-1].Kind == sessions.KindDelete {
				return ofDriver(d)
			}
		}
		t.Fatal("no session in the list could be deleted")
		return nil
	},
	choosers.KindDefaultHouses:   defaultOpener("Houses"),
	choosers.KindDefaultZodiac:   defaultOpener("Zodiac"),
	choosers.KindDefaultNodes:    defaultOpener("Nodes and Lilith"),
	choosers.KindDefaultAspects:  defaultOpener("Aspects"),
	choosers.KindDefaultBodies:   defaultOpener("Bodies"),
	choosers.KindCity:            defaultOpener("Default city"),
	choosers.KindCommandsKey:     defaultOpener("Commands key"),
	choosers.KindFocusColour:     defaultOpener("Focus colour"),
	choosers.KindCursorRowColour: defaultOpener("Cursor row colour"),
}

// defaultOpener opens the default chooser of the settings row called words:
// `,cs`, down to the row, Enter.
func defaultOpener(words string) func(*testing.T) *world {
	return func(t *testing.T) *world {
		d := defaultsScreen(t, "version = 1\n")
		d.toRow(words).press(keyMsg("enter"))
		return ofDriver(d.driver)
	}
}

func chooserOpener(kind state.PopupKind) func(*testing.T) *world {
	return func(t *testing.T) *world {
		d, _ := choosersScreen(t)
		d.opens("ctrl", kind)
		return ofDriver(d)
	}
}

// production is the register of a screen built as the program builds it.
func production() []door.PopupDecl { return New(Options{}).register() }

// openerOf runs the popup opener of kind, failing the test (naming the kind)
// when there is none.
func openerOf(t *testing.T, kind state.PopupKind) *world {
	t.Helper()
	open, ok := popupOpeners[kind]
	if !ok {
		t.Fatalf("popup %q is declared and has no opener in popupOpeners", kind)
	}
	return open(t)
}

func TestEveryDeclaredPopupHasAnOpener(t *testing.T) {
	for _, d := range production() {
		t.Run(string(d.Kind), func(t *testing.T) {
			open, ok := popupOpeners[d.Kind]
			if !ok {
				t.Fatalf("popup %q is declared and has no opener in popupOpeners", d.Kind)
			}
			m := open(t).model()
			if top, ok := m.topPopup(); !ok || top.p.Kind() != d.Kind {
				t.Fatalf("the opener of %q leaves %v open", d.Kind, kinds(m))
			}
		})
	}
}

// snap is everything decision 0084 says `q` and Esc must leave alike.
type snap struct {
	popups   []state.PopupKind
	st       []state.Popup
	frame    string
	sitting  string
	reports  []string
	files    string
	oneLevel bool
}

func snapshot(t *testing.T, m Model) snap {
	t.Helper()
	root := filepath.Dir(os.Getenv("HOME"))
	if filepath.Base(os.Getenv("HOME")) != "home" || !strings.HasPrefix(root, os.TempDir()) {
		t.Fatalf("the screen runs outside a session sandbox: HOME is %q", os.Getenv("HOME"))
	}
	norm := func(s string) string {
		s = randomName.ReplaceAllString(strings.ReplaceAll(s, root, "<home>"), "<random>")
		// Each world is set up by its own wall clock: the time a session was
		// left is that clock's, an empty one stays empty.
		return leftTime.ReplaceAllString(s, `left: "<time>"`)
	}
	var s snap
	for _, p := range m.stack() {
		s.popups = append(s.popups, p.p.Kind())
	}
	s.st = slices.Clone(m.st.Popups())
	s.frame = norm(m.View())
	for _, r := range m.Reports() {
		s.reports = append(s.reports, norm(r))
	}
	s.sitting = sittingDigest(m)
	s.files = norm(filesOf(t, root))
	return s
}

// randomName is a name made per world: a session copy's file (c_ and 32 hex
// digits), a folder's writer lock (64 hex digits of its path) and a made
// session's identity (s_ and 26 letters and digits).
var leftTime = regexp.MustCompile(`(?m)^left: "[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z"$`)

var randomName = regexp.MustCompile(`c_[0-9a-f]{32}|[0-9a-f]{64}\.writer\.lock|s_[0-9a-z]{26}`)

// sittingDigest is the sitting's charts, cursor and selection.
func sittingDigest(m Model) string {
	var b strings.Builder
	fmt.Fprintf(&b, "cursor %d place %v\n", m.sit.Cursor(), m.sit.Place())
	if s := m.sit.Slots(); s != nil {
		for i, sl := range s.All() {
			fmt.Fprintf(&b, "%d %s %d %v floating %v selected %v marked %v\n", i, sl.Chart.Name, sl.Time.UnixNano(), sl.Location,
				sl.Floating, s.SlotSelected(i), s.SelectedObjects(i))
		}
	}
	return b.String()
}

// filesOf is every regular file under root with its mode and bytes.
func filesOf(t *testing.T, root string) string {
	t.Helper()
	var out []string
	err := filepath.Walk(root, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if fi.Mode().IsRegular() {
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			out = append(out, p+" "+fi.Mode().String()+"\n"+string(b))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return strings.Join(out, "\n--\n")
}

// diff names what differs between two snaps.
func (a snap) diff(b snap) []string {
	var out []string
	if !slices.Equal(a.popups, b.popups) {
		out = append(out, fmt.Sprintf("the popup stack: %v and %v", a.popups, b.popups))
	}
	if !slices.Equal(a.st, b.st) {
		out = append(out, fmt.Sprintf("the statechart's popups: %v and %v", a.st, b.st))
	}
	if a.frame != b.frame {
		out = append(out, "the frame:\n"+a.frame+"\n--- and ---\n"+b.frame)
	}
	if a.sitting != b.sitting {
		out = append(out, "the sitting:\n"+a.sitting+"\n--- and ---\n"+b.sitting)
	}
	if !slices.Equal(a.reports, b.reports) {
		out = append(out, fmt.Sprintf("the reports: %q and %q", a.reports, b.reports))
	}
	if a.files != b.files {
		out = append(out, "the files:\n"+a.files+"\n--- and ---\n"+b.files)
	}
	return out
}

// Decision 0084: where letters type nothing, `q` is Esc: the same popup is
// left, one level, and nothing else differs, a question's answer included.
func TestQClosesEveryPopupWhereNothingIsTyped(t *testing.T) {
	for _, d := range production() {
		if d.Input != door.NoInput {
			continue
		}
		t.Run(string(d.Kind), func(t *testing.T) {
			got := map[string]snap{}
			for _, c := range []struct {
				name string
				k    tea.KeyMsg
			}{{"q", keyMsg("q")}, {"esc", escKey}} {
				t.Run(c.name, func(t *testing.T) {
					w := openerOf(t, d.Kind)
					before := len(w.model().popups)
					w.press(c.k)
					s := snapshot(t, w.model())
					s.oneLevel = len(s.popups) == before-1
					got[c.name] = s
				})
			}
			q, esc := got["q"], got["esc"]
			if !q.oneLevel || !esc.oneLevel {
				t.Errorf("a key left %v (q) and %v (esc) open: one level shorter is the rule", q.popups, esc.popups)
			}
			for _, why := range q.diff(esc) {
				t.Errorf("`q` and Esc left %s", why)
			}
		})
	}
}

// Decision 0084, over another popup: `q` closes the upper one only, and the
// popup below is as it was before the upper one opened. Only the save
// prompt's two questions open over a popup by keys: Delete and the changed
// charts question are asked from the main screen alone.
func TestQOverAnotherPopupClosesOneLevel(t *testing.T) {
	for _, c := range []struct {
		name      string
		kind      state.PopupKind
		pos       store.Position
		made      bool
		typedName string
	}{
		{"first write", save.KindFirstWrite, store.PositionAsk, true, "Anna Return"},
		{"folder", save.KindFolder, "", false, "Midsummer Transit"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newSaveWorld(t, c.pos, c.made, nil)
			w.key(tea.KeyMsg{Type: tea.KeyCtrlS})
			w.typed(c.typedName)
			below := snapshot(t, w.m)
			prompt, _ := w.prompt()
			w.key(enterKey)
			if w.top() != c.kind {
				t.Fatalf("Enter opened %q, want %q", w.top(), c.kind)
			}
			w.key(keyMsg("q"))
			if got := kinds(w.m); !slices.Equal(got, []state.PopupKind{save.KindPrompt}) {
				t.Fatalf("`q` over the prompt left %v, want the prompt alone", got)
			}
			after, _ := w.prompt()
			if after.Typed() != prompt.Typed() || after.Refusal() != prompt.Refusal() || after.Saving() != prompt.Saving() {
				t.Errorf("the prompt holds %q %q saving %v, was %q %q saving %v",
					after.Typed(), after.Refusal(), after.Saving(), prompt.Typed(), prompt.Refusal(), prompt.Saving())
			}
			if got := snapshot(t, w.m); got.frame != below.frame {
				t.Errorf("the prompt's frame changed:\n%s\n--- was ---\n%s", got.frame, below.frame)
			}
		})
	}
}

// typedLine is what the popup on top holds in its filter or text line.
func typedLine(m Model) (string, bool) {
	top, ok := m.topPopup()
	if !ok {
		return "", false
	}
	switch p := top.p.(type) {
	case kbPopup:
		return p.st.FilterText, true
	case save.Prompt:
		return p.Typed(), true
	case titleForm:
		return p.fields.Value(0), true
	case interface{ Typed() string }:
		return p.Typed(), true
	}
	v := reflect.ValueOf(top.p)
	if v.Kind() == reflect.Struct {
		if f := v.FieldByName("FilterText"); f.IsValid() && f.Kind() == reflect.String {
			return f.String(), true
		}
	}
	return "", false
}

// Decision 0085: where letters type, `q` is a letter.
func TestQIsALetterWhereLettersType(t *testing.T) {
	for _, d := range production() {
		if d.Input == door.NoInput {
			continue
		}
		t.Run(string(d.Kind), func(t *testing.T) {
			w := openerOf(t, d.Kind)
			before := len(w.model().popups)
			w.press(keyMsg("q"))
			m := w.model()
			if top, ok := m.topPopup(); !ok || top.p.Kind() != d.Kind || len(m.popups) != before {
				t.Fatalf("`q` left %v open, want %s still on top", kinds(m), d.Kind)
			}
			if d.Input == door.DigitInput { // q types nothing there (TestMomentParts)
				return
			}
			if line, ok := typedLine(m); !ok || line != "q" {
				t.Errorf("the filter or text line holds %q (found %v), want \"q\"", line, ok)
			}
		})
	}
}

// UI rule B4: what a popup's declaration says Esc leaves behind is what its
// key bar offers.
func TestEveryPopupDeclaresItsKind(t *testing.T) {
	seen := map[state.PopupKind]bool{}
	for _, d := range production() {
		if d.Kind == "" {
			t.Errorf("a popup is declared with no kind: %+v", d)
		}
		if seen[d.Kind] {
			t.Errorf("popup %q is declared twice", d.Kind)
		}
		seen[d.Kind] = true
	}
	for _, d := range production() {
		t.Run(string(d.Kind), func(t *testing.T) {
			b := bar(openerOf(t, d.Kind).model())
			question := d.Input == door.NoInput
			switch d.Leave {
			case door.Close:
				if !strings.Contains(b, "Close") {
					t.Errorf("declared Close, the bar has no Close: %q", b)
				}
			case door.Cancel:
				if strings.Contains(b, "Close") {
					t.Errorf("declared Cancel, the bar says Close: %q", b)
				}
				// Esc drops what was typed: the bar says Cancel, or Back where
				// the form was opened from a list it returns to.
				if !question && !strings.Contains(b, "Cancel") && !strings.Contains(b, "Back") {
					t.Errorf("declared Cancel, the bar has neither Cancel nor Back: %q", b)
				}
			}
		})
	}
}

// undeclared and declared are the test popups of the refusal tests.
const (
	kindUndeclared state.PopupKind = "undeclared-test"
	kindDeclared   state.PopupKind = "declared-test"
)

type regPopup struct{ kind state.PopupKind }

func (p regPopup) Kind() state.PopupKind { return p.kind }
func (regPopup) Over() bool              { return false }
func (regPopup) Listed() bool            { return false }
func (p regPopup) Box(door.Facts, int, int) string {
	return "[" + string(p.kind) + "]"
}

// Update: `r` replaces this popup with the undeclared one, `u` returns it as
// its own next value.
func (p regPopup) Update(_ door.Facts, inv uint64, k tea.KeyMsg, t *door.Act) door.Popup {
	switch k.String() {
	case "r":
		t.Replace(inv, regPopup{kindUndeclared})
	case "u":
		return regPopup{kindUndeclared}
	}
	return p
}

// regFeature declares the one popup and opens either: `@` the declared, `!`
// the undeclared.
func regFeature() door.Feature {
	return door.Feature{Name: "regtest",
		Commands: []door.Command{
			{Key: "@", Run: func(_ door.Facts, t *door.Act) { t.Push(regPopup{kindDeclared}) }},
			{Key: "!", Run: func(_ door.Facts, t *door.Act) { t.Push(regPopup{kindUndeclared}) }},
		},
		Popups: []door.PopupDecl{{Kind: kindDeclared, Leave: door.Close}}}
}

func regScreen(t *testing.T) Model {
	t.Helper()
	sessionSandbox(t)
	m := New(offline(Options{Unlisted: []door.Feature{regFeature()}}))
	m.width, m.height = 132, 40
	return setUp(t, m)
}

// A popup no feature declared is never put on the stack, by any of the four
// paths a popup takes there, and nothing else moves.
func TestAnUndeclaredPopupIsRefusedOnEveryPath(t *testing.T) {
	still := func(t *testing.T, before, after Model) {
		t.Helper()
		if got, want := kinds(after), kinds(before); !slices.Equal(got, want) {
			t.Errorf("the statechart's popups are %v, were %v", got, want)
		}
		var b, a []state.PopupKind
		for _, p := range before.stack() {
			b = append(b, p.p.Kind())
		}
		for _, p := range after.stack() {
			a = append(a, p.p.Kind())
		}
		if !slices.Equal(a, b) {
			t.Errorf("the stack is %v, was %v", a, b)
		}
		if after.View() != before.View() {
			t.Errorf("the frame changed:\n%s\n--- was ---\n%s", after.View(), before.View())
		}
	}
	// withDeclared is the screen with the declared popup open: the harness
	// is sound only if that one does open.
	withDeclared := func(t *testing.T) Model {
		t.Helper()
		m := send(regScreen(t), runes("@"))
		if top, ok := m.topPopup(); !ok || top.p.Kind() != kindDeclared {
			t.Fatalf("the declared test popup did not open: %v", kinds(m))
		}
		return m
	}
	t.Run("push", func(t *testing.T) {
		m := regScreen(t)
		still(t, m, send(m, runes("!")))
	})
	t.Run("replace", func(t *testing.T) {
		m := withDeclared(t)
		still(t, m, send(m, runes("r")))
	})
	t.Run("update", func(t *testing.T) {
		m := withDeclared(t)
		still(t, m, send(m, runes("u")))
	})
	t.Run("set", func(t *testing.T) {
		m := withDeclared(t)
		top, _ := m.topPopup()
		still(t, m, m.setPopup(top.inv, regPopup{kindUndeclared}))
	})
}

// The bar over a popup offers no dead key, as the main bar does not
// (TestTheBarOffersOnlyKeysThatAct).
func TestAPopupOffersOnlyKeysThatAct(t *testing.T) {
	for _, decl := range production() {
		if open := popupOpeners[decl.Kind]; open != nil { // none: TestEveryDeclaredPopupHasAnOpener fails
			offersOnlyKeysThatAct(t, string(decl.Kind), open)
		}
	}
}

// Nor does it while the Log, the console or a Details tab has the keys.
func TestTheLogAndDetailsOfferOnlyKeysThatAct(t *testing.T) {
	after := func(ks ...string) func(*testing.T) *world {
		return func(t *testing.T) *world {
			d := startRestored(t)
			d.m = withCharts(t, d.m, "Alpha", "Beta")
			for _, k := range ks {
				d.key(k)
			}
			return ofDriver(d)
		}
	}
	offersOnlyKeysThatAct(t, "the Log", after(",", "L"))
	offersOnlyKeysThatAct(t, "the console", after(",", "L", "l"))
	for _, panel := range []string{"1", "2", "3", "4"} {
		offersOnlyKeysThatAct(t, "Details from panel "+panel, after(panel, "0"))
		offersOnlyKeysThatAct(t, "Details' next tab from panel "+panel, after(panel, "0", "]"))
	}
}

// offersOnlyKeysThatAct fails for a key the bar shows that changes neither the
// screen nor the popups open: not from the row the place opens on, nor from
// the one below it, nor from the last.
func offersOnlyKeysThatAct(t *testing.T, place string, open func(*testing.T) *world) {
	t.Helper()
	at := func(t *testing.T, moves []string) (*world, keys.Context) {
		w := open(t)
		for _, k := range moves {
			w.press(keyMsg(k))
		}
		c, _ := w.model().barContext()
		return w, c
	}
	acts, title := map[string]bool{}, map[string]string{}
	for _, moves := range [][]string{nil, {"down"}, {"end"}} {
		where := fmt.Sprint(place, moves)
		var shown []keys.BindingEntry
		t.Run(where, func(t *testing.T) { // ends before a key is tried: its screen holds the session
			_, c := at(t, moves)
			for _, e := range keys.BarEntries(c) {
				// Quit ends the program, which no screen shows; "Focus: 1-4" stands
				// for four keys, its first the panel Details may already follow.
				if e.ID == keys.BindingQuit || e.ID == keys.BindingFocusSession {
					continue
				}
				if e.Bar && (e.BarWhen == nil || e.BarWhen(c)) && len(e.Binding.Keys()) > 0 {
					shown = append(shown, e)
				}
			}
		})
		for _, e := range shown {
			k := e.Binding.Keys()[0]
			title[k] = e.Title
			t.Run(where+" "+k, func(t *testing.T) {
				w, _ := at(t, moves)
				was, popups := w.model().View(), kinds(w.model())
				w.press(keyMsg(k))
				if w.model().View() != was || !slices.Equal(kinds(w.model()), popups) {
					acts[k] = true
				}
			})
		}
	}
	if len(title) == 0 {
		t.Errorf("%s: the bar shows no key", place)
	}
	for k, said := range title {
		if !acts[k] {
			t.Errorf("%s: the bar offers %q (%s), which changes nothing from any row tried", place, k, said)
		}
	}
}
