package store

import (
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
)

// watchSyncDir records every folder syncDir is asked to flush, in order.
func watchSyncDir(t *testing.T) *[]string {
	t.Helper()
	var synced []string
	prev := syncDir
	syncDir = func(dir string) { synced = append(synced, dir); prev(dir) }
	t.Cleanup(func() { syncDir = prev })
	return &synced
}

// Only "does not exist" marks a folder as one to create. A stat that fails for
// another reason (a denied or failing disk) says nothing about the folder, so
// it is treated as there, and no parent is flushed on its account.
func TestMkdirAllSyncedCountsOnlyMissingFoldersAsCreated(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "kept")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	prevStat := statPath
	statPath = func(p string) (os.FileInfo, error) {
		if p == dir {
			return nil, &os.PathError{Op: "stat", Path: p, Err: syscall.EIO}
		}
		return prevStat(p)
	}
	t.Cleanup(func() { statPath = prevStat })
	synced := watchSyncDir(t)

	if err := mkdirAllSynced(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if len(*synced) != 0 {
		t.Errorf("flushed %q for a folder that was already there", *synced)
	}
}

// A first chart saved into a charts folder that does not exist yet flushes the
// parent of the folder it created, as preferences and session saves do.
func TestFirstChartSaveSyncsTheCreatedFoldersParent(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new", "charts")
	path := filepath.Join(dir, "client"+ChartFileExt)
	var savedAtSync bool
	prev := syncDir
	syncDir = func(d string) {
		if _, err := os.Stat(path); d == dir && err == nil {
			savedAtSync = true
		}
		prev(d)
	}
	t.Cleanup(func() { syncDir = prev })
	synced := watchSyncDir(t)
	if _, err := OriginalsDoor(dir).Making(MakeOnce).Place("client", []byte(astrologRecord)); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{filepath.Dir(dir), filepath.Dir(filepath.Dir(dir))} {
		if !slices.Contains(*synced, want) {
			t.Errorf("flushed %q, want %s (the parent of a folder the save created) among them", *synced, want)
		}
	}
	if !savedAtSync {
		t.Errorf("%s was not flushed after %s was in it", dir, path)
	}
}
