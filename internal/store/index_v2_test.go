package store

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// v1Index is a version-1 index as the last version-1 writer wrote it (trunk
// 21066278d97e's formatIndex), with choices, a chart and both kinds of frames.
// It is never made by this build's writer.
const v1Index = `version: 1
name: consult
drawn: Sun,Moon,Pluto
aspects: Conjunction,Trine
view: Second
actions:
  - Choose zodiac
charts:
  - id: fixture-one
    name: Constructed One
    when: "2001-02-03T04:05:00Z"
    place: Test Bay
    country: TS
    lat: 12.34
    lon: 56.78
    tz: Etc/UTC
    selected: true
    bodies: Sun,Moon
floating:
  selected: true
  bodies: Mars
frames:
  - file: a.as
    when: "1995-03-20T10:00:00Z"
    houses: Koch
    from: chosen
    node: true
    lilith: natural
  - slot: floating
    zodiac: sidereal Lahiri
`

// A version-1 file opens as itself, the next write makes it version 2 on disk
// and in the handle, and after a reopen it holds everything it held: written
// out as version 1 again, it is the same bytes.
func TestARealVersion1IndexOpensAndIsWrittenAsVersion2(t *testing.T) {
	sessionSandbox(t)
	openOrFatal(t).Close()
	if err := os.WriteFile(testIndexPath(), []byte(v1Index), 0o600); err != nil {
		t.Fatal(err)
	}
	h := openOrFatal(t)
	s := h.Session()
	if s.Version != indexV1 || len(s.Frames) != 2 || len(s.Slots) != 1 {
		t.Fatalf("the version-1 file opened as version %d with %d frames and %d charts", s.Version, len(s.Frames), len(s.Slots))
	}
	if err := h.Write(s); err != nil {
		t.Fatal(err)
	}
	if v := h.Session().Version; v != IndexVersion {
		t.Errorf("after the write the handle says version %d, want %d", v, IndexVersion)
	}
	h.Close()
	if b, _ := os.ReadFile(testIndexPath()); !strings.HasPrefix(string(b), "version: 2\n") {
		t.Fatalf("the index on disk is not version 2:\n%s", b)
	}
	h = openOrFatal(t)
	defer h.Close()
	if got := formatIndexAs(h.Session(), indexV1); got != v1Index {
		t.Errorf("the rewritten session lost or changed something:\n%s\nwant\n%s", got, v1Index)
	}
}

// asideSetup is a session whose index sets aside one chart naming the copy c,
// with its selection and marks.
func asideSetup(t *testing.T) (c CopyEntry, aside SessionSlot) {
	t.Helper()
	_, c = trashSetup(t)
	h := openOrFatal(t)
	defer h.Close()
	s := h.Session()
	aside = SessionSlot{Chart: s.Slots[len(s.Slots)-1].Chart, Usable: true, Selected: true, Bodies: []string{"Sun", "Mars"}}
	aside.Chart.Name = "Set Aside"
	s.Aside = []SessionSlot{aside}
	s.Slots = s.Slots[:len(s.Slots)-1]
	if err := os.WriteFile(testIndexPath(), []byte(formatIndex(stamped(s, leftNow))), 0o600); err != nil {
		t.Fatal(err)
	}
	return c, aside
}

// A chart set aside survives every write the screen makes, whatever the
// screen hands over or does to the copies it was given, and a reopen.
func TestAChartSetAsideSurvivesEveryWrite(t *testing.T) {
	_, aside := asideSetup(t)
	h := openOrFatal(t)
	got := h.Session()
	if len(got.Aside) != 1 {
		t.Fatalf("the index sets aside %d charts, want 1", len(got.Aside))
	}
	got.Aside[0].Bodies[0] = ""
	got.Aside = nil
	got.FloatingBodies = []string{"Venus"}
	if err := h.Write(got); err != nil {
		t.Fatal(err)
	}
	other := h.Session()
	other.Aside = append(other.Aside, SessionSlot{Chart: fixtureChart(), Usable: true})
	other.FloatingBodies = []string{"Jupiter"}
	if err := h.Write(other); err != nil {
		t.Fatal(err)
	}
	h.Close()
	h = openOrFatal(t)
	defer h.Close()
	if fb := h.Session().FloatingBodies; !slices.Equal(fb, []string{"Jupiter"}) {
		t.Fatalf("the second write did not land: floating bodies %q", fb)
	}
	a := h.Session().Aside
	if len(a) == 1 {
		a[0].Chart.When, aside.Chart.When = a[0].Chart.When.UTC(), aside.Chart.When.UTC()
	}
	if len(a) != 1 || !reflect.DeepEqual(a[0], aside) {
		t.Errorf("after two writes and a reopen the charts set aside are %+v, want only %+v", a, aside)
	}
}

