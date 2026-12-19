package store

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// The index something else wrote while this window held the session is
// replaced by the window's write and kept whole (decision 0115).

const elsewhereIndex = "version: 1\nname: scratch\nfloating:\n  selected: true\n"

// replaceOutside writes text as the index the way an editor or a sync tool
// does: a new file, open to all, renamed over it.
func replaceOutside(t *testing.T, text string) {
	t.Helper()
	tmp := filepath.Join(scratchDir(), "outside.tmp")
	if err := os.WriteFile(tmp, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, testIndexPath()); err != nil {
		t.Fatal(err)
	}
}

// keptFiles are the files in .revisions/replaced, by name.
func keptFiles(t *testing.T) map[string]string {
	t.Helper()
	dir := filepath.Join(scratchDir(), replacedDir)
	es, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, e := range es {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out[e.Name()] = string(b)
	}
	return out
}

// oneKept is the one kept file, which must hold want; its name is returned.
func oneKept(t *testing.T, want string) string {
	t.Helper()
	kept := keptFiles(t)
	if len(kept) != 1 {
		t.Fatalf("%d files kept, want 1: %v", len(kept), kept)
	}
	for name, b := range kept {
		if b != want {
			t.Errorf("the kept file %s holds\n%s\nwant\n%s", name, b, want)
		}
		if !keptPattern.MatchString(name) {
			t.Errorf("the kept file's name %q is not a kept index's", name)
		}
		return name
	}
	return ""
}

func indexIs(t *testing.T, want Session) {
	t.Helper()
	if b, _ := os.ReadFile(testIndexPath()); string(b) != writtenIndex(want) {
		t.Errorf("the index is\n%s\nwant the window's\n%s", b, writtenIndex(want))
	}
}

// writtenIndex is the index a handle with nothing set aside writes for s: a
// write keeps the handle's own aside, and stamps `left:` with this test
// binary's clock (left_clock_test.go).
func writtenIndex(s Session) string {
	s.Aside, s.Left = nil, time.Time{}
	return formatIndex(s)
}

func stagingEmpty(t *testing.T) {
	t.Helper()
	if left, _ := os.ReadDir(filepath.Join(scratchDir(), stagingDir)); len(left) != 0 {
		t.Errorf("%d files left in .staging/", len(left))
	}
}

// An outside write between two writes of the window: the next write goes
// ahead, the outside index is kept byte for byte, private, and named until the
// Log says it; the window writes on, and nothing is kept twice.
func TestAnIndexChangedOutsideIsReplacedAndKept(t *testing.T) {
	sessionSandbox(t)
	h := openOrFatal(t)
	if err := h.Write(fullIndexSession()); err != nil {
		t.Fatal(err)
	}
	replaceOutside(t, elsewhereIndex)
	mine := fullIndexSession()
	mine.FloatingBodies = []string{"Sun"}
	if err := h.Write(mine); err != nil {
		t.Fatalf("the write over an outside index answered %v, want it written", err)
	}
	indexIs(t, mine)
	name := oneKept(t, elsewhereIndex)
	if !strings.HasSuffix(name, unseenExt) {
		t.Errorf("the kept file %q is not marked as not yet said", name)
	}
	st, err := os.Stat(filepath.Join(scratchDir(), replacedDir, name))
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Errorf("the kept file is %v, want 0600", st.Mode().Perm())
	}
	stagingEmpty(t)
	if got := h.Unseen(); !slices.Equal(got, []string{replacedDir + "/" + name}) {
		t.Fatalf("Unseen = %v, want the kept file", got)
	}

	mine.FloatingBodies = []string{"Moon"}
	if err := h.Write(mine); err != nil {
		t.Fatalf("the next write answered %v", err)
	}
	oneKept(t, elsewhereIndex)

	// A second outside index is kept beside the first.
	second := strings.Replace(elsewhereIndex, "true", "false", 1)
	replaceOutside(t, second)
	mine.FloatingBodies = []string{"Mars"}
	if err := h.Write(mine); err != nil {
		t.Fatal(err)
	}
	if kept := keptFiles(t); len(kept) != 2 || !slices.Contains(mapValues(kept), elsewhereIndex) || !slices.Contains(mapValues(kept), second) {
		t.Fatalf("kept %v, want both outside indexes", kept)
	}
	if len(h.Unseen()) != 2 {
		t.Fatalf("Unseen = %v, want both", h.Unseen())
	}
	if err := h.Seen(h.Unseen()); err != nil {
		t.Fatal(err)
	}
	if got := h.Unseen(); len(got) != 0 {
		t.Errorf("Unseen after Seen = %v", got)
	}
	if b, err := os.ReadFile(filepath.Join(scratchDir(), replacedDir, strings.TrimSuffix(name, unseenExt))); err != nil || string(b) != elsewhereIndex {
		t.Errorf("the said file %s: %q, %v", strings.TrimSuffix(name, unseenExt), b, err)
	}
	h.Close()
	h2 := openOrFatal(t)
	if got := h2.Unseen(); len(got) != 0 {
		t.Errorf("a file already said is said again at the start: %v", got)
	}
}

