package store

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The seams of recovery that an intent with a publish or a swap passes, by what
// recovery finds: before the commit point it discards, after it it finishes.
var (
	recoveryDiscards = []string{"recovery-start", "recovery-op", "recovery-intent-removed", "recovery-swept", "recovery-synced"}
	// What recovery passes depends on how far the writer got: a publish still to
	// do passes its verification, one already done does not.
	recoveryPublish     = []string{"recovery-start", "recovery-publish-verified", "recovery-published", "recovery-ops-finished", "recovery-op", "recovery-intent-removed", "recovery-swept", "recovery-synced"}
	recoveryPublishDone = []string{"recovery-start", "recovery-published", "recovery-ops-finished", "recovery-op", "recovery-intent-removed", "recovery-swept", "recovery-synced"}
	recoverySwap        = []string{"recovery-start", "recovery-swap-verified", "recovery-swapped", "recovery-revision-renamed", "recovery-revision-moved", "recovery-ops-finished", "recovery-op", "recovery-intent-removed", "recovery-swept", "recovery-synced"}
	recoverySwapped     = []string{"recovery-start", "recovery-swapped", "recovery-revision-renamed", "recovery-revision-moved", "recovery-ops-finished", "recovery-op", "recovery-intent-removed", "recovery-swept", "recovery-synced"}
	recoveryRenamed     = []string{"recovery-start", "recovery-swapped", "recovery-revision-moved", "recovery-ops-finished", "recovery-op", "recovery-intent-removed", "recovery-swept", "recovery-synced"}
)

// admitCommitted are the seams from which a copy stands.
var admitCommitted = []string{"exchanged", "committed", "commit-synced", "publish-verified", "published", "ops-finished", "intent-removed", "finished"}

// refreshCommitted are the seams from which the new version stands.
var refreshCommitted = []string{"exchanged", "committed", "commit-synced", "swap-verified", "swapped", "revision-renamed", "revision-moved", "ops-finished", "intent-removed", "finished"}

// crashSetup makes the session of a crash test: scratch holds an index with
// charts, selection and marks, and the pool holds anna.as. For a refresh the
// copy is taken first and the pool then holds the second version.
func crashSetup(t *testing.T, refresh bool) (old Session, first CopyEntry) {
	t.Helper()
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	t.Setenv("SEXTILE_TEST_POOL", "anna.as")
	h := openOrFatal(t)
	old = fullIndexSession()
	if err := h.Write(old); err != nil {
		t.Fatal(err)
	}
	if refresh {
		first = admitOrFatal(t, h, "anna.as")
		writePool(t, "anna.as", poolB)
	}
	h.Close()
	return old, first
}

