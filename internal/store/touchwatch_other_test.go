//go:build !linux

package store

import "testing"

// There is no inotify here: a test that needs to see every touch of a file is
// skipped.
type touchWatch struct{}

func watchTouches(t *testing.T, _ map[string]string) *touchWatch {
	t.Helper()
	t.Skip("watching every touch of a file needs inotify, which is Linux's")
	return nil
}

func (w *touchWatch) touched() []string { return nil }
