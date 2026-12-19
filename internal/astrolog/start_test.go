package astrolog

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Files beside the program (a damaged planet ephemeris, which Astrolog would
// read before its data folder's, and an astrolog.as setting another time
// format) are read by no start of Astrolog: an instance starts and answers
// byte for byte as a fresh spawn does. SE_EPHE_PATH, which the Swiss
// Ephemeris reads before any folder, is unset so it cannot hide the file.
func TestAFileBesideTheProgramReachesNoStart(t *testing.T) {
	needLoop(t)
	dataDir := originalDataDir
	if dataDir == "" {
		t.Skip("no data folder to read the ephemeris from")
	}
	bin := filepath.Join(t.TempDir(), "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	real, err := lookRealBinary()
	if err != nil {
		t.Fatal(err)
	}
	copyFile(t, real, filepath.Join(bin, "astrolog"), 0o755, -1)
	copyFile(t, filepath.Join(dataDir, "sepl_18.se1"), filepath.Join(bin, "sepl_18.se1"), 0o644, 4000)
	settings, err := os.ReadFile(filepath.Join(dataDir, "astrolog.as"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "astrolog.as"), append(settings, "\n-Yt\n"...), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SE_EPHE_PATH", "")
	os.Unsetenv("SE_EPHE_PATH")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	q := []string{"-qa", "3", "14", "1990", "8:30", "0", "4E54", "52N22", "-v"}
	want, wantErr, err := spawnPlain(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	in, err := startInstance(context.Background(), askTimeout)
	if err != nil {
		t.Fatalf("no instance under a program with a file beside it: %v", err)
	}
	t.Cleanup(in.kill)
	got, gotErr, err := in.ask(context.Background(), q, askTimeout)
	if err != nil {
		t.Fatal(err)
	}
	if got != want || gotErr != wantErr {
		t.Fatalf("an instance read the file beside the program:\ninstance %q\n%.300s\nspawn %q\n%.300s", gotErr, got, wantErr, want)
	}
}

// lookRealBinary is the astrolog program PATH names, its links followed.
func lookRealBinary() (string, error) {
	p, err := exec.LookPath(binary)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(p)
}

// copyFile copies src to dst, its first n bytes when n >= 0.
func copyFile(t *testing.T, src, dst string, mode os.FileMode, n int) {
	t.Helper()
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if n >= 0 && n < len(b) {
		b = b[:n]
	}
	if err := os.WriteFile(dst, b, mode); err != nil {
		t.Fatal(err)
	}
}

// startPackages are the packages whose functions or types start a program.
var startPackages = map[string]bool{"os/exec": true, "os": true, "syscall": true}

// startNames are the names in startPackages that start a program, or build
// what does (exec.Cmd).
var startNames = map[string]bool{
	"Command": true, "CommandContext": true, "Cmd": true,
	"StartProcess": true, "Exec": true, "ForkExec": true,
}

// startsElsewhere are the files that may start a program other than Astrolog:
// internal/testenv/testenv.go starts go env, for the module's folders, and
// internal/preview/preview.go the wheel's viewer ($TERMINAL with xdg-open) and
// the Windows browser (cmd.exe), and tools/crawl starts git.
var startsElsewhere = map[string]bool{"internal/testenv/testenv.go": true, "internal/preview/preview.go": true, "tools/crawl/main.go": true}

// Every program Sextile starts outside the test files is started in
// astrologCommand, so no start of Astrolog can read other files than another
// (a start by path reads the files beside the program; one by name does not).
// A use of a start function or of exec.Cmd is found under any import name; a
// dot import of those packages is refused, and so is a write to a command's
// Args or Path, which would name Astrolog by path again.
func TestEveryStartOfAstrologIsAstrologCommand(t *testing.T) {
	root := moduleRoot(t)
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if p != root && (strings.HasPrefix(name, ".") || name == "testdata" || name == "vendor") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		f, err := parser.ParseFile(fset, p, nil, 0)
		if err != nil {
			return err
		}
		for _, problem := range startsOutsideAstrologCommand(fset, f, rel) {
			t.Error(problem)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// startsOutsideAstrologCommand lists what in one file starts a program, or
// renames Astrolog, outside astrologCommand.
func startsOutsideAstrologCommand(fset *token.FileSet, f *ast.File, rel string) []string {
	if startsElsewhere[rel] {
		return nil
	}
	local := map[string]string{} // import name -> path, for startPackages
	var out []string
	for _, imp := range f.Imports {
		path := strings.Trim(imp.Path.Value, `"`)
		if !startPackages[path] {
			continue
		}
		name := filepath.Base(path)
		if imp.Name != nil {
			name = imp.Name.Name
		}
		if name == "." {
			out = append(out, fmt.Sprintf("%s: a dot import of %s", fset.Position(imp.Pos()), path))
			continue
		}
		local[name] = path
	}
	for _, decl := range f.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		if fn != nil && fn.Name.Name == "astrologCommand" && rel == "internal/astrolog/spawn.go" {
			continue
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.SelectorExpr:
				// exec.Cmd as a type is only a name; a value of it is built
				// below, by a literal or new
				if pkg, ok := n.X.(*ast.Ident); ok && local[pkg.Name] != "" && startNames[n.Sel.Name] && n.Sel.Name != "Cmd" {
					out = append(out, fmt.Sprintf("%s: %s.%s outside astrologCommand", fset.Position(n.Pos()), local[pkg.Name], n.Sel.Name))
				}
			case *ast.CompositeLit:
				if isCmd(n.Type, local) {
					out = append(out, fmt.Sprintf("%s: an exec.Cmd built outside astrologCommand", fset.Position(n.Pos())))
				}
			case *ast.CallExpr:
				if id, ok := n.Fun.(*ast.Ident); ok && id.Name == "new" && len(n.Args) == 1 && isCmd(n.Args[0], local) {
					out = append(out, fmt.Sprintf("%s: an exec.Cmd made outside astrologCommand", fset.Position(n.Pos())))
				}
			case *ast.AssignStmt:
				for _, lhs := range n.Lhs {
					if ix, ok := lhs.(*ast.IndexExpr); ok {
						lhs = ix.X
					}
					if sel, ok := lhs.(*ast.SelectorExpr); ok && (sel.Sel.Name == "Args" || sel.Sel.Name == "Path") {
						out = append(out, fmt.Sprintf("%s: a write to .%s outside astrologCommand", fset.Position(sel.Pos()), sel.Sel.Name))
					}
				}
			}
			return true
		})
	}
	return out
}

// isCmd says whether a type expression names os/exec's Cmd.
func isCmd(e ast.Expr, local map[string]string) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && local[pkg.Name] == "os/exec" && sel.Sel.Name == "Cmd"
}

// Each way around the structure test is caught: a renamed import, a dot
// import, a saved function value, a command built by hand, and a command's
// name written back to its path.
func TestTheStartCheckSeesEveryDisguise(t *testing.T) {
	for _, c := range []struct{ name, src string }{
		{"a renamed import", "import osexec \"os/exec\"\nfunc f() { osexec.Command(\"astrolog\") }"},
		{"a dot import", "import . \"os/exec\"\nfunc f() { Command(\"astrolog\") }"},
		{"a saved function value", "import \"os/exec\"\nvar start = exec.CommandContext"},
		{"a command built by hand", "import \"os/exec\"\nfunc f() { _ = &exec.Cmd{Path: \"/bin/astrolog\"} }"},
		{"a command made by new", "import \"os/exec\"\nfunc f() { _ = new(exec.Cmd) }"},
		{"a name written back to a path", "func f(c *cmdT) { c.Args[0] = c.Path }"},
		{"a process started by os", "import \"os\"\nfunc f() { os.StartProcess(\"astrolog\", nil, nil) }"},
	} {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, "x.go", "package x\n"+c.src, 0)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if len(startsOutsideAstrologCommand(fset, f, "internal/x/x.go")) == 0 {
			t.Errorf("%s: not seen", c.name)
		}
	}
}

// A relative PATH entry makes no pool key: stdbuf would look it up from the
// instance's folder and Go from Sextile's, and they could find two programs.
func TestARelativePathEntryMakesNoPoolKey(t *testing.T) {
	needAstrolog(t)
	if _, ok := currentWho(); !ok {
		t.Skip("no pool key on this host to begin with")
	}
	for _, rel := range []string{"bin", "", "../bin"} {
		t.Setenv("PATH", os.Getenv("PATH")+string(os.PathListSeparator)+rel)
		if _, ok := currentWho(); ok {
			t.Errorf("PATH ending in %q made a pool key", rel)
		}
	}
}

// moduleRoot is the folder holding go.mod, above this package's.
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
