package screen

import (
	"context"
	"crypto/sha256"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/testenv"
)

// A rename has Astrolog read its chart's record twice: before and after the
// write ("chart-file-reads", decisions 0126 and 0122: the old screen read the
// file more often, for nothing the screen shows). The copy as written is the
// record after the write, byte for byte, and is answered from that read
// (astrolog.ResolveChartBytes reads a record once a run): it is checked, not
// left out. The report of the renamed chart is asked again, naming the new
// title, for every report prints the chart's name.
func TestARenameReadsItsRecordTwiceAndItsReportNamesTheNewTitle(t *testing.T) {
	real, err := exec.LookPath("astrolog")
	if err != nil {
		t.Skip("no astrolog on PATH")
	}
	d, _ := removeScreen(t, annaPlain)
	d.cursorOn("Anna")
	if c := d.m.st.Surfaces()[surfaceReport].Content; c.Kind != state.Landed || d.m.reportAsked.label.Name != "Anna" {
		t.Fatalf("fixture: Anna's report is not in (%v, %q)", c.Kind, d.m.reportAsked.label.Name)
	}
	dir := testenv.Dir(t)
	count := filepath.Join(dir, "calls")
	wrapper := "#!/bin/sh\necho \"$*\" >> " + count + "\nexec " + real + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "astrolog"), []byte(wrapper), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	var again atomic.Int32
	astrolog.ChartReadHeard = func(_ [sha256.Size]byte, a, _ bool) {
		if a {
			again.Add(1)
		}
	}
	t.Cleanup(func() { astrolog.ChartReadHeard = nil })
	slot := d.m.cursorSlot()
	c := store.NamedChart{ID: slot.Chart.ID, Name: slot.Chart.Name, Source: store.ChartSource{Kind: store.ChartKindFile, File: annaPlain.file}}
	r, err := question.RetitleCopy(context.Background(), d.m.opt.Session, c, "Zed One", "Somewhere")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(count)
	if reads := strings.Count(string(data), "/sextile-chartfile-"); reads != 2 {
		t.Errorf("%s: the rename had Astrolog read its chart's record %d times, want 2", "chart-file-reads", reads)
	}
	if n := again.Load(); n != 1 {
		t.Errorf("the copy as written was answered from an earlier read %d times, want once", n)
	}
	d.m = d.m.renamed(r, d.m.sit.ID())
	d.settle()
	if q := d.m.reportAsked; q.label.Name != "Zed One" || d.m.st.Surfaces()[surfaceReport].Content.Kind != state.Landed {
		t.Errorf("the report shown after the rename names %q (%v)", q.label.Name, d.m.st.Surfaces()[surfaceReport].Content.Kind)
	}
}
