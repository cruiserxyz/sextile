package store

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The seams of recovery that an intent with a trash passes: before the commit
// point it discards, after it it finishes.
var (
	recoveryTrash     = []string{"recovery-start", "recovery-trash-verified", "recovery-trash-renamed", "recovery-trash-moved", "recovery-ops-finished", "recovery-op", "recovery-intent-removed", "recovery-swept", "recovery-synced"}
	recoveryTrashDone = []string{"recovery-start", "recovery-trash-renamed", "recovery-trash-moved", "recovery-ops-finished", "recovery-op", "recovery-intent-removed", "recovery-swept", "recovery-synced"}
	trashCommitted    = []string{"exchanged", "committed", "commit-synced", "trash-verified", "trash-renamed", "trash-moved", "ops-finished", "intent-removed", "finished"}
)

// trashSetup makes a session whose index holds the full test session and one
// more chart that names the copy of anna.as; the pool holds anna.as.
func trashSetup(t *testing.T) (old Session, c CopyEntry) {
	t.Helper()
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	t.Setenv("SEXTILE_TEST_POOL", "anna.as")
	h := openOrFatal(t)
	c = admitOrFatal(t, h, "anna.as")
	old = fullIndexSession()
	mine := old.Slots[0]
	mine.Chart.ID, mine.Chart.Source = "anna", ChartSource{Kind: ChartKindFile, File: c.File}
	mine.Selected, mine.Bodies = true, []string{"Sun", "Moon"}
	old.Slots = append(old.Slots, mine)
	if err := h.Write(old); err != nil {
		t.Fatal(err)
	}
	h.Close()
	return old, c
}

func readIndex(t *testing.T) Session {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(scratchDir(), indexFile))
	if err != nil {
		t.Fatal(err)
	}
	s, err := parseIndex(raw)
	if err != nil {
		t.Fatalf("the index does not read whole: %v", err)
	}
	return s
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

// verifyTrashed checks the whole folder tree against the commit point: the copy
// is in the session or in the trash, never both and never neither.
func verifyTrashed(t *testing.T, label string, old Session, c CopyEntry, committed bool) {
	t.Helper()
	if left, _ := os.ReadDir(filepath.Join(scratchDir(), stagingDir)); len(left) != 0 {
		t.Errorf("%s: .staging/ holds %d entries", label, len(left))
	}
	s := readIndex(t)
	inSession := exists(filepath.Join(scratchDir(), c.File))
	var inTrash []string
	if es, err := os.ReadDir(filepath.Join(scratchDir(), trashDir)); err == nil {
		for _, e := range es {
			inTrash = append(inTrash, e.Name())
		}
	}
	if inSession && len(inTrash) > 0 {
		t.Fatalf("%s: the chart is in the session and in the trash", label)
	}
	if !inSession && len(inTrash) == 0 {
		t.Fatalf("%s: the chart is nowhere", label)
	}
	if committed {
		if inSession || len(s.Copies) != 0 || len(s.Trash) != 1 || len(inTrash) != 1 {
			t.Fatalf("%s: after the commit: in session %v, copies %v, trash %v, files %v", label, inSession, s.Copies, s.Trash, inTrash)
		}
		tr := s.Trash[0]
		b, _ := os.ReadFile(filepath.Join(scratchDir(), trashDir, tr.ID))
		if tr.ID != inTrash[0] || tr.Of != c.File || tr.OriginFile != "anna.as" || tr.OriginSum != c.OriginSum || tr.Sum != SumOf([]byte(poolA)) || string(b) != poolA {
			t.Errorf("%s: trash entry %+v, file %q", label, tr, b)
		}
		if len(s.Slots) != len(old.Slots)-1 {
			t.Fatalf("%s: %d charts, want %d", label, len(s.Slots), len(old.Slots)-1)
		}
	} else {
		b, _ := os.ReadFile(filepath.Join(scratchDir(), c.File))
		if !inSession || len(s.Trash) != 0 || len(s.Copies) != 1 || s.Copies[0] != c || string(b) != poolA {
			t.Fatalf("%s: before the commit: in session %v, copies %v, trash %v, bytes %q", label, inSession, s.Copies, s.Trash, b)
		}
		if len(s.Slots) != len(old.Slots) {
			t.Fatalf("%s: %d charts, want %d", label, len(s.Slots), len(old.Slots))
		}
	}
	for i, sl := range s.Slots {
		o := old.Slots[i]
		if sl.Selected != o.Selected || !slices.Equal(sl.Bodies, o.Bodies) || sl.Chart.Source != o.Chart.Source {
			t.Errorf("%s: chart %d lost its selection, marks or reference", label, i)
		}
	}
	h := openOrFatal(t)
	if err := h.Write(helperNewSession()); err != nil {
		t.Errorf("%s: the next window cannot write: %v", label, err)
	}
	if got := h.Session(); len(got.Copies) != 1-len(s.Trash) || len(got.Trash) != len(s.Trash) {
		t.Errorf("%s: a write changed copies or trash: %+v %+v", label, got.Copies, got.Trash)
	}
	// Opening the chart again makes one copy, whatever happened.
	admitOrFatal(t, h, "anna.as")
	if n := len(h.Session().Copies); n != 1 {
		t.Errorf("%s: %d copies after the chart was opened again", label, n)
	}
	h.Close()
}

