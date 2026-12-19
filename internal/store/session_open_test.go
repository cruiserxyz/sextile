package store

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// Tests of what opening a session may and may not change, and of what the
// folder under it must be able to do.

// sandboxRoot is the folder that holds the whole sandbox; its tree is what a
// refused start must leave exactly as it found it.
func sandboxRoot() string { return filepath.Dir(os.Getenv("XDG_DATA_HOME")) }

// tree is treeSnapshot of the sandbox: every entry with its mode and bytes. A
// folder's own modification time is not part of it: a probe file made and taken
// away again moves it, and moves nothing else.
func tree(t *testing.T) string {
	t.Helper()
	return treeSnapshot(t, sandboxRoot())
}

func stubFlock(t *testing.T, f func(fd int, how int) error) {
	t.Helper()
	prev := flock
	flock = f
	t.Cleanup(func() { flock = prev })
}

func stubFsType(t *testing.T, typ uint32) {
	t.Helper()
	prev := fsType
	fsType = func(string) (uint32, error) { return typ, nil }
	t.Cleanup(func() { fsType = prev })
}

func stubFolderSync(t *testing.T, f func(d *os.File) error) {
	t.Helper()
	prev := syncFolderFile
	syncFolderFile = f
	t.Cleanup(func() { syncFolderFile = prev })
}

// A start that is refused changes nothing: not a folder, not a lock, not a mode,
// not a leftover. Each way of being refused, on a first start (nothing there
// yet) and on a start over a session that exists.
func TestARefusedStartChangesNothing(t *testing.T) {
	refusal := func(t *testing.T, want OpenKind) {
		t.Helper()
		before := tree(t)
		if k := openKind(t); k != want {
			t.Fatalf("kind = %v, want %v", k, want)
		}
		if after := tree(t); after != before {
			t.Errorf("a refused start changed the folders:\nbefore:\n%s\nafter:\n%s", before, after)
		}
	}
	t.Run("a first start where the file system cannot lock", func(t *testing.T) {
		sessionSandbox(t)
		stubFlock(t, func(int, int) error { return syscall.ENOTSUP })
		refusal(t, OpenCannotLock)
		if _, err := os.Lstat(SessionsDir()); !os.IsNotExist(err) {
			t.Errorf("the sessions folder was made (stat err %v)", err)
		}
	})
	t.Run("a first start where a lock enforces nothing", func(t *testing.T) {
		sessionSandbox(t)
		stubFlock(t, func(int, int) error { return nil })
		refusal(t, OpenCannotLock)
	})
	t.Run("a first start on a network file system", func(t *testing.T) {
		sessionSandbox(t)
		stubFsType(t, 0x6969)
		refusal(t, OpenNetwork)
	})
	t.Run("a first start where a folder cannot be flushed", func(t *testing.T) {
		sessionSandbox(t)
		stubFolderSync(t, func(*os.File) error { return syscall.EINVAL })
		refusal(t, OpenCannotSync)
	})
	t.Run("a first start with the charts folder at the data home", func(t *testing.T) {
		sessionSandbox(t)
		t.Setenv("SEXTILE_CHARTS_DIR", os.Getenv("XDG_DATA_HOME"))
		refusal(t, OpenPlace)
		if _, err := os.Lstat(SessionsDir()); !os.IsNotExist(err) {
			t.Errorf("the sessions folder was made inside the charts folder (stat err %v)", err)
		}
	})
	t.Run("a first start with the charts folder inside the sessions folder", func(t *testing.T) {
		sessionSandbox(t)
		t.Setenv("SEXTILE_CHARTS_DIR", filepath.Join(SessionsDir(), "charts"))
		refusal(t, OpenPlace)
	})
	t.Run("a start where another window holds the session", func(t *testing.T) {
		sessionSandbox(t)
		openOrFatal(t).Close()
		wide(t)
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
		refusal(t, OpenHeld)
	})
	t.Run("a start where the lock file is a link", func(t *testing.T) {
		sessionSandbox(t)
		openOrFatal(t).Close()
		lock := filepath.Join(SessionsDir(), ScratchIdentity+sessionLockExt)
		target := filepath.Join(t.TempDir(), "target")
		os.WriteFile(target, nil, 0o600)
		os.Remove(lock)
		if err := os.Symlink(target, lock); err != nil {
			t.Fatal(err)
		}
		wide(t)
		refusal(t, OpenLock)
	})
	t.Run("a start over an index that is not read whole", func(t *testing.T) {
		sessionSandbox(t)
		openOrFatal(t).Close()
		os.WriteFile(testIndexPath(), []byte("version: 1\nname: scratch\nfloating:\n  selected: false\nfuture: yes\n"), 0o644)
		wide(t)
		refusal(t, OpenIndex)
	})
}

