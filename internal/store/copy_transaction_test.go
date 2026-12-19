package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

// The copy's transaction: what holds after the commit point, stages, plain
// files, the pool as it was at start, crashes at every seam.

// ---- what is true after the commit point ----------------------------

// failFolderSyncAfterCommit makes the folder flush that follows the commit rename
// fail: once (recovery's flush then works) or for good (recovery cannot finish).
func failFolderSyncAfterCommit(t *testing.T, forever bool) (disarm func()) {
	t.Helper()
	armed, failed := false, false
	prevSeam, prevSync := txnSeam, syncFolderFile
	txnSeam = func(name string) {
		if name == "committed" {
			armed = true
		}
	}
	syncFolderFile = func(d *os.File) error {
		if armed && (forever || !failed) {
			failed = true
			return syscall.EIO
		}
		return d.Sync()
	}
	disarm = func() { armed, txnSeam, syncFolderFile = false, prevSeam, prevSync }
	t.Cleanup(disarm)
	return disarm
}

func TestAFailureAfterTheCommitPointIsNotAFailureToTakeIt(t *testing.T) {
	for _, forever := range []bool{false, true} {
		name := map[bool]string{false: "recovery finishes", true: "recovery cannot finish"}[forever]
		t.Run("admit/"+name, func(t *testing.T) {
			sessionSandbox(t)
			writePool(t, "anna.as", poolA)
			h := openOrFatal(t)
			disarm := failFolderSyncAfterCommit(t, forever)
			c, err := h.Admit("anna.as", testCheck)
			var ac *AfterCommitError
			if !errors.As(err, &ac) || ac.Finished == forever {
				t.Fatalf("err = %v, want an AfterCommitError with Finished %v", err, !forever)
			}
			if c.File == "" || c.OriginFile != "anna.as" {
				t.Errorf("the copy is not returned with the error: %+v", c)
			}
			disarm()
			if !forever {
				if got := readCopy(t, c); got != poolA {
					t.Errorf("the copy holds %q", got)
				}
			}
			h.Close()
			h2 := openOrFatal(t) // the next start finishes what recovery could not
			if got, ok := h2.CopyOf("anna.as"); !ok || got != c || readCopy(t, c) != poolA {
				t.Errorf("after a restart: %+v %v", got, ok)
			}
		})
		t.Run("rewrite/"+name, func(t *testing.T) {
			sessionSandbox(t)
			writePool(t, "anna.as", poolA)
			h := openOrFatal(t)
			c := admitOrFatal(t, h, "anna.as")
			disarm := failFolderSyncAfterCommit(t, forever)
			err := h.Rewrite(c.File, SumOf([]byte(poolA)), []byte(poolB), testCheck)
			var ac *AfterCommitError
			if !errors.As(err, &ac) || ac.Finished == forever {
				t.Fatalf("err = %v, want an AfterCommitError with Finished %v", err, !forever)
			}
			disarm()
			h.Close()
			h2 := openOrFatal(t)
			if readCopy(t, c) != poolB || len(h2.Session().Revisions) != 1 {
				t.Errorf("after a restart the copy holds %q with %d revisions", readCopy(t, c), len(h2.Session().Revisions))
			}
		})
		t.Run("refresh/"+name, func(t *testing.T) {
			sessionSandbox(t)
			writePool(t, "anna.as", poolA)
			h := openOrFatal(t)
			c := admitOrFatal(t, h, "anna.as")
			writePool(t, "anna.as", poolB)
			ch := h.PoolChanges()[0]
			disarm := failFolderSyncAfterCommit(t, forever)
			err := h.Refresh([]PoolVersion{{File: "anna.as", Bytes: ch.Pool.Bytes, Sum: ch.Pool.Sum}}, testCheck)
			var ac *AfterCommitError
			if !errors.As(err, &ac) || ac.Finished == forever {
				t.Fatalf("err = %v, want an AfterCommitError with Finished %v", err, !forever)
			}
			if !forever && (len(h.Session().Revisions) != 1 || readCopy(t, c) != poolB) {
				t.Error("recovery finished but the handle does not hold the new state")
			}
			disarm()
			h.Close()
			h2 := openOrFatal(t)
			if readCopy(t, c) != poolB || len(h2.Session().Revisions) != 1 {
				t.Errorf("after a restart the copy holds %q", readCopy(t, c))
			}
		})
	}
	// An error BEFORE the commit point stays an error, and is not an AfterCommitError.
	t.Run("before the commit point", func(t *testing.T) {
		sessionSandbox(t)
		writePool(t, "anna.as", poolA)
		h := openOrFatal(t)
		_, err := h.Admit("anna.as", func(string) error { return errors.New("no") })
		var ac *AfterCommitError
		if err == nil || errors.As(err, &ac) {
			t.Errorf("err = %v", err)
		}
	})
}

