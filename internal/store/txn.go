package store

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"
	"syscall"
)

// txn.go is ground rule 4: writes in a session folder that a crash cannot tear.
//
// Every write goes to a temporary file in the folder's own .staging/. Then come
// a sync of the file, a rename, and a sync of every folder the rename changed.
// A change that touches more than one file is one transaction:
//
//  1. every new file is staged and synced, and .staging/ is synced;
//  2. the intent is written (staged, synced, renamed to .staging/intent) and
//     .staging/ is synced: what will change, with each file's checksum;
//  3. THE COMMIT POINT is the rename of the staged index over `index`, then a
//     sync of the session folder. The intent names that rename, and recovery
//     tells which side of it a crash fell on by the index's own checksum;
//  4. the rest of the change is finished, then the intent is removed.
//
// Before the commit point recovery undoes the change by discarding what was
// staged; after it, recovery finishes it. Nothing Sextile published is ever
// unlinked to undo: a new file would be published only AFTER the index that
// names it, so there is nothing published to take back. Every step of recovery
// can be repeated, so a crash during recovery is safe too, and recovery runs
// only while the session's lock is held.
//
// The intent is a short strict text, one `op:` line for each operation:
//
//	intent: 1
//	op: replace-index from=.staging/<name> sum=<sha256> base=<sha256|none> keep=.revisions/replaced/<name>.new
//	end
//
// keep is written when there is a base. If the exchange takes out of `index` a
// file that is not the base, something else wrote it: it is moved to keep, not
// overwritten and not put back (decision 0115). An intent without keep, from an
// earlier build, puts that file back and drops the change, as that build did.
//
// The first operation is always replace-index, and it alone is the commit point.
// What follows it is finished only after it:
//
//	op: publish from=.staging/<name> to=c_<hex>.as sum= origin=<hex of the pool name> osum=
//	op: swap from=.staging/<name> to=c_<hex>.as sum= was= rev=.revisions/r_<hex> osum=
//	op: trash from=c_<hex>.as to=.trash/t_<hex> sum= origin=<hex of the pool name> osum=
//
// publish gives a new chart file its identity (a rename that refuses an existing
// name). swap exchanges a refreshed version with the copy and moves the version
// it replaced into `.revisions/`. publish and swap have a staged source. trash
// moves a live copy into `.trash/` and has none: its `from` is the copy itself,
// so nothing that discards staged files may ever remove it. Each carries the
// file's identity, origin and checksum. An intent holding any other operation is one this build cannot read
// whole.

// The seams of replace-index, in the order the transaction passes them; the
// crash tests kill a real process at each one. recoverySeams are the same for
// recovery itself.
var (
	// keepSeams are passed only when the exchange took out another writer's
	// index, after "exchanged" (or "recovery-start").
	keepSeams         = []string{"keep-folder", "kept", "kept-synced"}
	replaceIndexSeams = []string{"staged", "staging-synced", "intent-staged", "intent-written", "intent-synced", "before-exchange", "exchanged", "committed", "commit-synced", "intent-removed", "finished"}
	recoverySeams     = []string{"recovery-start", "recovery-op", "recovery-intent-removed", "recovery-swept", "recovery-synced"}
)

// txnSeam, when set, is called at each seam by name. Only the crash tests' child
// process sets it (to kill itself); production never assigns it.
var txnSeam func(name string)

// fsTrace, when set, is called with every state-changing file operation and
// every sync, in order. Only the sync-counting tests set it.
var fsTrace func(op, path string)

func seam(name string) {
	if txnSeam != nil {
		txnSeam(name)
	}
}

func trace(op, path string) {
	if fsTrace != nil {
		fsTrace(op, path)
	}
}

// fsyncFile flushes a file; a variable so a test can make it fail.
var fsyncFile = func(f *os.File) error { return f.Sync() }

