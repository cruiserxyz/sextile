package astrolog

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/cruiserxyz/sextile/internal/recipe"
)

// poolRuleGaps names every way the calls fall outside the rule's lines: a
// switch without a line, or words that do not fit a switch's shape. One entry
// per distinct problem.
func poolRuleGaps(calls [][]string) []string {
	seen := map[string]bool{}
	var gaps []string
	for _, argv := range calls {
		if _, _, err := poolSwitches(argv); err != nil && !seen[err.Error()] {
			seen[err.Error()] = true
			gaps = append(gaps, err.Error())
		}
	}
	sort.Strings(gaps)
	return gaps
}

func recordedCalls(t *testing.T) [][]string {
	t.Helper()
	var calls [][]string
	for _, rec := range readLaneRecordings(t) {
		for _, c := range rec.calls {
			calls = append(calls, c.argv)
		}
	}
	return calls
}

// The control: a new switch in a call, without its line, is named, and its
// call stays on a spawn.
func TestPoolRuleNamesANewSwitch(t *testing.T) {
	call := []string{"-qj", "2461338.8", "-zl", "13:25E", "52:31N", "-YD", "19", "Fortune"}
	gaps := poolRuleGaps([][]string{call})
	if len(gaps) != 1 || !strings.Contains(gaps[0], `"-YD"`) {
		t.Fatalf("gaps = %q, want one naming -YD", gaps)
	}
	if ok, _ := poolAdmits(call, nil); ok {
		t.Fatal("a call with a switch the rule does not name was admitted")
	}
}

func TestPoolRuleShapes(t *testing.T) {
	moon := moonEventFilter(2)
	for _, c := range []struct {
		name string
		argv []string
		ok   bool
		why  string
	}{
		{"the day search", []string{"-z", "-2", "-qd", "10", "1", "2026", "-d", "-c", "14", "_s", "_Ys", "_sr0", ":sz", "-R0", "1", "2", "3", "-RA0", "1", "2"}, true, ""},
		{"the Moon filter", []string{"-z", "-2", "-qy", "2026", "-dY", "2", moon[0], moon[1]}, true, ""},
		{"another expression", []string{"-z", "-2", "-qy", "2026", "-dY", "2", "-~d", "Rnd 1 9"}, false, "Moon filter"},
		{"an aspect list with a gap", []string{"-RA0", "1", "3", "-v"}, false, "not 1, 2, 3"},
		{"a value spelled like a switch", []string{"-zi", "-Ada", "x", "-v"}, false, `"-Ada"`},
		{"a zone value", []string{"-qj", "2461338.8", "-zZ", "-1", "0", "-zi", "", "", "-v"}, true, ""},
		{"a number after _Ys", []string{"_Ys", "24", "-v"}, false, `"24"`},
		{"_s with its offset", []string{"-c", "14", "_s", "0", "-v"}, true, ""},
		{"a call that ends inside its values", []string{"-zl", "13:25E"}, false, "ends first"},
		{"writing a chart file", []string{"-qj", "2461338.8", "=o", "chart.as"}, false, "never pooled"},
		{"the wheel image", []string{"-qj", "2461338.8", "-Xbp", "-Xw", "1200"}, false, "never pooled"},
		{"a chart without its name", []string{"-qj", "2461338.8", "-zl", "4E54", "52N22", "=b0", "-v", "-Z"}, false, "-zi"},
		{"a chart with its name", []string{"-qj", "2461338.8", "-zl", "4E54", "52N22", "-zi", "", "", "=b0", "-v", "-Z"}, true, ""},
		{"a chart with a header beside a day search, without its name", []string{"-qd", "10", "1", "2026", "-z", "-2", "-d", "-v"}, false, "-zi"},
		{"a day search alone, without a name", []string{"-qd", "10", "1", "2026", "-z", "-2", "-d"}, true, ""},
		{"the changeover as reformPin writes it", append(append([]string{}, reformPin...), "-qj", "2461338.8", "-zi", "", "", "-v"), true, ""},
		{"the changeover without a chart", append(append([]string{}, reformPin...), "-v"), false, "changeover"},
		{"another changeover", []string{"-qag", "9", "14", "1752", "12:00am", "0", "0:00E", "0:00N", "-qj", "2461338.8", "-zi", "", "", "-v"}, false, "changeover"},
		{"an expression of the Moon filter's length that is not it", []string{"-qm", "1", "2026", "-dm", "-~d", "Or Equ @u 2 And Gt @v 0 Equ @x 2"}, false, "Moon filter"},
		{"a listing of one object", []string{"-qj", "2461338.8", "-zi", "", "", "-R0", "1", "=v0", "-Yw", "0", "-k"}, false, "never pooled"},
		{"a chart file not given", []string{"-r0", "a.as", "b.as", "-v"}, false, "not given"},
	} {
		ok, why := poolAdmits(c.argv, nil)
		if ok != c.ok || !strings.Contains(why, c.why) {
			t.Errorf("%s: admitted %v (%q), want %v containing %q", c.name, ok, why, c.ok, c.why)
		}
	}
}