// wide makes what a refused start might be tempted to narrow wider than its
// owner, and plants staging debris that only a start that is going ahead may
// remove.
func wide(t *testing.T) {
	t.Helper()
	os.MkdirAll(filepath.Join(scratchDir(), stagingDir), 0o755)
	os.WriteFile(filepath.Join(scratchDir(), stagingDir, "i-debris"), []byte("half"), 0o644)
	for _, p := range []string{
		filepath.Join(filepath.Dir(SessionsDir())),
		SessionsDir(), scratchDir(), filepath.Join(scratchDir(), stagingDir),
	} {
		if err := os.Chmod(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{testIndexPath(), filepath.Join(SessionsDir(), ScratchIdentity+sessionLockExt)} {
		if fi, err := os.Lstat(p); err == nil && fi.Mode().IsRegular() {
			os.Chmod(p, 0o644)
		}
	}
}

// Recovery and the debris sweep come after the index has been read whole: an
// index this build cannot read opens nothing, and the unnamed files in
// .staging/ and a live intent are still there afterwards.
func TestAnIndexNotReadWholeLeavesStagingDebrisAlone(t *testing.T) {
	for name, bad := range map[string]string{
		"an unknown key":     "version: 1\nname: scratch\nfloating:\n  selected: false\nfuture: yes\n",
		"a newer generation": "version: 2\nname: scratch\nfloating:\n  selected: false\n",
		"a cut line":         "version: 1\nname: scratch\nfloating:\n  sel",
		"an empty index":     "",
	} {
		t.Run(name, func(t *testing.T) {
			sessionSandbox(t)
			openOrFatal(t).Close()
			staging := filepath.Join(scratchDir(), stagingDir)
			os.MkdirAll(staging, 0o700)
			os.WriteFile(filepath.Join(staging, "i-debris"), []byte("half"), 0o600)
			os.WriteFile(testIndexPath(), []byte(bad), 0o600)
			before := tree(t)
			if k := openKind(t); k != OpenIndex {
				t.Fatalf("kind = %v, want OpenIndex", k)
			}
			if after := tree(t); after != before {
				t.Errorf("a refused index lost or changed something:\nbefore:\n%s\nafter:\n%s", before, after)
			}
			if _, err := os.Lstat(filepath.Join(staging, "i-debris")); err != nil {
				t.Errorf("the staging debris was removed before the index was read: %v", err)
			}
		})
	}
}

// A folder that cannot be flushed is never taken for one that was: every
// folder sync of a first start, in turn, answering as a file system that
// cannot do it would, fails the start and gives no session.
func TestAFolderSyncThatFailsFailsTheStart(t *testing.T) {
	sessionSandbox(t)
	var calls []string
	stubFolderSync(t, func(d *os.File) error { calls = append(calls, d.Name()); return nil })
	openOrFatal(t).Close()
	n := len(calls)
	if n < 3 {
		t.Fatalf("a first start flushed only %d folders: %v", n, calls)
	}
	for i := 0; i < n; i++ {
		for _, errno := range []error{syscall.EINVAL, syscall.ENOTSUP, syscall.EIO} {
			t.Run(fmt.Sprintf("call %d %v", i, errno), func(t *testing.T) {
				sessionSandbox(t)
				k := 0
				stubFolderSync(t, func(*os.File) error {
					k++
					if k == i+1 {
						return errno
					}
					return nil
				})
				h, err := OpenScratch(ChartsDir())
				if h != nil {
					h.Close()
					t.Fatalf("the start went on though flush %d (of %v) failed with %v", i, calls, errno)
				}
				var oe *OpenError
				if !errors.As(err, &oe) || !errors.Is(err, ErrCannotSyncFolder) || oe.Kind != OpenCannotSync {
					t.Errorf("err = %v, want OpenCannotSync wrapping ErrCannotSyncFolder", err)
				}
			})
		}
	}
}

// The same inside a write: every folder flush of the transaction, answering
// EINVAL, fails the write. A write never reports success on a folder it could
// not flush.
func TestAFolderSyncThatCannotBeDoneFailsTheWrite(t *testing.T) {
	sessionSandbox(t)
	h := openOrFatal(t)
	var calls []string
	stubFolderSync(t, func(d *os.File) error { calls = append(calls, d.Name()); return nil })
	if err := h.Write(fullIndexSession()); err != nil {
		t.Fatal(err)
	}
	n := len(calls)
	if n < 4 {
		t.Fatalf("a write flushed only %d folders: %v", n, calls)
	}
	for i := 0; i < n; i++ {
		t.Run(fmt.Sprintf("flush %d of %d", i+1, n), func(t *testing.T) {
			sessionSandbox(t)
			h := openOrFatal(t)
			k := 0
			stubFolderSync(t, func(*os.File) error {
				k++
				if k == i+1 {
					return syscall.EINVAL
				}
				return nil
			})
			err := h.Write(fullIndexSession())
			if err == nil {
				t.Fatalf("the write reported success though folder flush %d answered EINVAL", i+1)
			}
			if !errors.Is(err, ErrCannotSyncFolder) {
				t.Errorf("err = %v, want ErrCannotSyncFolder", err)
			}
		})
	}
}

// Recovery that rolls a committed change forward flushes the session folder
// before it drops the intent: the rename may not have reached the disk before
// the crash.
func TestRecoveryThatRollsForwardFlushesTheSessionFolder(t *testing.T) {
	sessionSandbox(t)
	h := openOrFatal(t)
	if err := h.Write(fullIndexSession()); err != nil {
		t.Fatal(err)
	}
	h.Close()
	if out, killed, code := runHelper(t, "write", "committed"); !killed {
		t.Fatalf("not killed at committed (exit %d, said %q)", code, out)
	}
	var log []string
	fsTrace = func(op, p string) { log = append(log, op+" "+p) }
	t.Cleanup(func() { fsTrace = nil })
	h2, err := OpenScratch(ChartsDir())
	if err != nil {
		t.Fatal(err)
	}
	h2.Close()
	fsTrace = nil
	flush, drop := -1, -1
	for i, e := range log {
		if e == "syncdir ." && flush < 0 {
			flush = i
		}
		if e == "remove "+intentFile {
			drop = i
		}
	}
	if drop < 0 || flush < 0 || flush > drop {
		t.Errorf("recovery did not flush the session folder before it dropped the intent: %v", log)
	}
}

// A write whose content is the index already there writes nothing, but after a
// commit whose folder flush failed it still makes sure the folder is flushed,
// once.
func TestAWriteOfTheSameIndexEnsuresTheFolderFlushOnce(t *testing.T) {
	sessionSandbox(t)
	h := openOrFatal(t)
	s := fullIndexSession()
	armed := false
	fsTrace = func(op, p string) {
		if op == "rename" && strings.HasSuffix(p, ">"+indexFile) {
			armed = true
		}
	}
	t.Cleanup(func() { fsTrace = nil })
	stubFolderSync(t, func(*os.File) error {
		if armed {
			armed = false
			return syscall.EIO // the flush right after the commit rename
		}
		return nil
	})
	if err := h.Write(s); err == nil {
		t.Fatal("the write reported success though the flush after its commit failed")
	}
	fsTrace = nil
	var flushes int
	fsTrace = func(op, p string) {
		if op == "syncdir" && p == "." {
			flushes++
		}
	}
	// The same content again: nothing to write, the folder is flushed once.
	if err := h.Write(s); err != nil {
		t.Fatalf("the same content failed: %v", err)
	}
	if flushes != 1 {
		t.Errorf("the second write flushed the session folder %d times, want once", flushes)
	}
	flushes = 0
	if err := h.Write(s); err != nil {
		t.Fatal(err)
	}
	if flushes != 0 {
		t.Errorf("a third write flushed it %d more times, want none", flushes)
	}
}

// Network file systems are refused by the kernel's name for them; FUSE is not.
func TestNetworkFileSystemsAreRefusedAndFuseIsNot(t *testing.T) {
	for name, typ := range map[string]uint32{
		"NFS": 0x6969, "SMB": 0x517B, "CIFS": 0xFF534D42, "SMB2": 0xFE534D42, "9p": 0x01021997, "AFS": 0x5346414F, "Ceph": 0x00C36400,
	} {
		t.Run(name, func(t *testing.T) {
			sessionSandbox(t)
			stubFsType(t, typ)
			before := tree(t)
			if k := openKind(t); k != OpenNetwork {
				t.Fatalf("kind = %v, want OpenNetwork", k)
			}
			if tree(t) != before {
				t.Error("a refused start changed the folders")
			}
		})
	}
	t.Run("FUSE", func(t *testing.T) {
		sessionSandbox(t)
		stubFsType(t, 0x65735546) // FUSE_SUPER_MAGIC: Docker on a Mac
		openOrFatal(t)
	})
	t.Run("an ordinary file system", func(t *testing.T) {
		sessionSandbox(t)
		openOrFatal(t)
	})
}

// A lock file or an index wider than its owner is narrowed once the start is
// going ahead, and left alone when it is refused (TestARefusedStartChangesNothing).
func TestWiderModesAreNarrowedWhenTheStartGoesAhead(t *testing.T) {
	sessionSandbox(t)
	openOrFatal(t).Close()
	wide(t)
	// debris is not an unfinished change: a leftover file with no intent
	h := openOrFatal(t)
	_ = h
	for p, want := range map[string]os.FileMode{
		filepath.Dir(SessionsDir()):             0o700,
		SessionsDir():                           0o700,
		scratchDir():                            0o700,
		filepath.Join(scratchDir(), stagingDir): 0o700,
		testIndexPath():                         0o600,
		filepath.Join(SessionsDir(), ScratchIdentity+sessionLockExt): 0o600,
	} {
		fi, err := os.Lstat(p)
		if err != nil {
			t.Errorf("%s: %v", p, err)
			continue
		}
		if fi.Mode().Perm() != want {
			t.Errorf("%s is %v, want %v", p, fi.Mode().Perm(), want)
		}
	}
}

// A folder swapped for a link between the look at it and its use is not
// followed: the session folder is entered through the sessions folder's own
// root, so a link that leads out is refused, and what lies outside keeps its
// mode and its contents.
func TestALinkSwappedInAfterTheLookIsNotFollowed(t *testing.T) {
	sessionSandbox(t)
	openOrFatal(t).Close()
	outside := t.TempDir()
	if err := os.Chmod(outside, 0o777); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(sessionsParent(t), "moved-aside")
	openHook = func(name string) {
		if name != "folder-checked" {
			return
		}
		os.Rename(scratchDir(), moved)
		os.Symlink(outside, scratchDir())
	}
	t.Cleanup(func() { openHook = nil })
	h, err := OpenScratch(ChartsDir())
	if h != nil {
		h.Close()
		t.Fatal("the session opened through a link that leads outside")
	}
	if err == nil {
		t.Fatal("no refusal")
	}
	if fi, _ := os.Stat(outside); fi.Mode().Perm() != 0o777 {
		t.Errorf("the folder outside was changed to %v", fi.Mode().Perm())
	}
	if es, _ := os.ReadDir(outside); len(es) != 0 {
		t.Errorf("something was written outside: %v", es)
	}
}

func sessionsParent(t *testing.T) string { t.Helper(); return filepath.Dir(sandboxRoot()) }

// An index or a lock with a second name is never used: Sextile would read and
// write through a name it does not own.
func TestAHardLinkedIndexOrLockIsRefused(t *testing.T) {
	t.Run("the index", func(t *testing.T) {
		sessionSandbox(t)
		openOrFatal(t).Close()
		if err := os.Link(testIndexPath(), filepath.Join(t.TempDir(), "other-name")); err != nil {
			t.Skipf("no hard links here: %v", err)
		}
		if k := openKind(t); k != OpenIndex {
			t.Errorf("kind = %v, want OpenIndex", k)
		}
	})
	t.Run("the lock file", func(t *testing.T) {
		sessionSandbox(t)
		openOrFatal(t).Close()
		lock := filepath.Join(SessionsDir(), ScratchIdentity+sessionLockExt)
		if err := os.Link(lock, filepath.Join(t.TempDir(), "other-name")); err != nil {
			t.Skipf("no hard links here: %v", err)
		}
		if k := openKind(t); k != OpenLock {
			t.Errorf("kind = %v, want OpenLock", k)
		}
	})
}

// The session folder is made with exclusive creation: one that appears between
// the look and the make is the one opened, never replaced.
func TestTheSessionFolderIsMadeExclusively(t *testing.T) {
	sessionSandbox(t)
	// a first open makes the tree; then only the session folder and its lock go
	openOrFatal(t).Close()
	if err := os.RemoveAll(scratchDir()); err != nil {
		t.Fatal(err)
	}
	planted := "version: 1\nname: scratch\nfloating:\n  selected: true\n"
	openHook = func(name string) {
		if name == "folder-absent" {
			os.Mkdir(scratchDir(), 0o700)
			os.WriteFile(testIndexPath(), []byte(planted), 0o600)
		}
	}
	t.Cleanup(func() { openHook = nil })
	h := openOrFatal(t)
	if !h.Session().FloatingSelected {
		t.Error("the folder another window made was replaced by a new one")
	}
	if b, _ := os.ReadFile(testIndexPath()); string(b) != planted {
		t.Errorf("the planted index was overwritten:\n%s", b)
	}
}

// Several windows starting at once on an empty tree: each is either the one
// that holds scratch or told that another does; none fails another way, and
// what is left is a whole first generation.
func TestWindowsStartingTogetherOnAnEmptyTree(t *testing.T) {
	sessionSandbox(t)
	const n = 6
	var wg sync.WaitGroup
	codes := make([]int, n)
	outs := make([]string, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			out, _, code := runHelper(t, "open", "")
			codes[i], outs[i] = code, out
		}(i)
	}
	wg.Wait()
	for i := range codes {
		if codes[i] != 0 && !strings.Contains(outs[i], "another Sextile window holds") {
			t.Errorf("window %d: exit %d, said %q", i, codes[i], outs[i])
		}
	}
	b, err := os.ReadFile(testIndexPath())
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != formatIndex(Session{Name: "scratch"}) {
		t.Errorf("the index is not a whole first generation:\n%s", b)
	}
}

// A relative XDG_DATA_HOME is unset, as the XDG rules say: the sessions are
// never put where the program happened to start.
func TestARelativeDataHomeIsTreatedAsUnset(t *testing.T) {
	sessionSandbox(t)
	t.Setenv("XDG_DATA_HOME", "relative/data")
	want := filepath.Join(os.Getenv("HOME"), ".local", "share", "sextile", "sessions")
	if got := SessionsDir(); got != want {
		t.Errorf("SessionsDir() = %q, want %q", got, want)
	}
	t.Setenv("XDG_DATA_HOME", "")
	if got := SessionsDir(); got != want {
		t.Errorf("an empty XDG_DATA_HOME gives %q, want %q", got, want)
	}
}

// A line longer than the reader takes, in an index that is otherwise whole,
// opens nothing and writes nothing, through the whole open path: it is not
// taken for an empty index, which a later write would replace.
func TestAnIndexLineOverTheReadersLimitIsRefusedNotStartedEmpty(t *testing.T) {
	sessionSandbox(t)
	openOrFatal(t).Close()
	long := listSession()
	long.Name = "scratch"
	long.Slots[1].Chart.Name = strings.Repeat("N", (1<<20)+1024)
	text := formatIndex(long)
	if err := os.WriteFile(testIndexPath(), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	before := tree(t)
	if k := openKind(t); k != OpenIndex {
		t.Fatalf("kind = %v, want OpenIndex", k)
	}
	if tree(t) != before {
		t.Error("a refused index changed the folders")
	}
	if b, _ := os.ReadFile(testIndexPath()); string(b) != text {
		t.Error("the index with the long line was rewritten")
	}
}

// An index that exists and cannot be read (mode 000) is a refusal, never an
// empty start that the next write would put over the client's charts.
func TestAnUnreadableIndexIsRefusedNotStartedEmpty(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a mode 000 file")
	}
	sessionSandbox(t)
	h := openOrFatal(t)
	if err := h.Write(fullIndexSession()); err != nil {
		t.Fatal(err)
	}
	h.Close()
	if err := os.Chmod(testIndexPath(), 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(testIndexPath(), 0o600) })
	if k := openKind(t); k != OpenIndex {
		t.Fatalf("kind = %v, want OpenIndex", k)
	}
	if fi, err := os.Stat(testIndexPath()); err != nil || fi.Mode().Perm() != 0 {
		t.Errorf("the unreadable index was changed (%v, %v)", fi, err)
	}
	os.Chmod(testIndexPath(), 0o600)
	got, _, err := loadTestIndex(t)
	if err != nil || len(got.Slots) != len(fullIndexSession().Slots) {
		t.Errorf("the client's charts are not what was written: %v %d", err, len(got.Slots))
	}
}