// sessFS is the I/O of one session folder, confined to it: names that leave the
// folder, by `..` or by a link, are refused by the root itself.
type sessFS struct {
	root *os.Root
	// touched, when set, says something in the folder was made, changed or
	// taken away: a refusal after it cannot claim the session was not changed.
	touched *bool
	// kept, when set, is told the name of each index another writer wrote,
	// the moment it is moved into .revisions/replaced.
	kept func(rel string)
}

func (f sessFS) mark() {
	if f.touched != nil {
		*f.touched = true
	}
}

// exchangeFn and renameNoReplaceFn are the atomic renames of exchange_*.go; a
// test replaces them to answer as a file system without them would.
var (
	exchangeFn        = exchangeNames
	renameNoReplaceFn = renameNoReplaceIn
)

// ErrNoAtomicSwap is a file system that cannot swap two names in one step: the
// commit would have a window in which another writer's index is overwritten, so
// Sextile writes nothing there.
var ErrNoAtomicSwap = errors.New("this file system cannot swap two files in one step, so Sextile writes nothing here")

// rootParent opens the folder holding rel through root, so that a link put in
// place of a folder on the way cannot take the rename outside the session,
// and gives the last part of rel, which the rename uses relative to it.
func rootParent(root *os.Root, rel string) (*os.File, string, error) {
	dir, name := path.Split(rel)
	if dir == "" {
		dir = "."
	}
	d, err := root.Open(strings.TrimSuffix(dir, "/"))
	if err != nil {
		return nil, "", err
	}
	return d, name, nil
}

// exchange swaps two names atomically (see exchange_*.go).
func (f sessFS) exchange(a, b string) error {
	err := exchangeFn(f.root, a, b)
	if err == nil {
		f.mark()
	}
	return err
}

func (f sessFS) create(rel string) (*os.File, error) {
	file, err := f.root.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o600)
	if err == nil {
		f.mark()
		trace("create", rel)
	}
	return file, err
}

func (f sessFS) syncFile(file *os.File, rel string) error {
	trace("syncfile", rel)
	return fsyncFile(file)
}

// syncDir flushes the folder rel's entries. Every error counts, EINVAL and
// ENOTSUP too: a folder that cannot be flushed cannot make a rename durable,
// and the session is refused at open for exactly that (fscheck.go).
func (f sessFS) syncDir(rel string) error {
	trace("syncdir", rel)
	d, err := f.root.Open(rel)
	if err != nil {
		return err
	}
	defer d.Close()
	if err := syncFolderFile(d); err != nil {
		return fmt.Errorf("%w: %v", ErrCannotSyncFolder, err)
	}
	return nil
}

func (f sessFS) rename(from, to string) error {
	err := f.root.Rename(from, to)
	if err == nil {
		f.mark()
		trace("rename", from+">"+to)
	}
	return err
}

func (f sessFS) remove(rel string) error {
	err := f.root.Remove(rel)
	if err == nil {
		f.mark()
		trace("remove", rel)
	}
	return err
}

