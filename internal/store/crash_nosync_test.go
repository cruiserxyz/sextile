package store

import (
	"os"
	"testing"
)

// noSyncEnv tells a helper process to run with its flushes off, as its parent
// does.
const noSyncEnv = "SEXTILE_TEST_NO_SYNC"

// crashSyncsOff turns every flush seam into a no-op for one crash test, in this
// process and in each helper it starts. A crash test kills its helper with
// SIGKILL, which loses nothing the kernel has accepted, so a flush changes
// nothing it can observe and only costs time. That every file and changed
// folder is flushed, and in what order, is held by the tests named
// TestEveryFileAndChangedFolder...IsSynced, which keep real flushes.
func crashSyncsOff(t *testing.T) {
	t.Helper()
	t.Setenv(noSyncEnv, "1")
	restore := syncsOff()
	t.Cleanup(restore)
}

// syncsOff replaces the flush seams with no-ops and returns what puts them back.
func syncsOff() (restore func()) {
	prevFile, prevFolder, prevDir, prevTemp := fsyncFile, syncFolderFile, syncDir, syncTemp
	fsyncFile = func(*os.File) error { return nil }
	syncFolderFile = func(*os.File) error { return nil }
	syncDir = func(string) {}
	syncTemp = func(*os.File) error { return nil }
	return func() { fsyncFile, syncFolderFile, syncDir, syncTemp = prevFile, prevFolder, prevDir, prevTemp }
}

// The switch a helper reads is off unless a crash test turned it on: one
// exported in the shell does not reach this binary's tests or their helpers.
func TestTheNoSyncSwitchIsOffOutsideCrashTests(t *testing.T) {
	if v := os.Getenv(noSyncEnv); v != "" {
		t.Fatalf("%s=%q reached a test that keeps its flushes", noSyncEnv, v)
	}
}
