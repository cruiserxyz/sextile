//go:build !darwin

package store

// fsTypeName is empty where statfs has no file system name; there the magic
// number of fsType is what is judged. A variable so a test can name one.
var fsTypeName = func(string) (string, error) { return "", nil }