// ---- a destination that already stands --------------------------------

func TestAPublishWhoseDestinationAlreadyStandsDropsItsStageFirst(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	t.Setenv("SEXTILE_TEST_POOL", "anna.as")
	openOrFatal(t).Close()
	killedAt(t, "admit", "committed")
	raw, err := os.ReadFile(filepath.Join(scratchDir(), intentFile))
	if err != nil {
		t.Fatal(err)
	}
	ops, _ := parseIntent(raw)
	stage := filepath.Join(scratchDir(), ops[1].from)
	dest := filepath.Join(scratchDir(), ops[1].to)
	if err := os.WriteFile(dest, []byte(poolA), 0o600); err != nil {
		t.Fatal(err)
	}
	var stageAtFinish, seen bool
	txnSeam = func(n string) {
		if n == "recovery-ops-finished" {
			seen = true
			_, err := os.Lstat(stage)
			stageAtFinish = err == nil
		}
	}
	t.Cleanup(func() { txnSeam = nil })
	h := openOrFatal(t)
	if !seen || stageAtFinish {
		t.Errorf("the stage was still there when the publish finished (seen %v, stage %v)", seen, stageAtFinish)
	}
	if got, ok := h.CopyOf("anna.as"); !ok || readCopy(t, got) != poolA {
		t.Error("the copy was not accepted")
	}
}

func TestAPublishWhoseDestinationIsAnotherNameOfTheStageIsRefused(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	t.Setenv("SEXTILE_TEST_POOL", "anna.as")
	openOrFatal(t).Close()
	killedAt(t, "admit", "committed")
	raw, _ := os.ReadFile(filepath.Join(scratchDir(), intentFile))
	ops, _ := parseIntent(raw)
	if err := os.Link(filepath.Join(scratchDir(), ops[1].from), filepath.Join(scratchDir(), ops[1].to)); err != nil {
		t.Skip("no hard links here")
	}
	if k := openKind(t); k != OpenUnfinished {
		t.Errorf("kind = %v, want OpenUnfinished", k)
	}
}

// ---- plain files and real folders ----------------------------

func sessionWithARevision(t *testing.T) (*SessionHandle, CopyEntry, RevisionEntry) {
	t.Helper()
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	h := openOrFatal(t)
	c := admitOrFatal(t, h, "anna.as")
	if err := h.Rewrite(c.File, SumOf([]byte(poolA)), []byte(poolB), testCheck); err != nil {
		t.Fatal(err)
	}
	return h, c, h.Session().Revisions[0]
}

