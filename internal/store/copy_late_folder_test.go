package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// After the commit point, and a charts folder made or opened after the start.

func notRoot(t *testing.T) {
	t.Helper()
	if os.Getuid() == 0 {
		t.Skip("root ignores file modes")
	}
}

// Item 3 (C1): a cleanup that fails after the commit point is a failure after it.
func TestACleanupFailureAfterTheCommitPointIsAfterCommit(t *testing.T) {
	notRoot(t)
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	h := openOrFatal(t)
	c := admitOrFatal(t, h, "anna.as")
	// The copy already holds the bytes the pool will have: only its origin moves,
	// and the staged version is an unused stage that Refresh removes after the commit.
	if err := h.Rewrite(c.File, SumOf([]byte(poolA)), []byte(poolB), testCheck); err != nil {
		t.Fatal(err)
	}
	writePool(t, "anna.as", poolB)
	r, _ := ReadPoolStable(ChartsDir(), "anna.as")
	staging := filepath.Join(scratchDir(), stagingDir)
	txnSeam = func(n string) {
		if n == "finished" {
			os.Chmod(staging, 0o500)
		}
	}
	t.Cleanup(func() { txnSeam = nil; os.Chmod(staging, 0o700) })
	err := h.Refresh([]PoolVersion{{File: "anna.as", Bytes: r.Bytes, Sum: r.Sum}}, testCheck)
	var ac *AfterCommitError
	if !errors.As(err, &ac) || ac.Finished {
		t.Fatalf("err = %v, want an unfinished AfterCommitError", err)
	}
	if got, _ := h.CopyOf("anna.as"); got.OriginSum != SumOf([]byte(poolB)) {
		t.Error("the new origin is not what the handle holds")
	}
}

// Item 3 (A15): an index that cannot be read after the commit is still after it.
func TestAnUnreadableIndexAfterTheCommitIsAfterCommit(t *testing.T) {
	notRoot(t)
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	h := openOrFatal(t)
	index := filepath.Join(scratchDir(), indexFile)
	failed := false
	prevSync := syncFolderFile
	txnSeam = func(n string) {
		if n == "committed" {
			os.Chmod(index, 0)
			failed = true
		}
	}
	syncFolderFile = func(d *os.File) error {
		if failed {
			failed = false
			return syscall.EIO
		}
		return d.Sync()
	}
	t.Cleanup(func() { txnSeam = nil; syncFolderFile = prevSync; os.Chmod(index, 0o600) })
	_, err := h.Admit("anna.as", testCheck)
	var ac *AfterCommitError
	if !errors.As(err, &ac) || ac.Finished {
		t.Fatalf("err = %v, want an unfinished AfterCommitError", err)
	}
}

// Item 4 (C2): recovery's last flush of .staging/ counts. Finished is true only
// after it.
func TestFinishedMeansTheLastFlushOfStagingSucceeded(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	h := openOrFatal(t)
	armed, failedOnce, flush := false, false, false
	prevSync := syncFolderFile
	txnSeam = func(n string) {
		switch n {
		case "committed":
			armed = true // the first flush after the commit fails: recovery runs
		case "recovery-swept":
			flush = armed // the next flush is recovery's last, once a commit was made
		}
	}
	syncFolderFile = func(d *os.File) error {
		if armed && !failedOnce {
			failedOnce = true
			return syscall.EIO
		}
		if flush {
			flush = false
			return syscall.EIO
		}
		return d.Sync()
	}
	t.Cleanup(func() { txnSeam = nil; syncFolderFile = prevSync })
	c, err := h.Admit("anna.as", testCheck)
	var ac *AfterCommitError
	if !errors.As(err, &ac) || ac.Finished {
		t.Fatalf("err = %v, want an unfinished AfterCommitError: recovery's last flush failed", err)
	}
	if c.File == "" {
		t.Error("the copy is not returned")
	}
	txnSeam, syncFolderFile = nil, prevSync
	h.Close()
	h2 := openOrFatal(t)
	if got, ok := h2.CopyOf("anna.as"); !ok || readCopy(t, got) != poolA {
		t.Error("the next start did not finish it")
	}
}