func crashTrash(t *testing.T, mode, seam string, recoveries []string) {
	t.Helper()
	crashSyncsOff(t)
	old, c := trashSetup(t)
	killedAt(t, mode, seam)
	for _, rs := range recoveries {
		killedAt(t, "open", rs)
	}
	label := seam + "/" + strings.Join(recoveries, ",")
	openClean(t, label)
	verifyTrashed(t, label, old, c, slices.Contains(trashCommitted, seam))
}

// Acceptance 2 and 8: killed at every seam of the move, the chart is in the
// session or in the trash.
func TestACrashAtEverySeamOfALeaveKeepsTheCopyInTheSessionOrInTheTrash(t *testing.T) {
	for _, seam := range trashSeams {
		t.Run(seam, func(t *testing.T) { crashTrash(t, "leave", seam, nil) })
	}
	for _, seam := range trashSeams[1:] {
		t.Run("explicit/"+seam, func(t *testing.T) { crashTrash(t, "trash", seam, nil) })
	}
}

// Acceptance 2: recovery killed at each of its seams, then again.
func TestACrashAtEverySeamOfRecoveryOfALeaveIsSafeToRepeat(t *testing.T) {
	for _, c := range []struct {
		before string
		rs     []string
	}{{"intent-synced", recoveryDiscards}, {"before-exchange", recoveryDiscards}, {"committed", recoveryTrash}, {"trash-verified", recoveryTrash}, {"trash-renamed", recoveryTrashDone}} {
		for _, r := range c.rs {
			t.Run(c.before+"/"+r, func(t *testing.T) { crashTrash(t, "leave", c.before, []string{r}) })
		}
	}
	t.Run("committed/killed twice", func(t *testing.T) {
		crashTrash(t, "leave", "committed", []string{"recovery-trash-renamed", "recovery-trash-moved"})
	})
}

// A kill before the commit point never takes the chart out of the session: the
// operation's `from` is the live file, and discarding staged files leaves it.
func TestAnUncommittedTrashNeverRemovesTheLiveCopy(t *testing.T) {
	for _, seam := range []string{"intent-written", "intent-synced", "before-exchange"} {
		t.Run(seam, func(t *testing.T) {
			_, c := trashSetup(t)
			killedAt(t, "leave", seam)
			openClean(t, seam)
			if b, _ := os.ReadFile(filepath.Join(scratchDir(), c.File)); string(b) != poolA {
				t.Errorf("the copy holds %q after recovery of an uncommitted trash", b)
			}
		})
	}
}