// The copy a chart set aside names stays when the screen leaves it: it is
// that chart's to come back to.
func TestACopyAChartSetAsideNamesStays(t *testing.T) {
	c, _ := asideSetup(t)
	h := openOrFatal(t)
	defer h.Close()
	if out, err := h.LeaveUnchanged(c.File); err != nil || out != StayedAside {
		t.Fatalf("LeaveUnchanged = %v, %v; want StayedAside", out, err)
	}
	if !slices.ContainsFunc(h.Session().Copies, func(e CopyEntry) bool { return e.File == c.File }) {
		t.Error("the copy left the inventory")
	}
	if _, err := os.Stat(filepath.Join(scratchDir(), c.File)); err != nil {
		t.Errorf("the copy is gone: %v", err)
	}
}

// Every index write that changes the session stamps its own time: a write, a
// later write of other content, an admitted copy after that. A write of the
// session as it stands keeps its time. The scratch first made was never left:
// it has no time.
func TestEveryIndexWriteStampsItsTime(t *testing.T) {
	clock := time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)
	old := leftNow
	leftNow = func() time.Time { return clock }
	t.Cleanup(func() { leftNow = old })
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	t.Setenv("SEXTILE_TEST_POOL", "anna.as")
	h := openOrFatal(t)
	if got := h.Session().Left; !got.IsZero() {
		t.Errorf("the scratch first made says left %v, want no time", got)
	}
	other := fullIndexSession()
	other.FloatingBodies = []string{"Venus"}
	for i, write := range []func() error{
		func() error { return h.Write(fullIndexSession()) },
		func() error { return h.Write(other) },
		func() error { _, err := h.Admit("anna.as", testCheck); return err },
	} {
		clock = clock.Add(time.Minute)
		if err := write(); err != nil {
			t.Fatal(err)
		}
		h.Close()
		h = openOrFatal(t)
		if got := h.Session().Left; !got.Equal(clock) {
			t.Errorf("write %d: left %v, want %v", i, got, clock)
		}
	}
	clock = clock.Add(time.Minute)
	stood := h.Session().Left
	onDisk, err := os.ReadFile(testIndexPath())
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Write(h.Session()); err != nil {
		t.Fatal(err)
	}
	if got := h.Session().Left; !got.Equal(stood) {
		t.Errorf("a write of the session as it stands moved left from %v to %v", stood, got)
	}
	if again, err := os.ReadFile(testIndexPath()); err != nil || string(again) != string(onDisk) {
		t.Errorf("a write of the session as it stands changed the index on disk (%v)", err)
	}
	h.Close()
}

// A write whose index would not read back is refused, and the index on disk
// stays what it was.
func TestAWriteThatWouldNotReadBackIsRefused(t *testing.T) {
	sessionSandbox(t)
	h := openOrFatal(t)
	defer h.Close()
	if err := h.Write(fullIndexSession()); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(testIndexPath())
	s := fullIndexSession()
	s.Focus.Tabs = []string{strings.Repeat("x", 1<<20)}
	if err := h.Write(s); err == nil {
		t.Fatal("a write the next open would refuse was committed")
	}
	if after, _ := os.ReadFile(testIndexPath()); string(after) != string(before) {
		t.Error("the refused write changed the index")
	}
}

