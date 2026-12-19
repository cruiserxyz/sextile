package state

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// eventFlow is what reaches Step outside the tests and this package: the
// events sent, the event fields set on a value that is sent, and each call of
// Step whose event the reader cannot name. A literal counts only where it
// flows to Step:
//   - Step's argument itself;
//   - a variable Step is called with, declared in the same function with the
//     event's type, a literal, a conversion, or a call of a function that
//     returns the event, and its fields set by assignment there;
//   - a parameter Step is called with: each literal passed for it at a call
//     of that function;
//   - a literal returned by a function that returns the event, where that
//     function's result is what Step is called with.
//
// Functions are found by name across the module, as the rest of this
// package's readers do; a name two functions share joins their flows.
type eventFlow struct {
	sent    map[string]bool
	set     map[string]bool
	unnamed []string
}

// flowFile is one parsed file and the name it imports the statechart as.
type flowFile struct {
	path  string
	f     *ast.File
	state string
}

func readEventFlow(t *testing.T, root string) eventFlow {
	t.Helper()
	fset := token.NewFileSet()
	var files []flowFile
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if p != root && (strings.HasPrefix(name, ".") || name == "testdata" || name == "vendor") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			if path, _ := strconv.Unquote(imp.Path.Value); path == statePath {
				name := "state"
				if imp.Name != nil {
					name = imp.Name.Name
				}
				if name != "_" {
					files = append(files, flowFile{path: p, f: f, state: name})
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return eventFlowOf(fset, files, orderOfFields(t))
}

// orderOfFields is each event's fields in order, for unkeyed literals.
func orderOfFields(t *testing.T) map[string][]string {
	t.Helper()
	order := map[string][]string{}
	for _, f := range eventFields(t) {
		p := strings.SplitN(f, ".", 2)
		order[p[0]] = append(order[p[0]], p[1])
	}
	return order
}

func eventFlowOf(fset *token.FileSet, files []flowFile, order map[string][]string) eventFlow {
	fl := eventFlow{sent: map[string]bool{}, set: map[string]bool{}}
	// stateType is the event a type expression names, "" for another type.
	stateType := func(ff flowFile, e ast.Expr) string {
		if s, ok := e.(*ast.SelectorExpr); ok {
			if x, ok := s.X.(*ast.Ident); ok && x.Name == ff.state {
				return s.Sel.Name
			}
		}
		return ""
	}
	// literal marks a literal's fields set, and says its event.
	literal := func(ff flowFile, e ast.Expr) string {
		lit, ok := e.(*ast.CompositeLit)
		if !ok {
			return ""
		}
		ev := stateType(ff, lit.Type)
		if ev == "" {
			return ""
		}
		for i, el := range lit.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				if k, ok := kv.Key.(*ast.Ident); ok {
					fl.set[ev+"."+k.Name] = true
				}
			} else if i < len(order[ev]) {
				fl.set[ev+"."+order[ev][i]] = true
			}
		}
		return ev
	}
	calleeName := func(c *ast.CallExpr) string {
		switch f := c.Fun.(type) {
		case *ast.Ident:
			return f.Name
		case *ast.SelectorExpr:
			return f.Sel.Name
		case *ast.IndexExpr:
			if s, ok := f.X.(*ast.SelectorExpr); ok {
				return s.Sel.Name
			}
		}
		return ""
	}
	type fn struct {
		ff   flowFile
		decl *ast.FuncDecl
	}
	byName := map[string][]fn{}
	returns := map[string]string{} // function name: the event it returns
	for _, ff := range files {
		for _, d := range ff.f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			byName[fd.Name.Name] = append(byName[fd.Name.Name], fn{ff, fd})
			if r := fd.Type.Results; r != nil && len(r.List) == 1 && len(r.List[0].Names) <= 1 {
				if ev := stateType(ff, r.List[0].Type); ev != "" {
					returns[fd.Name.Name] = ev
				}
			}
		}
	}
	paramOf := map[string]map[int]string{} // function name: parameter index: the event
	returned := map[string]bool{}          // functions whose returned event is sent
	var resolve func(ff flowFile, fd *ast.FuncDecl, id *ast.Ident) (string, bool)
	// the variable's event, and whether it was read: from its
	// declaration in this function (a parameter, a var, an :=)
	resolve = func(ff flowFile, fd *ast.FuncDecl, id *ast.Ident) (string, bool) {
		i := 0
		for _, f := range fd.Type.Params.List {
			for _, n := range f.Names {
				if n.Name == id.Name {
					if ev := stateType(ff, f.Type); ev != "" {
						if paramOf[fd.Name.Name] == nil {
							paramOf[fd.Name.Name] = map[int]string{}
						}
						paramOf[fd.Name.Name][i] = ev
						return ev, true
					}
				}
				i++
			}
		}
		ev, found := "", false
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			switch s := n.(type) {
			case *ast.ValueSpec:
				for j, n := range s.Names {
					if n.Name != id.Name {
						continue
					}
					if e := stateType(ff, s.Type); e != "" {
						ev, found = e, true
					}
					if j < len(s.Values) {
						if e := literal(ff, s.Values[j]); e != "" {
							ev, found = e, true
						}
					}
				}
			case *ast.AssignStmt:
				for j, l := range s.Lhs {
					if x, ok := l.(*ast.Ident); !ok || x.Name != id.Name || j >= len(s.Rhs) || len(s.Lhs) != len(s.Rhs) {
						continue
					}
					switch r := s.Rhs[j].(type) {
					case *ast.CompositeLit:
						if e := literal(ff, r); e != "" {
							ev, found = e, true
						}
					case *ast.CallExpr:
						if e := stateType(ff, r.Fun); e != "" {
							ev, found = e, true // a conversion
						} else if e := returns[calleeName(r)]; e != "" {
							ev, found = e, true
							returned[calleeName(r)] = true
						}
					}
				}
			}
			return true
		})
		if found {
			// the fields set on it by assignment
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				if s, ok := n.(*ast.AssignStmt); ok {
					for _, l := range s.Lhs {
						if sel, ok := l.(*ast.SelectorExpr); ok {
							if x, ok := sel.X.(*ast.Ident); ok && x.Name == id.Name {
								fl.set[ev+"."+sel.Sel.Name] = true
							}
						}
					}
				}
				return true
			})
		}
		return ev, found
	}
	for _, ff := range files {
		for _, d := range ff.f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			named := func(id *ast.Ident) (string, bool) { return resolve(ff, fd, id) }
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				c, ok := n.(*ast.CallExpr)
				if !ok || len(c.Args) != 2 {
					return true
				}
				s, ok := c.Fun.(*ast.SelectorExpr)
				if !ok || s.Sel.Name != "Step" {
					return true
				}
				if x, ok := s.X.(*ast.Ident); !ok || x.Name != ff.state {
					return true
				}
				ev := literal(ff, c.Args[1])
				if id, ok := c.Args[1].(*ast.Ident); ok && ev == "" {
					ev, _ = named(id)
				}
				if ev == "" {
					fl.unnamed = append(fl.unnamed, fmt.Sprintf("%s: Step is sent an event the reader cannot name", fset.Position(c.Pos())))
					return true
				}
				fl.sent[ev] = true
				return true
			})
		}
	}
	// the values passed for a parameter that reaches Step: a literal, a
	// variable, or a field of another value (a carrier: the value written
	// into that field in a literal is followed in turn); and the literals
	// returned by a function whose result reaches Step
	carriers := map[string]bool{}
	eachFunc := func(visit func(ff flowFile, fd *ast.FuncDecl, n ast.Node)) {
		for _, ff := range files {
			for _, d := range ff.f.Decls {
				if fd, ok := d.(*ast.FuncDecl); ok && fd.Body != nil {
					ast.Inspect(fd.Body, func(n ast.Node) bool { visit(ff, fd, n); return true })
				}
			}
		}
	}
	eachFunc(func(ff flowFile, fd *ast.FuncDecl, n ast.Node) {
		c, ok := n.(*ast.CallExpr)
		if !ok {
			return
		}
		for i := range paramOf[calleeName(c)] {
			if i >= len(c.Args) {
				continue
			}
			switch a := c.Args[i].(type) {
			case *ast.CompositeLit:
				literal(ff, a)
			case *ast.Ident:
				resolve(ff, fd, a)
			case *ast.SelectorExpr:
				carriers[a.Sel.Name] = true
			}
		}
	})
	eachFunc(func(ff flowFile, fd *ast.FuncDecl, n ast.Node) {
		kv, ok := n.(*ast.KeyValueExpr)
		if !ok {
			return
		}
		if k, ok := kv.Key.(*ast.Ident); !ok || !carriers[k.Name] {
			return
		}
		switch v := kv.Value.(type) {
		case *ast.CompositeLit:
			literal(ff, v)
		case *ast.Ident:
			resolve(ff, fd, v)
		}
	})
	for name := range returned {
		for _, f := range byName[name] {
			ast.Inspect(f.decl.Body, func(n ast.Node) bool {
				if r, ok := n.(*ast.ReturnStmt); ok && len(r.Results) == 1 {
					literal(f.ff, r.Results[0])
				}
				return true
			})
		}
	}
	return fl
}

