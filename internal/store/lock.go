package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"syscall"
	"time"
)

// lock.go is the lock of ground rule 1: one writer per session. One exclusive
// flock on sessions/<identity>.lock, taken before recovery and the first read
// and held until the process exits: the operating system drops it when the
// holder dies, however it dies, so there is no stale lock and no takeover to
// design.
//
// The lock file only ever holds the holder's process id. It is not a chart
// file and never touches the charts folder. A link, a folder, a FIFO or a file
// with a second name where the lock file should be refuses the open rather than
// being followed or written.

const (
	// maxLockPID is the largest process id Linux hands out (pid_max, 2^22). A
	// larger number in the lock file is not a pid and is not shown as one.
	maxLockPID = 4194304
)

// sessionLockFault lets the process-level tests break the lock on purpose. It
// is set only with -ldflags "-X github.com/cruiserxyz/sextile/internal/store.sessionLockFault=...",
// by a test building its own binary; no environment variable in the shipped
// binary controls the lock. "ENOTSUP" makes flock answer as an unsupported
// filesystem would; "pidwrite" makes writing the holder pid fail.
var sessionLockFault string

// flock is syscall.Flock; tests swap it to answer with an errno the host's
// filesystem will not.
var flock = syscall.Flock

// LockKind says why the lock could not be had, so the screen can say what to do.
type LockKind int

const (
	// LockUnsafe: the lock path is a symlink, a directory, a FIFO or any file
	// that is not a regular file with one name. Nothing was written to it.
	LockUnsafe LockKind = iota + 1
	// LockOpen: the lock file could not be created or opened.
	LockOpen
	// LockFlock: flock failed for a reason other than "someone holds it" or "this
	// filesystem cannot lock".
	LockFlock
	// LockRecord: the lock was taken but the holder pid could not be written.
	LockRecord
)

// LockHeldError is the answer when another process holds the lock. PID is the
// holder's process id as the lock file records it, or 0 when the file does not
// hold exactly one valid pid.
type LockHeldError struct{ PID int }

func (e *LockHeldError) Error() string {
	if e.PID > 0 {
		return fmt.Sprintf("another Sextile window holds this session (process %d)", e.PID)
	}
	return "another Sextile window holds this session"
}

// LockError is every other reason the launch must not go on.
type LockError struct {
	Kind LockKind
	Path string
	Err  error
}

func (e *LockError) Error() string {
	if e.Err == nil {
		return fmt.Sprintf("lock file %s is not safe to use", e.Path)
	}
	return fmt.Sprintf("lock file %s: %v", e.Path, e.Err)
}

func (e *LockError) Unwrap() error { return e.Err }

// lockOpener opens the lock file with the given flags: by path for the writer
// lock of a charts folder, through a root for a session's own.
type lockOpener func(flag int, perm os.FileMode) (*os.File, error)

func pathOpener(path string) lockOpener {
	return func(flag int, perm os.FileMode) (*os.File, error) { return os.OpenFile(path, flag, perm) }
}

func rootOpener(root *os.Root, name string) lockOpener {
	return func(flag int, perm os.FileMode) (*os.File, error) { return root.OpenFile(name, flag, perm) }
}

// lockNamer is what is at a lock file's name now, never through a link.
type lockNamer func() (fs.FileInfo, error)

func pathNamer(path string) lockNamer { return func() (fs.FileInfo, error) { return os.Lstat(path) } }

func rootNamer(root *os.Root, name string) lockNamer {
	return func() (fs.FileInfo, error) { return root.Lstat(name) }
}

// errLockReplaced is a lock taken on a file that is no longer at its name: a
// holder gave it back between this open and this lock. Holding it keeps out
// nobody who opens the name now, so it is let go and the lock taken again.
var errLockReplaced = errors.New("the lock file was replaced while it was taken")

// lockTries is how often a lock whose file was replaced is taken again.
const lockTries = 3

// takeLock opens path as a lock file and takes an exclusive flock on it, or
// says why not: *LockHeldError when another holder has it, *LockError for
// every other reason. unsupported is true, with no file and no error, when the
// filesystem cannot lock at all. On success the file holds this process's pid
// and must stay open for as long as the lock is held.
func takeLock(path string) (*os.File, bool, error) {
	f, unsupported, _, err := takeLockCreated(path)
	return f, unsupported, err
}

// openLockFile opens the lock file as takeLock does and reports whether this
// call created it: an exclusive create first, and only when the name exists an
// open of what is there, still never through a link.
func openLockFile(open lockOpener) (*os.File, bool, error) {
	const flags = os.O_RDWR | syscall.O_NOFOLLOW | syscall.O_NONBLOCK
	f, err := open(flags|os.O_CREATE|os.O_EXCL, 0o600)
	if err == nil {
		return f, true, nil
	}
	if !errors.Is(err, os.ErrExist) {
		return nil, false, err
	}
	f, err = open(flags, 0o600)
	return f, false, err
}

