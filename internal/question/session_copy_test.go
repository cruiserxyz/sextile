package question

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cruiserxyz/sextile/internal/store"
)

const annaChart = "@AI780  ; test\n-qb Sep 23 1995 6:00pm DT 1E 11:34E 48:08N\n-zi \"Anna\" \"Munich, Germany\"\n"

func copyOf(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "copy.as")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// The comparison reads the parsed chart: a file that differs in bytes only
// (spacing, a comment) differs in nothing.
func TestChartDifferencesComparesTheParsedChartNotTheBytes(t *testing.T) {
	same := "@AI780  ; a note that is not a chart fact\n-qb  Sep 23 1995 6:00pm   DT 1E 11:34E 48:08N\n\n-zi \"Anna\" \"Munich, Germany\"\n"
	if same == annaChart {
		t.Fatal("the fixture must differ in bytes")
	}
	_, what, err := ChartDifferences(context.Background(), copyOf(t, annaChart), []byte(same), "anna.as")
	if err != nil {
		t.Fatal(err)
	}
	if len(what) != 0 {
		t.Errorf("a byte-only difference reads as %v", what)
	}
}

// Each of moment, place and name is named on its own, in that order.
func TestChartDifferencesNamesMomentPlaceAndName(t *testing.T) {
	cases := map[string]struct {
		pool string
		want []string
	}{
		"moment": {strings.Replace(annaChart, "6:00pm", "7:00pm", 1), []string{"moment"}},
		"place":  {strings.Replace(strings.Replace(annaChart, "11:34E 48:08N", "13:24E 52:31N", 1), "Munich, Germany", "Berlin, Germany", 1), []string{"place"}},
		"name":   {strings.Replace(annaChart, `"Anna"`, `"Anna, rectified"`, 1), []string{"name"}},
		"all":    {strings.Replace(strings.Replace(strings.Replace(annaChart, "6:00pm", "7:00pm", 1), "11:34E 48:08N", "13:24E 52:31N", 1), `"Anna"`, `"Bea"`, 1), []string{"moment", "place", "name"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, what, err := ChartDifferences(context.Background(), copyOf(t, annaChart), []byte(c.pool), "anna.as")
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(what, c.want) {
				t.Errorf("differs in %v, want %v", what, c.want)
			}
		})
	}
}

// A copy Astrolog cannot read is refused; nothing is written beside it.
func TestCheckStagedRefusesAFileAstrologCannotRead(t *testing.T) {
	p := copyOf(t, "not a chart\n")
	if err := CheckStaged(context.Background(), p); err == nil {
		t.Error("a text with no chart header was accepted")
	}
	if err := CheckStaged(context.Background(), copyOf(t, annaChart)); err != nil {
		t.Errorf("a chart was refused: %v", err)
	}
}

// ---- a rename lands in the session's copy ------------------------------------

func renameSetup(t *testing.T) (*store.SessionHandle, string, store.NamedChart) {
	t.Helper()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	pool := t.TempDir()
	t.Setenv("SEXTILE_CHARTS_DIR", pool)
	t.Setenv("SEXTILE_DEV_CHARTS_DIR", "")
	if err := os.WriteFile(filepath.Join(pool, "anna.as"), []byte(annaChart), 0o644); err != nil {
		t.Fatal(err)
	}
	h, err := store.OpenScratch(pool)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	return h, pool, store.NamedChart{ID: "anna", Name: "Anna", Source: store.ChartSource{Kind: store.ChartKindFile, File: "anna.as"}}
}

// A rename changes the title or the place name of the copy: the copy holds the
// new labels, the old version is a revision at 0400, and the charts folder is
// as it was.
func TestRetitleCopyChangesTheCopyAndNeverThePool(t *testing.T) {
	for name, tc := range map[string]struct{ title, place, wantTitle, wantPlace string }{
		"title":      {"Anna Rectified", "Munich, Germany", "Anna Rectified", "Munich, Germany"},
		"place only": {"Anna", "Munich, Bavaria", "Anna", "Munich, Bavaria"},
	} {
		t.Run(name, func(t *testing.T) {
			h, pool, c := renameSetup(t)
			before, _ := os.ReadFile(filepath.Join(pool, "anna.as"))
			stat, _ := os.Stat(filepath.Join(pool, "anna.as"))
			r, err := RetitleCopy(context.Background(), h, c, tc.title, tc.place)
			if err != nil {
				t.Fatal(err)
			}
			if r.Name != tc.wantTitle || r.PlaceLabel != tc.wantPlace || !store.IsCopyFile(r.File) || r.Row.Source.File != r.File {
				t.Errorf("result %+v", r)
			}
			text, _ := os.ReadFile(h.CopyPath(r.File))
			if !strings.Contains(string(text), `"`+tc.wantTitle+`" "`+tc.wantPlace+`"`) {
				t.Errorf("the copy does not carry the new labels:\n%s", text)
			}
			after, _ := os.ReadFile(filepath.Join(pool, "anna.as"))
			stat2, _ := os.Stat(filepath.Join(pool, "anna.as"))
			if string(after) != string(before) || !stat2.ModTime().Equal(stat.ModTime()) || stat2.Mode() != stat.Mode() {
				t.Error("the charts folder changed")
			}
			revs := h.Session().Revisions
			if len(revs) != 1 {
				t.Fatalf("revisions = %+v", revs)
			}
			rp := filepath.Join(h.Dir(), ".revisions", revs[0].ID)
			rb, _ := os.ReadFile(rp)
			if fi, _ := os.Stat(rp); string(rb) != string(before) || fi.Mode().Perm() != 0o400 {
				t.Errorf("revision %q mode %v", rb, fi.Mode())
			}
		})
	}
}