func TestPoolRuleChartFiles(t *testing.T) {
	staged, err := FormatChartFile(recipe.MomentAtPlace{JD: 2461338.8, Lon: 13.4, Lat: 52.5, Name: "A", Place: "B"}, recipe.Placidus, recipe.Tropical)
	if err != nil {
		t.Fatal(err)
	}
	local, err := FormatLocalChartFile(recipe.LocalMomentAtPlace{JD: 2461338.8, Lon: 13.4, Lat: 52.5, TZ: "Europe/Berlin"}, recipe.Placidus, recipe.Sidereal)
	if err != nil {
		t.Fatal(err)
	}
	call := []string{"-r0", "f0", "f1", "-c", "14", "_s", "_Ys", "-v"}
	for _, c := range []struct {
		name     string
		f0, f1   string
		ok       bool
		contains string
	}{
		{"Sextile's staged files", staged, local, true, ""},
		{"a record without its name and place", staged, "@0102\n-qj 2461338.8\n-zl 13:25E 52:31N\n", false, "name and place"},
		{"a name before the moment", staged, "@0102\n-zi A B\n-qj 2461338.8\n", false, "name and place"},
		{"a record with a renamed object", staged, "@0102\n-qj 2461338.8\n-zi A B\n-YD 19 Fortune\n", false, `"-YD"`},
		{"a switch split over two lines", staged, "@0102\n-qj 2461338.8\n-zi A\nB\n", false, "line 3"},
		{"a comment after a switch", staged, "@0102  ; chart\n-qj 2461338.8 ; moment\n-zi A B\n", true, ""},
		{"not a switch file", staged, "#AAF file\n", false, "not a switch file"},
		{"a record with a chart of its own", staged, "@0102\n-qj 2461338.8\n-zi A B\n-HO\n", false, `"-HO"`},
		{"a record that writes a file", staged, "@0102\n-qj 2461338.8\n-zi A B\n=o x.as\n", false, `"=o"`},
	} {
		ok, why := poolAdmits(call, map[int]string{1: c.f0, 2: c.f1})
		if ok != c.ok || !strings.Contains(why, c.contains) {
			t.Errorf("%s: admitted %v (%q), want %v containing %q", c.name, ok, why, c.ok, c.contains)
		}
	}
}

// The pool starts only on a base whose aspects are 1 to n: Astrolog reads
// astrolog.as from its working folder first, so each case is a base there.
func TestTheBaseAspectsMustBeInOrder(t *testing.T) {
	needAstrolog(t)
	for _, c := range []struct {
		name, file string
		want       error
	}{
		{"the default set", "@AD800\n", nil},
		{"more aspects, in order", "@AD800\n-A 9\n", nil},
		{"a gap (the opposition off)", "@AD800\n-RA 2\n", errBaseAspects},
		{"expressions off", "@AD800\n-~0\n", errBaseAspects},
		{"a settings file that pauses at a screenful", "@AD800\n-YQ 24\n", nil},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "astrolog.as"), []byte(c.file), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := baseAspectsInOrder(context.Background(), dir); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
}

