package store

import (
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/recipe"
)

func fullIndexSession() Session {
	s := listSession()
	s.Name = "scratch"
	s.Drawn = []string{"Sun", "Moon", "Fortune"}
	s.Actions = []string{"Choose zodiac", `Say "now": here`, "a: b", "it's"}
	s.FloatingSelected = true
	s.FloatingBodies = []string{"North Node", "Nadir"}
	s.Left = time.Date(2026, 12, 10, 7, 5, 0, 0, time.UTC)
	s.Focus = Focus{Chart: "a.as 2001-02-03T04:05:00Z", Panel: "aspects", Tabs: []string{"aspects: a.as|floating", `details: "Timeline"`}}
	aside := fixtureChart()
	aside.ID, aside.Name = "set-aside", "Set Aside"
	s.Aside = oneSlot(aside, true, "Sun", "Mars")
	s.Frames = []FrameRecord{
		{File: "a.as", When: frameWhen, Houses: recipe.Koch, HasHouses: true, From: FrameFromChosen, Nodes: recipe.NodesTrueNatural, HasNodes: true},
		{Floating: true, Zodiac: "sidereal Lahiri", HasZodiac: true},
	}
	return s
}

// The writer's generation, byte for byte: what a fresh scratch holds. The
// first generation still reads, as itself.
func TestIndexFirstGeneration(t *testing.T) {
	want := "version: 2\nname: scratch\nleft: \"\"\nfloating:\n  selected: false\nfocus:\n  chart: \"\"\n  panel: \"\"\naside:\n"
	if got := formatIndex(Session{Name: "scratch"}); got != want {
		t.Errorf("the writer's generation = %q, want %q", got, want)
	}
	if _, err := parseIndex([]byte(want)); err != nil {
		t.Errorf("the writer's generation does not read back: %v", err)
	}
	v1 := "version: 1\nname: scratch\nfloating:\n  selected: false\n"
	if s, err := parseIndex([]byte(v1)); err != nil || s.Version != 1 {
		t.Errorf("the first generation does not read: version %d, %v", s.Version, err)
	}
}

// Spec step 1: the index holds the order of the charts, the selection, each
// chart's marked bodies, the drawn set, each chart's houses and zodiac, the
// recent commands and the session's name, and reads back what was written.
func TestIndexRoundTrip(t *testing.T) {
	in := fullIndexSession()
	got, err := parseIndex([]byte(formatIndex(in)))
	if err != nil {
		t.Fatal(err)
	}
	assertIndexEqual(t, got, in)
	// A chart in the index is a reference into the charts folder with its snapshot.
	text := formatIndex(in)
	if !strings.Contains(text, "    kind: file\n    file: ") {
		t.Errorf("no chart reference with a file locator:\n%s", text)
	}
}

// assertIndexEqual compares everything an index carries: the charts with their
// selection and marks, the floating slot, the drawn set, the recent commands,
// the name and every frame record field by field.
func assertIndexEqual(t *testing.T, got, want Session) {
	t.Helper()
	assertSessionEqual(t, got, want)
	if got.Name != want.Name {
		t.Errorf("name = %q, want %q", got.Name, want.Name)
	}
	if !reflect.DeepEqual(got.Drawn, want.Drawn) {
		t.Errorf("drawn = %q, want %q", got.Drawn, want.Drawn)
	}
	if !reflect.DeepEqual(got.Actions, want.Actions) {
		t.Errorf("actions = %q, want %q", got.Actions, want.Actions)
	}
	if len(got.Frames) != len(want.Frames) {
		t.Fatalf("%d frame records, want %d", len(got.Frames), len(want.Frames))
	}
	for i, w := range want.Frames {
		g := got.Frames[i]
		if !g.When.Equal(w.When) {
			t.Errorf("frame %d when = %v, want %v", i, g.When, w.When)
		}
		g.When, w.When = time.Time{}, time.Time{}
		if g != w {
			t.Errorf("frame %d = %+v, want %+v", i, g, w)
		}
	}
}

// The same, through a session: written by a handle, read by the next one.
func TestIndexRoundTripThroughASession(t *testing.T) {
	sessionSandbox(t)
	in := fullIndexSession()
	if err := saveTestIndex(t, in); err != nil {
		t.Fatal(err)
	}
	got, ok, err := loadTestIndex(t)
	if err != nil || !ok {
		t.Fatalf("reopen: %v %v", ok, err)
	}
	assertIndexEqual(t, got, in)
}

// Names that need quoting come back as written.
func TestIndexRoundTripsHardStrings(t *testing.T) {
	names := []string{`say "hi"`, "#hash", "a: b", "ctl\x01char", "Sun"}
	in := Session{Name: "a: \"b\"\nc", Slots: oneSlot(fixtureChart(), false, names...), FloatingBodies: names}
	got, err := parseIndex([]byte(formatIndex(in)))
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != in.Name {
		t.Errorf("name = %q, want %q", got.Name, in.Name)
	}
	assertSessionEqual(t, got, in)
}

