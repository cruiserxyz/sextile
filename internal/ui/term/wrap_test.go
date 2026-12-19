package term

import (
	"reflect"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestWrap(t *testing.T) {
	for _, c := range []struct {
		name, s string
		width   int
		want    []string
	}{
		{"fits", "a short line", 20, []string{"a short line"}},
		{"empty", "", 10, []string{""}},
		{"at spaces", "one two three four", 9, []string{"one two", "three", "four"}},
		{"inner spaces kept", "Key  value and more", 12, []string{"Key  value", "and more"}},
		{"the break drops its spaces", "one   two", 4, []string{"one", "two"}},
		{"a path after its last slash", "/data/user/backups/2026", 12, []string{"/data/user/", "backups/2026"}},
		{"a word with no slash at the width", "abcdefghij", 4, []string{"abcd", "efgh", "ij"}},
		{"leading spaces then a long word", "   abcdefgh", 6, []string{"   abc", "defgh"}},
		{"wide runes", "日本語 日本語", 7, []string{"日本語", "日本語"}},
		{"no width", "one two", 0, []string{"one two"}},
	} {
		got := Wrap(c.s, c.width)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: Wrap(%q, %d) = %q, want %q", c.name, c.s, c.width, got, c.want)
		}
		for _, l := range got {
			if c.width > 0 && ansi.StringWidth(l) > c.width {
				t.Errorf("%s: %q is wider than %d", c.name, l, c.width)
			}
		}
	}
}