// A replacement at quit: the window ends before the Log says it, and the next
// start names it.
func TestAKeptIndexNotYetSaidIsNamedAtTheNextStart(t *testing.T) {
	sessionSandbox(t)
	h := openOrFatal(t)
	if err := h.Write(fullIndexSession()); err != nil {
		t.Fatal(err)
	}
	replaceOutside(t, elsewhereIndex)
	if err := h.Write(helperNewSession()); err != nil {
		t.Fatal(err)
	}
	name := oneKept(t, elsewhereIndex)
	h.Close()
	h2 := openOrFatal(t)
	if got := h2.Unseen(); !slices.Equal(got, []string{replacedDir + "/" + name}) {
		t.Errorf("the next start's Unseen = %v, want the kept file", got)
	}
}

// The outside write lands at the last moments before the commit point, after
// every look the writer takes: the exchange takes it out and it is kept.
func TestAnOutsideWriteAtTheCommitPointIsKept(t *testing.T) {
	needExchange(t)
	for _, at := range []string{"intent-synced", "before-exchange"} {
		t.Run(at, func(t *testing.T) {
			sessionSandbox(t)
			h := openOrFatal(t)
			if err := h.Write(fullIndexSession()); err != nil {
				t.Fatal(err)
			}
			txnSeam = func(name string) {
				if name == at {
					os.WriteFile(testIndexPath(), []byte(elsewhereIndex), 0o600)
				}
			}
			t.Cleanup(func() { txnSeam = nil })
			if err := h.Write(helperNewSession()); err != nil {
				t.Fatalf("the write answered %v", err)
			}
			txnSeam = nil
			indexIs(t, helperNewSession())
			oneKept(t, elsewhereIndex)
			stagingEmpty(t)
			if len(h.Unseen()) != 1 {
				t.Errorf("Unseen = %v, want the kept file", h.Unseen())
			}
		})
	}
}

// A kill at each step of a write that keeps an outside index, then a start,
// and for the first a kill of that start's recovery at each keep step too: the
// window's index stands, and the outside one is kept exactly once.
func TestAKillWhileKeepingLeavesTheWindowsIndexAndTheOutsideOneKept(t *testing.T) {
	needExchange(t)
	type run struct{ write, recovery string }
	var runs []run
	for _, s := range append([]string{"exchanged"}, keepSeams...) {
		runs = append(runs, run{s, ""})
	}
	runs = append(runs, run{"committed", ""}, run{"commit-synced", ""}, run{"intent-removed", ""})
	// Killed before the exchange, and its recovery killed after it removed the
	// staged file: the change never happened, and the start still opens.
	runs = append(runs, run{"before-exchange", ""}, run{"before-exchange", "recovery-op"})
	for _, s := range keepSeams {
		runs = append(runs, run{"exchanged", s})
	}
	for _, r := range runs {
		t.Run(r.write+"/"+r.recovery, func(t *testing.T) {
			crashSyncsOff(t)
			keepAfterKill(t, r.write, r.recovery)
		})
	}
	// Once with the flushes on, at the move itself.
	t.Run("kept/flushes-on", func(t *testing.T) { keepAfterKill(t, "kept", "") })
}

