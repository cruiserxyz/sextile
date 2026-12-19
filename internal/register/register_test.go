package register

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

type row struct{ id, function, file string }

var markLine = regexp.MustCompile(`^// derivation: (\S+)\s*$`)

// rows reads the register's table.
func rows(text string) ([]row, error) {
	var out []row
	seen := map[string]bool{}
	for _, l := range strings.Split(text, "\n") {
		if !strings.HasPrefix(l, "| ") || strings.HasPrefix(l, "| id ") {
			continue
		}
		c := strings.Split(strings.Trim(strings.TrimSpace(l), "|"), "|")
		if len(c) != 7 {
			return nil, fmt.Errorf("a row of %d cells, want 7: %s", len(c), l)
		}
		r := row{strings.TrimSpace(c[0]), strings.TrimSpace(c[1]), strings.TrimSpace(c[2])}
		if seen[r.id] {
			return nil, fmt.Errorf("id %s twice", r.id)
		}
		seen[r.id] = true
		out = append(out, r)
	}
	return out, nil
}

// marks finds every "// derivation: <id>" line in the Go files under root
// (folders Go does not build from skipped), with the func line under it.
func marks(root string) (map[string]string, error) {
	out := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && path != root && (d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".") || strings.HasPrefix(d.Name(), "_") || d.Name() == "tmp") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		lines := strings.Split(string(b), "\n")
		for i, l := range lines {
			if m := markLine.FindStringSubmatch(l); m != nil {
				next := ""
				if i+1 < len(lines) {
					next = lines[i+1]
				}
				rel, _ := filepath.Rel(root, path)
				if _, dup := out[m[1]]; dup {
					return fmt.Errorf("mark %s twice", m[1])
				}
				out[m[1]] = rel + "\t" + next
			}
		}
		return nil
	})
	return out, err
}

// problems compares the register with the marks.
func problems(rs []row, ms map[string]string) []string {
	var out []string
	for _, r := range rs {
		m, ok := ms[r.id]
		if !ok {
			out = append(out, fmt.Sprintf("%s: no mark // derivation: %s in the code", r.id, r.id))
			continue
		}
		file, next, _ := strings.Cut(m, "\t")
		if file != r.file {
			out = append(out, fmt.Sprintf("%s: marked in %s, the register says %s", r.id, file, r.file))
		}
		if !regexp.MustCompile(`^func (\([^)]*\) )?` + regexp.QuoteMeta(r.function) + `\(`).MatchString(next) {
			out = append(out, fmt.Sprintf("%s: the mark is not above func %s (it is above %q)", r.id, r.function, next))
		}
	}
	for id := range ms {
		found := false
		for _, r := range rs {
			found = found || r.id == id
		}
		if !found {
			out = append(out, fmt.Sprintf("%s: marked in the code, not in the register", id))
		}
	}
	return out
}

func TestTheRegisterMatchesTheMarks(t *testing.T) {
	root := filepath.Join("..", "..")
	b, err := os.ReadFile(filepath.Join(root, "REGISTER.md"))
	if err != nil {
		t.Fatal(err)
	}
	rs, err := rows(string(b))
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) == 0 {
		t.Fatal("the register has no row")
	}
	ms, err := marks(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range problems(rs, ms) {
		t.Error(p)
	}
}

func TestProblemsControls(t *testing.T) {
	rs := []row{{"a.b", "F", "x.go"}}
	for _, tc := range []struct {
		name string
		ms   map[string]string
		want string
	}{
		{"a row with no mark", map[string]string{}, "no mark"},
		{"a mark with no row", map[string]string{"a.b": "x.go\tfunc F() {", "c.d": "y.go\tfunc G() {"}, "not in the register"},
		{"a mark above another func", map[string]string{"a.b": "x.go\tfunc H() {"}, "not above func F"},
		{"a mark in another file", map[string]string{"a.b": "z.go\tfunc F() {"}, "marked in z.go"},
	} {
		if got := fmt.Sprint(problems(rs, tc.ms)); !strings.Contains(got, tc.want) {
			t.Errorf("%s: %s, want %q", tc.name, got, tc.want)
		}
	}
	if got := problems(rs, map[string]string{"a.b": "x.go\tfunc (c C) F(x int) {"}); len(got) != 0 {
		t.Errorf("a method marked right: %v", got)
	}
}