// Each way an event reaches Step counts, and a literal that never reaches it
// does not (item 7 of Sprint IIa: the reader counted any literal).
func TestAnEventCountsOnlyWhereItReachesStep(t *testing.T) {
	src := `package p

import "` + statePath + `"

type msg struct{ answer state.Answer }

func built() { _ = state.Quit{} ; _ = state.Notify{Text: "x"} }

func direct(st state.State) { state.Step(st, state.FocusTo{Panel: 1}) }

func variable(st state.State) {
	a := state.SetMode{Mode: 1}
	a.Line = 2
	state.Step(st, a)
}

func take(st state.State, a state.Answer) { state.Step(st, a) }

func carried(st state.State, m msg) { take(st, m.answer) }

func source() msg {
	a := state.Answer{Surface: 1}
	a.Chart = "c"
	return msg{answer: a}
}

func unread(st state.State, xs []state.Event) { state.Step(st, xs[0]) }
`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "p.go", src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	fl := eventFlowOf(fset, []flowFile{{path: "p.go", f: f, state: "state"}}, orderOfFields(t))
	for _, ev := range []string{"FocusTo", "SetMode", "Answer"} {
		if !fl.sent[ev] {
			t.Errorf("%s reaches Step and is not counted sent", ev)
		}
	}
	for _, ev := range []string{"Quit", "Notify"} {
		if fl.sent[ev] {
			t.Errorf("%s is only built, and counts as sent", ev)
		}
	}
	for _, f := range []string{"FocusTo.Panel", "SetMode.Mode", "SetMode.Line", "Answer.Surface", "Answer.Chart"} {
		if !fl.set[f] {
			t.Errorf("%s is set on a sent value and not counted", f)
		}
	}
	if fl.set["Notify.Text"] {
		t.Error("Notify.Text is set on a value never sent, and counts")
	}
	if len(fl.unnamed) != 1 || !strings.Contains(fl.unnamed[0], "p.go:27:") {
		t.Errorf("the Step call the reader cannot name: %q, want one at p.go:27", fl.unnamed)
	}
}
