package store

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// A pool chart as the store tests use it: the store never parses a chart, so
// the text only has to look like one to testCheck.
const (
	poolA = "@AI\n-zi \"Anna\" \"Bremen\"\n-qb 3 4 1990 12:00 ST 1:00E 8:48E 53:04N\n"
	poolB = "@AI\n-zi \"Anna\" \"Hamburg\"\n-qb 3 4 1990 12:00 ST 1:00E 10:00E 53:33N\n"
)

// testCheck is the store tests' stand-in for Astrolog's read: it reads the
// staged file and wants a chart header.
func testCheck(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !bytes.HasPrefix(b, []byte("@AI")) {
		return errors.New("not a chart")
	}
	return nil
}

func writePool(t *testing.T, name, content string) {
	t.Helper()
	dir := ChartsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// poolSnapshot is every name, mode, size, mtime and byte of the charts folder
// and of the folder itself: what a write or a chmod would change.
func poolSnapshot(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	err := filepath.Walk(ChartsDir(), func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(ChartsDir(), p)
		fmt.Fprintf(&b, "%s %s %d %d", rel, fi.Mode(), fi.Size(), fi.ModTime().UnixNano())
		if fi.Mode().IsRegular() {
			c, _ := os.ReadFile(p)
			b.Write(c)
		}
		b.WriteString("\n")
		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return b.String()
}

func admitOrFatal(t *testing.T, h *SessionHandle, name string) CopyEntry {
	t.Helper()
	c, err := h.Admit(name, testCheck)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func readCopy(t *testing.T, c CopyEntry) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(scratchDir(), c.File))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// ---- the copy and its origin ---------------------------------------------

// Step 2: a pool chart enters the session as a copy whose index line holds its
// origin, the pool file's name and checksum; the pool is read only.
func TestTheCopyIsLinkedToItsOriginByNameAndChecksum(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	pool := poolSnapshot(t)
	h := openOrFatal(t)
	c := admitOrFatal(t, h, "anna.as")
	if c.OriginFile != "anna.as" || c.OriginSum != SumOf([]byte(poolA)) || !copyFilePattern.MatchString(c.File) {
		t.Errorf("entry = %+v", c)
	}
	if got := readCopy(t, c); got != poolA {
		t.Errorf("the copy holds %q", got)
	}
	if fi, _ := os.Stat(filepath.Join(scratchDir(), c.File)); fi.Mode().Perm() != 0o600 {
		t.Errorf("copy mode = %v, want 0600", fi.Mode().Perm())
	}
	// A fresh window reads the same link from the index.
	h.Close()
	h2 := openOrFatal(t)
	if got, ok := h2.CopyOf("anna.as"); !ok || got != c {
		t.Errorf("after a restart: %+v %v, want %+v", got, ok, c)
	}
	if after := poolSnapshot(t); after != pool {
		t.Errorf("the pool changed:\nbefore %s\nafter  %s", pool, after)
	}
}

// One copy per pool file: the chart opened again takes the copy it has.
func TestOpeningTheSameChartTwiceMakesOneCopy(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	h := openOrFatal(t)
	a := admitOrFatal(t, h, "anna.as")
	b := admitOrFatal(t, h, "anna.as")
	if a != b || len(h.Session().Copies) != 1 {
		t.Errorf("two copies: %+v %+v (%d in the index)", a, b, len(h.Session().Copies))
	}
	entries, _ := os.ReadDir(scratchDir())
	n := 0
	for _, e := range entries {
		if copyFilePattern.MatchString(e.Name()) {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d chart files in the folder, want 1", n)
	}
}

// A copy Astrolog cannot read is refused and the pool is untouched; nothing is
// left in the session.
func TestACopyTheCheckRefusesIsRefusedAndNothingStays(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	pool := poolSnapshot(t)
	h := openOrFatal(t)
	before := treeSnapshot(t, scratchDir())
	bad := errors.New("Astrolog cannot read it")
	_, err := h.Admit("anna.as", func(string) error { return bad })
	if !errors.Is(err, bad) {
		t.Fatalf("err = %v", err)
	}
	if len(h.Session().Copies) != 0 {
		t.Error("a refused copy is in the index")
	}
	entries, _ := os.ReadDir(filepath.Join(scratchDir(), stagingDir))
	if len(entries) != 0 {
		t.Errorf(".staging/ holds %d entries", len(entries))
	}
	if after := treeSnapshot(t, scratchDir()); after != before {
		t.Errorf("the session changed:\n%s\n%s", before, after)
	}
	if poolSnapshot(t) != pool {
		t.Error("the pool changed")
	}
}

// The check reads the STAGED file: the bytes it is shown are the bytes that are
// published.
func TestOnlyTheCheckedBytesAreCommitted(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	h := openOrFatal(t)
	var seen string
	_, err := h.Admit("anna.as", func(p string) error {
		if !strings.HasPrefix(p, filepath.Join(scratchDir(), stagingDir)+string(filepath.Separator)) {
			return fmt.Errorf("the check was given %s, not a staged file", p)
		}
		b, err := os.ReadFile(p)
		seen = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	c, _ := h.CopyOf("anna.as")
	if seen != poolA || readCopy(t, c) != seen {
		t.Errorf("checked %q, published %q", seen, readCopy(t, c))
	}
	// A staged file changed after it was staged does not reach the session.
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	h = openOrFatal(t)
	if _, err := h.Admit("anna.as", func(p string) error {
		return os.WriteFile(p, []byte("@AI\nother\n"), 0o600)
	}); err == nil {
		t.Error("a staged file changed during the check was published")
	}
	if len(h.Session().Copies) != 0 {
		t.Error("a copy is in the index")
	}
	// Nothing was committed: a fresh window opens the session, with no copy.
	h.Close()
	h2 := openOrFatal(t)
	if len(h2.Session().Copies) != 0 {
		t.Error("a copy is in the index after a restart")
	}
}

// ---- read stability (acceptance 5) ---------------------------------------

// A pool file that changes between the first read and the read after staging is
// read again; the copy holds the version that stayed still.
func TestACopyIsTakenOnlyAfterAStableRead(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	h := openOrFatal(t)
	var n atomic.Int32
	txnSeam = func(name string) {
		if name == "copy-staged" && n.Add(1) == 1 {
			time.Sleep(10 * time.Millisecond)
			writePool(t, "anna.as", poolB)
		}
	}
	t.Cleanup(func() { txnSeam = nil })
	c := admitOrFatal(t, h, "anna.as")
	if got := readCopy(t, c); got != poolB || c.OriginSum != SumOf([]byte(poolB)) {
		t.Errorf("the copy holds %q (origin %s)", got, c.OriginSum)
	}
	if n.Load() != 2 {
		t.Errorf("%d reads, want 2 (one retry)", n.Load())
	}
	if left, _ := os.ReadDir(filepath.Join(scratchDir(), stagingDir)); len(left) != 0 {
		t.Errorf(".staging/ holds %d entries", len(left))
	}
}

// A file that never holds still is refused after three tries, and nothing
// stays.
func TestAPoolFileThatKeepsChangingIsRefusedAfterThreeTries(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	h := openOrFatal(t)
	var n atomic.Int32
	txnSeam = func(name string) {
		if name == "copy-staged" {
			k := n.Add(1)
			time.Sleep(10 * time.Millisecond)
			writePool(t, "anna.as", poolA+strings.Repeat("x", int(k)))
		}
	}
	t.Cleanup(func() { txnSeam = nil })
	before := treeSnapshot(t, scratchDir())
	if _, err := h.Admit("anna.as", testCheck); !errors.Is(err, ErrPoolUnstable) {
		t.Fatalf("err = %v, want ErrPoolUnstable", err)
	}
	if n.Load() != 3 {
		t.Errorf("%d tries, want 3", n.Load())
	}
	if len(h.Session().Copies) != 0 {
		t.Error("a copy was taken")
	}
	txnSeam = nil
	if after := treeSnapshot(t, scratchDir()); after != before {
		t.Errorf("the session changed:\n%s\n%s", before, after)
	}
}

// A change during the read itself (between the two stats of one read) is an
// unstable read, not a torn copy.
func TestAChangeDuringTheReadIsAnUnstableRead(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	poolReadHook = func() { writePool(t, "anna.as", poolA+"more\n") }
	t.Cleanup(func() { poolReadHook = nil })
	if _, err := ReadPoolFile(ChartsDir(), "anna.as"); !errors.Is(err, ErrPoolUnstable) {
		t.Errorf("err = %v, want ErrPoolUnstable", err)
	}
}

func TestThePoolReadFollowsNoLinkAndTakesOnlyOneName(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	if err := os.Symlink("anna.as", filepath.Join(ChartsDir(), "link.as")); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadPoolFile(ChartsDir(), "link.as"); err == nil {
		t.Error("a link was read")
	}
	for _, n := range []string{"../x", "a/b", "", ".", "..", ".hidden"} {
		if _, err := ReadPoolFile(ChartsDir(), n); err == nil {
			t.Errorf("%q was read", n)
		}
	}
}

// ---- the index lines -----------------------------------------------------

func TestIndexRoundTripKeepsCopiesAndRevisions(t *testing.T) {
	s := fullIndexSession()
	f1, f2 := "c_"+strings.Repeat("a", 32)+".as", "c_"+strings.Repeat("b", 32)+".as"
	s.Copies = []CopyEntry{
		{File: f1, OriginFile: "anna.as", OriginSum: SumOf([]byte("a"))},
		{File: f2, OriginFile: "Ann: \"x\".as", OriginSum: SumOf([]byte("b"))},
	}
	s.Revisions = []RevisionEntry{{ID: "r_" + strings.Repeat("c", 32), Of: f1, Sum: SumOf([]byte("old"))}}
	text := formatIndex(s)
	got, err := parseIndex([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Copies, s.Copies) || !slices.Equal(got.Revisions, s.Revisions) {
		t.Errorf("got %+v / %+v", got.Copies, got.Revisions)
	}
	if !slices.Equal(got.Drawn, s.Drawn) || !slices.Equal(got.Actions, s.Actions) {
		t.Errorf("drawn or actions lost: %v %v", got.Drawn, got.Actions)
	}
	for name, bad := range map[string]string{
		"a cut entry":        strings.Replace(text, "    origin-sum: "+s.Copies[1].OriginSum+"\n", "", 1),
		"an unknown key":     strings.Replace(text, "    of: "+f1+"\n", "    of: "+f1+"\n    extra: 1\n", 1),
		"a bad file name":    strings.Replace(text, f2, "c_zz.as", 1),
		"a revision of none": strings.Replace(text, "    of: "+f1+"\n", "    of: c_"+strings.Repeat("d", 32)+".as\n", 1),
		"two of one origin":  strings.Replace(text, `"Ann: \"x\".as"`, "anna.as", 1),
	} {
		if _, err := parseIndex([]byte(bad)); err == nil {
			t.Errorf("%s: read whole", name)
		}
	}
}

// The index a caller writes cannot drop or invent a copy: the handle's own stand.
func TestAWriteKeepsTheHandlesCopies(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	h := openOrFatal(t)
	c := admitOrFatal(t, h, "anna.as")
	s := fullIndexSession()
	s.Copies = []CopyEntry{{File: "c_" + strings.Repeat("e", 32) + ".as", OriginFile: "x.as", OriginSum: SumOf(nil)}}
	if err := h.Write(s); err != nil {
		t.Fatal(err)
	}
	if got := h.Session().Copies; len(got) != 1 || got[0] != c {
		t.Errorf("copies after a write: %+v", got)
	}
}

// ---- intent -------------------------------------------------------------

func TestIntentRoundTripsTheNewOpsAndRefusesAnyOther(t *testing.T) {
	sum := SumOf([]byte("x"))
	other := SumOf([]byte("y"))
	idx := intentOp{kind: opReplaceIndex, from: ".staging/i-aa", sum: sum, base: other}
	pub := intentOp{kind: opPublish, from: ".staging/c-bb", to: "c_" + strings.Repeat("1", 32) + ".as", sum: sum, origin: "616e6e61", osum: sum}
	swp := intentOp{kind: opSwap, from: ".staging/c-cc", to: pub.to, sum: sum, was: other, rev: ".revisions/r_" + strings.Repeat("2", 32), osum: sum}
	in := []intentOp{idx, pub, swp}
	got, err := parseIntent([]byte(formatIntent(in)))
	if err != nil || !slices.Equal(got, in) {
		t.Fatalf("round trip: %v %+v", err, got)
	}
	text := formatIntent(in)
	for name, bad := range map[string]string{
		"an unknown op":           strings.Replace(text, "op: swap", "op: remove", 1),
		"a publish first":         "intent: 1\nop: publish from=.staging/c-bb to=" + pub.to + " sum=" + sum + " origin=616e osum=" + sum + "\nend\n",
		"a path out of the place": strings.Replace(text, "to="+pub.to+" sum="+sum+" origin", "to=../x sum="+sum+" origin", 1),
		"a swap to itself":        strings.Replace(text, "was="+other, "was="+sum, 1),
		"a revision elsewhere":    strings.Replace(text, ".revisions/r_", "r_", 1),
		"a second replace-index":  text + "",
	} {
		if bad == text {
			continue
		}
		if _, err := parseIntent([]byte(bad)); err == nil {
			t.Errorf("%s: read", name)
		}
	}
}

// ---- open refuses a folder the index does not describe --------------------

func TestOpenRefusesAStrayOrMissingChartFile(t *testing.T) {
	for name, damage := range map[string]func(c CopyEntry){
		"a chart file the index does not name": func(CopyEntry) {
			os.WriteFile(filepath.Join(scratchDir(), "c_"+strings.Repeat("f", 32)+".as"), []byte(poolA), 0o600)
		},
		"a stray file in .revisions/": func(CopyEntry) {
			os.Mkdir(filepath.Join(scratchDir(), revisionsDir), 0o700)
			os.WriteFile(filepath.Join(scratchDir(), revisionsDir, "r_"+strings.Repeat("f", 32)), []byte("x"), 0o400)
		},
		"a name no build writes": func(CopyEntry) { os.WriteFile(filepath.Join(scratchDir(), "notes.txt"), []byte("x"), 0o600) },
	} {
		t.Run(name, func(t *testing.T) {
			sessionSandbox(t)
			writePool(t, "anna.as", poolA)
			h := openOrFatal(t)
			c := admitOrFatal(t, h, "anna.as")
			h.Close()
			damage(c)
			if k := openKind(t); k != OpenIndex {
				t.Errorf("kind = %v, want OpenIndex", k)
			}
		})
	}
}

// A refused start for a name this build does not know changes nothing: the
// name is judged by its pattern BEFORE recovery runs, so debris stays.
func TestAnUnknownNameIsRefusedBeforeRecoveryTouchesStaging(t *testing.T) {
	sessionSandbox(t)
	openOrFatal(t).Close()
	os.WriteFile(filepath.Join(scratchDir(), "c_nothex.as"), []byte("x"), 0o600)
	debris := filepath.Join(scratchDir(), stagingDir, "i-debris")
	os.WriteFile(debris, []byte("half"), 0o600)
	if k := openKind(t); k != OpenIndex {
		t.Fatalf("kind = %v", k)
	}
	if _, err := os.Lstat(debris); err != nil {
		t.Errorf("a refused start swept staging: %v", err)
	}
}

// A hard link to a chart file is not a chart file of its own.
func TestACopyThatIsLinkedTwiceIsRefused(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	h := openOrFatal(t)
	c := admitOrFatal(t, h, "anna.as")
	h.Close()
	if err := os.Link(filepath.Join(scratchDir(), c.File), filepath.Join(t.TempDir(), "second")); err != nil {
		t.Skip("no hard links here")
	}
	// The start refuses it.
	if k := openKind(t); k != OpenIndex {
		t.Errorf("kind = %v, want OpenIndex", k)
	}
}

// ---- the pool is never written ------------------------------------------

// Every step-2 path that touches the pool leaves it as it was: names, modes,
// sizes, mtimes, the folder's own, and every byte.
func TestThePoolIsNotWrittenByAnyStepTwoPath(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	writePool(t, "bob.as", poolB)
	os.Chmod(filepath.Join(ChartsDir(), "bob.as"), 0o666) // wide: it must stay wide
	pool := poolSnapshot(t)
	h := openOrFatal(t)
	check := func(step string) {
		t.Helper()
		if got := poolSnapshot(t); got != pool {
			t.Errorf("%s changed the pool:\nbefore %s\nafter  %s", step, pool, got)
		}
	}
	admitOrFatal(t, h, "anna.as")
	check("a copy")
	admitOrFatal(t, h, "anna.as")
	check("a copy again")
	if _, err := h.Admit("bob.as", func(string) error { return errors.New("no") }); err == nil {
		t.Fatal("a refused check admitted")
	}
	check("a refused copy")
	h.PoolChanges()
	check("a look for changes")
	// A rename of an open chart: the copy is rewritten, the pool is not.
	cp, _ := h.CopyOf("anna.as")
	if err := h.Rewrite(cp.File, SumOf([]byte(poolA)), []byte(poolB), testCheck); err != nil {
		t.Fatal(err)
	}
	check("a rewrite of the copy")
	h.Close()
	openOrFatal(t)
	check("a start")
}

func TestCopyByFileFindsTheCopyOfAFile(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	h := openOrFatal(t)
	c := admitOrFatal(t, h, "anna.as")
	if got, ok := h.CopyByFile(c.File); !ok || got != c {
		t.Errorf("CopyByFile = %+v %v", got, ok)
	}
	if _, ok := h.CopyByFile("anna.as"); ok {
		t.Error("a pool name was taken for a copy's file")
	}
}

// A charts folder that existed at start stays the one fixed then: a folder
// put at its path afterwards is never read.
func TestAChartsFolderThatExistedAtStartStaysFixed(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	h := openOrFatal(t)
	dir := ChartsDir()
	if err := os.Rename(dir, dir+".old"); err != nil {
		t.Fatal(err)
	}
	writePool(t, "anna.as", poolB)
	c := admitOrFatal(t, h, "anna.as")
	if got := readCopy(t, c); got != poolA {
		t.Errorf("the copy holds %q, want the bytes of the folder fixed at start", got)
	}
}
