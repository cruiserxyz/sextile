package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// sessionstore.go opens a session folder and holds it for the whole run. The
// order is the point: a start whose session cannot be used changes NOTHING on
// disk, so every refusal comes before the first thing is made or narrowed.
//
//  1. places: the sessions folder and the charts folder are apart, and what
//     exists on the way is a real folder (nothing is made);
//  2. the file system under it is a local one, can flush a folder and can lock
//     (decided on a probe file made and taken away again beside it);
//  3. only now the folders are made, and the lock beside the session is taken;
//  4. the index is read whole, or the start is refused; only then does recovery
//     of an unfinished change run (ground rule 4), then the modes are narrowed.

// OpenKind is why a session could not be opened, so the screen can say what to do.
type OpenKind int

const (
	// OpenPlace: the sessions folder is not usable as a place for sessions: a
	// link or a file on the way, or it and the charts folder lie inside each other.
	OpenPlace OpenKind = iota + 1
	// OpenHeld: another window holds the session.
	OpenHeld
	// OpenCannotLock: the file system cannot lock files, so nothing may be written.
	OpenCannotLock
	// OpenLock: the lock file is unsafe or could not be used.
	OpenLock
	// OpenUnfinished: an unfinished change could not be settled.
	OpenUnfinished
	// OpenIndex: the folder or its index cannot be read whole.
	OpenIndex
	// OpenNetwork: the folder is on a network file system.
	OpenNetwork
	// OpenCannotSync: the file system cannot flush a folder, so a write could
	// be lost in a power cut.
	OpenCannotSync
	// OpenGone: the session asked for is not there, or has no index.
	OpenGone
)

// openMode is what a start may do about a session folder that is not there.
type openMode int

const (
	// openOrMake makes the folder and its first index when absent: scratch.
	openOrMake openMode = iota
	// openExisting opens only a session that is there, index and all.
	openExisting
	// openNew makes a session that is not there, and never opens one that is.
	openNew
)

// errSessionGone: OpenExisting found no session folder, or no index in it.
var errSessionGone = errors.New("the session is not there")

// errIdentityTaken: a new session's identity names a folder that is there.
var errIdentityTaken = errors.New("the identity is taken")

// newSessionID is a new session's identity (sessions_manage.go). A test
// replaces it to make one taken.
var newSessionID = makeSessionID

// OpenError is every way a session fails to open. Folder is the session's
// folder as the operator is told it.
type OpenError struct {
	Kind   OpenKind
	Folder string
	Err    error
	// Changed says something in the folders was made, changed or left behind
	// before the refusal: the screen may then not claim the session is as it was.
	Changed bool
}

func (e *OpenError) Error() string { return fmt.Sprintf("session %s: %v", e.Folder, e.Err) }
func (e *OpenError) Unwrap() error { return e.Err }

// SessionHandle is an open session: its lock, its folder and the index as this
// window last read or wrote it. It lives until the process ends or Close.
type SessionHandle struct {
	// mu serialises the operations of the handle: the screen writes the index
	// on its own goroutine while a copy is taken on another.
	mu       sync.Mutex
	identity string
	// pool is the charts folder opened once and kept (copy.go poolRoot): a
	// path swapped or retargeted later cannot make a read go to another
	// folder. A folder that did not exist at start is opened at poolLate, once,
	// the first time it is needed; one that failed to open for any other cause
	// is never opened, and every pool read is refused.
	poolMu   sync.Mutex
	pool     *os.Root
	poolErr  error
	poolLate string        // the charts folder's path while it is still to be opened, else ""
	sessions string        // the sessions folder's path the places were judged against
	apart    []os.FileInfo // the sessions folder, the session folder and the folder holding both, as they were at start
	lock     *os.File
	fs       sessFS
	baseline string // checksum of the index this window last read or wrote
	session  Session
	// mode is what the start that opened it was allowed to make.
	mode openMode
	// now is the clock a write stamps `left:` with (SetClock); nil is
	// leftNow.
	now func() time.Time
	// synced is false after a change got its commit rename and its folder sync
	// was not seen to succeed; the next write ensures the sync once.
	synced bool
	// attempt is the index of the last write that failed after it may have
	// committed: if recovery later finds it on disk, it is this window's own
	// and becomes the baseline.
	attemptSum     string
	attemptSession Session
	// unseen are the kept indexes the Log has not said (replaced.go), under
	// keptMu alone, so the screen can ask while a write holds mu.
	keptMu sync.Mutex
	unseen []string
	said   []string // said by the Log, not yet marked on disk (Seen)
	// openedAside are the charts the open set aside, their copy gone.
	openedAside []SessionSlot
}

