package store

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// sessions_manage.go is what is done to sessions as wholes: a new identity,
// the `last` file that names the session a start opens, and delete, which
// moves a session folder into the trash and never removes it.

// crockford is the lower-case base-32 alphabet of an identity: no i, l, o or u.
const crockford = "0123456789abcdefghjkmnpqrstvwxyz"

// makeSessionID is the prefix and 26 base-32 characters: 48 bits of the clock
// in milliseconds, then 80 random bits. It is never derived from a name.
func makeSessionID() string {
	var b [16]byte
	ms := uint64(time.Now().UnixMilli())
	for i := 5; i >= 0; i-- {
		b[i] = byte(ms)
		ms >>= 8
	}
	rand.Read(b[6:]) // never fails: crypto/rand ends the process instead
	// 128 bits, the top two always zero, as 26 characters of 5 bits.
	var out [26]byte
	hi := uint64(b[0])<<56 | uint64(b[1])<<48 | uint64(b[2])<<40 | uint64(b[3])<<32 | uint64(b[4])<<24 | uint64(b[5])<<16 | uint64(b[6])<<8 | uint64(b[7])
	lo := uint64(b[8])<<56 | uint64(b[9])<<48 | uint64(b[10])<<40 | uint64(b[11])<<32 | uint64(b[12])<<24 | uint64(b[13])<<16 | uint64(b[14])<<8 | uint64(b[15])
	for i := 25; i >= 0; i-- {
		out[i] = crockford[lo&31]
		lo = lo>>5 | hi<<59
		hi >>= 5
	}
	return identityPrefix + string(out[:])
}

// maxIdentity is the longest identity a `last` may name: scratch's and a new
// one's are far shorter.
const maxIdentity = 64

// sessionsRootIfThere opens the sessions folder as a root once it is checked
// to be a private folder and no link on the way; nil when it is not there.
func sessionsRootIfThere() (*os.Root, error) {
	there, err := checkPrivateDir(dataHome(), "sextile", sessionsDirName)
	if !there || err != nil {
		return nil, err
	}
	return os.OpenRoot(SessionsDir())
}

// lastFile names the session the next start opens: one identity and a newline.
const lastFile = "last"

// ReadLast is the identity `last` names, or "" when there is no `last`. A
// `last` that is not one identity and a newline is an error: it names no
// session.
func ReadLast() (string, error) {
	root, err := sessionsRootIfThere()
	if root == nil || err != nil {
		return "", err
	}
	defer root.Close()
	b, err := sessFS{root: root}.readRegular(lastFile)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	id, ok := strings.CutSuffix(string(b), "\n")
	if !ok || len(id) > maxIdentity || !validIdentity(id) {
		return "", fmt.Errorf("%s names no session", lastFile)
	}
	return id, nil
}

// WriteLast makes `last` name identity: an exclusive temporary file beside it,
// synced, renamed over it, the folder synced. The caller writes it once the
// session is open and its first write is durable.
func WriteLast(identity string) error {
	if !validIdentity(identity) || len(identity) > maxIdentity {
		return fmt.Errorf("%q is not a session identity last can name", identity)
	}
	root, err := sessionsRootIfThere()
	if err != nil {
		return err
	}
	if root == nil {
		return errSessionGone
	}
	defer root.Close()
	// Only a session that is there, index and all, is named.
	if err := plainFolder(root, identity); err != nil {
		return err
	}
	if st, err := root.Lstat(identity + "/" + indexFile); err != nil || !st.Mode().IsRegular() {
		return errSessionGone
	}
	tmp := ".last-" + randomHex(8)
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.WriteString(identity + "\n")
	serr := f.Sync()
	cerr := f.Close()
	if err := errors.Join(werr, serr, cerr); err != nil {
		_ = root.Remove(tmp) // this call's own temporary file
		return err
	}
	if err := root.Rename(tmp, lastFile); err != nil {
		_ = root.Remove(tmp)
		return err
	}
	return syncRoot(root)
}

// trashNow is the clock a deleted session's trash name is dated by; a test
// sets it.
var trashNow = time.Now

// trashFolder is the sessions folder's trash, shared with 0.1.4, whose entries
// in it are files where these are folders.
const trashFolder = ".trash"

// DeleteSession moves the session folder identity into the trash as
// `.trash/<identity>-<UTC stamp>/`, under the session's own lock, renaming
// where nothing is and syncing both folders; it answers where the folder now
// is, once it has been read back there. Scratch, a session open in any window
// and one that is not there are refused, with nothing changed. The lock file
// stays: a lock file is never taken away.
func DeleteSession(identity string) (string, error) {
	if !validIdentity(identity) {
		return "", fmt.Errorf("%q is not a session identity", identity)
	}
	if identity == ScratchIdentity {
		return "", errors.New("scratch is not deleted")
	}
	root, err := sessionsRootIfThere()
	if err != nil {
		return "", err
	}
	if root == nil {
		return "", errSessionGone
	}
	defer root.Close()
	if err := plainFolder(root, identity); err != nil {
		return "", err
	}
	lock, _, err := lockSessionFolder(root, identity)
	if err != nil {
		return "", err
	}
	defer lock.Close()
	// The check again, under the lock: nothing moved it meanwhile. The
	// folder is known by what it is, so the read-back finds this one.
	if err := plainFolder(root, identity); err != nil {
		return "", err
	}
	was, err := root.Lstat(identity)
	if err != nil {
		return "", err
	}
	if _, err := root.Lstat(trashFolder); errors.Is(err, fs.ErrNotExist) {
		if err := root.Mkdir(trashFolder, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return "", err
		}
		if err := syncRoot(root); err != nil {
			return "", err
		}
	} else if err != nil {
		return "", err
	}
	if err := plainFolder(root, trashFolder); err != nil {
		return "", err
	}
	trashSt, err := root.Lstat(trashFolder)
	if err != nil {
		return "", err
	}
	trash, err := openSame(root, trashFolder, trashSt)
	if err != nil {
		return "", err
	}
	defer trash.Close()
	name := identity + "-" + trashNow().UTC().Format("20060102T150405Z")
	dest := trashFolder + "/" + name
	// Both folders must flush before anything moves: a move that cannot be
	// made to last is not made.
	if err := errors.Join(syncRoot(root), syncRoot(trash)); err != nil {
		return "", err
	}
	if err := renameNoReplaceIn(root, identity, dest); err != nil {
		return "", err
	}
	// After the rename the session is wherever the rename put it; the syncs
	// and the read-back, in the trash checked above, decide what is reported.
	serr := errors.Join(syncRoot(root), syncRoot(trash))
	if _, err := root.Lstat(identity); !errors.Is(err, fs.ErrNotExist) {
		return "", errors.Join(fmt.Errorf("the session folder is still there after its move to %s", dest), serr)
	}
	if now, err := trash.Lstat(name); err != nil || !os.SameFile(was, now) {
		return "", errors.Join(fmt.Errorf("the session folder is not in the trash as %s", dest), err, serr)
	}
	where := filepath.Join(SessionsDir(), filepath.FromSlash(dest))
	if serr != nil {
		return where, fmt.Errorf("the session was moved to %s, and the move may not survive a power cut: %w", where, serr)
	}
	return where, nil
}

// plainFolder is nil when rel is a folder of root and no link; a name that is
// not there is errSessionGone.
func plainFolder(root *os.Root, rel string) error {
	st, err := root.Lstat(rel)
	if errors.Is(err, fs.ErrNotExist) {
		return errSessionGone
	}
	if err != nil {
		return err
	}
	if st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
		return fmt.Errorf("%s %w", rel, errLinkedFolder)
	}
	return nil
}
