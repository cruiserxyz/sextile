package store

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// ---- the seam list is the transaction -----------------------------------

// The seams the crash tests kill at are the seams the code passes, in order. A
// seam added to the code without a place in the list fails here, and so does
// one in the list the code no longer passes.
func TestSeamListsAreWhatTheCodePasses(t *testing.T) {
	sessionSandbox(t)
	h := openOrFatal(t)
	var seen []string
	txnSeam = func(n string) { seen = append(seen, n) }
	t.Cleanup(func() { txnSeam = nil })
	if err := h.Write(fullIndexSession()); err != nil {
		t.Fatal(err)
	}
	var write, recovery []string
	for _, n := range seen {
		if strings.HasPrefix(n, "recovery-") {
			recovery = append(recovery, n)
		} else {
			write = append(write, n)
		}
	}
	if !slices.Equal(write, replaceIndexSeams) {
		t.Errorf("a write passes %v, the list says %v", write, replaceIndexSeams)
	}
	// Recovery runs at the head of a write, and settles with every recovery seam once.
	if !slices.Equal(recovery, recoverySeams) {
		t.Errorf("recovery passes %v, the list says %v", recovery, recoverySeams)
	}
}

// ---- crash tests in a real process ---------------------------------------

// committed are the seams after the commit point: the new index stands there.
var committedSeams = []string{"exchanged", "committed", "commit-synced", "intent-removed", "finished"}

// crashAt is one crash: scratch holds the old index; a child process writes
// the new one and is SIGKILLed at seam (it must be: a seam never reached is a
// failed test); if recoverySeam is set, a second child opens the session and
// is killed at that seam of recovery; a last child opens it clean. Then the
// whole folder tree is checked against the commit point.
func crashAt(t *testing.T, seam, recoverySeam string) {
	t.Helper()
	crashSyncsOff(t)
	sessionSandbox(t)
	h := openOrFatal(t)
	old := fullIndexSession()
	if err := h.Write(old); err != nil {
		t.Fatal(err)
	}
	h.Close()
	oldText := writtenIndex(old)
	newText := writtenIndex(helperNewSession())

	if out, killed, code := runHelper(t, "write", seam); !killed {
		t.Fatalf("the write was not killed at %s (exit %d, said %q): the seam is never reached", seam, code, out)
	}
	if recoverySeam != "" {
		if out, killed, code := runHelper(t, "open", recoverySeam); !killed {
			t.Fatalf("recovery was not killed at %s after a kill at %s (exit %d, said %q)", recoverySeam, seam, code, out)
		}
	}
	if out, killed, code := runHelper(t, "open", ""); killed || code != 0 || !strings.HasPrefix(out, "opened\n") {
		t.Fatalf("a fresh process could not open after the kill at %s/%s: killed %v exit %d said %q", seam, recoverySeam, killed, code, out)
	}

	want, other := oldText, newText
	if slices.Contains(committedSeams, seam) {
		want, other = newText, oldText
	}
	got, err := os.ReadFile(filepath.Join(scratchDir(), indexFile))
	if err != nil {
		t.Fatal(err)
	}
	switch string(got) {
	case want:
	case other:
		t.Errorf("kill at %s: the change is on the wrong side of its commit point", seam)
	default:
		t.Errorf("kill at %s: the index is neither the old nor the new one:\n%s", seam, got)
	}
	entries, err := os.ReadDir(scratchDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != indexFile && e.Name() != stagingDir {
			t.Errorf("kill at %s left %q in the session folder", seam, e.Name())
		}
	}
	if left, _ := os.ReadDir(filepath.Join(scratchDir(), stagingDir)); len(left) != 0 {
		var names []string
		for _, e := range left {
			names = append(names, e.Name())
		}
		t.Errorf("kill at %s left %v in .staging/", seam, names)
	}
	// Nothing is doubled or lost: the session still reads whole, with its
	// charts, selection and marks.
	s, err := parseIndex(got)
	if err != nil {
		t.Fatalf("kill at %s: the index does not read whole: %v", seam, err)
	}
	if len(s.Slots) != len(old.Slots) || s.Name != "scratch" {
		t.Errorf("kill at %s: %d charts (want %d), name %q", seam, len(s.Slots), len(old.Slots), s.Name)
	}
	for i := range s.Slots {
		if s.Slots[i].Selected != old.Slots[i].Selected || !slices.Equal(s.Slots[i].Bodies, old.Slots[i].Bodies) || s.Slots[i].Chart.Source != old.Slots[i].Chart.Source {
			t.Errorf("kill at %s: chart %d lost its selection, marks or reference", seam, i)
		}
	}
	// The window that next opens can write again.
	h2 := openOrFatal(t)
	if err := h2.Write(helperNewSession()); err != nil {
		t.Errorf("kill at %s: the next window cannot write: %v", seam, err)
	}
}

// Every seam of replace-index is killed once, in a real child process.
func TestACrashAtEverySeamOfReplaceIndexLeavesTheChangeWholeOrNotThere(t *testing.T) {
	for _, seam := range replaceIndexSeams {
		t.Run(seam, func(t *testing.T) { crashAt(t, seam, "") })
	}
}

