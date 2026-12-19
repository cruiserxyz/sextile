package screen

import (
	"bufio"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

const varsPath = "testdata/vars.txt"

// varKinds are the kinds a package variable is listed as.
var varKinds = map[string]string{
	"table":  "nothing writes it",
	"seam":   "a test swaps it",
	"shared": "written at run time",
}

// varRoots are the folders under internal/ whose package variables are listed.
var varRoots = []string{"screen", "sitting", "ui"}

// TestEveryPackageVariableIsListed holds the root-it-deep guard B: every
// package-level var in the non-test files of internal/screen and below,
// internal/sitting and internal/ui is listed in testdata/vars.txt with its
// kind, and a line naming no variable fails. A seam or a shared variable says
// why. A table is refused, in its package's non-test files, an assignment,
// ++ or -- to its name or through it (an index, a field).
//
// What it cannot see: a table changed through a copy of a slice or map,
// through a pointer taken from it, or by a method (a lock, an atomic counter,
// a pointer-receiver method: ask.inFlight and sitting.lastID change that way);
// a write from another package.
func TestEveryPackageVariableIsListed(t *testing.T) {
	listed := readVars(t)
	files := parsedFiles(t, varRoots...)
	found := map[string]bool{}
	for pkg, fs := range files {
		for _, f := range fs {
			for _, n := range packageVars(f) {
				found[pkg+"."+n.Name] = true
			}
		}
	}
	var names []string
	for n := range found {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if _, ok := listed[n]; !ok {
			t.Errorf("%s is a package variable not listed in %s", n, varsPath)
		}
	}
	for n := range listed {
		if !found[n] {
			t.Errorf("%s lists %s, which is no package variable", varsPath, n)
		}
	}
	for pkg, fs := range files {
		for _, f := range fs {
			for _, w := range packageWrites(f) {
				if listed[pkg+"."+w] == "table" {
					t.Errorf("%s.%s is listed as a table, and its package writes it", pkg, w)
				}
			}
		}
	}
}

// parsedFiles are the non-test Go files under the named folders of internal/,
// by package path under internal/.
func parsedFiles(t *testing.T, roots ...string) map[string][]*ast.File {
	t.Helper()
	files := map[string][]*ast.File{}
	root := filepath.Join("..")
	for _, r := range roots {
		err := filepath.WalkDir(filepath.Join(root, r), func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if n := d.Name(); n == "testdata" || strings.HasPrefix(n, ".") {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return nil
			}
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			f, err := parser.ParseFile(token.NewFileSet(), p, nil, 0)
			if err != nil {
				return err
			}
			pkg := path.Dir(filepath.ToSlash(rel))
			files[pkg] = append(files[pkg], f)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return files
}

// readVars reads testdata/vars.txt: "<package under internal/>.<name>  <kind>
// <note>", a seam's or a shared variable's note saying why.
func readVars(t *testing.T) map[string]string {
	t.Helper()
	f, err := os.Open(varsPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := map[string]string{}
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		w := strings.Fields(line)
		if len(w) < 2 {
			t.Errorf("%s:%d: %q has no kind", varsPath, n, line)
			continue
		}
		if _, ok := varKinds[w[1]]; !ok {
			t.Errorf("%s:%d: %s has kind %q, not one of table, seam, shared", varsPath, n, w[0], w[1])
		}
		if w[1] != "table" && len(w) < 3 {
			t.Errorf("%s:%d: %s is %s and does not say why", varsPath, n, w[0], w[1])
		}
		if _, dup := out[w[0]]; dup {
			t.Errorf("%s:%d: %s is listed twice", varsPath, n, w[0])
		}
		out[w[0]] = w[1]
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// packageVars are a file's package-level variables.
func packageVars(f *ast.File) []*ast.Ident {
	var out []*ast.Ident
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.VAR {
			continue
		}
		for _, sp := range g.Specs {
			for _, n := range sp.(*ast.ValueSpec).Names {
				if n.Name != "_" {
					out = append(out, n)
				}
			}
		}
	}
	return out
}

// packageWrites are the names a file assigns, increments or decrements, by
// itself or through an index or a field, where the name is not declared in a
// function of the file (a local of the same name is not the package's).
func packageWrites(f *ast.File) []string {
	var out []string
	target := func(x ast.Expr) {
		for {
			switch e := x.(type) {
			case *ast.IndexExpr:
				x = e.X
				continue
			case *ast.SelectorExpr:
				x = e.X
				continue
			case *ast.ParenExpr:
				x = e.X
				continue
			case *ast.StarExpr:
				x = e.X
				continue
			case *ast.Ident:
				if e.Obj == nil || e.Obj.Kind == ast.Var && isPackageLevel(f, e.Obj) {
					out = append(out, e.Name)
				}
			}
			return
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch s := n.(type) {
		case *ast.AssignStmt:
			if s.Tok != token.DEFINE {
				for _, l := range s.Lhs {
					target(l)
				}
			}
		case *ast.IncDecStmt:
			target(s.X)
		}
		return true
	})
	return out
}

// isPackageLevel says whether obj is declared by one of f's top-level var
// declarations.
func isPackageLevel(f *ast.File, obj *ast.Object) bool {
	for _, n := range packageVars(f) {
		if n.Obj == obj {
			return true
		}
	}
	return false
}
