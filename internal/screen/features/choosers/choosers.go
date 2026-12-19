// Package choosers is the five choosers, copied from the old screen (play
// c4607bad ui/popup/finder.go, aspects.go, body.go and their models): houses,
// zodiac and the Nodes and Lilith change the chart under the cursor and write
// the session at Enter; aspects and bodies change what every chart counts and
// draws, each tick redrawing the chart, and reach the session at its next
// write. They are one feature because they share the finder, the key tables
// and the counter.
package choosers

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// The choosers' kinds on the statechart.
const (
	KindHouses  state.PopupKind = "houses"
	KindZodiac  state.PopupKind = "zodiac"
	KindNodes   state.PopupKind = "nodes"
	KindAspects state.PopupKind = "aspects"
	KindBodies  state.PopupKind = "bodies"

	// The default choosers, drawn over the settings popup (decision 0086).
	KindDefaultHouses  state.PopupKind = "default-houses"
	KindDefaultZodiac  state.PopupKind = "default-zodiac"
	KindDefaultNodes   state.PopupKind = "default-nodes"
	KindDefaultAspects state.PopupKind = "default-aspects"
	KindDefaultBodies  state.PopupKind = "default-bodies"
)

// Config is what the screen gives the choosers: Write writes the session with
// the sitting given, through the store's transaction (nil for a window that
// holds no session), and Ident cuts a chart's name for a line.
type Config struct {
	Write func(sitting.Sitting) error
	Ident func(string) string
}

// Feature is the five choosers, each run by its id: its comma sequence, its
// Ctrl key and its Keybindings row, behind the screen's gate.
func Feature(c Config) door.Feature {
	if c.Ident == nil {
		c.Ident = func(s string) string { return s }
	}
	return door.Feature{Name: "choosers", Commands: []door.Command{
		{ID: keys.BindingHouses, Run: c.openHouses},
		{ID: keys.BindingZodiac, Run: c.openZodiac},
		{ID: keys.BindingNodes, Run: c.openNodes},
		{ID: keys.BindingAspects, Run: c.openAspects},
		{ID: keys.BindingBodies, Run: c.openBodies},
	}, Popups: []door.PopupDecl{
		{Kind: KindHouses, Title: dialog.TitleHouses, Input: door.FilterInput, Leave: door.Cancel},
		{Kind: KindZodiac, Title: dialog.TitleZodiac, Input: door.FilterInput, Leave: door.Cancel},
		{Kind: KindNodes, Title: dialog.TitleNodes, Input: door.FilterInput, Leave: door.Cancel},
		{Kind: KindAspects, Title: dialog.TitleAspects, Input: door.FilterInput, Leave: door.Close},
		{Kind: KindBodies, Title: dialog.TitleBodies, Input: door.FilterInput, Leave: door.Close},
		{Kind: KindDefaultHouses, Title: dialog.TitleDefaultHouses, Input: door.FilterInput, Leave: door.Cancel},
		{Kind: KindDefaultZodiac, Title: dialog.TitleDefaultZodiac, Input: door.FilterInput, Leave: door.Cancel},
		{Kind: KindDefaultNodes, Title: dialog.TitleDefaultNodes, Input: door.FilterInput, Leave: door.Cancel},
		{Kind: KindDefaultAspects, Title: dialog.TitleDefaultAspects, Input: door.FilterInput, Leave: door.Close},
		{Kind: KindDefaultBodies, Title: dialog.TitleDefaultBodies, Input: door.FilterInput, Leave: door.Close},
		{Kind: KindCity, Title: dialog.TitleCity, Input: door.FilterInput, Leave: door.Cancel},
		{Kind: KindCommandsKey, Title: dialog.TitleCommandsKey, Input: door.FilterInput, Leave: door.Cancel},
		{Kind: KindFocusColour, Title: dialog.TitleFocusColour, Input: door.FilterInput, Leave: door.Cancel},
		{Kind: KindCursorRowColour, Title: dialog.TitleCursorRowColour, Input: door.FilterInput, Leave: door.Cancel},
	}}
}

// NoBodiesChosen is the line for a choice of no body: the default bodies are
// drawn instead.
const NoBodiesChosen = "no bodies chosen, the default bodies are shown"

// NoneTicked is the Bodies chooser's line while no body is ticked: the ticks
// are the user's list to build, and the chart meanwhile draws the default
// bodies.
const NoneTicked = "None ticked: the default bodies are drawn."

// cursorChart is the chart under the cursor and its target.
func cursorChart(f door.Facts) (*store.Slot, sitting.Target, bool) {
	sit := f.Sitting()
	target, ok := sit.TargetAt(sit.Cursor())
	if !ok {
		return nil, target, false
	}
	return sit.Slots().All()[sit.Cursor()], target, true
}