// Item 5 (C3): a destination adopted by recovery is flushed, file then folder,
// before its stage is removed.
func TestAnAdoptedDestinationIsFlushedBeforeItsStageGoes(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	t.Setenv("SEXTILE_TEST_POOL", "anna.as")
	openOrFatal(t).Close()
	killedAt(t, "admit", "committed")
	raw, _ := os.ReadFile(filepath.Join(scratchDir(), intentFile))
	ops, _ := parseIntent(raw)
	dest := filepath.Join(scratchDir(), ops[1].to)
	if err := os.WriteFile(dest, []byte(poolA), 0o600); err != nil {
		t.Fatal(err)
	}
	var log []string
	fsTrace = func(op, p string) { log = append(log, op+" "+p) }
	t.Cleanup(func() { fsTrace = nil })
	openOrFatal(t)
	file, folder, gone := -1, -1, -1
	for i, e := range log {
		switch {
		case e == "syncfile "+ops[1].to && file < 0:
			file = i
		case e == "syncdir ." && file >= 0 && folder < 0:
			folder = i
		case strings.HasPrefix(e, "remove .staging/c-") && gone < 0:
			gone = i
		}
	}
	if file < 0 || folder < file || gone < folder {
		t.Errorf("order file %d, folder %d, stage removed %d:\n  %s", file, folder, gone, strings.Join(log, "\n  "))
	}
}

