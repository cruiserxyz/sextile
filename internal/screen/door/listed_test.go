package door

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Decision 0116: the door is listed and grows by record. Every verb, fact,
// sitting action and entry field the door has is a line of testdata/door.txt
// with the record that admitted it, and every line names one the door has.
func TestTheDoorIsListed(t *testing.T) {
	have := doorNames(t, ".", filepath.Join("..", "..", "sitting"))
	listed := map[string]bool{}
	text, err := os.ReadFile(filepath.Join("testdata", "door.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for i, l := range strings.Split(string(text), "\n") {
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		name, rec, ok := strings.Cut(l, " record ")
		if !ok || strings.TrimSpace(rec) == "" || len(strings.Fields(name)) != 2 {
			t.Errorf("door.txt line %d %q: want <kind> NAME record TEXT", i+1, l)
			continue
		}
		if listed[name] {
			t.Errorf("door.txt line %d: %s is listed twice", i+1, name)
		}
		listed[name] = true
	}
	for _, n := range have {
		if !listed[n] {
			t.Errorf("the door's %s has no record: add its line to testdata/door.txt, with the decision or commit that admits it (0116)", n)
		}
	}
	for n := range listed {
		if !slices.Contains(have, n) {
			t.Errorf("door.txt lists %s, which the door no longer has", n)
		}
	}
}

// entryTypes are the door's types a feature fills in or implements.
var entryTypes = []string{"Feature", "Tab", "Command", "PopupDecl", "Ask", "SurfaceAsk", "Lent", "Display", "Popup", "Lender", "Barred"}

// doorNames are the names the door has, read from the source: Act's verbs
// (its exported methods but Facts and Ops), Facts' methods, the package's
// exported functions, the fields and methods of its entry types, and every
// type in the sitting package that is a sitting action.
func doorNames(t *testing.T, door, sitting string) []string {
	t.Helper()
	var out []string
	for _, f := range parsed(t, door) {
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if !d.Name.IsExported() {
					continue
				}
				if d.Recv == nil {
					out = append(out, "func "+d.Name.Name)
					continue
				}
				switch recv := receiver(d.Recv.List[0].Type); {
				case recv == "Act" && d.Name.Name != "Facts" && d.Name.Name != "Ops":
					out = append(out, "verb "+d.Name.Name)
				case recv == "Facts":
					out = append(out, "fact "+d.Name.Name)
				}
			case *ast.GenDecl:
				for _, s := range d.Specs {
					ts, ok := s.(*ast.TypeSpec)
					if !ok || !slices.Contains(entryTypes, ts.Name.Name) {
						continue
					}
					var fields []*ast.Field
					switch tt := ts.Type.(type) {
					case *ast.StructType:
						fields = tt.Fields.List
					case *ast.InterfaceType:
						fields = tt.Methods.List
					}
					for _, fl := range fields {
						for _, n := range fl.Names {
							if n.IsExported() {
								out = append(out, "entry "+ts.Name.Name+"."+n.Name)
							}
						}
					}
				}
			}
		}
	}
	for _, f := range parsed(t, sitting) {
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv != nil && fd.Name.Name == "action" {
				out = append(out, "action "+receiver(fd.Recv.List[0].Type))
			}
		}
	}
	if len(out) == 0 {
		t.Fatal("the door has no names: the source was not read")
	}
	slices.Sort(out)
	return out
}

// parsed is every file of the package in dir but its tests.
func parsed(t *testing.T, dir string) []*ast.File {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	var out []*ast.File
	fs := token.NewFileSet()
	for _, n := range names {
		if strings.HasSuffix(n, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fs, n, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, f)
	}
	return out
}

// receiver is a method's receiver type's name.
func receiver(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.StarExpr:
		return receiver(x.X)
	case *ast.IndexExpr:
		return receiver(x.X)
	case *ast.Ident:
		return x.Name
	}
	return ""
}
