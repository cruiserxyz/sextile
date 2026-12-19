package store

import (
	"reflect"
	"strings"
	"testing"
)

// The session's optional lines (decision 0071 and the chosen view): `aspects:`
// after `drawn:` in its form, and `view:`. A session without them is byte for
// byte what it was before they existed; IndexVersion stays 1.

func TestTheAspectsAndViewLinesRoundTrip(t *testing.T) {
	for name, aspects := range map[string][]string{
		"absent":  nil,
		"empty":   {},
		"names":   {"Conjunction", "Opposition"},
		"unknown": {"Conjunction", "Zork"},
		"quoted":  {"a: b"},
	} {
		t.Run(name, func(t *testing.T) {
			in := fullIndexSession()
			in.Aspects, in.View = aspects, "Second"
			text := formatIndex(in)
			got, err := parseIndex([]byte(text))
			if err != nil {
				t.Fatalf("%v\n%s", err, text)
			}
			assertIndexEqual(t, got, in)
			if !reflect.DeepEqual(got.Aspects, in.Aspects) {
				t.Errorf("aspects = %#v, want %#v", got.Aspects, in.Aspects)
			}
			if got.View != "Second" {
				t.Errorf("view = %q", got.View)
			}
		})
	}
}

// The lines' places and forms, byte for byte: after `drawn:`, an empty line
// for none ticked, no line for no choice and for the built-in view.
func TestTheAspectsLineIsWrittenInDrawnsForm(t *testing.T) {
	s := Session{Name: "scratch", Drawn: []string{"Sun"}, Aspects: []string{"Conjunction", "Trine"}, View: "Second", Actions: []string{"x"}}
	want := "version: 2\nname: scratch\nleft: \"\"\ndrawn: Sun\naspects: Conjunction,Trine\nview: Second\nactions:\n  - x\nfloating:\n  selected: false\nfocus:\n  chart: \"\"\n  panel: \"\"\naside:\n"
	if got := formatIndex(s); got != want {
		t.Errorf("index =\n%s\nwant\n%s", got, want)
	}
	s.Aspects, s.View = []string{}, ""
	if got := formatIndex(s); !strings.Contains(got, "drawn: Sun\naspects:\nactions:") {
		t.Errorf("none ticked is not the bare line:\n%s", got)
	}
	s.Aspects = nil
	if got := formatIndex(s); strings.Contains(got, "aspects") || strings.Contains(got, "view") {
		t.Errorf("no choice writes a line:\n%s", got)
	}
	if got := formatIndexAs(Session{Name: "scratch"}, indexV1); got != "version: 1\nname: scratch\nfloating:\n  selected: false\n" {
		t.Errorf("a session without the lines changed: %q", got)
	}
}

// A line out of its place, or twice, is not the writer's: the index is refused.
func TestAnAspectsLineOutOfPlaceIsRefused(t *testing.T) {
	good := formatIndex(Session{Name: "scratch", Drawn: []string{"Sun"}, Aspects: []string{"Trine"}, View: "Second"})
	for name, text := range map[string]string{
		"aspects before drawn": strings.Replace(good, "drawn: Sun\naspects: Trine\n", "aspects: Trine\ndrawn: Sun\n", 1),
		"view before aspects":  strings.Replace(good, "aspects: Trine\nview: Second\n", "view: Second\naspects: Trine\n", 1),
		"aspects twice":        strings.Replace(good, "aspects: Trine\n", "aspects: Trine\naspects: Trine\n", 1),
		"an empty view":        strings.Replace(good, "view: Second\n", "view: \n", 1),
	} {
		t.Run(name, func(t *testing.T) {
			if text == good {
				t.Fatal("the case changes nothing")
			}
			if _, err := parseIndex([]byte(text)); err == nil {
				t.Errorf("read whole:\n%s", text)
			}
		})
	}
}
