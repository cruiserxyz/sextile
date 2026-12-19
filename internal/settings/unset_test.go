package settings

import (
	"errors"
	"github.com/cruiserxyz/sextile/internal/store"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// unsetWorld is a settings folder holding text as settings.toml.
func unsetWorld(t *testing.T, text string) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	writeFile(t, text)
}

// stamp is the file as it stands: a write publishes by a rename, so the file
// is another one after it even when its bytes and time are the same.
type stamp struct {
	fi os.FileInfo
	at time.Time
}

func stampOf(t *testing.T) stamp {
	t.Helper()
	fi, err := os.Stat(Path())
	if err != nil {
		t.Fatal(err)
	}
	return stamp{fi: fi, at: fi.ModTime()}
}

// unchanged says the file is the one stamped, untouched.
func (s stamp) unchanged(t *testing.T) bool {
	t.Helper()
	now := stampOf(t)
	return os.SameFile(s.fi, now.fi) && s.at.Equal(now.at)
}

// The line of the key goes and no other byte: comments above it, another
// table, a CRLF line, the key mid-table.
func TestUnsetRemovesOnlyThatLine(t *testing.T) {
	const before = "# my settings\nversion = 1\n\n[chart]\nhouses = \"Koch\"\r\n# the bodies I like\nbodies = [\"Sun\", \"Moon\"]\nzodiac = \"tropical\"\n\n[clock]\nhours = 24\n"
	const want = "# my settings\nversion = 1\n\n[chart]\nhouses = \"Koch\"\r\n# the bodies I like\nzodiac = \"tropical\"\n\n[clock]\nhours = 24\n"
	unsetWorld(t, before)
	if err := Unset("chart.bodies"); err != nil {
		t.Fatal(err)
	}
	if got := string(readFile(t)); got != want {
		t.Fatalf("after Unset the file is\n%q\nwant\n%q", got, want)
	}
	if s, _, err := Read(); err != nil || s.Set("chart.bodies") {
		t.Fatalf("the file still sets bodies (%v)", err)
	}
}

// A comment after the value stays, at the line's indent, with its own line
// ending.
func TestUnsetKeepsTheCommentAfterTheValue(t *testing.T) {
	unsetWorld(t, "[chart]\n  bodies = [\"Sun\"]  # mine\r\nhouses = \"Koch\"\n")
	if err := Unset("chart.bodies"); err != nil {
		t.Fatal(err)
	}
	if got, want := string(readFile(t)), "[chart]\n  # mine\r\nhouses = \"Koch\"\n"; got != want {
		t.Fatalf("the file is %q, want %q", got, want)
	}
}

// A last line with no newline goes to the end of the file.
func TestUnsetTheLastLine(t *testing.T) {
	unsetWorld(t, "[chart]\nhouses = \"Koch\"\nbodies = [\"Sun\"]")
	if err := Unset("chart.bodies"); err != nil {
		t.Fatal(err)
	}
	if got, want := string(readFile(t)), "[chart]\nhouses = \"Koch\"\n"; got != want {
		t.Fatalf("the file is %q, want %q", got, want)
	}
}

// A value over several lines, a dotted key and an inline table are a form
// Sextile does not change: ErrForm, the bytes and the time unchanged.
func TestUnsetRefusesAFormItDoesNotChange(t *testing.T) {
	for name, text := range map[string]string{
		"several lines": "[chart]\nbodies = [\n  \"Sun\",\n  \"Moon\",\n]\n",
		"dotted":        "chart.bodies = [\"Sun\"]\n",
		"inline table":  "chart = { bodies = [\"Sun\"] }\n",
	} {
		t.Run(name, func(t *testing.T) {
			unsetWorld(t, text)
			was := stampOf(t)
			if err := Unset("chart.bodies"); !errors.Is(err, ErrForm) {
				t.Fatalf("Unset: %v, want ErrForm", err)
			}
			if got := string(readFile(t)); got != text || !was.unchanged(t) {
				t.Fatalf("a refused unset changed the file: %q", got)
			}
		})
	}
}

// A sibling in a form Sextile does not change does not refuse an unset,
// which touches only its own line; a Set into that table is refused.
func TestUnsetBesideADottedSibling(t *testing.T) {
	const text = "chart.lilith = \"mean\"\n\n[chart]\nbodies = [\"Sun\"]\n"
	unsetWorld(t, text)
	if err := Set("chart.houses", "Koch"); !errors.Is(err, ErrForm) {
		t.Fatalf("fixture: Set beside a dotted sibling: %v, want ErrForm", err)
	}
	if err := Unset("chart.bodies"); err != nil {
		t.Fatal(err)
	}
	if got, want := string(readFile(t)), "chart.lilith = \"mean\"\n\n[chart]\n"; got != want {
		t.Fatalf("the file is %q, want %q", got, want)
	}
}

