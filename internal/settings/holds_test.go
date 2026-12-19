package settings

import (
	"reflect"
	"testing"
)

// Holds reads the file as a write of that value would leave it: a list
// written comma-joined, a text, a whole number; another value or an unset key
// is not held.
func TestHoldsIsWhatAWriteLeaves(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := SetAll([][2]string{{"chart.houses", "Koch"}, {"chart.bodies", "Sun,Moon"}, {"clock.hours", "12"}}); err != nil {
		t.Fatal(err)
	}
	s, _, err := Read()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		key, value string
		want       bool
	}{
		{"chart.houses", "Koch", true},
		{"chart.houses", "Placidus", false},
		{"chart.bodies", "Sun,Moon", true},
		{"chart.bodies", "Moon,Sun", false},
		{"clock.hours", "12", true},
		{"chart.zodiac", "Tropical", false},
		{"no.such", "x", false},
	} {
		if got := s.Holds(c.key, c.value); got != c.want {
			t.Errorf("Holds(%s, %s) = %v, want %v", c.key, c.value, got, c.want)
		}
	}
}

// Written holds what a write of its pairs leaves, read as Read would read it.
func TestWrittenIsWhatTheFileWouldSay(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	pairs := [][2]string{{"chart.houses", "Koch"}, {"chart.bodies", "Sun,Moon"}, {"chart.zodiac", "Lahiri"}}
	if err := SetAll(pairs); err != nil {
		t.Fatal(err)
	}
	read, _, err := Read()
	if err != nil {
		t.Fatal(err)
	}
	w, err := Written(pairs)
	if err != nil {
		t.Fatal(err)
	}
	for _, kv := range pairs {
		got, _ := w.get(kv[0])
		want, _ := read.get(kv[0])
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: written %#v, read %#v", kv[0], got, want)
		}
	}
	if w.Set("chart.nodes") {
		t.Error("a key not written reads as set")
	}
	if _, err := Written([][2]string{{"no.such", "x"}}); err == nil {
		t.Error("an unknown key was taken")
	}
}
