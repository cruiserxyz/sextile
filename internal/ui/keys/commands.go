package keys

import (
	"cmp"
	"slices"

	"github.com/charmbracelet/bubbles/key"
)

// Command is one record: `,` then Letter runs ID, and so does the Ctrl key
// CtrlKey derives from it. The comma menus, the Ctrl keys, the Keybindings
// rows and the chords the bars spell are made from the records.
type Command struct {
	Letter string // "o", "O", ...
	ID     BindingID
	Then   string // the second key of a two-key row ("" for every other row)
	Word   string // the pending menu's word
	// PrefixWord, on the first row of a group of two-key rows, is the word the
	// first line names the group's letter with (`c defaults…`).
	PrefixWord string
	Title      string  // the name Keybindings and the palette list it by
	Opens      bool    // it hands the keyboard to a chooser, a list or a prompt
	Places     []Place // the owners besides the main screen that run it
}

// Place is one owner, besides the main screen, that runs a command. Title is
// its word there where the act differs ("Copy all"). Bar puts the chord in the
// owner's key bar; Chord marks an owner that takes only some of the chords and
// offers this one. Variant picks the table of an owner that has several.
type Place struct {
	Owner   Owner
	Variant Variant
	Title   string
	Group   Group
	Bar     bool
	Chord   bool
	When    func(Context) bool
}

// commands is the map, in the menu's fixed order: the most used first, so a
// narrow terminal cuts the rare ones, and the two-key rows last.
var commands = []Command{
	{Letter: "o", ID: BindingOpenCharts, Word: "open", Title: "Open chart", Opens: true},
	{Letter: "s", ID: BindingSaveChart, Word: "save", Title: "Save chart", Opens: true},
	{Letter: "l", ID: BindingOpenAtlas, Word: "city", Title: "Choose city", Opens: true},
	{Letter: "d", ID: BindingGoToMoment, Word: "date", Title: "Go to a moment", Opens: true},
	{Letter: "u", ID: BindingHouses, Word: "houses", Title: "Choose houses", Opens: true},
	{Letter: "z", ID: BindingZodiac, Word: "zodiac", Title: "Choose zodiac", Opens: true},
	{Letter: "a", ID: BindingAspects, Word: "aspects", Title: "Choose aspects", Opens: true},
	{Letter: "b", ID: BindingBodies, Word: "bodies", Title: "Choose bodies", Opens: true},
	{Letter: "x", ID: BindingRenderWheel, Word: "wheel", Title: "Wheel image"},
	// Over Details' search lines and the console, Copy copies their own content.
	{Letter: "y", ID: BindingCopy, Word: "copy", Title: "Copy", Places: []Place{
		{Owner: OwnerDetails, Group: GroupGlobal, Bar: true},
		{Owner: OwnerLog, Title: "Copy all", Bar: true, When: func(c Context) bool { return c.Log.Lines > 0 }},
		{Owner: OwnerConsole, Chord: true},
		{Owner: OwnerDetails, Variant: VariantTimelineSearch, Chord: true},
		{Owner: OwnerDetails, Variant: VariantReportSearch, Chord: true},
	}},
	{Letter: "e", ID: BindingSessions, Word: "sessions", Title: "Sessions"},
	{Letter: "L", ID: BindingLogConsole, Word: "log", Title: "Log", Places: []Place{{Owner: OwnerLog}}},
	// t is last of the one-key rows, so a bar too narrow for every entry cuts it first.
	{Letter: "t", ID: BindingNodes, Word: "nodes", Title: "Nodes and Lilith", Opens: true},
	// With no city the main bar offers Settings, where Now's city is chosen.
	{Letter: "c", Then: "s", ID: BindingSettings, Word: "settings", PrefixWord: "settings…", Title: "Settings", Opens: true, Places: []Place{
		{Owner: OwnerMain, Group: GroupGlobal, Bar: true, When: func(c Context) bool { return c.Main.NoCity }},
	}},
}

// Commands is the map, in the menu's fixed order. The slice is a copy.
func Commands() []Command {
	return append([]Command(nil), commands...)
}

// CtrlKey is the Ctrl key a lower-case letter derives, as Bubble Tea names it
// ("ctrl+o"), or "" for anything else: a capital has the comma form only
// because Bubble Tea never reports Shift with a Ctrl letter. A letter whose
// Ctrl key the terminal already uses is refused by Validate, not hidden here.
func CtrlKey(letter string) string {
	if len(letter) != 1 || letter[0] < 'a' || letter[0] > 'z' {
		return ""
	}
	return "ctrl+" + letter
}

// CommandCtrl is the Ctrl key a command answers to: its derived key, for a
// one-key lower-case row whose key is not Reserved. The second result is false
// for every other row (a capital, a two-key row, a letter the terminal owns).
func CommandCtrl(c Command) (string, bool) {
	if c.Then != "" {
		return "", false
	}
	k := CtrlKey(c.Letter)
	if k == "" || Reserved[k] {
		return "", false
	}
	return k, true
}

// chordOf is c's keys after the leader, spelled: "c s".
func chordOf(c Command) string {
	if c.Then != "" {
		return c.Letter + " " + c.Then
	}
	return c.Letter
}

// CommandEntries are the main screen's entries for the commands.
func CommandEntries() []BindingEntry {
	out := make([]BindingEntry, 0, len(commands))
	for _, c := range commands {
		e := BindingEntry{ID: c.ID, Group: GroupGlobal, Binding: key.NewBinding(), Title: c.Title, Help: true, Palette: true, Opens: c.Opens}
		if k, ok := CommandCtrl(c); ok {
			e.Binding, e.BarKey = key.NewBinding(key.WithKeys(k), key.WithHelp(Spell(k), "")), k
		}
		for _, p := range c.Places {
			if p.Owner == OwnerMain {
				// the main bar offers it by its chord, while p.When holds, as
				// the bar keeps its pinned entries
				chord := chordOf(c)
				e.Bar, e.BarWhen, e.Pinned = p.Bar, p.When, p.Bar
				e.BarKey, e.BarKeyFn = ", "+chord, func(x Context) string { return x.Leader.Key + " " + chord }
			}
		}
		out = append(out, e)
	}
	return out
}

// PlaceEntry is owner o's bar entry for the command id: the chord spelled from
// the configured leader, under the owner's own word. It holds no key.
func PlaceEntry(o Owner, v Variant, id BindingID) BindingEntry {
	for _, c := range commands {
		for _, p := range c.Places {
			if c.ID == id && p.Owner == o && p.Variant == v {
				chord := chordOf(c)
				return BindingEntry{ID: id, Group: p.Group, Binding: key.NewBinding(), Title: cmp.Or(p.Title, c.Title),
					BarKey: ", " + chord, BarKeyFn: func(x Context) string { return x.Leader.Key + " " + chord },
					Bar: p.Bar, When: p.When}
			}
		}
	}
	return BindingEntry{}
}

// OfferedIn are the commands a command line over owner o's table v offers.
func OfferedIn(o Owner, v Variant) []BindingID {
	var ids []BindingID
	for _, c := range commands {
		if slices.ContainsFunc(c.Places, func(p Place) bool { return p.Chord && p.Owner == o && p.Variant == v }) {
			ids = append(ids, c.ID)
		}
	}
	return ids
}

// RunsIn is whether the command id runs while owner o has the keyboard.
func RunsIn(id BindingID, o Owner) bool {
	return o == OwnerMain || slices.ContainsFunc(commands, func(c Command) bool {
		return c.ID == id && slices.ContainsFunc(c.Places, func(p Place) bool { return p.Owner == o })
	})
}
