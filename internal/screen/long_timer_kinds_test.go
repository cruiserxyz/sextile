package screen

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cruiserxyz/sextile/internal/screen/state"
)

// declarers are the screen's names for its long-timer declaration: longTimer
// and idleTimer, which is longTimer.
var declarers = map[string]bool{"longTimer": true, "idleTimer": true}

// Every long timer the screen declares ends with a message TimerKindOf names:
// each call of longTimer (or idleTimer) is given a function literal whose
// every return is a literal of a type in timerKinds. A test holding the
// screen's timers (the judge) delivers each by its kind, so a declared timer
// with no kind would be held and never delivered.
func TestEveryLongTimerEndsWithANamedMessage(t *testing.T) {
	named := map[string]bool{}
	for typ := range timerKinds {
		named[typ.Name()] = true
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	fset := token.NewFileSet()
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		calls += longTimerCalls(t, fset, file, named)
	}
	if calls < 2 {
		t.Fatalf("%d calls of longTimer found, want the loading label's and the prefetch's", calls)
	}
}

// longTimerCalls checks each use of a declarer in file and returns how many
// calls it found.
func longTimerCalls(t *testing.T, fset *token.FileSet, file *ast.File, named map[string]bool) int {
	t.Helper()
	calls := 0
	called := map[*ast.Ident]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		id, ok := call.Fun.(*ast.Ident)
		if !ok || !declarers[id.Name] {
			return true
		}
		called[id] = true
		calls++
		at := fset.Position(call.Pos())
		if len(call.Args) == 0 {
			t.Errorf("%s: %s with no message function", at, id.Name)
			return true
		}
		lit, ok := call.Args[len(call.Args)-1].(*ast.FuncLit)
		if !ok {
			t.Errorf("%s: %s is given no function literal: its message cannot be read here", at, id.Name)
			return true
		}
		returns := 0
		ast.Inspect(lit.Body, func(n ast.Node) bool {
			if _, ok := n.(*ast.FuncLit); ok {
				return false
			}
			ret, ok := n.(*ast.ReturnStmt)
			if !ok {
				return true
			}
			returns++
			if len(ret.Results) != 1 {
				t.Errorf("%s: a return of %s's message function has %d results", fset.Position(ret.Pos()), id.Name, len(ret.Results))
				return true
			}
			if name := literalType(ret.Results[0]); !named[name] {
				t.Errorf("%s: %s's timer ends with %s, which timerKinds does not name", fset.Position(ret.Pos()), id.Name, describe(ret.Results[0], name))
			}
			return true
		})
		if returns == 0 {
			t.Errorf("%s: %s's message function returns nothing", at, id.Name)
		}
		return true
	})
	// any other use hands the declaration on unread: allowed are only the
	// declarations themselves, longTimer's func and idleTimer's var
	// (var idleTimer = longTimer)
	allowed := map[*ast.Ident]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		switch d := n.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil && declarers[d.Name.Name] {
				allowed[d.Name] = true
			}
		case *ast.ValueSpec:
			if len(d.Names) == 1 && d.Names[0].Name == "idleTimer" && len(d.Values) == 1 {
				allowed[d.Names[0]] = true
				if v, ok := d.Values[0].(*ast.Ident); ok && v.Name == "longTimer" {
					allowed[v] = true
				}
			}
		}
		return true
	})
	ast.Inspect(file, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && declarers[id.Name] && !called[id] && !allowed[id] {
			t.Errorf("%s: %s is used without a call, so its message is not read here", fset.Position(id.Pos()), id.Name)
		}
		return true
	})
	return calls
}

// literalType is the type name of a composite literal T{...}, "" for any
// other expression (&T{...} included: the table names value types).
func literalType(e ast.Expr) string {
	lit, ok := e.(*ast.CompositeLit)
	if !ok {
		return ""
	}
	if id, ok := lit.Type.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

func describe(e ast.Expr, name string) string {
	if name != "" {
		return name
	}
	if id, ok := e.(*ast.Ident); ok {
		return id.Name
	}
	return "an expression that is not a message literal"
}

// Each wait of the active Details tab arms its own loading timer: a new wait
// takes the next generation, and its timer's message carries it, so a tick of
// an earlier wait repaints nothing.
func TestEachWaitArmsItsOwnLoadingTimer(t *testing.T) {
	d := laneScreen(t)
	m := d.m
	if !m.detailsShown() {
		t.Fatal("at 132x40 Details is not shown")
	}
	s := m.detailsSurface()
	// the tab waits again, for the want it holds
	m.st, _ = state.Step(m.st, state.Want{Surface: s, W: m.st.Surfaces()[s].Content.Want})
	m.loading = loadingState{on: true, tab: "another tab", gen: 5}
	m, cmd := m.syncLoading()
	if m.loading.gen != 6 || !m.loading.on || m.loading.tab != m.detailsActive() {
		t.Fatalf("a new wait: loading %+v, want generation 6 on the active tab", m.loading)
	}
	if cmd == nil {
		t.Fatal("a new wait armed no timer")
	}
	if msg, ok := cmd().(loadingTickMsg); !ok || msg.gen != 6 {
		t.Errorf("the new wait's timer ends with %#v, want loadingTickMsg{gen: 6}", msg)
	}
	if _, again := m.syncLoading(); again != nil {
		t.Error("the same wait armed a second timer")
	}
}
