package screen

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const modulePath = "github.com/cruiserxyz/sextile"

// layerExceptions are the edges the layers' rules refuse that trunk has, each
// by its file and what it breaks, with why. The list may only shrink: a line
// that no longer matches an edge fails, and is taken off.
var layerExceptions = map[string]string{
	"internal/screen/features/settings/defaults.go imports internal/screen/features/choosers": "the settings page opens the choosers' popup itself; until a later thread moves it",
}

// The layers (decision 0111, root it deep): what each may import and use, read
// from the module's non-test files.
//   - internal/sitting imports no Bubble Tea, no lipgloss, nothing under
//     internal/ui or internal/screen.
//   - nothing under internal/ui imports anything under internal/screen.
//   - internal/ui/window imports nothing from the module: the statechart
//     holds its Window.
//   - no package under internal/screen/features, nor internal/screen/yesno,
//     imports the package internal/screen.
//   - a package under internal/screen/features is imported by the package
//     internal/screen's non-test files only.
//   - no non-test file under internal/screen/features or internal/screen/yesno
//     calls state.Step or names the type state.State.
//
// What it cannot see: a test file's imports, and a use through another name
// (a function value holding state.Step, a type alias).
func TestTheLayersImports(t *testing.T) {
	root := filepath.Join("..", "..")
	var found []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if n := d.Name(); p != root && (strings.HasPrefix(n, ".") || n == "testdata" || n == "vendor") {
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
		found = append(found, layerProblems(t, p, filepath.ToSlash(rel))...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, f := range found {
		seen[f] = true
		if layerExceptions[f] == "" {
			t.Error(f)
		}
	}
	var stale []string
	for e := range layerExceptions {
		if !seen[e] {
			stale = append(stale, e)
		}
	}
	sort.Strings(stale)
	for _, e := range stale {
		t.Errorf("layerExceptions lists %q, which the module no longer has: take its line off", e)
	}
}

// under says whether package pkg is dir or below it.
func under(pkg, dir string) bool { return pkg == dir || strings.HasPrefix(pkg, dir+"/") }

// layerProblems are one non-test file's edges the rules refuse, each as
// "<file> imports <package>" or "<file> <uses> state.<name>".
func layerProblems(t *testing.T, p, rel string) []string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), p, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	pkg := path.Dir(rel)
	feature := under(pkg, "internal/screen/features") || under(pkg, "internal/screen/yesno")
	var out []string
	stateName := ""
	for _, im := range f.Imports {
		ip, err := strconv.Unquote(im.Path.Value)
		if err != nil {
			t.Fatal(err)
		}
		local := strings.TrimPrefix(ip, modulePath+"/")
		refused := false
		switch {
		case under(pkg, "internal/sitting"):
			refused = strings.HasPrefix(ip, "github.com/charmbracelet/bubbletea") ||
				strings.HasPrefix(ip, "github.com/charmbracelet/lipgloss") ||
				under(local, "internal/ui") || under(local, "internal/screen")
		case pkg == "internal/ui/window":
			refused = strings.HasPrefix(ip, modulePath+"/")
		case under(pkg, "internal/ui"):
			refused = under(local, "internal/screen")
		case feature:
			refused = local == "internal/screen"
		}
		if under(local, "internal/screen/features") && pkg != "internal/screen" && !under(pkg, local) {
			refused = true
		}
		if refused {
			out = append(out, rel+" imports "+local)
		}
		if local == "internal/screen/state" {
			stateName = "state"
			if im.Name != nil {
				stateName = im.Name.Name
			}
		}
	}
	if !feature || stateName == "" {
		return out
	}
	uses := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if id, ok := sel.X.(*ast.Ident); ok && id.Name == stateName {
			switch sel.Sel.Name {
			case "Step":
				uses[rel+" names state.Step"] = true
			case "State":
				uses[rel+" names state.State"] = true
			}
		}
		return true
	})
	for u := range uses {
		out = append(out, u)
	}
	return out
}