// Identity is the folder name of the session.
func (h *SessionHandle) Identity() string { return h.identity }

// Name is the session's own name (ownName) as this window last read or wrote it, "" for
// one with none: Session without its copy.
func (h *SessionHandle) Name() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return ownName(h.identity, h.session.Name)
}

// Session is the index as this window last read or wrote it.
func (h *SessionHandle) Session() Session {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.session
	s.Copies = slices.Clone(s.Copies)
	s.Revisions = slices.Clone(s.Revisions)
	s.Trash = slices.Clone(s.Trash)
	s.Slots = cloneSlots(s.Slots)
	s.Aside = cloneSlots(s.Aside)
	s.Focus.Tabs = slices.Clone(s.Focus.Tabs)
	s.Drawn, s.Aspects, s.Actions = slices.Clone(s.Drawn), slices.Clone(s.Aspects), slices.Clone(s.Actions)
	s.FloatingBodies, s.Frames = slices.Clone(s.FloatingBodies), slices.Clone(s.Frames)
	return s
}

// Close drops the lock and the folder. It is safe on nil and twice.
func (h *SessionHandle) Close() {
	if h == nil || h.lock == nil {
		return
	}
	h.seenAtClose()
	// A Seen still renaming holds mu: the lock is given back only once it has
	// ended, so no rename lands in a session another window has since opened.
	h.mu.Lock()
	defer h.mu.Unlock()
	h.fs.root.Close()
	h.closePool()
	h.lock.Close()
	h.lock = nil
}

// OpenScratch opens scratch, the one session that always exists. Its folder is
// made with exclusive creation the first time. chartsDir is only compared with
// it: the charts folder is never read or written here.
func OpenScratch(chartsDir string) (*SessionHandle, error) {
	return openSession(chartsDir, ScratchIdentity, openOrMake)
}

// OpenExisting opens the session identity if it is there, and never makes
// one: a session that is not there, or a folder without an index, is refused
// as OpenGone with nothing changed.
func OpenExisting(chartsDir, identity string) (*SessionHandle, error) {
	return openSession(chartsDir, identity, openExisting)
}

// NewSession makes a session of its own, unnamed, with its first index
// written, and opens it. It never opens a folder that is there: a taken
// identity is passed over for another.
func NewSession(chartsDir string) (*SessionHandle, error) {
	for range 8 {
		h, err := openSession(chartsDir, newSessionID(), openNew)
		if errors.Is(err, errIdentityTaken) {
			continue
		}
		return h, err
	}
	return nil, &OpenError{Kind: OpenPlace, Folder: SessionsDir(), Err: errors.New("no free session identity")}
}

