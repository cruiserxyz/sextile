package screen

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// routingReads are the reads that decide who takes an input: the statechart's
// regions that route, and the accessors that read them.
var routingReads = []string{
	"m.st.Leader", "m.st.Popups", "m.st.Mode", "m.st.Focus().Details", "m.st.Start",
	"m.topPopup", "m.stack", "m.typingLine", "m.isQuitting", "m.isEnded", "m.detailsShown", "m.detailsSearchOpen",
}

// routers are the routing path: the functions that decide who takes an
// input. They read the routing regions only through inputFacts. What a key
// does once its owner has it (mainDispatch, featureKey, timelineKey,
// leaderKey, popupKey, openKeybindings, detailsSearchKey) is outside it.
var routers = []string{"takeKey", "takeMouse", "barOf", "onKey", "onMouse", "keyBar", "detailsKey"}

// reachedWithNoPopup are content handlers reached only through a taker that
// has no popup on top: they may read Details for what a key does, but never
// ask again whether a popup is on top.
var reachedWithNoPopup = []string{"mainDispatch", "featureKey", "timelineKey"}

// packageFuncs parses the non-test files of this package and returns its
// plain functions and its methods on Model, by name.
func packageFuncs(t *testing.T) map[string]*ast.FuncDecl {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	funcs := map[string]*ast.FuncDecl{}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			if fn.Recv != nil && (len(fn.Recv.List) != 1 || types.ExprString(fn.Recv.List[0].Type) != "Model") {
				continue
			}
			if _, dup := funcs[fn.Name.Name]; dup {
				t.Fatalf("%s is declared twice in the package", fn.Name.Name)
			}
			funcs[fn.Name.Name] = fn
		}
	}
	return funcs
}

// selectorsIn returns the rendered text of every selector expression in body.
func selectorsIn(body *ast.BlockStmt) []string {
	var out []string
	ast.Inspect(body, func(n ast.Node) bool {
		if s, ok := n.(*ast.SelectorExpr); ok {
			out = append(out, types.ExprString(s))
		}
		return true
	})
	return out
}

// matches reports whether a rendered selector is the entry or reads inside it.
func matches(rendered, entry string) bool {
	return rendered == entry || strings.HasPrefix(rendered, entry+".") || strings.HasPrefix(rendered, entry+"().")
}

// TestTheRoutersReadOnlyTheInputFacts holds that the routers take their routing
// facts from inputFacts and read no routing region themselves.
func TestTheRoutersReadOnlyTheInputFacts(t *testing.T) {
	funcs := packageFuncs(t)
	for _, name := range append(slices.Clone(routers), reachedWithNoPopup...) {
		router := slices.Contains(routers, name)
		fn, ok := funcs[name]
		if !ok {
			t.Errorf("%s: no such function", name)
			continue
		}
		reported := map[string]bool{}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.SelectorExpr:
				if !router {
					break
				}
				rendered := types.ExprString(x)
				for _, entry := range routingReads {
					if matches(rendered, entry) && !reported[entry] {
						reported[entry] = true
						t.Errorf("%s reads %s for routing; read it in inputFacts", name, rendered)
					}
				}
			case *ast.CallExpr:
				if types.ExprString(x.Fun) == "state.Route" && len(x.Args) >= 2 &&
					types.ExprString(x.Args[1]) == "state.ClassGlobal" {
					t.Errorf("%s asks state.Route whether a popup is on top; read it in inputFacts", name)
				}
			}
			return true
		})
	}
}

// TestTheInputFactsReadEveryRoutingRegion holds that inputFacts reads each
// routing region the routers depend on.
func TestTheInputFactsReadEveryRoutingRegion(t *testing.T) {
	fn, ok := packageFuncs(t)["inputFacts"]
	if !ok {
		t.Fatal("inputFacts: no such function")
	}
	read := selectorsIn(fn.Body)
	for _, entry := range []string{
		"m.st.Leader", "m.st.Focus().Details", "m.topPopup",
		"m.typingLine", "m.isQuitting", "m.detailsShown",
	} {
		found := false
		for _, rendered := range read {
			if matches(rendered, entry) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("inputFacts no longer reads %s", entry)
		}
	}
}