// Item 2 (A10, C4): the pool is the folder held from start. A folder that could
// not be opened at start is never opened later, and a failed start closes it.
func TestThePoolHeldFromStartIsTheOnlyWayToThePool(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	h := openOrFatal(t)
	pool := ChartsDir()
	if err := os.Rename(pool, pool+"-away"); err != nil {
		t.Fatal(err)
	}
	writePool(t, "anna.as", poolB) // another folder now stands at the path
	if ch := h.PoolChanges(); len(ch) != 0 {
		t.Fatalf("a change was seen in the folder at the path: %+v", ch)
	}
	// A change in the folder held from start is seen.
	if err := os.WriteFile(filepath.Join(pool+"-away", "anna.as"), []byte(poolB), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := h.Admit("anna.as", testCheck)
	if err != nil || readCopy(t, c) != poolB {
		t.Fatalf("admit: %v, copy %q", err, readCopy(t, c))
	}
}

// A charts folder that did not exist at start is opened once, at its path, the
// first time it is needed.
func TestAChartsFolderMadeAfterStartIsOpenedAtFirstUse(t *testing.T) {
	sessionSandbox(t)
	os.RemoveAll(ChartsDir()) // no charts folder at start
	h := openOrFatal(t)
	if _, err := h.Admit("anna.as", testCheck); err == nil {
		t.Fatal("a copy was taken from a folder that does not exist")
	}
	writePool(t, "anna.as", poolA) // the folder is made later
	c, err := h.Admit("anna.as", testCheck)
	if err != nil || readCopy(t, c) != poolA {
		t.Fatalf("admit: %v, copy %q", err, readCopy(t, c))
	}
}

// Once the late open happened the folder is held: another folder swapped in at
// the path is not followed.
func TestAChartsFolderOpenedLateIsHeldAfterTheFirstOpen(t *testing.T) {
	sessionSandbox(t)
	pool := ChartsDir()
	os.RemoveAll(pool)
	h := openOrFatal(t)
	writePool(t, "anna.as", poolA)
	if _, err := h.ReadPoolStable("anna.as"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(pool, pool+"-away"); err != nil {
		t.Fatal(err)
	}
	writePool(t, "anna.as", poolB)
	if err := os.WriteFile(filepath.Join(pool+"-away", "anna.as"), []byte(poolA+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := h.Admit("anna.as", testCheck)
	if err != nil {
		t.Fatal(err)
	}
	if got := readCopy(t, c); got != poolA+"\n" {
		t.Errorf("the copy holds %q, want the bytes of the folder held since its first open", got)
	}
}

// A folder that could not be opened at start for a cause other than being
// absent is never opened later.
func TestAChartsFolderThatFailedAtStartForAnotherCauseIsNeverOpenedLater(t *testing.T) {
	sessionSandbox(t)
	pool := ChartsDir()
	os.RemoveAll(pool)
	if err := os.WriteFile(pool, []byte("not a folder"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := openOrFatal(t)
	os.Remove(pool)
	writePool(t, "anna.as", poolA)
	if _, err := h.Admit("anna.as", testCheck); err == nil {
		t.Error("a folder that failed at start was opened later")
	}
	if _, err := h.ReadPoolStable("anna.as"); err == nil {
		t.Error("ReadPoolStable opened a folder that failed at start")
	}
}

// A late open that fails for a reason that may pass is tried again at the next
// need.
func TestATransientLateOpenFailureIsRetriedAtTheNextNeed(t *testing.T) {
	sessionSandbox(t)
	os.RemoveAll(ChartsDir())
	h := openOrFatal(t)
	writePool(t, "anna.as", poolA)
	fail := true
	lateOpenRoot = func(p string) (*os.Root, error) {
		if fail {
			return nil, syscall.EMFILE
		}
		return os.OpenRoot(p)
	}
	t.Cleanup(func() { lateOpenRoot = os.OpenRoot })
	if _, err := h.ReadPoolStable("anna.as"); err == nil {
		t.Fatal("a read went through a failed open")
	}
	fail = false
	if _, err := h.ReadPoolStable("anna.as"); err != nil {
		t.Errorf("the next need did not open the folder: %v", err)
	}
}

// What is at the path is wrong for good when it is not a folder: it stays
// refused although a folder stands there later.
func TestAFileAtTheLatePathStaysRefused(t *testing.T) {
	sessionSandbox(t)
	pool := ChartsDir()
	os.RemoveAll(pool)
	h := openOrFatal(t)
	if err := os.WriteFile(pool, []byte("not a folder"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := h.ReadPoolStable("anna.as"); err == nil {
		t.Fatal("a file was read as a folder")
	}
	os.Remove(pool)
	writePool(t, "anna.as", poolA)
	if _, err := h.ReadPoolStable("anna.as"); err == nil {
		t.Error("a folder was opened after a file stood at the path")
	}
}

// A folder opened late is judged as the start judges it: a link at the path
// into the sessions folder is refused, and nothing is copied from it. The
// link stands before the first open.
func TestALateRootInsideTheSessionsFolderIsRefused(t *testing.T) {
	for _, into := range []string{"sessions", "session"} {
		t.Run(into, func(t *testing.T) {
			sessionSandbox(t)
			pool := ChartsDir()
			os.RemoveAll(pool)
			h := openOrFatal(t)
			target := SessionsDir()
			if into == "session" {
				target = h.Dir()
			}
			if err := os.WriteFile(filepath.Join(target, "victim.as"), []byte(poolA), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, pool); err != nil {
				t.Fatal(err)
			}
			if _, err := h.Admit("victim.as", testCheck); err == nil {
				t.Fatal("a chart was copied from the session's own folder")
			}
			if _, ok := h.CopyOf("victim.as"); ok {
				t.Error("a pool origin was recorded")
			}
			os.Remove(pool) // refused for good: a folder made now is not opened
			writePool(t, "anna.as", poolA)
			if _, err := h.ReadPoolStable("anna.as"); err == nil {
				t.Error("a refused late root was opened again")
			}
		})
	}
}

// The judgment is on what was opened: a path that reads as an ordinary folder
// but opens the sessions folder (swapped between the look and the open) is
// refused.
func TestALateRootThatIsNotTheFolderAtThePathIsRefused(t *testing.T) {
	sessionSandbox(t)
	os.RemoveAll(ChartsDir())
	h := openOrFatal(t)
	writePool(t, "anna.as", poolA)
	if err := os.WriteFile(filepath.Join(SessionsDir(), "anna.as"), []byte(poolA), 0o644); err != nil {
		t.Fatal(err)
	}
	lateOpenRoot = func(string) (*os.Root, error) { return os.OpenRoot(SessionsDir()) }
	t.Cleanup(func() { lateOpenRoot = os.OpenRoot })
	if _, err := h.ReadPoolStable("anna.as"); err == nil {
		t.Error("a root that is not the folder at the path was held")
	}
}

// The path is resolved once and the root is opened at the real path: a link at
// the charts path that is switched to a folder holding the session's own
// folders, between the look and the open, is not followed.
func TestALateRootIsOpenedAtTheResolvedPathNotThroughTheLink(t *testing.T) {
	dir := sessionSandbox(t)
	pool := ChartsDir()
	h := openOrFatal(t)
	safe := filepath.Join(filepath.Dir(dir), "safe")
	holder := filepath.Dir(filepath.Dir(SessionsDir())) // holds the data folder and so the session
	for d, name := range map[string]string{safe: "anna.as", holder: "victim.as"} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, name), []byte(poolA), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	os.RemoveAll(pool)
	if err := os.Symlink(safe, pool); err != nil {
		t.Fatal(err)
	}
	lateOpenRoot = func(p string) (*os.Root, error) {
		os.Remove(pool) // the link is switched after it was looked at
		if err := os.Symlink(holder, pool); err != nil {
			t.Error(err)
		}
		return os.OpenRoot(p)
	}
	t.Cleanup(func() { lateOpenRoot = os.OpenRoot })
	if _, err := h.ReadPoolStable("victim.as"); err == nil {
		t.Error("a file of the folder holding the session was read")
	}
	if _, err := h.ReadPoolStable("anna.as"); err != nil {
		t.Errorf("the folder judged was not the one held: %v", err)
	}
}

// The folders that hold the session are known by identity: the sessions folder
// moved after start, and the absent charts path made a link to it, is refused.
func TestALateRootThatIsTheMovedSessionsFolderIsRefused(t *testing.T) {
	sessionSandbox(t)
	pool := ChartsDir()
	os.RemoveAll(pool)
	h := openOrFatal(t)
	if err := os.WriteFile(filepath.Join(SessionsDir(), "victim.as"), []byte(poolA), 0o644); err != nil {
		t.Fatal(err)
	}
	moved := SessionsDir() + "-moved"
	if err := os.Rename(SessionsDir(), moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(moved, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := h.ReadPoolStable("victim.as"); err == nil {
		t.Error("a file of the session's own folder was read")
	}
}

// A file at any part of the path is wrong for good, not only at its end.
func TestAFileAtAMissingParentOfTheLatePathStaysRefused(t *testing.T) {
	dir := sessionSandbox(t)
	parent := filepath.Join(filepath.Dir(dir), "up")
	t.Setenv("SEXTILE_CHARTS_DIR", filepath.Join(parent, "charts"))
	h := openOrFatal(t)
	if err := os.WriteFile(parent, []byte("not a folder"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := h.ReadPoolStable("anna.as"); err == nil {
		t.Fatal("a path below a file was read")
	}
	os.Remove(parent)
	writePool(t, "anna.as", poolA)
	if _, err := h.ReadPoolStable("anna.as"); err == nil {
		t.Error("a folder was opened after a file stood in its path")
	}
}

// A failure of the look at the opened folder that is not a refusal passes: the
// folder is opened at the next need, and the first error does not claim the
// folders overlap.
func TestATransientFailureOfTheLookAtTheLateRootIsRetried(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permissions do not bind root")
	}
	dir := sessionSandbox(t)
	parent := filepath.Join(filepath.Dir(dir), "up")
	t.Setenv("SEXTILE_CHARTS_DIR", filepath.Join(parent, "charts"))
	h := openOrFatal(t)
	writePool(t, "anna.as", poolA)
	lateOpenRoot = func(p string) (*os.Root, error) {
		r, err := os.OpenRoot(p)
		if err == nil {
			err = os.Chmod(parent, 0) // the path cannot be looked at now
		}
		return r, err
	}
	t.Cleanup(func() { lateOpenRoot = os.OpenRoot; os.Chmod(parent, 0o755) })
	_, err := h.ReadPoolStable("anna.as")
	if err == nil || errors.Is(err, errRefusedPlace) {
		t.Fatalf("first read: %v, want a failure that is not a place refusal", err)
	}
	lateOpenRoot = os.OpenRoot
	if err := os.Chmod(parent, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := h.ReadPoolStable("anna.as"); err != nil {
		t.Errorf("the next need did not open the folder: %v", err)
	}
}

func TestAFailedStartClosesTheChartsFolder(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("open files are read from /proc/self/fd")
	}
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	recordHolderHook = func() error { return syscall.EIO }
	t.Cleanup(func() { recordHolderHook = nil })
	if k := openKind(t); k != OpenLock {
		t.Fatalf("kind = %v, want OpenLock", k)
	}
	fds, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Fatalf("cannot list this process's open files: %v", err)
	}
	for _, e := range fds {
		l, err := os.Readlink("/proc/self/fd/" + e.Name())
		if errors.Is(err, fs.ErrNotExist) {
			continue // closed since the listing: the listing's own descriptor
		}
		if err != nil {
			t.Fatalf("cannot read open file %s: %v", e.Name(), err)
		}
		if l == ChartsDir() {
			t.Errorf("a failed start left the charts folder open (fd %s)", e.Name())
		}
	}
}