func openSession(chartsDir, identity string, mode openMode) (*SessionHandle, error) {
	// changed is set at every place that makes, changes or takes away anything
	// in the session's folders, so a refusal says only what is true.
	changed := false
	fail := func(kind OpenKind, err error) (*SessionHandle, error) {
		return nil, &OpenError{Kind: kind, Folder: SessionFolderDisplay(chartsDir, identity), Err: err, Changed: changed}
	}
	if !validIdentity(identity) {
		return fail(OpenPlace, fmt.Errorf("%q is not a session identity", identity))
	}
	// 1. Places, judged without making anything.
	sessionsPath := SessionsDir()
	if err := checkPlaces(chartsDir, sessionsPath); err != nil {
		return fail(OpenPlace, err)
	}
	sessionsThere, err := checkPrivateDir(dataHome(), "sextile", sessionsDirName)
	if err != nil {
		return fail(OpenPlace, err)
	}
	if mode == openExisting && !sessionsThere {
		return fail(OpenGone, errSessionGone)
	}
	// 2. The file system, on probe files beside what will be made.
	if err := checkPlaceCanKeep(nearestExisting(sessionsPath)); err != nil {
		switch {
		case errors.Is(err, ErrNetworkFS):
			return fail(OpenNetwork, err)
		case errors.Is(err, ErrCannotSyncFolder), errors.Is(err, ErrNoAtomicSwap):
			return fail(OpenCannotSync, err)
		case errors.Is(err, ErrCannotLock):
			return fail(OpenCannotLock, err)
		case errors.As(err, new(*LockError)):
			return fail(OpenLock, err)
		}
		return fail(OpenPlace, err)
	}
	// 3. The folders, entered through roots, and the lock.
	sessionsRoot, made, err := enterFolders()
	changed = changed || made
	if err != nil {
		return fail(folderErrKind(err), err)
	}
	defer sessionsRoot.Close()
	// Whether the session is there (for an existing one, its index) is judged
	// before a lock file is made for it, and again under the lock
	// (ensureSessionFolder, open).
	if _, err := sessionsRoot.Lstat(identity + "/" + indexFile); mode == openExisting && errors.Is(err, fs.ErrNotExist) {
		return fail(OpenGone, errSessionGone)
	}
	if _, err := sessionsRoot.Lstat(identity); mode == openNew && !errors.Is(err, fs.ErrNotExist) {
		return fail(OpenPlace, errIdentityTaken)
	}
	lockName := identity + sessionLockExt
	lock, lockCreated, err := lockSessionFolder(sessionsRoot, identity)
	// removeLock gives back a lock file this start made, while its lock is
	// still held (lockSessionFolder); if it cannot, the folder is not as it
	// was. Only scratch's: a session's lock file is never taken away once
	// another window may have opened it (a new or existing session's may be).
	removeLock := func() {
		switch {
		case lockCreated && mode == openOrMake:
			openHookCall("lock-give-back")
			if rerr := sessionsRoot.Remove(lockName); rerr != nil && !errors.Is(rerr, fs.ErrNotExist) {
				changed = true
			}
			openHookCall("lock-given-back")
		case lockCreated:
			changed = true // the lock file this start made stays
		}
	}
	var held *LockHeldError
	switch {
	case errors.As(err, &held):
		return fail(OpenHeld, err)
	case errors.Is(err, ErrCannotLock):
		changed = changed || lockCreated // a lock file that could not be given back
		return fail(OpenCannotLock, err)
	case err != nil:
		// No lock was taken: a lock file this start made stays, since another
		// window may hold it by now.
		changed = changed || lockCreated
		return fail(OpenLock, err)
	}
	openHookCall("lock-taken")
	// A refused start gives back a lock file it made; one that was there is
	// left as it was.
	giveUp := func() {
		removeLock()
		lock.Close()
	}
	root, made, err := ensureSessionFolder(sessionsRoot, identity, mode)
	changed = changed || made
	if err != nil {
		giveUp()
		if errors.Is(err, errSessionGone) {
			return fail(OpenGone, err)
		}
		return fail(folderErrKind(err), err)
	}
	h := &SessionHandle{identity: identity, lock: lock, fs: sessFS{root: root, touched: &changed}, synced: true, mode: mode}
	h.fs.kept = h.noteKept
	// 4. The index whole, then recovery, then the modes.
	if err := h.open(); err != nil {
		kind := OpenIndex
		if errors.Is(err, ErrCannotSyncFolder) || errors.Is(err, ErrNoAtomicSwap) {
			kind = OpenCannotSync
		} else if errors.Is(err, errSessionGone) {
			kind = OpenGone
		} else if errors.Is(err, errIdentityTaken) {
			kind = OpenPlace
		} else if errors.Is(err, errIntentUnreadable) || errors.Is(err, ErrIndexChangedOutside) || errors.Is(err, errRecovery) {
			kind = OpenUnfinished
		}
		h.fs.root.Close()
		giveUp()
		return fail(kind, err)
	}
	if err := h.narrowModes(sessionsRoot); err != nil {
		h.fs.root.Close()
		giveUp()
		return fail(OpenPlace, err)
	}
	if r, err := os.OpenRoot(chartsDir); err == nil {
		h.pool = r // the charts folder, fixed as it is at start
	} else {
		h.poolErr = err
		if errors.Is(err, fs.ErrNotExist) {
			h.keepApart(sessionsRoot, chartsDir, sessionsPath)
		}
	}
	// Accepted: only now is the holder's pid written into the lock file.
	changed = true // the lock file's bytes are about to change
	if err := recordHolder(lock, filepath.Join(sessionsRoot.Name(), lockName)); err != nil {
		h.closePool()
		h.fs.root.Close()
		giveUp()
		return fail(OpenLock, err)
	}
	return h, nil
}

