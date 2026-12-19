package store

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"time"
)

// copy.go is step 2 of session-folders: a chart of the pool enters the session
// as a copy. The pool is only READ here: opened by name through a root, never
// written, never chmod'ed. Everything written goes to the session's own folder
// through the same transaction as the index (txn.go).
//
// A copy is taken like this: the pool file is read and described (size, mtime,
// checksum); its bytes are staged in `.staging/` and synced; the pool file is
// read again and must be the same, else the whole read is tried again (three
// tries); the caller's check reads the STAGED copy back (Astrolog, which this
// package may not import); then one transaction publishes the copy under a new
// identity together with the index line that holds its origin.

// CheckFn reads the staged file at path and says whether the chart can be used.
type CheckFn func(stagedPath string) error

// ErrPoolUnstable is a pool file that kept changing while it was read.
var ErrPoolUnstable = errors.New("the chart file kept changing while it was read")

// ErrPoolMoved is a pool file that is no longer the version the question showed.
var ErrPoolMoved = errors.New("the chart file changed again")

// readTries is how many times a read that a change interrupted is tried.
const readTries = 3

// PoolRead is one read of a pool file.
type PoolRead struct {
	Bytes   []byte
	Sum     string
	Size    int64
	ModTime time.Time
}

func (a PoolRead) same(b PoolRead) bool {
	return a.Sum == b.Sum && a.Size == b.Size && a.ModTime.Equal(b.ModTime)
}

// poolReadHook, when set, runs after the pool file is read and before its
// description is taken; poolOpenHook runs between the look at its name and the
// open. Only a test assigns them.
var (
	poolReadHook func()
	poolOpenHook func()
)

// ReadPoolFile reads the file name of the charts folder dir, opened by path.
// The handle's own reads use the folder it fixed at start (readPoolIn).
func ReadPoolFile(dir, name string) (PoolRead, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return PoolRead{}, err
	}
	defer root.Close()
	return readPoolIn(root, name)
}

// readPoolIn reads the file name of the charts folder root: a regular file,
// never through a link, with its size and modification time taken from the open
// file before and after the read. A change in between, and a file replaced
// between the look at its name and its open, are an unstable read.
func readPoolIn(root *os.Root, name string) (PoolRead, error) {
	if !validOriginName(name) {
		return PoolRead{}, fmt.Errorf("%q is not a chart file name", name)
	}
	// os.Root follows a link that stays inside the folder, so the name is looked
	// at first, and the file opened must be the one that was looked at.
	named, err := root.Lstat(name)
	if err != nil {
		return PoolRead{}, err
	}
	if !named.Mode().IsRegular() {
		return PoolRead{}, fmt.Errorf("%s is not a plain file", name)
	}
	if poolOpenHook != nil {
		poolOpenHook()
	}
	file, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return PoolRead{}, err
	}
	defer file.Close()
	before, err := file.Stat()
	if err != nil {
		return PoolRead{}, err
	}
	if !before.Mode().IsRegular() {
		return PoolRead{}, fmt.Errorf("%s is not a plain file", name)
	}
	if !os.SameFile(named, before) {
		return PoolRead{}, ErrPoolUnstable // replaced between the look and the open
	}
	b, err := io.ReadAll(io.LimitReader(file, maxFileRead+1))
	if err != nil {
		return PoolRead{}, err
	}
	if len(b) > maxFileRead {
		return PoolRead{}, fmt.Errorf("%s is too large to be read", name)
	}
	if poolReadHook != nil {
		poolReadHook()
	}
	after, err := file.Stat()
	if err != nil {
		return PoolRead{}, err
	}
	if after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) || int64(len(b)) != after.Size() {
		return PoolRead{}, ErrPoolUnstable
	}
	return PoolRead{Bytes: b, Sum: SumOf(b), Size: after.Size(), ModTime: after.ModTime()}, nil
}

// ReadPoolStable reads the file twice and returns it when both reads agree,
// trying again up to three times.
func ReadPoolStable(dir, name string) (PoolRead, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return PoolRead{}, err
	}
	defer root.Close()
	return readPoolStableIn(root, name)
}