// verifyCrashed opens the session in this process and checks the whole folder
// tree against the commit point (acceptance 2).
func verifyCrashed(t *testing.T, label string, old Session, first CopyEntry, refresh, committed bool) {
	t.Helper()
	entries, err := os.ReadDir(scratchDir())
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, e := range entries {
		files = append(files, e.Name())
	}
	if left, _ := os.ReadDir(filepath.Join(scratchDir(), stagingDir)); len(left) != 0 {
		t.Errorf("%s: .staging/ holds %d entries", label, len(left))
	}
	raw, err := os.ReadFile(filepath.Join(scratchDir(), indexFile))
	if err != nil {
		t.Fatal(err)
	}
	s, err := parseIndex(raw)
	if err != nil {
		t.Fatalf("%s: the index does not read whole: %v", label, err)
	}
	if len(s.Slots) != len(old.Slots) {
		t.Fatalf("%s: %d charts, want %d", label, len(s.Slots), len(old.Slots))
	}
	for i := range s.Slots {
		if s.Slots[i].Selected != old.Slots[i].Selected || !slices.Equal(s.Slots[i].Bodies, old.Slots[i].Bodies) || s.Slots[i].Chart.Source != old.Slots[i].Chart.Source {
			t.Errorf("%s: chart %d lost its selection, marks or reference", label, i)
		}
	}
	chartFiles := 0
	for _, f := range files {
		if copyFilePattern.MatchString(f) {
			chartFiles++
		} else if f != indexFile && f != stagingDir && f != revisionsDir {
			t.Errorf("%s: the folder holds %q", label, f)
		}
	}
	wantCopies := 1
	if !refresh && !committed {
		wantCopies = 0
	}
	if len(s.Copies) != wantCopies || chartFiles != wantCopies {
		t.Fatalf("%s: %d copies in the index and %d chart files, want %d", label, len(s.Copies), chartFiles, wantCopies)
	}
	if wantCopies == 0 {
		return
	}
	c := s.Copies[0]
	got, _ := os.ReadFile(filepath.Join(scratchDir(), c.File))
	switch {
	case !refresh:
		if string(got) != poolA || c.OriginFile != "anna.as" || c.OriginSum != SumOf([]byte(poolA)) {
			t.Errorf("%s: copy %q, origin %+v", label, got, c)
		}
	case committed:
		if c.File != first.File || string(got) != poolB || c.OriginSum != SumOf([]byte(poolB)) {
			t.Errorf("%s: after the commit the copy holds %q, origin %+v", label, got, c)
		}
		if len(s.Revisions) != 1 || s.Revisions[0].Of != first.File || s.Revisions[0].Sum != SumOf([]byte(poolA)) {
			t.Fatalf("%s: revisions %+v", label, s.Revisions)
		}
		rp := filepath.Join(scratchDir(), revisionsDir, s.Revisions[0].ID)
		rb, err := os.ReadFile(rp)
		fi, _ := os.Stat(rp)
		if err != nil || string(rb) != poolA || fi.Mode().Perm() != 0o400 {
			t.Errorf("%s: the old version is %q (%v), mode %v", label, rb, err, fi)
		}
	default:
		if c != first || string(got) != poolA || len(s.Revisions) != 0 {
			t.Errorf("%s: before the commit the copy must be as it was: %q %+v %+v", label, got, c, s.Revisions)
		}
		if es, _ := os.ReadDir(filepath.Join(scratchDir(), revisionsDir)); len(es) != 0 {
			t.Errorf("%s: .revisions/ holds %d entries before the commit", label, len(es))
		}
	}
	// The next window can open, and write.
	h := openOrFatal(t)
	if err := h.Write(helperNewSession()); err != nil {
		t.Errorf("%s: the next window cannot write: %v", label, err)
	}
	if len(h.Session().Copies) != wantCopies {
		t.Errorf("%s: a write dropped a copy", label)
	}
	// Opening the chart again never makes a second one.
	if !refresh {
		admitOrFatal(t, h, "anna.as")
		if n := len(h.Session().Copies); n != 1 {
			t.Errorf("%s: %d copies after the chart was opened again", label, n)
		}
	}
	h.Close()
}

func killedAt(t *testing.T, mode, seam string) {
	t.Helper()
	if out, killed, code := runHelper(t, mode, seam); !killed {
		t.Fatalf("%s was not killed at %s (exit %d, said %q): the seam is never reached", mode, seam, code, out)
	}
}

func openClean(t *testing.T, label string) {
	t.Helper()
	if out, killed, code := runHelper(t, "open", ""); killed || code != 0 || !strings.HasPrefix(out, "opened\n") {
		t.Fatalf("%s: a fresh process could not open: killed %v exit %d said %q", label, killed, code, out)
	}
}

func crashCopy(t *testing.T, refresh bool, seam string, recoveries []string) {
	mode, committedSeams := "admit", admitCommitted
	if refresh {
		mode, committedSeams = "refresh", refreshCommitted
	}
	crashSyncsOff(t)
	old, first := crashSetup(t, refresh)
	killedAt(t, mode, seam)
	for _, rs := range recoveries {
		killedAt(t, "open", rs)
	}
	label := seam + "/" + strings.Join(recoveries, ",")
	openClean(t, label)
	verifyCrashed(t, label, old, first, refresh, slices.Contains(committedSeams, seam))
}

