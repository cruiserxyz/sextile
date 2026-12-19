//go:build linux

package store

import (
	"errors"
	"io/fs"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// exchange_linux.go: the two atomic renames the commit of an index uses.
// renameat2 with RENAME_EXCHANGE swaps two names in one step, so what was at the
// target is never lost: it is at the other name afterwards and can be compared
// and kept. RENAME_NOREPLACE renames only where nothing is yet.

func renameFlags(root *os.Root, from, to string, flags uint) error {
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
	err = unix.Renameat2(int(fd.Fd()), fname, int(td.Fd()), tname, flags)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, syscall.ENOSYS), errors.Is(err, syscall.EINVAL), errors.Is(err, syscall.ENOTSUP), errors.Is(err, syscall.EOPNOTSUPP):
		// The kernel or the file system has no such rename.
		return errNoExchange
	case errors.Is(err, syscall.EEXIST):
		return fs.ErrExist
	}
	return err
}

func exchangeNames(root *os.Root, a, b string) error {
	return renameFlags(root, a, b, unix.RENAME_EXCHANGE)
}

func renameNoReplaceIn(root *os.Root, from, to string) error {
	return renameFlags(root, from, to, unix.RENAME_NOREPLACE)
}