func readPoolStableIn(root *os.Root, name string) (PoolRead, error) {
	for range readTries {
		a, err := readPoolIn(root, name)
		if errors.Is(err, ErrPoolUnstable) {
			continue
		}
		if err != nil {
			return PoolRead{}, err
		}
		b, err := readPoolIn(root, name)
		if errors.Is(err, ErrPoolUnstable) {
			continue
		}
		if err != nil {
			return PoolRead{}, err
		}
		if a.same(b) {
			return a, nil
		}
	}
	return PoolRead{}, ErrPoolUnstable
}

// poolRoot is the charts folder as the handle fixed it: opened once, and the
// same open folder for every read after, whatever is done to its path
// meanwhile. A folder that did not exist at start is opened at its path the
// first time it is needed, judged as the start judges it, and tried again at
// the next need while the failure may pass; a folder that could not be opened
// at start for any other cause is never opened later.
func (h *SessionHandle) poolRoot() (*os.Root, error) {
	h.poolMu.Lock()
	defer h.poolMu.Unlock()
	if h.pool == nil && h.poolLate != "" {
		r, err := h.openLate()
		switch {
		case err == nil:
			h.pool, h.poolErr, h.poolLate = r, nil, ""
		case errors.Is(err, errRefusedPlace), notAFolder(h.poolLate):
			h.poolErr, h.poolLate = err, "" // wrong for good
		default:
			h.poolErr = err // may pass: tried again at the next need
		}
	}
	if h.pool == nil {
		if h.poolErr != nil {
			return nil, fmt.Errorf("the charts folder was not open at start: %w", h.poolErr)
		}
		return nil, errors.New("the charts folder is closed")
	}
	return h.pool, nil
}

// ReadPoolStable is a stable read of the pool file name, from the folder the
// handle fixed at start.
func (h *SessionHandle) ReadPoolStable(name string) (PoolRead, error) { return h.readPoolStable(name) }

func (h *SessionHandle) readPool(name string) (PoolRead, error) {
	root, err := h.poolRoot()
	if err != nil {
		return PoolRead{}, err
	}
	return readPoolIn(root, name)
}

func (h *SessionHandle) readPoolStable(name string) (PoolRead, error) {
	root, err := h.poolRoot()
	if err != nil {
		return PoolRead{}, err
	}
	return readPoolStableIn(root, name)
}

// AfterCommitError says a change got past its commit point and a later step
// failed. Finished says recovery then completed it, so the new state stands; when
// it did not, the next start finishes it. Either way the committed state is the
// one to show: only an error before the commit point leaves things as they were.
type AfterCommitError struct {
	Err      error
	Finished bool
	// Bytes are the bytes of the chart file the change put in place (Admit and
	// Rewrite), for a reader that must show the committed state before the file
	// stands.
	Bytes []byte
}

func (e *AfterCommitError) Error() string { return e.Err.Error() }
func (e *AfterCommitError) Unwrap() error { return e.Err }

// dropStage removes a stage this call made and no intent names, and syncs the
// folder that lost it; a failure of either is joined to cause, never lost.
func (h *SessionHandle) dropStage(staged string, cause error) error {
	err := cause
	if rerr := h.fs.remove(staged); rerr != nil && !errors.Is(rerr, fs.ErrNotExist) {
		err = errors.Join(err, rerr)
	} else if serr := h.fs.syncDir(stagingDir); serr != nil {
		err = errors.Join(err, serr)
	}
	return err
}

// Dir is the session's folder, for a reader that opens a copy by path.
func (h *SessionHandle) Dir() string { return h.fs.root.Name() }

// CopyPath is the path of a copy's file.
func (h *SessionHandle) CopyPath(file string) string { return filepath.Join(h.Dir(), file) }

// CopyOf is the copy taken from the pool file name, if the session holds one.
func (h *SessionHandle) CopyOf(poolName string) (CopyEntry, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.copyOf(poolName)
}

// CopyByFile is the copy whose file in the session folder is file.
func (h *SessionHandle) CopyByFile(file string) (CopyEntry, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, c := range h.session.Copies {
		if c.File == file {
			return c, true
		}
	}
	return CopyEntry{}, false
}

func (h *SessionHandle) copyOf(poolName string) (CopyEntry, bool) {
	for _, c := range h.session.Copies {
		if c.OriginFile == poolName {
			return c, true
		}
	}
	return CopyEntry{}, false
}

