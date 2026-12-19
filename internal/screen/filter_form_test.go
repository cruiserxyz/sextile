package screen

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
)

// The one filter form (decisions 0085, 0098), held over the popup register:
// every popup declared to filter by typing is drawn as Keybindings is, at
// every size the judge records.

// filterSizes are the terminal sizes the judge's scripts record and resize to.
var filterSizes = [][2]int{{132, 40}, {100, 30}, {80, 24}, {66, 15}}

// promptOf is the filter line's prompt of a popup kind.
func promptOf(k state.PopupKind) string {
	if k == kindKeybindings {
		return keys.FilterPrompt
	}
	return dialog.FindPrompt
}

// popupBox is the drawn box on top: its rows, cut to its columns, found by
// the top edge that carries the filter note. ok is false when no top edge
// carries it.
func popupBox(view string) (rows []string, ok bool) {
	lines := strings.Split(ansi.Strip(view), "\n")
	for i, l := range lines {
		r := []rune(l)
		at := strings.Index(l, dialog.TypeToFilter)
		if at < 0 {
			continue
		}
		note := len([]rune(l[:at]))
		// the popup's corners: the last left corner before the note, the
		// first right corner after it (panels drawn beside it have their own)
		left, right := -1, -1
		for c := note - 1; c >= 0; c-- {
			if r[c] == '╭' || r[c] == '+' {
				left = c
				break
			}
		}
		for c := note; c < len(r); c++ {
			if r[c] == '╮' || r[c] == '+' {
				right = c
				break
			}
		}
		if left < 0 || right < 0 {
			continue
		}
		for _, below := range lines[i:] {
			br := []rune(below)
			if right >= len(br) {
				return rows, false
			}
			rows = append(rows, string(br[left:right+1]))
			if (br[left] == '╰' || br[left] == '+') && len(rows) > 1 {
				return rows, true
			}
		}
	}
	return nil, false
}

// filtering is the declared popups whose letters filter their list.
func filtering(t *testing.T) []door.PopupDecl {
	t.Helper()
	var out []door.PopupDecl
	for _, d := range production() {
		if d.Input == door.FilterInput {
			out = append(out, d)
		}
	}
	if len(out) == 0 {
		t.Fatal("no declared popup filters: the guard would prove nothing")
	}
	return out
}

func sized(m Model, size [2]int) Model {
	m.width, m.height = size[0], size[1]
	return m
}

func TestEveryFilteringPopupTakesTheOneForm(t *testing.T) {
	// the first word of each popup's title
	titles := map[string]string{"keybindings": "Keybindings", "open-chart": "Open", "houses": "Houses", "zodiac": "Zodiac",
		"nodes": "Nodes", "aspects": "Aspects", "bodies": "Bodies", "default-houses": "Default", "default-zodiac": "Default",
		"default-nodes": "Default", "default-aspects": "Default", "default-bodies": "Default", "city": "City",
		"commands-key": "Commands key", "focus-colour": "Focus colour", "cursor-row-colour": "Cursor row colour"}
	for _, d := range filtering(t) {
		for _, size := range filterSizes {
			t.Run(string(d.Kind)+"/"+itoaSize(size), func(t *testing.T) {
				m := sized(openerOf(t, d.Kind).model(), size)
				empty, ok := popupBox(m.View())
				if !ok {
					t.Fatalf("with nothing typed no top edge ends in %q:\n%s", dialog.TypeToFilter, ansi.Strip(m.View()))
				}
				if word, top := titles[string(d.Kind)], strings.TrimLeft(empty[0], "╭─+-"); word == "" || !strings.HasPrefix(top, word) {
					t.Errorf("the title %q does not start with %q", top, word)
				}
				for _, r := range empty {
					if strings.Contains(r, strings.TrimSpace(promptOf(d.Kind))) || strings.Contains(r, "Search") {
						t.Fatalf("with nothing typed the box has a filter or search line %q", r)
					}
				}
				typed := send(m, runes("e"))
				rows, ok := popupBox(typed.View())
				if !ok {
					t.Fatalf("after a letter the box lost its note or its frame:\n%s", ansi.Strip(typed.View()))
				}
				if len(rows) != len(empty) || len([]rune(rows[0])) != len([]rune(empty[0])) {
					t.Errorf("the box changed size while typing: %dx%d, was %dx%d", len([]rune(rows[0])), len(rows), len([]rune(empty[0])), len(empty))
				}
				line, rule := []rune(rows[len(rows)-2]), []rune(rows[len(rows)-3])
				if !strings.Contains(string(line), " "+promptOf(d.Kind)+"e█") {
					t.Errorf("the last line is not the filter line %q: %q", promptOf(d.Kind)+"e█", string(line))
				}
				if !strings.ContainsRune("├+", rule[0]) || !strings.ContainsRune("┤+", rule[len(rule)-1]) || !strings.Contains(string(rule), "──") && !strings.Contains(string(rule), "--") {
					t.Errorf("the row over the filter line is not a rule joined to both borders: %q", string(rule))
				}
				q := send(m, runes("q"))
				if top, open := q.topPopup(); !open || top.p.Kind() != d.Kind {
					t.Fatalf("q closed the popup that filters")
				}
				if qrows, ok := popupBox(q.View()); !ok || !strings.Contains(qrows[len(qrows)-2], promptOf(d.Kind)+"q█") {
					t.Errorf("q is not a letter of the filter: %q", qrows)
				}
			})
		}
	}
}

func itoaSize(s [2]int) string {
	return strings.Join([]string{itoaN(s[0]), itoaN(s[1])}, "x")
}

func itoaN(n int) string {
	if n == 0 {
		return "0"
	}
	d := ""
	for ; n > 0; n /= 10 {
		d = string(rune('0'+n%10)) + d
	}
	return d
}
