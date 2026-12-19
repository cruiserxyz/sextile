package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/settings"
	"github.com/cruiserxyz/sextile/internal/store"
)

// sandboxEnv is the environment of a started program whose files all live
// under home, without the launcher's words of the environment the test runs
// in: a .env does not override a variable that is set, even empty.
func sandboxEnv(home string, extra ...string) []string {
	var environ []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "SEXTILE_ORIGINALS_") {
			environ = append(environ, kv)
		}
	}
	environ = append(environ, "HOME="+home, "XDG_DATA_HOME="+filepath.Join(home, "data"), "XDG_CONFIG_HOME="+filepath.Join(home, "config"), "XDG_STATE_HOME="+filepath.Join(home, "state"))
	return append(environ, extra...)
}

// inHome points this test's own store at home, as the started program's
// environment does, so the test reads what the program wrote.
func inHome(t *testing.T, home string) {
	t.Helper()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
}

func buildSextile(t *testing.T, tags ...string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "sextile")
	args := append([]string{"build"}, tags...)
	if out, err := exec.Command("go", append(args, "-o", bin, ".")...).CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

// The launcher's word reaches the position file before the first frame: by
// the time the started program has entered the alternate screen, the file
// holds it; ctrl+c then quits as usual. The order is tied structurally for a
// set word: the same start with the position file's lock held throughout
// cannot record the word, and it then stops with exit 2 having written not
// one byte to the screen, so no frame comes before the recording.
func TestTheLaunchersWordIsRecordedBeforeTheFirstFrame(t *testing.T) {
	bin := buildSextile(t)
	for _, tc := range []struct {
		env  string
		want store.Position
	}{
		{"SEXTILE_ORIGINALS_SET=protected", store.PositionProtected},
		{"SEXTILE_ORIGINALS_SET=allow", store.PositionAllow},
		{"SEXTILE_ORIGINALS_CREATED=1", store.PositionAdd},
	} {
		t.Run(tc.env, func(t *testing.T) {
			home := t.TempDir()
			charts := filepath.Join(home, "charts")
			if err := os.MkdirAll(charts, 0o700); err != nil {
				t.Fatal(err)
			}
			inHome(t, home)
			if strings.HasPrefix(tc.env, "SEXTILE_ORIGINALS_SET=") {
				release := holdPositionLock(t)
				cmd := exec.Command(bin, "--charts-dir", charts)
				cmd.Env = sandboxEnv(home, tc.env)
				var stdout, stderr strings.Builder
				cmd.Stdout, cmd.Stderr = &stdout, &stderr
				err := cmd.Run()
				release()
				if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 2 || stdout.Len() != 0 {
					t.Fatalf("with the word unrecordable: exit %v, screen %q, stderr %q; want exit 2 and nothing on the screen", err, stdout.String(), stderr.String())
				}
			}
			cmd := exec.Command(bin, "--charts-dir", charts)
			cmd.Env = sandboxEnv(home, tc.env)
			in, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			out, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			var stderr strings.Builder
			cmd.Stderr = &stderr
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			const altScreen = "\x1b[?1049h"
			var seen []byte
			buf := make([]byte, 256)
			for !strings.Contains(string(seen), altScreen) {
				n, err := out.Read(buf)
				seen = append(seen, buf[:n]...)
				if err != nil {
					cmd.Process.Kill()
					cmd.Wait()
					t.Fatalf("the program ended before its first frame (%v): %q, stderr %q", err, seen, stderr.String())
				}
			}
			r := store.ReadPosition(charts)
			in.Write([]byte{3}) // ctrl+c
			go io.Copy(io.Discard, out)
			if err := cmd.Wait(); err != nil {
				t.Errorf("the program ended with %v, stderr %q", err, stderr.String())
			}
			if r.Stored != tc.want {
				t.Errorf("at the first frame the position file said %+v, want %s", r, tc.want)
			}
		})
	}
}

