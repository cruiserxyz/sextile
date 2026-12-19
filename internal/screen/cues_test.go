package screen

import (
	"go/ast"
	"go/token"
	"os"
	"slices"
	"strings"
	"testing"
)

const cuesPath = "testdata/cues.txt"

// TestEveryCueIsListed: every place in internal/screen and internal/ui that
// draws faint text, writes "…", or declares a mark of package drawn is listed
// in testdata/cues.txt with what it says. A panel that waits, is old or has
// nothing to show says so through drawn, whose marks the rules read; a new
// faint line or "…" beside it is a cue no rule can read, so it is named here
// first.
//
// What it cannot see: a faint style or a "…" built from parts, or handed on
// from another package under another name.
func TestEveryCueIsListed(t *testing.T) {
	found := map[string]bool{}
	for pkg, files := range parsedFiles(t, "screen", "ui") {
		for _, f := range files {
			for _, d := range f.Decls {
				for name, n := range named(d) {
					for _, cue := range cuesIn(n) {
						found[pkg+"."+name+" "+cue] = true
					}
				}
			}
		}
	}
	raw, err := os.ReadFile(cuesPath)
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for i, line := range strings.Split(string(raw), "\n") {
		if line = strings.TrimSpace(line); line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		w := strings.Fields(line)
		if len(w) < 3 {
			t.Errorf("%s:%d: %q does not say what it draws", cuesPath, i+1, line)
			continue
		}
		key := w[0] + " " + w[1]
		if listed[key] {
			t.Errorf("%s:%d: %s is listed twice", cuesPath, i+1, key)
		}
		listed[key] = true
		if !found[key] {
			t.Errorf("%s:%d lists %s, which draws no such cue", cuesPath, i+1, key)
		}
	}
	for key := range found {
		if !listed[key] {
			t.Errorf("%s is a cue not listed in %s: say it through package drawn, or list what it is", key, cuesPath)
		}
	}
}

// cuesIn are the cues a declaration draws: faint, …, and drawn.<Kind>.
func cuesIn(d ast.Node) []string {
	var out []string
	add := func(s string) {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	ast.Inspect(d, func(n ast.Node) bool {
		switch e := n.(type) {
		case *ast.SelectorExpr:
			x, _ := e.X.(*ast.Ident)
			switch {
			case e.Sel.Name == "SGRFaint" || e.Sel.Name == "Faint":
				add("faint")
			case x != nil && x.Name == "drawn" && e.Sel.Name == "IsOld":
				add("drawn.Old")
			case x != nil && x.Name == "drawn" && slices.Contains([]string{"Starting", "Waiting", "Reason", "Failed", "Old", "Dim"}, e.Sel.Name):
				add("drawn." + e.Sel.Name)
			}
		case *ast.Ident:
			if e.Name == "SGRFaint" {
				add("faint")
			}
		case *ast.BasicLit:
			if e.Kind == token.STRING && strings.Contains(e.Value, "…") {
				add("…")
			}
		}
		return true
	})
	return out
}

// named is a declaration's parts by the name each is listed under: a
// function, a method without its receiver, a constant or a variable.
func named(d ast.Decl) map[string]ast.Node {
	out := map[string]ast.Node{}
	switch d := d.(type) {
	case *ast.FuncDecl:
		out[d.Name.Name] = d
	case *ast.GenDecl:
		for _, sp := range d.Specs {
			if v, ok := sp.(*ast.ValueSpec); ok {
				out[v.Names[0].Name] = v
			}
		}
	}
	return out
}