// Every seam of recovery is killed once too, after a crash on each side of the
// commit point, and a third process still finds the session whole.
func TestACrashAtEverySeamOfRecoveryIsSafeToRepeat(t *testing.T) {
	for _, before := range []string{"intent-synced", "committed"} {
		for _, rs := range recoverySeams {
			t.Run(before+"/"+rs, func(t *testing.T) { crashAt(t, before, rs) })
		}
	}
}

// ---- the syncs are counted -----------------------------------------------

// assertDurable checks a log of one run's file operations against ground rule
// 4: a file is synced before it gets its final name, every folder whose entries
// changed is synced after its last change, and the intent is durable before the
// commit rename.
func assertDurable(log []string) []string {
	var bad []string
	var folderChanged = map[string]int{} // folder -> index of its last change
	var folderSynced = map[string]int{}  // folder -> index of its last sync
	synced := map[string]bool{}
	dirOf := func(p string) string {
		if d := filepath.Dir(p); d != "" {
			return d
		}
		return "."
	}
	intentRenamed, intentSynced := -1, -1
	for i, e := range log {
		op, arg, _ := strings.Cut(e, " ")
		switch op {
		case "syncfile":
			synced[arg] = true
		case "syncdir":
			folderSynced[arg] = i
			if arg == stagingDir && intentRenamed >= 0 && intentSynced < 0 {
				intentSynced = i
			}
		case "create", "mkdir", "remove":
			folderChanged[dirOf(arg)] = i
		case "rename":
			from, to, _ := strings.Cut(arg, ">")
			// A staged file is made durable before it gets its name; a file that
			// already stands in the session (a chart moved to the trash) was.
			if strings.HasPrefix(from, stagingDir+"/") && !synced[from] {
				bad = append(bad, fmt.Sprintf("%s got its name %s before it was synced", from, to))
			}
			folderChanged[dirOf(from)], folderChanged[dirOf(to)] = i, i
			if to == intentFile {
				intentRenamed = i
			}
			if to == indexFile && intentSynced < 0 {
				bad = append(bad, "the index was committed before the intent was durable")
			}
		}
	}
	for d, changed := range folderChanged {
		if folderSynced[d] <= changed {
			bad = append(bad, fmt.Sprintf("the folder %s changed (step %d) and was not synced after", d, changed))
		}
	}
	slices.Sort(bad)
	return bad
}

func recordWrite(t *testing.T, first bool) []string {
	t.Helper()
	sessionSandbox(t)
	h := openOrFatal(t)
	if !first {
		if err := h.Write(fullIndexSession()); err != nil {
			t.Fatal(err)
		}
	}
	var log []string
	fsTrace = func(op, p string) { log = append(log, op+" "+p) }
	t.Cleanup(func() { fsTrace = nil })
	s := helperNewSession()
	if first {
		s = Session{Name: "scratch"}
		s.Actions = []string{"x"}
	}
	if err := h.Write(s); err != nil {
		t.Fatal(err)
	}
	return log
}

// Every file and every changed folder of a write is synced, in the right order.
func TestEveryFileAndChangedFolderOfAWriteIsSynced(t *testing.T) {
	log := recordWrite(t, false)
	if bad := assertDurable(log); len(bad) != 0 {
		t.Errorf("not durable: %v\nlog:\n  %s", bad, strings.Join(log, "\n  "))
	}
	// The count itself: two staged files (the index and the intent), each synced
	// once; the staging folder after the staged files, after the intent and after
	// its removal; the session folder after the commit.
	count := func(entry string) (n int) {
		for _, e := range log {
			if e == entry || (strings.HasSuffix(entry, " ") && strings.HasPrefix(e, entry)) {
				n++
			}
		}
		return n
	}
	if got := count("syncfile "); got != 2 {
		t.Errorf("%d file syncs, want 2:\n  %s", got, strings.Join(log, "\n  "))
	}
	if got := count("syncdir " + stagingDir); got != 3 {
		t.Errorf("%d syncs of .staging/, want 3:\n  %s", got, strings.Join(log, "\n  "))
	}
	if got := count("syncdir ."); got != 1 {
		t.Errorf("%d syncs of the session folder, want 1:\n  %s", got, strings.Join(log, "\n  "))
	}
}

// The first write into a folder that has no .staging/ yet makes it and syncs
// the folder that gained it.
func TestTheFirstWriteSyncsTheFolderThatGainedStaging(t *testing.T) {
	sessionSandbox(t)
	h := openOrFatal(t)
	os.Remove(filepath.Join(scratchDir(), stagingDir)) // the first generation's write made it, empty
	var log []string
	fsTrace = func(op, p string) { log = append(log, op+" "+p) }
	t.Cleanup(func() { fsTrace = nil })
	if err := h.Write(fullIndexSession()); err != nil {
		t.Fatal(err)
	}
	if bad := assertDurable(log); len(bad) != 0 {
		t.Errorf("not durable: %v", bad)
	}
	if !slices.Contains(log, "mkdir "+stagingDir) {
		t.Errorf("no .staging/ made: %v", log)
	}
}