// ---- the exchange: an outside writer inside the old window ---------------

func needExchange(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	r, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	os.WriteFile(filepath.Join(dir, "a"), []byte("a"), 0o600)
	os.WriteFile(filepath.Join(dir, "b"), []byte("b"), 0o600)
	if err := exchangeNames(r, "a", "b"); err != nil {
		t.Skipf("no atomic exchange here: %v", err)
	}
}

// A first generation is never written over an index that appeared where there
// was none, even at the last moment before its commit.
func TestAFirstGenerationNeverReplacesAnIndexThatAppeared(t *testing.T) {
	needExchange(t)
	sessionSandbox(t)
	outside := "version: 1\nname: scratch\nfloating:\n  selected: true\n"
	txnSeam = func(name string) {
		if name == "before-exchange" {
			os.MkdirAll(scratchDir(), 0o700)
			os.WriteFile(testIndexPath(), []byte(outside), 0o600)
		}
	}
	t.Cleanup(func() { txnSeam = nil })
	h2, err2 := OpenScratch(ChartsDir())
	if h2 != nil {
		h2.Close()
	}
	if err2 == nil {
		t.Error("a first generation replaced an index that appeared first")
	}
	if b, _ := os.ReadFile(testIndexPath()); string(b) != outside {
		t.Errorf("the index that appeared first was overwritten:\n%s", b)
	}
}