// chartName is how a finder's title names a chart.
func chartName(slot *store.Slot) string {
	if slot.Floating || strings.TrimSpace(slot.Chart.Name) == "" {
		return "Now"
	}
	return slot.Chart.Name
}

// finderPopup is a finder on the stack: the chart it changes, and what Enter
// does with the choice under the cursor.
type finderPopup[T comparable] struct {
	Finder[T]
	kind   state.PopupKind
	over   bool // a default chooser, drawn over the settings popup
	owner  keys.Owner
	target sitting.Target
	choose func(door.Facts, sitting.Target, T, *door.Act)

	style  term.Style
	chrome dialog.Chrome
	leader string
}

func (p finderPopup[T]) Kind() state.PopupKind { return p.kind }
func (p finderPopup[T]) Over() bool            { return p.over }
func (finderPopup[T]) Listed() bool            { return true }

func (p finderPopup[T]) Lend(l door.Lent) door.Popup {
	p.style, p.chrome, p.leader = l.Style, l.Chrome, l.Leader
	return p
}

func (p finderPopup[T]) KeyBar(main keys.Context) keys.Context {
	return keys.Context{Owner: p.owner, Style: main.Style, Leader: main.Leader, Table: finderBindings(),
		Popup: keys.PopupFacts{Rows: len(p.Matches)}}
}

func (p finderPopup[T]) Box(_ door.Facts, w, h int) string {
	return p.Render(p.style, w, h, p.chrome, counter(p.style))
}

// Update is one key: moving, typing and Esc touch nothing outside the finder;
// Enter on a row closes it and hands the choice on.
func (p finderPopup[T]) Update(f door.Facts, inv uint64, k tea.KeyMsg, t *door.Act) door.Popup {
	if k.String() == p.leader {
		return p // over a chooser the leader offers no command: it does nothing
	}
	_, h := f.Size()
	out := p.Apply(listAction(keys.MatchBinding(k, finderBindings())), k, p.ListHeight(h))
	switch {
	case out.Dismissed:
		t.Close(inv)
	case out.Confirmed:
		t.Close(inv)
		p.choose(f, p.target, out.Chosen, t)
	}
	return p
}

// openFinder pushes a finder whose cursor starts on its current choice.
func openFinder[T comparable](f door.Facts, p finderPopup[T], t *door.Act) {
	_, h := f.Size()
	p.Open(p.ListHeight(h))
	t.Push(p)
}

// openHouses is `, u`: the houses finder for the chart under the cursor,
// selected or not; Enter changes that chart's own system and no other's.
func (c Config) openHouses(f door.Facts, t *door.Act) {
	slot, target, ok := cursorChart(f)
	if !ok {
		return
	}
	openFinder(f, finderPopup[recipe.HouseSystem]{
		Finder: Finder[recipe.HouseSystem]{Kind: HouseKind(), Name: chartName(slot), Current: f.Sitting().OwnLens(slot).Houses},
		kind:   KindHouses, owner: keys.OwnerHouses, target: target,
		choose: func(f door.Facts, target sitting.Target, h recipe.HouseSystem, t *door.Act) {
			c.record(f, target, sitting.HousesChosen{Target: target, Houses: h}, "house", false, t)
		},
	}, t)
}

// openZodiac is `, z`: the zodiac finder for the chart under the cursor. A
// chart whose file sets an offset no named ayanamsa has, and whose zodiac was
// not chosen, gets that offset as its first row, marked as the current one;
// Enter on it changes nothing.
func (c Config) openZodiac(f door.Facts, t *door.Act) {
	slot, target, ok := cursorChart(f)
	if !ok {
		return
	}
	own := f.Sitting().OwnLens(slot)
	fd := Finder[recipe.Zodiac]{Kind: ZodiacKind(), Name: chartName(slot), Current: own.Zodiac}
	if clock := slot.Chart.Clock; !slot.Floating && clock.ZodiacSet && !own.ZodiacChosen {
		if !clock.Zodiac.Named() {
			fd.Kind = ZodiacKindWithFile(clock.Zodiac)
		}
	}
	openFinder(f, finderPopup[recipe.Zodiac]{
		Finder: fd, kind: KindZodiac, owner: keys.OwnerZodiac, target: target,
		choose: func(f door.Facts, target sitting.Target, z recipe.Zodiac, t *door.Act) {
			if z.Named() {
				c.record(f, target, sitting.ZodiacChosen{Target: target, Zodiac: z}, "zodiac", false, t)
			}
		},
	}, t)
}

