package screen

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cruiserxyz/sextile/internal/store"
)

// The start says once what a crash left in the charts folder, in the old
// screen's three forms.
func TestTheStartReportsWhatACrashLeft(t *testing.T) {
	for _, c := range []struct {
		files []string
		want  string
	}{
		{[]string{"anna.as.sextile-tmp"}, "a crash left anna.as.sextile-tmp"},
		{[]string{"a.sextile-tmp", "b.sextile-tmp"}, "a crash left 2 .sextile-tmp files"},
		{[]string{strings.Repeat("n", 80) + ".sextile-tmp"}, "a crash left 1 file ending in .sextile-tmp"},
		{nil, ""},
	} {
		sessionSandbox(t)
		dir := os.Getenv("SEXTILE_CHARTS_DIR")
		for _, f := range c.files {
			if err := os.WriteFile(filepath.Join(dir, f), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		m := New(offline(Options{}))
		next, _ := m.Update(prefsMsg{})
		m = next.(Model)
		got := slices.DeleteFunc(m.Reports(), func(l string) bool { return !strings.HasPrefix(l, "a crash left") })
		switch {
		case c.want == "" && len(got) > 0:
			t.Errorf("no leftovers, but the start said %q", got)
		case c.want != "" && (len(got) != 1 || got[0] != c.want):
			t.Errorf("%v: said %q, want %q once", c.files, got, c.want)
		}
	}
}

// A position file that cannot be trusted is said once at the start, in the
// large Log only.
func TestTheStartSaysBehindTheScreenAPositionFileItCannotTrust(t *testing.T) {
	for _, c := range []struct {
		name    string
		damaged bool // a folder stands in the position file's place
		want    []string
	}{
		{"nothing to say", false, nil},
		{"a damaged position file", true, []string{"Sextile writes nothing in the charts folder: " + store.PositionFileName() + " is not a file."}},
	} {
		t.Run(c.name, func(t *testing.T) {
			sessionSandbox(t)
			if c.damaged {
				if err := os.MkdirAll(store.PositionFile(), 0o700); err != nil {
					t.Fatal(err)
				}
				if store.ReadPosition(store.ChartsDir()).Fault == "" {
					t.Fatal("the position file is not damaged")
				}
			}
			opt := offline(Options{})
			next, _ := New(opt).Update(prefsMsg{})
			m := next.(Model)
			var got []string
			for _, l := range m.log.lines {
				if l.Lane == LaneAsk {
					got = append(got, l.Text)
				}
			}
			if len(got) != len(c.want) {
				t.Fatalf("the large Log says %q, want %d lines", got, len(c.want))
			}
			for i, w := range c.want {
				if !strings.HasPrefix(got[i], w) {
					t.Errorf("line %d is %q, want %q", i, got[i], w)
				}
				if slices.Contains(m.Reports(), got[i]) {
					t.Errorf("the Log says it too: %q", got[i])
				}
			}
		})
	}
}
