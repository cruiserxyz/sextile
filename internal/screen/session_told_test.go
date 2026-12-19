package screen

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/store"
)

// A restore with a copy gone, a file that cannot be copied and a copy changed
// on disk says them once, as one group, when its last answer is in: a heading
// for each kind and a line for each chart by title and file; the notice
// counts them, on the screen.
func TestTheRestoreIsSaidOnceWhenItsLastAnswerIsIn(t *testing.T) {
	dir, s := twoCharts(t)
	other := strings.Replace(annaPool, `"Anna"`, `"Anna Back"`, 1)
	if err := os.WriteFile(filepath.Join(dir, s.Slots[0].Chart.Source.File), []byte(other), 0o600); err != nil {
		t.Fatal(err)
	}
	pool(t, "broken.as", "@AI780\n-qb Feb 30 1995 6:00pm DT 1E 11:34E 48:08N\n-zi \"Broken\" \"Nowhere\"\n")
	broken := s.Slots[0].Chart
	broken.ID, broken.Name, broken.Source = "broken", "Broken", store.ChartSource{Kind: store.ChartKindFile, File: "broken.as"}
	s.Slots = append(s.Slots, store.SessionSlot{Chart: broken, Usable: true})
	h := open(t)
	writeSession(t, h, s)
	// Bob's copy is gone while Sextile is closed: the open sets him aside.
	if err := os.Remove(filepath.Join(dir, s.Slots[1].Chart.Source.File)); err != nil {
		t.Fatal(err)
	}

	d := startRestored(t).settle()
	want := []string{
		"one chart is set aside, its copy is gone",
		"  “Bob”, bob.as",
		"one chart is set aside, its file could not be copied",
		"  “Broken”, broken.as",
		"one chart changed in its file, the new version is shown",
		"  “Anna Back”, anna.as",
	}
	got := slices.DeleteFunc(d.m.Reports(), func(r string) bool { return strings.Contains(r, "not known to this Astrolog") })
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the Log said\n%q\nwant\n%q", got, want)
	}
	if v := ansi.Strip(d.m.View()); !strings.Contains(v, "The session is back, 2 set aside, 1 with a new version.") {
		t.Errorf("the notice is not on the screen:\n%s", v)
	}
	d.send(keyMsg("1")).settle().send(keyMsg("enter")).settle()
	d.m = d.m.withDetailsTab(PanelStatus, TabStatusSession)
	v := ansi.Strip(d.m.View())
	for _, l := range append([]string{"When the session came back:"}, want...) {
		if !strings.Contains(v, l) {
			t.Errorf("Status' Session tab lacks %q:\n%s", l, v)
		}
	}
}

// The group waits for every file the restore owes, two charts of one file
// waiting for one answer, and is said once.
func TestTheRestoreWaitsForEveryAnswer(t *testing.T) {
	m := New(Options{})
	m.restore.told = restoreTold{telling: true}
	m = m.owe("anna.as").owe("anna.as").owe("bob.as")
	m = m.tell(toldChart{kind: toldUnread, title: "Anna", file: "anna.as"})
	m = m.paid("anna.as")
	if len(m.Reports()) != 0 {
		t.Fatalf("said before Bob's answer: %q", m.Reports())
	}
	m = m.paid("bob.as")
	if want := []string{"one chart is kept as it was, its file could not be read", "  “Anna”, anna.as"}; !reflect.DeepEqual(m.Reports(), want) {
		t.Fatalf("reports = %q, want %q", m.Reports(), want)
	}
	m = m.paid("bob.as").tell(toldChart{kind: toldUnread, title: "Bob", file: "bob.as"})
	if got := m.Reports()[len(m.Reports())-1]; got != "the file of Bob could not be read" {
		t.Errorf("an answer after the group: %q", got)
	}
}
