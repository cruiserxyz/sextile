package sitting

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// markReads are the store's reads of a chart's marks.
var markReads = []string{"SelectedObjects", "HasMarks", "ObjectSelected"}

// markReaders are the only functions outside the store that read a chart's
// marks, each with why. What a surface draws of a chart's planets is read
// through ShownObjects, never from the marks themselves.
var markReaders = map[string]string{
	"sitting/frames.go ShownObjects":           "the one reading",
	"sitting/sitting.go markNames":             "the session file keeps the marks",
	"screen/chrome.go selectKey":               "Space sets the mark it does not hold yet",
	"screen/bodies_bag.go cursorMarks":         "Bodies draws the mark itself",
	"screen/features/remove/remove.go factsOf": "the remove popup says the marks go with the chart",
}

// Outside the owner, the writer and the one reading, nothing in the program
// reads a chart's marks: a surface that drew from them directly would be a
// second reading, free to disagree with the first.
func TestOnlyTheOneReadingDecidesWhatAChartShows(t *testing.T) {
	root := ".."
	var found []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if d.IsDir() {
			if rel == "store" || d.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok && slices.Contains(markReads, sel.Sel.Name) {
					site := filepath.ToSlash(rel) + " " + fn.Name.Name
					if !slices.Contains(found, site) {
						found = append(found, site)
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
	for _, site := range found {
		if _, ok := markReaders[site]; !ok {
			t.Errorf("%s reads a chart's marks; read them through Sitting.ShownObjects", site)
		}
	}
	for site := range markReaders {
		if !slices.Contains(found, site) {
			t.Errorf("markReaders names %s, which reads no marks now: take it off", site)
		}
	}
}