// Acceptance 2: a copy killed at every seam is whole or not there.
func TestACrashAtEverySeamOfAdmitLeavesTheCopyWholeOrNotThere(t *testing.T) {
	for _, seam := range admitSeams {
		t.Run(seam, func(t *testing.T) { crashCopy(t, false, seam, nil) })
	}
}

// Acceptance 2: and a refresh.
func TestACrashAtEverySeamOfRefreshKeepsTheOldVersionAndTheNew(t *testing.T) {
	for _, seam := range refreshSeams {
		t.Run(seam, func(t *testing.T) { crashCopy(t, true, seam, nil) })
	}
}

// Acceptance 2: recovery itself killed at each of its seams, after a crash on
// each side of the commit point and in the middle of finishing.
func TestACrashAtEverySeamOfRecoveryOfACopyIsSafeToRepeat(t *testing.T) {
	for _, c := range []struct {
		before string
		rs     []string
	}{{"intent-synced", recoveryDiscards}, {"committed", recoveryPublish}, {"publish-verified", recoveryPublish}, {"published", recoveryPublishDone}} {
		for _, r := range c.rs {
			t.Run("admit/"+c.before+"/"+r, func(t *testing.T) { crashCopy(t, false, c.before, []string{r}) })
		}
	}
	for _, c := range []struct {
		before string
		rs     []string
	}{{"intent-synced", recoveryDiscards}, {"committed", recoverySwap}, {"swap-verified", recoverySwap}, {"swapped", recoverySwapped}, {"revision-renamed", recoveryRenamed}, {"revision-moved", recoveryRenamed}} {
		for _, r := range c.rs {
			t.Run("refresh/"+c.before+"/"+r, func(t *testing.T) { crashCopy(t, true, c.before, []string{r}) })
		}
	}
	// Recovery killed twice in a row, in the middle of its two halves.
	t.Run("refresh/committed/swapped then revision-moved", func(t *testing.T) {
		crashCopy(t, true, "committed", []string{"recovery-swapped", "recovery-revision-moved"})
	})
}

// The seam lists are what the code passes.
func TestCopySeamListsAreWhatTheCodePasses(t *testing.T) {
	passes := func(t *testing.T, refresh bool) []string {
		crashSetup(t, refresh)
		h := openOrFatal(t)
		var seen []string
		txnSeam = func(n string) {
			if !strings.HasPrefix(n, "recovery-") {
				seen = append(seen, n)
			}
		}
		t.Cleanup(func() { txnSeam = nil })
		if refresh {
			r, _ := ReadPoolStable(ChartsDir(), "anna.as")
			if err := h.Refresh([]PoolVersion{{File: "anna.as", Bytes: r.Bytes, Sum: r.Sum}}, testCheck); err != nil {
				t.Fatal(err)
			}
		} else {
			admitOrFatal(t, h, "anna.as")
		}
		return seen
	}
	if got := passes(t, false); !slices.Equal(got, admitSeams) {
		t.Errorf("a copy passes %v, the list says %v", got, admitSeams)
	}
	if got := passes(t, true); !slices.Equal(got, refreshSeams) {
		t.Errorf("a refresh passes %v, the list says %v", got, refreshSeams)
	}
}

// ---- the syncs are counted ------------------------------------------------

func recordCopy(t *testing.T, refresh bool) []string {
	t.Helper()
	crashSetup(t, refresh)
	h := openOrFatal(t)
	var log []string
	fsTrace = func(op, p string) { log = append(log, op+" "+p) }
	t.Cleanup(func() { fsTrace = nil })
	if refresh {
		r, _ := ReadPoolStable(ChartsDir(), "anna.as")
		if err := h.Refresh([]PoolVersion{{File: "anna.as", Bytes: r.Bytes, Sum: r.Sum}}, testCheck); err != nil {
			t.Fatal(err)
		}
	} else {
		admitOrFatal(t, h, "anna.as")
	}
	return log
}