// takeLockCreated is takeLock, also reporting whether this call created the
// lock file, so a caller that cannot use it may take it away again.
func takeLockCreated(path string) (*os.File, bool, bool, error) {
	return takeLockAt(pathOpener(path), pathNamer(path), path, true)
}

// takeLockAt is the lock itself. With recordPID the holder's pid is written
// once the lock is ours; a session's lock leaves that to its caller, which
// writes it only after the session has been accepted, so a refused start never
// rewrites a lock file.
//
// A lock is ours only on the file at its name: one taken on a file a holder
// took away between the open and the lock is let go and taken again.
func takeLockAt(open lockOpener, named lockNamer, path string, recordPID bool) (*os.File, bool, bool, error) {
	for range lockTries {
		f, unsupported, created, err := takeLockOnce(open, named, path, recordPID)
		if !errors.Is(err, errLockReplaced) {
			return f, unsupported, created, err
		}
	}
	return nil, false, false, &LockError{Kind: LockOpen, Path: path, Err: errLockReplaced}
}

func takeLockOnce(open lockOpener, named lockNamer, path string, recordPID bool) (*os.File, bool, bool, error) {
	f, created, err := openLockFile(open)
	if err != nil {
		kind := LockOpen
		if errors.Is(err, syscall.ELOOP) || errors.Is(err, syscall.EISDIR) || errors.Is(err, syscall.ENXIO) {
			kind = LockUnsafe
		}
		return nil, false, false, &LockError{Kind: kind, Path: path, Err: unwrapPathError(err)}
	}
	taken := false
	defer func() {
		if !taken {
			f.Close() // closing drops any lock this call took
		}
	}()

	st, err := f.Stat()
	if err != nil {
		return nil, false, created, &LockError{Kind: LockOpen, Path: path, Err: unwrapPathError(err)}
	}
	if sys, ok := st.Sys().(*syscall.Stat_t); !ok || !st.Mode().IsRegular() || sys.Nlink != 1 {
		return nil, false, created, &LockError{Kind: LockUnsafe, Path: path}
	}

	openHookCall("lock-opened")
	switch err := lockFile(f); {
	case err == nil:
		if now, err := named(); err != nil || !os.SameFile(st, now) {
			return nil, false, false, errLockReplaced
		}
	case errors.Is(err, syscall.EWOULDBLOCK): // EAGAIN: another process holds it
		return nil, false, created, &LockHeldError{PID: readHolderPID(f)}
	case errors.Is(err, syscall.ENOTSUP), errors.Is(err, syscall.ENOLCK), errors.Is(err, syscall.EINVAL), errors.Is(err, syscall.ENOSYS):
		// The file system cannot lock (some network and container mounts). The
		// caller refuses to write: nothing could stop a second writer there.
		return nil, true, created, nil
	default:
		return nil, false, created, &LockError{Kind: LockFlock, Path: path, Err: err}
	}

	if recordPID {
		if err := writeHolderPID(f); err != nil {
			return nil, false, created, &LockError{Kind: LockRecord, Path: path, Err: err}
		}
	}
	taken = true
	return f, false, created, nil
}

// recordHolderHook is set by a test to make the pid write fail.
var recordHolderHook func() error

// recordHolder writes this process's pid into the lock file it holds.
func recordHolder(f *os.File, path string) error {
	if recordHolderHook != nil {
		if err := recordHolderHook(); err != nil {
			return &LockError{Kind: LockRecord, Path: path, Err: err}
		}
	}
	if err := writeHolderPID(f); err != nil {
		return &LockError{Kind: LockRecord, Path: path, Err: err}
	}
	return nil
}

func lockFile(f *os.File) error {
	if sessionLockFault == "ENOTSUP" {
		return syscall.ENOTSUP
	}
	return flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
}

// writeHolderPID replaces the file's content with this process's pid and a
// newline. Truncating first matters: a shorter pid over a longer old one would
// otherwise leave the old one's tail behind.
func writeHolderPID(f *os.File) error {
	if sessionLockFault == "pidwrite" {
		return syscall.EIO
	}
	if err := f.Truncate(0); err != nil {
		return err
	}
	_, err := f.WriteAt([]byte(strconv.Itoa(os.Getpid())+"\n"), 0)
	return err
}

// readHolderPID reads the holder's pid from the same descriptor that failed to
// lock. Anything but exactly one valid decimal process id, optionally followed
// by one newline, is 0.
func readHolderPID(f *os.File) int {
	buf := make([]byte, 32)
	n, _ := f.ReadAt(buf, 0)
	return parseLockPID(buf[:n])
}

