package screen

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cruiserxyz/sextile/internal/screen/door"
)

// The cap drops the oldest Ask lines that are not held, and never a note, an
// error, a held line or a standing line.
func TestTheCapDropsTheOldestAskLinesNotHeld(t *testing.T) {
	m := Model{}
	m = m.say(door.GroupChart, "a note").sayError(door.GroupChart, "an error")
	m = m.logAsk(LogLine{Text: "astrolog -held", Answer: "text/anna"})
	for i := 0; i < MaxAskLines+3; i++ {
		m = m.logAsk(LogLine{Text: "astrolog -" + strings.Repeat("x", i), Answer: "aspects/" + strings.Repeat("x", i)})
		m = m.logDrawn([]string{"text/anna"})
	}
	m = m.logStanding([]string{"Chart: Anna"})
	lines := m.LogLines()
	asks := 0
	for _, l := range lines {
		if l.Lane == LaneAsk {
			asks++
		}
	}
	if asks != MaxAskLines {
		t.Errorf("%d Ask lines kept, want %d", asks, MaxAskLines)
	}
	if lines[0].Text != "a note" || lines[1].Text != "an error" || lines[1].Lane != LaneError || lines[2].Text != "astrolog -held" {
		t.Errorf("the first lines are %+v", lines[:3])
	}
	// 204 Ask lines, the held one among them: the four oldest unheld go
	if lines[3].Text != "astrolog -xxxx" {
		t.Errorf("the oldest Ask line kept is %q, want the fifth", lines[3].Text)
	}
	if !slices.Equal(m.log.standing, []string{"Chart: Anna"}) || slices.ContainsFunc(lines, func(l LogLine) bool { return l.Text == "Chart: Anna" }) {
		t.Errorf("the standing lines: %q, in the lines: %v", m.log.standing, lines)
	}
	if !slices.Equal(m.Reports(), []string{"a note", "an error"}) {
		t.Errorf("the panel's lines are %q", m.Reports())
	}
}

// An answer that leaves the screen frees its line: once nothing is drawn,
// the held line is the oldest and goes first.
func TestALineIsHeldOnlyWhileItsAnswerIsDrawn(t *testing.T) {
	m := Model{}.logAsk(LogLine{Text: "astrolog -held", Answer: "text/anna"})
	for i := 0; i < MaxAskLines; i++ {
		m = m.logAsk(LogLine{Text: "astrolog -" + strings.Repeat("x", i), Answer: "aspects"})
	}
	if got := m.LogLines()[0].Text; got != "astrolog -held" {
		t.Fatalf("a line whose answer is drawn went: the first is %q", got)
	}
	m = m.logDrawn(nil)
	if got := m.LogLines()[0].Text; got != "astrolog -" {
		t.Errorf("a line whose answer left the screen was kept: the first is %q", got)
	}
}

// A feature's line keeps its group and lane, and a line said once a run is
// said once.
func TestAFeaturesLineKeepsItsGroupAndLane(t *testing.T) {
	m := Model{}
	m = m.said(door.Said{Group: door.GroupWheel, Line: "the picture was not drawn", Error: true})
	m = m.sayOnce(door.GroupMoon, "once").sayOnce(door.GroupMoon, "once")
	want := []LogLine{
		{Lane: LaneError, Group: door.GroupWheel, Text: "the picture was not drawn"},
		{Lane: LaneNote, Group: door.GroupMoon, Text: "once"},
	}
	if got := m.LogLines(); !slices.Equal(got, want) {
		t.Errorf("the Log holds %+v, want %+v", got, want)
	}
}

// The buffer has one writer: no file of the screen but log.go assigns the
// Model's log.
func TestTheLogHasOneWriter(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if f == "log.go" || strings.HasSuffix(f, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if a, ok := n.(*ast.AssignStmt); ok {
				for _, l := range a.Lhs {
					if sel, ok := l.(*ast.SelectorExpr); ok && sel.Sel.Name == "log" {
						t.Errorf("%s writes the Log's buffer itself; say, sayError and logAsk are its writers", f)
					}
				}
			}
			return true
		})
	}
}
