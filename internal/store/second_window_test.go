package store

import (
	"errors"
	"os"
	"testing"
)

// Two Sextile windows share the chart folder and preferences.yaml (the
// session is the lock holder's alone, and the UI gates it). These pin the two
// writes both windows may make.

// Two windows saving a new chart under the same name: the exclusive create
// lets exactly one of them have it, and the loser leaves the winner's bytes.
func TestTwoWindowsSavingOneNameKeepTheFirst(t *testing.T) {
	dir := t.TempDir()
	const first = "@AI800  ; the first window's chart\n"
	const second = "@AI800  ; the second window's chart\n"
	path, err := OriginalsDoor(dir).Place("client", []byte(first))
	if err != nil {
		t.Fatalf("first save: %v", err)
	}
	if _, err := OriginalsDoor(dir).Place("client", []byte(second)); !errors.Is(err, ErrChartExists) {
		t.Fatalf("second save: err = %v, want ErrChartExists", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != first {
		t.Errorf("the second save changed the first window's chart:\n got: %q\nwant: %q", got, first)
	}
}