// holdPositionLock takes the position file's lock as another window writing
// it would, and returns the release.
func holdPositionLock(t *testing.T) func() {
	t.Helper()
	path := store.PositionFile() + ".lock"
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	release := func() { once.Do(func() { f.Close() }) }
	t.Cleanup(release)
	return release
}

// A word that cannot be recorded stops the start with the old program's
// lines and exit 2, before any frame; another window holding the folder
// stops it with its own two lines.
func TestALaunchersWordThatCannotBeRecordedStopsTheStart(t *testing.T) {
	bin := buildSextile(t)
	for _, tc := range []struct {
		name string
		hold bool
		says string
	}{
		{"an unknown word", false, "Sextile can't start: The charts folder could not be set to open: \"open\" is not a position.\n"},
		{"another window holds the folder", true, "Sextile can't start: Another Sextile window is open on this charts folder.\nClose it, then start Sextile again.\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			charts := filepath.Join(home, "charts")
			if err := os.MkdirAll(charts, 0o700); err != nil {
				t.Fatal(err)
			}
			inHome(t, home)
			word := "open"
			if tc.hold {
				word = "protected"
				lock := store.BackupDir(charts) + ".writer.lock"
				if err := os.MkdirAll(filepath.Dir(lock), 0o700); err != nil {
					t.Fatal(err)
				}
				f, err := os.OpenFile(lock, os.O_RDWR|os.O_CREATE, 0o600)
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command(bin, "--charts-dir", charts)
			cmd.Env = sandboxEnv(home, "SEXTILE_ORIGINALS_SET="+word)
			var stdout, stderr strings.Builder
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			err := cmd.Run()
			if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 2 {
				t.Fatalf("exit %v, want 2; stderr %q", err, stderr.String())
			}
			if tc.hold && stderr.String() != tc.says || !tc.hold && !strings.HasPrefix(stderr.String(), tc.says) {
				t.Errorf("stderr %q, want %q", stderr.String(), tc.says)
			}
			if stdout.Len() != 0 {
				t.Errorf("a frame was drawn: %q", stdout.String())
			}
			if store.ReadPosition(charts).HasLine {
				t.Error("a line was written")
			}
		})
	}
}

