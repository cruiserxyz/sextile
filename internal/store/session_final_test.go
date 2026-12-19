package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func openErr(t *testing.T) *OpenError {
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
	return oe
}

// ---- a place without an atomic swap is refused at the start ---------------

func TestAPlaceWithoutAnAtomicSwapIsRefusedAndLeavesNothing(t *testing.T) {
	for _, which := range []string{"exchange", "no-replace"} {
		t.Run(which, func(t *testing.T) {
			sessionSandbox(t)
			prevX, prevN := exchangeFn, renameNoReplaceFn
			t.Cleanup(func() { exchangeFn, renameNoReplaceFn = prevX, prevN })
			if which == "exchange" {
				exchangeFn = func(*os.Root, string, string) error { return errNoExchange }
			} else {
				renameNoReplaceFn = func(*os.Root, string, string) error { return errNoExchange }
			}
			before := tree(t)
			oe := openErr(t)
			if oe.Kind != OpenCannotSync || !errors.Is(oe, ErrNoAtomicSwap) {
				t.Errorf("refused as %v (%v), want OpenCannotSync with ErrNoAtomicSwap", oe.Kind, oe.Err)
			}
			if oe.Changed {
				t.Error("the refusal says the folders were changed")
			}
			if after := tree(t); after != before {
				t.Errorf("the refused start left something behind:\n%s\n%s", before, after)
			}
		})
	}
}

// ---- N4: a failed staging is not a commit ----------------------------------

func TestAnOutsideWriteOfTheBytesOfAFailedStagingIsNotAdopted(t *testing.T) {
	sessionSandbox(t)
	h := openOrFatal(t)
	a := fullIndexSession()
	armed := false
	txnSeam = func(name string) {
		if name == "staged" {
			armed = true
		}
	}
	t.Cleanup(func() { txnSeam = nil })
	// Fail only the flush that follows the staging of A.
	stubFolderSync(t, func(*os.File) error {
		if armed {
			armed = false
			return syscall.EIO
		}
		return nil
	})
	if err := h.Write(a); err == nil {
		t.Fatal("the write reported success though its staging failed")
	}
	txnSeam = nil
	// Someone else now writes exactly the bytes of A.
	if err := os.WriteFile(testIndexPath(), []byte(writtenIndex(a)), 0o600); err != nil {
		t.Fatal(err)
	}
	// It is not taken for the window's own: the next write keeps it.
	if err := h.Write(helperNewSession()); err != nil {
		t.Fatalf("the write answered %v", err)
	}
	indexIs(t, helperNewSession())
	oneKept(t, writtenIndex(a))
}

// ---- N5: a stale probe is only ever a regular file -------------------------

func TestOnlyARegularFileIsTakenAsAStaleProbe(t *testing.T) {
	sessionSandbox(t)
	dir := sandboxRoot()
	os.MkdirAll(dir, 0o700)
	// Every entry reads as of unknown type, as on a file system with no d_type.
	prev := dirEntries
	dirEntries = func(d *os.File) ([]fs.DirEntry, error) {
		es, err := d.ReadDir(-1)
		for i := range es {
			es[i] = unknownType{es[i]}
		}
		return es, err
	}
	t.Cleanup(func() { dirEntries = prev })
	fifo := filepath.Join(dir, ".sextile-probe-0000000000000001")
	link := filepath.Join(dir, ".sextile-probe-0000000000000002")
	emptyDir := filepath.Join(dir, ".sextile-probe-0000000000000003")
	file := filepath.Join(dir, ".sextile-probe-0000000000000004")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skip(err)
	}
	os.Symlink("elsewhere", link)
	os.Mkdir(emptyDir, 0o700)
	os.WriteFile(file, []byte("x"), 0o600)
	ageProbes(t, []string{fifo, emptyDir, file}, 11*time.Minute)
	openOrFatal(t)
	for _, p := range []string{fifo, link, emptyDir} {
		if _, err := os.Lstat(p); err != nil {
			t.Errorf("%s was removed (%v)", filepath.Base(p), err)
		}
	}
	if _, err := os.Lstat(file); err == nil {
		t.Error("the stale regular probe was not removed")
	}
}

type unknownType struct{ fs.DirEntry }

