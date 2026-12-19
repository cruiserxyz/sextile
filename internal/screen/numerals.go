package screen

import (
	"fmt"

	"github.com/cruiserxyz/sextile/internal/ui/panel"
)

// numeralMark is the numeral a selected Chart row shows in its marker column,
// ①–⑥, or empty for an unselected row (numeral 0).
func numeralMark(n int) string {
	if n < 1 {
		return ""
	}
	if n > len(panel.CircledNumerals) {
		return fmt.Sprintf("%d", n)
	}
	return panel.CircledNumerals[n-1]
}