func countEntries(log []string, entry string) (n int) {
	for _, e := range log {
		if e == entry || (strings.HasSuffix(entry, " ") && strings.HasPrefix(e, entry)) {
			n++
		}
	}
	return n
}

func renamesOfTheChart(log []string) (n int) {
	for _, e := range log {
		if strings.HasPrefix(e, "rename .staging/c-") {
			n++
		}
	}
	return n
}

func TestEveryFileAndChangedFolderOfACopyIsSynced(t *testing.T) {
	log := recordCopy(t, false)
	if bad := assertDurable(log); len(bad) != 0 {
		t.Errorf("not durable: %v\nlog:\n  %s", bad, strings.Join(log, "\n  "))
	}
	// Three staged files (the chart, the index, the intent), each synced once;
	// the staging folder after the staged files, after the intent, after the
	// rename of the chart and after the intent's removal; the session folder
	// after the commit and after the chart's rename.
	for entry, want := range map[string]int{"syncfile ": 3, "syncdir " + stagingDir: 4, "syncdir .": 2} {
		if got := countEntries(log, entry); got != want {
			t.Errorf("%d x %q, want %d:\n  %s", got, entry, want, strings.Join(log, "\n  "))
		}
	}
	if renamesOfTheChart(log) != 1 {
		t.Errorf("the chart is not renamed to its identity once:\n  %s", strings.Join(log, "\n  "))
	}
}

func TestEveryFileAndChangedFolderOfARefreshIsSynced(t *testing.T) {
	log := recordCopy(t, true)
	if bad := assertDurable(log); len(bad) != 0 {
		t.Errorf("not durable: %v\nlog:\n  %s", bad, strings.Join(log, "\n  "))
	}
	// The revision: made, closed for writing, synced, and its folder synced
	// after, and the session folder after the new folder and the moves.
	idx := func(prefix string) int {
		for i, e := range log {
			if strings.HasPrefix(e, prefix) {
				return i
			}
		}
		return -1
	}
	move, syncF, syncD := idx("rename .staging/c-"), idx("syncfile .revisions/r_"), idx("syncdir .revisions")
	for _, e := range log {
		if strings.HasPrefix(e, "rename .staging/c-") && strings.Contains(e, ".revisions/r_") {
			move = idx(e)
		}
	}
	if move < 0 || syncF < move || syncD < syncF {
		t.Errorf("the revision is not synced after it moved (%d %d %d):\n  %s", move, syncF, syncD, strings.Join(log, "\n  "))
	}
	if countEntries(log, "mkdir .revisions") != 1 {
		t.Errorf("no .revisions/ made:\n  %s", strings.Join(log, "\n  "))
	}
	if last := log[len(log)-1]; last != "syncdir "+stagingDir {
		t.Errorf("the last step is %q, want the sync of .staging/ after the intent's removal", last)
	}
}

// The checker fails on logs that break the new rules: a check that cannot fail
// proves nothing.
func TestAssertDurableFailsOnEachBrokenRuleOfCopies(t *testing.T) {
	log := recordCopy(t, true)
	if bad := assertDurable(log); len(bad) != 0 {
		t.Fatalf("the real log is refused: %v", bad)
	}
	for name, mutated := range map[string][]string{
		"the revisions folder not synced": without(log, "syncdir .revisions"),
		"the chart renamed before it is synced": func() []string {
			var out []string
			for _, e := range log {
				if !strings.HasPrefix(e, "syncfile .staging/c-") {
					out = append(out, e)
				}
			}
			return out
		}(),
	} {
		if bad := assertDurable(mutated); len(bad) == 0 {
			t.Errorf("%s: accepted", name)
		}
	}
}

// ---- the old version is a revision ------------------------------------------