// openHook is called at the two places where the session folder is looked at
// and then used; only a test assigns it, to change the folder in between the way
// another process could.
var openHook func(name string)

func openHookCall(name string) {
	if openHook != nil {
		openHook(name)
	}
}

// folderErrKind is the refusal for an error while making a folder: a folder that
// cannot be flushed is its own refusal.
func folderErrKind(err error) OpenKind {
	if errors.Is(err, ErrCannotSyncFolder) {
		return OpenCannotSync
	}
	return OpenPlace
}

// makeFolders makes dir and its missing parents with mode 0700, each new entry
// synced into its parent with the error checked. What exists is left as it is.
func makeFolders(dir string) (made bool, err error) {
	var missing []string
	for d := filepath.Clean(dir); ; d = filepath.Dir(d) {
		if _, err := os.Stat(d); err == nil {
			break
		} else if !errors.Is(err, fs.ErrNotExist) {
			return made, err
		}
		missing = append(missing, d)
		if filepath.Dir(d) == d {
			break
		}
	}
	for i := len(missing) - 1; i >= 0; i-- {
		if err := os.Mkdir(missing[i], 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return made, err
		}
		made = true
		if err := syncFolder(filepath.Dir(missing[i])); err != nil {
			return made, err
		}
	}
	return made, nil
}

// enterFolders makes, where absent, and enters sextile/ and then sessions/
// below the data home, each one through the root of the folder above it, so a
// link put in place of either between the look and the open is never followed
// out of the tree. The data home itself is the person's own path, made like any
// other (its parents are not Sextile's to guard).
func enterFolders() (sessions *os.Root, made bool, err error) {
	data := dataHome()
	made, err = makeFolders(data)
	if err != nil {
		return nil, made, err
	}
	dataRoot, err := os.OpenRoot(data)
	if err != nil {
		return nil, made, err
	}
	defer dataRoot.Close()
	sextile, m, err := enterOrMake(dataRoot, "sextile")
	made = made || m
	if err != nil {
		return nil, made, err
	}
	defer sextile.Close()
	sessions, m, err = enterOrMake(sextile, sessionsDirName)
	return sessions, made || m, err
}

// enterOrMake opens the folder name of parent as a root, making it first (0700,
// the parent flushed with the error checked) when it is absent. A link of any
// kind, even a relative one that stays inside the root, and a file are refused:
// the folder is looked at, opened through the root, and looked at again, and it
// must still be the same real folder.
func enterOrMake(parent *os.Root, name string) (root *os.Root, made bool, err error) {
	st, err := parent.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		if err := parent.Mkdir(name, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, made, err
		}
		made = true
		if err := syncRoot(parent); err != nil {
			return nil, made, err
		}
		st, err = parent.Lstat(name)
	}
	if err != nil {
		return nil, made, err
	}
	if st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
		return nil, made, fmt.Errorf("%s %w", filepath.Join(parent.Name(), name), errLinkedFolder)
	}
	openHookCall(name + "-checked")
	root, err = openSame(parent, name, st)
	return root, made, err
}

// openSame opens the folder name of parent as a root and checks, through the
// parent, that name is still the real folder st described and not a link put
// in its place meanwhile (a relative link that stays inside the root is
// followed by the open, so the open alone does not tell).
func openSame(parent *os.Root, name string, st fs.FileInfo) (*os.Root, error) {
	root, err := parent.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	again, err := parent.Lstat(name)
	if err != nil || again.Mode()&os.ModeSymlink != 0 || !os.SameFile(st, again) {
		root.Close()
		if err == nil {
			err = fmt.Errorf("%s %w", filepath.Join(parent.Name(), name), errLinkedFolder)
		}
		return nil, err
	}
	return root, nil
}