// A move to the trash over an index changed outside at the exchange: the move
// is made, the outside index kept, and the copy is in the trash, whole.
func TestATrashOverAnOutsideIndexKeepsIt(t *testing.T) {
	needExchange(t)
	_, c := trashSetup(t)
	h := openOrFatal(t)
	outside := "version: 1\nname: scratch\nfloating:\n  selected: true\n"
	txnSeam = func(name string) {
		if name == "before-exchange" {
			os.WriteFile(testIndexPath(), []byte(outside), 0o600)
		}
	}
	t.Cleanup(func() { txnSeam = nil })
	if err := trashAny(h, c.File); err != nil {
		t.Fatalf("trashAny answered %v", err)
	}
	txnSeam = nil
	oneKept(t, outside)
	s := h.Session()
	if len(s.Trash) != 1 {
		t.Fatalf("the trash holds %d, want the copy", len(s.Trash))
	}
	if b, _ := os.ReadFile(filepath.Join(scratchDir(), trashDir, s.Trash[0].ID)); string(b) != poolA {
		t.Errorf("the copy in the trash holds %q", b)
	}
	if _, err := os.Lstat(filepath.Join(scratchDir(), c.File)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the copy is still under its live name: %v", err)
	}
	h.Close()
	openOrFatal(t) // the folder, the index and the trash agree
}

// The seam list is what the code passes, in order.
func TestTrashSeamListsAreWhatTheCodePasses(t *testing.T) {
	_, c := trashSetup(t)
	h := openOrFatal(t)
	var seen []string
	txnSeam = func(n string) {
		if !strings.HasPrefix(n, "recovery-") {
			seen = append(seen, n)
		}
	}
	t.Cleanup(func() { txnSeam = nil })
	if out, err := h.LeaveUnchanged(c.File); err != nil || out != LeftTrashed {
		t.Fatalf("LeaveUnchanged = %v, %v", out, err)
	}
	if !slices.Equal(seen, trashSeams) {
		t.Errorf("a leave passes %v, the list says %v", seen, trashSeams)
	}
}

func recordTrash(t *testing.T) []string {
	t.Helper()
	_, c := trashSetup(t)
	h := openOrFatal(t)
	var log []string
	fsTrace = func(op, p string) { log = append(log, op+" "+p) }
	t.Cleanup(func() { fsTrace = nil })
	if out, err := h.LeaveUnchanged(c.File); err != nil || out != LeftTrashed {
		t.Fatalf("LeaveUnchanged = %v, %v", out, err)
	}
	return log
}

// Acceptance 2, the syncs: every file and every changed folder.
func TestEveryFileAndChangedFolderOfATrashMoveIsSynced(t *testing.T) {
	log := recordTrash(t)
	if bad := assertDurable(log); len(bad) != 0 {
		t.Errorf("not durable: %v\nlog:\n  %s", bad, strings.Join(log, "\n  "))
	}
	// Two staged files (the index and the intent). The chart is never copied.
	if got := countEntries(log, "syncfile "); got != 2 {
		t.Errorf("%d files synced, want 2:\n  %s", got, strings.Join(log, "\n  "))
	}
	if countEntries(log, "mkdir "+trashDir) != 1 {
		t.Errorf("no .trash/ made:\n  %s", strings.Join(log, "\n  "))
	}
	move := slices.Index(log, "rename "+"c_")
	for i, e := range log {
		if strings.HasPrefix(e, "rename c_") && strings.Contains(e, ">"+trashDir+"/t_") {
			move = i
		}
	}
	if move < 0 || move >= len(log) {
		t.Fatalf("the chart is not renamed into the trash:\n  %s", strings.Join(log, "\n  "))
	}
	after := log[move+1:]
	for _, d := range []string{"syncdir .", "syncdir " + trashDir} {
		if !slices.Contains(after, d) {
			t.Errorf("%q does not follow the move:\n  %s", d, strings.Join(log, "\n  "))
		}
	}
	if last := log[len(log)-1]; last != "syncdir "+stagingDir {
		t.Errorf("the last step is %q, want the sync of .staging/", last)
	}
}

