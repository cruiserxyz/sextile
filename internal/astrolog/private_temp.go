package astrolog

import (
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
)

// PrivateTempError is a private temp folder that could not be made: Dir is
// the cache folder it was to go in ("" when HOME gives no place for one), and
// Err the system's reason.
type PrivateTempError struct {
	Dir string
	Err error
}

func (e *PrivateTempError) Error() string {
	if e.Dir == "" {
		return "astrolog: no private temp folder: " + e.Err.Error()
	}
	return "astrolog: private temp folder in " + e.Dir + ": " + e.Err.Error()
}

func (e *PrivateTempError) Unwrap() error { return e.Err }

// PrivateTempBase is the folder every temp file and folder of this run of
// Sextile lives in: a run-<N> folder of its own in $XDG_CACHE_HOME/sextile/tmp,
// else in $HOME/.cache/sextile/tmp, both mode 0700. The run holds a lock on the
// folder's lock file for as long as it lives, so a start removes what a run
// that ended left (SweepEndedRuns) and never a live run's files, whatever
// process ids the two runs see.
// It is never the system temp folder, so a TMPDIR that points into a charts
// folder cannot put a copy of a chart there. A folder that cannot be made is
// a *PrivateTempError.
func PrivateTempBase() (string, error) {
	base, err := cacheBase()
	if err != nil {
		return "", err
	}
	fail := func(err error) (string, error) { return "", &PrivateTempError{Dir: base, Err: err} }
	if err := os.MkdirAll(base, 0o700); err != nil {
		return fail(err)
	}
	// A base in a folder anyone may write in (the image's /tmp/sextile-cache)
	// could have been made by someone else, or be a link into a charts
	// folder: there it must be a real folder of this user's own.
	if err := ownBaseInSharedFolder(base); err != nil {
		return fail(err)
	}
	// The cache base is the user's, and may be a link. The two folders below
	// it are Sextile's: real folders, never followed through a link, and the
	// last one private.
	dir := base
	for _, part := range []string{"sextile", "tmp"} {
		dir = filepath.Join(dir, part)
		if err := os.Mkdir(dir, 0o700); err != nil && !os.IsExist(err) {
			return fail(err)
		}
		fi, err := os.Lstat(dir)
		if err != nil {
			return fail(err)
		}
		if !fi.IsDir() {
			return fail(fmt.Errorf("%s is a link or not a folder", dir))
		}
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return fail(err)
	}
	run, err := ownRun(dir)
	if err != nil {
		return fail(err)
	}
	return run, nil
}

// runLockName is the file in a run's folder its run holds locked.
const runLockName = "lock"

// runFolder is a run's folder and the open lock file that keeps it.
type runFolder struct {
	dir  string
	lock *os.File
}

// runs holds this process's run folder in each temp folder it was asked for.
var (
	runsMu sync.Mutex
	runs   = map[string]runFolder{}
)

