//go:build linux

package store

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"unsafe"
)

// touchWatch reports what happens to a set of files, as the kernel sees it
// (inotify): an open, a read, a write, a change of mode or time, a rename or a
// removal. No file system call can hide from it.
type touchWatch struct {
	t     *testing.T
	fd    int
	names map[string]string // watch descriptor's folder + "/" + name -> file
	dirs  map[int]string
}

const touchMask = syscall.IN_OPEN | syscall.IN_ACCESS | syscall.IN_MODIFY | syscall.IN_ATTRIB |
	syscall.IN_CLOSE_WRITE | syscall.IN_CLOSE_NOWRITE | syscall.IN_CREATE | syscall.IN_DELETE |
	syscall.IN_MOVED_FROM | syscall.IN_MOVED_TO

// watchTouches watches the folders of files and, for each one, only events that
// name it.
func watchTouches(t *testing.T, files map[string]string) *touchWatch {
	t.Helper()
	fd, err := syscall.InotifyInit1(syscall.IN_NONBLOCK | syscall.IN_CLOEXEC)
	if err != nil {
		t.Skipf("no inotify here: %v", err)
	}
	w := &touchWatch{t: t, fd: fd, names: map[string]string{}, dirs: map[int]string{}}
	t.Cleanup(func() { syscall.Close(fd) })
	seen := map[string]bool{}
	for p := range files {
		w.names[p] = p
		dir := filepath.Dir(p)
		if seen[dir] {
			continue
		}
		seen[dir] = true
		wd, err := syscall.InotifyAddWatch(fd, dir, touchMask)
		if err != nil {
			t.Fatalf("watch %s: %v", dir, err)
		}
		w.dirs[wd] = dir
	}
	return w
}

// touched is the files that had an event since the watch began.
func (w *touchWatch) touched() []string {
	w.t.Helper()
	var out []string
	buf := make([]byte, 1<<16)
	for {
		n, err := syscall.Read(w.fd, buf)
		if err != nil || n <= 0 {
			break
		}
		for off := 0; off < n; {
			ev := (*syscall.InotifyEvent)(unsafe.Pointer(&buf[off]))
			name := string(bytes.TrimRight(buf[off+syscall.SizeofInotifyEvent:off+syscall.SizeofInotifyEvent+int(ev.Len)], "\x00"))
			off += syscall.SizeofInotifyEvent + int(ev.Len)
			if name == "" {
				continue
			}
			p := filepath.Join(w.dirs[int(ev.Wd)], name)
			if _, ok := w.names[p]; ok {
				out = append(out, fmt.Sprintf("%s (event %#x)", p, ev.Mask))
			}
		}
	}
	return out
}

// The detector itself: a read of a watched file is seen. Without this the
// "never read" test could pass because the watch sees nothing.
func TestTheTouchWatchSeesAReadAndAnAttributeChange(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "anna.yaml")
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	w := watchTouches(t, map[string]string{p: ""})
	if _, err := os.ReadFile(p); err != nil {
		t.Fatal(err)
	}
	if got := w.touched(); len(got) == 0 {
		t.Fatal("a read of a watched file was not seen")
	}
	if err := os.Chmod(p, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := w.touched(); len(got) == 0 {
		t.Fatal("a change of mode of a watched file was not seen")
	}
}