// narrowIndex removes group and other access from the index, on the open file.
func (f sessFS) narrowIndex() error {
	file, err := f.root.OpenFile(indexFile, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer file.Close()
	st, err := file.Stat()
	if err != nil {
		return err
	}
	if st.Mode().Perm()&0o077 == 0 {
		return nil
	}
	f.mark()
	return file.Chmod(st.Mode().Perm() &^ 0o077)
}

func (f sessFS) mkdir(rel string) error {
	err := f.root.Mkdir(rel, 0o700)
	if err == nil {
		f.mark()
		trace("mkdir", rel)
	}
	return err
}

// maxFileRead bounds what Sextile reads of its own files: a session's index is
// a text of a few kilobytes; a file past this is not one.
const maxFileRead = 64 << 20

// readRegular reads rel only if it is a regular file with one name, never
// through a link. fs.ErrNotExist is returned as is.
func (f sessFS) readRegular(rel string) ([]byte, error) {
	file, err := f.root.OpenFile(rel, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		if errors.Is(err, syscall.ELOOP) {
			return nil, fmt.Errorf("%s is a link, not a file", rel)
		}
		return nil, err
	}
	defer file.Close()
	st, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if sys, ok := st.Sys().(*syscall.Stat_t); !st.Mode().IsRegular() || !ok || sys.Nlink != 1 {
		return nil, fmt.Errorf("%s is not a plain file of its own", rel)
	}
	b, err := io.ReadAll(io.LimitReader(file, maxFileRead+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxFileRead {
		return nil, fmt.Errorf("%s is too large to be read", rel)
	}
	return b, nil
}

// SumOf is the sha256 of b in hex.
func SumOf(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// noSum is the base of a first generation: there is no index yet.
const noSum = "none"

// indexSum is the checksum of the index on disk, or noSum when there is none.
func (f sessFS) indexSum() (string, error) {
	b, err := f.readRegular(indexFile)
	if errors.Is(err, fs.ErrNotExist) {
		return noSum, nil
	}
	if err != nil {
		return "", err
	}
	return SumOf(b), nil
}

// stagedName is a fresh name in .staging/: made, not guessed, so two writers
// never share one.
func stagedName(prefix string) string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("store: no randomness for a staging name: " + err.Error())
	}
	return stagingDir + "/" + prefix + hex.EncodeToString(b[:])
}

// ensureStaging makes .staging/ when it is absent and syncs the session
// folder that gained it.
func (f sessFS) ensureStaging() error {
	st, err := f.root.Lstat(stagingDir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if err := f.mkdir(stagingDir); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
		return f.syncDir(".")
	case err != nil:
		return err
	case !st.IsDir():
		return fmt.Errorf("%s is not a folder", stagingDir)
	}
	return nil
}

// stageFile writes data to a new file under .staging/ and syncs it.
func (f sessFS) stageFile(prefix string, data []byte) (string, error) {
	rel := stagedName(prefix)
	file, err := f.create(rel)
	if err != nil {
		return "", err
	}
	_, werr := file.Write(data)
	if werr == nil {
		werr = f.syncFile(file, rel)
	}
	if cerr := file.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return "", werr
	}
	return rel, nil
}

// An intent this build cannot read whole.
var errIntentUnreadable = errors.New("an unfinished change in the session cannot be read, so nothing was changed")

// ErrIndexChangedOutside is an index that is neither the one this window accepted
// nor the one an unfinished change expects: something else wrote it.
var ErrIndexChangedOutside = errors.New("the session's index was changed by something else, so nothing was changed")

const intentFile = stagingDir + "/intent"

var (
	stagedPattern = regexp.MustCompile(`^\.staging/[a-z0-9-]+$`)
	sumPattern    = regexp.MustCompile(`^([0-9a-f]{64}|none)$`)
)

const (
	opReplaceIndex = "replace-index"
	opPublish      = "publish"
	opSwap         = "swap"
	opTrash        = "trash"
)

// intentOp is one operation of an intent. An empty kind is replace-index.
type intentOp struct {
	kind                                              string
	from, to, sum, base, was, rev, origin, osum, keep string
}

var (
	hexPattern = regexp.MustCompile(`^([0-9a-f]{2})+$`)
)

func formatIntent(ops []intentOp) string {
	var b strings.Builder
	b.WriteString("intent: 1\n")
	for _, op := range ops {
		switch op.kind {
		case "", opReplaceIndex:
			fmt.Fprintf(&b, "op: replace-index from=%s sum=%s base=%s", op.from, op.sum, op.base)
			if op.keep != "" {
				fmt.Fprintf(&b, " keep=%s", op.keep)
			}
			b.WriteString("\n")
		case opPublish:
			fmt.Fprintf(&b, "op: publish from=%s to=%s sum=%s origin=%s osum=%s\n", op.from, op.to, op.sum, op.origin, op.osum)
		case opTrash:
			fmt.Fprintf(&b, "op: trash from=%s to=%s sum=%s origin=%s osum=%s\n", op.from, op.to, op.sum, op.origin, op.osum)
		case opSwap:
			fmt.Fprintf(&b, "op: swap from=%s to=%s sum=%s was=%s rev=%s osum=%s\n", op.from, op.to, op.sum, op.was, op.rev, op.osum)
		}
	}
	b.WriteString("end\n")
	return b.String()
}

// intentFields reads `key=value` words in exactly the order of keys.
func intentFields(rest string, keys ...string) ([]string, bool) {
	fields := strings.Split(rest, " ")
	if len(fields) != len(keys) {
		return nil, false
	}
	vals := make([]string, len(keys))
	for i, key := range keys {
		v, ok := strings.CutPrefix(fields[i], key+"=")
		if !ok {
			return nil, false
		}
		vals[i] = v
	}
	return vals, true
}

func realSum(s string) bool { return sumPattern.MatchString(s) && s != noSum }

// parseIntent reads an intent whole or not at all: exactly the lines
// formatIntent writes, and nothing else. The first operation is replace-index,
// the only one.
func parseIntent(b []byte) ([]intentOp, error) {
	lines := strings.Split(string(b), "\n")
	if len(lines) < 4 || lines[len(lines)-1] != "" || lines[0] != "intent: 1" || lines[len(lines)-2] != "end" {
		return nil, errIntentUnreadable
	}
	var ops []intentOp
	for n, line := range lines[1 : len(lines)-2] {
		rest, ok := strings.CutPrefix(line, "op: ")
		if !ok {
			return nil, errIntentUnreadable
		}
		kind, rest, _ := strings.Cut(rest, " ")
		if (n == 0) != (kind == opReplaceIndex) {
			return nil, errIntentUnreadable
		}
		var op intentOp
		op.kind = kind
		switch kind {
		case opReplaceIndex:
			v, ok := intentFields(rest, "from", "sum", "base", "keep")
			if !ok {
				v, ok = intentFields(rest, "from", "sum", "base")
			}
			if !ok {
				return nil, errIntentUnreadable
			}
			op.from, op.sum, op.base = v[0], v[1], v[2]
			if len(v) == 4 {
				op.keep = v[3]
				if op.base == noSum || !isUnseenPath(op.keep) {
					return nil, errIntentUnreadable
				}
			}
			if !stagedPattern.MatchString(op.from) || !realSum(op.sum) || !sumPattern.MatchString(op.base) {
				return nil, errIntentUnreadable
			}
		case opPublish:
			v, ok := intentFields(rest, "from", "to", "sum", "origin", "osum")
			if !ok {
				return nil, errIntentUnreadable
			}
			op.from, op.to, op.sum, op.origin, op.osum = v[0], v[1], v[2], v[3], v[4]
			if !stagedPattern.MatchString(op.from) || !copyFilePattern.MatchString(op.to) || !realSum(op.sum) || !hexPattern.MatchString(op.origin) || !realSum(op.osum) {
				return nil, errIntentUnreadable
			}
		case opTrash:
			v, ok := intentFields(rest, "from", "to", "sum", "origin", "osum")
			if !ok {
				return nil, errIntentUnreadable
			}
			op.from, op.to, op.sum, op.origin, op.osum = v[0], v[1], v[2], v[3], v[4]
			if !copyFilePattern.MatchString(op.from) || !isTrashPath(op.to) || !realSum(op.sum) || !hexPattern.MatchString(op.origin) || !realSum(op.osum) {
				return nil, errIntentUnreadable
			}
		case opSwap:
			v, ok := intentFields(rest, "from", "to", "sum", "was", "rev", "osum")
			if !ok {
				return nil, errIntentUnreadable
			}
			op.from, op.to, op.sum, op.was, op.rev, op.osum = v[0], v[1], v[2], v[3], v[4], v[5]
			if !stagedPattern.MatchString(op.from) || !copyFilePattern.MatchString(op.to) || !realSum(op.sum) || !realSum(op.was) || op.was == op.sum || !isRevisionPath(op.rev) || !realSum(op.osum) {
				return nil, errIntentUnreadable
			}
		default:
			return nil, errIntentUnreadable
		}
		ops = append(ops, op)
	}
	if len(ops) < 1 {
		return nil, errIntentUnreadable
	}
	return ops, nil
}

// replaceIndex is the transaction that gives `index` the bytes data, whole.
// base is the checksum of the index this window last read or wrote (noSum for
// none). An index something else wrote since is not overwritten: the exchange
// takes it out whole, and it is kept in .revisions/replaced (keepDisplaced).
// When there is no index at all, data is written as a first generation.
//
// ops are what is finished after the commit point (publish, swap, trash): the
// staged files of publish and swap already exist and are synced; a trash has
// none, it moves a live copy. The intent names them with the index.
func (f sessFS) replaceIndex(data []byte, base string, ops []intentOp, committed func()) error {
	if committed == nil {
		committed = func() {}
	}
	cur, err := f.indexSum()
	if err != nil {
		return err
	}
	keep := ""
	if cur == noSum {
		base = noSum // nothing to keep: the index is gone
	} else if base != noSum {
		if keep, err = f.freeKeptName(); err != nil {
			return err
		}
	}
	if err := f.ensureStaging(); err != nil {
		return err
	}
	staged, err := f.stageFile("i-", data)
	if err != nil {
		return err
	}
	seam("staged")
	if err := f.syncDir(stagingDir); err != nil {
		return err
	}
	seam("staging-synced")

	text := formatIntent(append([]intentOp{{kind: opReplaceIndex, from: staged, sum: SumOf(data), base: base, keep: keep}}, ops...))
	tmp, err := f.stageFile("n-", []byte(text))
	if err != nil {
		return err
	}
	seam("intent-staged")
	if err := f.rename(tmp, intentFile); err != nil {
		return err
	}
	seam("intent-written")
	if err := f.syncDir(stagingDir); err != nil {
		return err
	}
	seam("intent-synced")

	if err := f.commitIndex(staged, base, keep, ops, committed); err != nil {
		return err
	}
	seam("committed")
	if err := f.syncDir("."); err != nil {
		return err
	}
	seam("commit-synced")
	if err := f.finishOps(ops, ""); err != nil {
		return err
	}

	if err := f.remove(intentFile); err != nil {
		return err
	}
	seam("intent-removed")
	if err := f.syncDir(stagingDir); err != nil {
		return err
	}
	seam("finished")
	return nil
}

// errNoExchange is a system, kernel or file system with no atomic exchange.
var errNoExchange = errors.New("no atomic exchange here")

// commitIndex is the commit point: the staged bytes become `index`, and an
// index that something else changed since this window accepted it is never
// overwritten.
//
// The staged file and `index` swap names in one atomic step (renameat2
// RENAME_EXCHANGE on Linux, renameatx_np RENAME_SWAP on macOS). What was at
// `index` is then at the staged name, and is compared with the baseline: when it
// differs, something else wrote it, and it is kept (verifySwapped). Nothing is
// lost and no window is left. A first generation (no index yet) uses
// RENAME_NOREPLACE the same way. A file system without these is refused when
// the session is opened (probeExchange), so there is no plain-rename path here.
func (f sessFS) commitIndex(staged, base, keep string, ops []intentOp, committed func()) error {
	seam("before-exchange")
	var err error
	if base == noSum {
		err = renameNoReplaceFn(f.root, staged, indexFile)
		if err == nil {
			f.mark()
		}
	} else {
		err = f.exchange(staged, indexFile)
	}
	switch {
	case err == nil:
		trace("rename", staged+">"+indexFile)
		seam("exchanged")
		if base == noSum {
			committed()
			return nil
		}
		return f.verifySwapped(staged, base, keep, committed)
	case errors.Is(err, fs.ErrExist):
		return f.abandon(staged, ops) // an index appeared where there was none
	case errors.Is(err, errNoExchange):
		return ErrNoAtomicSwap
	}
	return err
}

// verifySwapped compares what the exchange took out of `index`, now at the
// staged name, with the baseline. The same: it is the old index and goes. Not
// the same, or not readable: it is another writer's and is moved to keep; the
// new index stands. A write with a base always has a keep (replaceIndex).
func (f sessFS) verifySwapped(staged, base, keep string, committed func()) error {
	old, err := f.readRegular(staged)
	if err == nil && SumOf(old) == base {
		committed() // the index it took out was the baseline: the new one stands
		return f.remove(staged)
	}
	committed() // the new index stands; the one it took out is kept, read or not
	return f.keepDisplaced(staged, keep)
}

// abandon takes a change back before its commit point: the intent goes first
// (so recovery never finds one that names a file already gone), then the staged
// file, and the answer is ErrIndexChangedOutside.
func (f sessFS) abandon(staged string, ops []intentOp) error {
	if err := f.remove(intentFile); err != nil {
		return err
	}
	if err := f.remove(staged); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, op := range ops {
		if !discardsStage(op) {
			continue
		}
		if err := f.remove(op.from); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	if err := f.syncDir(stagingDir); err != nil {
		return err
	}
	return ErrIndexChangedOutside
}

// recover finishes or undoes what a crash left, then sweeps .staging/. It runs
// only while the session's lock is held, before anything is read, and repeats
// safely: the intent is removed only after every operation is settled.
func (f sessFS) recover() error { return f.recoverWith(false) }

// recoverWith is recover; force flushes the staging folder and the session
// folder at its end even when there was nothing to recover (after a write that
// failed past its commit point, an earlier flush may be the one that failed).
func (f sessFS) recoverWith(force bool) error {
	did := false // there was an intent or a leftover to settle
	seam("recovery-start")
	st, err := f.root.Lstat(stagingDir)
	if errors.Is(err, fs.ErrNotExist) {
		seam("recovery-op")
		seam("recovery-intent-removed")
		seam("recovery-swept")
		seam("recovery-synced")
		return nil
	}
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return fmt.Errorf("%s is not a folder", stagingDir)
	}
	b, err := f.readRegular(intentFile)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		seam("recovery-op")
		seam("recovery-intent-removed")
	case err != nil:
		return errIntentUnreadable
	default:
		did = true
		ops, err := parseIntent(b)
		if err != nil {
			return err
		}
		committed, err := f.settleIndexOp(ops[0], len(ops) > 1)
		if err != nil {
			return err
		}
		if committed {
			// The index names what the rest of the change puts in place: finish it.
			if err := f.finishOps(ops[1:], "recovery-"); err != nil {
				return err
			}
		} else {
			// Not committed: what was staged for the rest is discarded.
			for _, op := range ops[1:] {
				if !discardsStage(op) {
					continue
				}
				if err := f.remove(op.from); err != nil && !errors.Is(err, fs.ErrNotExist) {
					return err
				}
			}
		}
		seam("recovery-op")
		if err := f.remove(intentFile); err != nil {
			return err
		}
		seam("recovery-intent-removed")
		if err := f.syncDir(stagingDir); err != nil {
			return err
		}
	}
	// What no intent names goes only now, with recovery done.
	d, err := f.root.Open(stagingDir)
	if err != nil {
		return err
	}
	entries, err := d.ReadDir(-1)
	d.Close()
	if err != nil {
		return err
	}
	for _, e := range entries {
		did = true
		if err := f.remove(stagingDir + "/" + e.Name()); err != nil {
			return err
		}
	}
	seam("recovery-swept")
	// Recovery is finished only once its removals and renames are on disk: the
	// staging folder and the session folder are flushed. When it settled
	// something, or is asked to be sure (force), that is always done.
	if did || force {
		if err := f.syncDir(stagingDir); err != nil {
			return err
		}
		if err := f.syncDir("."); err != nil {
			return err
		}
	}
	seam("recovery-synced")
	return nil
}