// Yes takes exactly the questioned version, the old one moves to .revisions/
// at 0400 once, and the pool is not written.
func TestYesTakesExactlyTheQuestionedVersionsAndTheOldOneMovesToRevisions(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	h := openOrFatal(t)
	c := admitOrFatal(t, h, "anna.as")
	writePool(t, "anna.as", poolB)
	pool := poolSnapshot(t)
	shown := PoolChange{}
	if ch := h.PoolChanges(); len(ch) != 1 || ch[0].Copy != c {
		t.Fatalf("changes = %+v", ch)
	} else {
		shown = ch[0]
	}
	if err := h.Refresh([]PoolVersion{{File: "anna.as", Bytes: shown.Pool.Bytes, Sum: shown.Pool.Sum}}, testCheck); err != nil {
		t.Fatal(err)
	}
	if got := readCopy(t, c); got != poolB {
		t.Errorf("the copy holds %q", got)
	}
	s := h.Session()
	if len(s.Revisions) != 1 || s.Copies[0].OriginSum != SumOf([]byte(poolB)) || s.Copies[0].File != c.File {
		t.Fatalf("index: %+v %+v", s.Copies, s.Revisions)
	}
	rp := filepath.Join(scratchDir(), revisionsDir, s.Revisions[0].ID)
	b, err := os.ReadFile(rp)
	fi, _ := os.Stat(rp)
	if err != nil || string(b) != poolA || fi.Mode().Perm() != 0o400 {
		t.Errorf("revision: %q %v %v", b, err, fi.Mode())
	}
	if ch := h.PoolChanges(); len(ch) != 0 {
		t.Errorf("the copy still differs from the pool: %+v", ch)
	}
	if poolSnapshot(t) != pool {
		t.Error("the pool was written")
	}
	// A restart reads the same session.
	h.Close()
	h2 := openOrFatal(t)
	if len(h2.Session().Revisions) != 1 {
		t.Error("the revision is not in the index after a restart")
	}
}

// If the pool changed again while the question was open, nothing is taken.
func TestAPoolFileChangedAfterTheQuestionIsNotTaken(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	h := openOrFatal(t)
	c := admitOrFatal(t, h, "anna.as")
	writePool(t, "anna.as", poolB)
	shown := h.PoolChanges()[0]
	writePool(t, "anna.as", poolB+"# once more\n")
	before := treeSnapshot(t, scratchDir())
	err := h.Refresh([]PoolVersion{{File: "anna.as", Bytes: shown.Pool.Bytes, Sum: shown.Pool.Sum}}, testCheck)
	if err != ErrPoolMoved {
		t.Fatalf("err = %v, want ErrPoolMoved", err)
	}
	if after := treeSnapshot(t, scratchDir()); after != before || readCopy(t, c) != poolA {
		t.Error("the session changed")
	}
	// And the pool file changing between the read and the stage is the same.
	again := h.PoolChanges()[0]
	txnSeam = func(n string) {
		if n == "copy-staged" {
			writePool(t, "anna.as", poolB+"# and again\n")
		}
	}
	t.Cleanup(func() { txnSeam = nil })
	if err := h.Refresh([]PoolVersion{{File: "anna.as", Bytes: again.Pool.Bytes, Sum: again.Pool.Sum}}, testCheck); err != ErrPoolMoved {
		t.Errorf("err = %v, want ErrPoolMoved", err)
	}
	if readCopy(t, c) != poolA {
		t.Error("the copy changed")
	}
}

