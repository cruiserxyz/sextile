package store

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// fscheck.go is what Sextile asks of the file system under a session folder
// before it creates or changes anything there. A session is client work, so a
// place that cannot be trusted to keep it refuses the start instead of
// being used on hope:
//
//   - a network file system (NFS, SMB, CIFS, 9p, AFS, Ceph): its locks and its
//     syncs are not ones this code can rely on;
//   - a file system that cannot flush a folder, so a rename cannot be made
//     durable;
//   - a file system that cannot lock files (see lock.go).
//
// FUSE is not refused: Docker on a Mac reaches the host's folders through it.
// The lock keeps two windows of THIS computer apart; two computers sharing one
// folder by other means are not kept apart, and the reference page says so.

// ErrNetworkFS is a session folder on a network file system.
var ErrNetworkFS = errors.New("this folder is on a network file system, which Sextile does not use for sessions")

// ErrCannotSyncFolder is a session folder on a file system that cannot flush a
// folder to disk: a rename there could be lost in a power cut.
var ErrCannotSyncFolder = errors.New("this file system cannot save a folder safely, so Sextile writes nothing here")

// networkFSTypes are the statfs types Sextile refuses, by the kernel's magic
// number (linux/magic.h).
var networkFSTypes = map[uint32]string{
	0x6969:     "NFS",
	0x517B:     "SMB",
	0xFF534D42: "CIFS",
	0xFE534D42: "SMB2",
	0x01021997: "9p",
	0x5346414F: "AFS",
	0x00C36400: "Ceph",
}

// networkFSNames are the file system names (macOS f_fstypename) that are refused.
var networkFSNames = map[string]bool{"nfs": true, "smbfs": true, "afpfs": true, "webdav": true, "cifs": true}

// isNetworkFSName says a file system name is one of the refused ones.
func isNetworkFSName(name string) bool { return networkFSNames[name] }

// fsType is the statfs type of path; a variable so a test can answer as a
// network file system would.
var fsType = func(path string) (uint32, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, err
	}
	return uint32(st.Type), nil
}

// syncFolderFile flushes an open folder; a variable so a test can make a folder
// sync fail the way a file system that cannot do it does.
var syncFolderFile = func(d *os.File) error { return d.Sync() }

// syncFolder flushes the folder at path, and reports every error, EINVAL and
// ENOTSUP included: a folder that cannot be flushed is not a place to write.
func syncFolder(path string) error {
	d, err := os.Open(path)
	if err != nil {
		return err
	}
	defer d.Close()
	if err := syncFolderFile(d); err != nil {
		return fmt.Errorf("%w: %v", ErrCannotSyncFolder, err)
	}
	return nil
}

// nearestExisting is the longest existing prefix of path, the folder a missing
// tail would be made in.
func nearestExisting(path string) string {
	for cur := filepath.Clean(path); ; cur = filepath.Dir(cur) {
		if _, err := os.Stat(cur); err == nil {
			return cur
		} else if !errors.Is(err, fs.ErrNotExist) {
			return cur // unreadable: the caller's own call reports what is wrong
		}
		if filepath.Dir(cur) == cur {
			return cur
		}
	}
}

// checkPlaceCanKeep decides, without making anything in the session tree,
// whether the folder where the sessions folder is (or will be made) can keep a
// session: it is on a local file system, a folder there can be flushed, and a
// lock there is enforced. The lock probe uses a short-lived file of its own
// beside, and says only what THIS process saw (see lockEnforced).
func checkPlaceCanKeep(dir string) error {
	typ, err := fsType(dir)
	if err != nil {
		return err
	}
	if name, bad := networkFSTypes[typ]; bad {
		return fmt.Errorf("%w (%s)", ErrNetworkFS, name)
	}
	if name, err := fsTypeName(dir); err != nil {
		return err
	} else if isNetworkFSName(name) {
		return fmt.Errorf("%w (%s)", ErrNetworkFS, name)
	}
	if err := syncFolder(dir); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := probeLock(root); err != nil {
		return err
	}
	return probeExchange(root)
}

// randomHex is n random bytes in hex.
func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic("store: no randomness: " + err.Error())
	}
	return hex.EncodeToString(b)
}
