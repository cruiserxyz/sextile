package store

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"syscall"
)

// txn_ops.go finishes what an intent names after its commit point. Each
// operation is decided from checksums alone, so the writer and recovery run the
// same code and a repeat is harmless: a file that already stands is left as it
// is, and a state this build did not make is refused (errRecovery), never
// guessed at.
//
// Nothing here unlinks a published file. publish moves a staged file to its
// identity with a rename that refuses an existing name. swap exchanges the new
// version with the copy and then moves the version it took out into
// `.revisions/`, where it is made 0400.

// finishOps runs the operations after the index's, in order. prefix is
// "recovery-" when recovery runs them, so a seam is told apart.
func (f sessFS) finishOps(ops []intentOp, prefix string) error {
	if len(ops) == 0 {
		return nil
	}
	if err := f.verifyOps(ops); err != nil {
		return err
	}
	for _, op := range ops {
		var err error
		switch op.kind {
		case opPublish:
			err = f.finishPublish(op, prefix)
			if err == nil {
				seam(prefix + "published")
			}
		case opSwap:
			err = f.finishSwap(op, prefix)
		case opTrash:
			err = f.finishTrash(op, prefix)
		default:
			err = errIntentUnreadable
		}
		if err != nil {
			return err
		}
	}
	for _, d := range []string{".", stagingDir} {
		if err := f.syncDir(d); err != nil {
			return err
		}
	}
	seam(prefix + "ops-finished")
	return nil
}

// verifyOps checks every operation against the index that is now on disk: the
// file it names is a copy the index lists, with the origin and the checksum the
// intent carries, and a swap's revision is one the index lists too. An intent
// that says something else is not one this build made.
func (f sessFS) verifyOps(ops []intentOp) error {
	b, err := f.readRegular(indexFile)
	if err != nil {
		return err
	}
	s, err := parseIndex(b)
	if err != nil {
		return err
	}
	for _, op := range ops {
		if op.kind == opTrash {
			if err := verifyTrash(s, op); err != nil {
				return err
			}
			continue
		}
		i := slices.IndexFunc(s.Copies, func(c CopyEntry) bool { return c.File == op.to })
		if i < 0 {
			return fmt.Errorf("%s is not a copy the index lists: %w", op.to, errRecovery)
		}
		c := s.Copies[i]
		if c.OriginSum != op.osum {
			return fmt.Errorf("%s has another origin checksum in the index: %w", op.to, errRecovery)
		}
		switch op.kind {
		case opPublish:
			name, err := hex.DecodeString(op.origin)
			if err != nil || string(name) != c.OriginFile || op.sum != c.OriginSum {
				return fmt.Errorf("%s has another origin in the index: %w", op.to, errRecovery)
			}
		case opSwap:
			id := strings.TrimPrefix(op.rev, revisionsDir+"/")
			if !slices.ContainsFunc(s.Revisions, func(r RevisionEntry) bool { return r.ID == id && r.Of == op.to && r.Sum == op.was }) {
				return fmt.Errorf("%s is not a revision the index lists: %w", op.rev, errRecovery)
			}
		}
	}
	return nil
}

// verifyTrash checks a trash operation against the index on disk: the chart is
// no longer a copy it lists, and its trash entry carries the identity, origin
// and checksums the intent does.
func verifyTrash(s Session, op intentOp) error {
	if slices.ContainsFunc(s.Copies, func(c CopyEntry) bool { return c.File == op.from }) {
		return fmt.Errorf("%s is still a copy the index lists: %w", op.from, errRecovery)
	}
	id := strings.TrimPrefix(op.to, trashDir+"/")
	name, err := hex.DecodeString(op.origin)
	if err != nil || !slices.ContainsFunc(s.Trash, func(t TrashEntry) bool {
		return t.ID == id && t.Of == op.from && t.Sum == op.sum && t.OriginFile == string(name) && t.OriginSum == op.osum
	}) {
		return fmt.Errorf("%s is not a trash entry the index lists: %w", op.to, errRecovery)
	}
	return nil
}

// readIf is the file's bytes' checksum, or "" when it is absent.
func (f sessFS) sumIf(rel string) (string, error) {
	b, err := f.readRegular(rel)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return SumOf(b), nil
}

func (f sessFS) renameNoReplace(from, to string) error {
	if err := renameNoReplaceFn(f.root, from, to); err != nil {
		if errors.Is(err, errNoExchange) {
			return ErrNoAtomicSwap
		}
		return err
	}
	f.mark()
	trace("rename", from+">"+to)
	return nil
}

func (f sessFS) finishPublish(op intentOp, prefix string) error {
	at, err := f.sumIf(op.to) // a regular file with one name, or an error
	if err != nil {
		return err
	}
	if at == op.sum {
		// The identity already stands. If the checked stage is still there too, the
		// file was not made by this rename: it is accepted only because it is a
		// plain file of one name with the expected bytes, and the stage goes.
		if _, serr := f.root.Lstat(op.from); serr == nil {
			// The adopted file and its folder are flushed before the stage, the
			// only other copy of those bytes, goes.
			if err := f.syncFileAt(op.to); err != nil {
				return err
			}
			if err := f.syncDir("."); err != nil {
				return err
			}
			if err := f.remove(op.from); err != nil {
				return err
			}
			if err := f.syncDir(stagingDir); err != nil {
				return err
			}
		} else if !errors.Is(serr, fs.ErrNotExist) {
			return serr
		}
		return nil
	}
	staged, err := f.sumIf(op.from)
	if err != nil {
		return err
	}
	if at != "" || staged != op.sum {
		return fmt.Errorf("%s is not as the intent expects: %w", op.to, errRecovery)
	}
	seam(prefix + "publish-verified")
	return f.renameNoReplace(op.from, op.to)
}

