package screen

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/astrologstyle"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// colourList is ownList(n) as Astrolog prints it with -k: each part of a row
// in its own colour, bold for the bright ones, a reset opening the next line.
func colourList(n int) string {
	var b strings.Builder
	b.WriteString("\x1b[0m\x1b[1;37mAstrolog 8.00 chart for Tue Aug 25, 2026 14:00 (DT Zone 1E)  13\xf825E 52\xf831N\n\x1b[0m\n")
	for i := 1; i <= n; i++ {
		name, code := "Con", "1;33"
		if i%2 == 0 {
			name, code = "Squ", "1;31"
		}
		fmt.Fprintf(&b, "\x1b[0m%3d: \x1b[1;34m   Moon\x1b[1;34m (Aqu) \x1b[%sm%s \x1b[1;33m[Tau] \x1b[0;36mChiron    \x1b[1;37m - orb: s0\xf850'\x1b[0;32m - power: 11.09\n", i, code, name)
	}
	b.WriteString("\x1b[0m\n\x1b[1;37mSum power: 41.16 - Average power: 4.57\n\x1b[0;37mCon:  3   Opp:  0   Squ:  2\n\x1b[0m")
	return b.String()
}

// The fixture is the plain list in colour, as Astrolog's -k is its -k0.
func TestColourListIsOwnListInColour(t *testing.T) {
	if got := astrologstyle.ReportOf(colourList(6)); got.Text != ownList(6) || got.Shown() != got.Colour {
		t.Fatalf("the coloured list is not the plain one in colour:\n%q\n%q", got.Text, ownList(6))
	}
}

// Details draws a report in Astrolog's colours, at the weight Positions and
// Aspects draw them (bold 34 is 94), and its filter reads the text.
func TestDetailsDrawsAstrologsColours(t *testing.T) {
	a := &asked{text: colourList(6)}
	m := detailsScreen(t, a)
	m.opt.Config = Config{Color: ColorAlways}
	m = pressAll(t, settle(t, m), "3", "enter")
	view := m.View()
	if !strings.Contains(view, "\x1b[94m   Moon") || strings.Contains(view, "\x1b[1;34m") {
		t.Fatalf("the Moon is not in Astrolog's blue at normal weight:\n%q", view)
	}
	m = deliver(t, m, keyMsg("/"))
	for _, r := range "squ" {
		m = deliver(t, m, runes(string(r)))
	}
	plain := ansi.Strip(m.View())
	if !strings.Contains(plain, "3 of 6") || strings.Contains(plain, "Con [Tau]") || !strings.Contains(plain, "Chart for Tue Aug 25") {
		t.Fatalf("the filter over the coloured list:\n%s", plain)
	}
}

// With colours off (NO_COLOR, --color=never, accessible) Details looks as it
// did before it had colours: a coloured report draws the frame its plain
// text draws, byte for byte.
func TestDetailsWithColourOffLooksAsThePlainReport(t *testing.T) {
	for _, cfg := range []Config{{Color: ColorNever}, {Color: ColorAuto, Accessible: true}} {
		frame := func(text string) string {
			m := detailsScreen(t, &asked{text: text})
			m.opt.Config = cfg
			return pressAll(t, settle(t, m), "3", "enter").View()
		}
		if coloured, plain := frame(colourList(6)), frame(ownList(6)); coloured != plain {
			t.Errorf("%+v: the coloured report draws another frame:\n%s\n---\n%s", cfg, coloured, plain)
		}
	}
}

// A report line as Details draws it (panel.ReportColours), cut by padBody to
// the panel's width in the middle of a coloured run: the text kept is the
// plain text cut, the run keeps its colour up to the cut mark, and the line
// ends with a reset, so the colour stops at the cut.
func TestTheWidthCutKeepsAColouredRun(t *testing.T) {
	cfg := Config{Color: ColorAlways}
	printed := "\x1b[0m  1: \x1b[1;34m   Moon\x1b[1;34m (Aqu) \x1b[1;33mCon \x1b[1;33m[Tau] \x1b[0;36mChiron    \x1b[1;37m - orb: s0\xf850'\n"
	line := panel.ReportLines(panel.ReportColours(astrologstyle.ReportOf(printed), cfg).Shown())[0]
	const w = 32 // inside "Chiron", the cyan run
	got := padBody(line, w, 1, cfg)
	plain := ansi.Strip(got)
	if ansi.StringWidth(got) != w || plain != "  1:    Moon (Aqu) Con [Tau] Ch…" {
		t.Fatalf("the cut line %q (%d cells)", plain, ansi.StringWidth(got))
	}
	cyan := strings.Index(got, "\x1b[0;36m")
	if cyan < 0 || !strings.HasPrefix(ansi.Strip(got[cyan:]), "Ch") {
		t.Fatalf("the cyan run lost its colour before the cut: %q", got)
	}
	if !strings.HasSuffix(got, term.SGRReset) {
		t.Fatalf("the cut line does not end its colour: %q", got)
	}
}
