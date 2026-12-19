package settings

import (
	"strings"
)

// scan.go finds, in the bytes of a file the TOML parser has already
// accepted, where each key's line is and where its value lies: the reader
// names a line by it, and the writer changes those bytes and no others.

// entry is one `key = value` of the file.
type entry struct {
	// path is the table's path and the key's own, joined.
	path []string
	// line is the 1-based line the key is on; text that line from the key
	// to the end of the value, as written.
	line int
	text string
	// start is the byte the key's line starts on; valStart and valEnd are
	// the value's bytes; end is the byte after the line the value ends on,
	// its newline included.
	start, valStart, valEnd, end int
	// plain is a bare key, written as one name under its table header.
	plain bool
	// multi is a value over several lines; inline an inline table.
	multi, inline bool
	// header is the index of the table header the entry is under, -1 for
	// none.
	header int
}

// header is one `[table]` or `[[table]]` line.
type header struct {
	path  []string
	line  int
	end   int // the byte after the line, its newline included
	array bool
	plain bool // every part of the name bare
}

type scanned struct {
	entries []entry
	headers []header
}

// scanFile reads data as TOML lines. It is called only on bytes the parser
// accepted, so it never has to explain a fault, only find spans.
func scanFile(data []byte) scanned {
	src := string(data)
	var out scanned
	table, under := []string(nil), -1
	pos, line := 0, 1
	for pos < len(src) {
		lineEnd := endOfLine(src, pos)
		next := lineEnd
		if next < len(src) {
			next++
		}
		body := src[pos:lineEnd]
		trimmed := strings.TrimLeft(body, " \t")
		indent := len(body) - len(trimmed)
		switch {
		case trimmed == "" || trimmed[0] == '#' || trimmed == "\r":
		case trimmed[0] == '[':
			array := strings.HasPrefix(trimmed, "[[")
			start := 1
			if array {
				start = 2
			}
			path, plain, _ := keyPath(trimmed[start:], ']')
			out.headers = append(out.headers, header{path: path, line: line, end: next, array: array, plain: plain})
			table, under = path, len(out.headers)-1
		default:
			key, plain, rest := keyPath(trimmed, '=')
			vs := pos + indent + (len(trimmed) - len(rest))
			vs += len(rest) - len(strings.TrimLeft(rest, " \t"))
			valEnd, endLine, lines, inline := valueEnd(src, vs)
			e := entry{
				path:     append(append([]string(nil), table...), key...),
				line:     line,
				start:    pos,
				valStart: vs,
				valEnd:   valEnd,
				plain:    plain && len(key) == 1,
				multi:    lines > 0,
				inline:   inline,
				header:   under,
			}
			e.end = endLine
			e.text = strings.TrimRight(src[pos+indent:min(valEnd, lineEnd)], " \t\r")
			out.entries = append(out.entries, e)
			line += lines
			next = endLine
		}
		pos = next
		line++
	}
	return out
}

func endOfLine(s string, from int) int {
	if i := strings.IndexByte(s[from:], '\n'); i >= 0 {
		return from + i
	}
	return len(s)
}

// keyPath reads a dotted key up to stop ('=' for a key, ']' for a header):
// its parts unquoted, whether every part was bare, and what follows stop.
func keyPath(s string, stop byte) (parts []string, plain bool, rest string) {
	plain = true
	i := 0
	for i < len(s) {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i >= len(s) {
			break
		}
		switch s[i] {
		case '"', '\'':
			q := s[i]
			j := i + 1
			for j < len(s) && s[j] != q {
				if q == '"' && s[j] == '\\' {
					j++
				}
				j++
			}
			part := s[i+1 : min(j, len(s))]
			if q == '"' {
				// a basic string's escapes, read by the parser itself
				if v, err := decodeOne(s[i:min(j+1, len(s))]); err == nil {
					part, _ = v.(string)
				}
			}
			parts = append(parts, part)
			plain = false
			i = j + 1
		default:
			j := i
			for j < len(s) && isBare(s[j]) {
				j++
			}
			parts = append(parts, s[i:j])
			i = j
		}
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i < len(s) && s[i] == '.' {
			i++
			continue
		}
		if i < len(s) && s[i] == stop {
			return parts, plain, s[i+1:]
		}
		break
	}
	return parts, plain, ""
}

func isBare(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-'
}

// valueEnd finds the end of the value starting at from: the byte after its
// last character, the byte after the line it ends on, how many lines past
// the first it takes, and whether it is an inline table.
func valueEnd(s string, from int) (valEnd, lineEnd, extra int, inline bool) {
	i := from
	depth := 0
	inline = i < len(s) && s[i] == '{'
	last := from
	for i < len(s) {
		c := s[i]
		switch {
		case strings.HasPrefix(s[i:], `"""`) || strings.HasPrefix(s[i:], `'''`):
			q := s[i : i+3]
			j := i + 3
			for j < len(s) {
				if q == `"""` && s[j] == '\\' && j+1 < len(s) {
					j++ // the escaped byte: a newline after the backslash still ends a line
				} else if strings.HasPrefix(s[j:], q) {
					j += 3
					for j < len(s) && s[j] == q[0] {
						j++
					}
					break
				}
				if s[j] == '\n' {
					extra++
				}
				j++
			}
			i, last = j, j
			if depth == 0 {
				return last, endAfter(s, last), extra, inline
			}
			continue
		case c == '"' || c == '\'':
			j := i + 1
			for j < len(s) && s[j] != c && s[j] != '\n' {
				if c == '"' && s[j] == '\\' {
					j++
				}
				j++
			}
			i, last = j+1, j+1
			if depth == 0 {
				return last, endAfter(s, last), extra, inline
			}
			continue
		case c == '[' || c == '{':
			depth++
		case c == ']' || c == '}':
			depth--
			if depth == 0 {
				return i + 1, endAfter(s, i+1), extra, inline
			}
		case c == '#':
			for i < len(s) && s[i] != '\n' {
				i++
			}
			continue
		case c == '\n':
			if depth == 0 {
				return last, i + 1, extra, inline
			}
			extra++
		case c == ' ' || c == '\t' || c == '\r' || c == ',':
		default:
			if depth == 0 {
				last = i + 1
			}
		}
		i++
	}
	return last, len(s), extra, inline
}

// endAfter is the byte after the line holding position p, its newline
// included.
func endAfter(s string, p int) int {
	e := endOfLine(s, min(p, len(s)))
	if e < len(s) {
		return e + 1
	}
	return e
}

// find is the entry whose path is path.
func (sc scanned) find(path []string) (entry, bool) {
	for _, e := range sc.entries {
		if equal(e.path, path) {
			return e, true
		}
	}
	return entry{}, false
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// hasPrefix says p starts with prefix.
func hasPrefix(p, prefix []string) bool {
	return len(p) >= len(prefix) && equal(p[:len(prefix)], prefix)
}