func TestOpenRefusesAChartFileOrRevisionThatIsNotAPlainFile(t *testing.T) {
	for name, damage := range map[string]func(c CopyEntry, r RevisionEntry){
		"a copy that is a folder": func(c CopyEntry, _ RevisionEntry) {
			p := filepath.Join(scratchDir(), c.File)
			os.Remove(p)
			os.Mkdir(p, 0o700)
		},
		"a copy with a second name": func(c CopyEntry, _ RevisionEntry) {
			os.Link(filepath.Join(scratchDir(), c.File), filepath.Join(t.TempDir(), "second"))
		},
		"a copy that is a link": func(c CopyEntry, _ RevisionEntry) {
			p := filepath.Join(scratchDir(), c.File)
			b, _ := os.ReadFile(p)
			other := filepath.Join(t.TempDir(), "other")
			os.WriteFile(other, b, 0o600)
			os.Remove(p)
			os.Symlink(other, p)
		},
		"a revision with a second name": func(_ CopyEntry, r RevisionEntry) {
			os.Link(filepath.Join(scratchDir(), revisionsDir, r.ID), filepath.Join(t.TempDir(), "second"))
		},
		"a revision that is a folder": func(_ CopyEntry, r RevisionEntry) {
			p := filepath.Join(scratchDir(), revisionsDir, r.ID)
			os.Chmod(filepath.Dir(p), 0o700)
			os.Remove(p)
			os.Mkdir(p, 0o700)
		},
		"a revision that is a link": func(_ CopyEntry, r RevisionEntry) {
			p := filepath.Join(scratchDir(), revisionsDir, r.ID)
			b, _ := os.ReadFile(p)
			other := filepath.Join(t.TempDir(), "other")
			os.WriteFile(other, b, 0o400)
			os.Remove(p)
			os.Symlink(other, p)
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, c, r := sessionWithARevision(t)
			h.Close()
			damage(c, r)
			if k := openKind(t); k != OpenIndex {
				t.Errorf("kind = %v, want OpenIndex", k)
			}
		})
	}
}

func TestARevisionsFolderThatIsALinkIsRefusedAtOpenAndBeforeACommit(t *testing.T) {
	h, c, _ := sessionWithARevision(t)
	// Before a commit: the folder becomes a link to a folder that holds the same
	// versions, so only the link itself gives it away.
	rev := filepath.Join(scratchDir(), revisionsDir)
	if err := os.Rename(rev, filepath.Join(scratchDir(), trashDir)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(trashDir, rev); err != nil {
		t.Fatal(err)
	}
	before := readCopy(t, c)
	err := h.Rewrite(c.File, SumOf([]byte(before)), []byte(poolA+"# again\n"), testCheck)
	if err == nil {
		t.Fatal("a rewrite went on through a link in place of .revisions/")
	}
	if readCopy(t, c) != before {
		t.Error("the copy changed although .revisions/ is a link")
	}
	h.Close()
	// At the next start.
	if k := openKind(t); k != OpenIndex {
		t.Errorf("kind = %v, want OpenIndex", k)
	}
}

// ---- a stage that is dropped is dropped for good --------------------

func TestADroppedStageIsRemovedAndTheFolderSynced(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	h := openOrFatal(t)
	var log []string
	fsTrace = func(op, p string) { log = append(log, op+" "+p) }
	t.Cleanup(func() { fsTrace = nil })
	if _, err := h.Admit("anna.as", func(string) error { return errors.New("no") }); err == nil {
		t.Fatal("a refused check admitted")
	}
	removed, synced := -1, -1
	for i, e := range log {
		if strings.HasPrefix(e, "remove .staging/c-") {
			removed = i
		}
		if e == "syncdir "+stagingDir {
			synced = i
		}
	}
	if removed < 0 || synced < removed {
		t.Errorf("the stage is not removed and the folder synced after (%d %d):\n  %s", removed, synced, strings.Join(log, "\n  "))
	}
}

func TestAStageThatCannotBeRemovedIsReportedWithTheRefusal(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root removes anything")
	}
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	h := openOrFatal(t)
	staging := filepath.Join(scratchDir(), stagingDir)
	_, err := h.Admit("anna.as", func(string) error {
		os.Chmod(staging, 0o500) // the stage can no longer be removed
		return errors.New("the check refuses")
	})
	t.Cleanup(func() { os.Chmod(staging, 0o700) })
	if err == nil || !strings.Contains(err.Error(), "the check refuses") || !strings.Contains(err.Error(), "permission denied") {
		t.Errorf("err = %v, want the refusal and the failed removal both", err)
	}
}