// ensureSessionFolder makes the session folder with exclusive creation (0700)
// when it is absent, syncs the folder that gained it, and opens it as a root,
// through the sessions folder's own root so nothing outside can be reached by
// a link swapped in meanwhile.
func ensureSessionFolder(sessions *os.Root, identity string, mode openMode) (root *os.Root, made bool, err error) {
	st, err := sessions.Lstat(identity)
	switch {
	case mode == openExisting && errors.Is(err, fs.ErrNotExist):
		return nil, false, errSessionGone
	case mode == openNew && err == nil:
		return nil, false, errIdentityTaken
	}
	if errors.Is(err, fs.ErrNotExist) {
		openHookCall("folder-absent")
		var merr error
		made, merr = makeSessionFolder(sessions, identity, mode)
		if merr != nil {
			return nil, made, merr
		}
		st, err = sessions.Lstat(identity)
	}
	if err != nil {
		return nil, made, err
	}
	if st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
		return nil, made, fmt.Errorf("%s %w", identity, errLinkedFolder)
	}
	openHookCall("folder-checked")
	root, err = openSame(sessions, identity, st)
	return root, made, err
}

// makeSessionFolder makes the folder with exclusive creation and syncs the
// sessions folder that gained it, the error checked.
func makeSessionFolder(sessions *os.Root, identity string, mode openMode) (made bool, err error) {
	if err := sessions.Mkdir(identity, 0o700); errors.Is(err, fs.ErrExist) && mode == openNew {
		return false, errIdentityTaken
	} else if err != nil && !errors.Is(err, fs.ErrExist) {
		return false, err
	}
	d, err := sessions.Open(".")
	if err != nil {
		return true, err
	}
	defer d.Close()
	if err := syncFolderFile(d); err != nil {
		return true, fmt.Errorf("%w: %v", ErrCannotSyncFolder, err)
	}
	return true, nil
}

