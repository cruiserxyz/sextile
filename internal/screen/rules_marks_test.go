package screen

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/drawn"
)

// I11 fails by name for a panel that declares nothing, for one that declares
// another thing than the state says, and for a mark the frame does not show;
// the screen as it draws itself keeps it.
func TestRuleI11FailsByName(t *testing.T) {
	m := noCityScreen(t)
	for len(m.st.Popups()) > 0 { // a panel under a popup is not read
		n, _ := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
		m = n.(Model)
	}
	frame, log, err := drawnSafely(m)
	if err != nil {
		t.Fatal(err)
	}
	if said := m.marksBroken(frame, log); len(said) > 0 {
		t.Fatalf("the no-city screen breaks I11: %q", said)
	}
	if len(log.marks) == 0 {
		t.Fatal("the no-city screen declares nothing")
	}
	kept := log.marks
	for _, tc := range []struct {
		name  string
		marks func() []placedMark
		want  string
	}{
		{"nothing declared", func() []placedMark { return nil }, `bodies says "" where the state says "reason"`},
		{"a wait with nothing to wait for", func() []placedMark {
			out := append([]placedMark(nil), kept...)
			for i := range out {
				out[i].kind = drawn.Waiting
			}
			return out
		}, `bodies says "waiting" where the state says "reason"`},
		{"a reason painted over", func() []placedMark {
			out := append([]placedMark(nil), kept...)
			out[0].text = "Another reason"
			return out
		}, "and the frame does not show it"},
	} {
		said := strings.Join(m.marksBroken(frame, &drawnLog{marks: tc.marks()}), "\n")
		if !strings.Contains(said, tc.want) {
			t.Errorf("%s: %q, want %q", tc.name, said, tc.want)
		}
	}
}

// I1 holds each surface to its own want: a surface waiting for a want no row
// owes is named, whatever else the engine owes.
func TestRuleI1AsksForTheSurfacesOwnAnswer(t *testing.T) {
	m := noCityScreen(t)
	m.st, _ = state.Step(m.st, state.Want{Surface: surfaceAspects, W: 99, Identity: true})
	var said string
	for _, b := range m.BrokenRules(m, nil) {
		if b.Rule == "I1" {
			said = b.Said
		}
	}
	if !strings.Contains(said, string(surfaceAspects)+" waiting") {
		t.Errorf("a wait nothing answers: %q", said)
	}
}

// A body is dimmed and the waiting mark is drawn only through internal/ui/drawn,
// which declares them: no file of the screen calls Dim or writes "…" alone.
func TestTheWaitingMarkAndDimmingAreDeclared(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatal("no files", err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		tree, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(tree, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.SelectorExpr:
				if p, ok := x.X.(*ast.Ident); ok && p.Name == "drawn" && x.Sel.Name == "Dim" {
					t.Errorf("%s: drawn.Dim declares nothing: use drawn.IsOld or drawn.Says", fset.Position(x.Pos()))
				}
			case *ast.AssignStmt:
				// ends a command's words ("Open chart…"), no mark of its own
				if x.Tok == token.ADD_ASSIGN {
					return false
				}
			case *ast.CallExpr:
				// a cut mark handed to a cut, or looked for at a text's end,
				// is no waiting mark
				if s, ok := x.Fun.(*ast.SelectorExpr); ok && (s.Sel.Name == "Truncate" || s.Sel.Name == "HasSuffix") {
					return false
				}
			case *ast.BasicLit:
				if x.Value == `"…"` {
					t.Errorf("%s: the waiting mark is drawn undeclared: use drawn.Waits", fset.Position(x.Pos()))
				}
			}
			return true
		})
	}
}

// Details over a report that waits again declares its old rows, over one that
// failed the failure; I11 fails by name when it does not.
func TestDetailsDeclaresOldAndFailed(t *testing.T) {
	d, _ := removeScreen(t, annaSelected)
	d.send(tea.WindowSizeMsg{Width: 260, Height: 50})
	d.key("3")
	if d.m.detailsSurface() != surfaceReport || d.m.answered[surfaceReport].value == nil {
		t.Fatal("fixture: Details shows no report")
	}
	const w = 1 << 40
	old, failed := d.m, d.m
	old.st, _ = state.Step(old.st, state.Want{Surface: surfaceReport, W: w})
	failed.st, _ = state.Step(old.st, state.Answer{Surface: surfaceReport, W: w})
	for _, tc := range []struct {
		name string
		m    Model
		want drawn.Kind
	}{{"the report itself", d.m, ""}, {"asked again", old, drawn.Old}, {"failed", failed, drawn.Failed}} {
		frame, log, err := drawnSafely(tc.m)
		if err != nil {
			t.Fatal(err)
		}
		var got drawn.Kind
		for _, mk := range log.marks {
			if mk.panel == PanelDetails {
				got = mk.kind
			}
		}
		if got != tc.want {
			t.Errorf("%s: Details declares %q, want %q", tc.name, got, tc.want)
		}
		if said := tc.m.marksBroken(frame, log); len(said) > 0 {
			t.Errorf("%s: %q", tc.name, said)
		}
		if said := strings.Join(tc.m.marksBroken(frame, &drawnLog{}), "\n"); tc.want != "" && !strings.Contains(said, `details says ""`) {
			t.Errorf("%s: Details declaring nothing is not named: %q", tc.name, said)
		}
	}
}

// I12 fails for a cursor on no row of its list, drawn by the one function that
// writes a counter, on a symbol frame and a plain one.
func TestRuleI12FailsForACursorOnNoRow(t *testing.T) {
	for _, cfg := range []Config{{}, {Accessible: true}} {
		for _, tc := range []struct {
			at   dialog.Position
			lies bool
		}{
			{dialog.Position{Cursor: 0, Total: 18}, false},
			{dialog.Position{Cursor: 17, Total: 18}, false},
			{dialog.Position{Cursor: 0, Total: 0}, false},
			{dialog.Position{Cursor: 18, Total: 18}, true},
			{dialog.Position{Cursor: -1, Total: 18}, true},
		} {
			box := renderTabbedBox(tabStrip{tabs: []Tab{{Title: "Bodies"}}}, 40, 5, true, cfg, "")
			box = dialog.WithPositionCounter(box, tc.at, cfg, true)
			if !strings.Contains(box, tc.at.String()) {
				t.Fatalf("no counter %q in the box:\n%s", tc.at.String(), box)
			}
			if said := miscounted(box); (said != "") != tc.lies {
				t.Errorf("accessible %v, %+v: %q", cfg.Accessible, tc.at, said)
			}
		}
	}
}