// The checker fails on the broken rules of a trash move.
func TestAssertDurableFailsOnEachBrokenRuleOfTrash(t *testing.T) {
	moved := []string{"mkdir .trash", "syncdir .", "rename c_a.as>.trash/t_b", "syncdir .", "syncdir .trash"}
	if bad := assertDurable(moved); len(bad) != 0 {
		t.Fatalf("a good trash move fails: %v", bad)
	}
	for name, log := range map[string][]string{
		"the trash folder is not synced":    {"mkdir .trash", "syncdir .", "rename c_a.as>.trash/t_b", "syncdir ."},
		"the session folder is not synced":  {"mkdir .trash", "syncdir .", "rename c_a.as>.trash/t_b", "syncdir .trash"},
		"a staged file is renamed unsynced": {"create .staging/c-x", "rename .staging/c-x>c_a.as", "syncdir .staging", "syncdir ."},
	} {
		if bad := assertDurable(log); len(bad) == 0 {
			t.Errorf("%s: not found by assertDurable", name)
		}
	}
}

func leaveSetup(t *testing.T) (*SessionHandle, CopyEntry) {
	t.Helper()
	_, c := trashSetup(t)
	return openOrFatal(t), c
}

// Acceptance 8, case 1: an unchanged copy whose pool file is the same goes to
// the trash with its index line.
func TestAnUnchangedCopyWhoseOriginalIsTheSameLeavesToTheTrashWithItsIndexLine(t *testing.T) {
	h, c := leaveSetup(t)
	out, err := h.LeaveUnchanged(c.File)
	if err != nil || out != LeftTrashed {
		t.Fatalf("LeaveUnchanged = %v, %v", out, err)
	}
	s := h.Session()
	if len(s.Copies) != 0 || len(s.Trash) != 1 || s.Trash[0].Of != c.File || s.Trash[0].OriginFile != "anna.as" {
		t.Fatalf("copies %v trash %v", s.Copies, s.Trash)
	}
	for _, sl := range s.Slots {
		if sl.Chart.Source.File == c.File {
			t.Errorf("a slot still names the trashed copy")
		}
	}
	if b, _ := os.ReadFile(filepath.Join(scratchDir(), trashDir, s.Trash[0].ID)); string(b) != poolA {
		t.Errorf("the trash holds %q", b)
	}
	if exists(filepath.Join(scratchDir(), c.File)) {
		t.Errorf("the copy is still in the session")
	}
	if _, ok := h.CopyByFile(c.File); ok {
		t.Errorf("the handle still holds the copy")
	}
	// The next start reads it whole.
	h.Close()
	h2 := openOrFatal(t)
	if len(h2.Session().Trash) != 1 {
		t.Errorf("the next window lost the trash entry")
	}
}

// stays asserts nothing moved: copy line, file, trash and index as they were.
func stays(t *testing.T, h *SessionHandle, c CopyEntry, want LeaveOutcome, wantBytes string) {
	t.Helper()
	before := treeSnapshot(t, scratchDir())
	out, err := h.LeaveUnchanged(c.File)
	if err != nil || out != want {
		t.Fatalf("LeaveUnchanged = %v, %v; want %v", out, err, want)
	}
	if after := treeSnapshot(t, scratchDir()); after != before {
		t.Errorf("a copy that stays changed the folder:\n%s\n---\n%s", before, after)
	}
	if got, ok := h.CopyByFile(c.File); !ok || got.OriginFile != "anna.as" {
		t.Errorf("the copy is not kept with its origin: %+v %v", got, ok)
	}
	if b, _ := os.ReadFile(filepath.Join(scratchDir(), c.File)); string(b) != wantBytes {
		t.Errorf("the copy holds %q", b)
	}
}

// Case 2: a copy changed in the session stays.
func TestACopyChangedInTheSessionStays(t *testing.T) {
	h, c := leaveSetup(t)
	if err := h.Rewrite(c.File, SumOf([]byte(poolA)), []byte(poolB), testCheck); err != nil {
		t.Fatal(err)
	}
	stays(t, h, c, StayedChanged, poolB)
}

