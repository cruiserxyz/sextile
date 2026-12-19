package drawn

import (
	"strings"

	"github.com/cruiserxyz/sextile/internal/ui/menu"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// Dim makes every line of a body faint with colours on; with colours off it
// is the body as it is. A panel's body is dimmed by Old, which says so too;
// Dim itself is for a body that dims a part of itself.
func Dim(body string, cfg term.Style) string {
	if body == "" || !cfg.UseColor() {
		return body
	}
	lines := strings.Split(body, "\n")
	for i, ln := range lines {
		lines[i] = term.SGRFaint + menu.ReapplyAfterSGR(ln, term.SGRFaint) + term.SGRReset
	}
	return strings.Join(lines, "\n")
}
