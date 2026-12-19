package screen

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const fieldsPath = "testdata/fields.txt"

var (
	fieldOwners  = []string{"sitting", "statechart", "ask", "views"}
	fieldCaches  = []string{"answer", "file"}
	fieldRegions = []string{"start", "popups", "leader", "mode", "repeat", "focus", "surfaces", "shows"}
)

// TestEveryFieldIsListed holds decision 0111's first check: every field of
// the screen's Model, of every feature view, of the sitting and of the
// screen's and the features' Config and Options is listed in
// testdata/fields.txt with its kind; user state is in a statechart region or
// a feature's view, never beside them, and a fact has one owner. A new field
// fails until it is listed, so state beside the statechart, or a second owner
// of a fact, shows at the commit that adds it (fieldProblems).
func TestEveryFieldIsListed(t *testing.T) {
	have, views := structFields(t)
	if len(views) == 0 {
		t.Fatal("found no feature view (door.View): the reader is broken")
	}
	for _, want := range []string{"sitting.Sitting.cursor", "screen.Options.Session", "screen.Config.Color", "remove.Config.Style"} {
		if _, ok := have[want]; !ok {
			t.Fatalf("the reader found no %s: it is broken", want)
		}
	}
	text, err := os.ReadFile(fieldsPath)
	if err != nil {
		t.Fatal(err)
	}
	problems, copies := fieldProblems(have, string(text))
	t.Logf("%d second owners listed as copy lines (ceiling %d)", copies, fieldCopiesCeiling)
	for _, p := range problems {
		t.Error(p)
	}
}

// fieldCopiesCeiling is the number of copy lines, the known second owners
// (testdata/fields.txt): it may only fall. A new copy raises it in the same
// commit that lists it, so a second owner is never added silently; one that
// moves to its owner lowers it.
const fieldCopiesCeiling = 13

// fieldCensus are the second owners the owners census named (known 1 to 6,
// N1 to N12); a copy line names the one it is.
var fieldCensus = []string{"known1", "known2", "known3", "known4", "known5", "known6",
	"N1", "N2", "N3", "N4", "N5", "N6", "N7", "N8", "N9", "N10", "N11", "N12"}

// fieldLine is one line of the list: the field, its kind and the kind's word.
type fieldLine struct {
	n         int
	id, kind  string
	arg, debt string
	text      string
}