// openNodes is `, t`: the Nodes and Lilith chooser for the chart under the
// cursor, the cursor and the mark on the pair it is cast in, the note on its
// home pair. Enter on the cast pair writes nothing; on the home pair it takes
// the session's choice away.
func (c Config) openNodes(f door.Facts, t *door.Act) {
	slot, target, ok := cursorChart(f)
	if !ok {
		return
	}
	sit := f.Sitting()
	cast := sit.OwnLens(slot).Objects.Nodes
	home, fromFile := sit.HomeNodes(slot)
	note := "your default"
	if fromFile {
		note = "from its file"
	}
	openFinder(f, finderPopup[recipe.NodeForm]{
		Finder: Finder[recipe.NodeForm]{Kind: NodesKind(home, note), Name: chartName(slot), Current: cast},
		kind:   KindNodes, owner: keys.OwnerNodes, target: target,
		choose: func(f door.Facts, target sitting.Target, n recipe.NodeForm, t *door.Act) {
			if n != cast {
				c.record(f, target, sitting.NodesChosen{Target: target, Nodes: n}, "Nodes and Lilith", n == home, t)
			}
		},
	}, t)
}

// group is the Log's group of a choice's lines, by its noun.
func group(noun string) door.Group {
	switch noun {
	case "house":
		return door.GroupHouses
	case "zodiac":
		return door.GroupZodiac
	}
	return door.GroupBodies
}

// record applies a choice for one chart and writes the session at once, so
// the choice is on disk before any quit. A chart with no
// file keeps its choice until quit and the session is not written; quiet is a
// choice taken away, which such a chart has nothing to say about. The choice
// shows on screen even when the write fails.
func (c Config) record(f door.Facts, target sitting.Target, a sitting.Action, noun string, quiet bool, t *door.Act) {
	sit := f.Sitting()
	t.Sitting(a)
	if sit.HasNoFile(target) {
		if !quiet {
			t.Say(group(noun), c.Ident(target.Chart.Name)+" has no file, the choice lasts until Sextile closes")
		}
		return
	}
	if c.Write == nil {
		return
	}
	if err := c.Write(sitting.Apply(sit, a)); err != nil {
		t.SayError(group(noun), "the "+noun+" choice was not saved, it is saved again when Sextile closes")
	}
}

// defaultFinder is a finder for a default: its own title, no chart, drawn over
// the settings popup, the cursor on the default in force; Enter hands the
// choice to done.
func defaultFinder[T comparable](f door.Facts, fd Finder[T], kind state.PopupKind, owner keys.Owner, done func(door.Facts, T, *door.Act)) door.Popup {
	p := finderPopup[T]{Finder: fd, kind: kind, over: true, owner: owner,
		choose: func(f door.Facts, _ sitting.Target, v T, t *door.Act) { done(f, v, t) }}
	_, h := f.Size()
	p.Open(p.ListHeight(h))
	return p
}

// heldHouses and heldZodiac are the defaults as the settings held say them:
// the file's, else the built-in one; what the settings popup's rows show.
func heldHouses(f door.Facts) recipe.HouseSystem { h, _ := f.Settings().Houses(); return h }
func heldZodiac(f door.Facts) recipe.Zodiac      { z, _ := f.Settings().Zodiac(); return z }

// DefaultHouses is the default houses chooser (decision 0097).
func DefaultHouses(f door.Facts, done func(door.Facts, recipe.HouseSystem, *door.Act)) door.Popup {
	fd := Finder[recipe.HouseSystem]{Kind: HouseKind(), Title: dialog.TitleDefaultHouses, Current: heldHouses(f)}
	return defaultFinder(f, fd, KindDefaultHouses, keys.OwnerHouses, done)
}

// DefaultZodiac is the default zodiac chooser: no file's offset among its
// rows.
func DefaultZodiac(f door.Facts, done func(door.Facts, recipe.Zodiac, *door.Act)) door.Popup {
	fd := Finder[recipe.Zodiac]{Kind: ZodiacKind(), Title: dialog.TitleDefaultZodiac, Current: heldZodiac(f)}
	return defaultFinder(f, fd, KindDefaultZodiac, keys.OwnerZodiac, done)
}

// DefaultNodes is the default Nodes and Lilith chooser: no row names a home
// pair.
func DefaultNodes(f door.Facts, done func(door.Facts, recipe.NodeForm, *door.Act)) door.Popup {
	cur, _ := f.Settings().Nodes()
	fd := Finder[recipe.NodeForm]{Kind: NodesKind(cur, ""), Title: dialog.TitleDefaultNodes, Current: cur}
	return defaultFinder(f, fd, KindDefaultNodes, keys.OwnerNodes, done)
}