// narrowModes brings what is wider than its owner back to 0700 and 0600, now
// that the start is going ahead: the data folder's sextile/ and sessions/ and
// the session folder and its .staging/, .revisions/ and .trash/ at 0700, the index
// at 0600. A start that
// is refused narrows nothing.
func (h *SessionHandle) narrowModes(sessions *os.Root) error {
	if st, err := h.lock.Stat(); err == nil && st.Mode().Perm()&0o077 != 0 {
		h.fs.mark()
		if err := h.lock.Chmod(st.Mode().Perm() &^ 0o077); err != nil {
			return err
		}
	}
	if err := narrowOpen(sessions.Open, ".", h.fs.mark); err != nil {
		return err
	}
	if dataRoot, err := os.OpenRoot(dataHome()); err == nil {
		defer dataRoot.Close()
		if err := narrowOpen(dataRoot.Open, "sextile", h.fs.mark); err != nil {
			return err
		}
	}
	if err := narrowOpen(h.fs.root.Open, ".", h.fs.mark); err != nil {
		return err
	}
	for _, d := range []string{stagingDir, revisionsDir, replacedDir, trashDir} {
		if err := narrowOpen(h.fs.root.Open, d, h.fs.mark); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	if err := h.narrowCopies(); err != nil {
		return err
	}
	return h.fs.narrowIndex()
}

// narrowOpen opens name through open and removes group and other access from
// what it is, on the open file, so a swapped link cannot redirect the change.
func narrowOpen(open func(string) (*os.File, error), name string, mark func()) error {
	f, err := open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if st.Mode().Perm()&0o077 == 0 {
		return nil
	}
	mark()
	return f.Chmod(st.Mode().Perm() &^ 0o077)
}

// errRecovery is a recovery that could not finish.
var errRecovery = errors.New("an unfinished change in the session could not be settled, so nothing was changed")

// open reads the index whole, then runs recovery, writing the first generation
// when the folder has none. The index is read BEFORE recovery: a folder whose
// index cannot be read whole is refused with its staging debris untouched,
// because a refused start changes nothing.
func (h *SessionHandle) open() error {
	if h.mode == openExisting {
		if _, err := h.fs.root.Lstat(indexFile); errors.Is(err, fs.ErrNotExist) {
			return errSessionGone
		}
	}
	d, err := h.fs.root.Open(".")
	if err != nil {
		return err
	}
	entries, err := d.ReadDir(-1)
	d.Close()
	if err != nil {
		return err
	}
	for _, e := range entries {
		if n := e.Name(); n != indexFile && n != stagingDir && n != revisionsDir && n != trashDir && !copyFilePattern.MatchString(n) {
			return fmt.Errorf("%w: the folder holds %q, which this Sextile does not know", errIndexUnreadable, n)
		}
	}
	b, err := h.fs.readRegular(indexFile)
	var s Session
	hasIndex := true
	switch {
	case errors.Is(err, fs.ErrNotExist) && h.mode == openExisting:
		return errSessionGone
	case err == nil && h.mode == openNew:
		// The folder made a moment ago holds an index: it is not the one made.
		return errIdentityTaken
	case errors.Is(err, fs.ErrNotExist):
		hasIndex = false
	case err != nil:
		return fmt.Errorf("%w: %v", errIndexUnreadable, err)
	default:
		if s, err = parseIndex(b); err != nil {
			return err
		}
	}
	if err := h.fs.recover(); err != nil {
		if errors.Is(err, errIntentUnreadable) || errors.Is(err, ErrIndexChangedOutside) {
			return err
		}
		return fmt.Errorf("%w: %v", errRecovery, err)
	}
	if hasIndex {
		// Recovery can change the index in one case only: an intent from the
		// build before keep put another writer's version back (see recover). The index is read again, whole, so
		// the baseline is what is on disk now.
		b2, err := h.fs.readRegular(indexFile)
		if err != nil {
			return fmt.Errorf("%w: %v", errIndexUnreadable, err)
		}
		if s, err = parseIndex(b2); err != nil {
			return err
		}
		s, h.openedAside = h.setAsideMissing(s)
		if err := h.checkChartFiles(s); err != nil {
			return err
		}
		if err := h.findUnseen(); err != nil {
			return err
		}
		h.baseline, h.session = SumOf(b2), s
		return nil
	}
	first := Session{}
	if h.identity == ScratchIdentity {
		first.Name = scratchName
	}
	// A session just made was never left: its first index has no time.
	first = stamped(first, func() time.Time { return time.Time{} })
	text := []byte(formatIndex(first))
	if err := readsBack(text); err != nil {
		return err
	}
	if err := h.fs.replaceIndex(text, noSum, nil, nil); err != nil {
		return err
	}
	h.baseline, h.session = SumOf(text), first
	return nil
}

// Write replaces the index with s, whole, as one transaction. When the index on
// disk is no longer the one this window last read or wrote, s still replaces
// it, and the one something else wrote is kept (replaced.go, Unseen). A write that fails leaves the window able to write
// again: the next call settles what was left first. A write whose content is
// the index already there writes nothing, but still makes sure, once, that the
// folder holding it was flushed. The session keeps its name: only Rename
// changes it, under the names lock.
func (h *SessionHandle) Write(s Session) error {
	if err := h.usable(); err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.settle(); err != nil {
		return err
	}
	s.Name = h.session.Name
	s.Copies, s.Revisions, s.Trash = h.session.Copies, h.session.Revisions, h.session.Trash
	s.Aside = asideAfter(h.session.Aside, s)
	err := h.writeSettled(s, nil)
	var ac *AfterCommitError
	if errors.As(err, &ac) {
		return ac.Err // the index write reports its own error as it always did
	}
	return err
}

// SetClock makes now the clock every later write stamps `left:` with: the
// screen's, so a recording with a fixed clock writes the same bytes.
func (h *SessionHandle) SetClock(now func() time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.now = now
}

// clock is the handle's clock; the caller holds mu.
func (h *SessionHandle) clock() func() time.Time {
	if h.now != nil {
		return h.now
	}
	return leftNow
}

// usable is nil while the session is held by this window.
func (h *SessionHandle) usable() error {
	if h == nil || h.lock == nil {
		return errors.New("store: the session is not open")
	}
	return nil
}

// settle finishes or undoes what an earlier change left (recovery, under the
// lock), and adopts an earlier write of this window that got its commit and
// failed after it.
func (h *SessionHandle) settle() error {
	if err := h.fs.recover(); err != nil {
		return err
	}
	cur, err := h.fs.indexSum()
	if err != nil {
		return err
	}
	// An earlier write of this window may have got its commit and failed after
	// it, and recovery has only now settled it: that index is this window's own,
	// not an outside edit.
	if h.attemptSum != "" && cur == h.attemptSum && cur != h.baseline {
		// The window's records set aside stay as they are, those put since that
		// write included: the next write clears them against what it writes.
		aside := h.session.Aside
		h.baseline, h.session, h.synced = cur, h.attemptSession, false
		h.session.Aside = aside
	}
	return nil
}

// writeSettled is the rest of a write, after settle: s becomes the index, with
// ops (staged files to publish or swap) as part of the same transaction.
func (h *SessionHandle) writeSettled(s Session, ops []intentOp) error {
	s = stamped(s, h.clock())
	// `left:` moves only with what the session holds: a write of the session
	// as it stands keeps its time, and so writes nothing.
	if same := withLeft(s, h.session.Left); SumOf([]byte(formatIndex(same))) == h.baseline {
		s = same
	}
	text := []byte(formatIndex(s))
	if err := readsBack(text); err != nil {
		return err
	}
	sum := SumOf(text)
	cur, err := h.fs.indexSum()
	if err != nil {
		return err
	}
	if cur == sum {
		// Already the index: this window's own, or a commit an earlier failed
		// write got as far as. Its folder is flushed once before it is trusted.
		if cur != h.baseline || !h.synced {
			if err := h.fs.syncDir("."); err != nil {
				return err
			}
		}
		h.baseline, h.session, h.synced = cur, s, true
		return nil
	}
	// attemptSum is set once the exchange has taken place and the index it took
	// out was the baseline: only then can a later recovery find this write's
	// bytes on disk and rightly call them this window's own.
	h.attemptSum = ""
	fired := false // the commit callback ran: the new index was exchanged in
	if err := h.fs.replaceIndex(text, h.baseline, ops, func() { fired = true; h.attemptSum, h.attemptSession = sum, s }); err != nil {
		// A change that got past its commit point is whole once recovery has
		// settled the rest; this window then holds the new index as its baseline.
		// If recovery cannot settle it now either, attemptSum keeps it known, and
		// the next write adopts it as soon as recovery has. The caller is told
		// which of the two it is (AfterCommitError): after the commit point the
		// change counts as made.
		if !fired {
			return err
		}
		// Whether it is committed is the recorded attempt, never a second read of
		// the index: an unreadable index after the commit is still after it.
		recErr := h.fs.recoverWith(true)
		cur, cerr := h.fs.indexSum()
		done := recErr == nil && cerr == nil && cur == sum
		if done {
			h.baseline, h.session, h.synced = cur, s, false
		}
		return &AfterCommitError{Err: errors.Join(err, recErr, cerr), Finished: done}
	}
	h.baseline, h.session, h.synced = sum, s, true
	h.attemptSum = ""
	return nil
}

// closePool closes the charts folder the handle holds.
func (h *SessionHandle) closePool() {
	h.poolMu.Lock()
	defer h.poolMu.Unlock()
	h.poolLate = ""
	if h.pool != nil {
		h.pool.Close()
		h.pool = nil
	}
}

// keepApart notes the identity of the folders a charts folder opened late must
// not be, so that moving their path later cannot hide them. If one cannot be
// looked at, the charts folder is never opened late.
func (h *SessionHandle) keepApart(sessionsRoot *os.Root, chartsDir, sessionsPath string) {
	var apart []os.FileInfo
	for _, look := range []func() (os.FileInfo, error){
		func() (os.FileInfo, error) { return sessionsRoot.Stat(".") },
		func() (os.FileInfo, error) { return h.fs.root.Stat(".") },
		func() (os.FileInfo, error) { return os.Stat(filepath.Dir(sessionsPath)) },
	} {
		fi, err := look()
		if err != nil {
			return
		}
		apart = append(apart, fi)
	}
	h.poolLate, h.sessions, h.apart = chartsDir, sessionsPath, apart
}