// fieldProblems is what is wrong with the list text against the fields have
// (id: its type as written, qualified by its package), and how many copy
// lines it holds:
//   - a field with no line, and a line naming no field;
//   - a line with no kind or an unknown one, or listed twice;
//   - two fields owning one fact (owns);
//   - a part or a copy naming no owner: part names an owns line, copy an owns
//     or owner line, or the store (store.<Type>.<field>), the store being its
//     own owner;
//   - a copy that names no census line;
//   - a machinery field holding what an owns field holds: the same type, a
//     basic type, a function or a channel apart (machinery holds no fact);
//   - a ui view on the Model;
//   - more copy lines than fieldCopiesCeiling, or fewer (lower it).
func fieldProblems(have map[string]string, text string) (problems []string, copies int) {
	listed := map[string]fieldLine{}
	var order []string
	for n, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		w := strings.Fields(line)
		bad := func(why string) {
			problems = append(problems, fieldsPath+" line "+strconv.Itoa(n+1)+": "+why+": "+line)
		}
		if len(w) < 2 {
			bad("no kind")
			continue
		}
		arg := func(i int) string {
			if i < len(w) {
				return w[i]
			}
			return ""
		}
		l := fieldLine{n: n + 1, id: w[0], kind: w[1], arg: arg(2), text: line}
		if _, dup := listed[l.id]; dup {
			bad("listed twice")
			continue
		}
		switch l.kind {
		case "machinery":
		case "cache":
			if !slices.Contains(fieldCaches, l.arg) {
				bad("a cache says what it is derived from: answer or file")
			}
		case "owner":
			if !slices.Contains(fieldOwners, l.arg) {
				bad("an owner names its layer: " + strings.Join(fieldOwners, ", "))
			}
		case "owns":
			if l.arg == "" {
				bad("owns names its fact")
			}
		case "part":
			if l.arg == "" {
				bad("part names the field that owns its fact")
			}
		case "copy":
			copies++
			l.debt = arg(3)
			if l.arg == "" || !slices.Contains(fieldCensus, l.debt) {
				bad("copy names its owner, then its census line (" + strings.Join(fieldCensus, ", ") + ")")
			}
		case "ui":
			switch r := l.arg; {
			case r == "view":
				l.kind = "ui view"
			case !slices.Contains(fieldRegions, r):
				bad("user state names its region (" + strings.Join(fieldRegions, ", ") + ") or view")
			}
		default:
			bad("no such kind " + l.kind)
		}
		listed[l.id] = l
		order = append(order, l.id)
	}
	for id := range have {
		if _, ok := listed[id]; !ok {
			problems = append(problems, id+" is not listed in "+fieldsPath)
		}
	}
	owners := map[string]string{}   // fact: its owner
	ownsType := map[string]string{} // type: the owns field holding it
	for _, id := range order {
		l := listed[id]
		if _, ok := have[id]; !ok {
			problems = append(problems, fieldsPath+" lists "+id+", which is no field")
		}
		if l.kind == "ui view" && strings.HasPrefix(id, "screen.Model.") {
			problems = append(problems, id+" is the Model's, not a view's: it cannot be view state")
		}
		if l.kind != "owns" {
			continue
		}
		if o, ok := owners[l.arg]; ok {
			problems = append(problems, "fact \""+l.arg+"\" is owned by both "+o+" and "+id)
		}
		owners[l.arg] = id
		if ty := have[id]; factType(ty) {
			ownsType[ty] = id
		}
	}
	for _, id := range order {
		l := listed[id]
		switch o, ok := listed[l.arg]; l.kind {
		case "part":
			if !ok || o.kind != "owns" {
				problems = append(problems, id+" is part of "+l.arg+", which owns no fact")
			}
		case "copy":
			if !strings.HasPrefix(l.arg, "store.") && (!ok || (o.kind != "owns" && o.kind != "owner")) {
				problems = append(problems, id+" copies "+l.arg+", which is not an owner")
			}
		case "machinery":
			if o, ok := ownsType[have[id]]; ok {
				problems = append(problems, id+" is machinery and holds a "+have[id]+", as "+o+" does, which owns "+listed[o].arg+": list it as owns, part, copy or cache")
			}
		}
	}
	switch {
	case copies > fieldCopiesCeiling:
		problems = append(problems, "second owners went from "+strconv.Itoa(fieldCopiesCeiling)+" to "+strconv.Itoa(copies)+": a new copy line raises fieldCopiesCeiling in the same commit")
	case copies < fieldCopiesCeiling:
		problems = append(problems, "second owners went from "+strconv.Itoa(fieldCopiesCeiling)+" to "+strconv.Itoa(copies)+": lower fieldCopiesCeiling to "+strconv.Itoa(copies))
	}
	sort.Strings(problems)
	return problems, copies
}

// factType says a field of type ty can hold a fact another holds: not a
// basic type, a function or a channel.
func factType(ty string) bool {
	switch {
	case ty == "", strings.HasPrefix(ty, "func("), strings.HasPrefix(ty, "chan "), strings.HasPrefix(ty, "<-chan "):
		return false
	}
	switch strings.TrimPrefix(ty, "*") {
	case "bool", "string", "int", "int64", "uint64", "float64", "error", "[]string", "context.CancelFunc":
		return false
	}
	return true
}

// fieldTargets are the folders and types listed beside the Model and the
// feature views (decision 0111, item 7 of Sprint IIa): the sitting, the
// screen's Config and Options, and each feature's Config.
var fieldTargets = map[string][]string{
	"../../sitting": {"Sitting", "tabMemory"},
	".":             {"Config", "Options"},
}