// Case 3: a copy whose pool file changed or is gone stays.
func TestACopyWhoseOriginalChangedOrIsGoneStays(t *testing.T) {
	t.Run("changed", func(t *testing.T) {
		h, c := leaveSetup(t)
		writePool(t, "anna.as", poolB)
		stays(t, h, c, StayedPoolChanged, poolA)
	})
	t.Run("gone", func(t *testing.T) {
		h, c := leaveSetup(t)
		if err := os.Rename(filepath.Join(ChartsDir(), "anna.as"), filepath.Join(ChartsDir(), "elsewhere.as")); err != nil {
			t.Fatal(err)
		}
		stays(t, h, c, StayedPoolGone, poolA)
	})
	t.Run("same bytes under another name", func(t *testing.T) {
		h, c := leaveSetup(t)
		writePool(t, "other.as", poolA)
		if err := os.Rename(filepath.Join(ChartsDir(), "anna.as"), filepath.Join(ChartsDir(), "moved.as")); err != nil {
			t.Fatal(err)
		}
		stays(t, h, c, StayedPoolGone, poolA)
	})
}

// A pool file that cannot be read whole counts as gone: the copy stays.
func TestAnUnreadablePoolFileLeavesTheCopyInTheSession(t *testing.T) {
	h, c := leaveSetup(t)
	if err := os.Chmod(filepath.Join(ChartsDir(), "anna.as"), 0); err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() == 0 {
		t.Skip("root reads anything")
	}
	stays(t, h, c, StayedPoolGone, poolA)
}

// The index and the intent grammars round trip the new entry and op and refuse
// a trash op that names a staged file.
func TestTrashEntriesAndIntentRoundTripAndRefuseAnyOther(t *testing.T) {
	in := fullIndexSession()
	in.Copies = []CopyEntry{{File: "c_" + strings.Repeat("a", 32) + ".as", OriginFile: "a b.as", OriginSum: SumOf([]byte("x"))}}
	in.Revisions = []RevisionEntry{{ID: "r_" + strings.Repeat("1", 32), Of: "c_" + strings.Repeat("b", 32) + ".as", Sum: SumOf([]byte("y"))}}
	in.Trash = []TrashEntry{{ID: "t_" + strings.Repeat("2", 32), Of: "c_" + strings.Repeat("b", 32) + ".as", OriginFile: "it's: odd.as", OriginSum: SumOf([]byte("x")), Sum: SumOf([]byte("z"))}}
	got, err := parseIndex([]byte(formatIndex(in)))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Trash, in.Trash) || !slices.Equal(got.Revisions, in.Revisions) {
		t.Errorf("trash %+v revisions %+v", got.Trash, got.Revisions)
	}
	text := formatIndex(in)
	for name, bad := range map[string]string{
		"a short entry":        strings.Replace(text, "    sum: "+in.Trash[0].Sum+"\n", "", 1),
		"a live and a trashed": strings.Replace(text, "c_"+strings.Repeat("a", 32)+".as\n    origin: a b.as", "c_"+strings.Repeat("b", 32)+".as\n    origin: a b.as", 1),
		"a bad id":             strings.Replace(text, "t_"+strings.Repeat("2", 32), "t_zz", 1),
	} {
		if _, err := parseIndex([]byte(bad)); err == nil {
			t.Errorf("%s: read", name)
		}
	}
	op := intentOp{kind: opTrash, from: in.Trash[0].Of, to: trashDir + "/" + in.Trash[0].ID, sum: SumOf([]byte("z")), origin: "6162", osum: SumOf([]byte("x"))}
	idx := intentOp{kind: opReplaceIndex, from: ".staging/i-aa", sum: SumOf([]byte("n")), base: noSum}
	ops, err := parseIntent([]byte(formatIntent([]intentOp{idx, op})))
	if err != nil || len(ops) != 2 || ops[1] != op {
		t.Fatalf("round trip: %+v %v", ops, err)
	}
	staged := op
	staged.from = ".staging/c-aa"
	if _, err := parseIntent([]byte(formatIntent([]intentOp{idx, staged}))); err == nil {
		t.Errorf("a trash op with a staged file was read")
	}
	if _, err := parseIntent([]byte("intent: 1\nop: replace-index from=.staging/i-aa sum=" + idx.sum + " base=none\nop: remove from=c_" + strings.Repeat("a", 32) + ".as\nend\n")); err == nil {
		t.Errorf("op: remove was read")
	}
}

