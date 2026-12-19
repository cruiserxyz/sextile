package dialog

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/ui/pane"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// The one filter form (decisions 0085, 0098): a popup whose list filters by
// typing says so at the right of its top edge and has no line to type into
// while nothing is typed; from the first letter a rule and the filter line
// take the last two rows of its list area, the box keeping its size.

// TypeToFilter is the note at the right of a filtering popup's top edge.
const TypeToFilter = "(Type to filter)"

// FindPrompt leads the filter line of every popup that filters but
// Keybindings, whose prompt says it can find by key.
const FindPrompt = "Find: "

// Filter is a popup's filter: the prompt of its filter line and what is
// typed.
type Filter struct {
	Prompt string
	Text   string
}

// footRows are the rows the rule and the filter line take while a filter is
// typed.
const footRows = 2

// FilterWindow is how many rows of a list area height rows tall show the
// list: all of them while nothing is typed, two fewer while a filter is.
// Drawing and paging both read it, so the cursor's row is never under the
// filter line.
func FilterWindow(height int, text string) int {
	if text == "" {
		return height
	}
	return max(height-footRows, 1)
}

// FilterListRows is the rows a filtering popup's list shows on a terminal
// termH rows high, beside fixed rows and zone rows, when its box takes the
// band: ListRows with the two rows a search line and its rule held given
// back while nothing is typed.
func FilterListRows(termH, fixed, zone int, text string) int {
	return FilterWindow(ListRows(termH, fixed, zone)+footRows, text)
}

// filterWidth is the floor the filter line puts under the box: its prompt and
// room to type.
func filterWidth(f *Filter) int {
	return ansi.StringWidth(f.Prompt) + SearchRoom + 2
}

// filterFoot is the rule and the filter line, width cells wide.
func filterFoot(f *Filter, cfg term.Style, width int) []string {
	room := max(width-ansi.StringWidth(f.Prompt)-2, 0)
	line := " " + f.Prompt + term.CutLeft(f.Text, room, cfg) + "█"
	return []string{term.FitLine(strings.Repeat("─", width), width, cfg), term.FitLine(line, width, cfg)}
}

// withFilterRule joins the rule over the filter line to both side borders,
// as lazygit draws it: the line is the box's last row but its bottom edge.
func withFilterRule(box string, cfg term.Style) string {
	rows := strings.Split(box, "\n")
	i := len(rows) - 2
	if i < 2 {
		return box
	}
	// lazygit's rule here is solid, where a panel's is dotted.
	joined := strings.Split(pane.WithPanelRule(box, i-2, cfg, true), "\n")
	joined[i-1] = strings.ReplaceAll(joined[i-1], pane.RuleGlyph, "─")
	return strings.Join(joined, "\n")
}

// FilterTitleBudget is the cells the title of a popup that filters may take
// before it is cut: TitleBudget less the note and the dash before it, which
// share its top edge.
func FilterTitleBudget(termW int) int {
	return max(TitleBudget(termW)-ansi.StringWidth(TypeToFilter)-2, 1)
}
