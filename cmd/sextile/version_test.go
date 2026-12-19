package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/cruiserxyz/sextile"
)

// --version prints Sextile's version and the Astrolog it finds, exits 0, and
// touches no folder: nothing is made in the home folder (old version_test.go
// TestVersionFlagPrintsAndExits).
func TestVersionFlagPrintsAndExits(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "sextile")
	if out, err := exec.Command("go", "build", "-ldflags", "-X main.version=v9.8.7", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	home := t.TempDir()
	cmd := exec.Command(bin, "--version")
	cmd.Env = sandboxEnv(home, "XDG_CACHE_HOME=") // the cache folder in home too
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("--version: %v\n%s", err, out)
	}
	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(lines) != 2 || lines[0] != "sextile v9.8.7" || !regexp.MustCompile(`^astrolog( |: )`).MatchString(lines[1]) {
		t.Errorf("--version said %q, want the version line and the Astrolog line", out)
	}
	if ents, _ := os.ReadDir(home); len(ents) != 0 {
		t.Errorf("--version made %d entries in the home folder", len(ents))
	}
}

// The Credits tab's line is read from the LICENSE the program embeds.
func TestTheCopyrightIsTheLicensesLine(t *testing.T) {
	if !regexp.MustCompile(`^Copyright \(c\) \d{4} \S`).MatchString(sextile.Copyright()) {
		t.Errorf("Copyright() = %q, want the LICENSE's copyright line", sextile.Copyright())
	}
}

// --help says what Sextile is and each option in plain words, as a person
// would: no word of the code (a type, "flag", "glyph", a path), exit 0.
func TestHelpIsInPlainWords(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "sextile")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	cmd := exec.Command(bin, "--help")
	cmd.Env = sandboxEnv(t.TempDir())
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("--help: %v\n%s", err, out)
	}
	want := `Sextile shows Astrolog's charts in the terminal.

Use: sextile [options]

Options:
  -accessible
    	draw everything with plain characters, names and numbers in place of signs and bars, and without colour unless --color says always
  -charts-dir folder
    	the folder your chart files are in
  -color when
    	when to use colour: auto (the default), always or never
  -session name
    	start in the session called name, capitals or not; if it cannot be opened, Sextile says so and starts as usual
  -version
    	print Sextile's version and the Astrolog it finds, then stop; Astrolog is asked only for its version
`
	if string(out) != want {
		t.Errorf("--help said\n%s\nwant\n%s", out, want)
	}
	for _, code := range []string{"Usage of", "string", "flag", "glyph", "ASCII", "policy", "(default", "/", "—"} {
		if strings.Contains(string(out), code) {
			t.Errorf("--help holds %q, a word of the code", code)
		}
	}
}
