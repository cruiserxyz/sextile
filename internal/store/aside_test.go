package store

import (
	"os"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"
	"time"
)

// A copy the index names that is gone from the folder sets its chart aside,
// under the charts-folder file it was taken from, and the session opens: the
// chart is not shown, the open says it, and every later write keeps it.
func TestAGoneCopySetsItsChartAsideAndTheSessionOpens(t *testing.T) {
	old, c := trashSetup(t)
	twice := old.Slots[len(old.Slots)-1]
	twice.Chart.When = twice.Chart.When.Add(2 * time.Hour)
	twice.Selected = false
	h0 := openOrFatal(t)
	old.Slots = append(old.Slots, twice)
	if err := h0.Write(old); err != nil {
		t.Fatal(err)
	}
	h0.Close()
	if err := os.Remove(filepath.Join(scratchDir(), c.File)); err != nil {
		t.Fatal(err)
	}
	h, err := OpenExisting(ChartsDir(), ScratchIdentity)
	if err != nil {
		t.Fatalf("a session whose copy is gone did not open: %v", err)
	}
	s := h.Session()
	want := old.Slots[len(old.Slots)-2]
	if len(s.Slots) != len(old.Slots)-2 {
		t.Errorf("%d charts came back, want %d", len(s.Slots), len(old.Slots)-2)
	}
	for i, slot := range s.Slots {
		if slot.Chart.ID != old.Slots[i].Chart.ID {
			t.Errorf("chart %d came back as %q, want %q", i, slot.Chart.ID, old.Slots[i].Chart.ID)
		}
	}
	if _, held := h.CopyByFile(c.File); held {
		t.Error("the gone copy is still listed")
	}
	at := h.SetAsideAtOpen()
	if len(at) != 2 || at[0].Chart.Source.File != "anna.as" || !at[0].Selected || !reflect.DeepEqual(at[0].Bodies, want.Bodies) ||
		!at[0].Chart.When.Equal(want.Chart.When) || !at[1].Chart.When.Equal(twice.Chart.When) || at[1].Selected {
		t.Fatalf("set aside at open = %+v", at)
	}
	if len(s.Aside) != 2 || s.Aside[0].Chart.Source.File != "anna.as" {
		t.Fatalf("aside = %+v", s.Aside)
	}
	if err := h.Write(s); err != nil {
		t.Fatal(err)
	}
	h.Close()
	got := readIndex(t)
	if len(got.Aside) != 2 || got.Aside[0].Chart.Source.File != "anna.as" || !got.Aside[1].Chart.When.Equal(twice.Chart.When) || len(got.Copies) != 0 {
		t.Errorf("written: aside %+v, copies %+v", got.Aside, got.Copies)
	}
	h2 := openOrFatal(t)
	if len(h2.SetAsideAtOpen()) != 0 {
		t.Error("a reopen set the chart aside again")
	}
	if len(h2.Session().Aside) != 2 {
		t.Errorf("the reopen lost the chart set aside: %+v", h2.Session().Aside)
	}
}

// Only a gone copy degrades: one with earlier versions kept is refused, as is
// every other fault the folder check finds (TestOpenRefusesAStrayOrMissingChartFile).
func TestAGoneCopyWithEarlierVersionsIsRefused(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	h := openOrFatal(t)
	c := admitOrFatal(t, h, "anna.as")
	if err := h.Rewrite(c.File, SumOf([]byte(poolA)), []byte(poolB), testCheck); err != nil {
		t.Fatal(err)
	}
	h.Close()
	if err := os.Remove(filepath.Join(scratchDir(), c.File)); err != nil {
		t.Fatal(err)
	}
	if k := openKind(t); k != OpenIndex {
		t.Errorf("kind = %v, want OpenIndex", k)
	}
}

// A chart the screen puts aside is written by the next write, whatever that
// write is handed, and stays through later writes and a reopen.
func TestAChartPutAsideIsWrittenAndKept(t *testing.T) {
	old, _ := trashSetup(t)
	h := openOrFatal(t)
	s := h.Session()
	gone := s.Slots[0]
	if err := h.PutAside(gone); err != nil {
		t.Fatal(err)
	}
	if err := h.PutAside(SessionSlot{}); err == nil {
		t.Error("an empty chart entry was put aside")
	}
	if err := h.PutAside(SessionSlot{Usable: true}); err == nil {
		t.Error("a chart entry that cannot be read back was put aside")
	}
	s.Slots = s.Slots[1:]
	s.Aside = nil
	if err := h.Write(s); err != nil {
		t.Fatal(err)
	}
	s.Slots = s.Slots[1:] // a chart removed later never touches the record
	if err := h.Write(s); err != nil {
		t.Fatal(err)
	}
	h.Close()
	got := readIndex(t)
	if len(got.Aside) != 1 || got.Aside[0].Chart.ID != old.Slots[0].Chart.ID {
		t.Errorf("aside = %+v", got.Aside)
	}
}

// The same chart opened again (the same file, or a copy taken from it, at the
// same moment) clears its record; another moment of it does not.
func TestReopeningTheSameChartClearsItsRecord(t *testing.T) {
	old, c := trashSetup(t)
	if err := os.Remove(filepath.Join(scratchDir(), c.File)); err != nil {
		t.Fatal(err)
	}
	h := openOrFatal(t)
	s := h.Session()
	again := old.Slots[len(old.Slots)-1]
	other := again
	other.Chart.When = other.Chart.When.Add(time.Hour)
	other.Chart.Source.File = "anna.as"
	s.Slots = append(s.Slots, other)
	if err := h.Write(s); err != nil {
		t.Fatal(err)
	}
	if len(h.Session().Aside) != 1 {
		t.Fatalf("another moment of the chart cleared its record")
	}
	writePool(t, "anna.as", poolA)
	cp := admitOrFatal(t, h, "anna.as")
	again.Chart.Source.File = cp.File
	s = h.Session()
	s.Slots = append(s.Slots, again)
	if err := h.Write(s); err != nil {
		t.Fatal(err)
	}
	if a := h.Session().Aside; len(a) != 0 {
		t.Errorf("the chart open again is still set aside: %+v", a)
	}
}