// newIdentity is a name for a new file: made, never guessed, and absent now.
func (f sessFS) newIdentity(prefix, dir, ext string) (string, error) {
	for range 8 {
		name := prefix + randomHex(16) + ext
		rel := name
		if dir != "" {
			rel = dir + "/" + name
		}
		if _, err := f.root.Lstat(rel); errors.Is(err, fs.ErrNotExist) {
			return name, nil
		} else if err != nil {
			return "", err
		}
	}
	return "", errors.New("no free file name")
}

// stageCopy stages b in `.staging/` (synced) and reads the staged file back:
// its bytes must be b, whose checksum is sum. On a refusal the staged file is
// dropped; it is this call's own and no intent names it.
func (h *SessionHandle) stageCopy(b []byte, sum string) (staged string, err error) {
	if err := h.fs.ensureStaging(); err != nil {
		return "", err
	}
	staged, err = h.fs.stageFile("c-", b)
	if err != nil {
		return "", err
	}
	seam("copy-staged")
	back, err := h.fs.readRegular(staged)
	if err != nil || SumOf(back) != sum {
		return "", h.dropStage(staged, errors.Join(errors.New("the staged copy is not what was read"), err))
	}
	return staged, nil
}

// checkStaged lets check read the staged file, then makes sure the file is still
// the bytes whose checksum is sum: what is published is what was read.
func (h *SessionHandle) checkStaged(staged, sum string, check CheckFn) error {
	if check != nil {
		if err := check(h.CopyPath(staged)); err != nil {
			return err
		}
	}
	back, err := h.fs.readRegular(staged)
	if err != nil {
		return err
	}
	if SumOf(back) != sum {
		return errors.New("the staged copy changed while it was checked")
	}
	return nil
}

// afterCommit turns what writeSettled returned into what the callers of Admit,
// Rewrite and Refresh say: an error before the commit point stays an error; one
// after it is an *AfterCommitError, and the change counts as made.
func afterCommit(err error) (*AfterCommitError, error) {
	var ac *AfterCommitError
	if errors.As(err, &ac) {
		return ac, nil
	}
	return nil, err
}