// v1CopyIndex is a version-1 index holding a copy, as trunk 97e695739756
// wrote it: the inventory line and a chart that names the copy. Its copy file
// is poolA under v1CopyFile.
const v1CopyIndex = `version: 1
name: scratch
copies:
  - file: c_c75bbd68984f42b4502a0a565e7dea87.as
    origin: anna.as
    origin-sum: cba121b40b1d8a4479a5d6c82bbc80b330c2ffe2313a648dc8fa845603de62e3
charts:
  - id: anna
    kind: file
    file: c_c75bbd68984f42b4502a0a565e7dea87.as
    name: Anna
    when: "100000-01-02T03:04:05Z"
    place: Testford 1
    country: TS
    lat: 41.5
    lon: -71.25
    tz: America/New_York
    selected: true
    bodies: Sun,Moon
floating:
  selected: true
`

const v1CopyFile = "c_c75bbd68984f42b4502a0a565e7dea87.as"

// A version-1 session with a copy opens, is written as version 2, and after a
// reopen still holds the copy and the chart that names it, byte for byte.
func TestARealVersion1IndexWithACopyKeepsIt(t *testing.T) {
	sessionSandbox(t)
	openOrFatal(t).Close()
	if err := os.WriteFile(filepath.Join(scratchDir(), v1CopyFile), []byte(poolA), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(testIndexPath(), []byte(v1CopyIndex), 0o600); err != nil {
		t.Fatal(err)
	}
	h := openOrFatal(t)
	if err := h.Write(h.Session()); err != nil {
		t.Fatal(err)
	}
	h.Close()
	h = openOrFatal(t)
	defer h.Close()
	if got := formatIndexAs(h.Session(), indexV1); got != v1CopyIndex {
		t.Errorf("the rewritten session lost or changed something:\n%s\nwant\n%s", got, v1CopyIndex)
	}
}

// A focus handed to Write is the handle's own from then on: changing the
// caller's tabs afterwards, and a later write the store makes by itself (an
// admitted copy), commit nothing the caller did not hand over.
func TestTheFocusWrittenIsNotTheCallers(t *testing.T) {
	sessionSandbox(t)
	writePool(t, "anna.as", poolA)
	t.Setenv("SEXTILE_TEST_POOL", "anna.as")
	h := openOrFatal(t)
	s := fullIndexSession()
	want := slices.Clone(s.Focus.Tabs)
	if err := h.Write(s); err != nil {
		t.Fatal(err)
	}
	s.Focus.Tabs[0] = "changed after the write"
	admitOrFatal(t, h, "anna.as")
	h.Close()
	h = openOrFatal(t)
	defer h.Close()
	if got := h.Session().Focus.Tabs; !slices.Equal(got, want) {
		t.Errorf("tabs = %q, want %q", got, want)
	}
}

// An index too large for an open to read is never committed, though it
// parses: the session stays as it was.
func TestAWriteTooLargeToReadBackIsRefused(t *testing.T) {
	sessionSandbox(t)
	h := openOrFatal(t)
	defer h.Close()
	before, _ := os.ReadFile(testIndexPath())
	line := strings.Repeat("x", 1<<19)
	s := Session{Name: "scratch"}
	for len(s.Actions)*len(line) <= maxFileRead {
		s.Actions = append(s.Actions, line)
	}
	if err := h.Write(s); err == nil {
		t.Fatal("an index larger than an open reads was committed")
	}
	if after, _ := os.ReadFile(testIndexPath()); string(after) != string(before) {
		t.Error("the refused write changed the index")
	}
}

// The clock the screen hands over is the one every write stamps with, not
// the store's own: a recording with a fixed clock writes the same bytes.
func TestAWriteStampsTheClockItWasGiven(t *testing.T) {
	sessionSandbox(t)
	h := openOrFatal(t)
	given := time.Date(2026, 10, 25, 8, 0, 0, 0, time.UTC)
	h.SetClock(func() time.Time { return given })
	if err := h.Write(fullIndexSession()); err != nil {
		t.Fatal(err)
	}
	h.Close()
	h = openOrFatal(t)
	defer h.Close()
	if got := h.Session().Left; !got.Equal(given) {
		t.Errorf("left = %v, want the given clock's %v", got, given)
	}
}
