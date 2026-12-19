package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
)

// replaced.go keeps an index something else wrote while this window held the
// session (decision 0115): the write goes ahead, and the index it displaces is
// moved, whole, to .revisions/replaced/index-<UTC time>-<8 hex>. Until the Log
// has said so, the name ends in .new; the screen asks for those (Unseen) and
// says one line for each, then marks them said (Seen). Every version is kept.

const (
	replacedDir = revisionsDir + "/replaced"
	unseenExt   = ".new"
)

// keptPattern is the one grammar of a kept index's name.
var keptPattern = regexp.MustCompile(`^index-[0-9]{8}T[0-9]{6}Z-[0-9a-f]{8}(\.new)?$`)

// keptName is a fresh name for an index displaced at t.
func keptName(t time.Time) string {
	return "index-" + t.UTC().Format("20060102T150405Z") + "-" + randomHex(4)
}

// freeKeptName is a kept name, with .new, that is free in both spellings.
func (f sessFS) freeKeptName() (string, error) {
	for range 8 {
		rel := replacedDir + "/" + keptName(time.Now())
		_, e1 := f.root.Lstat(rel)
		_, e2 := f.root.Lstat(rel + unseenExt)
		if errors.Is(e1, fs.ErrNotExist) && errors.Is(e2, fs.ErrNotExist) {
			return rel + unseenExt, nil
		}
		if e1 != nil && !errors.Is(e1, fs.ErrNotExist) {
			return "", e1
		}
		if e2 != nil && !errors.Is(e2, fs.ErrNotExist) {
			return "", e2
		}
	}
	return "", errors.New("no free name for a kept index")
}

// isUnseenPath says whether rel is `.revisions/replaced/<kept name>.new`.
func isUnseenPath(rel string) bool {
	name, ok := strings.CutPrefix(rel, replacedDir+"/")
	return ok && strings.HasSuffix(name, unseenExt) && keptPattern.MatchString(name)
}

// keepDisplaced moves the index the exchange took out, now at from, to keep: a
// rename that never replaces, its group and other access removed first, then
// the folders it changed are flushed. A from already gone with keep there is a
// move an earlier attempt made, flushed again; both gone is nothing to keep.
// It can be repeated, so recovery uses it too.
func (f sessFS) keepDisplaced(from, keep string) error {
	_, ferr := f.root.Lstat(from)
	if errors.Is(ferr, fs.ErrNotExist) {
		// Kept already, under keep or, once the Log said it, without .new.
		_, k1 := f.root.Lstat(keep)
		_, k2 := f.root.Lstat(strings.TrimSuffix(keep, unseenExt))
		if errors.Is(k1, fs.ErrNotExist) && errors.Is(k2, fs.ErrNotExist) {
			return nil
		}
	} else if ferr != nil {
		return ferr
	}
	if err := f.ensureSub(revisionsDir); err != nil {
		return err
	}
	if err := f.ensureSub(replacedDir); err != nil {
		return err
	}
	if err := f.syncDir(revisionsDir); err != nil {
		return err
	}
	seam("keep-folder")
	if ferr == nil {
		if err := f.settleDisplaced(from); err != nil {
			return err
		}
		if err := renameNoReplaceFn(f.root, from, keep); err != nil {
			return err
		}
		f.mark()
		trace("rename", from+">"+keep)
		if f.kept != nil {
			f.kept(keep)
		}
	}
	seam("kept")
	if err := f.syncDir(replacedDir); err != nil {
		return err
	}
	if err := f.syncDir(stagingDir); err != nil {
		return err
	}
	seam("kept-synced")
	return nil
}

