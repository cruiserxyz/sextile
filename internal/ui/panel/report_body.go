package panel

import (
	"fmt"
	"strings"

	"github.com/cruiserxyz/sextile/internal/astrologstyle"
	"github.com/cruiserxyz/sextile/internal/templates"

	"github.com/charmbracelet/lipgloss"

	"github.com/cruiserxyz/sextile/internal/ui/drawn"
	"github.com/cruiserxyz/sextile/internal/ui/menu"
	"github.com/cruiserxyz/sextile/internal/ui/pane"
	"github.com/cruiserxyz/sextile/internal/ui/term"
	"github.com/cruiserxyz/sextile/internal/ui/window"
)

// ViewLines is what the report tab draws: the lines the panel scrolls,
// and, when the query line is there, how many records it keeps of how many.
type ViewLines struct {
	Lines        []string
	Line         bool // the query line takes the panel's last row
	Shown, Total int
}

// ReportSearch is the report's query line: it takes the panel's last row when
// Show is set, with Shown of Total records kept.
type ReportSearch struct {
	Show         bool
	Open         bool
	Query        string
	Shown, Total int
}

// ReportBag is everything RenderDetailsReport draws from, resolved by ui: the
// lines the panel scrolls, the query line, the stored scroll offset, and what
// the lines are when they are not the current report: Old rows, or the line
// that says the report Failed; "" is the report itself.
type ReportBag struct {
	Lines        []string
	Search       ReportSearch
	ScrollOffset int
	Is           drawn.Kind
	InnerW       int
	InnerH       int
	Style        term.Style
}

// ReportLines splits a report into the lines the panel scrolls. A
// report's final newline TERMINATES its last line rather than starting an
// empty one — Astrolog ends every report with one — so it is never a row the
// operator can scroll onto. An empty report has no lines at all.
func ReportLines(body string) []string {
	body = strings.TrimSuffix(body, "\n")
	if body == "" {
		return nil
	}
	return strings.Split(body, "\n")
}

// ReportLineCount is the report's line count as the panel renders it.
func ReportLineCount(body string) int {
	return len(ReportLines(body))
}

// TemplateBodyLines lays a body template's lines out in the panel's three
// columns and dims the aside, the body's only second intensity.
func TemplateBodyLines(lines []templates.Line, width int, cfg term.Style) []string {
	laid := templates.Layout(lines, width)
	out := make([]string, 0, len(laid))
	for _, l := range laid {
		if l.Aside != "" && cfg.UseColor() {
			out = append(out, l.Main+term.TemplateAsideStyle.Render(l.Aside))
			continue
		}
		out = append(out, l.Main+l.Aside)
	}
	return out
}

// RenderDetailsReport draws the report tab's body from the panel's scroll
// offset down — the generic panel renderer autoscrolls to the final lines for
// Log, and clipping here keeps Details anchored where the operator scrolled to
// instead; the offset is re-clamped on every render, so a resize that shortens
// the report's tail corrects itself with no keypress (C18).
func RenderDetailsReport(bag ReportBag) (drawn.Body, pane.Viewport) {
	innerW, innerH, cfg := bag.InnerW, bag.InnerH, bag.Style
	if innerH <= 0 {
		return drawn.Body{}, pane.Viewport{}
	}
	lines := bag.Lines
	listH := innerH
	searchRow := ""
	if bag.Search.Show {
		listH = innerH - 1
		searchRow = drawSearchLine(bag.Search.Open, bag.Search.Query, bag.Search.Shown, bag.Search.Total, innerW, cfg)
	}
	scroll := pane.Viewport{
		Total:   len(lines),
		Visible: listH,
		Offset:  window.ClampOffset(bag.ScrollOffset, len(lines), listH),
	}
	end := scroll.Offset + listH
	if end > len(lines) {
		end = len(lines)
	}
	shownLines := lines[scroll.Offset:end]
	body := drawn.Body{Text: strings.Join(shownLines, "\n")}
	switch bag.Is {
	case "":
	case drawn.Old:
		// What is on screen is the previous content: faint until the new
		// one commits (the specification rule 6, widened to every
		// Details tab by the specification rule 5).
		body = drawn.IsOld(body.Text, cfg)
	default:
		body = drawn.Says(bag.Is, body.Text, cfg)
	}
	if searchRow != "" {
		// The query line is the panel's last row, as on the timeline.
		var pad []string
		if len(shownLines) > 0 {
			pad = strings.Split(body.Text, "\n")
		}
		for len(pad) < listH {
			pad = append(pad, "")
		}
		body.Text = strings.Join(append(pad, searchRow), "\n")
	}
	return body, scroll
}

// NoRowMatches is the one plain line a filter that keeps nothing leaves.
const NoRowMatches = "no row matches"

// drawSearchLine is searchLine as the panel draws it: a closed line that keeps
// a query is faint with colours on, the open line is plain.
func drawSearchLine(open bool, query string, shown, total, innerW int, cfg term.Style) string {
	line := term.CutRight(searchLine(open, query, shown, total, innerW), innerW, cfg)
	if !open && query != "" && cfg.UseColor() {
		return term.SGRFaint + menu.ReapplyAfterSGR(line, term.SGRFaint) + term.SGRReset
	}
	return line
}

// searchLine draws the last row: `/<query>█` with `N of M` right-aligned while
// open, `/<query>  N of M` once closed. The slashes are the mode's: `/` exact,
// `//` fuzzy, `///` exact respecting case.
func searchLine(open bool, query string, shown, total, innerW int) string {
	count := fmt.Sprintf("%d of %d", shown, total)
	if !open {
		return menu.Filter{Query: query}.Shown() + "  " + count
	}
	left := menu.Filter{Query: query}.Shown() + "█"
	gap := innerW - lipgloss.Width(left) - lipgloss.Width(count)
	if gap < 1 {
		return left
	}
	return left + strings.Repeat(" ", gap) + count
}

// ReportColours is a report as Details draws it: Astrolog's colours at the
// weight Positions and Aspects draw them (NormalWeightSGR), so an object
// shows in the same colour in a panel and in Details, and every line with a
// colour ends it, so a line cut at the panel's edge ends it too; with colours
// off, the text alone.
func ReportColours(r astrologstyle.Report, cfg term.Style) astrologstyle.Report {
	if !cfg.UseColor() {
		return astrologstyle.PlainReport(r.Text)
	}
	if r.Colour == r.Text {
		return r // no colours of Astrolog's to draw
	}
	lines := strings.Split(r.Colour, "\n")
	for i, ln := range lines {
		if !strings.Contains(ln, term.SGRIntro) {
			continue
		}
		lines[i] = astrologstyle.MapSGR(ln, NormalWeightSGR) + term.SGRReset
	}
	r.Colour = strings.Join(lines, "\n")
	return r
}