func parseLockPID(b []byte) int {
	if n := len(b); n > 0 && b[n-1] == '\n' {
		b = b[:n-1]
	}
	if len(b) == 0 || len(b) > 7 || b[0] == '0' {
		return 0
	}
	for _, c := range b {
		if c < '0' || c > '9' {
			return 0
		}
	}
	pid, err := strconv.Atoi(string(b))
	if err != nil || pid < 1 || pid > maxLockPID {
		return 0
	}
	return pid
}

// unwrapPathError drops the "open /path:" prefix: the error already carries
// the path separately.
func unwrapPathError(err error) error {
	var pe *os.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}

// ErrCannotLock is a session folder on a file system that cannot lock files,
// or one where a second open of the lock in this process is not refused: two
// windows could write one session there, so Sextile writes nothing to it.
var ErrCannotLock = errors.New("this file system cannot lock files, so Sextile writes nothing here")

// sessionLockOpener opens a session's lock file; a test makes an open fail.
var sessionLockOpener = rootOpener

// lockSessionFolder takes the lock of the session folder identity, a file of
// the sessions folder's root: *LockHeldError when another window holds it,
// ErrCannotLock when the file system cannot lock, *LockError for every other
// reason. created says this call made the lock file and it is still there. On
// success the returned file must stay open for as long as the lock is held.
// Its pid is NOT written here: recordHolder does that once the session has
// been accepted.
//
// A lock file is taken away only while this call holds its lock: one taken
// away after the lock was let go may by then be another window's, and a third
// window would make a new one beside it, two holders of one session. A caller
// that holds no lock leaves the file.
func lockSessionFolder(sessions *os.Root, identity string) (f *os.File, created bool, err error) {
	name := identity + sessionLockExt
	display := filepath.Join(sessions.Name(), name)
	f, unsupported, created, err := takeLockAt(sessionLockOpener(sessions, name), rootNamer(sessions, name), display, false)
	switch {
	case unsupported:
		// No lock was taken (a refusal once can be a passing fault of a file
		// system that does lock): the file stays.
		return nil, created, ErrCannotLock
	case err != nil:
		return nil, created, err // no lock was taken: the file stays
	}
	enforced, perr := lockEnforced(sessionLockOpener(sessions, name))
	if perr == nil && enforced {
		return f, created, nil
	}
	// Given back while still held.
	if created {
		openHookCall("lock-give-back")
		if rerr := sessions.Remove(name); rerr == nil || errors.Is(rerr, fs.ErrNotExist) {
			created = false
		}
		openHookCall("lock-given-back")
	}
	f.Close()
	if perr != nil {
		return nil, created, &LockError{Kind: LockOpen, Path: display, Err: perr}
	}
	// A second description of the same file in this process takes the lock
	// too: nothing is enforced.
	return nil, created, ErrCannotLock
}

// probeStale is the pattern of a probe file's name, and only of those.
var probeStale = regexp.MustCompile(`^\.sextile-probe-[0-9a-f]{16}$`)

// probeMaxAge is how old a probe file must be before another start takes it
// for one left by a start that died. A window that is probing right now has a
// file a few milliseconds old, and it is never touched.
const probeMaxAge = 10 * time.Minute

// probeNow is the clock the age of a probe file is judged by; a test sets it.
var probeNow = time.Now

// probeLock is lockSessionFolder's test on a file of its own in the folder
// root, made and taken away again, so a place that cannot lock is found before
// anything of the session is made there. A probe left by an earlier start that
// died is removed first (only regular files of its own name that are more than
// ten minutes old). The removal is checked and the folder flushed; a probe that
// cannot be removed is an error, and the start is refused. A probe of this
// start that is already gone when it is taken away counts as taken away.
func probeLock(root *os.Root) error {
	if err := removeStaleProbes(root); err != nil {
		return err
	}
	name := probeName()
	display := filepath.Join(root.Name(), name)
	f, unsupported, created, err := takeLockAt(rootOpener(root, name), rootNamer(root, name), display, false)
	if err == nil && !unsupported {
		openHookCall("probe-created")
		enforced, perr := lockEnforced(rootOpener(root, name))
		switch {
		case perr != nil:
			err = &LockError{Kind: LockOpen, Path: display, Err: perr}
		case !enforced:
			unsupported = true
		}
	}
	if f != nil {
		f.Close()
	}
	openHookCall("probe-checked")
	var rmErr error
	if created {
		rmErr = removeOwnProbe(root, name)
	}
	switch {
	case rmErr != nil:
		return &LockError{Kind: LockOpen, Path: display, Err: fmt.Errorf("the test file could not be taken away: %w", rmErr)}
	case unsupported:
		return ErrCannotLock
	case err != nil:
		return err
	}
	return nil
}

