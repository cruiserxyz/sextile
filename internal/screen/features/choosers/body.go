package choosers

import (
	"cmp"
	"fmt"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/menu"
	"github.com/cruiserxyz/sextile/internal/ui/pane"
	"github.com/cruiserxyz/sextile/internal/ui/term"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// body.go is the bodies chooser's state: which objects
// the chart draws, in the aspects chooser's chassis. Group rows sit pinned
// above the list, the aspect families' shape, and one combined cursor walks
// them first, so the list index is the cursor minus GroupRows(). Below the
// list, after a blank line, the bottom line counts the ticked bodies and
// explains the group marks: 134 rows fit on no screen, so the count is where
// the size of the chosen set stays visible while the list is filtered.

// Body is the selector's state. The list machinery is embedded, so
// FilterText, cursor, matches and truncated all come from the chassis.
type Body struct {
	menu.FuzzyList[aspect.RegistryObject]

	// Title, when set, is the title in place of "Bodies": a default
	// chooser's.
	Title string

	// Note is the message zone's line while the cursor's body has none of
	// its own.
	Note string

	// CompactOffset is the first row of the one list a box too short for the
	// pinned block draws (compact mode).
	CompactOffset int

	// registry is every object the user's binary carries, read once at
	// startup from `astrolog -R1 -HO`. Nil until it has been read; the modal
	// refuses to open.
	Registry []aspect.RegistryObject

	// selected holds Astrolog object NUMBERS the operator has ticked. The
	// registry is 0-based and runs to 133.
	Selected map[int]bool

	// Defaults are the objects the lens draws when the operator has chosen
	// nothing, as Astrolog's own numbers: what the Restore row ticks. The model supplies
	// them (only it can ask the lens), and nil means it had none to give.
	Defaults []int

	// Entry is the policy in force when the chooser opened: Esc with the
	// ticks as they were changes nothing.
	Entry recipe.ObjectPolicy

	// Absent is the startup probe's answer: object number to the file it lacks.
	Absent map[int]string
	// Said is what Astrolog wrote for each absent object (object number to its
	// first stderr line); no entry when it wrote nothing.
	Said map[int]string
}

// objectUnderCursor is the registry object on the cursor row, if any. The
// cursor walks the group rows first, so on one of them there is none.
func (b Body) ObjectUnderCursor() (aspect.RegistryObject, bool) {
	i := b.Cursor - GroupRows()
	if i < 0 || i >= len(b.Matches) {
		return aspect.RegistryObject{}, false
	}
	return b.Matches[i], true
}

// ProbeEntry is why Astrolog cannot draw a body: the line it wrote ("" when
// it wrote nothing).
type ProbeEntry struct{ Said string }

// Undrawable is the startup probe's verdict for obj when Astrolog cannot draw
// it.
func (b Body) Undrawable(obj int) (ProbeEntry, bool) {
	if _, absent := b.Absent[obj]; !absent {
		return ProbeEntry{}, false
	}
	return ProbeEntry{Said: b.Said[obj]}, true
}

// SetAbsent takes the startup probe's answer (the file each absent object
// lacks and the line Astrolog wrote for it) and lists again: the rows it names
// are ordered by it (Refilter).
func (b *Body) SetAbsent(absent, said map[int]string) {
	b.Absent = absent
	b.Said = said
	b.Refilter()
}

// The box keeps two lines at the bottom (dialog.Box.Zone): a blank buffer line
// and the bottom line, which is the count and the legend (TagBar) or, while the
// cursor is on an object Astrolog cannot draw, the message about its missing
// file in their place. Neither wraps into the list
// height, so the window cannot resize under a moving cursor.

// refilter recomputes the visible objects. A body matches by its own name or by
// the name of its group (typing "angles" lists the four), both through
// location.MatchTier, the group's only by its exact or prefix tier, and its
// own-name matches rank before every group-name match, best tier first in each, ties in registry order. The name is the only
// text a row carries: the registry has no abbreviation field.
//
// A row Astrolog cannot draw comes after every row it can: with no filter the
// drawable objects in registry order, then all the others in registry order,
// across the groups; with a filter the drawable matches in their rank order,
// then the others in theirs. The order is made when the
// list is made, so a verdict that lands later marks its row where it stands and
// never moves it under the cursor.
func (b *Body) Refilter() {
	if b.Registry == nil {
		b.Clear()
		return
	}
	q := strings.ToLower(strings.TrimSpace(b.FilterText))
	if q == "" {
		b.SetMatches(b.undrawableLast(), false)
		return
	}
	var hits, gone []aspect.RegistryObject
	var ranks, goneRanks []int
	for _, o := range b.Registry {
		rank := 0
		if t := location.MatchTier(strings.ToLower(o.Name), q); t > 0 {
			rank = ownNameRank + t
		} else if t := location.MatchTier(strings.ToLower(recipe.ObjectGroups[recipe.ObjectGroupOf(o.Number)].Name), q); t >= groupNameTier {
			rank = t
		}
		if rank == 0 {
			continue
		}
		if _, bad := b.Undrawable(o.Number); bad {
			gone = append(gone, o)
			goneRanks = append(goneRanks, rank)
			continue
		}
		hits = append(hits, o)
		ranks = append(ranks, rank)
	}
	b.SetMatches(append(menu.RankByTier(hits, ranks), menu.RankByTier(gone, goneRanks)...), false)
}

// ownNameRank lifts every own-name tier (1 to 4) above every group-name tier.
const ownNameRank = 4

// groupNameTier is the weakest match of a group's name that lists its members:
// the prefix (3) or the exact name (4). A group's name found inside, or as a
// scattering of letters (`e`, `an`), would list whole groups for a letter or
// two, so only an own-name match does that.
const groupNameTier = 3

// undrawableLast is the registry in its own order, except that every object
// Astrolog cannot draw comes after all the others, in registry order too.
func (b Body) undrawableLast() []aspect.RegistryObject {
	out := make([]aspect.RegistryObject, 0, len(b.Registry))
	var gone []aspect.RegistryObject
	for _, o := range b.Registry {
		if _, bad := b.Undrawable(o.Number); bad {
			gone = append(gone, o)
		} else {
			out = append(out, o)
		}
	}
	return append(out, gone...)
}

// Open seeds the selector from the policy in force.
//
// The seed when there is NO override is the lens's own drawn set, not every
// object the registry carries. The aspect chooser seeds all counting aspects
// there, but the two cases are not alike in size.
// Aspects: 24 rows, of which the host has most on. Objects: 134 rows, of which
// the shipped lens draws eighteen. Seeding everything would mean the operator
// opens the selector, unticks one fixed star, confirms, and gets a 133-object
// wheel they never asked for — the first keystroke silently widening the chart
// by two orders of magnitude rather than by a little.
//
// Seeding from what is on screen keeps the analogy where it actually holds: the
// aspect chooser's defect is that it seeds from the REGISTRY instead of from
// what the chart is doing, and this seeds from what the chart is doing. When
// the aspect side is fixed it will move toward this, not away from it.
func Open(registry []aspect.RegistryObject, policy recipe.ObjectPolicy, lensDefault []int) Body {
	st := Body{Registry: registry, Selected: map[int]bool{}, Entry: policy}
	st.Lead = RestoreRow
	if policy.Baseline == recipe.Explicit {
		for _, n := range policy.Selection {
			st.Selected[n] = true
		}
	} else {
		for _, n := range lensDefault {
			st.Selected[n] = true
		}
	}
	st.Refilter()
	return st
}

// policy turns the ticked set into an ObjectPolicy. It is always Explicit, an
// empty set included; the model reads an empty one as no choice and puts the
// default policy in force (chosenObjects).
//
// Nodes is carried over from the entry policy rather than dropped.
// It selects the variants of objects 16, 17 and 18 (mean, true or natural),
// which is orthogonal to which objects are drawn: losing it here would silently
// change the form of the Nodes and Lilith the first time the operator opened
// this modal, in a slice that is not about them at all.
func (b Body) Policy() recipe.ObjectPolicy {
	sel := make([]int, 0, len(b.Selected))
	for n, on := range b.Selected {
		if on {
			sel = append(sel, n)
		}
	}
	sort.Ints(sel)
	return recipe.ObjectPolicy{
		Baseline:  recipe.Explicit,
		Selection: sel,
		Nodes:     b.Entry.Nodes,
	}
}

// toggleAt flips the row under the cursor. Out-of-range is a no-op rather than
// a panic: a filter can empty the list while the cursor still holds a value.
//
// The cursor is combined, as in the aspect chooser: the first GroupRows()
// positions are the group rows, and the list index is the cursor minus them.
func (b *Body) ToggleAt(cursor int) {
	if cursor >= 0 && cursor < GroupRows() {
		b.ToggleGroup(cursor)
		return
	}
	i := cursor - GroupRows()
	if i < 0 || i >= len(b.Matches) {
		return
	}
	n := b.Matches[i].Number
	if b.cannotTick(n) {
		return
	}
	b.Selected[n] = !b.Selected[n]
}

// cannotTick is true for an object with no ephemeris file that is not ticked: it
// can be unticked, never ticked, because a chart asking only for such objects
// would be an empty one.
func (b Body) cannotTick(n int) bool {
	_, bad := b.Undrawable(n)
	return bad && !b.Selected[n]
}

// groupRows is how many pinned group rows sit above the list.
func GroupRows() int { return len(recipe.ObjectGroups) }

// RestoreRow is the lead row of the list: Enter on it ticks the lens's default
// bodies.
const RestoreRow = "+ Restore the default bodies"

// PinnedRows is the lines pinned above the list: the lead row, the group rows
// and the rule under them. The lead row and the group rows are cursor rows.
func PinnedRows() int { return 1 + GroupRows() + 1 }

// totalRows is the group block plus the filtered list.
func (b Body) TotalRows() int { return GroupRows() + len(b.Matches) }

// groupMembers is the object numbers of group g that the filter leaves
// visible, less the ones the group never ticks (Earth, in Planets). Like the
// aspect families, a group follows the filter: its count, its state and its
// toggle all act on what the operator can see.
func (b Body) groupMembers(g int) []int {
	var out []int
	for _, o := range b.Matches {
		if recipe.ObjectGroupOf(o.Number) == g && !recipe.ObjectManual(o.Number) {
			out = append(out, o.Number)
		}
	}
	return out
}

// groupTicked is how many of group g's visible members are ticked, and how
// many could be: none, some or all of them is how a group row reads, derived
// every render. A member that cannot be ticked (no ephemeris file, not ticked)
// is left out of both counts: it would otherwise keep the group short of "all"
// for good, and Space on the row would try to tick it again forever.
func (b Body) groupTicked(g int) (on, total int) {
	for _, n := range b.groupMembers(g) {
		if b.cannotTick(n) {
			continue
		}
		total++
		if b.Selected[n] {
			on++
		}
	}
	return on, total
}

// toggleGroup ticks every visible member that can be ticked unless all of them
// are ticked, then unticks them all (Aspects.ToggleFamily, with the members that
// cannot be ticked left out of "all").
func (b *Body) ToggleGroup(g int) {
	members := b.groupMembers(g)
	if len(members) == 0 {
		return
	}
	on, total := b.groupTicked(g)
	want := on != total
	for _, n := range members {
		if want && b.cannotTick(n) {
			continue
		}
		b.Selected[n] = want
	}
}

// RestoreDefaults ticks the lens's default bodies and nothing else (Enter on the
// lead row), and says it did. With no defaults given it does nothing.
func (b *Body) RestoreDefaults() bool {
	if len(b.Defaults) == 0 {
		return false
	}
	b.Selected = make(map[int]bool, len(b.Defaults))
	for _, n := range b.Defaults {
		b.Selected[n] = true
	}
	return true
}

// ListHeight is the rows the list gets: the box's list area, less the message
// zone and the pinned group block with its rule. Navigation needs the same
// number drawing does, or the cursor lands outside the window that was painted.
// A long note takes more rows while it shows; the drawn window then keeps the
// cursor on screen by itself (WindowAt).
func ListHeight(termH int, filter string) int {
	return dialog.FilterListRows(termH, PinnedRows(), dialog.ZoneRows, filter)
}

// compact is whether the box is too short to pin the group block above even one
// body: the lead row, the groups and the bodies then scroll as one list.
func compact(height int) bool { return height < PinnedRows()+1 }

// Render draws the selector: a flat filtered list, a blank line and the bottom
// line (the count and legend, or the probe's note about a body Astrolog cannot
// draw in their place).
//
// The frame's top edge, border and dimming arrive as chrome, and counter writes
// `N of M` for the cursor and the row total it is given.
func (state Body) Render(cfg term.Style, termW, termH int, chrome dialog.Chrome, counter func(cursor, total int) *dialog.Counter) string {
	status, ok := bodyProbeStatus(state)
	if !ok {
		status = state.Note
	}
	return dialog.Render(dialog.Box{
		Title:    cmp.Or(state.Title, dialog.TitleBodies),
		Fit:      bodyFit(state, cfg),
		Position: counter(state.LeadRows()+state.Cursor, state.LeadRows()+state.TotalRows()),
		Scroll: func(height int) (pane.Viewport, int) {
			if compact(height) {
				start := state.compactStart(height)
				return pane.Viewport{Total: 1 + state.TotalRows(), Visible: height, Offset: start}, 0
			}
			h := height - PinnedRows()
			_, offset := state.WindowAt(state.Cursor-GroupRows(), h)
			return pane.Viewport{Total: len(state.Matches), Visible: h, Offset: offset}, PinnedRows()
		},
		Filter:  &dialog.Filter{Prompt: dialog.FindPrompt, Text: state.FilterText},
		Zone:    true,
		Fixed:   PinnedRows(),
		Message: status,

		MessageLines: 2,
		Foot:         TagBar(state, termW, cfg),
		KeepRows:     PinnedRows() + 1,
	}, cfg, termW, termH, chrome, func(width, height int) string {
		if compact(height) {
			return menu.Block(state.compactRows(cfg, width, height), width, height)
		}
		return menu.RenderPinnedBody(menu.PinnedBody{
			Above: append(append([]string{menu.LeadRow(state.Lead, state.OnLead(), cfg, width)}, PinnedGroupRows(state, cfg, width)...), menu.Rule(cfg, width)),
			Rows:  ListRows(state, cfg, width, height-PinnedRows()),
		}, width, height)
	})
}

// compactCursor is the cursor's place among the lead row, the group rows and
// the bodies drawn as one list; the lead row's cursor is -1.
func (b Body) compactCursor() int {
	return 1 + b.Cursor
}

// compactHeight is the rows the one list has when the box is too short to pin
// the group block, and whether it is: the box has taken over the band and the
// rows its pinned block leaves are fewer than one body. The box has no search
// line (the filter form), so it has two rows more than ListHeight counts, and
// two fewer while a filter is typed.
func compactHeight(termH int, filter string) (int, bool) {
	if dialog.ListHeight(termH)+2-dialog.ZoneRows-PinnedRows() >= dialog.MinListRows {
		return 0, false
	}
	h := dialog.FilterWindow(dialog.ListHeight(termH)+4-dialog.ZoneRows, filter)
	return h, compact(h)
}

// ScrollCompact moves the compact list's window when the cursor moved, by the
// rule every list that scrolls by step follows (menu.ScrollToShow).
func (b *Body) ScrollCompact(termH int) {
	if h, ok := compactHeight(termH, b.FilterText); ok {
		b.CompactOffset = menu.ScrollToShow(b.CompactOffset, b.compactCursor(), 1+b.TotalRows(), h)
	}
}

// compactStart is the first row drawn: the stored window, moved the least that
// keeps the cursor row in it.
func (b Body) compactStart(height int) int {
	return menu.ScrollToShow(b.CompactOffset, b.compactCursor(), 1+b.TotalRows(), height)
}

// compactRows is the lead row, the group rows and the bodies as one scrolling
// list, so the cursor row is drawn whatever the height. The rule is not drawn.
func (b Body) compactRows(cfg term.Style, width, height int) []string {
	all := append([]string{menu.LeadRow(b.Lead, b.OnLead(), cfg, width)}, PinnedGroupRows(b, cfg, width)...)
	all = append(all, ListRows(b, cfg, width, max(len(b.Matches), 1))...)
	start := b.compactStart(height)
	return all[start:min(start+height, len(all))]
}

// bodyFit is the selector's size, decided when it opens for everything it could
// show: wide enough for the legend of the bottom line, the group rows and the widest
// body of the registry, and for a sentence in the message zone (the cursor
// moves onto a body Astrolog cannot draw); as tall as the
// group block, its rule and every body. The zone's rows (the blank line and the
// bottom line) are the box's (dialog.Box.Zone).
func bodyFit(state Body, cfg term.Style) dialog.Fit {
	fit := dialog.Fit{Width: menu.RowWidth(menu.RowSpec{Left: RestoreRow}, cfg), Rows: PinnedRows() + max(len(state.Registry), 1)}
	for i := range recipe.ObjectGroups {
		// The widest the row can get: every member ticked, so the box does not
		// change width as bodies are ticked.
		all := 0
		for _, o := range state.Registry {
			if recipe.ObjectGroupOf(o.Number) == i && !recipe.ObjectManual(o.Number) {
				all++
			}
		}
		fit.Width = max(fit.Width, menu.RowWidth(menu.RowSpec{Left: groupRowText(GroupMarkNone, i, all, all)}, cfg))
	}
	for _, o := range state.Registry {
		fit.Width = max(fit.Width, menu.RowWidth(Row(state, o, false, cfg), cfg))
	}
	// The count is as wide as it can get, so the box does not change width as
	// bodies are ticked.
	fit.Width = max(fit.Width, ansi.StringWidth(bodyTagLegend(state, len(state.Registry))))
	// The line for the note about a body Astrolog cannot draw is as wide as a
	// sentence: which body, and which files it is missing.
	fit.Width = max(fit.Width, dialog.ProseWidth)
	return fit
}

// ListRows renders the filtered list.
func ListRows(state Body, cfg term.Style, width, height int) []string {
	if height < 1 {
		return nil
	}
	if state.Registry == nil {
		return []string{menu.Note("(Astrolog's list of bodies could not be read)", width, cfg)}
	}
	if len(state.Matches) == 0 {
		return []string{menu.Note("(no body of that name)", width, cfg)}
	}
	// The list's own index is the combined cursor minus the group rows; a
	// negative one means the cursor is up in the group block.
	listCursor := state.Cursor - GroupRows()
	visible, offset := state.WindowAt(listCursor, height)
	rows := make([]string, 0, len(visible))
	for i, o := range visible {
		rows = append(rows, menu.Row(Row(state, o, listCursor >= 0 && offset+i == listCursor, cfg), cfg, width))
	}
	return rows
}

// The three marks a group row draws, and the legend in the tag bar explains.
const (
	GroupMarkAll  = "●"
	GroupMarkSome = "◐"
	GroupMarkNone = "○"
)

// PinnedGroupRows renders the pinned group block: state glyph, name and how many
// of the members the filter leaves visible are ticked, in the aspect families'
// form.
func PinnedGroupRows(state Body, cfg term.Style, width int) []string {
	rows := make([]string, 0, GroupRows())
	for i := range recipe.ObjectGroups {
		rows = append(rows, menu.Row(bodyGroupRow(state, i, state.Cursor == i), cfg, width))
	}
	return rows
}

// bodyGroupRow is one group of the pinned block.
func bodyGroupRow(state Body, i int, cursor bool) menu.RowSpec {
	mark := GroupMarkNone
	on, total := state.groupTicked(i)
	switch {
	case on == 0:
	case on == total:
		mark = GroupMarkAll
	default:
		mark = GroupMarkSome
	}
	return menu.RowSpec{
		Left:   groupRowText(mark, i, on, len(state.groupMembers(i))),
		Cursor: cursor,
	}
}

// groupRowText is a group row: the mark, the name padded to the longest name
// and how many of the members the filter leaves visible are ticked.
func groupRowText(mark string, i, on, members int) string {
	width := 0
	for _, g := range recipe.ObjectGroups {
		width = max(width, len(g.Name))
	}
	return fmt.Sprintf("[%s ] %-*s (%d/%d)", mark, width, recipe.ObjectGroups[i].Name, on, members)
}

// bodyProbeStatus is the bottom line (in place of the count) while the cursor is on a
// body Astrolog cannot draw: what Astrolog itself said about it.
func bodyProbeStatus(state Body) (string, bool) {
	cur, ok := state.ObjectUnderCursor()
	if !ok {
		return "", false
	}
	return ProbeStatusFor(state, cur)
}

// ProbeStatusFor is that line for one body.
func ProbeStatusFor(state Body, o aspect.RegistryObject) (string, bool) {
	e, marked := state.Undrawable(o.Number)
	if !marked {
		return "", false
	}
	if e.Said == "" {
		return fmt.Sprintf("Astrolog cannot place %s here and did not say why", o.Name), true
	}
	return "Astrolog: " + e.Said, true
}

// Row is one object: tick box and the object's full name, on the left, with
// no right cell.
//
// Bodies have no angle and no orb, so the aspect
// chooser's four-field row does not transfer and nothing replaces it. The
// registry number is deliberately NOT shown: the short form lives in the tag
// bar and nowhere else.
func Row(state Body, o aspect.RegistryObject, onCursor bool, cfg term.Style) menu.RowSpec {
	mark := " "
	if state.Selected[o.Number] {
		mark = "✓"
	}
	name := o.Name
	_, marked := state.Undrawable(o.Number)
	if marked {
		// Astrolog could not draw it: a `!` before the name (red with colours
		// on, also under the cursor band), the row faint around it.
		name = term.RenderErrorMark("!", cfg) + " " + name
	}
	return menu.RowSpec{
		Left:   fmt.Sprintf("[%s] %s", mark, name),
		Cursor: onCursor,
		Dim:    marked,
	}
}

// TagBar is the bottom line of the box: how many bodies are ticked and what
// the group marks mean. The count is of the whole selection, whatever the
// filter shows, because the list cannot show it (134 rows do not fit and a
// filter hides most of what is ticked). The names of the ticked bodies are not
// listed any more. It never wraps; it is cut to width.
func TagBar(state Body, width int, cfg term.Style) string {
	n := 0
	for _, o := range state.Registry {
		if state.Selected[o.Number] {
			n++
		}
	}
	return term.CutRight(bodyTagLegend(state, n), width, cfg)
}

// bodyTagLegend is the bottom line: the count of ticked bodies and
// what the group marks mean.
func bodyTagLegend(state Body, n int) string {
	return fmt.Sprintf("%d of %d selected · %s all %s some %s none",
		n, len(state.Registry), GroupMarkAll, GroupMarkSome, GroupMarkNone)
}

// Outcome is what one key decided: Confirmed carries the policy the caller
// puts in force as the selector closes.
type Outcome struct {
	Confirmed bool
	// Dismissed is a Confirmed that came from Esc rather than Enter: the
	// ticks stay in force, and with none made there is nothing to apply.
	Dismissed bool
	// Restored is Enter on the Restore row: the default bodies are ticked.
	Restored bool
	Policy   recipe.ObjectPolicy
}

// Apply runs one action. msg is the key that caused it, read only by Type for
// the filter text; listHeight is the rows the list is drawn with.
//
// Nothing here starts an Astrolog process: every branch returns state only, and
// only closing hands a policy back to the caller.
func (b *Body) Apply(a Action, msg tea.KeyMsg, listHeight int) Outcome {
	switch a {
	case Confirm, Keep:
		if b.OnLead() {
			return Outcome{Restored: b.RestoreDefaults()}
		}
		return Outcome{Confirmed: true, Policy: b.Policy()}
	case Dismiss:
		return Outcome{Confirmed: true, Dismissed: true, Policy: b.Policy()}
	case Up:
		if b.Cursor > b.HomeCursor() {
			b.Cursor--
		}
		b.ScrollTo(b.Cursor-GroupRows(), listHeight)
	case Down:
		if b.Cursor+1 < b.TotalRows() {
			b.Cursor++
		}
		b.ScrollTo(b.Cursor-GroupRows(), listHeight)
	case PageUp:
		b.pageBodies(menu.PageUp, listHeight)
	case PageDown:
		b.pageBodies(menu.PageDown, listHeight)
	case PageHome:
		b.pageBodies(menu.PageHome, listHeight)
	case PageEnd:
		b.pageBodies(menu.PageEnd, listHeight)
	case Toggle:
		b.ToggleAt(b.Cursor)
	default:
		if b.TypeKey(msg) {
			cur := b.Cursor // Refilter resets it
			b.Refilter()
			b.Cursor = menu.CursorAfterTyping(cur, GroupRows(), len(b.Matches))
			b.ScrollTo(b.Cursor-GroupRows(), listHeight)
		}
	}
	return Outcome{}
}

// pageBodies applies a paging key by the one rule, then holds the stored
// window where the render draws it for the cursor's new row.
func (b *Body) pageBodies(op menu.PageOp, listHeight int) {
	b.PageBelow(GroupRows(), op, listHeight)
	_, b.Offset = b.WindowAt(b.Cursor-GroupRows(), listHeight)
}
