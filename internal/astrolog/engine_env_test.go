package astrolog

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// onlyASTR800 points Astrolog at dir through its version's own variable
// alone: ASTROLOG and ASTR are unset for the rest of the test.
func onlyASTR800(t *testing.T, dir string) {
	t.Helper()
	for _, k := range []string{"ASTROLOG", "ASTR"} {
		t.Setenv(k, os.Getenv(k))
		os.Unsetenv(k)
	}
	t.Setenv("ASTR800", dir)
}

// headerUnder is the header of a chart Astrolog prints with only ASTR800 set
// to dir, run in an empty folder (a cwd astrolog.as would shadow it).
func headerUnder(t *testing.T, dir string) string {
	t.Helper()
	cmd := exec.Command("astrolog", "-YQ", "0", "-qj", "2461319.437500", "-zl", "4:54E", "52:22N", "-v0")
	var env []string
	for _, kv := range os.Environ() {
		switch k, _, _ := strings.Cut(kv, "="); k {
		case "ASTROLOG", "ASTR", "ASTR800":
			continue
		}
		env = append(env, kv)
	}
	cmd.Env = append(env, "ASTR800="+dir)
	cmd.Dir = t.TempDir()
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	return headerOf(t, string(out))
}

// An astrolog.as edited in the folder ASTR800 names is read by Astrolog
// before ASTROLOG's (io.cpp FileOpen), so the pool's key must move with it:
// an instance started under the old file would answer under its settings.
func TestAnEditWhereASTR800PointsMovesThePoolsKey(t *testing.T) {
	needAstrolog(t)
	stock, hostile := linkedDataDir(t, ""), linkedDataDir(t, "-Yt")
	if headerUnder(t, stock) == headerUnder(t, hostile) {
		t.Fatal("a setting in the folder ASTR800 names moves no header: the control cannot see that Astrolog reads it")
	}
	dir := linkedDataDir(t, "")
	onlyASTR800(t, dir)
	before, ok := currentWho()
	if !ok {
		t.Fatal("no key for the environment")
	}
	as := filepath.Join(dir, "astrolog.as")
	b, err := os.ReadFile(as)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(as, append(b, []byte("\n-Yt\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	after, ok := currentWho()
	if !ok {
		t.Fatal("no key for the environment after the edit")
	}
	if before == after {
		t.Error("astrolog.as edited in the folder ASTR800 names left the pool's key as it was")
	}
}
