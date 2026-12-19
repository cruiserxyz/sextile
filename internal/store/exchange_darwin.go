//go:build darwin

package store

import (
	"errors"
	"io/fs"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// exchange_darwin.go: renameatx_np with RENAME_SWAP and RENAME_EXCL, the same two
// atomic renames as on Linux. A file system without them answers ENOTSUP.

func renameFlags(root *os.Root, from, to string, flags uint32) error {
	fd, fname, err := rootParent(root, from)
	if err != nil {
		return err
	}
	defer fd.Close()
	td, tname, err := rootParent(root, to)
	if err != nil {
		return err
	}
	defer td.Close()
	err = unix.RenameatxNp(int(fd.Fd()), fname, int(td.Fd()), tname, flags)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, syscall.ENOSYS), errors.Is(err, syscall.EINVAL), errors.Is(err, syscall.ENOTSUP):
		return errNoExchange
	case errors.Is(err, syscall.EEXIST):
		return fs.ErrExist
	}
	return err
}

func exchangeNames(root *os.Root, a, b string) error {
	return renameFlags(root, a, b, unix.RENAME_SWAP)
}

func renameNoReplaceIn(root *os.Root, from, to string) error {
	return renameFlags(root, from, to, unix.RENAME_EXCL)
}
