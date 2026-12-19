package astrolog

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fakeLoop is a stand-in Astrolog: it writes a settings dump for -od, answers
// a spawn with one fixed chart, and in -Q0 frames that chart between the
// line's two tokens as Astrolog does, banner and prompt included. From its
// second line on, FAKE_POOL_MODE makes it break one rule of that framing, so
// each guard of the instance is seen to fire by its own words.
const fakeLoop = `#!/usr/bin/env python3
import os, re, sys, time
mode = os.environ.get("FAKE_POOL_MODE", "")
args = sys.argv[1:]
if "-od" in args:
    # the real dump's shape where the pool reads it: the chart of now, and
    # the transit restrictions with their four lines named -YR
    open(args[args.index("-od") + 1], "w").write(
        "@AD800\n-n\n; DEFAULT TRANSIT RESTRICTIONS:\n\n-YRT 0 10 1\n"
        "-YR 52 78 1\n-YR 79 83 1\n-YR 84 108 1\n-YR 109 133 1\n\n-YR0 0 0\n")
    sys.exit(0)
if "-Q0" not in args:
    if "-~d" in args and args[args.index("-~d") + 1] == "0":
        pass  # the start's aspect probe: its filter that never holds
    elif "VARY" in args:
        sys.stdout.write(str(time.time_ns()) + "\n")
    else:
        sys.stdout.write("chart\n")
    sys.exit(0)
banner = "** Astrolog version 8.00 fake **\nEnter all parameter options below.\n"
prompt = "Input command line > "
out = sys.stdout
out.write(banner); out.flush()
n = 0
while True:
    # Astrolog's prompt comes out only when it reads the line
    line = sys.stdin.readline()
    if not line:
        break
    out.write(("junk" if (n >= 1 and mode == "between") else "") + prompt)
    n += 1
    if n == 2 and mode == "close-stderr":
        os.close(2)
    begin = re.match(r"-YYt '([^']+)'", line).group(1)
    end = re.search(r"\"-YYt '([^']+)'\"", line).group(1)
    answer = "chart\n"
    late = n >= 2 and mode
    if mode == "probe-differs" or "DIFFER" in line:
        answer = "other\n"
    if late == "two-begins":
        answer = "chart\n" + begin + "\n"
    if late == "slow":
        time.sleep(5)
    if late == "no-end":
        out.write("\n" + begin + answer); out.flush()
        time.sleep(30)
        continue
    out.write("\n" + begin + answer + end)
    if late == "after-end" or "BREAK" in line:
        out.write("rest of the answer\n")
    out.write("\n\n" + banner)
    if late == "after-banner":
        out.write("rest after the banner\n")
    out.flush()
    if late == "late-stderr":
        time.sleep(0.3)
        sys.stderr.write("a late warning\n"); sys.stderr.flush()
`

func useFakeLoop(t *testing.T, mode string) {
	t.Helper()
	if _, err := exec.LookPath("stdbuf"); err != nil {
		t.Skip("stdbuf not on PATH")
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not on PATH")
	}
	p := filepath.Join(t.TempDir(), "astrolog")
	if err := os.WriteFile(p, []byte(fakeLoop), 0o755); err != nil {
		t.Fatal(err)
	}
	old := binary
	binary = p
	t.Cleanup(func() { binary = old })
	t.Setenv("FAKE_POOL_MODE", mode)
}

var fakeQuestion = []string{"-qa", "1", "1", "2000", "12:00", "0", "0E", "0N", "-v"}

// Each guard discards the instance, and says which it was.
func TestEachGuardFiresByName(t *testing.T) {
	for _, tc := range []struct{ mode, says string }{
		{"after-end", "output after the end marker"},
		{"two-begins", "no begin marker"},
		{"between", "output between answers"},
		{"no-end", "no end marker"},
		{"after-banner", "output after the banner"},
		{"close-stderr", "stderr"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			useFakeLoop(t, tc.mode)
			in, err := startInstance(context.Background(), 5*time.Second)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(in.kill)
			_, _, err = in.ask(context.Background(), fakeQuestion, time.Second)
			if !errors.Is(err, errInstanceGone) || !strings.Contains(err.Error(), tc.says) {
				t.Fatalf("%v, want the instance discarded for %q", err, tc.says)
			}
		})
	}
}