func TestAnUnusedQuestionedVersionLeavesNoStageBehind(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	h := openOrFatal(t)
	c := admitOrFatal(t, h, "anna.as")
	// The copy already holds the bytes the pool will have, but its origin is stale.
	if err := h.Rewrite(c.File, SumOf([]byte(poolA)), []byte(poolB), testCheck); err != nil {
		t.Fatal(err)
	}
	writePool(t, "anna.as", poolB)
	ch := h.PoolChanges()
	if len(ch) != 0 {
		t.Fatalf("the copy and the pool hold the same bytes, changes = %+v", ch)
	}
	r, _ := ReadPoolStable(ChartsDir(), "anna.as")
	if err := h.Refresh([]PoolVersion{{File: "anna.as", Bytes: r.Bytes, Sum: r.Sum}}, testCheck); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(filepath.Join(scratchDir(), stagingDir)); len(left) != 0 {
		t.Errorf(".staging/ holds %d entries after the Yes", len(left))
	}
	if got, _ := h.CopyOf("anna.as"); got.OriginSum != SumOf([]byte(poolB)) {
		t.Errorf("the origin did not move: %+v", got)
	}
}

// ---- the pool as it was at start -------------------------------------

func TestThePoolIsTheFolderFixedAtStartWhateverItsPathBecomes(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	h := openOrFatal(t)
	pool := ChartsDir()
	if err := os.Rename(pool, pool+"-away"); err != nil {
		t.Fatal(err)
	}
	writePool(t, "anna.as", poolB) // another folder now stands at the path
	c, err := h.Admit("anna.as", testCheck)
	if err != nil {
		t.Fatal(err)
	}
	if got := readCopy(t, c); got != poolA {
		t.Errorf("the copy holds %q, from the folder that now stands at the path", got)
	}
	if ch := h.PoolChanges(); len(ch) != 0 {
		t.Errorf("a change was seen in the folder at the path, not in the one held: %+v", ch)
	}
}

// ---- replaced between the look and the open --------------------------

func replaceAtomically(t *testing.T, name, content string) {
	t.Helper()
	dir := ChartsDir()
	tmp := filepath.Join(dir, ".swap-"+name)
	if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, filepath.Join(dir, name)); err != nil {
		t.Fatal(err)
	}
}

func TestAFileReplacedBetweenTheLookAndTheOpenIsReadAgain(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	h := openOrFatal(t)
	calls := 0
	poolOpenHook = func() {
		if calls++; calls == 1 {
			replaceAtomically(t, "anna.as", poolB)
		}
	}
	t.Cleanup(func() { poolOpenHook = nil })
	c, err := h.Admit("anna.as", testCheck)
	if err != nil {
		t.Fatalf("an editor's atomic save made the copy fail: %v", err)
	}
	if got := readCopy(t, c); got != poolB || calls < 2 {
		t.Errorf("copy %q after %d opens, want the new file after a retry", got, calls)
	}
	// A file that is replaced every time is refused after three tries.
	sessionSandbox(t)
	writePool(t, "bob.as", poolA)
	h2 := openOrFatal(t)
	n := 0
	poolOpenHook = func() { n++; replaceAtomically(t, "bob.as", poolA+strings.Repeat("x", n)) }
	if _, err := h2.Admit("bob.as", testCheck); !errors.Is(err, ErrPoolUnstable) || n != 3 {
		t.Errorf("err = %v after %d tries, want ErrPoolUnstable after 3", err, n)
	}
}

