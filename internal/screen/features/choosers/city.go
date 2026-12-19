package choosers

import (
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
	"github.com/cruiserxyz/sextile/internal/ui/menu"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// KindCity is Now's city chooser, drawn over the settings popup.
const KindCity state.PopupKind = "city"

// CityHint is the chooser's line while nothing is typed: what to type.
const CityHint = "Type a city, e.g. Amsterdam. Narrow it: Paris FR"

// cityCap is the most places one search lists; cityRows the most rows the
// box shows.
const (
	cityCap  = 200
	cityRows = 8
)

// CityKind is the city chooser over the atlas: nothing listed until a search
// is typed, then the places it matches (location.Filter), each by its name
// and country. The atlas is too long to measure, so the box is as wide as its
// hint and grows with the matches up to eight rows.
func CityKind(index []location.Indexed) FinderKind[location.PlaceInfo] {
	return FinderKind[location.PlaceInfo]{
		NoMatch: "(no matches)",
		Empty:   CityHint,
		List: func(q string) []location.PlaceInfo {
			places, _ := location.Filter(index, q, cityCap)
			return places
		},
		Row: func(p location.PlaceInfo, current, cursor bool, _ term.Style) menu.RowSpec {
			return menu.RowSpec{Left: p.Name, Right: []string{p.Country, mark(current)}, Cursor: cursor}
		},
		Fit: func(matches int) dialog.Fit {
			return dialog.Fit{Width: ansi.StringWidth(CityHint), Rows: min(max(matches, 1), cityRows)}
		},
	}
}

// City is Now's city chooser, its search typed as typed (the computer's
// time zone at the first start, decision 0015), its cursor on Now's city
// when the search lists it. Enter hands the place under the cursor to done.
func City(f door.Facts, index []location.Indexed, typed string, done func(door.Facts, location.PlaceInfo, *door.Act)) door.Popup {
	fd := Finder[location.PlaceInfo]{Kind: CityKind(index), Title: dialog.TitleCity, Current: f.Sitting().Place()}
	fd.FilterText = typed
	return defaultFinder(f, fd, KindCity, keys.OwnerCity, done)
}
