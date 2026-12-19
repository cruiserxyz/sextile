package state

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// notTheStatechart are sites that write a field named st that is not the
// statechart: the guard reads names, not types. The list may only shrink.
var notTheStatechart = map[string]string{
	"internal/screen/keybindings.go:kbPopup.Update":   "the keybindings popup's own list state, a keys.KbState",
	"internal/screen/popup_register_test.go:snapshot": "a test's copy of the popup stack, a []state.Popup",
}

// stepCalls are the calls whose result may be assigned to a field named st:
// the statechart's own constructors and its one step.
var stepCalls = map[string]bool{"Step": true, "New": true}

// TestOnlyStepWritesTheStatechart holds the first guard of decision 0121: the
// statechart's state changes only through state.Step. State's fields are
// unexported and its reads return copies, so the compiler refuses a field
// write, a keyed literal and a delete from outside this package, and a write
// into a copy cannot reach the state (TestEveryReadReturnsACopy). What is
// left, it refuses outside this package, test files included: an assignment
// to a field named st from anything but a call of state.Step, state.New or
// newStatechart.
//
// What it cannot see: a field named otherwise.
func TestOnlyStepWritesTheStatechart(t *testing.T) {
	found := stateWrites(t, moduleRoot(t))
	var problems []string
	for site, what := range found {
		if _, other := notTheStatechart[site]; !other {
			problems = append(problems, site+" writes the statechart outside state.Step: "+strings.Join(what, "; "))
		}
	}
	for site := range notTheStatechart {
		if _, ok := found[site]; !ok {
			problems = append(problems, site+" no longer writes a field named st: take it off notTheStatechart")
		}
	}
	sort.Strings(problems)
	for _, p := range problems {
		t.Error(p)
	}
}

// stateWrites are the writes the guard refuses, by "<file>:<function>" with
// the file relative to the module root; each with what was written, as
// "line N: ...".
func stateWrites(t *testing.T, root string) map[string][]string {
	t.Helper()
	own, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string][]string{}
	fset := token.NewFileSet()
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if p != root && (strings.HasPrefix(name, ".") || name == "testdata" || name == "vendor") {
				return filepath.SkipDir
			}
			if abs, _ := filepath.Abs(p); abs == own {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") {
			return nil
		}
		f, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		alias := stateAlias(f)
		for _, decl := range f.Decls {
			fn := declName(decl)
			note := func(n ast.Node, what string) {
				site := rel + ":" + fn
				found[site] = append(found[site], "line "+strconv.Itoa(fset.Position(n.Pos()).Line)+": "+what)
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.AssignStmt:
					if n.Tok == token.DEFINE {
						return true
					}
					for i, lhs := range n.Lhs {
						if !isStField(lhs) {
							continue
						}
						rhs := n.Rhs[0]
						if len(n.Rhs) == len(n.Lhs) {
							rhs = n.Rhs[i]
						}
						if !isStepCall(rhs, alias) {
							note(n, "assigns "+exprText(lhs)+" from "+exprText(rhs))
						}
					}
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// stateAlias is the name a file imports this package under, or "".
func stateAlias(f *ast.File) string {
	for _, imp := range f.Imports {
		path, _ := strconv.Unquote(imp.Path.Value)
		if path != statePath {
			continue
		}
		if imp.Name != nil {
			if imp.Name.Name == "_" {
				return ""
			}
			return imp.Name.Name
		}
		return "state"
	}
	return ""
}

// declName names a top-level declaration: Recv.Func, Func, or the kind of a
// general declaration.
func declName(d ast.Decl) string {
	fd, ok := d.(*ast.FuncDecl)
	if !ok {
		return d.(*ast.GenDecl).Tok.String()
	}
	if fd.Recv != nil && len(fd.Recv.List) == 1 {
		typ := fd.Recv.List[0].Type
		if s, ok := typ.(*ast.StarExpr); ok {
			typ = s.X
		}
		if ix, ok := typ.(*ast.IndexExpr); ok {
			typ = ix.X
		}
		if id, ok := typ.(*ast.Ident); ok {
			return id.Name + "." + fd.Name.Name
		}
	}
	return fd.Name.Name
}

// isStField: the expression is a selector of a field named st (m.st).
func isStField(e ast.Expr) bool {
	sel, ok := ast.Unparen(e).(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "st"
}

// isStepCall: the expression calls state.Step, state.New or newStatechart.
func isStepCall(e ast.Expr, alias string) bool {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return false
	}
	switch fn := call.Fun.(type) {
	case *ast.Ident:
		return fn.Name == "newStatechart"
	case *ast.SelectorExpr:
		x, ok := fn.X.(*ast.Ident)
		return ok && alias != "" && x.Name == alias && stepCalls[fn.Sel.Name]
	}
	return false
}

// exprText is a short source form of an expression, for the message.
func exprText(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		return exprText(x.X) + "." + x.Sel.Name
	case *ast.IndexExpr:
		return exprText(x.X) + "[" + exprText(x.Index) + "]"
	case *ast.StarExpr:
		return "*" + exprText(x.X)
	case *ast.ParenExpr:
		return "(" + exprText(x.X) + ")"
	case *ast.CallExpr:
		return exprText(x.Fun) + "(…)"
	case *ast.BasicLit:
		return x.Value
	case *ast.CompositeLit:
		return "{…}"
	}
	return "…"
}