// loadTestIndexNoOpen reads the index on disk without taking the lock.
func loadTestIndexNoOpen(t *testing.T) (Session, bool, error) {
	t.Helper()
	b, err := os.ReadFile(testIndexPath())
	if err != nil {
		return Session{}, false, err
	}
	s, err := parseIndex(b)
	return s, err == nil, err
}

// ---- the probe is a write, and is treated as one -------------------------

// The probe file is taken away with the removal checked and its folder flushed
// after it, even where the start is then refused.
func TestTheProbesRemovalIsFlushed(t *testing.T) {
	sessionSandbox(t)
	stubFlock(t, func(int, int) error { return syscall.ENOTSUP })
	var order []string
	fsTraceOff := fsTrace
	fsTrace = nil
	t.Cleanup(func() { fsTrace = fsTraceOff })
	stubFolderSync(t, func(d *os.File) error {
		var names []string
		es, _ := os.ReadDir(sandboxRoot())
		for _, e := range es {
			names = append(names, e.Name())
		}
		order = append(order, strings.Join(names, ","))
		return nil
	})
	if k := openKind(t); k != OpenCannotLock {
		t.Fatalf("kind = %v, want OpenCannotLock", k)
	}
	// The last flush before the refusal sees no probe file in the folder.
	if len(order) < 2 {
		t.Fatalf("only %d flushes: %v", len(order), order)
	}
	if last := order[len(order)-1]; strings.Contains(last, ".sextile-probe") {
		t.Errorf("the folder was flushed while the probe was still in it: %q", last)
	}
}

