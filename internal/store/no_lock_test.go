//go:build linux

package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"golang.org/x/sys/unix"
)

// Two windows save the same name at the same moment into a folder whose disk
// cannot lock a file, over each way a chart takes its name: one save lands
// whole, the other is told that the name is taken.
func TestTwoWindowsWithoutALockNeverReplaceAChart(t *testing.T) {
	ways := []struct {
		name             string
		noReplace, links bool
	}{{"a move that replaces nothing", true, true}, {"a hard link", false, true}, {"a name reserved first", false, false}}
	for _, way := range ways {
		t.Run(way.name, func(t *testing.T) {
			fault, link := sessionLockFault, linkFile
			t.Cleanup(func() { sessionLockFault, linkFile = fault, link })
			sessionLockFault = "ENOTSUP"
			if !way.noReplace {
				stubRenameat2(t, unix.EINVAL)
			}
			if !way.links {
				linkFile = func(from, to string) error {
					return &os.LinkError{Op: "link", Old: from, New: to, Err: unix.EPERM}
				}
			}
			dir := t.TempDir()
			for i := range 100 {
				slug := fmt.Sprintf("client-%d", i)
				var errs [2]error
				var start, done sync.WaitGroup
				start.Add(1)
				record := func(w int) string { return fmt.Sprintf("%s; window %d\n", astrologRecord, w) }
				for w := range errs {
					done.Add(1)
					go func() {
						defer done.Done()
						start.Wait()
						_, errs[w] = OriginalsDoor(dir).Place(slug, []byte(record(w)))
					}()
				}
				start.Done()
				done.Wait()
				won := 0
				if errs[0] != nil {
					won = 1
				}
				if errs[won] != nil || !errors.Is(errs[1-won], ErrChartExists) {
					t.Fatalf("save %d: the windows got %v and %v, want one save and one ErrChartExists", i, errs[0], errs[1])
				}
				if got, err := os.ReadFile(filepath.Join(dir, slug+ChartFileExt)); err != nil || string(got) != record(won) {
					t.Fatalf("save %d: the chart holds %q (%v), want window %d's record", i, got, err, won)
				}
			}
			if left, err := LeftoverTemps(dir); err != nil || len(left) != 0 {
				t.Errorf("left behind: %v (%v)", left, err)
			}
			if !folderLocks.unsupported[FolderID(dir)] {
				t.Error("the folder was locked: the test shows nothing")
			}
		})
	}
}