func TestAnUnstableReadDuringYesAsksAgain(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	h := openOrFatal(t)
	admitOrFatal(t, h, "anna.as")
	writePool(t, "anna.as", poolB)
	ch := h.PoolChanges()[0]
	poolOpenHook = func() { replaceAtomically(t, "anna.as", poolB+"# once more\n") }
	t.Cleanup(func() { poolOpenHook = nil })
	err := h.Refresh([]PoolVersion{{File: "anna.as", Bytes: ch.Pool.Bytes, Sum: ch.Pool.Sum}}, testCheck)
	if !errors.Is(err, ErrPoolMoved) {
		t.Fatalf("err = %v, want ErrPoolMoved", err)
	}
	poolOpenHook = nil
	// A file that is gone is a change too.
	os.Remove(filepath.Join(ChartsDir(), "anna.as"))
	if err := h.Refresh([]PoolVersion{{File: "anna.as", Bytes: ch.Pool.Bytes, Sum: ch.Pool.Sum}}, testCheck); !errors.Is(err, ErrPoolMoved) {
		t.Errorf("a vanished file: err = %v, want ErrPoolMoved", err)
	}
}

// ---- what Session() hands out is a copy ---------------------------------

func TestSessionHandsOutCopiesOfTheStoreOwnedLists(t *testing.T) {
	h, _, _ := sessionWithARevision(t)
	s := h.Session()
	s.Copies[0].OriginSum = strings.Repeat("0", 64)
	s.Revisions[0].Sum = strings.Repeat("1", 64)
	if err := h.Write(fullIndexSession()); err != nil {
		t.Fatal(err)
	}
	got := h.Session()
	if got.Copies[0].OriginSum == s.Copies[0].OriginSum || got.Revisions[0].Sum == s.Revisions[0].Sum {
		t.Error("a caller's change of an element reached the handle's own lists")
	}
	b, _ := os.ReadFile(filepath.Join(scratchDir(), indexFile))
	if strings.Contains(string(b), strings.Repeat("0", 64)) || strings.Contains(string(b), strings.Repeat("1", 64)) {
		t.Error("the altered metadata was written")
	}
}

// ---- crash tests of a two-chart Yes, and the revision's open flags ---

func twoChartSetup(t *testing.T) (CopyEntry, CopyEntry) {
	t.Helper()
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	writePool(t, "bob.as", poolA)
	t.Setenv("SEXTILE_TEST_POOL", "anna.as")
	t.Setenv("SEXTILE_TEST_POOL2", "bob.as")
	h := openOrFatal(t)
	a, b := admitOrFatal(t, h, "anna.as"), admitOrFatal(t, h, "bob.as")
	writePool(t, "anna.as", poolB)
	writePool(t, "bob.as", poolB)
	h.Close()
	return a, b
}