// A probe that cannot be taken away refuses the start, and the start does not
// claim the folders are as they were.
func TestAProbeThatCannotBeTakenAwayRefusesTheStart(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root removes a file from a folder it cannot write")
	}
	sessionSandbox(t)
	dir := sandboxRoot()
	openHook = func(name string) {
		if name == "probe-created" {
			os.Chmod(dir, 0o500)
		}
	}
	t.Cleanup(func() { openHook = nil; os.Chmod(dir, 0o700) })
	h, err := OpenScratch(ChartsDir())
	if h != nil {
		h.Close()
		t.Fatal("the session opened though its probe file could not be taken away")
	}
	var oe *OpenError
	var le *LockError
	if !errors.As(err, &oe) || !errors.As(err, &le) || !strings.Contains(err.Error(), "could not be taken away") {
		t.Errorf("err = %v, want a refusal that says the test file stays", err)
	}
}

// A probe that was left behind (its process died at the seam) is taken away by
// the next start, and only a file of exactly its name.
func TestAProbeKilledAtItsSeamIsCleanedByTheNextStart(t *testing.T) {
	sessionSandbox(t)
	dir := sandboxRoot()
	os.WriteFile(filepath.Join(dir, ".sextile-probe-notahexname"), []byte("mine"), 0o600)
	os.WriteFile(filepath.Join(dir, "keep.txt"), []byte("mine"), 0o600)
	if out, killed, code := runHelper(t, "open", "probe-created"); !killed {
		t.Fatalf("the probe was not killed at its seam (exit %d, said %q)", code, out)
	}
	stale, _ := filepath.Glob(filepath.Join(dir, ".sextile-probe-????????????????"))
	if len(stale) != 1 {
		t.Fatalf("the killed start left %v, want one probe file", stale)
	}
	ageProbes(t, stale, 11*time.Minute)
	openOrFatal(t)
	if left, _ := filepath.Glob(filepath.Join(dir, ".sextile-probe-????????????????")); len(left) != 0 {
		t.Errorf("the next start left %v", left)
	}
	for _, keep := range []string{".sextile-probe-notahexname", "keep.txt"} {
		if b, err := os.ReadFile(filepath.Join(dir, keep)); err != nil || string(b) != "mine" {
			t.Errorf("%s was touched (%v)", keep, err)
		}
	}
}