// ownRun is this run's folder in tmp: made and locked on first use, and made
// again if it was removed.
func ownRun(tmp string) (string, error) {
	runsMu.Lock()
	defer runsMu.Unlock()
	if r, ok := runs[tmp]; ok {
		if _, err := os.Stat(filepath.Join(r.dir, runLockName)); err == nil {
			return r.dir, nil
		}
		_ = r.lock.Close()
		delete(runs, tmp)
	}
	// The folder is made and locked under a name the sweep does not read,
	// then given its run- name: a sweep never sees a run folder unlocked.
	made, err := newRunFolder(tmp)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(tmp, "run-"+strings.TrimPrefix(filepath.Base(made), "new-"))
	f, err := os.OpenFile(filepath.Join(made, runLockName), os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err == nil {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	}
	if err == nil {
		err = os.Rename(made, dir)
	}
	if err != nil {
		if f != nil {
			_ = f.Close()
		}
		_ = os.RemoveAll(made)
		return "", err
	}
	runs[tmp] = runFolder{dir: dir, lock: f}
	return dir, nil
}

// newRunFolder makes a run's folder in tmp under its first name. Its random
// number has one length: the path is in the calls the Log shows, and a name of
// varying length (os.MkdirTemp's) would wrap the same call differently from
// one run to the next.
func newRunFolder(tmp string) (string, error) {
	for range 10 {
		dir := filepath.Join(tmp, fmt.Sprintf("new-%010d", rand.Uint32()))
		err := os.Mkdir(dir, 0o700)
		if err == nil {
			return dir, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
	}
	return "", errors.New("no free folder name")
}

// cacheBase is $XDG_CACHE_HOME, else $HOME/.cache.
func cacheBase() (string, error) {
	base := os.Getenv("XDG_CACHE_HOME")
	if !filepath.IsAbs(base) {
		home := os.Getenv("HOME")
		if !filepath.IsAbs(home) {
			return "", &PrivateTempError{Err: ErrHomeNotAbsolute}
		}
		base = filepath.Join(home, ".cache")
	}
	return base, nil
}

// SweepEndedRuns removes the folders of the runs that ended, a kill or a crash
// included: a folder whose lock file it can lock. A live run's folder is
// kept, this one's and any other's, in this process's namespace or another's.
// A folder with no lock file yet (a run starting) is kept too.
func SweepEndedRuns() error {
	base, err := cacheBase()
	if err != nil {
		return err
	}
	// It makes nothing, changes no mode and follows no link Sextile did not
	// make: a base in a folder anyone may write in must be a real folder of
	// this user's (as PrivateTempBase holds it), and only a temp folder that
	// is a real private folder of this user's, made by a run before, is swept.
	if parent, err := os.Stat(filepath.Dir(base)); err == nil && parent.Mode().Perm()&0o002 != 0 {
		// without the sticky bit anyone may replace the base between the
		// lock and the removal: nothing is swept there
		if parent.Mode()&os.ModeSticky == 0 {
			return nil
		}
		fi, err := os.Lstat(base)
		if err != nil || !ownRealFolder(fi) {
			return nil
		}
	}
	tmp := filepath.Join(base, "sextile", "tmp")
	for _, d := range []string{filepath.Dir(tmp), tmp} {
		fi, err := os.Lstat(d)
		if err != nil || !fi.IsDir() {
			return nil
		}
	}
	if fi, _ := os.Lstat(tmp); !ownRealFolder(fi) || fi.Mode().Perm() != 0o700 {
		return nil
	}
	entries, err := os.ReadDir(tmp)
	if err != nil {
		return err
	}
	runsMu.Lock()
	defer runsMu.Unlock()
	own := map[string]bool{}
	for _, r := range runs {
		own[r.dir] = true
	}
	var first error
	for _, e := range entries {
		dir := filepath.Join(tmp, e.Name())
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "run-") || own[dir] {
			continue
		}
		if err := removeEnded(dir); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// removeEnded removes a run folder whose lock it can take, holding the lock
// while it does.
func removeEnded(dir string) error {
	f, err := os.Open(filepath.Join(dir, runLockName))
	if err != nil {
		return nil
	}
	defer f.Close()
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return nil
	}
	return os.RemoveAll(dir)
}

// RemoveRunTemp removes this run's temp folders, at the end of the run. It
// makes none: a run that made none removes nothing.
func RemoveRunTemp() error {
	runsMu.Lock()
	defer runsMu.Unlock()
	var first error
	for tmp, r := range runs {
		// the lock goes last: a folder left behind keeps it, so the next
		// start's sweep takes the folder
		if err := removeAllBut(r.dir, runLockName); err != nil {
			if first == nil {
				first = err
			}
		} else if err := os.RemoveAll(r.dir); err != nil && first == nil {
			first = err
		}
		_ = r.lock.Close()
		delete(runs, tmp)
	}
	return first
}

// ErrHomeNotAbsolute is a HOME that gives no place for a cache folder.
var ErrHomeNotAbsolute = errors.New("HOME is not an absolute path")

// ownRealFolder says fi is a folder, not a link, owned by this user.
func ownRealFolder(fi os.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && fi.IsDir() && fi.Mode()&os.ModeSymlink == 0 && int(st.Uid) == os.Getuid()
}

// ownBaseInSharedFolder refuses a cache base whose parent anyone may write in,
// unless the base is a real folder (not a link) owned by this user.
func ownBaseInSharedFolder(base string) error {
	parent, err := os.Stat(filepath.Dir(base))
	if err != nil || parent.Mode().Perm()&0o002 == 0 {
		return err
	}
	fi, err := os.Lstat(base)
	if err != nil {
		return err
	}
	if !ownRealFolder(fi) {
		return fmt.Errorf("%s is not a folder of this user's own", base)
	}
	// Its own, but others may write in it: they could swap what lies below.
	if fi.Mode().Perm()&0o022 != 0 {
		return os.Chmod(base, fi.Mode().Perm()&^0o077)
	}
	return nil
}

// privateTempDir is os.MkdirTemp in PrivateTempBase. A folder that cannot be
// made there is a *PrivateTempError too.
func privateTempDir(pattern string) (string, error) {
	base, err := PrivateTempBase()
	if err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(base, pattern)
	if err != nil {
		return "", &PrivateTempError{Dir: base, Err: err}
	}
	return dir, nil
}

// removeAllBut removes everything in dir except the entry named keep.
func removeAllBut(dir, keep string) error {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var first error
	for _, e := range entries {
		if e.Name() == keep {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil && first == nil {
			first = err
		}
	}
	return first
}
