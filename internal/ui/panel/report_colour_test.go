package panel

import (
	"strings"
	"testing"

	"github.com/cruiserxyz/sextile/internal/astrologstyle"
	"github.com/cruiserxyz/sextile/internal/ui/drawn"
)

// drawnFaint walks s as a terminal would and returns each character drawn
// that is not a space, beside whether it was drawn faint.
func drawnFaint(s string) (cells []rune, faint []bool) {
	on := false
	for i := 0; i < len(s); {
		if s[i] == '\x1b' && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
				j++
			}
			if j < len(s) && s[j] == 'm' {
				for _, p := range strings.Split(s[i+2:j], ";") {
					switch p {
					case "", "0", "22":
						on = false
					case "2":
						on = true
					}
				}
			}
			i = j + 1
			continue
		}
		r := []rune(s[i:])[0]
		if r != ' ' && r != '\n' {
			cells, faint = append(cells, r), append(faint, on)
		}
		i += len(string(r))
	}
	return cells, faint
}

// A stale report is faint in every cell: Astrolog's colours reset mid-line
// (ESC[0;32m, ESC[0m), and the faint is put back after each.
func TestAStaleReportIsFaintInEveryCell(t *testing.T) {
	printed := "\x1b[0m\x1b[1;37mAstrolog 8.00 chart for Anna\n\x1b[0m\n" +
		"  1: \x1b[1;34m   Moon\x1b[1;32m (Lib) \x1b[1;31mSqu \x1b[1;33m(Cap) \x1b[1;31mJupiter   \x1b[0;37m - orb: s4\xf805'\x1b[0;32m - power:  6.83\n" +
		"\x1b[0m  2: \x1b[1;32mMercury\x1b[1;34m [Pis] \x1b[1;36mSex \x1b[1;33m(Cap) \x1b[1;33mSaturn    \x1b[1;37m - orb: a0\xf809'\x1b[0;32m - power:  5.85\n\x1b[0m\x1b[0m"
	r := ReportColours(astrologstyle.ReportOf(printed), colour)
	body, _ := RenderDetailsReport(ReportBag{Lines: ReportLines(r.Shown()), Is: drawn.Old, InnerW: 80, InnerH: 10, Style: colour})
	if !strings.Contains(body.Text, "\x1b[0;32m") {
		t.Fatalf("fixture: the drawn report has no mid-line reset:\n%q", body.Text)
	}
	cells, faint := drawnFaint(body.Text)
	if len(cells) == 0 {
		t.Fatal("nothing drawn")
	}
	for i, c := range cells {
		if !faint[i] {
			t.Fatalf("cell %d %q is not faint:\n%q", i, c, body.Text)
		}
	}
}