// ---- the lock: only an accepted session touches it ------------------------

func lockPath() string { return filepath.Join(SessionsDir(), ScratchIdentity+sessionLockExt) }

// A malformed session is refused without a lock left behind that the start made,
// and with a lock that was there its bytes and its mode as they were.
func TestARefusedStartLeavesNoLockItMadeAndRewritesNoPID(t *testing.T) {
	bad := "version: 1\nname: scratch\nfloating:\n  selected: false\nfuture: yes\n"
	t.Run("no lock before", func(t *testing.T) {
		sessionSandbox(t)
		openOrFatal(t).Close()
		os.Remove(lockPath())
		os.WriteFile(testIndexPath(), []byte(bad), 0o600)
		before := tree(t)
		if k := openKind(t); k != OpenIndex {
			t.Fatalf("kind = %v, want OpenIndex", k)
		}
		if _, err := os.Lstat(lockPath()); !os.IsNotExist(err) {
			t.Errorf("a lock file made by a refused start was left (stat err %v)", err)
		}
		if after := tree(t); after != before {
			t.Errorf("a refused start changed the folders:\n%s\n%s", before, after)
		}
	})
	t.Run("a lock there", func(t *testing.T) {
		sessionSandbox(t)
		openOrFatal(t).Close()
		os.WriteFile(lockPath(), []byte("4242\n"), 0o644)
		os.Chmod(lockPath(), 0o644)
		os.WriteFile(testIndexPath(), []byte(bad), 0o600)
		if k := openKind(t); k != OpenIndex {
			t.Fatalf("kind = %v, want OpenIndex", k)
		}
		if b, _ := os.ReadFile(lockPath()); string(b) != "4242\n" {
			t.Errorf("the lock file's bytes changed to %q", b)
		}
		if fi, _ := os.Stat(lockPath()); fi.Mode().Perm() != 0o644 {
			t.Errorf("the lock file's mode changed to %v", fi.Mode().Perm())
		}
	})
	t.Run("an accepted start writes its pid", func(t *testing.T) {
		sessionSandbox(t)
		openOrFatal(t)
		if b, _ := os.ReadFile(lockPath()); string(b) != fmt.Sprintf("%d\n", os.Getpid()) {
			t.Errorf("the lock file holds %q, want this process's pid", b)
		}
	})
}

