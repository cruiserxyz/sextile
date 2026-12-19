package choosers

import (
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/menu"
	"github.com/cruiserxyz/sextile/internal/ui/pane"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// finder.go is the house finder, the zodiac finder and the Nodes and Lilith
// chooser: small pickers in the shared list chassis,
// where Enter casts the chart under the cursor in the choice under the list's
// cursor. They share one shape, so they share one type: a FinderKind says what
// differs (the list, a row, the title's prefix, the pinned choices that lead
// an empty search). "Houses shown as" is not part of the houses finder
// (decision 0072).

// FinderKind is what makes one Finder the house finder and another the zodiac
// finder.
type FinderKind[T comparable] struct {
	// Prefix leads the title ("Houses · "); the chart the choice changes follows.
	Prefix string
	// NoMatch is the note shown when the search matches nothing.
	NoMatch string
	// All is every choice, for the box's size.
	All []T
	// Pinned is how many choices lead an empty search, set apart from the rest by
	// a rule; zero for none.
	Pinned int
	// List is the choices for a search text (lower-cased and trimmed).
	List func(q string) []T
	// Row is one choice as the finder lists it.
	Row func(x T, current, cursor bool, cfg term.Style) menu.RowSpec
	// Empty, when set, is the note shown while nothing is typed and the list
	// is empty: what to type.
	Empty string
	// Fit, when set, is the box's size for the matches listed now, in place
	// of one that holds All: a list too long to measure (the atlas).
	Fit func(matches int) dialog.Fit
}

// Finder is a finder's state. The list machinery is the chassis's.
type Finder[T comparable] struct {
	menu.FuzzyList[T]
	Kind FinderKind[T]

	// Current is the chart's own resolved choice when it opened (marked ●);
	// the cursor starts on it.
	Current T
	// Name is the title's chart: the one Enter changes.
	Name string
	// Title, when set, is the whole title in place of the kind's prefix and
	// the chart's name: a default chooser names no chart.
	Title string
}

// FinderOutcome is what one key decided: Confirmed when Enter fell on a row,
// Chosen the choice under the cursor.
type FinderOutcome[T comparable] struct {
	Dismissed bool
	Confirmed bool
	Chosen    T
}

// ListHeight is the rows of the list at this terminal height, the same number
// Render draws: two fewer while a filter is typed.
func (f Finder[T]) ListHeight(termH int) int { return dialog.FilterListRows(termH, 0, 0, f.FilterText) }

// Refilter recomputes the list.
func (f *Finder[T]) Refilter() {
	f.SetMatches(f.Kind.List(strings.ToLower(strings.TrimSpace(f.FilterText))), false)
}

// Open puts the cursor on the current choice and scrolls it into view.
func (f *Finder[T]) Open(listHeight int) {
	f.Refilter()
	for i, x := range f.Matches {
		if x == f.Current {
			f.Cursor = i
		}
	}
	f.ScrollTo(f.Cursor, listHeight)
}

// Apply runs one action. msg is read only by Type, for the filter text. Space
// does nothing here.
func (f *Finder[T]) Apply(a Action, msg tea.KeyMsg, height int) FinderOutcome[T] {
	var out FinderOutcome[T]
	switch a {
	case Dismiss:
		out.Dismissed = true
		return out
	case Confirm:
		// Nothing under the cursor, nothing to apply: the finder stays open.
		if f.Cursor < 0 || f.Cursor >= len(f.Matches) {
			return out
		}
		out.Confirmed, out.Chosen = true, f.Matches[f.Cursor]
		return out
	}
	switch a {
	case Up:
		f.MoveUp()
		f.ScrollTo(f.Cursor, height)
	case Down:
		f.MoveDown()
		f.ScrollTo(f.Cursor, height)
	case PageUp:
		f.page(menu.PageUp, height)
	case PageDown:
		f.page(menu.PageDown, height)
	case PageEnd:
		f.page(menu.PageEnd, height)
	case PageHome:
		f.page(menu.PageHome, height)
	default:
		if msg.String() == " " {
			break
		}
		if f.TypeKey(msg) {
			f.Refilter()
			f.Cursor = 0
			f.ScrollTo(f.Cursor, height)
		}
	}
	return out
}

// Window is the rows to draw, the index of the first, and whether the rule
// between the pinned choices and the rest is drawn (it takes a row of the
// window, so the window is one row shorter then and still holds the cursor's row).
func (f Finder[T]) Window(height int) (rows []T, off int, rule bool) {
	rows, off = f.WindowAt(f.Cursor, height)
	if f.Kind.Pinned == 0 || strings.TrimSpace(f.FilterText) != "" || height < 2 {
		return rows, off, false
	}
	n := f.Kind.Pinned
	if off <= n-1 && off+len(rows) >= n+1 {
		rows, off = f.WindowAt(f.Cursor, height-1)
		rule = off <= n-1 && off+len(rows) >= n+1
	}
	return rows, off, rule
}

// PageRows is the number of list rows a page can rely on: the rule takes a row
// of the window whenever the window straddles it (Window), so with no filter
// typed the smallest count the render shows is one row short.
func (f Finder[T]) PageRows(height int) int {
	if f.Kind.Pinned > 0 && strings.TrimSpace(f.FilterText) == "" && height >= 2 {
		return height - 1
	}
	return height
}

// page applies a paging key. With pinned choices it is the one rule over
// PageRows, then the stored window is held where Window draws it (the two
// differ by one row only at the end of the list, where the window past the rule
// shows a row more than the page counted on). Without, it is the chassis's.
func (f *Finder[T]) page(op menu.PageOp, height int) {
	if f.Kind.Pinned == 0 {
		f.Page(op, height)
		return
	}
	f.Page(op, f.PageRows(height))
	_, off, _ := f.Window(height)
	f.Offset = off
}

// title is the finder's title: its own when it has one (a default chooser),
// else its kind's prefix and the chart it changes.
func (f Finder[T]) title(cfg term.Style, termW int) string {
	if f.Title != "" {
		return f.Title
	}
	return FinderTitle(f.Kind.Prefix, f.Name, cfg, termW)
}

// Render draws the finder with the chrome and the position counter the popups
// share.
func (f Finder[T]) Render(cfg term.Style, termW, termH int, chrome dialog.Chrome, counter func(cursor, total int) *dialog.Counter) string {
	return dialog.Render(dialog.Box{
		Title:    f.title(cfg, termW),
		Fit:      f.fit(cfg),
		Position: counter(f.Cursor, len(f.Matches)),
		Scroll: func(height int) (pane.Viewport, int) {
			rows, off, _ := f.Window(max(height, 0))
			return pane.Viewport{Total: len(f.Matches), Visible: len(rows), Offset: off}, 0
		},
		Filter: &dialog.Filter{Prompt: dialog.FindPrompt, Text: f.FilterText},
	}, cfg, termW, termH, chrome, func(width, height int) string {
		return menu.RenderPinnedBody(menu.PinnedBody{Rows: f.rows(cfg, width, max(height, 0))}, width, height)
	})
}

// fit is the finder's size: wide enough for the longest choice and as tall as
// all of them (and the rule, while no search is typed). A search leaves rows
// blank.
func (f Finder[T]) fit(cfg term.Style) dialog.Fit {
	if f.Kind.Fit != nil {
		return f.Kind.Fit(len(f.Matches))
	}
	fit := dialog.Fit{Rows: len(f.Kind.All)}
	if f.Kind.Pinned > 0 {
		fit.Rows++
	}
	for _, x := range f.Kind.All {
		fit.Width = max(fit.Width, menu.RowWidth(f.Kind.Row(x, false, false, cfg), cfg))
	}
	return fit
}

// rows renders the visible choices.
func (f Finder[T]) rows(cfg term.Style, width, height int) []string {
	if height < 1 {
		return nil
	}
	if len(f.Matches) == 0 {
		if f.Kind.Empty != "" && strings.TrimSpace(f.FilterText) == "" {
			return []string{menu.Note(f.Kind.Empty, width, cfg)}
		}
		return []string{menu.Note(f.Kind.NoMatch, width, cfg)}
	}
	rows, off, rule := f.Window(height)
	out := make([]string, 0, len(rows)+1)
	for i, x := range rows {
		if rule && off+i == f.Kind.Pinned {
			out = append(out, menu.Rule(cfg, width))
		}
		out = append(out, menu.Row(f.Kind.Row(x, x == f.Current, off+i == f.Cursor, cfg), cfg, width))
	}
	return out
}

// FinderTitle is the title the finders wear: prefix and the chart the choice
// changes, cut to what the box's title may take beside the filter note
// (dialog.FilterTitleBudget).
func FinderTitle(prefix, name string, cfg term.Style, termW int) string {
	return prefix + term.CutRight(name, dialog.FilterTitleBudget(termW)-ansi.StringWidth(prefix), cfg)
}

// HousePinned are the seven systems that lead an empty search, in this order.
var HousePinned = []recipe.HouseSystem{
	recipe.Placidus, recipe.Koch, recipe.WholeSign, recipe.Equal,
	recipe.Porphyry, recipe.Regiomontanus, recipe.Campanus,
}

func isHousePinned(h recipe.HouseSystem) bool {
	for _, p := range HousePinned {
		if p == h {
			return true
		}
	}
	return false
}

// mark is a row's current-choice mark: two cells, the dot and the room a
// wide-drawn dot spills into.
func mark(current bool) string {
	if current {
		return "● "
	}
	return "  "
}

// HouseKind is the house finder: Astrolog's 22 house systems. An empty search
// is the pinned seven and then the other fifteen alphabetically, each system
// once. Any text makes one list of all 22 ranked by location.MatchTier (exact,
// starts-with, contains, then the typed letters in order), ties in Astrolog's
// own order.
func HouseKind() FinderKind[recipe.HouseSystem] {
	var all []recipe.HouseSystem
	for h := recipe.HouseSystem(0); h < recipe.HouseSystemCount; h++ {
		all = append(all, h)
	}
	return FinderKind[recipe.HouseSystem]{
		Prefix:  dialog.TitleHouses + " · ",
		NoMatch: "(no matching house systems)",
		All:     all,
		Pinned:  len(HousePinned),
		List: func(q string) []recipe.HouseSystem {
			if q == "" {
				out := append([]recipe.HouseSystem(nil), HousePinned...)
				var rest []recipe.HouseSystem
				for h := recipe.HouseSystem(0); h < recipe.HouseSystemCount; h++ {
					if !isHousePinned(h) {
						rest = append(rest, h)
					}
				}
				sort.SliceStable(rest, func(i, j int) bool {
					return strings.ToLower(question.HouseName(rest[i])) < strings.ToLower(question.HouseName(rest[j]))
				})
				return append(out, rest...)
			}
			var hits []recipe.HouseSystem
			var tiers []int
			for h := recipe.HouseSystem(0); h < recipe.HouseSystemCount; h++ {
				if t := location.MatchTier(strings.ToLower(question.HouseName(h)), q); t > 0 {
					hits = append(hits, h)
					tiers = append(tiers, t)
				}
			}
			return menu.RankByTier(hits, tiers)
		},
		Row: func(h recipe.HouseSystem, current, cursor bool, _ term.Style) menu.RowSpec {
			return menu.RowSpec{
				Left:   question.HouseName(h),
				Right:  []string{question.HouseCode(h), mark(current)},
				Cursor: cursor,
				Pinned: true,
			}
		},
	}
}

// zodiacNameColumn is the width a row gives the zodiac's name before the
// account of its offset begins.
const zodiacNameColumn = 17

// ZodiacKind is the zodiac finder: Tropical and Astrolog's ten named ayanamsas.
// All eleven in order for an empty search, else the zodiacs the text matches,
// ranked by location.MatchTier as the house finder ranks, ties in order.
func ZodiacKind() FinderKind[recipe.Zodiac] {
	all := recipe.NamedZodiacs()
	return FinderKind[recipe.Zodiac]{
		Prefix:  dialog.TitleZodiac + " · ",
		NoMatch: "(no matching zodiacs)",
		All:     all,
		List: func(q string) []recipe.Zodiac {
			var hits []recipe.Zodiac
			var tiers []int
			for _, z := range all {
				if q == "" {
					hits = append(hits, z)
					tiers = append(tiers, 0)
				} else if t := location.MatchTier(strings.ToLower(z.Name()), q); t > 0 {
					hits = append(hits, z)
					tiers = append(tiers, t)
				}
			}
			return menu.RankByTier(hits, tiers)
		},
		Row: func(z recipe.Zodiac, current, cursor bool, _ term.Style) menu.RowSpec {
			left := z.Name()
			if gloss := question.ZodiacOffsetText(z); gloss != "" {
				left += strings.Repeat(" ", max(zodiacNameColumn-ansi.StringWidth(left), 1)) + gloss
			}
			return menu.RowSpec{
				Left:   left,
				Right:  []string{question.ZodiacCode(z), mark(current)},
				Cursor: cursor,
				Pinned: true,
			}
		},
	}
}

// ZodiacKindWithFile is ZodiacKind with one row first for file, a chart
// file's own sidereal offset that no named ayanamsa has, worded from its tag:
// "Sidereal +2.5, from its file". Choosing it records nothing: no record names
// an offset, and the file's own is what Astrolog reads.
func ZodiacKindWithFile(file recipe.Zodiac) FinderKind[recipe.Zodiac] {
	k := ZodiacKind()
	tag := question.ZodiacCode(file)
	words := "Sidereal " + tag + ", from its file"
	k.All = append([]recipe.Zodiac{file}, k.All...)
	list, row := k.List, k.Row
	k.List = func(q string) []recipe.Zodiac {
		hits := list(q)
		if q == "" || location.MatchTier(strings.ToLower(words), q) > 0 {
			hits = append([]recipe.Zodiac{file}, hits...)
		}
		return hits
	}
	k.Row = func(z recipe.Zodiac, current, cursor bool, st term.Style) menu.RowSpec {
		if z != file {
			return row(z, current, cursor, st)
		}
		return menu.RowSpec{Left: words, Right: []string{tag, mark(current)}, Cursor: cursor, Pinned: true}
	}
	return k
}

// nodeFormNames are the four castable pairs as the Nodes and Lilith chooser
// words them, in the order of recipe.NodeForm.
var nodeFormNames = [...]string{
	"Mean Node, mean Lilith",
	"True Node, true Lilith",
	"Mean Node, natural Lilith",
	"True Node, natural Lilith",
}

// NodeFormName is the pair as the chooser words it.
func NodeFormName(f recipe.NodeForm) string { return nodeFormNames[f] }

// NodesKind is the Nodes and Lilith chooser: the four pairs Astrolog casts, in
// the fixed order of recipe.NodeForm, whatever is typed. The right column says
// note on the home pair (`from its file`, `your default`) and nothing else.
func NodesKind(home recipe.NodeForm, note string) FinderKind[recipe.NodeForm] {
	var all []recipe.NodeForm
	for f := recipe.NodesMean; f <= recipe.NodesTrueNatural; f++ {
		all = append(all, f)
	}
	return FinderKind[recipe.NodeForm]{
		Prefix:  dialog.TitleNodes + " · ",
		NoMatch: "(no matching pairs)",
		All:     all,
		List: func(q string) []recipe.NodeForm {
			var out []recipe.NodeForm
			for _, f := range all {
				if q == "" || strings.Contains(strings.ToLower(NodeFormName(f)), q) {
					out = append(out, f)
				}
			}
			return out
		},
		Row: func(f recipe.NodeForm, current, cursor bool, _ term.Style) menu.RowSpec {
			right := ""
			if f == home {
				right = note
			}
			return menu.RowSpec{Left: NodeFormName(f), Right: []string{right, mark(current)}, Cursor: cursor, Pinned: true}
		},
	}
}
