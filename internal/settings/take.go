package settings

import "strings"

// Take is s with the settings at keys as from holds them, and every other
// setting as s holds it. A key is a path ("clock.hours") or a table ending in
// a dot ("place."); a key from does not set is not set in the result either.
// The screen uses it after a write of its own, so that what it holds changes
// by what it wrote and by nothing an outside editor changed meanwhile.
func (s Settings) Take(from Settings, keys ...string) Settings {
	taken := func(k string) bool {
		for _, key := range keys {
			if k == key || strings.HasSuffix(key, ".") && strings.HasPrefix(k, key) {
				return true
			}
		}
		return false
	}
	out := s
	out.vals = make(map[string]value, len(s.vals))
	for k, v := range s.vals {
		if !taken(k) {
			out.vals[k] = v
		}
	}
	for k, v := range from.vals {
		if taken(k) {
			out.vals[k] = v
		}
	}
	return out
}