// ensureRevisions makes `.revisions/` (0700) and syncs the folder that gained it.
func (f sessFS) ensureRevisions() error { return f.ensureSub(revisionsDir) }

// ensureSub makes the folder dir of the session (0700) and syncs the folder that
// gained it; a link or a file in its place is refused.
func (f sessFS) ensureSub(dir string) error {
	st, err := f.root.Lstat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if err := f.mkdir(dir); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
		return f.syncDir(".")
	case err != nil:
		return err
	case !st.IsDir() || st.Mode()&os.ModeSymlink != 0:
		return fmt.Errorf("%s is not a folder", dir)
	}
	return nil
}

// finishTrash moves a chart file into `.trash/`, decided from checksums alone:
// the file at its identity with the expected bytes and no file at the trash
// name is renamed (no replace); the file already in the trash and none at the
// identity is done; anything else is a state this build did not make. Nothing
// is unlinked, so the chart is in the session or in the trash, never both.
func (f sessFS) finishTrash(op intentOp, prefix string) error {
	if err := f.ensureSub(trashDir); err != nil {
		return err
	}
	at, err := f.sumIf(op.from)
	if err != nil {
		return err
	}
	kept, err := f.sumIf(op.to)
	if err != nil {
		return err
	}
	switch {
	case at == op.sum && kept == "":
		seam(prefix + "trash-verified")
		if err := f.renameNoReplace(op.from, op.to); err != nil {
			return err
		}
	case at == "" && kept == op.sum:
	default:
		return fmt.Errorf("%s is not as the intent expects: %w", op.from, errRecovery)
	}
	seam(prefix + "trash-renamed")
	for _, d := range []string{".", trashDir} {
		if err := f.syncDir(d); err != nil {
			return err
		}
	}
	seam(prefix + "trash-moved")
	return nil
}

// revisionOpenFlags are the flags a revision is opened with after it is made.
var revisionOpenFlags = os.O_RDONLY | syscall.O_NOFOLLOW | syscall.O_NONBLOCK

func (f sessFS) finishSwap(op intentOp, prefix string) error {
	// A link in place of `.revisions/` is found before the exchange, never after.
	if err := f.ensureRevisions(); err != nil {
		return err
	}
	at, err := f.sumIf(op.to)
	if err != nil {
		return err
	}
	switch at {
	case op.was: // not swapped yet: the staged file must be the new version
		staged, err := f.sumIf(op.from)
		if err != nil {
			return err
		}
		if staged != op.sum {
			return fmt.Errorf("%s is not as the intent expects: %w", op.from, errRecovery)
		}
		seam(prefix + "swap-verified")
		if err := f.exchange(op.from, op.to); err != nil {
			if errors.Is(err, errNoExchange) {
				return ErrNoAtomicSwap
			}
			return err
		}
		trace("rename", op.from+">"+op.to)
	case op.sum: // swapped
	default:
		return fmt.Errorf("%s is not as the intent expects: %w", op.to, errRecovery)
	}
	seam(prefix + "swapped")
	if err := f.ensureRevisions(); err != nil {
		return err
	}
	left, err := f.sumIf(op.from) // the version the swap took out, at the staged name
	if err != nil {
		return err
	}
	if left != "" {
		if left != op.was {
			return fmt.Errorf("%s is not as the intent expects: %w", op.from, errRecovery)
		}
		if err := f.renameNoReplace(op.from, op.rev); err != nil {
			return err
		}
		seam(prefix + "revision-renamed")
	}
	// The version is in `.revisions/`, whole: closed for writing for good.
	kept, err := f.sumIf(op.rev)
	if err != nil {
		return err
	}
	if kept != op.was {
		return fmt.Errorf("%s is not as the intent expects: %w", op.rev, errRecovery)
	}
	// The version is only ever opened to be read: closing it for writing and
	// flushing it need no write open. revisionOpenFlags is a variable so a test
	// can see which flags the open is made with.
	file, err := f.root.OpenFile(op.rev, revisionOpenFlags, 0)
	if err != nil {
		return err
	}
	defer file.Close()
	// What is traced is what the kernel granted on the open file, not the flags
	// that were asked for.
	if fl, _, errno := syscall.Syscall(syscall.SYS_FCNTL, file.Fd(), syscall.F_GETFL, 0); errno == 0 {
		trace("open", fmt.Sprintf("%s flags=%d", op.rev, int(fl)))
	} else {
		return errno
	}
	if st, err := file.Stat(); err != nil {
		return err
	} else if st.Mode().Perm() != 0o400 {
		f.mark()
		if err := file.Chmod(0o400); err != nil {
			return err
		}
	}
	if err := f.syncFile(file, op.rev); err != nil {
		return err
	}
	if err := f.syncDir(revisionsDir); err != nil {
		return err
	}
	seam(prefix + "revision-moved")
	return nil
}

// syncFileAt flushes the file rel, opened for reading only.
func (f sessFS) syncFileAt(rel string) error {
	file, err := f.root.OpenFile(rel, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer file.Close()
	return f.syncFile(file, rel)
}