// A refusal changes nothing: a stray or missing trash file, or a link.
func TestOpenRefusesAStrayOrMissingTrashFileOrALink(t *testing.T) {
	setup := func(t *testing.T) string {
		h, c := leaveSetup(t)
		if _, err := h.LeaveUnchanged(c.File); err != nil {
			t.Fatal(err)
		}
		id := h.Session().Trash[0].ID
		h.Close()
		return id
	}
	for name, plant := range map[string]func(t *testing.T, id string){
		"stray": func(t *testing.T, id string) {
			os.WriteFile(filepath.Join(scratchDir(), trashDir, "t_"+strings.Repeat("9", 32)), []byte("x"), 0o600)
		},
		"missing": func(t *testing.T, id string) {
			os.Rename(filepath.Join(scratchDir(), trashDir, id), filepath.Join(scratchDir(), "elsewhere"))
		},
		"link": func(t *testing.T, id string) {
			os.Rename(filepath.Join(scratchDir(), trashDir, id), filepath.Join(scratchDir(), trashDir, id+"x"))
			os.Symlink(id+"x", filepath.Join(scratchDir(), trashDir, id))
		},
	} {
		t.Run(name, func(t *testing.T) {
			id := setup(t)
			plant(t, id)
			before := treeSnapshot(t, scratchDir())
			h, err := OpenScratch(ChartsDir())
			if err == nil {
				h.Close()
				t.Fatal("the session opened")
			}
			if after := treeSnapshot(t, scratchDir()); after != before {
				t.Errorf("a refused start changed the folder")
			}
		})
	}
}

// An intent that disagrees with the index is refused, never guessed at.
func TestAnIntentThatDisagreesWithTheIndexIsRefusedForTrash(t *testing.T) {
	good := func(t *testing.T) (*SessionHandle, intentOp) {
		h, c := leaveSetup(t)
		if _, err := h.LeaveUnchanged(c.File); err != nil {
			t.Fatal(err)
		}
		tr := h.Session().Trash[0]
		return h, intentOp{kind: opTrash, from: c.File, to: trashDir + "/" + tr.ID, sum: tr.Sum, origin: "616e6e612e6173", osum: tr.OriginSum}
	}
	h, op := good(t)
	if err := verifyTrash(h.Session(), op); err != nil {
		t.Fatalf("the true intent is refused: %v", err)
	}
	for name, mut := range map[string]func(o *intentOp){
		"another checksum": func(o *intentOp) { o.sum = SumOf([]byte("other")) },
		"another origin":   func(o *intentOp) { o.origin = "6f74686572" },
		"another osum":     func(o *intentOp) { o.osum = SumOf([]byte("other")) },
		"another id":       func(o *intentOp) { o.to = trashDir + "/t_" + strings.Repeat("0", 32) },
		"another file":     func(o *intentOp) { o.from = "c_" + strings.Repeat("0", 32) + ".as" },
	} {
		bad := op
		mut(&bad)
		if err := verifyTrash(h.Session(), bad); !errors.Is(err, errRecovery) {
			t.Errorf("%s: %v", name, err)
		}
	}
	s := h.Session()
	s.Copies = append(s.Copies, CopyEntry{File: op.from, OriginFile: "anna.as", OriginSum: op.osum})
	if err := verifyTrash(s, op); !errors.Is(err, errRecovery) {
		t.Errorf("a still-listed copy: %v", err)
	}
}

// The revisions of a copy that left stay, and still name its old identity.
func TestARevisionOfATrashedCopyStillStandsAndReads(t *testing.T) {
	h, c := leaveSetup(t)
	writePool(t, "anna.as", poolB)
	ch := h.PoolChanges()[0]
	if err := h.Refresh([]PoolVersion{{File: "anna.as", Bytes: ch.Pool.Bytes, Sum: ch.Pool.Sum}}, testCheck); err != nil {
		t.Fatal(err)
	}
	if out, err := h.LeaveUnchanged(c.File); err != nil || out != LeftTrashed {
		t.Fatalf("LeaveUnchanged = %v, %v", out, err)
	}
	h.Close()
	h2 := openOrFatal(t)
	s := h2.Session()
	if len(s.Revisions) != 1 || s.Revisions[0].Of != c.File || len(s.Trash) != 1 || s.Trash[0].Of != c.File {
		t.Fatalf("revisions %+v trash %+v", s.Revisions, s.Trash)
	}
}