// A warning that comes after its answer was returned is caught at the next
// question, and the instance is discarded.
func TestALateWarningDiscardsTheInstance(t *testing.T) {
	useFakeLoop(t, "late-stderr")
	in, err := startInstance(context.Background(), 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(in.kill)
	if _, _, err := in.ask(context.Background(), fakeQuestion, time.Second); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	_, _, err = in.ask(context.Background(), fakeQuestion, time.Second)
	if !errors.Is(err, errInstanceGone) || !strings.Contains(err.Error(), "a warning after the last answer") {
		t.Fatalf("%v, want the instance discarded for the late warning", err)
	}
}

// A probe answered unlike a spawn starts no instance, and leaves no folder and
// no process.
func TestAProbeUnlikeASpawnStartsNothing(t *testing.T) {
	useFakeLoop(t, "probe-differs")
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	if in, err := startInstance(context.Background(), 5*time.Second); err == nil || !strings.Contains(err.Error(), "not a spawn's") {
		if in != nil {
			in.kill()
		}
		t.Fatalf("%v, want the probe refused", err)
	}
	tmp, err := PrivateTempBase()
	if err != nil {
		t.Fatal(err)
	}
	if left, err := os.ReadDir(tmp); err != nil || len(left) != 1 || left[0].Name() != runLockName {
		t.Errorf("a refused start left %v (%v), want the run's lock alone", left, err)
	}
	if kids := children(t, tmp); len(kids) != 0 {
		t.Errorf("a refused start left processes running: %v", kids)
	}
}

// A private folder whose path is longer than half a loop line starts an
// instance all the same, and it carries what any other does.
func TestALongFolderStartsAnInstance(t *testing.T) {
	needLoop(t)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(t.TempDir(), strings.Repeat("x", 120)))
	in := newInstance(t)
	for _, q := range loopQuestions {
		if _, _, err := in.ask(context.Background(), q, askTimeout); err != nil {
			t.Errorf("%q: %v", q, err)
		}
	}
}

// children are the processes this test process started that are still there
// and work in a folder under dir: the package's own pool may have instances of
// its own running, started by an earlier test's calls.
func children(t *testing.T, dir string) []string {
	t.Helper()
	stats, _ := filepath.Glob("/proc/[0-9]*/stat")
	var out []string
	for _, st := range stats {
		b, err := os.ReadFile(st)
		if err != nil {
			continue
		}
		// pid (comm) state ppid ...
		rest := string(b)
		if i := strings.LastIndexByte(rest, ')'); i >= 0 {
			f := strings.Fields(rest[i+1:])
			if len(f) > 1 && f[1] == strconv.Itoa(os.Getpid()) && f[0] != "Z" {
				cwd, err := os.Readlink(filepath.Join(filepath.Dir(st), "cwd"))
				if err != nil || strings.HasPrefix(cwd, dir) {
					out = append(out, strings.TrimSpace(rest[:i+1]))
				}
			}
		}
	}
	return out
}

// A cancelled question returns at once and discards the instance.
func TestACancelEndsTheWaitAtOnce(t *testing.T) {
	useFakeLoop(t, "slow")
	in, err := startInstance(context.Background(), 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(in.kill)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	at := time.Now()
	_, _, err = in.ask(ctx, fakeQuestion, 10*time.Second)
	if took := time.Since(at); took > 2*time.Second {
		t.Errorf("a cancel took %v to end the wait", took)
	}
	if !errors.Is(err, errInstanceGone) {
		t.Errorf("%v, want the instance discarded", err)
	}
}

// A switch that reads or writes a file, or reaches the loop, a macro or a
// hook, is refused for a line; others are carried.
func TestFileAndLoopSwitchesAreRefused(t *testing.T) {
	for _, tc := range []struct {
		argv    []string
		refused bool
	}{
		{[]string{"-od", "b.as"}, true},
		{[]string{"-o", "x.as"}, true},
		{[]string{"-i", "/a/b.as"}, true},
		{[]string{"-M0", "2", "x"}, true},
		{[]string{"-~Q2", "x"}, true},
		{[]string{"-Q"}, true},
		{[]string{"=o", "x"}, true},
		{[]string{"-Xo", "s.as"}, true},
		{[]string{"-r", "s.as", "s.as"}, true},
		{[]string{"-Yq1", "x"}, true},
		{[]string{"-~", "x"}, true},
		// a hook error would remove the end marker for the rest of the
		// instance (Adverserial q-loop-stderr-order): hooks never reach a line
		{[]string{"-qa", "6", "1", "2000", "12:00", "0", "0E", "0N", "-v", "-~v", "Foo("}, true},
		{[]string{"-YYt", "x"}, true},
		// Astrolog reads a switch with a slash, or with no prefix at all
		{[]string{"/i", "s.as"}, true},
		{[]string{"i", "s.as"}, true},
		{[]string{"YYt", "x"}, true},
		{[]string{"-qa", "1", "1", "2000", "12:00", "0", "0E", "0N", "-v", "-zi", "Name", "Place", "=a0"}, false},
	} {
		_, err := encodeLine(tc.argv, "Qb", "Qe")
		if errors.Is(err, errNotCarried) != tc.refused {
			t.Errorf("%q: %v, want refused %v", tc.argv, err, tc.refused)
		}
	}
}