// The reset puts back what a question changed in the restrictions: the
// settings an instance reads, read after a question's restriction switches,
// leave Astrolog's settings as the same file read alone leaves them. The
// transit restrictions of moons and stars are the case Astrolog's own dump
// gets wrong (io.cpp:1623).
func TestTheResetPutsBackTheRestrictions(t *testing.T) {
	needAstrolog(t)
	bin, err := exec.LookPath(binary)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command(bin, append([]string{"-YQ", "0"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("astrolog %q: %v\n%s", args, err, out)
		}
	}
	run("-od", "d.as", "-n")
	reset, err := resetFile()
	if err != nil {
		t.Fatal(err)
	}
	s, err := settingsFile(filepath.Join(dir, "d.as"), reset)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "s.as"), s, 0o600); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		var kept []string
		for _, l := range strings.Split(string(b), "\n") {
			if !strings.HasPrefix(l, "-n") && !strings.HasPrefix(l, "-q") {
				kept = append(kept, l)
			}
		}
		return strings.Join(kept, "\n")
	}
	run("-i", "s.as", "-od", "alone.as", "-n")
	for _, change := range [][]string{
		{"-RT0", "1", "60", "90"},
		{"-R0", "1", "2", "60", "100"},
		{"-RA0", "1", "2"},
		{"-RT0", "1", "-R0", "1", "-RA0"},
	} {
		run(append(change, "-i", "s.as", "-od", "after.as", "-n")...)
		if alone, after := read("alone.as"), read("after.as"); alone != after {
			t.Errorf("after %q the reset leaves other settings: %.300s", change, firstDifference(after, alone))
		}
	}
}

// What the rule never pools, written out here so a line turned to admitted
// is seen: the picture switches and =o act outside the answer, =v0 breaks the
// loop, a pair's macros and aspect hook and the expressions switch leave state
// no reset puts back. A switch Sextile adds of the same kind joins this list.
var poolNeverPooled = []string{"-M20", "-~A", "_~0", "-XS", "-Xbp", "-Xo", "-Xs", "-Xw", ":XI0", ":XS", ":Xkv", ":Xs", ":Xv", ":YXG", ":YXf", ":YXg", ":YXx",
	"=XA", "=XL", "=XQ", "=XQ0", "=Xi", "=Xm", "=Xr", "=Xv0", "=Xx", "=Xx0", "=o", "=v0", "_XJ", "_Xt", "_Xu"}

// Every switch the rule never pools keeps a call that holds it on a spawn,
// and no other line is never.
func TestPoolRuleNeverMeansNever(t *testing.T) {
	want := map[string]bool{}
	for _, name := range poolNeverPooled {
		want[name] = true
	}
	for name, l := range poolRule {
		if (l.admit == poolNever) != want[name] {
			t.Errorf("%s: never pooled %v, want %v", name, l.admit == poolNever, want[name])
		}
	}
	for _, name := range poolNeverPooled {
		l := poolRule[name]
		argv := []string{name}
		for range l.args {
			argv = append(argv, "1")
		}
		if ok, why := poolAdmits(argv, nil); ok || !strings.Contains(why, "never pooled") {
			t.Errorf("%s: admitted %v (%q), want never pooled", name, ok, why)
		}
	}
}

// The pool reads each staged chart file from disk: one it cannot read, or
// one larger than any chart file, keeps the call on a spawn.
func TestPoolRuleReadsTheStagedFiles(t *testing.T) {
	staged, err := FormatChartFile(recipe.MomentAtPlace{JD: 2461338.8, Lon: 13.4, Lat: 52.5, Name: "A", Place: "B"}, recipe.Placidus, recipe.Tropical)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	good := write("good.as", staged)
	large := write("large.as", staged+strings.Repeat("; a comment\n", poolChartFileMax/12+1))
	for _, c := range []struct {
		name     string
		argv     []string
		ok       bool
		contains string
	}{
		{"two staged files", []string{"-r0", good, good, "-v"}, true, ""},
		{"a file that is not there", []string{"-r0", good, filepath.Join(dir, "none.as"), "-v"}, false, "none.as"},
		{"a file larger than a chart file", []string{"-r0", good, large, "-v"}, false, "over"},
	} {
		ok, why := poolAdmitsCall(c.argv)
		if ok != c.ok || !strings.Contains(why, c.contains) {
			t.Errorf("%s: admitted %v (%q), want %v containing %q", c.name, ok, why, c.ok, c.contains)
		}
	}
}
