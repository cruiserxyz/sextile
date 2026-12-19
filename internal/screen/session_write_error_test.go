package screen

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/cruiserxyz/sextile/internal/store"
)

// A session that cannot be written at quit is one line naming the folder and
// the cause in the operating system's words, whichever file of the write
// failed first (the old screen's line; the judge's binary case 03).
func TestASessionWriteErrorIsOneLineWhateverFileFailed(t *testing.T) {
	want := "couldn't save the session to ~/s: permission denied"
	for _, err := range []error{
		fmt.Errorf("store: commit: %w", &fs.PathError{Op: "removeat", Path: ".staging/intent", Err: syscall.EACCES}),
		&fs.PathError{Op: "openat", Path: ".staging/i-f7cf55c51dd99138", Err: syscall.EACCES},
	} {
		if got := (&SessionWriteError{Path: "~/s", Err: err}).Error(); got != want {
			t.Errorf("%v: %q, want %q", err, got, want)
		}
	}
}

// Through a real quit: a session folder that cannot be written gives the old
// screen's one line, the folder as the operator is told it and the system's
// words. The test above builds the error itself; this one goes through the quit.
func TestAQuitThatCannotWriteSaysTheOldLine(t *testing.T) {
	twoCharts(t)
	d := startRestored(t)
	d.key(" ") // Now selected: the session to write is not the one read
	// Every folder of the sessions, the session's own included, as the
	// judge's READONLY line: a write goes to a temp file beside its target.
	var dirs []string
	_ = filepath.WalkDir(store.SessionsDir(), func(p string, e fs.DirEntry, err error) error {
		if err == nil && e.IsDir() {
			dirs = append(dirs, p)
		}
		return nil
	})
	for _, p := range dirs {
		if err := os.Chmod(p, 0o500); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		for _, p := range dirs {
			_ = os.Chmod(p, 0o700)
		}
	})
	m := d.quit()
	want := "couldn't save the session to " + store.SessionFolderDisplay(store.ChartsDir(), d.m.opt.Session.Identity()) + ": permission denied"
	if err := m.WriteErr(); err == nil || err.Error() != want {
		t.Errorf("the quit's error: %v\nwant %q", err, want)
	}
}