// An absent key, or no file, is left as it is: nil, nothing written, no
// settings file made. Under a lock held elsewhere it is ErrBusy all the same.
func TestUnsetOfAnAbsentKey(t *testing.T) {
	const text = "[chart]\nhouses = \"Koch\"\n"
	unsetWorld(t, text)
	was := stampOf(t)
	if err := Unset("chart.bodies"); err != nil {
		t.Fatal(err)
	}
	if got := string(readFile(t)); got != text || !was.unchanged(t) {
		t.Fatalf("an absent key changed the file: %q", got)
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := Unset("chart.bodies"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(Path()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("an unset with no file made one: %v", err)
	}
	unsetWorld(t, text)
	tmp := t.TempDir()
	held, stop := filepath.Join(tmp, "held"), filepath.Join(tmp, "stop")
	h := helper(t, "hold", held, stop)
	if err := h.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { os.WriteFile(stop, nil, 0o600); h.Wait() }()
	waitFor(held)
	if err := Unset("chart.bodies"); !errors.Is(err, ErrBusy) {
		t.Fatalf("Unset of an absent key under another's lock: %v, want ErrBusy", err)
	}
}

// An empty table left behind stays, and a Set lands under it.
func TestUnsetLeavesTheTableAndASetLandsUnderIt(t *testing.T) {
	unsetWorld(t, "version = 1\n\n[chart]\nbodies = [\"Sun\"]\n\n[clock]\nhours = 24\n")
	if err := Unset("chart.bodies"); err != nil {
		t.Fatal(err)
	}
	if err := Set("chart.houses", "Koch"); err != nil {
		t.Fatal(err)
	}
	if got, want := string(readFile(t)), "version = 1\n\n[chart]\nhouses = \"Koch\"\n\n[clock]\nhours = 24\n"; got != want {
		t.Fatalf("the file is %q, want %q", got, want)
	}
}

// The writer's crash cases, for Unset: an edit made meanwhile is kept and the
// unset made again on it; a write that keeps meeting edits ends in
// ErrChanging with no temporary file; a stale temporary file is never
// written through.
func TestUnsetOnTheWritersRoad(t *testing.T) {
	t.Run("an edit made meanwhile", func(t *testing.T) {
		unsetWorld(t, "[chart]\nbodies = [\"Sun\"]\n")
		calls := 0
		beforeRename = func() {
			if calls++; calls == 1 {
				if out, err := helper(t, "edit", "# the editor's line\n").CombinedOutput(); err != nil {
					t.Fatalf("editor: %v\n%s", err, out)
				}
			}
		}
		defer func() { beforeRename = func() {} }()
		if err := Unset("chart.bodies"); err != nil {
			t.Fatal(err)
		}
		if got, want := string(readFile(t)), "[chart]\n# the editor's line\n"; got != want || calls != 2 {
			t.Fatalf("after %d attempts the file is %q, want %q", calls, got, want)
		}
	})
	t.Run("always changing", func(t *testing.T) {
		unsetWorld(t, "[chart]\nbodies = [\"Sun\"]\n")
		beforeRename = func() {
			f, err := os.OpenFile(Path(), os.O_APPEND|os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			f.WriteString("# again\n")
			f.Close()
		}
		defer func() { beforeRename = func() {} }()
		if err := Unset("chart.bodies"); !errors.Is(err, ErrChanging) {
			t.Fatalf("Unset: %v, want ErrChanging", err)
		}
		if left := temps(t); len(left) != 0 {
			t.Fatalf("the failed unset left %v", left)
		}
	})
	for _, kind := range []string{"a hard link to settings.toml", "a symlink to preferences.yaml"} {
		t.Run("a stale temporary file, "+kind, func(t *testing.T) {
			unsetWorld(t, "[chart]\nbodies = [\"Sun\"]\nhouses = \"Koch\"\n")
			prefs := store.PreferencesPath()
			const old = "version: 1\n"
			if err := os.WriteFile(prefs, []byte(old), 0o600); err != nil {
				t.Fatal(err)
			}
			before := readFile(t)
			for _, name := range []string{".settings.toml.tmp", ".settings.toml.tmp-1"} {
				stale := filepath.Join(Dir(), name)
				var err error
				if strings.Contains(kind, "hard") {
					err = os.Link(Path(), stale)
				} else {
					err = os.Symlink(prefs, stale)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			var atRename []byte
			beforeRename = func() { atRename = readFile(t) }
			defer func() { beforeRename = func() {} }()
			if err := Unset("chart.bodies"); err != nil {
				t.Fatal(err)
			}
			if string(atRename) != string(before) {
				t.Fatalf("settings.toml was written before the rename: %q", atRename)
			}
			if got := string(readFile(t)); got != "[chart]\nhouses = \"Koch\"\n" {
				t.Fatalf("the file is %q", got)
			}
			if got, err := os.ReadFile(prefs); err != nil || string(got) != old {
				t.Fatalf("preferences.yaml is %q (%v), want %q", got, err, old)
			}
			if left := temps(t); len(left) != 0 {
				t.Fatalf("the stale temporary files stay: %v", left)
			}
		})
	}
	t.Run("killed inside the write", func(t *testing.T) {
		const text = "[chart]\nbodies = [\"Sun\"]\n"
		unsetWorld(t, text)
		tmp := t.TempDir()
		paused, release := filepath.Join(tmp, "paused"), filepath.Join(tmp, "release")
		h := helper(t, "unset-pause", paused, release, "chart.bodies")
		if err := h.Start(); err != nil {
			t.Fatal(err)
		}
		waitFor(paused)
		if _, err := os.Stat(paused); err != nil {
			t.Fatal("the unset never reached its pause")
		}
		h.Process.Kill()
		h.Wait()
		if got := string(readFile(t)); got != text {
			t.Fatalf("a killed unset left the file %q, want it whole", got)
		}
		if err := Unset("chart.bodies"); err != nil {
			t.Fatal(err)
		}
		if got := string(readFile(t)); strings.Contains(got, "bodies") {
			t.Fatalf("the next unset did not land: %q", got)
		}
		if left := temps(t); len(left) != 0 {
			t.Fatalf("the leftover stays: %v", left)
		}
	})
}
