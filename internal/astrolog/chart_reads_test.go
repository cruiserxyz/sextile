package astrolog

import (
	"context"
	"crypto/sha256"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// memoOn turns the run's memo on, empty, for one test, and hears every read:
// heard() is the reads so far, "read" where Astrolog was asked and "again"
// where an earlier answer was given, each followed by "+0" where the read
// asked Astrolog at 0°N 0°E too.
func memoOn(t *testing.T) (heard func() string) {
	t.Helper()
	needAstrolog(t)
	chartReads.mu.Lock()
	chartReads.off, chartReads.byID = false, map[[sha256.Size]byte]chartRead{}
	chartReads.mu.Unlock()
	var mu sync.Mutex
	var got []string
	ChartReadHeard = func(_ [sha256.Size]byte, again, atZero bool) {
		l := "read"
		if again {
			l = "again"
		}
		if atZero {
			l += "+0"
		}
		mu.Lock()
		got = append(got, l)
		mu.Unlock()
	}
	t.Cleanup(func() {
		ChartReadHeard = nil
		chartReads.mu.Lock()
		chartReads.off, chartReads.byID = true, map[[sha256.Size]byte]chartRead{}
		chartReads.mu.Unlock()
	})
	return func() string {
		mu.Lock()
		defer mu.Unlock()
		return strings.Join(got, " ")
	}
}

func kepler(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "moments", "Kepler.as"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func read(t *testing.T, ctx context.Context, b []byte) ChartFile {
	t.Helper()
	cf, err := ResolveChartBytes(ctx, b, "chart.as")
	if err != nil {
		t.Fatal(err)
	}
	return cf
}

// One record is read by Astrolog once a run; every later answer is the
// first, whole, and each a copy: a caller that changes its answer changes no
// other.
func TestARecordIsReadOnceARun(t *testing.T) {
	heard := memoOn(t)
	b := append(kepler(t), "-A 3\n"...) // aspects: left out, and noted
	bg := context.Background()
	first := read(t, bg, b)
	if len(first.Notes) == 0 {
		t.Fatal("the record has no note to change")
	}
	want := first
	want.Notes = append([]FileNote(nil), first.Notes...)
	first.Notes[0].Switch = "-changed by the first"
	second := read(t, bg, b)
	second.Notes[0].Switch = "-changed by the second"
	third := read(t, bg, b)
	if got := heard(); got != "read again again" {
		t.Errorf("reads heard %q, want %q", got, "read again again")
	}
	if !reflect.DeepEqual(third, want) {
		t.Errorf("a later answer is not the first:\n got  %+v\n want %+v", third, want)
	}
}

// A changed record is other bytes, and Astrolog reads it again: its answer is
// its own, never the earlier record's.
func TestAChangedRecordIsReadAgain(t *testing.T) {
	heard := memoOn(t)
	b := kepler(t)
	bg := context.Background()
	first := read(t, bg, b)
	changed := []byte(strings.Replace(string(b), "-qb Dec 27 1571", "-qb Dec 28 1571", 1))
	if string(changed) == string(b) {
		t.Fatal("the fixture's moment is not where the test changes it")
	}
	second := read(t, bg, changed)
	if got := heard(); got != "read read" {
		t.Errorf("reads heard %q, want %q", got, "read read")
	}
	if d := second.JD - first.JD; d < 0.99 || d > 1.01 {
		t.Errorf("the changed record is at JD %v, the first at %v: want a day later", second.JD, first.JD)
	}
}

// The same bytes under another Astrolog are read again: another folder
// Astrolog reads its settings from, and a settings file put there.
func TestTheSameRecordUnderOtherSettingsIsReadAgain(t *testing.T) {
	heard := memoOn(t)
	b := kepler(t)
	bg := context.Background()
	read(t, bg, b)
	dir := t.TempDir()
	t.Setenv(envAll, dir)
	read(t, bg, b)
	if err := os.WriteFile(filepath.Join(dir, "astrolog.as"), []byte("@AD720\n-z0 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	read(t, bg, b)
	read(t, bg, b)
	if got := heard(); got != "read read read again" {
		t.Errorf("reads heard %q, want %q", got, "read read read again")
	}
}

// A read that failed is not kept, and a call cancelled before it is answered
// is not answered, even where an earlier read is kept.
func TestAFailedReadIsNotKeptAndACancelledOneNotAnswered(t *testing.T) {
	heard := memoOn(t)
	b := kepler(t)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ResolveChartBytes(cancelled, b, "chart.as"); err == nil {
		t.Fatal("a read under a cancelled context succeeded")
	}
	read(t, context.Background(), b)
	if _, err := ResolveChartBytes(cancelled, b, "chart.as"); err == nil {
		t.Error("a kept record answered a cancelled call")
	}
	if got := heard(); got != "read" {
		t.Errorf("reads heard %q, want %q", got, "read")
	}
}

// A polar chart's read asks Astrolog twice, the second time at 0°N 0°E for
// the system the file names; it is kept with both. Where that second read
// fails, the answer lacks the system asked, and is not kept.
func TestAPolarReadIsKeptOnlyWhole(t *testing.T) {
	heard := memoOn(t)
	polar := []byte("@AI800  ; Astrolog chart info.\n-qb Jun 21 2020 12:00 DT 1E 18:57E 69:39N\n-zi \"Polar\" \"Far place\"\n-c 0\n")
	real, err := exec.LookPath("astrolog")
	if err != nil {
		t.Fatal(err)
	}
	// an Astrolog that fails every read at 0°N 0°E
	dir := t.TempDir()
	wrapper := "#!/bin/sh\ncase \"$*\" in *'-zl 0:00E 0:00N'*) exit 1;; esac\nexec " + real + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "astrolog"), []byte(wrapper), 0o755); err != nil {
		t.Fatal(err)
	}
	path := os.Getenv("PATH")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+path)
	bg := context.Background()
	if cf := read(t, bg, polar); cf.HouseNameAsked != "" {
		t.Fatalf("the failing read at 0N 0E named %q", cf.HouseNameAsked)
	}
	read(t, bg, polar)
	t.Setenv("PATH", path)
	if cf := read(t, bg, polar); cf.HouseNameAsked != "Placidus" {
		t.Errorf("asked %q, want Placidus", cf.HouseNameAsked)
	}
	if cf := read(t, bg, polar); cf.HouseNameAsked != "Placidus" {
		t.Errorf("kept: asked %q, want Placidus", cf.HouseNameAsked)
	}
	if got := heard(); got != "read+0 read+0 read+0 again+0" {
		t.Errorf("reads heard %q, want %q", got, "read+0 read+0 read+0 again+0")
	}
}

// ForgetChartReads empties the run's answers.
func TestForgottenReadsAreReadAgain(t *testing.T) {
	heard := memoOn(t)
	b := kepler(t)
	read(t, context.Background(), b)
	ForgetChartReads()
	read(t, context.Background(), b)
	if got := heard(); got != "read read" {
		t.Errorf("reads heard %q, want %q", got, "read read")
	}
}
