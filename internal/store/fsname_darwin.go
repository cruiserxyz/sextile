//go:build darwin

package store

import "syscall"

// fsTypeName is the file system's own name from statfs (f_fstypename): "nfs",
// "smbfs", "apfs". macOS gives a historic number in f_type, which says nothing
// reliable, so the name is what is judged there.
var fsTypeName = func(path string) (string, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return "", err
	}
	b := make([]byte, 0, len(st.Fstypename))
	for _, c := range st.Fstypename {
		if c == 0 {
			break
		}
		b = append(b, byte(c))
	}
	return string(b), nil
}
