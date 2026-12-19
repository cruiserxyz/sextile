package settings

import (
	"fmt"
	"reflect"
	"strings"
)

// Holds says the file sets key to value, value as Set and SetAll take it: what
// a write of key would leave there. A key the schema does not have, or a
// value it cannot encode, is never held.
func (s Settings) Holds(key, value string) bool {
	k, ok := lookup(strings.Split(key, "."))
	if !ok {
		return false
	}
	lit, err := encode(k, value)
	if err != nil {
		return false
	}
	want, err := decodeOne(lit)
	if err != nil {
		return false
	}
	got, set := s.get(key)
	return set && reflect.DeepEqual(got, want)
}

// Written is the settings a write of pairs leaves, as far as those keys go:
// each key set to its value as Set and SetAll encode it, nothing else set.
// Taken into held settings with Take, it puts a write that returned nil in
// force without reading the file again; a key left out of pairs reads as
// unset.
func Written(pairs [][2]string) (Settings, error) {
	out := Settings{vals: make(map[string]value, len(pairs))}
	for _, kv := range pairs {
		k, ok := lookup(strings.Split(kv[0], "."))
		if !ok {
			return Settings{}, fmt.Errorf("%s is not a setting", kv[0])
		}
		lit, err := encode(k, kv[1])
		if err != nil {
			return Settings{}, err
		}
		v, err := decodeOne(lit)
		if err != nil {
			return Settings{}, err
		}
		out.vals[kv[0]] = value{v: v}
	}
	return out, nil
}