func TestACrashAtEverySeamOfATwoChartYesIsAllOrNothing(t *testing.T) {
	type kill struct {
		seam string
		nth  int
	}
	var kills []kill
	for _, s := range refreshSeams {
		kills = append(kills, kill{s, 1})
	}
	// What is done once for each chart is killed in the second chart's turn too.
	for _, s := range []string{"copy-staged", "copy-reread", "copy-checked", "swap-verified", "swapped", "revision-renamed", "revision-moved"} {
		kills = append(kills, kill{s, 2})
	}
	for _, k := range kills {
		t.Run(k.seam+"/"+strconv.Itoa(k.nth), func(t *testing.T) {
			crashSyncsOff(t)
			a, b := twoChartSetup(t)
			t.Setenv("SEXTILE_TEST_SEAM_NTH", strconv.Itoa(k.nth))
			killedAt(t, "refresh2", k.seam)
			t.Setenv("SEXTILE_TEST_SEAM_NTH", "")
			openClean(t, k.seam)
			h := openOrFatal(t)
			ga, gb := readCopy(t, a), readCopy(t, b)
			revs := h.Session().Revisions
			sumA, sumB := SumOf([]byte(poolA)), SumOf([]byte(poolB))
			origins := map[string]string{}
			for _, c := range h.Session().Copies {
				origins[c.OriginFile] = c.OriginSum
			}
			switch {
			case ga == poolA && gb == poolA && len(revs) == 0 && origins["anna.as"] == sumA && origins["bob.as"] == sumA:
			case ga == poolB && gb == poolB && len(revs) == 2 && origins["anna.as"] == sumB && origins["bob.as"] == sumB:
			default:
				t.Errorf("kill at %s #%d: Anna %q, Bob %q, %d revisions, origins %v: half a Yes", k.seam, k.nth, ga, gb, len(revs), origins)
			}
			for _, r := range revs {
				rp := filepath.Join(scratchDir(), revisionsDir, r.ID)
				if b, err := os.ReadFile(rp); err != nil || string(b) != poolA || SumOf(b) != r.Sum {
					t.Errorf("revision %s holds %q (%v), want the old version", r.ID, b, err)
				}
				if fi, err := os.Stat(rp); err != nil || fi.Mode().Perm() != 0o400 {
					t.Errorf("revision %s: %v %v", r.ID, fi, err)
				}
			}
			if left, _ := os.ReadDir(filepath.Join(scratchDir(), stagingDir)); len(left) != 0 {
				t.Errorf(".staging/ holds %d entries", len(left))
			}
		})
	}
}

func TestARevisionIsNeverOpenedForWritingAfterItIsMade(t *testing.T) {
	log := recordCopy(t, true)
	moved := -1
	opens := 0
	for i, e := range log {
		if strings.HasPrefix(e, "rename .staging/c-") && strings.Contains(e, ".revisions/r_") {
			moved = i
		}
		if strings.HasPrefix(e, "open .revisions/r_") {
			opens++
			flags, err := strconv.Atoi(e[strings.LastIndex(e, "flags=")+len("flags="):])
			if err != nil {
				t.Fatalf("%q: %v", e, err)
			}
			if flags&(os.O_WRONLY|os.O_RDWR|os.O_APPEND|os.O_TRUNC|os.O_CREATE) != 0 {
				t.Errorf("a revision is opened for writing: %q", e)
			}
			if moved < 0 || i < moved {
				t.Errorf("a revision is opened before it was moved into place: %q", e)
			}
		}
		if moved >= 0 && i > moved && (strings.HasPrefix(e, "create .revisions/") || strings.HasPrefix(e, "create "+revisionsDir)) {
			t.Errorf("a file is created in .revisions/ after the move: %q", e)
		}
	}
	if opens == 0 {
		t.Error("no open of the revision was traced: the check proves nothing")
	}
	// The trace is how the code opens it: the flags are the ones the variable holds.
	if revisionOpenFlags&(os.O_WRONLY|os.O_RDWR|os.O_APPEND|os.O_TRUNC|os.O_CREATE) != 0 {
		t.Errorf("revisionOpenFlags = %d", revisionOpenFlags)
	}
}

// ---- an intent says what the index says; one grammar of names -------