// Step 3 writes nothing into the pool: not a leave, not the explicit move.
func TestThePoolIsNotWrittenByAnyStepThreePath(t *testing.T) {
	h, c := leaveSetup(t)
	before := poolSnapshot(t)
	if _, err := h.LeaveUnchanged(c.File); err != nil {
		t.Fatal(err)
	}
	c2 := admitOrFatal(t, h, "anna.as")
	if err := trashAny(h, c2.File); err != nil {
		t.Fatal(err)
	}
	if after := poolSnapshot(t); after != before {
		t.Errorf("the pool changed:\n%s\n---\n%s", before, after)
	}
}

// Acceptance 3: a second window cannot trash anything of a held session.
func TestASecondWindowCannotTrashAnythingOfAHeldSession(t *testing.T) {
	_, _ = trashSetup(t)
	cmd := helperCommand("holdadmit", "")
	in, _ := cmd.StdinPipe()
	outp, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { in.Close(); cmd.Wait() })
	buf := make([]byte, 5)
	if n, _ := outp.Read(buf); string(buf[:n]) != "held\n" {
		t.Fatalf("the first window said %q", buf[:n])
	}
	before := treeSnapshot(t, scratchDir())
	if out, _, code := runHelper(t, "leave", ""); code == 0 || !strings.HasPrefix(out, "refused") {
		t.Errorf("the second window said %q, exit %d", out, code)
	}
	if after := treeSnapshot(t, scratchDir()); after != before {
		t.Errorf("the second window changed the held session")
	}
}

// The explicit move takes a changed copy too, and a reopening takes a new copy
// from the pool.
func TestTheExplicitMoveTakesAChangedCopyAndReopeningTakesANewOne(t *testing.T) {
	h, c := leaveSetup(t)
	if err := h.Rewrite(c.File, SumOf([]byte(poolA)), []byte(poolB), testCheck); err != nil {
		t.Fatal(err)
	}
	if err := trashAny(h, c.File); err != nil {
		t.Fatal(err)
	}
	tr := h.Session().Trash[0]
	if tr.Sum != SumOf([]byte(poolB)) || tr.OriginSum != SumOf([]byte(poolA)) {
		t.Errorf("trash entry %+v", tr)
	}
	n := admitOrFatal(t, h, "anna.as")
	if n.File == c.File || readCopy(t, n) != poolA {
		t.Errorf("reopening gave %+v holding %q", n, readCopy(t, n))
	}
}

// Opening a chart whose copy stayed takes that copy and makes no second one.
func TestReopeningAChartWhoseCopyStayedTakesThatCopy(t *testing.T) {
	h, c := leaveSetup(t)
	if err := h.Rewrite(c.File, SumOf([]byte(poolA)), []byte(poolB), testCheck); err != nil {
		t.Fatal(err)
	}
	if out, _ := h.LeaveUnchanged(c.File); out != StayedChanged {
		t.Fatalf("outcome %v", out)
	}
	if got := admitOrFatal(t, h, "anna.as"); got.File != c.File || len(h.Session().Copies) != 1 {
		t.Errorf("a second copy was made: %+v", h.Session().Copies)
	}
}

// A trashed copy's file keeps the mode of the move (0600) and is never opened
// for writing.
func TestATrashedChartIsAPlainFileOfMode0600(t *testing.T) {
	h, c := leaveSetup(t)
	if _, err := h.LeaveUnchanged(c.File); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(filepath.Join(scratchDir(), trashDir, h.Session().Trash[0].ID))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("trash file: %v %v", fi, err)
	}
	if fi, _ := os.Stat(filepath.Join(scratchDir(), trashDir)); fi.Mode().Perm() != 0o700 {
		t.Errorf(".trash/ mode %v", fi.Mode())
	}
}

