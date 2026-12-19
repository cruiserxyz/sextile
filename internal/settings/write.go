package settings

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/BurntSushi/toml"
)

// LockName is the lock every writer of the settings file takes, in Dir.
const LockName = "settings.lock"

// tempPattern names the temporary files a write is made in, in Dir, under
// the lock: each made new with a random name (os.CreateTemp), never one that
// is already there.
const tempPattern = ".settings.toml.tmp-*"

// ErrForm is a setting the file writes in a form Sextile does not change: a
// value over several lines, a dotted or quoted key, an inline table. Nothing
// was written.
var ErrForm = errors.New("your file writes this setting in a form Sextile does not change")

// ErrBusy is the lock held by another window for longer than a write takes.
// Nothing was written.
var ErrBusy = errors.New("another Sextile window is writing your settings")

// ErrChanging is a file that changed under every attempt to write it.
// Nothing was written.
var ErrChanging = errors.New("your settings file kept changing while Sextile wrote it")

// lockWait is how long a writer waits for another one to finish.
const lockWait = 3 * time.Second

// attempts is how often a write starts again on a file changed meanwhile.
const attempts = 5

// beforeRename runs between the temporary file and the second read: a test
// makes another process edit the file there. Production leaves it empty.
var beforeRename = func() {}

// lock takes the one lock of every writer, in every process: an exclusive
// flock on Dir/settings.lock, released by unlock or by the process's end.
// Holding it, it removes the temporary files of writes that stopped before
// they finished: no other writer can be making one.
func lock() (unlock func(), err error) {
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(Dir(), LockName), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(lockWait)
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			removeStale()
			return func() { syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			f.Close()
			return nil, err
		}
		if time.Now().After(deadline) {
			f.Close()
			return nil, ErrBusy
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// Set writes one setting: key is `table.name` (`symbols.aspects.<name>` for a
// sign), value as `sextile settings` shows it. It changes that value's bytes,
// or adds the key's line in its table, adding the table if the file has
// none; every other byte stays. A value Sextile cannot use, a form it does
// not change (ErrForm), a file it cannot use (*FileError) and a lock held
// too long (ErrBusy) write nothing.
func Set(key, value string) error { return SetAll([][2]string{{key, value}}) }

// removeStale removes the temporary files of tempPattern in Dir: a link or a
// file a stopped write left, never followed.
func removeStale() {
	stale, _ := filepath.Glob(filepath.Join(Dir(), tempPattern))
	for _, p := range stale {
		os.Remove(p)
	}
}

// readOrNone is the file's bytes, nil when there is none.
func readOrNone(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err == nil && b == nil {
		b = []byte{}
	}
	return b, err
}

// sameFile says two reads saw the same file: both absent, or the same bytes.
func sameFile(a, b []byte) bool { return (a == nil) == (b == nil) && bytes.Equal(a, b) }

func modeOf(path string) fs.FileMode {
	if fi, err := os.Stat(path); err == nil {
		return fi.Mode().Perm()
	}
	return 0o600
}

// writeTemp writes data to a new temporary file in Dir and syncs it; its
// path. A write that fails leaves no file.
func writeTemp(data []byte, mode fs.FileMode) (string, error) {
	f, err := os.CreateTemp(Dir(), tempPattern)
	if err != nil {
		return "", err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Chmod(mode)
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

func isBareName(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isBare(s[i]) {
			return false
		}
	}
	return true
}

// encode is value as the file writes key's kind, checked against the schema.
func encode(k Key, value string) (string, error) {
	var lit string
	switch k.Kind {
	case Whole:
		if _, err := strconv.ParseInt(value, 10, 64); err != nil {
			return "", fmt.Errorf("%s is not a whole number", value)
		}
		lit = value
	case Number:
		f, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return "", fmt.Errorf("%s is not a number", value)
		}
		lit = strconv.FormatFloat(f, 'f', -1, 64)
	case Colour:
		if n, err := strconv.Atoi(value); err == nil {
			lit = strconv.Itoa(n)
		} else {
			lit = quote(value)
		}
	case Names:
		var parts []string
		for _, n := range strings.Split(value, ",") {
			if n = strings.TrimSpace(n); n != "" {
				parts = append(parts, quote(n))
			}
		}
		lit = "[" + strings.Join(parts, ", ") + "]"
	default:
		lit = quote(value)
	}
	v, err := decodeOne(lit)
	if err != nil {
		return "", err
	}
	if why := k.check(v); why != "" {
		return "", fmt.Errorf("%s cannot be used: %s", value, why)
	}
	return lit, nil
}

// quote is s as a TOML basic string.
func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// decodeOne is the value a literal reads as.
func decodeOne(lit string) (any, error) {
	var doc map[string]any
	if _, err := toml.Decode("x = "+lit+"\n", &doc); err != nil {
		return nil, err
	}
	return doc["x"], nil
}

// change is data with path set to lit: the value's bytes replaced, or the
// key's line added. data is read as a whole by the caller, before the first
// change and after the last, never between: a latitude is added before its
// longitude.
func change(data []byte, path []string, lit string) ([]byte, error) {
	sc := scanFile(data)
	table := path[:len(path)-1]
	for _, e := range sc.entries {
		switch {
		case equal(e.path, path) && (!e.plain || e.multi || e.inline):
			return nil, ErrForm
		case hasPrefix(path, e.path) && !equal(e.path, path):
			// the table, or one above it, is an inline table
			return nil, ErrForm
		case hasPrefix(e.path, table) && !e.plain && len(e.path) > len(table):
			// a dotted key writes into the table from outside its header
			return nil, ErrForm
		}
	}
	for _, h := range sc.headers {
		if equal(h.path, table) && (!h.plain || h.array) {
			return nil, ErrForm
		}
	}
	var out []byte
	if e, ok := sc.find(path); ok {
		out = append(out, data[:e.valStart]...)
		out = append(out, lit...)
		out = append(out, data[e.valEnd:]...)
	} else {
		out = insert(data, sc, table, path[len(path)-1]+" = "+lit+"\n")
	}
	return out, nil
}

// insert adds line in table: after the table's last key, or below its
// header; a file without the table gets the table at its end.
func insert(data []byte, sc scanned, table []string, line string) []byte {
	at := -1
	for i, h := range sc.headers {
		if !equal(h.path, table) {
			continue
		}
		at = h.end
		for _, e := range sc.entries {
			if e.header == i {
				at = e.end
			}
		}
		break
	}
	var out []byte
	if at < 0 {
		out = append(out, data...)
		if len(out) == 0 {
			out = append(out, fmt.Sprintf("version = %d\n", Version)...)
		}
		if out[len(out)-1] != '\n' {
			out = append(out, '\n')
		}
		out = append(out, '\n')
		out = append(out, "["+strings.Join(table, ".")+"]\n"...)
		return append(out, line...)
	}
	out = append(out, data[:at]...)
	if len(out) > 0 && out[len(out)-1] != '\n' {
		out = append(out, '\n')
	}
	out = append(out, line...)
	return append(out, data[at:]...)
}