// settleIndexOp settles the replace-index operation of an intent and says
// whether the change is committed: the new index stands.
func (f sessFS) settleIndexOp(op intentOp, more bool) (committed bool, err error) {
	cur, err := f.indexSum()
	if err != nil {
		return false, err
	}
	if op.keep != "" {
		return f.settleKeepOp(op, cur, more)
	}
	// An intent without keep, from the build before it.
	switch cur {
	case op.sum:
		// Committed: the change is whole, but the folder that holds its
		// rename may not have been flushed before the crash.
		if err := f.syncDir("."); err != nil {
			return false, err
		}
		committed = true
		// An exchange leaves what it took out of `index` at the staged name.
		// If that is not the old index, it is another writer's: the swap is
		// made again so that version stands, and the change is dropped.
		if op.base != noSum {
			if old, rerr := f.readRegular(op.from); rerr == nil && SumOf(old) != op.base {
				if xerr := f.exchange(op.from, indexFile); xerr != nil {
					return false, xerr
				}
				seam("recovery-swapped-back")
				if serr := f.syncDir("."); serr != nil {
					return false, serr
				}
				committed = false
			}
		}
	case op.base: // not committed: undone by discarding what was staged
	default:
		// The index is neither the old one nor the new one. If the staged
		// file is still the new one, an earlier recovery (or the writer) had
		// swapped another writer's version back and stopped before it was done:
		// that version stands, and only our staged copy and the intent go.
		// Anything else is not a state this build made.
		staged, rerr := f.readRegular(op.from)
		if rerr != nil || SumOf(staged) != op.sum {
			return false, ErrIndexChangedOutside
		}
	}
	if err := f.remove(op.from); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	return committed, nil
}

