package state

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// windowHeldYet are the fields of type window.Window outside the cursor
// region that the program still keeps, each with the change that takes it
// off. The list may only shrink: a field it names that is gone fails too.
var windowHeldYet = map[string]string{}

// TestTheCursorRegionOwnsTheWindow holds decision 0109's owner: where a
// list's cursor is drawn is state.Cursor's Win, changed only by a Line event
// (TestTheInvariantsHoldAfterAnySequence). No struct of the program keeps a
// window.Window of its own outside the statechart (the region and the events
// that set it), the door's ops that carry one to it, and internal/ui; a first
// row kept as a plain number is not seen here (fields.txt lists every field).
func TestTheCursorRegionOwnsTheWindow(t *testing.T) {
	root := moduleRoot(t)
	found := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" || rel == "internal/ui" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		dir := filepath.ToSlash(filepath.Dir(rel))
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.TYPE {
				continue
			}
			for _, sp := range g.Specs {
				ts := sp.(*ast.TypeSpec)
				st, ok := ts.Type.(*ast.StructType)
				if !ok {
					continue
				}
				for _, fl := range st.Fields.List {
					if !holdsWindow(fl.Type) || carries(dir, ts.Name.Name) {
						continue
					}
					names := []string{"(embedded)"}
					if len(fl.Names) > 0 {
						names = nil
						for _, n := range fl.Names {
							names = append(names, n.Name)
						}
					}
					for _, n := range names {
						found[dir+"."+ts.Name.Name+"."+n] = true
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var problems []string
	for f := range found {
		if _, ok := windowHeldYet[f]; !ok {
			problems = append(problems, f+" keeps a window.Window: the cursor region's Win is where the line lives")
		}
	}
	for f, why := range windowHeldYet {
		if !found[f] {
			problems = append(problems, "windowHeldYet names "+f+" ("+why+"), which keeps no window.Window now: take it off")
		}
	}
	sort.Strings(problems)
	for _, p := range problems {
		t.Error(p)
	}
}

// carries says the struct only carries a window to the cursor region: the
// region itself and the statechart's events (package state), and the door's
// ops, which a feature hands the screen to step.
func carries(dir, name string) bool {
	return dir == "internal/screen/state" || dir == "internal/screen/door" && strings.HasSuffix(name, "Op")
}

// holdsWindow says the type expression mentions window.Window.
func holdsWindow(e ast.Expr) bool {
	held := false
	ast.Inspect(e, func(n ast.Node) bool {
		if s, ok := n.(*ast.SelectorExpr); ok && s.Sel.Name == "Window" {
			if x, ok := s.X.(*ast.Ident); ok && x.Name == "window" {
				held = true
			}
		}
		return !held
	})
	return held
}