// The launcher's word counts when a dev .env sets it, as when the
// environment does: the environment is loaded before it is read.
func TestTheEnvironmentIsLoadedFirst(t *testing.T) {
	bin := buildSextile(t, "-tags", "dev")
	root := t.TempDir() // a dev build reads the .env beside the nearest go.mod
	for name, text := range map[string]string{"go.mod": "module x\n", ".env": "SEXTILE_ORIGINALS_SET=protected\n"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	home := t.TempDir()
	charts := filepath.Join(home, "charts")
	if err := os.MkdirAll(charts, 0o700); err != nil {
		t.Fatal(err)
	}
	inHome(t, home)
	cmd := exec.Command(bin, "--charts-dir", charts)
	cmd.Dir = root
	cmd.Env = sandboxEnv(home)
	out, _ := cmd.CombinedOutput() // no terminal: the screen cannot start, the word is in by then
	if r := store.ReadPosition(charts); r.Stored != store.PositionProtected {
		t.Errorf("a .env naming the launcher's word: position %+v, want protected (%q)", r, out)
	}
}

// The launcher's word, as the old program took it (play c4607bad
// cmd/sextile/originals_start_test.go): a SET word replaces every earlier
// line; CREATED counts only as "1", and a CREATED folder that cannot be
// recorded stays at ask and starts.
func TestLauncherWordIsRecordedAtStart(t *testing.T) {
	sandbox := func(t *testing.T) string {
		root := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
		t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
		t.Setenv("SEXTILE_ORIGINALS_SET", "")
		t.Setenv("SEXTILE_ORIGINALS_CREATED", "")
		dir := filepath.Join(root, "charts")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	for _, w := range []string{"protected", "ask", "add", "allow"} {
		t.Run("set "+w, func(t *testing.T) {
			dir := sandbox(t)
			t.Setenv("SEXTILE_ORIGINALS_SET", w)
			if err := recordLauncherWord(dir); err != nil {
				t.Fatal(err)
			}
			if r := store.ReadPosition(dir); r.Stored != store.Position(w) {
				t.Errorf("%+v, want %s", r, w)
			}
		})
	}
	t.Run("set replaces every earlier line", func(t *testing.T) {
		dir := sandbox(t)
		id, _ := filepath.EvalSymlinks(dir)
		if err := os.MkdirAll(filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "sextile"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(store.PositionFile(), []byte(id+"=ask\n/x=allow\n"+id+"=add\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("SEXTILE_ORIGINALS_SET", "protected")
		if err := recordLauncherWord(dir); err != nil {
			t.Fatal(err)
		}
		if r := store.ReadPosition(dir); r.Stored != store.PositionProtected || r.Fault != "" {
			t.Errorf("%+v, want one protected line", r)
		}
	})
	for v, want := range map[string]bool{"1": true, "0": false, "yes": false} {
		t.Run("created "+v, func(t *testing.T) {
			dir := sandbox(t)
			t.Setenv("SEXTILE_ORIGINALS_CREATED", v)
			if err := recordLauncherWord(dir); err != nil {
				t.Fatal(err)
			}
			if r := store.ReadPosition(dir); r.Stored == store.PositionAdd != want || !want && r.HasLine {
				t.Errorf("%+v, want add %v", r, want)
			}
		})
	}
	t.Run("created, the line cannot be written", func(t *testing.T) {
		dir := sandbox(t)
		if err := os.MkdirAll(os.Getenv("XDG_CONFIG_HOME"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "sextile"), []byte("a file where the folder goes"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("SEXTILE_ORIGINALS_CREATED", "1")
		if err := recordLauncherWord(dir); err != nil {
			t.Errorf("a created folder that cannot be recorded stopped the launch: %v", err)
		}
		if r := store.ReadPosition(dir); r.Effective != store.PositionAsk {
			t.Errorf("%+v, want ask", r)
		}
	})
}

// buildSextileLDFlags builds the program into a temporary folder; ldflags may set a
// fault seam, as the store's process tests do.
func buildSextileLDFlags(t *testing.T, ldflags string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "sextile")
	args := []string{"build", "-o", bin}
	if ldflags != "" {
		args = append(args, "-ldflags", ldflags)
	}
	if out, err := exec.Command("go", append(args, ".")...).CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

// home is one user's folders for a fresh process: the config folder, the
// charts folder, and a stand-in for Astrolog that only notes it was called
// and fails, so the start is refused.
type home struct {
	dir, config, charts, mark, fake string
}

func newHome(t *testing.T) home {
	t.Helper()
	dir := t.TempDir()
	h := home{dir: dir, config: filepath.Join(dir, "config", "sextile"), charts: filepath.Join(dir, "charts"), mark: filepath.Join(t.TempDir(), "astrolog-called"), fake: t.TempDir()}
	if err := os.WriteFile(filepath.Join(h.fake, "astrolog"), []byte("#!/bin/sh\necho called >> \"$FAKE_MARK\"\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return h
}

func (h home) write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// start runs the program once in h, and returns its exit and output.
func (h home) start(t *testing.T, bin string) (int, string) {
	t.Helper()
	cmd := h.command(bin)
	out, err := cmd.CombinedOutput()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return code, string(out)
}

func (h home) command(bin string) *exec.Cmd {
	cmd := exec.Command(bin, "--charts-dir", h.charts)
	cmd.Env = []string{"PATH=" + h.fake, "HOME=" + h.dir, "XDG_CONFIG_HOME=" + filepath.Dir(h.config), "XDG_DATA_HOME=" + filepath.Join(h.dir, "data"), "XDG_STATE_HOME=" + filepath.Join(h.dir, "state"), "FAKE_MARK=" + h.mark, "TERM=dumb"}
	cmd.Stdin = strings.NewReader("")
	return cmd
}

// placed is a settings file with a home city, so that a start casts Now there
// and asks for none.
const placed = "version = 1\n\n[place]\nlatitude = 52.37\nlongitude = 4.89\nzone = \"Europe/Amsterdam\"\n"

// startsNow runs the program in h with the real Astrolog, which notes its
// calls, and types q once Now is cast: the run is an ordinary one, begun and
// ended. h's settings file is placed.
func (h home) startsNow(t *testing.T, bin string) {
	t.Helper()
	real, err := exec.LookPath("astrolog")
	if err != nil {
		t.Fatalf("no Astrolog on PATH: %v", err)
	}
	atlas, err := location.AtlasPath()
	if err != nil {
		t.Fatal(err)
	}
	h.write(t, h.mark, "")
	if err := os.WriteFile(filepath.Join(h.fake, "astrolog"), []byte("#!/bin/sh\necho \"$*\" >> \"$FAKE_MARK\"\nexec '"+real+"' \"$@\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	cmd := h.command(bin)
	cmd.Env = append(cmd.Env, "SEXTILE_ATLAS_PATH="+atlas, "PATH="+h.fake+":/usr/bin:/bin")
	cmd.Stdin = nil
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	cast := false
	for i := 0; i < 3000 && !cast; i++ {
		b, _ := os.ReadFile(h.mark)
		cast = strings.Contains(string(b), "-zl 4:53E 52:22N")
		time.Sleep(10 * time.Millisecond)
	}
	if !cast {
		_ = cmd.Process.Kill()
	}
	_, _ = in.Write([]byte("q"))
	_ = in.Close()
	if err := cmd.Wait(); err != nil || !cast || strings.Contains(out.String(), "can't start") {
		t.Errorf("the start after the fault was mended: %v, Now cast %v\n%q", err, cast, out.String())
	}
}

func (h home) called() bool {
	_, err := os.Stat(h.mark)
	return err == nil
}

// tree is every file and folder under dir: its mode, bytes and modification
// time, for "nothing was written".
func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		v := fi.Mode().String() + " " + fi.ModTime().String()
		if fi.Mode().IsRegular() {
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			v += " " + string(b)
		}
		out[p] = v
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// sameTree says, by name, every entry that is new, gone or changed (bytes,
// mode or modification time) between two trees.
func sameTree(t *testing.T, what string, was, now map[string]string) {
	t.Helper()
	for p, v := range was {
		if w, ok := now[p]; !ok {
			t.Errorf("%s removed %s", what, p)
		} else if w != v {
			t.Errorf("%s changed %s", what, p)
		}
	}
	for p := range now {
		if _, ok := was[p]; !ok {
			t.Errorf("%s made %s", what, p)
		}
	}
}

func readBytes(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// oldPreferences is a preferences.yaml of 0.1.4 holding every live key and
// every key with no home.
const oldPreferences = `version: 1
location:
  name: Berlin
  country: DE
  lat: 52.52
  lon: 13.405
  tz: Europe/Berlin
frame:
  houses: Koch
  zodiac: sidereal Lahiri
  node: true
  lilith: natural
  base: natal
house_display: number
display:
  focus_color: 12
  cursor_row_color: "#1f6f6f"
  row_stripe: on
keys:
  leader: ";"
  timeoutlen: 500
clock:
  hours: 12
  dates: day-first
wheel_format: png
window_title: session
experimental:
  enter-stays: on
`

// changedOver is oldPreferences's settings as a settings file, byte for byte.
const changedOver = `version = 1

[place]
name = "Berlin"
country = "DE"
latitude = 52.52
longitude = 13.405
zone = "Europe/Berlin"

[chart]
houses = "Koch"
zodiac = "Lahiri"
nodes = "true"
lilith = "natural"
houses_shown_as = "number"

[clock]
hours = 12
dates = "day-first"

[keys]
leader = ";"

[colours]
focus = 12
cursor_row = "#1f6f6f"

[wheel]
format = "png"
`

// The start, as a fresh process, over a preferences.yaml of 0.1.4: it takes
// nothing from it and leaves it as it was (decision 0133).
func TestAStartTakesNothingFromTheOldPreferences(t *testing.T) {
	bin := buildSextileLDFlags(t, "")

	t.Run("only the old file", func(t *testing.T) {
		h := newHome(t)
		prefs := filepath.Join(h.config, "preferences.yaml")
		h.write(t, prefs, oldPreferences)
		was := tree(t, h.config)
		code, out := h.start(t, bin)
		// the words come once the screen is gone
		_, after, gone := strings.Cut(out, "\x1b[?1049l")
		if code != 1 || !gone || !strings.Contains(after, "Sextile can't start: ") {
			t.Fatalf("exit %d, want 1 and why:\n%q", code, out)
		}
		sameTree(t, "the start", was, tree(t, h.config))
		if !h.called() {
			t.Fatal("the start never asked Astrolog: the stand-in is not in use")
		}
		for _, word := range []string{"Berlin", "preferences", "Koch", "Lahiri"} {
			if strings.Contains(out, word) {
				t.Errorf("the start shows %q from the old file:\n%s", word, out)
			}
		}
	})

	t.Run("both files: the new one wins and neither changes", func(t *testing.T) {
		h := newHome(t)
		prefs, set := filepath.Join(h.config, "preferences.yaml"), filepath.Join(h.config, "settings.toml")
		h.write(t, prefs, oldPreferences)
		mine := "version = 1\n\n[place]\nlatitude = 52.37\nlongitude = 4.89\nzone = \"Europe/Amsterdam\"\n\n[chart]\nhouses = \"Equal\"\n"
		h.write(t, set, mine)
		was := tree(t, h.config)
		// The start casts Now with the real Astrolog, through a stand-in that
		// notes each argv: Now's cast is the one at the new file's place, and
		// its house switch is the new file's Equal (-c 2), not the old
		// file's Koch (-c 1).
		real, err := exec.LookPath("astrolog")
		if err != nil {
			t.Fatalf("no Astrolog on PATH: %v", err)
		}
		if err := os.WriteFile(filepath.Join(h.fake, "astrolog"), []byte("#!/bin/sh\necho \"$@\" >> \"$FAKE_MARK\"\nexec '"+real+"' \"$@\"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		// The start reads the city list: the one this test's machine has,
		// wherever it lies.
		atlas, err := location.AtlasPath()
		if err != nil {
			t.Fatalf("no city list: %v", err)
		}
		cmd := h.command(bin)
		cmd.Env = append(cmd.Env, "SEXTILE_ATLAS_PATH="+atlas)
		cmd.Stdin = nil
		in, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		cmd.Stdout, cmd.Stderr = &out, &out
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		nowCast := ""
		for i := 0; i < 6000 && nowCast == ""; i++ {
			b, _ := os.ReadFile(h.mark)
			for _, line := range strings.Split(string(b), "\n") {
				if strings.Contains(line, "-zl 4:53E 52:22N") {
					nowCast = line
				}
			}
			time.Sleep(10 * time.Millisecond)
		}
		in.Write([]byte("q"))
		in.Close()
		if err := cmd.Wait(); err != nil {
			t.Fatalf("%v\n%s", err, out.String())
		}
		if !strings.Contains(nowCast, " -c 2 ") {
			t.Errorf("Now's cast is not the new file's Equal houses: %q", nowCast)
		}
		now := tree(t, h.config)
		sameTree(t, "the start", map[string]string{prefs: was[prefs], set: was[set]}, map[string]string{prefs: now[prefs], set: now[set]})
	})

	// decision 0078's faults, refused before there is a screen: the words
	// are all the terminal gets, and the file is as it was
	for _, c := range []struct{ fault, text, says string }{
		{"a bad value", "version = 1\n[chart]\nhouses = \"Placidu\"\n", "Placidu is not a house system Sextile knows; Placidus is. Your settings file was not changed.\nCorrect that line, then start Sextile again.\n"},
		{"unreadable", "version = 1\n\n[chart\n", "cannot be read from line 3 on. Your settings file was not changed.\nCorrect that line, then start Sextile again.\n"},
		{"newer", "version = 2\n", "was written by a newer Sextile. Your settings file was not changed.\nStart that Sextile, or move the file somewhere safe and start again with the built-in settings.\n"},
	} {
		t.Run("a file Sextile cannot use: "+c.fault, func(t *testing.T) {
			h := newHome(t)
			set := filepath.Join(h.config, "settings.toml")
			h.write(t, filepath.Join(h.config, "preferences.yaml"), oldPreferences)
			h.write(t, set, c.text)
			was := tree(t, h.dir)
			code, out := h.start(t, bin)
			if code != 1 || !strings.HasPrefix(out, "Sextile can't start: ") || !strings.Contains(out, set) || !strings.HasSuffix(out, c.says) {
				t.Fatalf("exit %d, want 1 and only why:\n%q", code, out)
			}
			if h.called() {
				t.Fatal("Astrolog was called")
			}
			sameTree(t, "the start", was, tree(t, h.dir))
			h.write(t, set, placed)
			h.startsNow(t, bin)
		})
	}
}

// A start refused by its session or by Astrolog, as a fresh process on a home
// that has started before: the words come whole once no screen is up, the
// status is 1, and every file is as it was but the lock a start takes. With the fault mended the
// next start is an ordinary one.
func TestARefusedStartIsSaidOnTheTerminal(t *testing.T) {
	bin := buildSextileLDFlags(t, "")
	real, err := exec.LookPath("astrolog")
	if err != nil {
		t.Fatalf("no Astrolog on PATH: %v", err)
	}
	atlas, err := location.AtlasPath()
	if err != nil {
		t.Fatal(err)
	}
	const mend = "\nTo fix it, either\n  - run Sextile from its Docker image, which builds Astrolog for you, or\n  - install Astrolog 8.00 yourself. This page says how:\n    https://github.com/cruiserxyz/sextile/blob/main/docs/REFERENCE.md#without-docker\nThen start Sextile again.\n"
	// failing answers as Astrolog does, but not the nth call with these
	// switches
	failing := func(switches string, nth int) string {
		return "#!/bin/sh\necho \"$*\" >> \"$FAKE_MARK\"\ncase \"$*\" in *'" + switches + "'*) [ $(grep -c -e '" + switches + "' \"$FAKE_MARK\") -ge " + strconv.Itoa(nth) + " ] && exit 1 ;; esac\nexec '" + real + "' \"$@\"\n"
	}
	for _, c := range []struct {
		name, astrolog, atlas string
		index                 string // the session's index, "" for the one the first start made
		screen                bool   // the refusal comes while the screen is up
		says, ends            string
	}{
		{"a session that cannot be read", failing("-none", 1), atlas, "later: 1\n", false, "The session in ", " cannot be read whole. Your session was not changed.\nMove that folder somewhere safe, then start Sextile again. It starts a new session.\n"},
		{"no Astrolog", "", atlas, "", true, "Astrolog was not found.", mend},
		{"Astrolog fails", "#!/bin/sh\nexit 1\n", atlas, "", true, "Astrolog stopped with an error.", mend},
		{"no atlas", failing("-none", 1), filepath.Join(t.TempDir(), "atlas.as"), "", true, "atlas.as, Astrolog's city list, could not be read.", mend},
		{"no object list", failing("-R1 -HO", 2), atlas, "", true, "Astrolog stopped with an error.", mend},
		{"no aspect table", failing("-HA", 1), atlas, "", true, "Astrolog stopped with an error.", mend},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newHome(t)
			h.write(t, filepath.Join(h.config, "settings.toml"), placed)
			h.start(t, bin) // makes the session's folder
			index := filepath.Join(h.dir, "data", "sextile", "sessions", "s_scratch", "index")
			sound, err := os.ReadFile(index)
			if err != nil {
				t.Fatal(err)
			}
			if c.index != "" {
				h.write(t, index, c.index)
			}
			fake := filepath.Join(h.fake, "astrolog")
			if c.astrolog == "" {
				if err := os.Remove(fake); err != nil {
					t.Fatal(err)
				}
			} else if err := os.WriteFile(fake, []byte(c.astrolog), 0o700); err != nil {
				t.Fatal(err)
			}
			// a folder's time and the lock are every start's; no more may change
			files := func() map[string]string {
				out := tree(t, h.dir)
				for p, v := range out {
					if strings.HasPrefix(v, "d") {
						out[p], _, _ = strings.Cut(v, " ")
					}
				}
				delete(out, filepath.Join(h.dir, "data", "sextile", "sessions", "s_scratch.lock"))
				return out
			}
			was := files()
			cmd := h.command(bin)
			// the stand-in is a script: it needs the shell's own tools
			cmd.Env = append(cmd.Env, "SEXTILE_ATLAS_PATH="+c.atlas, "PATH="+h.fake+":/usr/bin:/bin")
			b, err := cmd.CombinedOutput()
			out, code := string(b), cmd.ProcessState.ExitCode()
			if _, after, up := strings.Cut(out, "\x1b[?1049l"); up != c.screen {
				t.Fatalf("a screen came up: %v, want %v:\n%q", up, c.screen, out)
			} else if up {
				out = after
			}
			out = strings.TrimSuffix(out, "\x1b[23;0t") // the title given back
			_, out, said := strings.Cut(out, "Sextile can't start: ")
			if code != 1 || !said || !strings.HasPrefix(out, c.says) || !strings.HasSuffix(out, c.ends) {
				t.Fatalf("exit %d (%v), want 1 and %q, ending %q:\n%q", code, err, c.says, c.ends, string(b))
			}
			sameTree(t, "the start", was, files())
			h.write(t, index, string(sound))
			h.startsNow(t, bin)
		})
	}
}

// `sextile settings` prints the settings popup's rows (decision 0076), one
// line each, and --defaults the defaults file from the schema; neither
// writes. With no session, the aspects and bodies are the file's or
// Astrolog's own.
func TestTheSettingsCommand(t *testing.T) {
	bin := buildSextileLDFlags(t, "")
	h := newHome(t)
	h.write(t, filepath.Join(h.config, "settings.toml"), changedOver)
	was := tree(t, h.dir)
	run := func(args ...string) string {
		cmd := h.command(bin)
		cmd.Args = append([]string{bin}, args...)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		return string(out)
	}
	if got := run("settings", "--defaults"); got != settings.Defaults() {
		t.Fatalf("--defaults printed\n%s", got)
	}
	want := `Houses shown as  Plain number  your file
Clock  12 hours  your file
Dates  Day first  your file
Houses  Koch  your file
Zodiac  Lahiri  your file
Nodes and Lilith  True Node, natural Lilith  your file
Aspects  Astrolog's own  Astrolog
Bodies  Astrolog's own  Astrolog
Default city  Berlin, DE  your file
Commands key  ;  your file
Focus colour  12  your file
Cursor row colour  #1f6f6f  your file
Wheel shown in  terminal  built in
Wheel image  PNG  built in
Colour  on  built in
Charts folder  ~/data/sextile/charts  built in
`
	if got := run("settings"); got != want {
		t.Fatalf("sextile settings printed\n%s\nwant\n%s", got, want)
	}
	sameTree(t, "sextile settings", was, tree(t, h.dir))
}
