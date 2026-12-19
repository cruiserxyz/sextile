package astrolog

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// TestEachRunHasItsOwnTempFolder holds that a run's temp files live in a
// folder of its own, private like the folder it is in, whose lock file the run
// holds: another open of it cannot take the lock.
func TestEachRunHasItsOwnTempFolder(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	base, err := PrivateTempBase()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(base) != filepath.Join(cache, "sextile", "tmp") || !strings.HasPrefix(filepath.Base(base), "run-") {
		t.Fatalf("the temp folder is %s", base)
	}
	if again, _ := PrivateTempBase(); again != base {
		t.Errorf("a second ask gave another folder: %s, then %s", base, again)
	}
	for _, d := range []string{base, filepath.Dir(base)} {
		if fi, err := os.Stat(d); err != nil || fi.Mode().Perm() != 0o700 {
			t.Errorf("%s: %v", d, err)
		}
	}
	if took, err := takeLock(filepath.Join(base, runLockName)); err != nil || took {
		t.Errorf("the run's own lock could be taken (%v)", err)
	}
	if err := RemoveRunTemp(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(base); !os.IsNotExist(err) {
		t.Errorf("the run's folder is still there at its end: %v", err)
	}
}

// TestTheSweepRemovesOnlyRunsThatEnded holds the operator's rule for a picture
// left by a kill (2026-12-10): a start removes the folder of a run that ended,
// whose lock nobody holds, and keeps every live run's, its own and another's,
// a folder whose run has not made its lock yet, and one a run is making and
// has not locked yet (new-, its lock file there and not held).
func TestTheSweepRemovesOnlyRunsThatEnded(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	own, err := PrivateTempBase()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = RemoveRunTemp() })
	tmp := filepath.Dir(own)
	folders := map[string]bool{"run-ended": false, "run-live": true, "run-starting": true, "new-being-made": true, "not-a-run": true, filepath.Base(own): true}
	for name := range folders {
		d := filepath.Join(tmp, name)
		if err := os.MkdirAll(filepath.Join(d, "sextile-preview-1"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "sextile-preview-1", "sextile-chart.png"), []byte("chart"), 0o600); err != nil {
			t.Fatal(err)
		}
		if name != "run-starting" && name != filepath.Base(own) {
			if err := os.WriteFile(filepath.Join(d, runLockName), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	// A live run holds its lock: here an open of the file this test keeps.
	live, err := os.Open(filepath.Join(tmp, "run-live", runLockName))
	if err != nil {
		t.Fatal(err)
	}
	defer live.Close()
	if err := syscall.Flock(int(live.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	if err := SweepEndedRuns(); err != nil {
		t.Fatal(err)
	}
	for name, kept := range folders {
		if _, err := os.Stat(filepath.Join(tmp, name)); (err == nil) != kept {
			t.Errorf("%s: kept %v, want %v", name, err == nil, kept)
		}
	}
}

// takeLock says whether the lock on path could be taken, and lets it go.
func takeLock(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil, nil
}

// TestTheSweepAndTheEndMakeNothing holds that a start that must change
// nothing (a settings file Sextile cannot use) makes no folder: the sweep and
// the end only read and remove. A temp folder behind a link is not swept.
func TestTheSweepAndTheEndMakeNothing(t *testing.T) {
	cache := filepath.Join(t.TempDir(), "cache")
	t.Setenv("XDG_CACHE_HOME", cache)
	if err := SweepEndedRuns(); err != nil {
		t.Fatal(err)
	}
	if err := RemoveRunTemp(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(cache); !os.IsNotExist(err) {
		t.Errorf("the sweep and the end made %s: %v", cache, err)
	}

	elsewhere := t.TempDir()
	ended := filepath.Join(elsewhere, "run-ended")
	if err := os.MkdirAll(ended, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ended, runLockName), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(cache, "sextile"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(elsewhere, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(cache, "sextile", "tmp")); err != nil {
		t.Fatal(err)
	}
	if err := SweepEndedRuns(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(ended); err != nil {
		t.Errorf("a run folder behind a link was swept: %v", err)
	}
}

// A cache base in a folder anyone may write in is swept only when it is a
// real folder of this user's, as the start holds it: a link there to another
// tree is not followed.
func TestTheSweepFollowsNoLinkedBaseInASharedFolder(t *testing.T) {
	shared := t.TempDir()
	if err := os.Chmod(shared, 0o1777); err != nil {
		t.Fatal(err)
	}
	target := t.TempDir()
	ended := filepath.Join(target, "sextile", "tmp", "run-ended")
	if err := os.MkdirAll(ended, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Dir(ended), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ended, runLockName), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(shared, "cache")
	if err := os.Symlink(target, base); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CACHE_HOME", base)
	if err := SweepEndedRuns(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(ended); err != nil {
		t.Errorf("a run folder behind a linked base in a shared folder was swept: %v", err)
	}
}

// Under a folder anyone may write in without the sticky bit, anyone may
// replace the base between the lock and the removal: nothing is swept there.
func TestTheSweepLeavesABaseInAnOpenFolder(t *testing.T) {
	open := t.TempDir()
	if err := os.Chmod(open, 0o777); err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(open, "cache")
	ended := filepath.Join(base, "sextile", "tmp", "run-ended")
	if err := os.MkdirAll(ended, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ended, runLockName), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CACHE_HOME", base)
	if err := SweepEndedRuns(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(ended); err != nil {
		t.Errorf("a run folder under an open folder was swept: %v", err)
	}
}

// A run's folder its end could not empty keeps its lock, so the next start's
// sweep takes it.
func TestARunLeftBehindIsSweptLater(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", filepath.Join(t.TempDir(), "cache"))
	dir, err := PrivateTempBase()
	if err != nil {
		t.Fatal(err)
	}
	stuck := filepath.Join(dir, "preview")
	if err := os.MkdirAll(stuck, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stuck, "chart.png"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(stuck, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(stuck, 0o700) })
	if err := RemoveRunTemp(); err == nil {
		t.Fatal("the end emptied a folder it could not write in")
	}
	if _, err := os.Stat(filepath.Join(dir, runLockName)); err != nil {
		t.Fatalf("the end took the lock of a folder it left: %v", err)
	}
	if err := os.Chmod(stuck, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := SweepEndedRuns(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("the sweep left the run's folder: %v", err)
	}
}
