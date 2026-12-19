package settings

import (
	"fmt"
	"strings"
)

// Unset removes one setting's line, its key and its value, and leaves every
// other byte of the file as it was (decision 0086: "Restore the default
// bodies" takes the default out of the file, so Astrolog's own returns). In
// order: the key is checked against the schema; the lock is taken (ErrBusy
// also when the key would have been absent); the file is read and parsed. A
// file that does not set the key, or no file, is left as it is and nil is
// returned. Only then is the form checked, on that key's line alone: a value
// over several lines, a dotted or quoted key, an inline table or a table
// header Sextile does not write is ErrForm. A comment after the value stays,
// at the line's indent.
func Unset(key string) error {
	path := strings.Split(key, ".")
	if len(path) < 2 {
		return fmt.Errorf("%s is not a setting", key)
	}
	if _, ok := lookup(path); !ok || !isBareName(path[len(path)-1]) {
		return fmt.Errorf("%s is not a setting", key)
	}
	return publish(func(before []byte, read Settings) ([]byte, bool, error) {
		// the parse decides whether the key is set: an inline table sets it
		// with no line of its own for the scan to find
		if before == nil || !read.Set(key) {
			return nil, true, nil
		}
		next, err := remove(before, path)
		return next, false, err
	})
}

// remove is data without path's line. The checks are of that line alone: an
// unset adds nothing, so how the rest of its table is written does not
// matter.
func remove(data []byte, path []string) ([]byte, error) {
	sc := scanFile(data)
	e, ok := sc.find(path)
	if !ok || !e.plain || e.multi || e.inline {
		return nil, ErrForm
	}
	if e.header >= 0 {
		if h := sc.headers[e.header]; !h.plain || h.array {
			return nil, ErrForm
		}
	}
	line := string(data[e.start:e.end])
	indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
	after := strings.TrimLeft(string(data[e.valEnd:e.end]), " \t")
	out := append([]byte(nil), data[:e.start]...)
	if strings.HasPrefix(after, "#") {
		// the comment stays, where the key was
		out = append(out, indent+after...)
	}
	return append(out, data[e.end:]...), nil
}
