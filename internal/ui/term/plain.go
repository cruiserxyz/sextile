package term

import "strings"

// plainPairs is every symbol Sextile draws and the plain character that stands
// in its cell under --accessible. Both are one cell wide, so the pass moves
// nothing. What has no one-cell form (`...`, `->`, `!=`, a planet, an aspect, a
// speed) is written plain where it is drawn (Style.UseASCII).
var plainPairs = []string{
	// frames, rules and bars
	"╭", "+", "╮", "+", "╰", "+", "╯", "+", "├", "+", "┤", "+",
	"─", "-", "┈", "-", "╶", "-", "╴", "-",
	"│", "|", "┃", "#", "└", "`", "┊", ":",
	// marks
	"▶", ">", "▸", ">", "▾", "v", "‹", "<", "›", ">",
	"●", "*", "○", "o", "◐", "~", "✓", "x", "✻", "*", "»", "*", "█", "_",
	"①", "1", "②", "2", "③", "3", "④", "4", "⑤", "5", "⑥", "6",
	// figures and text; Astrolog's own listings write 1:59' and R
	"°", ":", "℞", "R", "×", "x", "·", "-", "—", "-", "–", "-", "−", "-",
	"…   ", "... ", "…", ".", "→ ", "->", "→", ">",
	"“", `"`, "”", `"`, "‘", "'", "’", "'",
}

var plainReplacer = strings.NewReplacer(plainPairs...)

// Plain is s with every symbol of plainPairs as its plain character, the last
// step of a frame drawn under --accessible. A letter of a name is not a symbol
// and stays as it was typed.
func Plain(s string) string { return plainReplacer.Replace(s) }