// ---- the parent folders are entered through roots -------------------------

// sextile/ and sessions/ swapped for a link between the look and the open are
// not followed out of the tree: nothing is made in what the link points at.
func TestAParentSwappedForALinkAfterTheLookIsNotFollowed(t *testing.T) {
	for _, parent := range []string{"sextile", "sessions"} {
		t.Run(parent, func(t *testing.T) {
			sessionSandbox(t)
			openOrFatal(t).Close()
			outside := t.TempDir()
			os.Chmod(outside, 0o777)
			target := filepath.Join(os.Getenv("XDG_DATA_HOME"), "sextile")
			if parent == "sessions" {
				target = SessionsDir()
			}
			moved := target + ".moved"
			openHook = func(name string) {
				if name == parent+"-checked" {
					os.Rename(target, moved)
					os.Symlink(outside, target)
				}
			}
			t.Cleanup(func() { openHook = nil })
			h, err := OpenScratch(ChartsDir())
			if h != nil {
				h.Close()
				t.Fatalf("the session opened through a %s that is now a link", parent)
			}
			if err == nil {
				t.Fatal("no refusal")
			}
			if es, _ := os.ReadDir(outside); len(es) != 0 {
				t.Errorf("something was made outside: %v", es)
			}
			if fi, _ := os.Stat(outside); fi.Mode().Perm() != 0o777 {
				t.Errorf("the folder outside was changed to %v", fi.Mode().Perm())
			}
		})
	}
}