// removeOwnProbe takes away a probe file this start made and flushes the
// folder. A file that is already gone is taken away all the same: the folder
// is flushed and nothing is refused.
func removeOwnProbe(root *os.Root, name string) error {
	if err := root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return syncRoot(root)
}

// removeStaleProbes takes away the probe files an earlier start left, and only
// those: regular files whose name is exactly a probe's and whose modification
// time is more than probeMaxAge ago. A younger one is another window's probe
// at work. One that vanishes meanwhile was taken by that window.
func removeStaleProbes(root *os.Root) error {
	d, err := root.Open(".")
	if err != nil {
		return err
	}
	entries, err := dirEntries(d)
	d.Close()
	if err != nil {
		return err
	}
	removed := false
	for _, e := range entries {
		if !probeStale.MatchString(e.Name()) {
			continue
		}
		// The directory entry's type can read as unknown on some file systems,
		// so the file itself is looked at, and only a regular file goes.
		st, err := root.Lstat(e.Name())
		if err != nil || !st.Mode().IsRegular() || probeNow().Sub(st.ModTime()) <= probeMaxAge {
			continue
		}
		if err := root.Remove(e.Name()); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return &LockError{Kind: LockOpen, Path: filepath.Join(root.Name(), e.Name()), Err: fmt.Errorf("a test file of an earlier start could not be taken away: %w", err)}
		}
		removed = true
	}
	if removed {
		return syncRoot(root)
	}
	return nil
}

// dirEntries lists a folder; a variable so a test can answer as a file system
// that gives no entry type (DT_UNKNOWN) would.
var dirEntries = func(d *os.File) ([]fs.DirEntry, error) { return d.ReadDir(-1) }

// syncRoot flushes the folder a root is, the error checked.
func syncRoot(root *os.Root) error {
	d, err := root.Open(".")
	if err != nil {
		return err
	}
	defer d.Close()
	if err := syncFolderFile(d); err != nil {
		return fmt.Errorf("%w: %v", ErrCannotSyncFolder, err)
	}
	return nil
}

// probeName is a fresh name for a probe file.
func probeName() string { return ".sextile-probe-" + randomHex(8) }

// lockEnforced is the probe of ground rule 1: with the lock held, a second open
// of the same file, a separate open file description, must be refused. A file
// system that grants it does not lock. It proves that much for THIS process
// only: it cannot show that another process, or another computer on a shared
// folder, is kept out, which is why network file systems are refused outright
// (fscheck.go).
//
// The second open failing (too many open files, say) proves nothing either
// way: it is an error, never "not enforced". So is a refusal other than "held".
func lockEnforced(open lockOpener) (bool, error) {
	g, err := open(os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0o600)
	if err != nil {
		return false, unwrapPathError(err)
	}
	defer g.Close()
	switch err := lockFile(g); {
	case errors.Is(err, syscall.EWOULDBLOCK):
		return true, nil
	case err == nil:
		return false, nil
	default:
		return false, err
	}
}

// probeExchange is the test that the commit's two atomic renames exist here:
// two probe files of its own name are swapped, and a third name is taken by a
// no-replace rename; then all are removed, the removal checked and the folder
// flushed. A place without them is refused (ErrNoAtomicSwap), because the
// commit has no safe way to write there.
func probeExchange(root *os.Root) error {
	a, b, c := probeName(), probeName(), probeName()
	var made []string
	make1 := func(name string) error {
		f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o600)
		if err != nil {
			return err
		}
		made = append(made, name)
		return f.Close()
	}
	var perr error
	if perr = make1(a); perr == nil {
		perr = make1(b)
	}
	if perr == nil {
		if perr = exchangeFn(root, a, b); perr != nil && errors.Is(perr, errNoExchange) {
			perr = ErrNoAtomicSwap
		}
	}
	if perr == nil {
		// a now holds b's old file: moving it to a free name proves no-replace.
		made = append(made, c)
		if perr = renameNoReplaceFn(root, a, c); perr != nil {
			made = made[:len(made)-1]
			if errors.Is(perr, errNoExchange) {
				perr = ErrNoAtomicSwap
			}
		} else {
			made = append(made[:0:0], b, c)
		}
	}
	var rmErr error
	for _, n := range made {
		if err := root.Remove(n); err != nil && !errors.Is(err, fs.ErrNotExist) {
			rmErr = err
		}
	}
	if len(made) > 0 && rmErr == nil {
		rmErr = syncRoot(root)
	}
	if rmErr != nil {
		return &LockError{Kind: LockOpen, Path: filepath.Join(root.Name(), a), Err: fmt.Errorf("the test file could not be taken away: %w", rmErr)}
	}
	return perr
}
