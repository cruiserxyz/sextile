package choosers

import (
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
	"github.com/cruiserxyz/sextile/internal/ui/menu"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// The Commands key chooser and the two colour choosers, drawn over the
// settings popup (Sprint III piece 2): what is chosen there is written to the
// settings file and in force at once.
const (
	KindCommandsKey     state.PopupKind = "commands-key"
	KindFocusColour     state.PopupKind = "focus-colour"
	KindCursorRowColour state.PopupKind = "cursor-row-colour"
)

// CommandsKeyKind lists free, the keys the Commands key may be, in their
// order; a search keeps the key typed.
func CommandsKeyKind(free []string) FinderKind[string] {
	return FinderKind[string]{
		NoMatch: "(not a free key)",
		All:     free,
		List: func(q string) []string {
			if q == "" {
				return slices.Clone(free)
			}
			if slices.Contains(free, q) {
				return []string{q}
			}
			return nil
		},
		Row: func(k string, current, cursor bool, _ term.Style) menu.RowSpec {
			return menu.RowSpec{Left: k, Right: []string{mark(current)}, Cursor: cursor}
		},
	}
}

// CommandsKey is the Commands key chooser: the keys free lists, its cursor on
// the key in force. Enter hands the key under the cursor to done.
func CommandsKey(f door.Facts, free []string, current string, done func(door.Facts, string, *door.Act)) door.Popup {
	fd := Finder[string]{Kind: CommandsKeyKind(free), Title: dialog.TitleCommandsKey, Current: current}
	return defaultFinder(f, fd, KindCommandsKey, keys.OwnerCommandsKey, done)
}

// colourCount is the terminal colours a chooser lists by number.
const colourCount = 256

// ColourKind lists the colours 0 to 255, each with a swatch in it while
// colours are on, and current first when it is not one of them (a "#rrggbb"
// of the file). A search keeps the colours whose name starts with it.
func ColourKind(current string) FinderKind[string] {
	all := make([]string, 0, colourCount+1)
	if _, err := strconv.Atoi(current); err != nil && current != "" {
		all = append(all, current)
	}
	for n := range colourCount {
		all = append(all, strconv.Itoa(n))
	}
	return FinderKind[string]{
		NoMatch: "(no such colour)",
		All:     all,
		List: func(q string) []string {
			var out []string
			for _, c := range all {
				if strings.HasPrefix(strings.ToLower(c), q) {
					out = append(out, c)
				}
			}
			return out
		},
		Row: func(c string, current, cursor bool, cfg term.Style) menu.RowSpec {
			swatch := ""
			if cfg.UseColor() {
				swatch = lipgloss.NewStyle().Foreground(lipgloss.Color(c)).Render("███")
			}
			return menu.RowSpec{Left: c, Right: []string{swatch, mark(current)}, Cursor: cursor}
		},
	}
}

// Colour is a colour chooser titled title, of the popup kind, its cursor on
// the colour in force. Enter hands the colour under the cursor to done.
func Colour(f door.Facts, kind state.PopupKind, title, current string, done func(door.Facts, string, *door.Act)) door.Popup {
	fd := Finder[string]{Kind: ColourKind(current), Title: title, Current: current}
	return defaultFinder(f, fd, kind, keys.OwnerColour, done)
}