// A rename the read-back refuses, or a label with a control character, writes
// nothing anywhere.
func TestRetitleCopyRefusesWithoutWritingAnything(t *testing.T) {
	h, pool, c := renameSetup(t)
	if _, err := RetitleCopy(context.Background(), h, c, "Bad\x01Title", "Munich, Germany"); err == nil {
		t.Error("a control character was accepted")
	}
	if _, err := RetitleCopy(context.Background(), h, c, " ", "Munich, Germany"); err == nil {
		t.Error("an empty title was accepted")
	}
	prev := beforeVerify
	beforeVerify = func(b []byte) []byte { return []byte(strings.Replace(string(b), "6:00pm", "7:00pm", 1)) }
	t.Cleanup(func() { beforeVerify = prev })
	if _, err := RetitleCopy(context.Background(), h, c, "Anna Two", "Munich, Germany"); !errors.Is(err, ErrBadReadBack) {
		t.Errorf("a changed moment was not refused: %v", err)
	}
	if len(h.Session().Revisions) != 0 {
		t.Error("a refused rename left a revision")
	}
	if len(h.Session().Copies) != 0 {
		t.Error("a refused rename left a copy")
	}
	if es, _ := os.ReadDir(h.Dir()); len(es) > 2 {
		for _, e := range es {
			if store.IsCopyFile(e.Name()) {
				t.Errorf("a refused rename left the chart file %s", e.Name())
			}
		}
	}
	if b, _ := os.ReadFile(filepath.Join(pool, "anna.as")); string(b) != annaChart {
		t.Error("the charts folder changed")
	}
}

// A title Astrolog refuses is found before the chart is copied: a chart that is
// not in the session yet does not enter it for a rename that fails.
func TestARenameThatAstrologRefusesLeavesNoCopy(t *testing.T) {
	h, pool, c := renameSetup(t)
	prev := beforeVerify
	beforeVerify = func(b []byte) []byte { return []byte(strings.Replace(string(b), "6:00pm", "7:00pm", 1)) }
	t.Cleanup(func() { beforeVerify = prev })
	if _, err := RetitleCopy(context.Background(), h, c, "Anna Two", "Munich, Germany"); !errors.Is(err, ErrBadReadBack) {
		t.Fatalf("err = %v", err)
	}
	if n := len(h.Session().Copies); n != 0 {
		t.Errorf("%d copies in the index", n)
	}
	entries, _ := os.ReadDir(h.Dir())
	for _, e := range entries {
		if store.IsCopyFile(e.Name()) {
			t.Errorf("the chart file %s was left", e.Name())
		}
	}
	if b, _ := os.ReadFile(filepath.Join(pool, "anna.as")); string(b) != annaChart {
		t.Error("the charts folder changed")
	}
}

// A failure after the commit point of a rename is passed on as it is: the new
// title stands, and the caller keeps the error for the large log.
type afterCommitSession struct{ *store.SessionHandle }

func (s afterCommitSession) Rewrite(file, was string, data []byte, check store.CheckFn) error {
	if err := s.SessionHandle.Rewrite(file, was, data, check); err != nil {
		return err
	}
	return &store.AfterCommitError{Err: errors.New("a folder could not be flushed"), Finished: true}
}

func TestARenameThatFailsAfterItsCommitPointIsADoneRename(t *testing.T) {
	h, _, c := renameSetup(t)
	r, err := RetitleCopy(context.Background(), afterCommitSession{h}, c, "Anna Rectified", "Munich, Germany")
	if err != nil {
		t.Fatalf("err = %v, want the rename reported as done", err)
	}
	if r.AfterCommit == nil || !r.AfterCommit.Finished || r.Name != "Anna Rectified" {
		t.Errorf("result %+v", r)
	}
}

// One retitle, not two: a first rename retitles the chart once, and a refusal
// on that one read leaves no copy and no revision.
func TestAFirstRenameRetitlesOnce(t *testing.T) {
	h, _, c := renameSetup(t)
	reads := 0
	prev := afterAstrologWrite
	afterAstrologWrite = func(b []byte) []byte { reads++; return b }
	t.Cleanup(func() { afterAstrologWrite = prev })
	if _, err := RetitleCopy(context.Background(), h, c, "Anna Two", "Munich, Germany"); err != nil {
		t.Fatal(err)
	}
	if reads != 1 {
		t.Errorf("Astrolog retitled %d times, want once", reads)
	}
	// A refusal on the only read leaves nothing behind.
	h2, _, c2 := renameSetup(t)
	pv := beforeVerify
	beforeVerify = func(b []byte) []byte { return []byte(strings.Replace(string(b), "6:00pm", "7:00pm", 1)) }
	t.Cleanup(func() { beforeVerify = pv })
	if _, err := RetitleCopy(context.Background(), h2, c2, "Anna Two", "Munich, Germany"); !errors.Is(err, ErrBadReadBack) {
		t.Fatalf("err = %v", err)
	}
	if s := h2.Session(); len(s.Copies) != 0 || len(s.Revisions) != 0 {
		t.Errorf("a refused first rename left %d copies and %d revisions", len(s.Copies), len(s.Revisions))
	}
}
