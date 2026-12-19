package astrologstyle

import (
	"strings"
	"testing"
)

// ReportOf keeps Astrolog's text and its colours line for line: each line
// opens in the colour it starts in, the degree byte is "°", and the codes
// after the last line are left out.
func TestReportOfCarriesEachLinesColour(t *testing.T) {
	printed := "\x1b[0m\x1b[1;37mChart 1\xf8\n\x1b[1;34m  Moon\x1b[0;32m - power\nnext\n\x1b[0m  2: row\n\x1b[0m\x1b[0m"
	r := ReportOf(printed)
	if want := "Chart 1°\n  Moon - power\nnext\n  2: row\n"; r.Text != want {
		t.Fatalf("Text %q, want %q", r.Text, want)
	}
	if want := "\x1b[0m\x1b[1;37mChart 1°\n\x1b[0m\x1b[1;37m\x1b[1;34m  Moon\x1b[0;32m - power\n\x1b[0;32mnext\n\x1b[0;32m\x1b[0m  2: row\n"; r.Colour != want {
		t.Fatalf("Colour %q, want %q", r.Colour, want)
	}
	if r.Shown() != r.Colour {
		t.Fatal("Shown is not Colour")
	}
	if bad := (Report{Text: "a\n", Colour: "\x1b[31mb\n"}); bad.Shown() != "a\n" {
		t.Fatalf("a Colour that is not Text in colour is shown: %q", bad.Shown())
	}
}

// Retext replaces the first n bytes of a line's text and keeps its colours.
func TestRetextKeepsTheColours(t *testing.T) {
	for _, c := range []struct{ line, want string }{
		{"  7: Moon", " 1: Moon"},
		{"\x1b[0m  7: \x1b[1;34mMoon", "\x1b[0m 1: \x1b[1;34mMoon"},
		{"\x1b[0m  \x1b[1;31m7: Moon", "\x1b[0m 1:\x1b[1;31m Moon"},
	} {
		if got := Retext(c.line, 4, " 1:"); got != c.want || StripSGR(got) != " 1: Moon" {
			t.Errorf("Retext(%q) = %q, want %q", c.line, got, c.want)
		}
	}
}

// Text holds no escape of any kind, so a screen with colours off prints none:
// a colour in the colon form, another control sequence and a lone escape byte
// are left out of Text, and Shown falls back to it.
func TestTextHoldsNoEscapeOfAnyKind(t *testing.T) {
	for _, printed := range []string{
		"\x1b[38:5:39mMoon\x1b[0m\n",
		"\x1b[2KMoon\n",
		"Mo\x1bon\n",
	} {
		r := ReportOf(printed)
		if strings.ContainsRune(r.Text, '\x1b') {
			t.Errorf("%q: Text holds an escape: %q", printed, r.Text)
		}
		if r.Text != "Moon\n" || r.Shown() != r.Text {
			t.Errorf("%q: Text %q, Shown %q; want the plain Moon line", printed, r.Text, r.Shown())
		}
	}
}

// A colour code inside a character would print the character's halves apart:
// Shown draws Text instead.
func TestAColourInsideACharacterShowsTheText(t *testing.T) {
	r := ReportOf("Caf\xc3\x1b[31m\xa9\n")
	if r.Shown() != r.Text || r.Text != "Café\n" {
		t.Errorf("Shown %q, Text %q; want the text", r.Shown(), r.Text)
	}
}
