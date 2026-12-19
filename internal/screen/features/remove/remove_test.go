package remove

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// The question's words, ported from the old screen's remove_chart_test.go
// (TestTheRemoveQuestionNamesOnlyWhatIsTrueForThatChart,
// TestTheRoleOfTheRemovedChartIsDimAndItsNameIsNot). The screen's own tests
// drive Delete through the keys (internal/screen remove_chart_test.go).

// style is a term.Style with colour on or off.
type style bool

func (s style) UseColor() bool                { return bool(s) }
func (style) UseASCII() bool                  { return false }
func (style) FocusColour() lipgloss.Color     { return "" }
func (style) CursorRowColour() lipgloss.Color { return "" }
func cfg(color bool) Config {
	return Config{Style: style(color), Ident: func(s string) string { return s }}
}
func obj(n int, name string) aspect.Object { return aspect.Object{Number: n, Name: name} }

var sun, moon, mercury, venus, mars, jupiter, saturn = obj(1, "Sun"), obj(2, "Moon"), obj(3, "Mercury"), obj(4, "Venus"), obj(5, "Mars"), obj(6, "Jupiter"), obj(7, "Saturn")

func TestTheRemoveQuestionNamesOnlyWhatIsTrueForThatChart(t *testing.T) {
	for _, c := range []struct {
		name string
		f    facts
		want string
	}{
		{"base with two marks", facts{isBase: true, marks: []aspect.Object{sun, moon}}, "\nChart    Anna (base)\nMarked   ☉ Sun\n         ☽ Moon\n\nRemove it?"},
		{"comparison with one mark", facts{inComparison: true, marks: []aspect.Object{moon}}, "\nChart    Anna (comparison)\nMarked   ☽ Moon\n\nRemove it?"},
		{"no role, seven marks", facts{marks: []aspect.Object{sun, moon, mercury, venus, mars, jupiter, saturn}}, "\nChart    Anna\nMarked   ☉ Sun\n         ☽ Moon\n         ☿ Mercury\n         ♀ Venus\n         + 3 more\n\nRemove it?"},
		{"five marks all shown", facts{marks: []aspect.Object{sun, moon, mercury, venus, mars}}, "\nChart    Anna\nMarked   ☉ Sun\n         ☽ Moon\n         ☿ Mercury\n         ♀ Venus\n         ♂ Mars\n\nRemove it?"},
		{"a role and no marks", facts{isBase: true}, "\nChart    Anna (base)\n\nRemove it?"},
		{"a mark Astrolog does not list", facts{inComparison: true, marks: []aspect.Object{sun}, kept: 1}, "\nChart    Anna (comparison)\nMarked   ☉ Sun\n         + 1 more\n\nRemove it?"},
		{"only unlisted marks", facts{kept: 2}, "\nChart    Anna\nMarked   + 2 more\n\nRemove it?"},
	} {
		t.Run(c.name, func(t *testing.T) {
			c.f.title = "Anna"
			if got := ansi.Strip(strings.Join(cfg(false).body(c.f, nil), "\n")); got != c.want {
				t.Errorf("body = %q, want %q", got, c.want)
			}
		})
	}
}

// The role in brackets is dim and the chart's name is plain; with colours off
// the same text carries no style at all.
func TestTheRoleOfTheRemovedChartIsDimAndItsNameIsNot(t *testing.T) {
	for role, f := range map[string]facts{"(base)": {isBase: true}, "(comparison)": {inComparison: true}} {
		f.title = "Anna"
		on := cfg(true).body(f, nil)[1]
		if want := "Anna \x1b[2m" + role + "\x1b[0m"; !strings.Contains(on, want) {
			t.Errorf("with colours on the row is %q, want the plain name then %q", on, want)
		}
		if strings.Contains(on, "\x1b[2mAnna") {
			t.Errorf("the name is dim: %q", on)
		}
		off := cfg(false).body(f, nil)
		if joined := strings.Join(off, "\n"); strings.Contains(joined, "\x1b") || !strings.Contains(off[1], "Chart    Anna "+role) {
			t.Errorf("with colours off the row is %q", off[1])
		}
	}
}

// The title is cut as the screen cuts a chart's name for a line.
func TestTheChartsNameIsCutAsTheScreenCutsIt(t *testing.T) {
	c := cfg(false)
	c.Ident = func(s string) string { return s[:4] + "…" }
	if got := c.body(facts{title: "Anna Maria", isBase: true}, nil)[1]; got != "Chart    Anna… (base)" {
		t.Errorf("row = %q", got)
	}
}