// Admit takes a copy of the pool file poolName into the session, or returns the
// copy it already holds: one copy per pool file. An error that is an
// *AfterCommitError comes with the copy: the copy stands.
func (h *SessionHandle) Admit(poolName string, check CheckFn) (CopyEntry, error) {
	if err := h.usable(); err != nil {
		return CopyEntry{}, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.settle(); err != nil {
		return CopyEntry{}, err
	}
	if c, ok := h.copyOf(poolName); ok {
		return c, nil
	}
	for range readTries {
		first, err := h.readPool(poolName)
		if errors.Is(err, ErrPoolUnstable) {
			continue
		}
		if err != nil {
			return CopyEntry{}, err
		}
		staged, err := h.stageCopy(first.Bytes, first.Sum)
		if err != nil {
			return CopyEntry{}, err
		}
		second, err := h.readPool(poolName)
		seam("copy-reread")
		if err != nil || !first.same(second) {
			if derr := h.dropStage(staged, nil); derr != nil {
				return CopyEntry{}, derr
			}
			if err != nil && !errors.Is(err, ErrPoolUnstable) {
				return CopyEntry{}, err
			}
			continue
		}
		if err := h.checkStaged(staged, first.Sum, check); err != nil {
			return CopyEntry{}, h.dropStage(staged, err)
		}
		seam("copy-checked")
		file, err := h.fs.newIdentity(copyPrefix, "", copyExt)
		if err != nil {
			return CopyEntry{}, h.dropStage(staged, err)
		}
		entry := CopyEntry{File: file, OriginFile: poolName, OriginSum: first.Sum}
		s := h.session
		s.Copies = append(slices.Clone(s.Copies), entry)
		op := intentOp{kind: opPublish, from: staged, to: file, sum: first.Sum, origin: hex.EncodeToString([]byte(poolName)), osum: first.Sum}
		werr := h.writeSettled(s, []intentOp{op})
		if ac, err := afterCommit(werr); err != nil {
			return CopyEntry{}, err
		} else if ac != nil {
			ac.Bytes = first.Bytes
			return entry, ac
		}
		return entry, nil
	}
	return CopyEntry{}, ErrPoolUnstable
}

const (
	copyPrefix = "c_"
	copyExt    = ".as"
)

// PoolVersion is a version of a pool file as a question showed it: the bytes a
// check read, and their checksum.
type PoolVersion struct {
	File  string
	Bytes []byte
	Sum   string
}

// Refresh is the Yes of "a pool file changed outside": every version replaces
// its copy in one transaction, and each replaced version moves to `.revisions/`
// only after the new ones are committed. A pool file that is no longer the
// version shown, whatever the way it shows it (another checksum, a read that
// would not hold still, a file gone), refuses the whole Yes with ErrPoolMoved and
// writes nothing. An *AfterCommitError means the versions were taken.
func (h *SessionHandle) Refresh(vs []PoolVersion, check CheckFn) error {
	if err := h.usable(); err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.settle(); err != nil {
		return err
	}
	var staged []string
	drop := func(err error) error {
		for _, p := range staged {
			err = h.dropStage(p, err)
		}
		return err
	}
	moved := func(err error) error {
		if errors.Is(err, ErrPoolUnstable) || errors.Is(err, fs.ErrNotExist) {
			return ErrPoolMoved
		}
		return err
	}
	s := h.session
	s.Copies = slices.Clone(s.Copies)
	s.Revisions = slices.Clone(s.Revisions)
	var ops []intentOp
	var unused []string // staged versions the copy already holds: nothing publishes them
	for _, v := range vs {
		idx := slices.IndexFunc(s.Copies, func(c CopyEntry) bool { return c.OriginFile == v.File })
		if idx < 0 {
			return drop(fmt.Errorf("the session holds no copy of %q", v.File))
		}
		c := s.Copies[idx]
		first, err := h.readPool(v.File)
		if err != nil {
			return drop(moved(err))
		}
		if first.Sum != v.Sum {
			return drop(ErrPoolMoved)
		}
		path, err := h.stageCopy(v.Bytes, v.Sum)
		if err != nil {
			return drop(err)
		}
		staged = append(staged, path)
		second, err := h.readPool(v.File)
		seam("copy-reread")
		if err != nil {
			return drop(moved(err))
		}
		if !first.same(second) {
			return drop(ErrPoolMoved)
		}
		if err := h.checkStaged(path, v.Sum, check); err != nil {
			return drop(err)
		}
		seam("copy-checked")
		was, err := h.fs.sumIf(c.File)
		if err != nil {
			return drop(err)
		}
		s.Copies[idx].OriginSum = v.Sum
		if was == v.Sum {
			unused = append(unused, path) // the copy already holds this version: only its origin moves
			continue
		}
		rid, err := h.fs.newIdentity("r_", revisionsDir, "")
		if err != nil {
			return drop(err)
		}
		s.Revisions = append(s.Revisions, RevisionEntry{ID: rid, Of: c.File, Sum: was})
		ops = append(ops, intentOp{kind: opSwap, from: path, to: c.File, sum: v.Sum, was: was, rev: revisionsDir + "/" + rid, osum: v.Sum})
	}
	if len(ops) == 0 && slices.Equal(s.Copies, h.session.Copies) {
		return drop(nil)
	}
	if len(ops) > 0 {
		// A link in place of `.revisions/` is refused before anything commits.
		if err := h.fs.ensureRevisions(); err != nil {
			return drop(err)
		}
	}
	werr := h.writeSettled(s, ops)
	ac, err := afterCommit(werr)
	if err != nil {
		return drop(err)
	}
	// What no operation names is removed, checked and synced, on every path. The
	// change is committed by now: a failure here is a failure after it.
	var cleanup error
	for _, p := range unused {
		cleanup = h.dropStage(p, cleanup)
	}
	if ac != nil || cleanup != nil {
		out := &AfterCommitError{Err: cleanup}
		if ac != nil {
			out.Err = errors.Join(ac.Err, cleanup)
			out.Finished = ac.Finished && cleanup == nil
		}
		return out
	}
	return nil
}

// PoolChange is a copy whose pool file holds other bytes than the copy does.
// Moved says the pool file also differs from the one the copy was taken from, so
// something outside changed it; CopyChanged says the copy itself differs from
// that origin version (renamed in the session). OriginPath is the file holding
// the origin version: the copy while it is unchanged, else the revision with the
// origin's checksum, else empty.
type PoolChange struct {
	Copy        CopyEntry
	Pool        PoolRead
	Moved       bool
	CopyChanged bool
	OriginPath  string
}

// PoolChanges lists the copies whose pool file holds other bytes than the copy
// does. It only reads. A pool file that is gone or cannot be read whole is not
// listed. Whether the two cast differently is for the caller to judge.
func (h *SessionHandle) PoolChanges() []PoolChange {
	h.mu.Lock()
	copies := slices.Clone(h.session.Copies)
	revs := slices.Clone(h.session.Revisions)
	h.mu.Unlock()
	var out []PoolChange
	for _, c := range copies {
		r, err := h.readPoolStable(c.OriginFile)
		if err != nil {
			continue
		}
		mine, err := h.fs.sumIf(c.File)
		if err != nil || mine == r.Sum {
			continue
		}
		ch := PoolChange{Copy: c, Pool: r, Moved: r.Sum != c.OriginSum, CopyChanged: mine != c.OriginSum}
		if !ch.CopyChanged {
			ch.OriginPath = h.CopyPath(c.File)
		} else if i := slices.IndexFunc(revs, func(v RevisionEntry) bool { return v.Of == c.File && v.Sum == c.OriginSum }); i >= 0 {
			ch.OriginPath = filepath.Join(h.Dir(), revisionsDir, revs[i].ID)
		}
		out = append(out, ch)
	}
	return out
}

// ReadCopy is the bytes of a copy, read the way the store reads its own files.
func (h *SessionHandle) ReadCopy(file string) ([]byte, error) {
	if !copyFilePattern.MatchString(file) {
		return nil, fmt.Errorf("%q is not a chart file of a session", file)
	}
	return h.fs.readRegular(file)
}

// Rewrite gives the copy file the bytes data, as one transaction: the file must
// still hold the bytes whose checksum is was (else ErrChartChanged), the check
// reads the staged version, and the version it replaces moves to `.revisions/`
// after the commit. The pool is not touched. A rename of a chart is this. An
// *AfterCommitError means the new version stands.
func (h *SessionHandle) Rewrite(file, was string, data []byte, check CheckFn) error {
	if err := h.usable(); err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.settle(); err != nil {
		return err
	}
	s := h.session
	s.Revisions = slices.Clone(s.Revisions)
	idx := slices.IndexFunc(s.Copies, func(c CopyEntry) bool { return c.File == file })
	if idx < 0 {
		return fmt.Errorf("the session holds no chart file %q", file)
	}
	cur, err := h.fs.sumIf(file)
	if err != nil {
		return err
	}
	if cur != was {
		return fmt.Errorf("%w: %s", ErrChartChanged, file)
	}
	sum := SumOf(data)
	if sum == was {
		return nil
	}
	staged, err := h.stageCopy(data, sum)
	if err != nil {
		return err
	}
	if err := h.checkStaged(staged, sum, check); err != nil {
		return h.dropStage(staged, err)
	}
	seam("copy-checked")
	rid, err := h.fs.newIdentity("r_", revisionsDir, "")
	if err != nil {
		return h.dropStage(staged, err)
	}
	if err := h.fs.ensureRevisions(); err != nil {
		return h.dropStage(staged, err)
	}
	s.Revisions = append(s.Revisions, RevisionEntry{ID: rid, Of: file, Sum: was})
	op := intentOp{kind: opSwap, from: staged, to: file, sum: sum, was: was, rev: revisionsDir + "/" + rid, osum: s.Copies[idx].OriginSum}
	ac, err := afterCommit(h.writeSettled(s, []intentOp{op}))
	if err != nil {
		return err
	}
	if ac != nil {
		ac.Bytes = data
		return ac
	}
	return nil
}

// LeaveOutcome says what became of a copy whose chart was removed from the
// panel.
type LeaveOutcome int

const (
	// LeftNone: the session holds no such copy.
	LeftNone LeaveOutcome = iota
	// LeftTrashed: the unchanged copy went to the session's trash.
	LeftTrashed
	// StayedChanged: the copy differs from the pool file it was taken from.
	StayedChanged
	// StayedPoolChanged: the pool file of that name holds other bytes now.
	StayedPoolChanged
	// StayedPoolGone: the pool file is gone, or cannot be read whole.
	StayedPoolGone
	// StayedAside: a chart set aside names the copy, so it stays for that
	// chart's return.
	StayedAside
)

// LeaveUnchanged is what `Del` does to the copy of a removed chart: an unchanged
// copy (its bytes are the checksum it was taken with, it has no variants, and
// the pool file of its name still has that checksum) goes to the session's
// trash with its index line, as one transaction (D45's one exception); any
// other copy stays, as an unused copy with its origin. The pool is only read.
// An *AfterCommitError means the move was made.
func (h *SessionHandle) LeaveUnchanged(file string) (LeaveOutcome, error) {
	if err := h.usable(); err != nil {
		return LeftNone, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.settle(); err != nil {
		return LeftNone, err
	}
	idx := slices.IndexFunc(h.session.Copies, func(c CopyEntry) bool { return c.File == file })
	if idx < 0 {
		return LeftNone, nil
	}
	c := h.session.Copies[idx]
	if slices.ContainsFunc(h.session.Aside, func(sl SessionSlot) bool { return sl.Chart.Source.File == file }) {
		return StayedAside, nil
	}
	mine, err := h.fs.sumIf(file)
	if err != nil {
		return LeftNone, err
	}
	if mine != c.OriginSum {
		return StayedChanged, nil
	}
	pool, err := h.readPoolStable(c.OriginFile)
	seam("trash-checked")
	switch {
	case err != nil:
		return StayedPoolGone, nil
	case pool.Sum != c.OriginSum:
		return StayedPoolChanged, nil
	}
	err = h.trashLocked(file, c.OriginSum)
	if errors.Is(err, errChangedMeanwhile) {
		return StayedChanged, nil
	}
	return LeftTrashed, err
}

// errChangedMeanwhile: the copy no longer has the checksum the leave checked.
var errChangedMeanwhile = errors.New("the copy changed after it was checked")

// trashLocked is the transaction, called by LeaveUnchanged under the handle's
// lock: the index as last written, without the copy's line and the slot lines
// that name it, with the trash entry; the chart file follows into `.trash/`
// after the commit point. A wantSum other than "" is the checksum the copy must
// still have. No key, button or command reaches it by hand.
func (h *SessionHandle) trashLocked(file, wantSum string) error {
	idx := slices.IndexFunc(h.session.Copies, func(c CopyEntry) bool { return c.File == file })
	if idx < 0 {
		return fmt.Errorf("the session holds no chart file %q", file)
	}
	c := h.session.Copies[idx]
	sum, err := h.fs.sumIf(file)
	if err != nil {
		return err
	}
	if sum == "" {
		return fmt.Errorf("the chart file %q is not there", file)
	}
	if wantSum != "" && sum != wantSum {
		return errChangedMeanwhile
	}
	id, err := h.fs.newIdentity("t_", trashDir, "")
	if err != nil {
		return err
	}
	if err := h.fs.ensureSub(trashDir); err != nil {
		return err
	}
	seam("trash-folder")
	s := h.session
	s.Copies = slices.Delete(slices.Clone(s.Copies), idx, idx+1)
	s.Trash = append(slices.Clone(s.Trash), TrashEntry{ID: id, Of: file, OriginFile: c.OriginFile, OriginSum: c.OriginSum, Sum: sum})
	s.Slots = slices.DeleteFunc(slices.Clone(s.Slots), func(sl SessionSlot) bool { return sl.Chart.Source.File == file })
	op := intentOp{kind: opTrash, from: file, to: trashDir + "/" + id, sum: sum, origin: hex.EncodeToString([]byte(c.OriginFile)), osum: c.OriginSum}
	ac, err := afterCommit(h.writeSettled(s, []intentOp{op}))
	if err != nil {
		return err
	}
	if ac != nil {
		return ac
	}
	return nil
}

// checkChartFiles is the read-only check after recovery: every chart file in
// the folder is named by the index and every named one is there; the same for
// `.revisions/`.
func (h *SessionHandle) checkChartFiles(s Session) error {
	want := map[string]bool{}
	for _, c := range s.Copies {
		want[c.File] = true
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
	have := map[string]bool{}
	for _, e := range entries {
		if copyFilePattern.MatchString(e.Name()) {
			have[e.Name()] = true
			if err := h.fs.requirePlain(e.Name()); err != nil {
				return fmt.Errorf("%w: %v", errIndexUnreadable, err)
			}
			if !want[e.Name()] {
				return fmt.Errorf("%w: the folder holds the chart file %q, which the index does not name", errIndexUnreadable, e.Name())
			}
		}
	}
	for f := range want {
		if !have[f] {
			return fmt.Errorf("%w: the index names the chart file %q, which is not there", errIndexUnreadable, f)
		}
	}
	revWant := map[string]bool{}
	for _, r := range s.Revisions {
		revWant[r.ID] = true
	}
	if st, lerr := h.fs.root.Lstat(revisionsDir); lerr == nil && (st.Mode()&os.ModeSymlink != 0 || !st.IsDir()) {
		return fmt.Errorf("%w: %s is a link or not a folder", errIndexUnreadable, revisionsDir)
	}
	rd, err := h.fs.root.Open(revisionsDir)
	if errors.Is(err, fs.ErrNotExist) {
		if len(revWant) > 0 {
			return fmt.Errorf("%w: the index names revisions, and there is no %s", errIndexUnreadable, revisionsDir)
		}
		return h.checkTrash(s)
	}
	if err != nil {
		return err
	}
	revs, err := rd.ReadDir(-1)
	rd.Close()
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, e := range revs {
		if e.Name() == "replaced" {
			if err := h.fs.checkReplaced(); err != nil {
				return err
			}
			continue
		}
		if !revisionIDRe.MatchString(e.Name()) || !revWant[e.Name()] {
			return fmt.Errorf("%w: %s holds %q, which the index does not name", errIndexUnreadable, revisionsDir, e.Name())
		}
		if err := h.fs.requirePlain(revisionsDir + "/" + e.Name()); err != nil {
			return fmt.Errorf("%w: %v", errIndexUnreadable, err)
		}
		seen[e.Name()] = true
	}
	for id := range revWant {
		if !seen[id] {
			return fmt.Errorf("%w: the index names the revision %q, which is not there", errIndexUnreadable, id)
		}
	}
	return h.checkTrash(s)
}

// checkTrash is the same check for `.trash/`: every file is named by the index,
// is a plain file, and every entry of the index has its file.
func (h *SessionHandle) checkTrash(s Session) error {
	want := map[string]bool{}
	for _, t := range s.Trash {
		want[t.ID] = true
	}
	if st, lerr := h.fs.root.Lstat(trashDir); lerr == nil && (st.Mode()&os.ModeSymlink != 0 || !st.IsDir()) {
		return fmt.Errorf("%w: %s is a link or not a folder", errIndexUnreadable, trashDir)
	}
	d, err := h.fs.root.Open(trashDir)
	if errors.Is(err, fs.ErrNotExist) {
		if len(want) > 0 {
			return fmt.Errorf("%w: the index names trashed charts, and there is no %s", errIndexUnreadable, trashDir)
		}
		return nil
	}
	if err != nil {
		return err
	}
	entries, err := d.ReadDir(-1)
	d.Close()
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, e := range entries {
		if !trashIDRe.MatchString(e.Name()) || !want[e.Name()] {
			return fmt.Errorf("%w: %s holds %q, which the index does not name", errIndexUnreadable, trashDir, e.Name())
		}
		if err := h.fs.requirePlain(trashDir + "/" + e.Name()); err != nil {
			return fmt.Errorf("%w: %v", errIndexUnreadable, err)
		}
		seen[e.Name()] = true
	}
	for id := range want {
		if !seen[id] {
			return fmt.Errorf("%w: the index names the trashed chart %q, which is not there", errIndexUnreadable, id)
		}
	}
	return nil
}

// narrowCopies brings a chart file wider than 0600 back to 0600 and a revision
// wider than 0400 back to 0400, on the open file.
func (h *SessionHandle) narrowCopies() error {
	for _, c := range h.session.Copies {
		if err := narrowFile(h.fs, c.File, 0o077, h.fs.mark); err != nil {
			return err
		}
	}
	for _, r := range h.session.Revisions {
		if err := narrowFile(h.fs, revisionsDir+"/"+r.ID, 0o377, h.fs.mark); err != nil {
			return err
		}
	}
	for _, t := range h.session.Trash {
		if err := narrowFile(h.fs, trashDir+"/"+t.ID, 0o077, h.fs.mark); err != nil {
			return err
		}
	}
	return nil
}

// requirePlain refuses rel unless it is a regular file of one name, looked at
// through the root and never followed.
func (f sessFS) requirePlain(rel string) error {
	st, err := f.root.Lstat(rel)
	if err != nil {
		return err
	}
	if sys, ok := st.Sys().(*syscall.Stat_t); !st.Mode().IsRegular() || !ok || sys.Nlink != 1 {
		return fmt.Errorf("%s is not a plain file of its own", rel)
	}
	return nil
}

func narrowFile(f sessFS, rel string, drop os.FileMode, mark func()) error {
	if err := f.requirePlain(rel); err != nil {
		return err
	}
	file, err := f.root.OpenFile(rel, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer file.Close()
	st, err := file.Stat()
	if err != nil {
		return err
	}
	if st.Mode().Perm()&drop == 0 {
		return nil
	}
	mark()
	return file.Chmod(st.Mode().Perm() &^ drop)
}

// The seams a copy and a refresh pass, in order; the crash tests kill a real
// process at each. The seams after "commit-synced" and before "intent-removed"
// belong to the operations the intent names.
var (
	// rewriteSeams are the seams of Rewrite: a refresh without the second read.
	trashSeams   = []string{"trash-checked", "trash-folder", "staged", "staging-synced", "intent-staged", "intent-written", "intent-synced", "before-exchange", "exchanged", "committed", "commit-synced", "trash-verified", "trash-renamed", "trash-moved", "ops-finished", "intent-removed", "finished"}
	rewriteSeams = []string{"copy-staged", "copy-checked", "staged", "staging-synced", "intent-staged", "intent-written", "intent-synced", "before-exchange", "exchanged", "committed", "commit-synced", "swap-verified", "swapped", "revision-renamed", "revision-moved", "ops-finished", "intent-removed", "finished"}
	admitSeams   = []string{"copy-staged", "copy-reread", "copy-checked", "staged", "staging-synced", "intent-staged", "intent-written", "intent-synced", "before-exchange", "exchanged", "committed", "commit-synced", "publish-verified", "published", "ops-finished", "intent-removed", "finished"}
	refreshSeams = []string{"copy-staged", "copy-reread", "copy-checked", "staged", "staging-synced", "intent-staged", "intent-written", "intent-synced", "before-exchange", "exchanged", "committed", "commit-synced", "swap-verified", "swapped", "revision-renamed", "revision-moved", "ops-finished", "intent-removed", "finished"}
)

// IsCopyFile says whether name is the identity of a chart file of a session.
func IsCopyFile(name string) bool { return copyFilePattern.MatchString(name) }

// lateOpenRoot opens the charts folder that was absent at start, at the real
// path it was judged on; a test replaces it to make the open fail or to move
// the path.
var lateOpenRoot = os.OpenRoot

// openLate opens the charts folder that was absent at start. The path is
// resolved once; the places are judged on that real path; the root is opened at
// it, and what was opened must be the folder at it and none of the folders that
// hold the session, which are known by identity so a move of their path changes
// nothing. A refusal is errRefusedPlace; any other error may pass.
func (h *SessionHandle) openLate() (*os.Root, error) {
	real, err := realPath(h.poolLate)
	if err != nil {
		return nil, err
	}
	if sess, err := realPath(h.sessions); err == nil && (within(real, sess) || within(sess, real)) {
		return nil, errRefusedPlace
	}
	r, err := lateOpenRoot(real)
	if err != nil {
		return nil, err
	}
	opened, err := r.Stat(".")
	if err == nil {
		var at fs.FileInfo
		if at, err = os.Stat(real); err == nil && !os.SameFile(opened, at) {
			err = errRefusedPlace
		}
	}
	for _, keep := range h.apart {
		if err == nil && os.SameFile(opened, keep) {
			err = errRefusedPlace
		}
	}
	if err != nil {
		r.Close()
		return nil, err
	}
	return r, nil
}

// notAFolder is true when what stands at path, or at the nearest part of it
// that exists, is not a folder: wrong for good, unlike a failure that may pass.
func notAFolder(path string) bool {
	for p := path; ; p = filepath.Dir(p) {
		if fi, err := os.Stat(p); err == nil {
			return !fi.IsDir()
		}
		if filepath.Dir(p) == p {
			return false
		}
	}
}