func TestAnIntentThatDisagreesWithTheIndexIsRefused(t *testing.T) {
	for name, edit := range map[string]func(string) string{
		"another origin": func(s string) string {
			return strings.Replace(s, "origin=", "origin=ff", 1)
		},
		"another origin checksum": func(s string) string {
			i := strings.LastIndex(s, "osum=")
			return s[:i] + "osum=" + strings.Repeat("a", 64) + "\nend\n"
		},
	} {
		t.Run(name, func(t *testing.T) {
			sessionSandbox(t)
			writePool(t, "anna.as", poolA)
			t.Setenv("SEXTILE_TEST_POOL", "anna.as")
			openOrFatal(t).Close()
			killedAt(t, "admit", "committed")
			p := filepath.Join(scratchDir(), intentFile)
			raw, _ := os.ReadFile(p)
			if err := os.WriteFile(p, []byte(edit(string(raw))), 0o600); err != nil {
				t.Fatal(err)
			}
			if k := openKind(t); k != OpenUnfinished {
				t.Errorf("kind = %v, want OpenUnfinished", k)
			}
		})
	}
	t.Run("a swap's revision the index does not list", func(t *testing.T) {
		sessionSandbox(t)
		writePool(t, "anna.as", poolA)
		t.Setenv("SEXTILE_TEST_POOL", "anna.as")
		t.Setenv("SEXTILE_TEST_REWRITE", poolB)
		h := openOrFatal(t)
		admitOrFatal(t, h, "anna.as")
		h.Close()
		killedAt(t, "rewrite", "committed")
		p := filepath.Join(scratchDir(), intentFile)
		raw, _ := os.ReadFile(p)
		other := ".revisions/r_" + strings.Repeat("e", 32)
		text := regexpRev.ReplaceAllString(string(raw), "rev="+other)
		if text == string(raw) {
			t.Fatal("no revision in the intent")
		}
		os.WriteFile(p, []byte(text), 0o600)
		if k := openKind(t); k != OpenUnfinished {
			t.Errorf("kind = %v, want OpenUnfinished", k)
		}
	})
}

func TestTheNamesOfCopiesAndRevisionsHaveOneGrammar(t *testing.T) {
	good := "c_" + strings.Repeat("a", 32) + ".as"
	for _, to := range []string{good, strings.ToUpper(good), "c_" + strings.Repeat("a", 31) + ".as", "c_" + strings.Repeat("a", 32) + ".AS", "../" + good} {
		line := fmt.Sprintf("intent: 1\nop: replace-index from=.staging/i-aa sum=%s base=none\nop: publish from=.staging/c-bb to=%s sum=%s origin=aa osum=%s\nend\n", strings.Repeat("a", 64), to, strings.Repeat("a", 64), strings.Repeat("a", 64))
		_, err := parseIntent([]byte(line))
		if (err == nil) != copyFilePattern.MatchString(to) {
			t.Errorf("%q: the intent reads it %v, the index grammar says %v", to, err == nil, copyFilePattern.MatchString(to))
		}
	}
	for _, rev := range []string{".revisions/r_" + strings.Repeat("a", 32), ".revisions/r_" + strings.Repeat("A", 32), "r_" + strings.Repeat("a", 32), ".revisions/r_" + strings.Repeat("a", 31)} {
		if got, want := isRevisionPath(rev), strings.HasPrefix(rev, ".revisions/") && revisionIDRe.MatchString(strings.TrimPrefix(rev, ".revisions/")); got != want {
			t.Errorf("%q: %v, want %v", rev, got, want)
		}
	}
}

var regexpRev = regexp.MustCompile(`rev=\.revisions/r_[0-9a-f]{32}`)

// A two-chart Yes whose recovery is killed in its second operation, then
// recovered, is all or nothing too.
func TestARecoveryKilledInItsSecondOperationOfATwoChartYesFinishesTheYes(t *testing.T) {
	for _, seam := range []string{"recovery-swap-verified", "recovery-swapped", "recovery-revision-renamed", "recovery-revision-moved"} {
		t.Run(seam, func(t *testing.T) {
			a, b := twoChartSetup(t)
			killedAt(t, "refresh2", "committed")
			t.Setenv("SEXTILE_TEST_SEAM_NTH", "2")
			killedAt(t, "open", seam)
			t.Setenv("SEXTILE_TEST_SEAM_NTH", "")
			openClean(t, seam)
			h := openOrFatal(t)
			if readCopy(t, a) != poolB || readCopy(t, b) != poolB || len(h.Session().Revisions) != 2 {
				t.Errorf("Anna %q, Bob %q, %d revisions: the Yes was not finished", readCopy(t, a), readCopy(t, b), len(h.Session().Revisions))
			}
		})
	}
}
