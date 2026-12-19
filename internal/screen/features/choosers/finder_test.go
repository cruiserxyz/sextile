package choosers

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/sitting"
)

// The finders by their keys (old ui/house_finder_test.go,
// ui/zodiac_finder_test.go, for what does not need the old Model): the list,
// the pinned systems, and that Enter applies the row the screen marks.

// houseFinder is an open house finder on Whole Sign, whose Enter records the
// choice into *chosen, drawn at w x h.
func houseFinder(t *testing.T, name string, w, h int, chosen *[]recipe.HouseSystem) (finderPopup[recipe.HouseSystem], door.Facts) {
	t.Helper()
	f := door.NewFacts(sitting.Sitting{}, state.State{}, nil, w, h)
	p := finderPopup[recipe.HouseSystem]{
		Finder: Finder[recipe.HouseSystem]{Kind: HouseKind(), Name: name, Current: recipe.WholeSign},
		kind:   KindHouses,
		choose: func(_ door.Facts, _ sitting.Target, x recipe.HouseSystem, _ *door.Act) { *chosen = append(*chosen, x) },
	}
	p.Open(p.ListHeight(h))
	return p.Lend(door.Lent{Style: asciiCfg, Chrome: testChrome}).(finderPopup[recipe.HouseSystem]), f
}

// press presses ks; it reports whether the finder closed.
func press(p *finderPopup[recipe.HouseSystem], f door.Facts, ks ...tea.KeyMsg) (closed bool) {
	for _, k := range ks {
		t := door.ActOf(func(*door.Act) {})
		*p = p.Update(f, 1, k, t).(finderPopup[recipe.HouseSystem])
		for _, o := range t.Ops() {
			if _, ok := o.(door.CloseOp); ok {
				closed = true
			}
		}
	}
	return closed
}

func names(p finderPopup[recipe.HouseSystem]) []string {
	var out []string
	for _, h := range p.Matches {
		out = append(out, question.HouseName(h))
	}
	return out
}

var (
	kEnter = tea.KeyMsg{Type: tea.KeyEnter}
	kEsc   = tea.KeyMsg{Type: tea.KeyEsc}
	kDown  = tea.KeyMsg{Type: tea.KeyDown}
	kBack  = tea.KeyMsg{Type: tea.KeyBackspace}
)

func typing(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

func TestHouseFinderPinnedOnlyWhenEmpty(t *testing.T) {
	var chosen []recipe.HouseSystem
	p, f := houseFinder(t, "Now", 132, 40, &chosen)
	pinned := []string{"Placidus", "Koch", "Whole Sign", "Equal", "Porphyry", "Regiomontanus", "Campanus"}
	got := names(p)
	if len(got) != 22 || !slices.Equal(got[:7], pinned) {
		t.Fatalf("an empty search lists %v", got)
	}
	rest := got[7:]
	for i := 1; i < len(rest); i++ {
		if strings.ToLower(rest[i-1]) > strings.ToLower(rest[i]) {
			t.Errorf("below the pinned block %q comes before %q", rest[i-1], rest[i])
		}
	}
	if !strings.Contains(ansi.Strip(p.Box(f, 132, 40)), "-----") {
		t.Error("no rule between the pinned block and the rest")
	}
	press(&p, f, typing("pl"))
	if got, want := names(p), []string{"Placidus", "Pullen (S.Ratio)", "Pullen (S.Delta)"}; !slices.Equal(got, want) {
		t.Errorf("pl = %v, want %v", got, want)
	}
}

// No match: Enter changes nothing and the finder stays; Esc closes. Filtered
// to none and back to one, Enter applies the row shown.
func TestFinderEmptyAndShrinkingResults(t *testing.T) {
	var chosen []recipe.HouseSystem
	p, f := houseFinder(t, "Now", 132, 40, &chosen)
	if press(&p, f, typing("zzz"), kEnter) || len(chosen) != 0 {
		t.Fatalf("Enter on no match closed the finder or chose %v", chosen)
	}
	if !press(&p, f, kEsc) || len(chosen) != 0 {
		t.Fatal("Esc did not close the finder, or chose")
	}
	p, f = houseFinder(t, "Now", 132, 40, &chosen)
	press(&p, f, kDown, kDown, kDown, kDown, kDown, typing("placz"))
	if len(p.Matches) != 0 {
		t.Fatalf("placz matched %v", names(p))
	}
	if !press(&p, f, kBack, kEnter) || !slices.Equal(chosen, []recipe.HouseSystem{recipe.Placidus}) {
		t.Errorf("chose %v, want the Placidus shown", chosen)
	}
}

// Enter applies the row under the cursor in the window drawn, after a filter
// and after the window scrolled, at both sizes.
func TestFinderAppliesTheVisibleRow(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {132, 40}} {
		var chosen []recipe.HouseSystem
		p, f := houseFinder(t, "Now", size[0], size[1], &chosen)
		for range 17 {
			press(&p, f, kDown)
		}
		rows, _, _ := p.Window(p.ListHeight(size[1]))
		shown := p.Matches[p.Cursor]
		if p.Cursor != 19 || !slices.Contains(rows, shown) {
			t.Fatalf("%v: cursor %d on %s, drawn %v", size, p.Cursor, question.HouseName(shown), rows)
		}
		press(&p, f, kEnter)
		if !slices.Equal(chosen, []recipe.HouseSystem{shown}) {
			t.Errorf("%v: chose %v, the screen marks %v", size, chosen, shown)
		}
	}
	var chosen []recipe.HouseSystem
	p, f := houseFinder(t, "Now", 132, 40, &chosen)
	press(&p, f, typing("e"), kDown, kDown, kDown, typing("q"))
	shown := p.Matches[p.Cursor]
	press(&p, f, kEnter)
	if !slices.Equal(chosen, []recipe.HouseSystem{shown}) {
		t.Errorf("after a filter chose %v, the screen marks %v", chosen, shown)
	}
}