// ---- two failures after a commit, then a write -----------------------------

// A commit lands, its flush fails, and the recovery's flush fails too. The
// window must not take the committed index for an outside edit: the next write
// recovers it, adopts it, and goes ahead.
func TestTwoFlushFailuresAfterACommitDoNotWedgeTheNextWrite(t *testing.T) {
	sessionSandbox(t)
	h := openOrFatal(t)
	a := fullIndexSession()
	b := helperNewSession()
	armed := false
	fsTrace = func(op, p string) {
		if op == "rename" && strings.HasSuffix(p, ">"+indexFile) {
			armed = true
		}
	}
	t.Cleanup(func() { fsTrace = nil })
	fails := 0
	stubFolderSync(t, func(*os.File) error {
		if armed && fails < 2 {
			fails++
			return syscall.EIO
		}
		return nil
	})
	if err := h.Write(a); err == nil {
		t.Fatal("the write reported success though two flushes failed")
	}
	if fails != 2 {
		t.Fatalf("%d flushes failed, want the commit's and the recovery's", fails)
	}
	if err := h.Write(b); err != nil {
		t.Fatalf("the next write was refused: %v", err)
	}
	got, ok, err := loadTestIndexNoOpen(t)
	if err != nil || !ok || !reflect.DeepEqual(got.Actions, b.Actions) {
		t.Errorf("the index is not B: ok %v err %v actions %q", ok, err, got.Actions)
	}
}
