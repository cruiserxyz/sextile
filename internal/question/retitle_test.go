package question

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/store"
)

// All chart values here are constructed synthetic test inputs. Each test runs
// live Astrolog on a chart file written into a fresh pool.

// fullChart holds what Astrolog's writer drops: a note, a house line and a -qb
// line with zone and coordinate seconds.
const fullChart = "@AI780  ; Astrolog chart info.\n" +
	"; a note about this chart\n" +
	"-qb Jan 3 1890 14:00 ST -0:19:32 4:53:28E 52:22N\n" +
	"-zi \"Old Title\" \"Amsterdam\"\n" +
	"; a second note\n" +
	"-c 1\n"

func astrologOnPath(t *testing.T) {
	t.Helper()
	if err := astrolog.Available(); err != nil {
		t.Skip("astrolog is not on PATH")
	}
}

// retitleBody puts body into a fresh pool as anna.as and retitles its session
// copy. It returns the session, the pool's bytes after and the error.
func retitleBody(t *testing.T, body, title, place string) (*store.SessionHandle, string, Retitled, error) {
	t.Helper()
	astrologOnPath(t)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	pool := t.TempDir()
	t.Setenv("SEXTILE_CHARTS_DIR", pool)
	t.Setenv("SEXTILE_DEV_CHARTS_DIR", "")
	if err := os.WriteFile(filepath.Join(pool, "anna.as"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	h, err := store.OpenScratch(pool)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	c := store.NamedChart{ID: "anna", Name: "Anna", Source: store.ChartSource{Kind: store.ChartKindFile, File: "anna.as"}}
	r, err := RetitleCopy(context.Background(), h, c, title, place)
	return h, pool, r, err
}

func copyText(t *testing.T, h *store.SessionHandle, r Retitled) string {
	t.Helper()
	b, err := os.ReadFile(h.CopyPath(r.File))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// corruptReapplied changes from to to in the re-applied record, before the
// read-back; a pair whose text is not there fails the test.
func corruptReapplied(t *testing.T, pairs ...string) *bool {
	t.Helper()
	prev := beforeVerify
	t.Cleanup(func() { beforeVerify = prev })
	ran := false
	beforeVerify = func(rec []byte) []byte {
		b := string(rec)
		for i := 0; i < len(pairs); i += 2 {
			if !strings.Contains(b, pairs[i]) {
				t.Fatalf("the corruption no longer applies: %q not in %q", pairs[i], b)
			}
			b = strings.Replace(b, pairs[i], pairs[i+1], 1)
		}
		ran = true
		return []byte(b)
	}
	return &ran
}

// refusedRead checks that err is a read-back refusal and that nothing was
// written: no copy, no revision, the pool as it was.
func refusedRead(t *testing.T, h *store.SessionHandle, pool string, body string, err error) {
	t.Helper()
	if !errors.Is(err, ErrBadReadBack) {
		t.Fatalf("err = %v, want a read-back refusal", err)
	}
	if s := h.Session(); len(s.Copies) != 0 || len(s.Revisions) != 0 {
		t.Errorf("a refused rename left %d copies and %d revisions", len(s.Copies), len(s.Revisions))
	}
	if b, _ := os.ReadFile(filepath.Join(pool, "anna.as")); string(b) != body {
		t.Error("the charts folder changed")
	}
}

// A record that reads back to a different moment, coordinates, houses, title or
// place is never swapped in, and the refusal names the field.
func TestRetitleCopyRefusesABadReadBack(t *testing.T) {
	for _, tc := range []struct{ name, from, to string }{
		{"moment", "14:00 ST", "14:07 ST"},
		{"coordinates", "4:53:28E", "4:53:29E"},
		{"houses", "-c 1\n", "-c 3\n"},
		{"title", `"New Title"`, `"Somebody Else"`},
		{"place", `"Amsterdam, NL"`, `"Elsewhere"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ran := corruptReapplied(t, tc.from, tc.to)
			h, pool, _, err := retitleBody(t, fullChart, "New Title", "Amsterdam, NL")
			if !*ran {
				t.Fatal("the seam never ran")
			}
			refusedRead(t, h, pool, fullChart, err)
			if !strings.Contains(err.Error(), tc.name) {
				t.Errorf("err = %v, want it to name the %s", err, tc.name)
			}
		})
	}
}

// A record that reads back asking for another form of the Nodes and Lilith is
// refused too: the rename keeps every line it does not own.
func TestRetitleCopyRefusesAChangedNodeForm(t *testing.T) {
	prev := beforeVerify
	t.Cleanup(func() { beforeVerify = prev })
	beforeVerify = func(rec []byte) []byte { return append(append([]byte(nil), rec...), []byte("\n=Yn =Ynn\n")...) }
	h, pool, _, err := retitleBody(t, fullChart, "New Title", "Amsterdam, NL")
	refusedRead(t, h, pool, fullChart, err)
	if !strings.Contains(err.Error(), "form of the Nodes and Lilith") {
		t.Errorf("err = %v, want it to name the form of the Nodes and Lilith", err)
	}
}

// One refusal names every field that differs, and says nothing was written.
func TestRetitleCopyRefusalNamesFields(t *testing.T) {
	ran := corruptReapplied(t, "14:00 ST", "14:07 ST", "52:22N", "52:23N", "-c 1\n", "-c 3\n",
		`"New Title"`, `"Somebody Else"`, `"Amsterdam, NL"`, `"Elsewhere"`)
	h, pool, _, err := retitleBody(t, fullChart, "New Title", "Amsterdam, NL")
	if !*ran {
		t.Fatal("the seam never ran")
	}
	refusedRead(t, h, pool, fullChart, err)
	msg := err.Error()
	if !strings.Contains(msg, "(moment, coordinates, houses, title, place)") || !strings.HasSuffix(msg, "Nothing was written") {
		t.Errorf("err = %q", msg)
	}
}

// A title holding a double quote passes once read as Astrolog rewrites it.
func TestRetitleCopyAcceptsADoubleQuote(t *testing.T) {
	if _, _, _, err := retitleBody(t, annaChart, `Anna "Q" Two`, `Munich "Old Town"`); err != nil {
		t.Fatalf("a title holding a double quote was refused: %v", err)
	}
}

// A rename changes only the -zi line: notes, the house line and the seconds of
// the -qb line stay byte for byte.
func TestRetitleCopyChangesOnlyTheNameLine(t *testing.T) {
	h, _, r, err := retitleBody(t, fullChart, "New Title", "Amsterdam, NL")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(fullChart, `-zi "Old Title" "Amsterdam"`, `-zi "New Title" "Amsterdam, NL"`, 1)
	if got := copyText(t, h, r); got != want {
		t.Errorf("the copy is\n%s\nwant\n%s", got, want)
	}
}

// A chart that sets its moment with -qa or -qj renames like any other: only its
// -zi line changes, or is inserted after the moment line.
func TestRetitleCopyOfAChartWithoutAQBLine(t *testing.T) {
	for _, src := range []string{
		"@AI800  ; Astrolog chart info.\n-qa Jun 1 1990 16:30 1E 4:53E 52:22N\n-zi \"Moment by qa\" \"Amsterdam, Netherlands\"\n",
		"@AI800  ; Astrolog chart info.\n-qj 2448044.1458333\n-zl 4:53E 52:22N\n",
	} {
		h, _, r, err := retitleBody(t, src, "New Title", "Amsterdam, NL")
		if err != nil {
			t.Fatalf("%q: %v", src, err)
		}
		var want string
		if strings.Contains(src, "-zi") {
			want = strings.Replace(src, `-zi "Moment by qa" "Amsterdam, Netherlands"`, `-zi "New Title" "Amsterdam, NL"`, 1)
		} else {
			want = strings.Replace(src, "-qj 2448044.1458333\n", "-qj 2448044.1458333\n-zi \"New Title\" \"Amsterdam, NL\"\n", 1)
		}
		if got := copyText(t, h, r); got != want {
			t.Errorf("renamed to\n%s\nwant\n%s", got, want)
		}
	}
}

// A repeated -zi line in the chart, and an Astrolog record with no -zi line or
// two, write nothing.
func TestRetitleCopyRefusesUnclearNameLines(t *testing.T) {
	t.Run("repeated in the chart", func(t *testing.T) {
		src := fullChart + "-zi \"Other\" \"Elsewhere\"\n"
		h, pool, _, err := retitleBody(t, src, "New Title", "Amsterdam, NL")
		if err == nil || err.Error() != "anna.as has more than one -zi line. Nothing was written" {
			t.Fatalf("err = %v", err)
		}
		if len(h.Session().Copies) != 0 {
			t.Error("a refused rename left a copy")
		}
		if b, _ := os.ReadFile(filepath.Join(pool, "anna.as")); string(b) != src {
			t.Error("the charts folder changed")
		}
	})
	for name, edit := range map[string]func(string) string{
		"none": func(b string) string {
			var keep []string
			for _, l := range strings.SplitAfter(b, "\n") {
				if !strings.HasPrefix(l, "-zi") {
					keep = append(keep, l)
				}
			}
			return strings.Join(keep, "")
		},
		"two": func(b string) string { return b + "-zi \"Other\" \"Elsewhere\"\n" },
	} {
		t.Run("astrolog writes "+name, func(t *testing.T) {
			prev := afterAstrologWrite
			t.Cleanup(func() { afterAstrologWrite = prev })
			afterAstrologWrite = func(b []byte) []byte { return []byte(edit(string(b))) }
			h, _, _, err := retitleBody(t, fullChart, "New Title", "Amsterdam, NL")
			if err == nil || err.Error() != "Astrolog did not write the -zi line as expected. Nothing was written" {
				t.Fatalf("err = %v", err)
			}
			if len(h.Session().Copies) != 0 {
				t.Error("a refused rename left a copy")
			}
		})
	}
}