// The title never loses which chart Enter changes.
func TestHouseFinderLongTitleAt80x24(t *testing.T) {
	var chosen []recipe.HouseSystem
	p, f := houseFinder(t, "A Considerably Longer Constructed Subject Name Than Any Box Holds", 80, 24, &chosen)
	var edge string
	for _, l := range strings.Split(ansi.Strip(p.Box(f, 80, 24)), "\n") {
		if strings.Contains(l, "Houses ·") {
			edge = l
		}
	}
	if w := ansi.StringWidth(edge); w == 0 || w > 80 {
		t.Fatalf("title edge %d cells: %q", w, edge)
	}
	if !strings.Contains(edge, "Houses · A Considerably") || !strings.Contains(edge, "...") {
		t.Errorf("the chart is hidden or the cut is unmarked: %q", edge)
	}
}

// A chart file's own offset no named ayanamsa has is the zodiac finder's first
// row, worded as its tag.
func TestZodiacFinderOffersTheFilesOwnOffset(t *testing.T) {
	file := recipe.SiderealAt(2.5)
	k := ZodiacKindWithFile(file)
	all := k.List("")
	if len(all) != recipe.ZodiacCount+1 || all[0] != file {
		t.Fatalf("list %v", all)
	}
	if row := k.Row(file, true, false, plainCfg); row.Left != "Sidereal +2.5, from its file" || row.Right[0] != "+2.5" || row.Right[1] != "● " {
		t.Errorf("the file's row is %+v", row)
	}
	if got := k.List("lahiri"); slices.Contains(got, file) {
		t.Errorf("a search that does not match keeps the file's row: %v", got)
	}
}

// The Nodes and Lilith chooser lists the four pairs whatever is typed, and
// notes only the home pair.
func TestNodesKindNotesTheHomePair(t *testing.T) {
	k := NodesKind(recipe.NodesTrue, "from its file")
	if got := k.List(""); len(got) != 4 {
		t.Fatalf("pairs %v", got)
	}
	for _, f := range k.List("") {
		want := ""
		if f == recipe.NodesTrue {
			want = "from its file"
		}
		if got := k.Row(f, false, false, plainCfg).Right[0]; got != want {
			t.Errorf("%s notes %q, want %q", NodeFormName(f), got, want)
		}
	}
	if got := k.List("natural"); len(got) != 2 {
		t.Errorf("natural lists %v", got)
	}
}
