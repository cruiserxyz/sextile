package settings

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/testenv"
)

func TestMain(m *testing.M) { os.Exit(testenv.Run(m.Run)) }

// helperEnv makes the test binary a helper process: the test binary run again,
// doing one thing in its parent's settings folder.
const helperEnv = "SEXTILE_SETTINGS_HELPER"

func helper(t *testing.T, mode string, args ...string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperProcess$", "-test.count=1")
	cmd.Env = append(os.Environ(), helperEnv+"="+mode, helperEnv+"_CONFIG="+os.Getenv("XDG_CONFIG_HOME"), helperEnv+"_ARGS="+strings.Join(args, "\x1f"))
	return cmd
}

// TestHelperProcess is the helper: "pause" writes one key and, inside that
// write (the temporary file made, the file not yet read again), makes its
// paused file and waits for its release file; "unset-pause" does the same
// around an Unset; "try" makes its trying file and
// writes one key; "edit" appends a line to the file as an editor would, with
// no lock; "hold" holds the lock until its stop file appears.
func TestHelperProcess(t *testing.T) {
	mode := os.Getenv(helperEnv)
	if mode == "" {
		t.Skip("run by the tests that start it")
	}
	os.Setenv("XDG_CONFIG_HOME", os.Getenv(helperEnv+"_CONFIG"))
	args := strings.Split(os.Getenv(helperEnv+"_ARGS"), "\x1f")
	switch mode {
	case "pause":
		once := false
		beforeRename = func() {
			if !once {
				once = true
				os.WriteFile(args[0], nil, 0o600)
				waitFor(args[1])
			}
		}
		if err := Set(args[2], args[3]); err != nil {
			t.Fatalf("Set: %v", err)
		}
	case "unset-pause":
		beforeRename = func() {
			os.WriteFile(args[0], nil, 0o600)
			waitFor(args[1])
		}
		if err := Unset(args[2]); err != nil {
			t.Fatalf("Unset: %v", err)
		}
	case "try":
		os.WriteFile(args[0], nil, 0o600)
		if err := Set(args[1], args[2]); err != nil {
			t.Fatalf("Set: %v", err)
		}
	case "edit":
		f, err := os.OpenFile(Path(), os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		f.WriteString(args[0])
		f.Close()
	case "hold":
		unlock, err := lock()
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(args[0], nil, 0o600)
		waitFor(args[1])
		unlock()
	}
}

func waitFor(path string) {
	for range 1000 {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// fixture is a hand-written file: comments, odd spacing, an unknown key and
// an unknown table, which the writer must carry byte for byte.
const fixture = `# my settings
version = 1

[place]
name    =   "Amsterdam"   # where I work
zone = "Europe/Amsterdam"

[chart]
houses = "Placidus"  # Koch some day
# zodiac = "sidereal Lahiri"
mood = "calm"

[clock]
hours = 24

[mine]
anything = [1, 2]
`

func writeFile(t *testing.T, text string) {
	t.Helper()
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(Path(), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// temps are the temporary files of writes in Dir.
func temps(t *testing.T) []string {
	t.Helper()
	left, err := filepath.Glob(filepath.Join(Dir(), tempPattern))
	if err != nil {
		t.Fatal(err)
	}
	return left
}

func readFile(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(Path())
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// After "set one key", the published file equals the file before in every
// byte outside that value's span; a key the file lacks is one line added in
// its table, or its table added at the end.
func TestSetChangesOnlyThatValuesBytes(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	writeFile(t, fixture)
	before := readFile(t)
	if err := Set("chart.houses", "Koch"); err != nil {
		t.Fatal(err)
	}
	after := readFile(t)
	old, new := []byte(`"Placidus"`), []byte(`"Koch"`)
	i := bytes.Index(before, old)
	if !bytes.Equal(after[:i], before[:i]) || !bytes.Equal(after[i:i+len(new)], new) || !bytes.Equal(after[i+len(new):], before[i+len(old):]) {
		t.Fatalf("a byte outside the value changed:\n%s", after)
	}

	before = after
	if err := Set("clock.dates", "day-first"); err != nil {
		t.Fatal(err)
	}
	after = readFile(t)
	added := []byte("dates = \"day-first\"\n")
	j := bytes.Index(after, added)
	if j < 0 || !bytes.Equal(append(append([]byte(nil), after[:j]...), after[j+len(added):]...), before) || !bytes.HasPrefix(after[j-len("hours = 24\n"):], []byte("hours = 24\n")) {
		t.Fatalf("adding a key in its table changed more than its line:\n%s", after)
	}

	before = after
	if err := Set("wheel.format", "png"); err != nil {
		t.Fatal(err)
	}
	after = readFile(t)
	if !bytes.Equal(after, append(append([]byte(nil), before...), "\n[wheel]\nformat = \"png\"\n"...)) {
		t.Fatalf("adding a table changed more than its lines:\n%s", after)
	}
	s, _, err := Read()
	if err != nil {
		t.Fatal(err)
	}
	if hs, set := s.Houses(); !set || hs.StoredName() != "Koch" || !s.DayFirst() || s.WheelFormat() != "png" {
		t.Fatalf("the values written do not read back: %v %v %v %q", hs, set, s.DayFirst(), s.WheelFormat())
	}
}

// A value on several lines, a dotted or quoted key and an inline table are
// refused, and the file keeps its bytes and its modification time.
func TestARefusalWritesNothing(t *testing.T) {
	for name, tc := range map[string]struct{ text, key string }{
		"a value on several lines":  {"version = 1\n[chart]\naspects = [\n  \"Conjunction\",\n]\n", "chart.aspects"},
		"a line ended by backslash": {"version = 1\n[place]\nname = \"\"\"Amster\\\ndam\"\"\"\n", "place.name"},
		"a dotted key":              {"version = 1\nchart.houses = \"Koch\"\n", "chart.houses"},
		"a quoted key":              {"version = 1\n[chart]\n\"houses\" = \"Koch\"\n", "chart.houses"},
		"an inline table":           {"version = 1\nchart = { houses = \"Koch\" }\n", "chart.houses"},
	} {
		text := tc.text
		t.Run(name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			writeFile(t, text)
			past := time.Now().Add(-time.Hour).Truncate(time.Second)
			if err := os.Chtimes(Path(), past, past); err != nil {
				t.Fatal(err)
			}
			value := map[string]string{"chart.houses": "Equal", "chart.aspects": "Opposition", "place.name": "Paris"}[tc.key]
			if err := Set(tc.key, value); !errors.Is(err, ErrForm) {
				t.Fatalf("Set: %v, want ErrForm", err)
			}
			fi, err := os.Stat(Path())
			if err != nil {
				t.Fatal(err)
			}
			if got := readFile(t); string(got) != text || !fi.ModTime().Equal(past) {
				t.Fatalf("the refusal changed the file: %q, mtime %v want %v", got, fi.ModTime(), past)
			}
			if left := temps(t); len(left) != 0 {
				t.Fatalf("the refusal left a temporary file: %v", left)
			}
		})
	}
}

// Two processes write at once, each one key: the second, trying while the
// first is paused inside its write, writes nothing until the first is done,
// and both values land.
func TestTwoProcessesWritingAtOnceBothLand(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	writeFile(t, "version = 1\n")
	tmp := t.TempDir()
	paused, release, trying := filepath.Join(tmp, "paused"), filepath.Join(tmp, "release"), filepath.Join(tmp, "trying")
	a := helper(t, "pause", paused, release, "clock.hours", "12")
	b := helper(t, "try", trying, "clock.dates", "day-first")
	var outA, outB bytes.Buffer
	a.Stdout, a.Stderr, b.Stdout, b.Stderr = &outA, &outA, &outB, &outB
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	defer os.WriteFile(release, nil, 0o600)
	waitFor(paused)
	if _, err := os.Stat(paused); err != nil {
		t.Fatalf("the first writer never reached its pause:\n%s", outA.String())
	}
	if err := b.Start(); err != nil {
		t.Fatal(err)
	}
	waitFor(trying)
	if _, err := os.Stat(trying); err != nil {
		t.Fatalf("the second writer never started its write:\n%s", outB.String())
	}
	time.Sleep(300 * time.Millisecond) // the second writer waits up to lockWait
	if got := string(readFile(t)); got != "version = 1\n" {
		t.Fatalf("the second writer wrote inside the first one's write: %q", got)
	}
	os.WriteFile(release, nil, 0o600)
	if err := a.Wait(); err != nil {
		t.Fatalf("first writer: %v\n%s", err, outA.String())
	}
	if err := b.Wait(); err != nil {
		t.Fatalf("second writer: %v\n%s", err, outB.String())
	}
	s, _, err := Read()
	if err != nil {
		t.Fatal(err)
	}
	if !s.Hours12() || !s.DayFirst() {
		t.Fatalf("a value was lost:\n%s", readFile(t))
	}
}

// An edit made by another process between the read and the rename is kept,
// and the write starts again from it.
func TestAnEditMadeMeanwhileIsKept(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	writeFile(t, "version = 1\n\n[clock]\nhours = 24\n")
	calls := 0
	beforeRename = func() {
		calls++
		if calls == 1 {
			if out, err := helper(t, "edit", "# the editor's line\n").CombinedOutput(); err != nil {
				t.Fatalf("editor: %v\n%s", err, out)
			}
		}
	}
	defer func() { beforeRename = func() {} }()
	if err := Set("clock.hours", "12"); err != nil {
		t.Fatal(err)
	}
	want := "version = 1\n\n[clock]\nhours = 12\n# the editor's line\n"
	if got := string(readFile(t)); got != want || calls != 2 {
		t.Fatalf("after %d attempts the file is %q, want %q", calls, got, want)
	}
}

// A lock another process holds longer than a write waits is ErrBusy, and
// nothing is written.
func TestALockHeldElsewhereIsBusy(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	writeFile(t, "version = 1\n")
	tmp := t.TempDir()
	held, stop := filepath.Join(tmp, "held"), filepath.Join(tmp, "stop")
	h := helper(t, "hold", held, stop)
	if err := h.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { os.WriteFile(stop, nil, 0o600); h.Wait() }()
	waitFor(held)
	if err := Set("clock.hours", "12"); !errors.Is(err, ErrBusy) {
		t.Fatalf("Set under another's lock: %v, want ErrBusy", err)
	}
	if got := string(readFile(t)); got != "version = 1\n" {
		t.Fatalf("written under another's lock: %q", got)
	}
}

// What the reader stops on, and what it only notes.
func TestTheReader(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		fault      Fault
		line       int
		says, why  string
		notes      int
	}{
		{name: "newer", text: "version = 2\n", fault: Newer},
		{name: "does not parse", text: "version = 1\n\n[chart]\nhouses = \"Koch\n", fault: Unreadable, line: 4},
		{name: "a bad house system", text: "version = 1\n[chart]\nhouses = \"Placidu\"\n", fault: BadValue, line: 3, says: `houses = "Placidu"`, why: "Placidu is not a house system Sextile knows; Placidus is"},
		{name: "a bad latitude", text: "[place]\nlatitude = 91\nlongitude = 4\n", fault: BadValue, line: 2, says: "latitude = 91", why: "a latitude is a number from -90 to 90"},
		{name: "a node Astrolog cannot cast", text: "[chart]\nnodes = \"true\"\n", fault: BadValue, line: 2, says: `nodes = "true"`, why: "Astrolog cannot cast the true Node with the mean Lilith"},
		{name: "a line ended by backslash counts", text: "version = 1\n[place]\nname = \"\"\"Amster\\\ndam\"\"\"\nzone = \"Nowhere/Never\"\n", fault: BadValue, line: 5, says: `zone = "Nowhere/Never"`, why: "Nowhere/Never is not a time zone Sextile knows"},
		{name: "[[chart]]", text: "version = 1\n[[chart]]\nhouses = \"Placidu\"\n", fault: BadValue, line: 2, says: "[[chart]]", why: "Sextile needs [chart] as one table"},
		{name: "chart as a value", text: "version = 1\nchart = 1\n", fault: BadValue, line: 2, says: "chart = 1", why: "Sextile needs [chart] as one table"},
		{name: "coordinates without a zone", text: "[place]\nlatitude = 52.37\nlongitude = 4.89\n", fault: BadValue, line: 2, says: "latitude = 52.37", why: "Sextile needs the time zone beside it"},
		{name: "an escaped quoted key", text: "version = 1\n[chart]\n\"house\\u0073\" = \"Placidu\"\n", fault: BadValue, line: 3, says: `"house\u0073" = "Placidu"`, why: "Placidu is not a house system Sextile knows; Placidus is"},
		{name: "a bad clock", text: "[clock]\nhours = 13\n", notes: 1},
		{name: "[[clock]]", text: "[[clock]]\nhours = 12\n", notes: 1},
		{name: "an unknown key", text: "[clock]\nseconds = true\n[chart]\nmood = 1\n", notes: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			writeFile(t, tc.text)
			s, present, err := Read()
			if !present {
				t.Fatal("the file was not found")
			}
			if tc.fault == 0 {
				if err != nil || len(s.Notes) != tc.notes {
					t.Fatalf("err %v, notes %q; want %d notes", err, s.Notes, tc.notes)
				}
				if s.Hours12() {
					t.Fatal("a bad clock did not take its default")
				}
				return
			}
			var fe *FileError
			if !errors.As(err, &fe) || fe.Fault != tc.fault || fe.Line != tc.line || fe.Text != tc.says || fe.Why != tc.why || fe.Path != Path() {
				t.Fatalf("err %#v, want fault %d line %d %q %q", err, tc.fault, tc.line, tc.says, tc.why)
			}
		})
	}
}

// `sextile settings` and --defaults come from the schema: the defaults file
// reads back with no note, holds every key, and its rows are the built-in
// values.
func TestTheDefaultsAgreeWithTheSchema(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("NO_COLOR", "")
	t.Setenv("SEXTILE_COLOR", "")
	writeFile(t, Defaults())
	s, _, err := Read()
	if err != nil || len(s.Notes) != 0 {
		t.Fatalf("the defaults file: %v %q", err, s.Notes)
	}
	builtIn := Settings{}.Rows(Flags{}, InForce{})
	fromFile := s.Rows(Flags{}, InForce{})
	if len(builtIn) != len(fromFile) {
		t.Fatalf("%d rows built in, %d from the defaults file", len(builtIn), len(fromFile))
	}
	for i, r := range fromFile {
		if r.Value != builtIn[i].Value {
			t.Errorf("%s: the defaults file says %q, built in %q", r.Words, r.Value, builtIn[i].Value)
		}
	}
	for _, k := range Schema {
		if k.Name != "*" && !strings.Contains(Defaults(), "\n"+k.Name+" = ") && !strings.Contains(Defaults(), "# "+k.Name+" = ") {
			t.Errorf("the defaults file does not show %s", k.Path())
		}
	}
}

// A sign wider than the Aspects panel's three cells takes the built-in mark.
func TestASignWiderThanThreeCellsIsNotUsed(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(Path(), []byte("version = 1\n[symbols.aspects]\nQuintile = \"Quin\"\nSextile = \"S6\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, _, err := Read()
	if err != nil {
		t.Fatal(err)
	}
	signs := s.AspectSigns()
	if _, ok := signs["Quintile"]; ok || signs["Sextile"] != "S6" {
		t.Fatalf("signs: %v", signs)
	}
}

// A temporary file a stopped write left, a hard link to settings.toml or a
// symlink to preferences.yaml, under the old fixed name or a name of the
// pattern, is never written through: settings.toml is not touched before the
// rename, after it only the value changed, and preferences.yaml keeps every
// byte. The writer removes the leftovers of its own pattern.
func TestAStaleTemporaryFileIsNeverWrittenThrough(t *testing.T) {
	for _, kind := range []string{"a hard link to settings.toml", "a symlink to preferences.yaml"} {
		t.Run(kind, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			writeFile(t, fixture)
			prefs := store.PreferencesPath()
			const old = "version: 1\nkeys:\n  leader: \";\"\n"
			if err := os.WriteFile(prefs, []byte(old), 0o600); err != nil {
				t.Fatal(err)
			}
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
			before := readFile(t)
			var atRename []byte
			beforeRename = func() { atRename = readFile(t) }
			defer func() { beforeRename = func() {} }()
			if err := Set("chart.houses", "Koch"); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(atRename, before) {
				t.Fatalf("settings.toml was written before the rename:\n%s", atRename)
			}
			if want := bytes.Replace(before, []byte(`"Placidus"`), []byte(`"Koch"`), 1); !bytes.Equal(readFile(t), want) {
				t.Fatalf("settings.toml is\n%s\nwant\n%s", readFile(t), want)
			}
			if got, err := os.ReadFile(prefs); err != nil || string(got) != old {
				t.Fatalf("preferences.yaml is %q (%v), want %q", got, err, old)
			}
			if left := temps(t); len(left) != 0 {
				t.Fatalf("the stale temporary files stay: %v", left)
			}
		})
	}
}

// A write that ends in ErrChanging leaves no temporary file.
func TestAFailedWriteLeavesNoTemporaryFile(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	writeFile(t, "version = 1\n\n[clock]\nhours = 24\n")
	beforeRename = func() {
		f, err := os.OpenFile(Path(), os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		f.WriteString("# the editor again\n")
		f.Close()
	}
	defer func() { beforeRename = func() {} }()
	if err := Set("clock.hours", "12"); !errors.Is(err, ErrChanging) {
		t.Fatalf("Set: %v, want ErrChanging", err)
	}
	if left := temps(t); len(left) != 0 {
		t.Fatalf("the failed write left %v", left)
	}
}

// The leader is one key that types a character, not q: q and a control key
// (tab, Esc, Enter, Delete) keep the comma, in the file with a note.
func TestTheLeaderQKeepsTheComma(t *testing.T) {
	for _, lit := range []string{`"q"`, `"\t"`, `"\u001b"`, `"\n"`, `"\u007f"`} {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		writeFile(t, "version = 1\n[keys]\nleader = "+lit+"\n")
		s, _, err := Read()
		if err != nil || s.Leader() != "," || len(s.Notes) != 1 {
			t.Fatalf("leader = %s: %v, leader %q, notes %q", lit, err, s.Leader(), s.Notes)
		}
	}
}

// A table named "symbols.aspects" in quotes is not [symbols.aspects]: its key
// is one Sextile does not know, with its note, and never overrides the sign
// Set writes.
func TestAQuotedDottedTableIsNotTheSchemasTable(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	writeFile(t, "version = 1\n[\"symbols.aspects\"]\nQuintile = \"OLD\"\n")
	if err := Set("symbols.aspects.Quintile", "Q5"); err != nil {
		t.Fatal(err)
	}
	s, _, err := Read()
	if err != nil {
		t.Fatal(err)
	}
	if got := s.AspectSigns()["Quintile"]; got != "Q5" {
		t.Fatalf("the sign is %q, want Q5:\n%s", got, readFile(t))
	}
	if len(s.Notes) != 1 || !strings.Contains(s.Notes[0], `line 3 says Quintile = "OLD", a setting Sextile does not know`) {
		t.Fatalf("notes %q", s.Notes)
	}
}

// The rows in their groups, words, values and origins (decisions 0076, 0086):
// a known file, the file's aspects counted, the charts folder from a flag.
func TestTheRowsAreTheSettingsPopups(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("NO_COLOR", "")
	t.Setenv("SEXTILE_COLOR", "")
	t.Setenv("SEXTILE_CHARTS_DIR", "")
	writeFile(t, "version = 1\n[place]\nname = \"Berlin\"\ncountry = \"DE\"\nzone = \"Europe/Berlin\"\n[chart]\naspects = [\"Conjunction\"]\n[clock]\ndates = \"month-first\"\n[symbols.aspects]\nQuintile = \"Q\"\n")
	s, _, err := Read()
	if err != nil {
		t.Fatal(err)
	}
	got := s.Rows(Flags{ChartsDir: filepath.Join(home, "charts")}, InForce{Aspects: Ticks{Chosen: 9, Of: 18}})
	want := []Row{
		{GroupChangedHere, "chart.houses_shown_as", "Houses shown as", "Angularity at a glance", "built in"},
		{GroupChangedHere, "clock.hours", "Clock", "24 hours", "built in"},
		{GroupChangedHere, "clock.dates", "Dates", "Month first", "your file"},
		{GroupChangedHere, "chart.houses", "Houses", "Whole Sign", "built in"},
		{GroupChangedHere, "chart.zodiac", "Zodiac", "Tropical", "built in"},
		{GroupChangedHere, "chart.nodes", "Nodes and Lilith", "Mean Node, mean Lilith", "built in"},
		{GroupChangedHere, "chart.aspects", "Aspects", "9 of 18 chosen", "your file"},
		{GroupChangedHere, "chart.bodies", "Bodies", "Astrolog's own", "Astrolog"},
		{GroupChangedHere, "place.name", "Default city", "Berlin, DE", "your file"},
		{GroupChangedHere, "keys.leader", "Commands key", ",", "built in"},
		{GroupChangedHere, "colours.focus", "Focus colour", "10", "built in"},
		{GroupChangedHere, "colours.cursor_row", "Cursor row colour", "4", "built in"},
		{GroupInFile, "wheel.shown", "Wheel shown in", "terminal", "built in"},
		{GroupInFile, "wheel.format", "Wheel image", "PNG", "built in"},
		{GroupInFile, "symbols.aspects.Quintile", "Sign for Quintile", "Q", "your file"},
		{GroupAtStart, "", "Colour", "on", "built in"},
		{GroupAtStart, "", "Charts folder", "~/charts", "a flag"},
	}
	if len(got) != len(want) {
		t.Fatalf("%d rows, want %d:\n%+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d: %+v, want %+v", i, got[i], want[i])
		}
	}
	for _, g := range []string{GroupChangedHere, GroupInFile, GroupAtStart} {
		if !strings.Contains("Changed here|Changed in your file|Set when Sextile starts", g) {
			t.Errorf("group %q is not 0076's", g)
		}
	}
}

// The values' other words (decision 0076): 12 hours, day first, the file's
// aspects counted, bodies the file names, every form of "Houses shown as",
// and colour off by the environment, a flag or --accessible.
func TestTheRowsOtherWords(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("NO_COLOR", "")
	t.Setenv("SEXTILE_COLOR", "")
	writeFile(t, "version = 1\n[chart]\nhouses_shown_as = \"marked\"\naspects = [\"Conjunction\"]\nbodies = [\"Sun\", \"Moon\"]\n[clock]\nhours = 12\ndates = \"day-first\"\n")
	s, _, err := Read()
	if err != nil {
		t.Fatal(err)
	}
	rows := s.Rows(Flags{}, InForce{Aspects: Ticks{Chosen: 1, Of: 18}})
	byWords := map[string]Row{}
	for _, r := range rows {
		byWords[r.Words] = r
	}
	for words, want := range map[string][2]string{
		"Houses shown as": {"Number + angularity", "your file"},
		"Clock":           {"12 hours", "your file"},
		"Dates":           {"Day first", "your file"},
		"Aspects":         {"1 of 18 chosen", "your file"},
		"Bodies":          {"Sun, Moon", "your file"},
		"Default city":    {"none", "built in"},
	} {
		if r := byWords[words]; r.Value != want[0] || r.Origin != want[1] {
			t.Errorf("%s: %q %q, want %q %q", words, r.Value, r.Origin, want[0], want[1])
		}
	}
	for form, words := range HouseFormWords {
		if !slices.Contains(HouseForms, form) || words == "" {
			t.Errorf("form %q has no place in HouseForms", form)
		}
	}
	if len(HouseFormWords) != len(HouseForms) {
		t.Errorf("%d words for %d forms", len(HouseFormWords), len(HouseForms))
	}
	for _, tc := range []struct {
		noColor, env string
		flags        Flags
		value, from  string
	}{
		{noColor: "1", flags: Flags{Color: "always"}, value: "off", from: "the environment"},
		{flags: Flags{Color: "never"}, value: "off", from: "a flag"},
		{env: "never", value: "off", from: "the environment"},
		{env: "never", flags: Flags{Color: "always"}, value: "on", from: "a flag"},
		{flags: Flags{Accessible: true}, value: "off", from: "a flag"},
		{flags: Flags{Accessible: true, Color: "always"}, value: "on", from: "a flag"},
		{flags: Flags{Color: "purple"}, value: "on", from: "built in"},
	} {
		t.Setenv("NO_COLOR", tc.noColor)
		t.Setenv("SEXTILE_COLOR", tc.env)
		r := colourRow(tc.flags)
		if r.Value != tc.value || r.Origin != tc.from {
			t.Errorf("%+v: %q %q, want %q %q", tc, r.Value, r.Origin, tc.value, tc.from)
		}
	}
}

// SetAll changes the bytes of the values it edits and adds the lines of keys
// the file lacks; every other byte stays, and the latitude and longitude go in
// together though a file with one alone is refused.
func TestSetAllChangesOnlyTheValuesItEdits(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	writeFile(t, fixture)
	before := readFile(t)
	err := SetAll([][2]string{{"place.name", "Paris"}, {"place.latitude", "48.85"}, {"place.longitude", "2.35"}, {"chart.houses", "Koch"}})
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(string(before), `"Amsterdam"`, `"Paris"`, 1)
	want = strings.Replace(want, "zone = \"Europe/Amsterdam\"\n", "zone = \"Europe/Amsterdam\"\nlatitude = 48.85\nlongitude = 2.35\n", 1)
	want = strings.Replace(want, `"Placidus"`, `"Koch"`, 1)
	if got := string(readFile(t)); got != want {
		t.Fatalf("SetAll changed more than its values:\n%s\nwant:\n%s", got, want)
	}
	if left := temps(t); len(left) != 0 {
		t.Fatalf("a temporary file is left: %v", left)
	}
}

// A key the file's form refuses, the last of several, writes none of them:
// the file keeps every byte and its modification time.
func TestSetAllRefusalOfTheLastKeyWritesNothing(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	text := "version = 1\n[chart]\nhouses = \"Placidus\"\naspects = [\n  \"Conjunction\",\n]\n"
	writeFile(t, text)
	past := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(Path(), past, past); err != nil {
		t.Fatal(err)
	}
	err := SetAll([][2]string{{"chart.houses", "Koch"}, {"place.name", "Paris"}, {"chart.aspects", "Opposition"}})
	if !errors.Is(err, ErrForm) {
		t.Fatalf("SetAll: %v, want ErrForm", err)
	}
	fi, err := os.Stat(Path())
	if err != nil {
		t.Fatal(err)
	}
	if got := readFile(t); string(got) != text || !fi.ModTime().Equal(past) {
		t.Fatalf("the refusal changed the file: %q, mtime %v want %v", got, fi.ModTime(), past)
	}
	if left := temps(t); len(left) != 0 {
		t.Fatalf("the refusal left a temporary file: %v", left)
	}
}

// A value Sextile cannot use, the last of several, writes none of them and
// creates no file.
func TestSetAllRefusalOfAValueCreatesNoFile(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := SetAll([][2]string{{"place.name", "Paris"}, {"place.latitude", "north"}}); err == nil {
		t.Fatal("SetAll took a latitude that is no number")
	}
	if _, err := os.Stat(Path()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a file was made: %v", err)
	}
}

// The wheel's rows say what is in force (the-wheel-image.md): the launcher's
// way wins over the file's and says so, and the terminal way shows a PNG
// whatever the file's format.
func TestTheWheelRowsSayWhatIsInForce(t *testing.T) {
	for _, c := range []struct {
		name, file, env string
		want            [2][2]string
	}{
		{"nothing set", "", "", [2][2]string{{"terminal", "built in"}, {"PNG", "built in"}}},
		{"the file", "[wheel]\nshown = \"browser\"\nformat = \"png\"\n", "", [2][2]string{{"browser", "your file"}, {"PNG", "your file"}}},
		{"the file, SVG", "[wheel]\nshown = \"address\"\n", "", [2][2]string{{"address", "your file"}, {"SVG", "built in"}}},
		{"the launcher", "[wheel]\nshown = \"terminal\"\n", "address", [2][2]string{{"address", "the environment"}, {"SVG", "built in"}}},
		{"the launcher, a word of its own", "[wheel]\nshown = \"browser\"\n", "wat", [2][2]string{{"wat", "the environment"}, {"SVG", "built in"}}},
		{"the launcher, terminal", "[wheel]\nshown = \"browser\"\nformat = \"svg\"\n", "terminal", [2][2]string{{"terminal", "the environment"}, {"PNG", "the environment"}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
			writeFile(t, "version = 1\n"+c.file)
			s, _, err := Read()
			if err != nil {
				t.Fatal(err)
			}
			var got [2][2]string
			for _, r := range s.Rows(Flags{WheelWay: c.env}, InForce{}) {
				switch r.Key {
				case "wheel.shown":
					got[0] = [2]string{r.Value, r.Origin}
				case "wheel.format":
					got[1] = [2]string{r.Value, r.Origin}
				}
			}
			if got != c.want {
				t.Errorf("rows %v, want %v", got, c.want)
			}
		})
	}
}

// A name Sextile does not know is named with the nearest it takes, from the
// same names the check reads; a name near none is named alone.
func TestAnUnknownNameIsToldWithTheNearestKnown(t *testing.T) {
	for _, c := range []struct{ key, says, want string }{
		{"chart.houses", "Placidu", "Placidu is not a house system Sextile knows; Placidus is"},
		{"chart.houses", "Elephant", "Elephant is not a house system Sextile knows"},
		{"chart.houses", " ", "the name is empty"},
		{"chart.zodiac", "Lahari", "Lahari is not a zodiac Sextile knows; Lahiri is"},
		{"chart.nodes", "maen", "maen is not a form of the Node Sextile knows"},
		{"chart.nodes", "meen", "meen is not a form of the Node Sextile knows; mean is"},
		{"chart.lilith", "True", "True is not a form of Lilith Sextile knows; true is"},
		{"chart.houses_shown_as", "quadrant", "quadrant is not a way of showing houses Sextile knows; quadrants is"},
		{"place.zone", "Europe/Amsterdm", "Europe/Amsterdm is not a time zone Sextile knows"},
	} {
		k, ok := lookup(strings.Split(c.key, "."))
		if !ok {
			t.Fatalf("no key %s", c.key)
		}
		got := k.check(c.says)
		if got != c.want {
			t.Errorf("%s = %q: %q, want %q", c.key, c.says, got, c.want)
		}
		if _, near, ok := strings.Cut(got, "; "); ok && k.check(strings.TrimSuffix(near, " is")) != "" {
			t.Errorf("%s = %q: the name it gives, %q, is not one it takes", c.key, c.says, near)
		}
	}
}
