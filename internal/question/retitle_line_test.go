package question

import (
	"os"
	"strings"
	"testing"

	"github.com/cruiserxyz/sextile/internal/astrolog"
)

// titleLineBody is a chart whose title line is line.
func titleLineBody(line string) string {
	return "@AI800  ; Astrolog chart info.\n-qb Sep 23 1995 6:00:00pm DT 1E 11:34E 48:08N\n" + line + "\n"
}

// A rename changes the title and the place, and nothing else on their line:
// a zodiac, a house system and a comment written after them stay as they are.
func TestARenameKeepsTheRestOfTheTitleLine(t *testing.T) {
	for _, tc := range []struct{ line, rest string }{
		{`-zi Anna Berlin =s Lahiri`, ` =s Lahiri`},
		{`-zi "Anna B" "Berlin, DE"  =s 2.5 -c Koch`, `  =s 2.5 -c Koch`},
		{`-zi "Anna" "Berlin"=s Lahiri`, `=s Lahiri`},
		{`  -zi 'Anna' ";Berlin" -s ; from her mother`, ` -s ; from her mother`},
		{"-zi Anna Berlin\t=s Lahiri\r", "\t=s Lahiri\r"},
		{`-zi "Anna" "Berlin"`, ``},
		// Astrolog ends a line at any control character but the tab.
		{"-zi Anna Berlin\rX;private", "\rX;private"},
		{"-zi Anna Berlin\vX-v", "\vX-v"},
		{"-zi Anna \"Berlin\rX-R0\rX=s Lahiri", "\rX-R0\rX=s Lahiri"},
	} {
		src := titleLineBody(tc.line)
		h, _, r, err := retitleBody(t, src, "New Title", "Amsterdam, NL")
		if err != nil {
			t.Errorf("%q: %v", tc.line, err)
			continue
		}
		c, ok := h.CopyOf("anna.as")
		if !ok {
			t.Fatalf("%q: the rename left no copy", tc.line)
		}
		got, err := os.ReadFile(h.CopyPath(c.File))
		if err != nil {
			t.Fatal(err)
		}
		indent := tc.line[:len(tc.line)-len(strings.TrimLeft(tc.line, " "))]
		if want := titleLineBody(indent + `-zi "New Title" "Amsterdam, NL"` + tc.rest); string(got) != want {
			t.Errorf("%q: the copy is\n%q, want\n%q", tc.line, got, want)
		}
		if r.Name != "New Title" || r.PlaceLabel != "Amsterdam, NL" {
			t.Errorf("%q: the labels read back as %q, %q", tc.line, r.Name, r.PlaceLabel)
		}
		wasSet, was := astrolog.FileZodiac(src)
		if isSet, is := astrolog.FileZodiac(r.Record); isSet != wasSet || is != was {
			t.Errorf("%q: the zodiac is %v %s after the rename, %v %s before", tc.line, isSet, is.Name(), wasSet, was.Name())
		}
		if strings.Contains(tc.rest, "Lahiri") && was.Name() != "Lahiri" {
			t.Errorf("%q: the zodiac before the rename reads as %s, want Lahiri", tc.line, was.Name())
		}
	}
}

// A last byte 0xff goes with the place it ends, at the end of the file too,
// where Astrolog reads it as part of the place: the new place never keeps it.
func TestARenameTakesALastByte255WithThePlace(t *testing.T) {
	for _, end := range []string{"", "\n"} {
		src := strings.TrimSuffix(titleLineBody("-zi Anna Berlin\xff"), "\n") + end
		h, _, r, err := retitleBody(t, src, "New Title", "Amsterdam, NL")
		if err != nil {
			t.Fatalf("%q: %v", src, err)
		}
		c, _ := h.CopyOf("anna.as")
		got, err := os.ReadFile(h.CopyPath(c.File))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(got), "\xff") || r.PlaceLabel != "Amsterdam, NL" {
			t.Errorf("%q: the copy is %q, its place reads %q", src, got, r.PlaceLabel)
		}
	}
}

// The read-back refuses a record that lost, gained or changed any switch but
// the labels, the zodiac included, whatever wrote it.
func TestARenameThatChangesTheZodiacWritesNothing(t *testing.T) {
	for _, pair := range [][2]string{
		{"=s Lahiri", ""},
		{"=s Lahiri", "=s Raman"},
		{"=s Lahiri", "=s Lahiri -s -s"},
	} {
		src := titleLineBody("-zi \"Anna\" \"Berlin\"\n=s Lahiri")
		ran := corruptReapplied(t, pair[0], pair[1])
		h, pool, _, err := retitleBody(t, src, "New Title", "Amsterdam, NL")
		if !*ran {
			t.Fatalf("%q: the record never reached the read-back: %v", pair, err)
		}
		refusedRead(t, h, pool, src, err)
	}
}
