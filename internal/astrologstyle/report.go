package astrologstyle

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// Report is an Astrolog text report as Sextile keeps it: Text is what
// Astrolog printed without its colours, Colour the same text with them.
// Every line of Colour opens with the colour it starts in, so a line can be
// kept, dropped or drawn on its own. Stripped of its colours, Colour is Text;
// a report read without colour has the same text in both.
type Report struct {
	Text, Colour string
}

// ReportOf is printed, Astrolog's stdout, as a Report. The degree byte
// Astrolog writes (0xf8) becomes "°" in both. The colour codes Astrolog
// writes after its last line, with no text after them, are left out, so
// Colour has Text's lines and no more.
func ReportOf(printed string) Report {
	c := strings.ReplaceAll(printed, "\xf8", "°")
	if i := strings.LastIndexByte(c, '\n'); i >= 0 && StripSGR(c[i+1:]) == "" {
		c = c[:i+1]
	}
	return Report{Text: stripEscapes(c), Colour: carryColour(c)}
}

// escapeRE is every terminal escape Text must not hold: a control sequence of
// any kind (the colour codes Astrolog writes, and any other, colon forms
// included), or an escape byte on its own.
var escapeRE = regexp.MustCompile("\\x1b\\[[0-9:;<=>?]*[ -/]*[@-~]|\\x1b")

// stripEscapes is s without any terminal escape: the text a screen with
// colours off may print.
func stripEscapes(s string) string { return escapeRE.ReplaceAllString(s, "") }

// PlainReport is text that has no colours, as a Report.
func PlainReport(text string) Report {
	return Report{Text: text, Colour: text}
}

// Each is r with f applied to both texts. f must decide by the text without
// colours (StripSGR of its argument) and keep every colour code it does not
// cut away, so the two stay the same report.
func (r Report) Each(f func(string) string) Report {
	return Report{Text: f(r.Text), Colour: f(r.Colour)}
}

// Shown is the text Details draws: Colour when it is Text with colours and
// no code splits a character, Text when it is not, so a colour that went
// wrong never shows text that is not Astrolog's.
func (r Report) Shown() string {
	if StripSGR(r.Colour) != r.Text {
		return r.Text
	}
	// A colour code inside a character would print its halves apart.
	for _, part := range sgrRE.Split(r.Colour, -1) {
		if !utf8.ValidString(part) {
			return r.Text
		}
	}
	return r.Colour
}

// carryColour repeats at the start of each line the colour codes in force at
// the end of the line before: Astrolog sets a colour once and prints on.
func carryColour(s string) string {
	if !strings.Contains(s, "\x1b[") {
		return s
	}
	lines := strings.Split(s, "\n")
	state := ""
	for i, ln := range lines {
		if state != "" && ln != "" {
			lines[i] = state + ln
		}
		for _, code := range sgrRE.FindAllString(ln, -1) {
			if resets(code) {
				state = code
			} else {
				state += code
			}
		}
		if state == "\x1b[0m" || state == "\x1b[m" {
			state = ""
		}
	}
	return strings.Join(lines, "\n")
}

// resets says code starts from no colour: "ESC[m", "ESC[0m" or "ESC[0;…m".
func resets(code string) bool {
	p := strings.TrimSuffix(strings.TrimPrefix(code, "\x1b["), "m")
	return p == "" || p == "0" || strings.HasPrefix(p, "0;")
}

// Retext replaces the first n bytes of line's text (line without its colour
// codes) with with. The colour codes in line are kept; with takes the colour
// in force where the replaced text began.
func Retext(line string, n int, with string) string {
	var b strings.Builder
	placed := false
	for i := 0; i < len(line); {
		if line[i] == '\x1b' {
			if loc := sgrRE.FindStringIndex(line[i:]); loc != nil && loc[0] == 0 {
				b.WriteString(line[i : i+loc[1]])
				i += loc[1]
				continue
			}
		}
		if !placed {
			b.WriteString(with)
			placed = true
		}
		if n > 0 {
			n--
		} else {
			b.WriteByte(line[i])
		}
		i++
	}
	if !placed {
		b.WriteString(with)
	}
	return b.String()
}

// MapSGR is s with each colour code replaced by f of it.
func MapSGR(s string, f func(SGR) SGR) string {
	return sgrRE.ReplaceAllStringFunc(s, func(code string) string { return string(f(SGR(code))) })
}
