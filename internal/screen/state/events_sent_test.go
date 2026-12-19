package state

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

// notSentYet are the events no code outside the tests sends yet, each with the
// change that will send it (sextile-control workbench/rebuild/root-it-deep.md,
// "What it would change now"). The list may only shrink: an event sent from
// the program comes off it.
var notSentYet = map[string]string{
	"KeyIn": "the repeat tracking reads the keys from the screen",
	"Quiet": "the screen's quiet timer ends a hold",
	"Press": "the pressed anchor of 0036, not built (0121)",
}

const statePath = "github.com/cruiserxyz/sextile/internal/screen/state"

// TestEveryEventIsSent holds decision 0111's second check: every event of the
// statechart is sent by the program, outside the tests, or is listed in
// notSentYet. Sent means it reaches Step (readEventFlow), not that a literal
// of it is built. An event nobody sends is a region nobody changes, and the state
// it was meant to own lives somewhere else.
func TestEveryEventIsSent(t *testing.T) {
	events := eventTypes(t)
	if len(events) == 0 {
		t.Fatal("read no event of the statechart: the reader is broken")
	}
	flow := readEventFlow(t, moduleRoot(t))
	sent := flow.sent
	problems := append([]string(nil), flow.unnamed...)
	for _, e := range events {
		_, listed := notSentYet[e]
		switch {
		case !sent[e] && !listed:
			problems = append(problems, "the event "+e+" is never sent outside the tests")
		case sent[e] && listed:
			problems = append(problems, "the event "+e+" is sent now: take it off notSentYet")
		}
	}
	for e := range notSentYet {
		if !slices.Contains(events, e) {
			problems = append(problems, "notSentYet names "+e+", which is no event")
		}
	}
	sort.Strings(problems)
	for _, p := range problems {
		t.Error(p)
	}
}

// eventTypes are the types of this package with an event method.
func eventTypes(t *testing.T) []string {
	t.Helper()
	pkgs := parseDir(t, ".")
	var out []string
	for _, f := range pkgs {
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || fn.Name.Name != "event" || len(fn.Recv.List) != 1 {
				continue
			}
			if id, ok := fn.Recv.List[0].Type.(*ast.Ident); ok {
				out = append(out, id.Name)
			}
		}
	}
	sort.Strings(out)
	return out
}

func parseDir(t *testing.T, dir string) []*ast.File {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var out []*ast.File
	for _, e := range entries {
		n := e.Name()
		if !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, n), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, f)
	}
	return out
}

// moduleRoot is the folder holding go.mod, above this package.
func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		up := filepath.Dir(dir)
		if up == dir {
			t.Fatal("no go.mod above the package")
		}
		dir = up
	}
}
