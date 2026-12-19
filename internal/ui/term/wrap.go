package term

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Wrap breaks s into lines of at most width cells, at spaces. Spaces inside a
// line are kept, leading ones on the first line too; a break drops the spaces
// it falls on. A word wider than its line, such as a long folder path, breaks
// after its last slash that fits, or at the width when none does, so nothing
// leaves the line. Empty s is one empty line.
func Wrap(s string, width int) []string {
	var out []string
	for width > 0 && ansi.StringWidth(s) > width {
		cut, slash, hard := -1, -1, 0
		for i, r := range s {
			if ansi.StringWidth(s[:i]) > width {
				break
			}
			hard = i
			if r == ' ' {
				cut = i
			}
			if r == '/' && i > 0 && ansi.StringWidth(s[:i+1]) <= width {
				slash = i + 1
			}
		}
		var line string
		switch {
		case cut > 0 && strings.TrimLeft(s[:cut], " ") != "":
			line, s = strings.TrimRight(s[:cut], " "), s[cut+1:]
		case slash > 0:
			line, s = s[:slash], s[slash:]
		case hard > 0:
			line, s = s[:hard], s[hard:]
		default:
			return append(out, s)
		}
		out = append(out, line)
		s = strings.TrimLeft(s, " ")
	}
	return append(out, s)
}