// One Yes for several charts is one transaction: all or none.
func TestOneYesIsOneTransactionForEveryChart(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	writePool(t, "bob.as", poolA)
	h := openOrFatal(t)
	a := admitOrFatal(t, h, "anna.as")
	b := admitOrFatal(t, h, "bob.as")
	writePool(t, "anna.as", poolB)
	writePool(t, "bob.as", poolB)
	var vs []PoolVersion
	for _, ch := range h.PoolChanges() {
		vs = append(vs, PoolVersion{File: ch.Copy.OriginFile, Bytes: ch.Pool.Bytes, Sum: ch.Pool.Sum})
	}
	if len(vs) != 2 {
		t.Fatalf("%d changes", len(vs))
	}
	// The second is refused by its check: neither is taken.
	n := 0
	err := h.Refresh(vs, func(p string) error {
		if n++; n == 2 {
			return os.ErrInvalid
		}
		return nil
	})
	if err == nil || readCopy(t, a) != poolA || readCopy(t, b) != poolA || len(h.Session().Revisions) != 0 {
		t.Fatalf("a refused Yes changed something: %v", err)
	}
	if err := h.Refresh(vs, testCheck); err != nil {
		t.Fatal(err)
	}
	if readCopy(t, a) != poolB || readCopy(t, b) != poolB || len(h.Session().Revisions) != 2 {
		t.Error("not both were taken")
	}
}

// ---- a rewrite (a rename of a chart) --------------------------------------

func TestARewriteReplacesTheCopyAndKeepsTheOldVersionOnly(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	h := openOrFatal(t)
	c := admitOrFatal(t, h, "anna.as")
	pool := poolSnapshot(t)
	if err := h.Rewrite(c.File, SumOf([]byte(poolA)), []byte(poolB), testCheck); err != nil {
		t.Fatal(err)
	}
	if got := readCopy(t, c); got != poolB {
		t.Errorf("the copy holds %q", got)
	}
	s := h.Session()
	if len(s.Revisions) != 1 || s.Revisions[0].Sum != SumOf([]byte(poolA)) || s.Copies[0].OriginSum != SumOf([]byte(poolA)) {
		t.Fatalf("index: %+v %+v", s.Copies, s.Revisions)
	}
	rp := filepath.Join(scratchDir(), revisionsDir, s.Revisions[0].ID)
	if b, err := os.ReadFile(rp); err != nil || string(b) != poolA {
		t.Errorf("revision %q %v", b, err)
	}
	if fi, _ := os.Stat(rp); fi.Mode().Perm() != 0o400 {
		t.Errorf("revision mode %v", fi.Mode())
	}
	if poolSnapshot(t) != pool {
		t.Error("the pool changed")
	}
	// The copy differs from its pool file, which did not move.
	if ch := h.PoolChanges(); len(ch) != 1 || ch[0].Moved {
		t.Errorf("changes = %+v", ch)
	}
}

func TestARewriteOfAFileThatIsNoLongerWhatWasReadIsRefused(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	h := openOrFatal(t)
	c := admitOrFatal(t, h, "anna.as")
	before := treeSnapshot(t, scratchDir())
	err := h.Rewrite(c.File, SumOf([]byte("something else")), []byte(poolB), testCheck)
	if !errors.Is(err, ErrChartChanged) {
		t.Fatalf("err = %v", err)
	}
	if treeSnapshot(t, scratchDir()) != before {
		t.Error("the session changed")
	}
	// A rewrite the check refuses changes nothing either.
	err = h.Rewrite(c.File, SumOf([]byte(poolA)), []byte(poolB), func(string) error { return errors.New("no") })
	if err == nil || treeSnapshot(t, scratchDir()) != before {
		t.Errorf("a refused rewrite changed the session: %v", err)
	}
}

