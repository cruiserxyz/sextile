package store

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Every writing call of os, syscall and x/sys/unix in a non-test Go file of
// the module, calls and function values alike, is in this table. The charts
// folder's are all in originals.go and the platform move it uses. Every other
// row writes somewhere else, and says where. A new site, or one more in a
// listed file, fails here and must be placed: in the door, or in this table.
//
// A scan by call site cannot tell where a write in an allowed file lands, and
// it does not see writes through an *os.File, an *os.Root or a helper such as
// io.Copy; the behaviour tests with the folder snapshot are the other half.
var allowedWriteSites = map[string]int{
	"internal/store/originals.go":           25, // the door
	"internal/store/noreplace_linux.go":     1,  // the door's move that replaces nothing
	"internal/store/chartfiles.go":          1,  // mkdirAllSynced: private folders
	"internal/store/folder.go":              3,  // private folders
	"internal/store/lock.go":                1,  // the charts folder's writer lock file; a session's own is made through its root
	"internal/store/sessionstore.go":        1,  // the folders down to the sessions folder (the session folder itself goes through its root)
	"internal/store/exchange_linux.go":      1,  // the atomic exchange that commits a session's index, inside its own folder
	"internal/store/exchange_darwin.go":     1,  // the same on macOS
	"internal/settings/setall.go":           2,  // settings.toml's replace, in its own folder
	"internal/settings/write.go":            5,  // the settings folder, its lock and its temporary files
	"internal/astrolog/private_temp.go":     12, // Sextile's private temp folder, never TMPDIR
	"internal/astrolog/head_file.go":        3,  // the settings file every call reads, in the private temp folder
	"internal/astrolog/pool.go":             3,  // a kept Astrolog's settings file and the removal of its folder, in the run's private temp folder
	"internal/astrolog/poolgate.go":         1,  // the same folder, removed at the end
	"internal/astrolog/savechart.go":        1,  // a save's private temp folder
	"internal/astrolog/retitle.go":          2,  // a rename's private temp folder and the guarded copy written into it
	"internal/astrolog/chartfile.go":        2,  // a read's private copy
	"internal/astrolog/two_casts.go":        2,  // a comparison's private temp folder and the file cast from it
	"internal/astrolog/run.go":              2,  // a run's private staging folder
	"internal/astrolog/image.go":            2,  // the wheel image's temp file
	"internal/preview/preview.go":           6,  // the wheel image, in the private temp folder
	"internal/testenv/testenv.go":           3,  // the test sandbox
	"internal/testenv/dir.go":               2,  // a test's own folder
	"internal/testenv/astrodir/astrodir.go": 3,  // the test sandbox
}

// writingOS are the os functions the scan counts.
var writingOS = map[string]bool{
	"WriteFile": true, "Create": true, "CreateTemp": true, "OpenFile": true, "Rename": true, "Link": true,
	"Symlink": true, "Remove": true, "RemoveAll": true, "Mkdir": true, "MkdirAll": true, "MkdirTemp": true,
	"Chmod": true, "Chtimes": true, "Truncate": true, "Lchown": true, "Chown": true,
}

// writingSys are the name prefixes counted in syscall and x/sys/unix.
var writingSys = []string{"Rename", "Link", "Symlink", "Unlink", "Mkdir", "Rmdir", "Open", "Creat", "Chmod", "Fchmod", "Truncate"}

func TestChartsFolderWritesGoThroughTheDoor(t *testing.T) {
	root := moduleRoot(t)
	got, sites := scanWriteSites(t, root)
	var bad []string
	for file, n := range got {
		want, ok := allowedWriteSites[file]
		switch {
		case !ok:
			bad = append(bad, fmt.Sprintf("%s: %d writing call(s) in a file the door does not know:\n  %s", file, n, strings.Join(sites[file], "\n  ")))
		case n != want:
			bad = append(bad, fmt.Sprintf("%s: %d writing calls, the table says %d:\n  %s", file, n, want, strings.Join(sites[file], "\n  ")))
		}
	}
	for file := range allowedWriteSites {
		if _, ok := got[file]; !ok {
			bad = append(bad, fmt.Sprintf("%s: listed, but holds no writing call", file))
		}
	}
	sort.Strings(bad)
	for _, b := range bad {
		t.Error(b)
	}
}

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
		if filepath.Dir(dir) == dir {
			t.Fatal("no go.mod above the test")
		}
		dir = filepath.Dir(dir)
	}
}

// scanWriteSites counts, per module-relative file, the writing calls and
// function values of os, syscall and x/sys/unix in non-test Go files.
func scanWriteSites(t *testing.T, root string) (map[string]int, map[string][]string) {
	t.Helper()
	counts, sites := map[string]int{}, map[string][]string{}
	fset := token.NewFileSet()
	filepath.Walk(root, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if fi.IsDir() {
			if n := fi.Name(); n != "." && (strings.HasPrefix(n, ".") || n == "testdata" || n == "vendor" || n == "tmp") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, p, nil, 0)
		if err != nil {
			t.Errorf("parse %s: %v", p, err)
			return nil
		}
		names := map[string]string{} // local name -> import path
		for _, im := range f.Imports {
			path, _ := strconv.Unquote(im.Path.Value)
			local := filepath.Base(path)
			if im.Name != nil {
				local = im.Name.Name
			}
			names[local] = path
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			if writes(names[pkg.Name], sel.Sel.Name) {
				counts[rel]++
				sites[rel] = append(sites[rel], fmt.Sprintf("%s %s.%s", fset.Position(sel.Pos()), pkg.Name, sel.Sel.Name))
			}
			return true
		})
		return nil
	})
	return counts, sites
}

func writes(importPath, name string) bool {
	switch importPath {
	case "os":
		return writingOS[name]
	case "syscall", "golang.org/x/sys/unix":
		for _, p := range writingSys {
			if strings.HasPrefix(name, p) {
				return true
			}
		}
	}
	return false
}