// A chart already set aside whose copy then goes is named by the
// charts-folder file too, like one set aside at this open.
func TestAnAsideRecordWhoseCopyGoesNamesItsChartsFolderFile(t *testing.T) {
	c, _ := asideSetup(t)
	if err := os.Remove(filepath.Join(scratchDir(), c.File)); err != nil {
		t.Fatal(err)
	}
	h := openOrFatal(t)
	a := h.Session().Aside
	if len(a) != 1 || a[0].Chart.Source.File != c.OriginFile {
		t.Errorf("aside = %+v, want it named %s", a, c.OriginFile)
	}
}

// A chart put aside after a write that got past its commit and could not
// finish stays aside when the next write finishes that one first.
func TestAChartPutAsideSurvivesTheFinishOfAnEarlierWrite(t *testing.T) {
	trashSetup(t)
	h := openOrFatal(t)
	s := h.Session()
	gone := s.Slots[0]
	armed, failedOnce, flush := false, false, false
	prevSync := syncFolderFile
	txnSeam = func(n string) {
		switch n {
		case "committed":
			armed = true // the first flush after the commit fails: recovery runs
		case "recovery-swept":
			flush = armed // and recovery's last flush fails too
		}
	}
	syncFolderFile = func(d *os.File) error {
		if armed && !failedOnce {
			failedOnce = true
			return syscall.EIO
		}
		if flush {
			flush = false
			return syscall.EIO
		}
		return d.Sync()
	}
	t.Cleanup(func() { txnSeam = nil; syncFolderFile = prevSync })
	s.FloatingBodies = []string{"Venus"}
	if err := h.Write(s); err == nil {
		t.Fatal("the write reported no failure after its commit")
	}
	txnSeam, syncFolderFile = nil, prevSync
	if err := h.PutAside(gone); err != nil {
		t.Fatal(err)
	}
	s.Slots = s.Slots[1:] // the earlier write still had it among the charts
	if err := h.Write(s); err != nil {
		t.Fatal(err)
	}
	if u := h.Unseen(); len(u) != 0 {
		t.Errorf("the window's own earlier write was kept as another's: %v", u)
	}
	h.Close()
	if got := readIndex(t); len(got.Aside) != 1 || got.Aside[0].Chart.ID != gone.Chart.ID {
		t.Errorf("aside = %+v, want the chart put aside", got.Aside)
	}
}

// A chart put aside after its copy went to the session's trash is named by
// the charts-folder file the copy was taken from.
func TestAChartPutAsideAfterItsCopyWasTrashedNamesItsChartsFolderFile(t *testing.T) {
	_, c := trashSetup(t)
	h := openOrFatal(t)
	s := h.Session()
	gone := s.Slots[len(s.Slots)-1]
	s.Slots = s.Slots[:len(s.Slots)-1]
	if err := h.Write(s); err != nil {
		t.Fatal(err)
	}
	if out, err := h.LeaveUnchanged(c.File); err != nil || out != LeftTrashed {
		t.Fatalf("LeaveUnchanged = %v, %v", out, err)
	}
	if err := h.PutAside(gone); err != nil {
		t.Fatal(err)
	}
	if err := h.Write(h.Session()); err != nil {
		t.Fatal(err)
	}
	if a := h.Session().Aside; len(a) != 1 || a[0].Chart.Source.File != c.OriginFile {
		t.Errorf("aside = %+v, want it named %s", a, c.OriginFile)
	}
}

// A chart on screen clears one record of itself, never another's, and only
// once it is open through a copy: a chart still waiting for its copy clears
// nothing, through any number of writes.
func TestAChartOpenClearsOneRecordOfItsOwnName(t *testing.T) {
	broken := SessionChart{ID: "broken", Name: "Broken", When: time.Date(1995, 9, 23, 16, 0, 0, 0, time.UTC),
		Source: ChartSource{Kind: ChartKindFile, File: "broken.as"}}
	rec := SessionSlot{Chart: broken, Usable: true, Selected: true, Bodies: []string{"Sun"}}
	copied := broken
	copied.Source.File = "c_1.as"
	copies := []CopyEntry{{File: "c_1.as", OriginFile: "broken.as"}}
	twin := copied
	twin.Name = "Broken twin"

	waiting := Session{Slots: []SessionSlot{{Chart: broken, Usable: true}}}
	if got := asideAfter(asideAfter([]SessionSlot{rec, rec}, waiting), waiting); len(got) != 2 {
		t.Errorf("a chart waiting for its copy cleared %d records", 2-len(got))
	}
	if got := asideAfter([]SessionSlot{rec}, Session{Copies: copies, Slots: []SessionSlot{{Chart: twin, Usable: true}}}); len(got) != 1 {
		t.Errorf("a twin of another name on screen cleared the record: %+v", got)
	}
	if got := asideAfter([]SessionSlot{rec, rec}, Session{Copies: copies, Slots: []SessionSlot{{Chart: copied, Usable: true}}}); len(got) != 1 {
		t.Errorf("one chart open cleared %d of two records, want one", 2-len(got))
	}
}
