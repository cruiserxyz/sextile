package store

import (
	"bufio"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func scratchDir() string { return filepath.Join(SessionsDir(), ScratchIdentity) }

func openOrFatal(t *testing.T) *SessionHandle {
	t.Helper()
	h, err := OpenScratch(ChartsDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	return h
}

func openKind(t *testing.T) OpenKind {
	t.Helper()
	h, err := OpenScratch(ChartsDir())
	if h != nil {
		h.Close()
		t.Fatal("the session opened")
	}
	var oe *OpenError
	if !errors.As(err, &oe) {
		t.Fatalf("err = %v, want an OpenError", err)
	}
	return oe.Kind
}

// treeSnapshot is every entry under dir with its mode and, for a regular file,
// its bytes: the whole folder tree, to compare before and after.
func treeSnapshot(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		b.WriteString(rel + " " + fi.Mode().String())
		if fi.Mode().IsRegular() {
			c, _ := os.ReadFile(p)
			b.WriteString(" " + string(c))
		}
		b.WriteString("\n")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// Spec step 1: a start opens scratch, which always exists: made at the first
// start with exclusive creation, private, with a first-generation index.
func TestScratchIsMadeAtTheFirstStart(t *testing.T) {
	sessionSandbox(t)
	h := openOrFatal(t)
	if h.Identity() != ScratchIdentity {
		t.Errorf("identity = %q", h.Identity())
	}
	fi, err := os.Lstat(scratchDir())
	if err != nil || !fi.IsDir() || fi.Mode().Perm() != 0o700 {
		t.Fatalf("scratch folder: %v %v", fi, err)
	}
	b, err := os.ReadFile(filepath.Join(scratchDir(), indexFile))
	if err != nil || string(b) != writtenIndex(Session{Name: "scratch"}) {
		t.Fatalf("index = %q, %v", b, err)
	}
	if fi, _ := os.Stat(filepath.Join(scratchDir(), indexFile)); fi.Mode().Perm() != 0o600 {
		t.Errorf("index mode %v, want 0600", fi.Mode().Perm())
	}
	if es, _ := os.ReadDir(filepath.Join(scratchDir(), stagingDir)); len(es) != 0 {
		t.Errorf(".staging holds %d entries after the first write", len(es))
	}
	if fi, err := os.Lstat(filepath.Join(SessionsDir(), ScratchIdentity+sessionLockExt)); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("lock file: %v %v", fi, err)
	}
	// .revisions and .trash are made at first use, not at the start.
	for _, n := range []string{".revisions", ".trash"} {
		if _, err := os.Lstat(filepath.Join(scratchDir(), n)); !os.IsNotExist(err) {
			t.Errorf("%s exists at the first start (stat err %v)", n, err)
		}
	}
}

// What a window wrote at quit is what the next start reads, and a wider folder
// is narrowed on open.
func TestScratchKeepsWhatWasWritten(t *testing.T) {
	sessionSandbox(t)
	h := openOrFatal(t)
	in := fullIndexSession()
	if err := h.Write(in); err != nil {
		t.Fatal(err)
	}
	h.Close()
	if err := os.Chmod(scratchDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	h2 := openOrFatal(t)
	assertSessionEqual(t, h2.Session(), in)
	if fi, _ := os.Stat(scratchDir()); fi.Mode().Perm() != 0o700 {
		t.Errorf("folder mode %v, want 0700", fi.Mode().Perm())
	}
}

// A write of what is already there writes nothing at all.
func TestWriteOfTheSameIndexWritesNothing(t *testing.T) {
	sessionSandbox(t)
	h := openOrFatal(t)
	if err := h.Write(fullIndexSession()); err != nil {
		t.Fatal(err)
	}
	var ops []string
	fsTrace = func(op, p string) { ops = append(ops, op+" "+p) }
	t.Cleanup(func() { fsTrace = nil })
	if err := h.Write(fullIndexSession()); err != nil {
		t.Fatal(err)
	}
	if len(ops) != 0 {
		t.Errorf("an unchanged index was written: %v", ops)
	}
}

// The baseline is the bytes of the LAST committed write, so a second write by
// the same window is not mistaken for an outside change.
func TestWritesFollowTheirOwnBaseline(t *testing.T) {
	sessionSandbox(t)
	h := openOrFatal(t)
	for i := 0; i < 3; i++ {
		s := fullIndexSession()
		s.FloatingSelected = i%2 == 0
		s.Actions = append(s.Actions, strings.Repeat("x", i))
		if err := h.Write(s); err != nil {
			t.Fatalf("write %d: %v", i, err)
		}
	}
}

// An index this build cannot read whole opens nothing and writes nothing.
func TestAnIndexNotReadWholeOpensNothingAndWritesNothing(t *testing.T) {
	sessionSandbox(t)
	h := openOrFatal(t)
	h.Close()
	good, _ := os.ReadFile(filepath.Join(scratchDir(), indexFile))
	for name, text := range map[string]string{
		"a newer generation": strings.Replace(string(good), "version: 2", "version: 3", 1),
		"an unknown key":     string(good) + "later: 1\n",
		"a hand edit":        "version: 1\nname: scratch\n# mine\nfloating:\n  selected: false\n",
		"nothing":            "",
	} {
		t.Run(name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(scratchDir(), indexFile), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
			before := treeSnapshot(t, scratchDir())
			if k := openKind(t); k != OpenIndex {
				t.Errorf("kind = %v, want OpenIndex", k)
			}
			if after := treeSnapshot(t, scratchDir()); after != before {
				t.Errorf("a refused open changed the folder:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}

// A folder holding something this build does not know is not read whole.
func TestAFolderWithUnknownContentIsRefused(t *testing.T) {
	sessionSandbox(t)
	openOrFatal(t).Close()
	if err := os.WriteFile(filepath.Join(scratchDir(), "later.as"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if k := openKind(t); k != OpenIndex {
		t.Errorf("kind = %v, want OpenIndex", k)
	}
}

// Links are never followed: the scratch folder, the index, and the lock.
func TestLinksAreRefused(t *testing.T) {
	t.Run("the scratch folder", func(t *testing.T) {
		sessionSandbox(t)
		elsewhere := t.TempDir()
		if err := os.MkdirAll(SessionsDir(), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(elsewhere, scratchDir()); err != nil {
			t.Fatal(err)
		}
		if k := openKind(t); k != OpenPlace {
			t.Errorf("kind = %v, want OpenPlace", k)
		}
		if es, _ := os.ReadDir(elsewhere); len(es) != 0 {
			t.Errorf("something was written through the link: %v", es)
		}
	})
	t.Run("the index", func(t *testing.T) {
		sessionSandbox(t)
		openOrFatal(t).Close()
		target := filepath.Join(t.TempDir(), "target")
		os.WriteFile(target, []byte(formatIndex(Session{Name: "scratch"})), 0o600)
		os.Remove(filepath.Join(scratchDir(), indexFile))
		if err := os.Symlink(target, filepath.Join(scratchDir(), indexFile)); err != nil {
			t.Fatal(err)
		}
		if k := openKind(t); k != OpenIndex {
			t.Errorf("kind = %v, want OpenIndex", k)
		}
	})
	t.Run("the lock file", func(t *testing.T) {
		sessionSandbox(t)
		openOrFatal(t).Close()
		lock := filepath.Join(SessionsDir(), ScratchIdentity+sessionLockExt)
		target := filepath.Join(t.TempDir(), "target")
		os.WriteFile(target, nil, 0o600)
		os.Remove(lock)
		if err := os.Symlink(target, lock); err != nil {
			t.Fatal(err)
		}
		if k := openKind(t); k != OpenLock {
			t.Errorf("kind = %v, want OpenLock", k)
		}
		if b, _ := os.ReadFile(target); len(b) != 0 {
			t.Errorf("the pid was written through the link: %q", b)
		}
	})
}

// ---- ground rule 1: the lock ---------------------------------------------

// A second open in the same process: the lock is held for the run.
func TestASecondOpenOfAHeldSessionIsRefused(t *testing.T) {
	sessionSandbox(t)
	openOrFatal(t)
	if k := openKind(t); k != OpenHeld {
		t.Errorf("kind = %v, want OpenHeld", k)
	}
}

// Where the file system cannot lock, Sextile refuses to write: by the errors
// that say so, and by the probe when the call succeeds and a second open in
// this process is not refused. The probe shows that much and no more: it is
// not a proof about other processes or other computers, which is why network
// file systems are refused outright (TestNetworkFileSystemsAreRefusedAndFuseIsNot).
func TestAFileSystemThatCannotLockIsRefused(t *testing.T) {
	cases := map[string]func(fd int, how int) error{
		"ENOTSUP": func(int, int) error { return syscall.ENOTSUP },
		"ENOLCK":  func(int, int) error { return syscall.ENOLCK },
		"ENOSYS":  func(int, int) error { return syscall.ENOSYS },
		"a call that succeeds and enforces nothing": func(int, int) error { return nil },
	}
	for name, stub := range cases {
		t.Run(name, func(t *testing.T) {
			sessionSandbox(t)
			prev := flock
			flock = stub
			t.Cleanup(func() { flock = prev })
			if k := openKind(t); k != OpenCannotLock {
				t.Errorf("kind = %v, want OpenCannotLock", k)
			}
			if _, err := os.Lstat(filepath.Join(scratchDir(), indexFile)); !os.IsNotExist(err) {
				t.Errorf("an index was written where nothing can lock (stat err %v)", err)
			}
			if _, err := os.Lstat(filepath.Join(SessionsDir(), ScratchIdentity+sessionLockExt)); !os.IsNotExist(err) {
				t.Errorf("the empty lock file it made was left (stat err %v)", err)
			}
		})
	}
}

// helperMain is the process the multi-process tests start: the test binary
// run again, doing one thing and saying so on stdout.
const helperEnv = "SEXTILE_TEST_HELPER"

// sandboxVars are the folders a helper process must share with its parent.
var sandboxVars = []string{"HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CONFIG_HOME", "SEXTILE_CHARTS_DIR"}

// helperCommand is the test binary run again as a helper process, in the
// parent's folders.
func helperCommand(mode, seam string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperProcess$", "-test.count=1")
	cmd.Env = append(os.Environ(), helperEnv+"="+mode, "SEXTILE_TEST_SEAM="+seam)
	for _, k := range sandboxVars {
		cmd.Env = append(cmd.Env, helperEnv+"_"+k+"="+os.Getenv(k))
	}
	return cmd
}

func TestHelperProcess(t *testing.T) {
	mode := os.Getenv(helperEnv)
	if mode == "" {
		t.Skip("run by the tests that start it")
	}
	// The test binary's own TestMain has pointed every folder at a sandbox of
	// its own; the parent's are handed over by name.
	for _, k := range sandboxVars {
		if err := os.Setenv(k, os.Getenv(helperEnv+"_"+k)); err != nil {
			t.Fatal(err)
		}
	}
	if os.Getenv(noSyncEnv) != "" {
		syncsOff()
	}
	if seamName := os.Getenv("SEXTILE_TEST_SEAM"); seamName != "" {
		nth, _ := strconv.Atoi(os.Getenv("SEXTILE_TEST_SEAM_NTH"))
		if nth < 1 {
			nth = 1
		}
		seen := 0
		kill := func(name string) {
			if name == seamName {
				if seen++; seen == nth {
					syscall.Kill(os.Getpid(), syscall.SIGKILL)
					time.Sleep(time.Minute)
				}
			}
		}
		txnSeam, openHook = kill, kill
	}
	// SEXTILE_TEST_OUTSIDE is an index something else writes right before the
	// exchange (replaced_test.go).
	if outside := os.Getenv("SEXTILE_TEST_OUTSIDE"); outside != "" {
		prev := txnSeam
		txnSeam = func(name string) {
			if name == "before-exchange" {
				os.WriteFile(testIndexPath(), []byte(outside), 0o644)
			}
			if prev != nil {
				prev(name)
			}
		}
	}
	identity := ScratchIdentity
	if id := os.Getenv("SEXTILE_TEST_SESSION"); id != "" {
		identity = id
	}
	h, err := openSession(ChartsDir(), identity, openOrMake)
	if err != nil {
		os.Stdout.WriteString("refused " + err.Error() + "\n")
		os.Exit(3)
	}
	switch mode {
	case "hold":
		os.Stdout.WriteString("held\n")
		io.Copy(io.Discard, os.Stdin)
	case "write":
		if err := h.Write(helperNewSession()); err != nil {
			os.Stdout.WriteString("write failed " + err.Error() + "\n")
			os.Exit(4)
		}
		os.Stdout.WriteString("wrote\n")
	case "open":
		os.Stdout.WriteString("opened\n")
	case "admit":
		if _, err := h.Admit(os.Getenv("SEXTILE_TEST_POOL"), testCheck); err != nil {
			os.Stdout.WriteString("admit failed " + err.Error() + "\n")
			os.Exit(4)
		}
		os.Stdout.WriteString("admitted\n")
	case "rewrite":
		cp, ok := h.CopyOf(os.Getenv("SEXTILE_TEST_POOL"))
		if !ok {
			os.Stdout.WriteString("no copy\n")
			os.Exit(4)
		}
		old, err := h.ReadCopy(cp.File)
		if err == nil {
			err = h.Rewrite(cp.File, SumOf(old), []byte(os.Getenv("SEXTILE_TEST_REWRITE")), testCheck)
		}
		if err != nil {
			os.Stdout.WriteString("rewrite failed " + err.Error() + "\n")
			os.Exit(4)
		}
		os.Stdout.WriteString("rewritten\n")
	case "leave", "trash":
		cp, ok := h.CopyOf(os.Getenv("SEXTILE_TEST_POOL"))
		if !ok {
			os.Stdout.WriteString("no copy\n")
			os.Exit(4)
		}
		var err error
		if mode == "leave" {
			_, err = h.LeaveUnchanged(cp.File)
		} else {
			err = trashAny(h, cp.File)
		}
		if err != nil {
			os.Stdout.WriteString("trash failed " + err.Error() + "\n")
			os.Exit(4)
		}
		os.Stdout.WriteString("left\n")
	case "holdadmit":
		if _, err := h.Admit(os.Getenv("SEXTILE_TEST_POOL"), testCheck); err != nil {
			os.Stdout.WriteString("admit failed " + err.Error() + "\n")
			os.Exit(4)
		}
		os.Stdout.WriteString("held\n")
		io.Copy(io.Discard, os.Stdin)
	case "refresh2":
		var vs []PoolVersion
		for _, name := range []string{os.Getenv("SEXTILE_TEST_POOL"), os.Getenv("SEXTILE_TEST_POOL2")} {
			r, err := ReadPoolStable(ChartsDir(), name)
			if err != nil {
				os.Stdout.WriteString("read failed " + err.Error() + "\n")
				os.Exit(4)
			}
			vs = append(vs, PoolVersion{File: name, Bytes: r.Bytes, Sum: r.Sum})
		}
		if err := h.Refresh(vs, testCheck); err != nil {
			os.Stdout.WriteString("refresh failed " + err.Error() + "\n")
			os.Exit(4)
		}
		os.Stdout.WriteString("refreshed\n")
	case "refresh":
		r, err := ReadPoolStable(ChartsDir(), os.Getenv("SEXTILE_TEST_POOL"))
		if err == nil {
			err = h.Refresh([]PoolVersion{{File: os.Getenv("SEXTILE_TEST_POOL"), Bytes: r.Bytes, Sum: r.Sum}}, testCheck)
		}
		if err != nil {
			os.Stdout.WriteString("refresh failed " + err.Error() + "\n")
			os.Exit(4)
		}
		os.Stdout.WriteString("refreshed\n")
	}
	h.Close()
}

// helperNewSession is the session the helper writes: not the one the parent
// wrote first.
func helperNewSession() Session {
	s := fullIndexSession()
	s.FloatingBodies = []string{"Moon"}
	s.Actions = append(s.Actions, "written by the helper")
	return s
}

func runHelper(t *testing.T, mode, seam string) (out string, killed bool, code int) {
	t.Helper()
	b, err := helperCommand(mode, seam).Output()
	out = string(b)
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		ws := ee.Sys().(syscall.WaitStatus)
		return out, ws.Signaled() && ws.Signal() == syscall.SIGKILL, ws.ExitStatus()
	}
	if err != nil {
		t.Fatal(err)
	}
	return out, false, 0
}

// Spec acceptance 3: two windows. The second cannot open the first one's
// session, writes nothing to it, and runs no recovery on it, while the first
// still writes. The first window is a real process.
func TestASecondWindowCannotOpenAHeldSessionAndRunsNoRecovery(t *testing.T) {
	sessionSandbox(t)
	openOrFatal(t).Close()

	cmd := helperCommand("hold", "")
	in, _ := cmd.StdinPipe()
	outp, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { in.Close(); cmd.Wait() })
	if line, _ := bufio.NewReader(outp).ReadString('\n'); line != "held\n" {
		t.Fatalf("the first window said %q", line)
	}
	// Leftovers of an unfinished change that only the holder may settle.
	stale := filepath.Join(scratchDir(), stagingDir)
	os.MkdirAll(stale, 0o700)
	os.WriteFile(filepath.Join(stale, "i-debris"), []byte("half"), 0o600)
	os.WriteFile(filepath.Join(stale, "intent"), []byte("not an intent"), 0o600)
	before := treeSnapshot(t, scratchDir())

	if k := openKind(t); k != OpenHeld {
		t.Fatalf("kind = %v, want OpenHeld", k)
	}
	if after := treeSnapshot(t, scratchDir()); after != before {
		t.Errorf("the second window changed the held session:\nbefore %s\nafter  %s", before, after)
	}
}

// ---- recovery in this process ---------------------------------------------

// An intent this build cannot read, or an index that is neither the baseline
// nor the new one, opens nothing and removes nothing.
func TestRecoveryRefusesWhatItCannotSettle(t *testing.T) {
	for name, plant := range map[string]func(t *testing.T){
		"an intent it cannot read": func(t *testing.T) {
			os.WriteFile(filepath.Join(scratchDir(), intentFile), []byte("intent: 1\nop: publish x\nend\n"), 0o600)
		},
		"an index that is neither": func(t *testing.T) {
			other := SumOf([]byte("something else"))
			text := formatIntent([]intentOp{{from: ".staging/i-aa", sum: other, base: other}})
			os.WriteFile(filepath.Join(scratchDir(), intentFile), []byte(text), 0o600)
		},
	} {
		t.Run(name, func(t *testing.T) {
			sessionSandbox(t)
			openOrFatal(t).Close()
			os.MkdirAll(filepath.Join(scratchDir(), stagingDir), 0o700)
			os.WriteFile(filepath.Join(scratchDir(), stagingDir, "i-aa"), []byte("staged"), 0o600)
			plant(t)
			before := treeSnapshot(t, scratchDir())
			if k := openKind(t); k != OpenUnfinished {
				t.Errorf("kind = %v, want OpenUnfinished", k)
			}
			if after := treeSnapshot(t, scratchDir()); after != before {
				t.Errorf("a refused recovery changed the folder:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}