func keepAfterKill(t *testing.T, writeSeam, recoverySeam string) {
	t.Helper()
	sessionSandbox(t)
	h := openOrFatal(t)
	if err := h.Write(fullIndexSession()); err != nil {
		t.Fatal(err)
	}
	h.Close()
	t.Setenv("SEXTILE_TEST_OUTSIDE", elsewhereIndex)
	if out, killed, code := runHelper(t, "write", writeSeam); !killed {
		t.Fatalf("the write was not killed at %s (exit %d, said %q)", writeSeam, code, out)
	}
	t.Setenv("SEXTILE_TEST_OUTSIDE", "")
	if recoverySeam != "" {
		if out, killed, code := runHelper(t, "open", recoverySeam); !killed {
			t.Fatalf("recovery was not killed at %s (exit %d, said %q)", recoverySeam, code, out)
		}
	}
	openClean(t, writeSeam+"/"+recoverySeam)
	h2 := openOrFatal(t)
	if writeSeam == "before-exchange" {
		// Not committed: the outside index stands, nothing is kept.
		if b, _ := os.ReadFile(testIndexPath()); string(b) != elsewhereIndex {
			t.Errorf("the outside index does not stand:\n%s", b)
		}
		if kept := keptFiles(t); len(kept) != 0 {
			t.Errorf("kept %v", kept)
		}
		stagingEmpty(t)
		return
	}
	indexIs(t, helperNewSession())
	name := oneKept(t, elsewhereIndex)
	stagingEmpty(t)
	if got := h2.Unseen(); !slices.Equal(got, []string{replacedDir + "/" + name}) {
		t.Errorf("Unseen = %v, want the kept file", got)
	}
	if err := h2.Write(fullIndexSession()); err != nil {
		t.Errorf("the next window cannot write: %v", err)
	}
}

// An intent from the build before keep: the outside index is put back and the
// change dropped, as that build did.
func TestAnIntentWithoutKeepPutsTheOutsideIndexBack(t *testing.T) {
	needExchange(t)
	sessionSandbox(t)
	h := openOrFatal(t)
	if err := h.Write(fullIndexSession()); err != nil {
		t.Fatal(err)
	}
	h.Close()
	base := SumOf([]byte(formatIndex(fullIndexSession())))
	// The state that build left after its exchange: the new index in place, the
	// outside one at the staged name, an intent with three fields.
	newText := formatIndex(helperNewSession())
	os.WriteFile(testIndexPath(), []byte(newText), 0o600)
	staged := stagingDir + "/i-0123456789abcdef"
	os.WriteFile(filepath.Join(scratchDir(), staged), []byte(elsewhereIndex), 0o600)
	intent := "intent: 1\nop: replace-index from=" + staged + " sum=" + SumOf([]byte(newText)) + " base=" + base + "\nend\n"
	os.WriteFile(filepath.Join(scratchDir(), intentFile), []byte(intent), 0o600)

	h2 := openOrFatal(t)
	if b, _ := os.ReadFile(testIndexPath()); string(b) != elsewhereIndex {
		t.Errorf("the outside index was not put back:\n%s", b)
	}
	if kept := keptFiles(t); len(kept) != 0 {
		t.Errorf("an intent without keep kept %v", kept)
	}
	stagingEmpty(t)
	if len(h2.Unseen()) != 0 {
		t.Errorf("Unseen = %v", h2.Unseen())
	}
}

// The keep is a file and folders that reach the disk: every file synced before
// its final name, every changed folder after its last change.
func TestAWriteThatKeepsIsDurable(t *testing.T) {
	needExchange(t)
	sessionSandbox(t)
	h := openOrFatal(t)
	if err := h.Write(fullIndexSession()); err != nil {
		t.Fatal(err)
	}
	replaceOutside(t, elsewhereIndex)
	var log []string
	fsTrace = func(op, p string) { log = append(log, op+" "+p) }
	t.Cleanup(func() { fsTrace = nil })
	if err := h.Write(helperNewSession()); err != nil {
		t.Fatal(err)
	}
	if bad := assertDurable(log); len(bad) != 0 {
		t.Errorf("not durable: %v\nlog:\n  %s", bad, strings.Join(log, "\n  "))
	}
	// The outside index, at the staged name after the exchange, is flushed
	// before it is moved: a flush of that name before the exchange was of the
	// window's bytes.
	ex := slices.IndexFunc(log, func(e string) bool {
		return strings.HasPrefix(e, "rename .staging/i-") && strings.HasSuffix(e, ">"+indexFile)
	})
	if ex < 0 {
		t.Fatalf("no exchange in the log:\n  %s", strings.Join(log, "\n  "))
	}
	staged := strings.TrimSuffix(strings.TrimPrefix(log[ex], "rename "), ">"+indexFile)
	mv := slices.IndexFunc(log, func(e string) bool { return strings.HasPrefix(e, "rename "+staged+">"+replacedDir+"/") })
	fl := slices.Index(log[ex:], "syncfile "+staged)
	if mv < 0 || fl < 0 || ex+fl > mv {
		t.Errorf("the outside index was not flushed between the exchange and its move:\n  %s", strings.Join(log, "\n  "))
	}
}

