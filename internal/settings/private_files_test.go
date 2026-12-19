package settings

import (
	"os"
	"path/filepath"
	"testing"
)

// The first setting written over a home with no settings file writes
// settings.toml with that value alone, and both it and its lock file are the
// user's alone (-rw-------). The judge's `file .config/sextile/settings.toml`
// and `settings.lock` lines (decisions 0070, 0133) rest on this test.
func TestTheFirstSettingWrittenIsAPrivateSettingsFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	if err := Set("place.name", "Berlin"); err != nil {
		t.Fatal(err)
	}
	const want = "version = 1\n\n[place]\nname = \"Berlin\"\n"
	if got := string(readFile(t)); got != want {
		t.Fatalf("settings.toml is\n%s\nwant\n%s", got, want)
	}
	for _, rel := range []string{".config/sextile/settings.toml", ".config/sextile/settings.lock"} {
		fi, err := os.Stat(filepath.Join(home, rel))
		if err != nil {
			t.Fatal(err)
		}
		if m := fi.Mode().String(); m != "-rw-------" {
			t.Errorf("%s is %s, want -rw-------", rel, m)
		}
	}
}