// settleKeepOp settles a replace-index that carries keep. Committed is the
// index holding the new bytes. The staged file is then one of four: the new
// index never exchanged in, the base exchanged out, another writer's index
// exchanged out, or gone (removed or kept by an earlier attempt). Only the
// first two are removed. Anything else is kept, whatever the index holds now
// and whether or not it can be read, so nothing another writer wrote is
// lost; a keep already made is flushed again.
//
// When the index was exchanged (the staged file is not the new index) and now
// holds neither the new bytes nor the base, something wrote it after the
// commit point. Whether the rest of the change (more) belongs to it cannot be
// told, so recovery refuses, as the build before keep did, and discards none of
// it.
func (f sessFS) settleKeepOp(op intentOp, cur string, more bool) (committed bool, err error) {
	committed = cur == op.sum
	if committed {
		// The folder that holds the commit's rename may not have been
		// flushed before the crash.
		if err := f.syncDir("."); err != nil {
			return false, err
		}
	}
	b, rerr := f.readRegular(op.from)
	exchanged := !(rerr == nil && SumOf(b) == op.sum)
	if rerr == nil && (SumOf(b) == op.sum || SumOf(b) == op.base) {
		if err := f.remove(op.from); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false, err
		}
	} else if err := f.keepDisplaced(op.from, op.keep); err != nil {
		return false, err
	}
	if !committed && exchanged && cur != op.base && more {
		return false, ErrIndexChangedOutside
	}
	return committed, nil
}

// discardsStage says whether an operation that did not commit has a staged file
// to discard. A trash operation's `from` is the live chart file: undoing the
// change leaves it where it is.
func discardsStage(op intentOp) bool { return stagedPattern.MatchString(op.from) }

// isRevisionPath says whether rel is `.revisions/<revision identity>`: the one
// grammar of a revision's name is revisionIDRe's (copies_index.go).
func isRevisionPath(rel string) bool {
	id, ok := strings.CutPrefix(rel, revisionsDir+"/")
	return ok && revisionIDRe.MatchString(id)
}
