package screen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A frame with another random number in a chart file's path is the same
// frame; one with any other character of the line changed is not.
func TestAParityFrameHoldsWhatIsBesideARunsNumber(t *testing.T) {
	const a, b = "│  3503429090/sextile-b3d4304fc963.as -qj 2461374.0  │", "│  1160941389/sextile-b3d4304fc963.as -qj 2461374.0  │"
	if parityFrame(a) != parityFrame(b) {
		t.Errorf("two runs draw two frames:\n%q\n%q", parityFrame(a), parityFrame(b))
	}
	for _, c := range []string{"│  ", "sextile", "b3d4", ".as", "2461374", "  │"} {
		if parityFrame(strings.Replace(a, c, "?", 1)) == parityFrame(a) {
			t.Errorf("%q changed is not seen", c)
		}
	}
}

// Two runs' session identities are one frame, cut or whole; another length,
// and the scratch session's name, are not.
func TestAParityFrameHoldsASessionsLength(t *testing.T) {
	for _, p := range [][2]string{{"s_01m9nq2brq…│", "s_01m9nqd3t5…│"}, {".trash/s_01m9npx4czx7egkb│", ".trash/s_01m9nq89vwwmr4jh│"}} {
		if parityFrame(p[0]) != parityFrame(p[1]) {
			t.Errorf("two runs draw two frames: %q, %q", parityFrame(p[0]), parityFrame(p[1]))
		}
	}
	for _, p := range [][2]string{{"s_01m9nq2brq…│", "s_01m9nqd3t…│"}, {"s_scratch", "s_scratcg"}} {
		if parityFrame(p[0]) == parityFrame(p[1]) {
			t.Errorf("a change is not seen: %q, %q", p[0], p[1])
		}
	}
}

// A copy's name and a deleted session's folder are one frame in two runs;
// another length, or a changed character beside them, is not.
func TestAParityFrameHoldsACopysAndATrashFoldersLength(t *testing.T) {
	for _, p := range [][2]string{
		{"the copy c_a270b9f219cbe2a01d294e6595bad313.as stays in", "the copy c_c2a5289621c68f3598c5b09dff98114e.as stays in"},
		{"│         3wp1z8a6j3-20261212T181751Z   │", "│         2vdk33cgjn-20261212T182323Z   │"},
	} {
		if parityFrame(p[0]) != parityFrame(p[1]) {
			t.Errorf("two runs draw two frames: %q, %q", parityFrame(p[0]), parityFrame(p[1]))
		}
	}
	for _, p := range [][2]string{
		{"copy c_a270b9f219cb.as stays", "copy c_a270b9f219c.as stays"},
		{"copy c_a270b9f219cb.as stays", "copy c_a270b9f219cb.as stayed"},
		{"│ 3wp1z8a6j3-20261212T181751Z   │", "│ 3wp1z8a6j-20261212T181751Z   │"},
		{"│ 3wp1z8a6j3-20261212T181751Z   │", "│ 3wp1z8a6j3-20261212T181751Z  │"},
	} {
		if parityFrame(p[0]) == parityFrame(p[1]) {
			t.Errorf("a change is not seen: %q, %q", p[0], p[1])
		}
	}
}

// Every test of this package takes its folders from testenv.Dir: the name of
// t.TempDir's has no fixed length, and a frame that shows the path moves.
func TestEveryTestsFolderHasANameOfOneLength(t *testing.T) {
	files, err := filepath.Glob("*_test.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no test files: %v", err)
	}
	for _, f := range files {
		text, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, l := range strings.Split(string(text), "\n") {
			code, _, _ := strings.Cut(l, "//")
			for _, own := range []string{".Temp" + "Dir()", ".Mkdir" + "Temp("} {
				if strings.Contains(code, own) && !strings.Contains(code, "os.Temp"+"Dir()") {
					t.Errorf("%s:%d: a folder of its own: %s (testenv.Dir)", f, i+1, strings.TrimSpace(l))
				}
			}
		}
	}
}