func (unknownType) Type() fs.FileMode { return 0 }

// ---- N6: the refusal says the session was changed when it was --------------

func TestARefusalSaysChangedExactlyWhenSomethingWas(t *testing.T) {
	t.Run("nothing touched", func(t *testing.T) {
		sessionSandbox(t)
		stubFsType(t, 0x6969)
		if oe := openErr(t); oe.Changed {
			t.Error("Changed on a refusal that made nothing")
		}
	})
	t.Run("malformed index, no lock before", func(t *testing.T) {
		sessionSandbox(t)
		openOrFatal(t).Close()
		os.Remove(lockPath())
		os.WriteFile(testIndexPath(), []byte("version: 1\nname: scratch\nfuture: yes\n"), 0o600)
		if oe := openErr(t); oe.Kind != OpenIndex || oe.Changed {
			t.Errorf("kind %v, Changed %v; want OpenIndex untouched", oe.Kind, oe.Changed)
		}
	})
	t.Run("folder flush fails after the folder was made", func(t *testing.T) {
		sessionSandbox(t)
		os.MkdirAll(SessionsDir(), 0o700)
		stubFolderSync(t, func(*os.File) error {
			if _, err := os.Lstat(scratchDir()); err == nil {
				return syscall.EIO
			}
			return nil
		})
		oe := openErr(t)
		if oe.Kind != OpenCannotSync || !oe.Changed {
			t.Errorf("kind %v, Changed %v; want OpenCannotSync changed", oe.Kind, oe.Changed)
		}
	})
	t.Run("recovery ran and a later step failed", func(t *testing.T) {
		sessionSandbox(t)
		openOrFatal(t).Close()
		stale := filepath.Join(scratchDir(), stagingDir)
		os.MkdirAll(stale, 0o700)
		os.WriteFile(filepath.Join(stale, "i-debris"), []byte("half"), 0o600)
		recordHolderHook = func() error { return syscall.EIO }
		t.Cleanup(func() { recordHolderHook = nil })
		if oe := openErr(t); oe.Kind != OpenLock || !oe.Changed {
			t.Errorf("kind %v, Changed %v; want OpenLock changed", oe.Kind, oe.Changed)
		}
		if _, err := os.Lstat(filepath.Join(stale, "i-debris")); err == nil {
			t.Error("recovery did not run: the test proves nothing")
		}
	})
	t.Run("first generation made, then the pid write fails", func(t *testing.T) {
		sessionSandbox(t)
		os.MkdirAll(SessionsDir(), 0o700)
		recordHolderHook = func() error { return syscall.EIO }
		t.Cleanup(func() { recordHolderHook = nil })
		if oe := openErr(t); oe.Kind != OpenLock || !oe.Changed {
			t.Errorf("kind %v, Changed %v; want OpenLock changed", oe.Kind, oe.Changed)
		}
		if _, err := os.Lstat(testIndexPath()); err != nil {
			t.Error("no first generation was made: the test proves nothing")
		}
	})
	t.Run("the lock it made cannot be taken back", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root can remove it")
		}
		sessionSandbox(t)
		openOrFatal(t).Close()
		os.Remove(lockPath())
		os.WriteFile(testIndexPath(), []byte("version: 1\nname: scratch\nfuture: yes\n"), 0o600)
		openHook = func(name string) {
			if name == "lock-taken" {
				os.Chmod(SessionsDir(), 0o500)
			}
		}
		t.Cleanup(func() { openHook = nil; os.Chmod(SessionsDir(), 0o700) })
		if oe := openErr(t); oe.Kind != OpenIndex || !oe.Changed {
			t.Errorf("kind %v, Changed %v; want OpenIndex changed (the lock stays)", oe.Kind, oe.Changed)
		}
	})
}

// ---- S-D3: a link that stays inside the root is refused too ---------------

func TestALinkInsideTheRootIsRefusedForTheParents(t *testing.T) {
	for _, parent := range []string{"sextile", "sessions"} {
		t.Run(parent, func(t *testing.T) {
			sessionSandbox(t)
			openOrFatal(t).Close()
			target := filepath.Join(os.Getenv("XDG_DATA_HOME"), "sextile")
			if parent == "sessions" {
				target = SessionsDir()
			}
			real := target + "-real"
			if err := os.Rename(target, real); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Base(real), target); err != nil {
				t.Fatal(err)
			}
			h, err := OpenScratch(ChartsDir())
			if h != nil {
				h.Close()
				t.Fatalf("the session opened through %s, a link to a folder beside it", parent)
			}
			if err == nil {
				t.Fatal("no refusal")
			}
		})
	}
}