// "An index this build cannot read whole opens nothing and writes nothing":
// each of these, however small, makes parseIndex fail, so the open fails.
func TestIndexNotReadWholeIsRefused(t *testing.T) {
	good := formatIndex(fullIndexSession())
	cases := map[string]string{
		"a newer generation":         strings.Replace(good, "version: 2", "version: 3", 1),
		"no version":                 strings.Replace(good, "version: 2\n", "", 1),
		"0.1.4's generation":         strings.Replace(good, "version: 2", "version: 4", 1),
		"version 2 as version 1":     strings.Replace(good, "version: 2", "version: 1", 1),
		"version 1 bumped to 2":      strings.Replace(formatIndexAs(fullIndexSession(), indexV1), "version: 1", "version: 2", 1),
		"no left line":               regexp.MustCompile(`(?m)^left: .*\n`).ReplaceAllString(good, ""),
		"a left that is no time":     regexp.MustCompile(`(?m)^left: .*$`).ReplaceAllString(good, "left: soon"),
		"no focus block":             regexp.MustCompile(`(?s)focus:\n.*?aside:\n`).ReplaceAllString(good, "aside:\n"),
		"no aside block":             regexp.MustCompile(`(?m)^aside:\n`).ReplaceAllString(good, ""),
		"an unknown key in focus":    strings.Replace(good, "focus:\n", "focus:\n  later: 1\n", 1),
		"focus lines out of order":   regexp.MustCompile(`(?m)^(  chart: .*\n)(  panel: .*\n)`).ReplaceAllString(good, "$2$1"),
		"a cut aside entry":          strings.Replace(good, "aside:\n", "aside:\n  - id: x\n    name: y\n", 1),
		"an unknown top-level key":   good + "future: yes\n",
		"an unknown key in floating": strings.Replace(good, "floating:\n", "floating:\n  later: 1\n", 1),
		"a comment":                  good + "# by hand\n",
		"a blank line":               strings.Replace(good, "floating:\n", "\nfloating:\n", 1),
		"the name twice":             strings.Replace(good, "drawn:", "name: again\ndrawn:", 1),
		"a cut entry":                regexp.MustCompile(`(?m)^    bodies: .*\n`).ReplaceAllString(good, ""),
		"entry keys out of order":    strings.Replace(good, "    name: ", "    tz: x\n    name: ", 1),
		"a chart that is no moment":  regexp.MustCompile(`(?m)^    when: .*$`).ReplaceAllString(good, "    when: yesterday"),
		"a damaged frames entry":     strings.Replace(good, "    houses: Koch\n", "    houses: Nowhere\n", 1),
		"a second frames block":      good + "frames:\n  - slot: floating\n    zodiac: tropical\n",
		"text after the end":         good + "version: 2\n",
		"no final newline":           strings.TrimSuffix(good, "\n"),
		"a CRLF":                     strings.Replace(good, "floating:\n", "floating:\r\n", 1),
		"nothing":                    "",
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			if text == good {
				t.Fatal("the case changes nothing")
			}
			if _, err := parseIndex([]byte(text)); err == nil {
				t.Errorf("an index this build cannot read whole was read:\n%s", text)
			}
		})
	}
}

// More selections than the cap are not quietly turned off: the index is not
// the writer's, so it is refused.
func TestIndexRefusesDroppedSelections(t *testing.T) {
	s := Session{Name: "scratch"}
	for i := 0; i < MaxSelectedSlots+1; i++ {
		s.Slots = append(s.Slots, SessionSlot{Chart: strictChart(i), Usable: true, Selected: true})
	}
	if _, err := parseIndex([]byte(formatIndex(s))); err == nil {
		t.Error("an index with more selections than the cap was read")
	}
}

// Version 2's own fields come back as written: the time the session was left,
// the focus with every tab in order, and a chart set aside with its
// selection and marks, never among the charts.
func TestIndexVersion2RoundTrips(t *testing.T) {
	in := fullIndexSession()
	got, err := parseIndex([]byte(formatIndex(in)))
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != IndexVersion || !got.Left.Equal(in.Left) {
		t.Errorf("version %d, left %v; want %d, %v", got.Version, got.Left, IndexVersion, in.Left)
	}
	if !reflect.DeepEqual(got.Focus, in.Focus) {
		t.Errorf("focus = %+v, want %+v", got.Focus, in.Focus)
	}
	if len(got.Aside) != 1 || got.Aside[0].Chart.Name != "Set Aside" || !got.Aside[0].Selected || !reflect.DeepEqual(got.Aside[0].Bodies, []string{"Sun", "Mars"}) {
		t.Errorf("aside = %+v", got.Aside)
	}
	for _, slot := range got.Slots {
		if slot.Chart.Name == "Set Aside" {
			t.Error("the chart set aside came back among the charts")
		}
	}
}

// A version-1 text reads as itself and is written back as version 2: the same
// charts, nothing left out, and the new fields empty.
func TestAVersion1IndexIsWrittenAsVersion2(t *testing.T) {
	v1 := formatIndexAs(fullIndexSession(), indexV1)
	s, err := parseIndex([]byte(v1))
	if err != nil {
		t.Fatal(err)
	}
	if s.Version != indexV1 || !s.Left.IsZero() || len(s.Aside) != 0 || s.Focus.Chart != "" {
		t.Errorf("a version-1 text read as version %d with left %v, aside %d, focus %+v", s.Version, s.Left, len(s.Aside), s.Focus)
	}
	v2, err := parseIndex([]byte(formatIndex(s)))
	if err != nil {
		t.Fatal(err)
	}
	assertSessionEqual(t, v2, s)
}