// settleDisplaced readies the displaced index at from to be kept: its group
// and other access removed, and flushed, since the writer that made it may not
// have. One that is no plain file of its own is kept as it is.
func (f sessFS) settleDisplaced(from string) error {
	if f.requirePlain(from) != nil {
		return nil
	}
	if err := narrowFile(f, from, 0o077, f.mark); err != nil {
		return err
	}
	file, err := f.root.OpenFile(from, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer file.Close()
	return f.syncFile(file, from)
}

// checkReplaced is the .revisions/replaced folder as this build makes it: a
// folder, not a link, holding only entries with a kept index's name, none a
// folder. Sextile never reads a kept file, so one need not be a plain file.
func (f sessFS) checkReplaced() error {
	st, err := f.root.Lstat(replacedDir)
	if err != nil {
		return err
	}
	if st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
		return fmt.Errorf("%w: %s is a link or not a folder", errIndexUnreadable, replacedDir)
	}
	names, err := f.replacedNames()
	if err != nil {
		return err
	}
	for _, n := range names {
		if !keptPattern.MatchString(n) {
			return fmt.Errorf("%w: %s holds %q, which this Sextile does not know", errIndexUnreadable, replacedDir, n)
		}
		if st, err := f.root.Lstat(replacedDir + "/" + n); err != nil {
			return err
		} else if st.IsDir() {
			return fmt.Errorf("%w: %s holds the folder %q", errIndexUnreadable, replacedDir, n)
		}
	}
	return nil
}

// replacedNames are the names in .revisions/replaced, none when it is absent.
func (f sessFS) replacedNames() ([]string, error) {
	d, err := f.root.Open(replacedDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	entries, err := d.ReadDir(-1)
	d.Close()
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	slices.Sort(names)
	return names, nil
}

// noteKept is the handle's record of a kept index the Log has not said.
func (h *SessionHandle) noteKept(rel string) {
	h.keptMu.Lock()
	defer h.keptMu.Unlock()
	if !slices.Contains(h.unseen, rel) {
		h.unseen = append(h.unseen, rel)
	}
}

// Unseen are the kept indexes the Log has not said yet: those kept while this
// window held the session, and those it found at its start (kept at the quit
// of an earlier one). It reads no file, so the screen can ask after every
// input.
func (h *SessionHandle) Unseen() []string {
	if h == nil {
		return nil
	}
	h.keptMu.Lock()
	defer h.keptMu.Unlock()
	return slices.Clone(h.unseen)
}

// Said takes names, from Unseen, off this window's list, at once: the Log has
// said them. Seen then marks them on disk.
func (h *SessionHandle) Said(names []string) {
	if h == nil {
		return
	}
	h.keptMu.Lock()
	defer h.keptMu.Unlock()
	h.unseen = slices.DeleteFunc(h.unseen, func(n string) bool { return slices.Contains(names, n) })
	for _, n := range names {
		if !slices.Contains(h.said, n) {
			h.said = append(h.said, n)
		}
	}
}

// seenAtClose marks on disk what the Log said and Seen has not yet marked:
// a quit can come before the screen's command ran.
func (h *SessionHandle) seenAtClose() {
	h.keptMu.Lock()
	pending := slices.Clone(h.said)
	h.keptMu.Unlock()
	if len(pending) > 0 {
		_ = h.Seen(pending)
	}
}

// Seen marks names, from Unseen, as said on disk: each loses .new, and leaves
// this window's list (Said). A rename that fails leaves the file with .new,
// and the next start says it.
func (h *SessionHandle) Seen(names []string) error {
	if h == nil {
		return h.usable()
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.usable(); err != nil {
		return err
	}
	h.Said(names)
	h.keptMu.Lock()
	h.said = slices.DeleteFunc(h.said, func(n string) bool { return slices.Contains(names, n) })
	h.keptMu.Unlock()
	var errs []error
	for _, n := range names {
		if !isUnseenPath(n) {
			continue
		}
		if err := renameNoReplaceFn(h.fs.root, n, strings.TrimSuffix(n, unseenExt)); err != nil {
			errs = append(errs, err)
			continue
		}
		h.fs.mark()
		trace("rename", n+">"+strings.TrimSuffix(n, unseenExt))
	}
	if err := h.fs.syncDir(replacedDir); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// findUnseen lists, at the start, the kept indexes whose name still ends in .new.
func (h *SessionHandle) findUnseen() error {
	names, err := h.fs.replacedNames()
	if err != nil {
		return err
	}
	for _, n := range names {
		if !strings.HasSuffix(n, unseenExt) || !keptPattern.MatchString(n) {
			continue
		}
		if st, err := h.fs.root.Lstat(replacedDir + "/" + n); err != nil || st.IsDir() {
			continue
		}
		h.noteKept(replacedDir + "/" + n)
	}
	return nil
}