// The check itself fails on logs that break each rule: a check that cannot
// fail proves nothing.
func TestAssertDurableFailsOnEachBrokenRule(t *testing.T) {
	good := []string{
		"create .staging/i-1", "syncfile .staging/i-1", "syncdir .staging",
		"create .staging/n-1", "syncfile .staging/n-1", "rename .staging/n-1>.staging/intent", "syncdir .staging",
		"rename .staging/i-1>index", "syncdir .",
		"remove .staging/intent", "syncdir .staging",
	}
	if bad := assertDurable(good); len(bad) != 0 {
		t.Fatalf("the model log is refused: %v", bad)
	}
	for name, log := range map[string][]string{
		"a file renamed before it is synced": without(good, "syncfile .staging/i-1"),
		"the session folder not synced":      without(good, "syncdir ."),
		"the last staging sync missing":      good[:len(good)-1],
		"no sync after the intent":           append(append([]string{}, good[:6]...), good[7:]...),
	} {
		if bad := assertDurable(log); len(bad) == 0 {
			t.Errorf("%s: accepted", name)
		}
	}
}

func without(log []string, entry string) []string {
	var out []string
	for _, e := range log {
		if e != entry {
			out = append(out, e)
		}
	}
	return out
}

// A failing file sync fails the write and leaves the session settled: nothing
// is committed, and the next open finds the old index.
func TestAFailedFileSyncCommitsNothing(t *testing.T) {
	sessionSandbox(t)
	h := openOrFatal(t)
	if err := h.Write(fullIndexSession()); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Join(scratchDir(), indexFile))
	fsyncFile = func(*os.File) error { return syscall.EIO }
	t.Cleanup(func() { fsyncFile = func(f *os.File) error { return f.Sync() } })
	if err := h.Write(helperNewSession()); err == nil {
		t.Fatal("a failed sync did not fail the write")
	}
	fsyncFile = func(f *os.File) error { return f.Sync() }
	after, _ := os.ReadFile(filepath.Join(scratchDir(), indexFile))
	if string(after) != string(before) {
		t.Error("the index changed although its file could not be synced")
	}
	if err := h.Write(helperNewSession()); err != nil {
		t.Errorf("the window cannot write again: %v", err)
	}
}

// ---- recovery removes the staged file an intent names ---------------------

// A child is killed after its staged file is written and before the commit
// point. A fresh process then runs recovery under the lock. While the intent is
// live and recovery has not begun, the staged file it names is kept; once
// recovery has handled the intent's operation, and before it drops the intent
// or sweeps .staging/, that file is gone. The sweep after the intent would
// remove the file anyway, so the check is made at the seam between the two.
func TestRecoveryRemovesTheStagedFileOfARolledBackTransaction(t *testing.T) {
	sessionSandbox(t)
	h := openOrFatal(t)
	if err := h.Write(fullIndexSession()); err != nil {
		t.Fatal(err)
	}
	h.Close()

	if out, killed, code := runHelper(t, "write", "intent-synced"); !killed {
		t.Fatalf("the write was not killed before the commit point (exit %d, said %q)", code, out)
	}
	staging := filepath.Join(scratchDir(), stagingDir)
	raw, err := os.ReadFile(filepath.Join(scratchDir(), intentFile))
	if err != nil {
		t.Fatalf("no live intent after the kill: %v", err)
	}
	ops, err := parseIntent(raw)
	if err != nil || len(ops) != 1 {
		t.Fatalf("the intent does not parse to one operation: %v %v", ops, err)
	}
	staged := filepath.Join(scratchDir(), ops[0].from)
	if _, err := os.Lstat(staged); err != nil {
		t.Fatalf("the child's staged file %s is not there after the kill: %v", ops[0].from, err)
	}

	// Recovery has not run: the file a live intent names is kept.
	if out, killed, code := runHelper(t, "open", "recovery-start"); !killed {
		t.Fatalf("recovery was not killed at its start (exit %d, said %q)", code, out)
	}
	if _, err := os.Lstat(staged); err != nil {
		t.Errorf("the staged file a live intent names was removed before recovery handled it: %v", err)
	}

	// Recovery has rolled the operation back and not yet dropped the intent.
	if out, killed, code := runHelper(t, "open", "recovery-op"); !killed {
		t.Fatalf("recovery was not killed after its operation (exit %d, said %q)", code, out)
	}
	if _, err := os.Lstat(filepath.Join(scratchDir(), intentFile)); err != nil {
		t.Fatalf("the intent is gone at the seam where it must still be live: %v", err)
	}
	if _, err := os.Lstat(staged); !os.IsNotExist(err) {
		t.Errorf("recovery rolled the transaction back and left its staged file %s (%v)", ops[0].from, err)
	}

	// A last process finishes: .staging/ holds nothing of the transaction.
	if out, killed, code := runHelper(t, "open", ""); killed || code != 0 || !strings.HasPrefix(out, "opened\n") {
		t.Fatalf("a fresh process could not open: killed %v exit %d said %q", killed, code, out)
	}
	if left, _ := os.ReadDir(staging); len(left) != 0 {
		t.Errorf(".staging/ still holds %d entries after recovery", len(left))
	}
}