// A start refuses a .revisions/replaced holding a name this build does not
// make, as it refuses any other unknown file in the session.
func TestAnUnknownFileAmongTheKeptRefusesTheStart(t *testing.T) {
	sessionSandbox(t)
	h := openOrFatal(t)
	if err := h.Write(fullIndexSession()); err != nil {
		t.Fatal(err)
	}
	replaceOutside(t, elsewhereIndex)
	if err := h.Write(helperNewSession()); err != nil {
		t.Fatal(err)
	}
	h.Close()
	os.WriteFile(filepath.Join(scratchDir(), replacedDir, "notes.txt"), []byte("x"), 0o600)
	if oe := openErr(t); !errors.Is(oe, errIndexUnreadable) {
		t.Errorf("refused as %v, want the folder not read", oe.Err)
	}
}

func mapValues(m map[string]string) []string {
	var out []string
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

// The writer dies after its exchange took an outside index out, and before
// the next start the index changes again: back to the window's base, or to a
// third version. The outside index at the staged name is kept either way.
func TestAnOutsideIndexTakenOutIsKeptWhateverTheIndexBecomesBeforeRecovery(t *testing.T) {
	needExchange(t)
	for name, after := range map[string]string{
		"the base again": writtenIndex(fullIndexSession()),
		"a third":        "version: 1\nname: scratch\nfloating:\n  selected: false\n",
	} {
		t.Run(name, func(t *testing.T) {
			crashSyncsOff(t)
			sessionSandbox(t)
			h := openOrFatal(t)
			if err := h.Write(fullIndexSession()); err != nil {
				t.Fatal(err)
			}
			h.Close()
			t.Setenv("SEXTILE_TEST_OUTSIDE", elsewhereIndex)
			killedAt(t, "write", "exchanged")
			t.Setenv("SEXTILE_TEST_OUTSIDE", "")
			replaceOutside(t, after)
			openClean(t, name)
			if b, _ := os.ReadFile(testIndexPath()); string(b) != after {
				t.Errorf("the index is\n%s\nwant what was written last\n%s", b, after)
			}
			oneKept(t, elsewhereIndex)
			stagingEmpty(t)
		})
	}
}

// After a kill once the kept file has its name, the next recovery flushes the
// folder it is in before the intent goes, also once the name has lost .new.
func TestRecoveryFlushesAKeepMadeBeforeAKill(t *testing.T) {
	for _, said := range []bool{false, true} {
		t.Run(map[bool]string{false: "not said", true: "said"}[said], func(t *testing.T) { recoveryFlushesKeep(t, said) })
	}
}

func recoveryFlushesKeep(t *testing.T, said bool) {
	needExchange(t)
	crashSyncsOff(t)
	sessionSandbox(t)
	h := openOrFatal(t)
	if err := h.Write(fullIndexSession()); err != nil {
		t.Fatal(err)
	}
	h.Close()
	t.Setenv("SEXTILE_TEST_OUTSIDE", elsewhereIndex)
	killedAt(t, "write", "kept")
	t.Setenv("SEXTILE_TEST_OUTSIDE", "")
	if said {
		dir := filepath.Join(scratchDir(), replacedDir)
		es, _ := os.ReadDir(dir)
		for _, e := range es {
			os.Rename(filepath.Join(dir, e.Name()), filepath.Join(dir, strings.TrimSuffix(e.Name(), unseenExt)))
		}
	}
	var log []string
	fsTrace = func(op, p string) { log = append(log, op+" "+p) }
	t.Cleanup(func() { fsTrace = nil })
	openOrFatal(t)
	fsTrace = nil
	flushed, removed := slices.Index(log, "syncdir "+replacedDir), slices.Index(log, "remove "+intentFile)
	if flushed < 0 || removed < 0 || flushed > removed {
		t.Errorf("recovery did not flush %s before it removed the intent:\n  %s", replacedDir, strings.Join(log, "\n  "))
	}
	oneKept(t, elsewhereIndex)
}

// An admit dies after its commit point, and before the next start something
// else changes the index it committed. Whether the chart it was publishing
// still belongs cannot be told: the start is refused, as before keep, and the
// staged chart is not discarded.
func TestAnIndexChangedAfterACommittedAdmitKeepsItsStagedChart(t *testing.T) {
	needExchange(t)
	crashSyncsOff(t)
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	t.Setenv("SEXTILE_TEST_POOL", "anna.as")
	openOrFatal(t).Close()
	killedAt(t, "admit", "committed")
	raw, err := os.ReadFile(filepath.Join(scratchDir(), intentFile))
	if err != nil {
		t.Fatal(err)
	}
	ops, err := parseIntent(raw)
	if err != nil || len(ops) < 2 {
		t.Fatalf("intent %q: %v", raw, err)
	}
	replaceOutside(t, elsewhereIndex)
	if oe := openErr(t); oe.Kind != OpenUnfinished {
		t.Errorf("refused as %v (%v), want an unfinished change", oe.Kind, oe.Err)
	}
	if b, err := os.ReadFile(filepath.Join(scratchDir(), ops[1].from)); err != nil || string(b) != poolA {
		t.Errorf("the staged chart: %q, %v", b, err)
	}
}

// A quit before the screen marked a said name on disk: closing the session
// marks it, so the next start does not say it again.
func TestCloseMarksWhatTheLogSaid(t *testing.T) {
	sessionSandbox(t)
	h := openOrFatal(t)
	if err := h.Write(fullIndexSession()); err != nil {
		t.Fatal(err)
	}
	replaceOutside(t, elsewhereIndex)
	if err := h.Write(helperNewSession()); err != nil {
		t.Fatal(err)
	}
	h.Said(h.Unseen())
	h.Close()
	if got := openOrFatal(t).Unseen(); len(got) != 0 {
		t.Errorf("said again at the next start: %v", got)
	}
}

// A Seen still renaming holds Close: the lock is given back only once the
// rename has landed, so it never lands in a session another window opened.
func TestCloseWaitsForASeenStillRenaming(t *testing.T) {
	sessionSandbox(t)
	h := openOrFatal(t)
	if err := h.Write(fullIndexSession()); err != nil {
		t.Fatal(err)
	}
	replaceOutside(t, elsewhereIndex)
	mine := fullIndexSession()
	mine.FloatingBodies = []string{"Sun"}
	if err := h.Write(mine); err != nil {
		t.Fatal(err)
	}
	names := h.Unseen()
	if len(names) != 1 {
		t.Fatalf("Unseen = %v, want one kept file", names)
	}
	prev := renameNoReplaceFn
	t.Cleanup(func() { renameNoReplaceFn = prev })
	entered, release := make(chan struct{}), make(chan struct{})
	heldAtRename := make(chan bool, 1)
	renameNoReplaceFn = func(root *os.Root, a, b string) error {
		if !strings.HasPrefix(a, replacedDir+"/") {
			return prev(root, a, b) // the open's own probe
		}
		close(entered)
		<-release
		other, err := OpenScratch(ChartsDir())
		if err == nil {
			other.Close()
		}
		heldAtRename <- err != nil
		return prev(root, a, b)
	}
	seen := make(chan error, 1)
	go func() { seen <- h.Seen(names) }()
	<-entered
	closed := make(chan struct{})
	go func() { h.Close(); close(closed) }()
	select {
	case <-closed:
		t.Fatal("Close returned while a Seen was still renaming")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	if err := <-seen; err != nil {
		t.Fatal(err)
	}
	<-closed
	if !<-heldAtRename {
		t.Error("the rename landed after the session's lock was given back")
	}
	again, err := OpenScratch(ChartsDir())
	if err != nil {
		t.Fatalf("after Close the session cannot be opened: %v", err)
	}
	again.Close()
}
