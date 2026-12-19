// Package drawn holds what a panel draws in place of its rows, or over rows
// that are not current: that it waits, why it is empty, that what it shows is
// old. Each is made by one constructor, which returns the text and the marks
// that declare it together, so none can be drawn undeclared; the screen's
// rules read the marks back (screen.Model.BrokenRules).
package drawn

import (
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// Kind is what a mark says.
type Kind string

const (
	// Starting: the screen is not ready yet, and nothing is known.
	Starting Kind = "starting"
	// Waiting: an answer is on its way, and there is nothing older to show.
	Waiting Kind = "waiting"
	// Reason: why there is nothing to show; nothing is on its way.
	Reason Kind = "reason"
	// Failed: what was asked could not be had.
	Failed Kind = "failed"
	// Old: the rows drawn are of another moment or question, dimmed.
	Old Kind = "old"
)

// Wait is the waiting mark.
const Wait = "…"

// Mark is one line of a body that says a Kind: its line and cell in the
// body, and its text there without colour.
type Mark struct {
	Kind      Kind
	Line, Col int
	Text      string
}

// Body is a panel's body and what it declares.
type Body struct {
	Text  string
	Marks []Mark
}

// Waits is the waiting mark: of the start (Starting), or of an answer
// (Waiting).
func Waits(k Kind, cfg term.Style) Body { return says(k, Wait, cfg) }

// Says is text, already fitted to the panel's width, in place of rows: a
// Reason, or what Failed.
func Says(k Kind, text string, cfg term.Style) Body { return says(k, text, cfg) }

func says(k Kind, text string, cfg term.Style) Body {
	b := Body{Text: Dim(text, cfg)}
	for i, l := range strings.Split(text, "\n") {
		b.Marks = append(b.Marks, mark(k, i, l))
	}
	return b
}

// IsOld is rows that are not current, dimmed. Its mark is their first line
// with anything in it; a list with no rows is old all the same, its mark the
// blank first line.
func IsOld(rows string, cfg term.Style) Body {
	lines := strings.Split(ansi.Strip(rows), "\n")
	first := max(0, slices.IndexFunc(lines, func(l string) bool { return strings.TrimSpace(l) != "" }))
	return Body{Text: Dim(rows, cfg), Marks: []Mark{mark(Old, first, lines[first])}}
}

// mark is line i of a body without the blanks around it.
func mark(k Kind, i int, line string) Mark {
	text := strings.TrimLeft(line, " ")
	return Mark{Kind: k, Line: i, Col: ansi.StringWidth(line) - ansi.StringWidth(text), Text: strings.TrimRight(text, " ")}
}