func TestACrashAtEverySeamOfARewriteKeepsTheOldVersionOrTheNew(t *testing.T) {
	for _, seam := range rewriteSeams {
		t.Run(seam, func(t *testing.T) {
			crashSyncsOff(t)
			sessionSandbox(t)
			writePool(t, "anna.as", poolA)
			t.Setenv("SEXTILE_TEST_POOL", "anna.as")
			t.Setenv("SEXTILE_TEST_REWRITE", poolB)
			h := openOrFatal(t)
			c := admitOrFatal(t, h, "anna.as")
			h.Close()
			killedAt(t, "rewrite", seam)
			openClean(t, seam)
			committed := slices.Contains(refreshCommitted, seam)
			h = openOrFatal(t)
			want, revs := poolA, 0
			if committed {
				want, revs = poolB, 1
			}
			if got := readCopy(t, c); got != want || len(h.Session().Revisions) != revs {
				t.Errorf("kill at %s: copy %q, %d revisions; want %q and %d", seam, got, len(h.Session().Revisions), want, revs)
			}
			if left, _ := os.ReadDir(filepath.Join(scratchDir(), stagingDir)); len(left) != 0 {
				t.Errorf(".staging/ holds %d entries", len(left))
			}
			if committed {
				rp := filepath.Join(scratchDir(), revisionsDir, h.Session().Revisions[0].ID)
				if fi, err := os.Stat(rp); err != nil || fi.Mode().Perm() != 0o400 {
					t.Errorf("the revision: %v %v", fi, err)
				}
			}
		})
	}
}

func TestTheRewriteSeamListIsWhatTheCodePasses(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	h := openOrFatal(t)
	c := admitOrFatal(t, h, "anna.as")
	var seen []string
	txnSeam = func(n string) {
		if !strings.HasPrefix(n, "recovery-") {
			seen = append(seen, n)
		}
	}
	t.Cleanup(func() { txnSeam = nil })
	if err := h.Rewrite(c.File, SumOf([]byte(poolA)), []byte(poolB), testCheck); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(seen, rewriteSeams) {
		t.Errorf("a rewrite passes %v, the list says %v", seen, rewriteSeams)
	}
}

// ---- two windows, one pool (acceptance 3) ------------------------------------

// Two real processes, each holding a session of its own, take a copy of the
// same pool file: each copy is in its own session, neither window touches the
// other's session, and the pool is as it was.
func TestTwoWindowsTakeTheirOwnCopyOfOnePoolFile(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	t.Setenv("SEXTILE_TEST_POOL", "anna.as")
	openOrFatal(t).Close()
	pool := poolSnapshot(t)

	first := helperCommand("holdadmit", "")
	in, _ := first.StdinPipe()
	outp, _ := first.StdoutPipe()
	if err := first.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { in.Close(); first.Wait() })
	if line, _ := bufio.NewReader(outp).ReadString('\n'); line != "held\n" {
		t.Fatalf("the first window said %q", line)
	}
	mine := treeSnapshot(t, scratchDir())

	// The second window cannot have the first one's session; it takes another.
	if k := openKind(t); k != OpenHeld {
		t.Fatalf("kind = %v, want OpenHeld", k)
	}
	t.Setenv("SEXTILE_TEST_SESSION", "s_second")
	if out, killed, code := runHelper(t, "admit", ""); killed || code != 0 || !strings.HasPrefix(out, "admitted\n") {
		t.Fatalf("the second window: killed %v exit %d said %q", killed, code, out)
	}
	if after := treeSnapshot(t, scratchDir()); after != mine {
		t.Errorf("the second window changed the first one's session:\n%s\n%s", mine, after)
	}
	other := filepath.Join(SessionsDir(), "s_second")
	entries, _ := os.ReadDir(other)
	copies := 0
	for _, e := range entries {
		if copyFilePattern.MatchString(e.Name()) {
			copies++
			if b, _ := os.ReadFile(filepath.Join(other, e.Name())); string(b) != poolA {
				t.Errorf("the second window's copy holds %q", b)
			}
		}
	}
	if copies != 1 {
		t.Errorf("%d copies in the second session, want 1", copies)
	}
	if poolSnapshot(t) != pool {
		t.Error("the pool changed")
	}
	// The first window's copy is in its session only.
	in.Close()
	first.Wait()
	h := openOrFatal(t)
	if len(h.Session().Copies) != 1 {
		t.Errorf("the first session holds %d copies", len(h.Session().Copies))
	}
}