// Acceptance 7: the manual route back for a chart in the trash. The commands
// are the ones docs/REFERENCE.md prints, run as they stand with the two names
// filled in, while Sextile is closed.
func TestAManualRouteBringsATrashedChartBack(t *testing.T) {
	home := t.TempDir()
	sessionSandbox(t)
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	writePool(t, "anna.as", poolA)
	h := openOrFatal(t)
	c := admitOrFatal(t, h, "anna.as")
	if err := h.Rewrite(c.File, SumOf([]byte(poolA)), []byte(poolB), testCheck); err != nil {
		t.Fatal(err)
	}
	if err := trashAny(h, c.File); err != nil {
		t.Fatal(err)
	}
	tr := h.Session().Trash[0]
	h.Close()

	page, err := os.ReadFile("../../docs/REFERENCE.md")
	if err != nil {
		t.Fatal(err)
	}
	_, after, ok := strings.Cut(string(page), "**A chart in the session's trash.**")
	if !ok {
		t.Fatal("the reference page has no paragraph about a chart in the trash")
	}
	_, block, ok := strings.Cut(after, "```\n")
	if !ok {
		t.Fatal("the paragraph has no commands")
	}
	block, _, _ = strings.Cut(block, "```")
	newFile := filepath.Join(ChartsDir(), "brought-back.as")
	if exists(newFile) {
		t.Fatal("the new name exists already")
	}
	block = strings.NewReplacer("<id>", tr.ID, "<new file>", newFile).Replace(block)
	if strings.Contains(block, "<") {
		t.Fatalf("the commands hold a name this test does not fill in:\n%s", block)
	}
	out, err := exec.Command("sh", "-ec", block).CombinedOutput()
	if err != nil {
		t.Fatalf("the commands failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), tr.ID) || !strings.Contains(string(out), "anna.as") || !strings.Contains(string(out), "brought-back.as") {
		t.Errorf("the output does not show the chart, its origin and the new file:\n%s", out)
	}
	if b, _ := os.ReadFile(newFile); string(b) != poolB {
		t.Errorf("the new file holds %q", b)
	}
	// Sextile opens the chart like any other from the charts folder.
	h2 := openOrFatal(t)
	got := admitOrFatal(t, h2, "brought-back.as")
	if readCopy(t, got) != poolB {
		t.Errorf("the copy of the brought-back chart holds %q", readCopy(t, got))
	}
}

// A copy changed after the unchanged check, while the pool is read, stays: the
// rule is checked again inside the transaction.
func TestACopyChangedBetweenTheCheckAndTheMoveStays(t *testing.T) {
	h, c := leaveSetup(t)
	txnSeam = func(name string) {
		if name == "trash-checked" {
			if err := os.WriteFile(filepath.Join(scratchDir(), c.File), []byte(poolB), 0o600); err != nil {
				t.Error(err)
			}
		}
	}
	t.Cleanup(func() { txnSeam = nil })
	out, err := h.LeaveUnchanged(c.File)
	if err != nil || out != StayedChanged {
		t.Fatalf("LeaveUnchanged = %v, %v; want StayedChanged", out, err)
	}
	if s := h.Session(); len(s.Trash) != 0 || len(s.Copies) != 1 {
		t.Errorf("the changed copy moved: copies %v trash %v", s.Copies, s.Trash)
	}
	if b, _ := os.ReadFile(filepath.Join(scratchDir(), c.File)); string(b) != poolB {
		t.Errorf("the copy holds %q", b)
	}
}

// A .trash folder that was widened is narrowed to 0700 when the session opens.
func TestOpeningNarrowsAWidenedTrashFolder(t *testing.T) {
	h, c := leaveSetup(t)
	if _, err := h.LeaveUnchanged(c.File); err != nil {
		t.Fatal(err)
	}
	h.Close()
	dir := filepath.Join(scratchDir(), trashDir)
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	openOrFatal(t)
	if fi, err := os.Stat(dir); err != nil || fi.Mode().Perm() != 0o700 {
		t.Errorf(".trash/ after open: %v %v", fi, err)
	}
}

// trashAny moves a copy to the trash whatever its state, under the handle's lock
// as LeaveUnchanged takes it: the explicit move that no key reaches.
func trashAny(h *SessionHandle, file string) error {
	if err := h.usable(); err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.settle(); err != nil {
		return err
	}
	return h.trashLocked(file, "")
}