// structFields are the listed fields, each with its type as written
// qualified by its package ("screen.Model.f": "store.Slots"): the Model's,
// every feature view's (a type a feature reads as door.View[T]), the
// fieldTargets' and each feature's Config.
func structFields(t *testing.T) (fields map[string]string, views []string) {
	t.Helper()
	fset := token.NewFileSet()
	files := map[string][]*ast.File{} // by package folder
	parse := func(root string, deep bool) {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "testdata" || (!deep && p != root) {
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
			dir := filepath.Dir(p)
			files[dir] = append(files[dir], f)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	parse(".", true)
	parse("../sitting", false)
	want := map[string][]string{".": {"Model"}} // folder: type names
	isView := map[string]bool{}
	for dir, pkgFiles := range files {
		for _, f := range pkgFiles {
			ast.Inspect(f, func(n ast.Node) bool {
				ix, ok := n.(*ast.IndexExpr)
				if !ok {
					return true
				}
				sel, ok := ix.X.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "View" {
					return true
				}
				if x, ok := sel.X.(*ast.Ident); !ok || x.Name != "door" {
					return true
				}
				if id, ok := ix.Index.(*ast.Ident); ok && !slices.Contains(want[dir], id.Name) {
					want[dir] = append(want[dir], id.Name)
					isView[dir+" "+id.Name] = true
				}
				return true
			})
		}
		if strings.HasPrefix(dir, "features"+string(filepath.Separator)) {
			if _, st := structType(files[dir], "Config"); st != nil {
				want[dir] = append(want[dir], "Config")
			}
		}
	}
	want["."] = append(want["."], fieldTargets["."]...)
	want["../sitting"] = fieldTargets["../../sitting"]
	fields = map[string]string{}
	for dir, names := range want {
		for _, name := range names {
			pkg, st := structType(files[dir], name)
			if st == nil {
				t.Fatalf("no struct type %s in %s", name, dir)
			}
			if isView[dir+" "+name] {
				views = append(views, pkg+"."+name)
			}
			for _, fl := range st.Fields.List {
				ty := typeString(pkg, fl.Type)
				for _, n := range fl.Names {
					fields[pkg+"."+name+"."+n.Name] = ty
				}
				if len(fl.Names) == 0 {
					fields[pkg+"."+name+"."+embeddedName(fl.Type)] = ty
				}
			}
		}
	}
	sort.Strings(views)
	return fields, views
}

// typeString is a field's type as written, a name of its own package
// qualified by it ("Slots" in sitting is "sitting.Slots"), so one type reads
// alike from every package.
func typeString(pkg string, e ast.Expr) string {
	var b strings.Builder
	var walk func(ast.Expr)
	walk = func(e ast.Expr) {
		switch x := e.(type) {
		case *ast.Ident:
			if !isBasic(x.Name) && x.Name != "any" {
				b.WriteString(pkg + ".")
			}
			b.WriteString(x.Name)
		case *ast.SelectorExpr:
			if p, ok := x.X.(*ast.Ident); ok {
				b.WriteString(p.Name + ".")
			}
			b.WriteString(x.Sel.Name)
		case *ast.StarExpr:
			b.WriteString("*")
			walk(x.X)
		case *ast.ArrayType:
			b.WriteString("[]")
			walk(x.Elt)
		case *ast.MapType:
			b.WriteString("map[")
			walk(x.Key)
			b.WriteString("]")
			walk(x.Value)
		case *ast.FuncType:
			b.WriteString("func(...)")
		case *ast.ChanType:
			b.WriteString("chan ")
			walk(x.Value)
		case *ast.IndexExpr:
			walk(x.X)
			b.WriteString("[")
			walk(x.Index)
			b.WriteString("]")
		default:
			b.WriteString("?")
		}
	}
	walk(e)
	return b.String()
}

func isBasic(name string) bool {
	switch name {
	case "bool", "string", "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64",
		"float32", "float64", "byte", "rune", "error", "uintptr", "complex64", "complex128":
		return true
	}
	return false
}

func structType(files []*ast.File, name string) (string, *ast.StructType) {
	for _, f := range files {
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, s := range g.Specs {
				ts, ok := s.(*ast.TypeSpec)
				if !ok || ts.Name.Name != name {
					continue
				}
				if st, ok := ts.Type.(*ast.StructType); ok {
					return f.Name.Name, st
				}
			}
		}
	}
	return "", nil
}

func embeddedName(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.StarExpr:
		return embeddedName(x.X)
	case *ast.SelectorExpr:
		return x.Sel.Name
	case *ast.Ident:
		return x.Name
	}
	return "?"
}