// ---- S-C1: macOS names ----------------------------------------------------

func TestFileSystemNamesOfNetworkDisksAreRefused(t *testing.T) {
	for _, n := range []string{"nfs", "smbfs", "afpfs", "webdav", "cifs"} {
		if !isNetworkFSName(n) {
			t.Errorf("%q is not refused", n)
		}
	}
	for _, n := range []string{"apfs", "hfs", "ext4", "", "osxfuse", "macfuse"} {
		if isNetworkFSName(n) {
			t.Errorf("%q is refused", n)
		}
	}
	sessionSandbox(t)
	prev := fsTypeName
	fsTypeName = func(string) (string, error) { return "smbfs", nil }
	t.Cleanup(func() { fsTypeName = prev })
	before := tree(t)
	if oe := openErr(t); oe.Kind != OpenNetwork || oe.Changed {
		t.Errorf("kind %v, Changed %v; want OpenNetwork untouched", oe.Kind, oe.Changed)
	}
	if tree(t) != before {
		t.Error("the refusal left something behind")
	}
}

// ---- two windows starting together: a probe is only stale when old ---------

func ageProbes(t *testing.T, paths []string, age time.Duration) {
	t.Helper()
	at := time.Now().Add(-age)
	for _, p := range paths {
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
}

// A probe another window made a moment ago is at work, not left behind: this
// start's cleanup leaves it, and one that is eleven minutes old is taken away.
func TestAFreshProbeOfAnotherWindowSurvivesTheCleanupAndAnOldOneDoesNot(t *testing.T) {
	sessionSandbox(t)
	dir := sandboxRoot()
	os.MkdirAll(dir, 0o700)
	fresh := filepath.Join(dir, ".sextile-probe-00000000000000f1")
	old := filepath.Join(dir, ".sextile-probe-00000000000000f2")
	edge := filepath.Join(dir, ".sextile-probe-00000000000000f3")
	for _, p := range []string{fresh, old, edge} {
		os.WriteFile(p, []byte("x"), 0o600)
	}
	ageProbes(t, []string{old}, 11*time.Minute)
	ageProbes(t, []string{edge}, 9*time.Minute)
	openOrFatal(t)
	if _, err := os.Lstat(fresh); err != nil {
		t.Errorf("a fresh probe of another window was removed (%v)", err)
	}
	if _, err := os.Lstat(edge); err != nil {
		t.Errorf("a probe nine minutes old was removed (%v)", err)
	}
	if _, err := os.Lstat(old); err == nil {
		t.Error("a probe eleven minutes old was not removed")
	}
}

// A window whose own probe is gone before it takes it away (another window's
// cleanup got it) starts normally, for the lock probe and for the exchange pair.
func TestAWindowWhoseOwnProbeVanishesStartsNormally(t *testing.T) {
	t.Run("lock probe", func(t *testing.T) {
		sessionSandbox(t)
		openHook = func(name string) {
			if name == "probe-checked" {
				es, _ := filepath.Glob(filepath.Join(sandboxRoot(), ".sextile-probe-????????????????"))
				for _, e := range es {
					os.Remove(e)
				}
			}
		}
		t.Cleanup(func() { openHook = nil })
		openOrFatal(t)
	})
	t.Run("exchange pair", func(t *testing.T) {
		sessionSandbox(t)
		prev := renameNoReplaceFn
		renameNoReplaceFn = func(r *os.Root, from, to string) error {
			err := prev(r, from, to)
			if strings.HasPrefix(to, ".sextile-probe-") {
				es, _ := filepath.Glob(filepath.Join(sandboxRoot(), ".sextile-probe-????????????????"))
				for _, e := range es {
					os.Remove(e)
				}
			}
			return err
		}
		t.Cleanup(func() { renameNoReplaceFn = prev })
		openOrFatal(t)
	})
}
