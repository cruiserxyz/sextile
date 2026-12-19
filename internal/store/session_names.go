package store

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// maxNameRunes is the longest session name, in characters after trimming.
const maxNameRunes = 60

// scratchName is the word scratch is called by and its first index holds;
// it is no name of scratch's own, and no other session may take it.
const scratchName = "scratch"

// ownName is the name a session has of its own: name, except scratch's
// reserved word, which scratch holds until the user names it.
func ownName(identity, name string) string {
	if identity == ScratchIdentity && strings.EqualFold(strings.TrimSpace(name), scratchName) {
		return ""
	}
	return name
}

// namesLockFile serialises every check and write of a session's name: two
// windows naming two sessions alike cannot both pass the check. It is never
// taken away.
const namesLockFile = ".names.lock"

var (
	// ErrNameInvalid is a name that is empty after trimming, longer than 60
	// characters, or holds a control character.
	ErrNameInvalid = errors.New("a session's name is 1 to 60 characters, with no control characters")
	// ErrNameTaken is a name another session has, ignoring case.
	ErrNameTaken = errors.New("another session has that name")
)

// CleanName is name as a session keeps it: trimmed, and checked.
func CleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > maxNameRunes ||
		strings.ContainsFunc(name, unicode.IsControl) {
		return "", ErrNameInvalid
	}
	return name, nil
}

// Rename gives the session this window holds the name, in its own write,
// once no other session has it (ignoring case).
func (h *SessionHandle) Rename(name string) error {
	name, err := CleanName(name)
	if err != nil {
		return err
	}
	if err := h.usable(); err != nil {
		return err
	}
	unlock, err := takeNamesLock()
	if err != nil {
		return err
	}
	defer unlock()
	if err := nameFree(name, h.identity); err != nil {
		return err
	}
	return h.writeName(name)
}

// RenameSession names a session no window holds: the names lock first, then
// the session's own lock (OpenExisting); one held by a window is refused, as
// it has no rename there.
func RenameSession(chartsDir, identity, name string) error {
	name, err := CleanName(name)
	if err != nil {
		return err
	}
	unlock, err := takeNamesLock()
	if err != nil {
		return err
	}
	defer unlock()
	if err := nameFree(name, identity); err != nil {
		return err // before the open: a refused name changes nothing of the session
	}
	h, err := OpenExisting(chartsDir, identity)
	if err != nil {
		return err
	}
	defer h.Close()
	return h.writeName(name)
}

// writeName writes the session with its new name, once the names lock is held
// and the name was found free.
func (h *SessionHandle) writeName(name string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.settle(); err != nil {
		return err
	}
	s := h.session
	s.Name = name
	err := h.writeSettled(s, nil)
	openHookCall("name-written")
	var ac *AfterCommitError
	if errors.As(err, &ac) {
		return ac.Err
	}
	return err
}

// nameFree is nil when no session but self has name, ignoring case; scratch's
// word is taken for every session but scratch. An index that cannot be read is
// read again, as one being replaced at that moment can fail once; one that
// still cannot has no name to compare.
func nameFree(name, self string) error {
	openHookCall("name-check")
	for try := 0; ; try++ {
		list, err := ListSessions()
		if err != nil {
			return err
		}
		if self != ScratchIdentity && strings.EqualFold(name, scratchName) {
			return ErrNameTaken
		}
		unreadable := false
		for _, row := range list {
			if row.Identity == self {
				continue
			}
			if row.Unreadable {
				unreadable = true
			} else if strings.EqualFold(strings.TrimSpace(row.Name), name) {
				return ErrNameTaken
			}
		}
		if !unreadable || try == 2 {
			return nil
		}
		openHookCall("name-reread")
		time.Sleep(10 * time.Millisecond)
	}
}

// namesLockWait is how long a rename waits for another window's, which takes
// milliseconds.
const namesLockWait = time.Second

// takeNamesLock takes sessions/.names.lock, waiting a moment for another
// window's rename; unlock lets it go and leaves the file.
func takeNamesLock() (unlock func(), err error) {
	root, err := sessionsRootIfThere()
	if err != nil {
		return nil, err
	}
	if root == nil {
		return nil, errSessionGone
	}
	defer root.Close()
	display := filepath.Join(root.Name(), namesLockFile)
	var held *LockHeldError
	for start := time.Now(); ; {
		f, unsupported, _, err := takeLockAt(rootOpener(root, namesLockFile), rootNamer(root, namesLockFile), display, false)
		switch {
		case unsupported:
			return nil, ErrCannotLock
		case errors.As(err, &held) && time.Since(start) < namesLockWait:
			time.Sleep(20 * time.Millisecond)
			continue
		case err != nil:
			return nil, fmt.Errorf("the names lock: %w", err)
		}
		return func() { f.Close() }, nil
	}
}
