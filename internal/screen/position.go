package screen

import "github.com/cruiserxyz/sextile/internal/ui/dialog"

// listCounter is a list's `N of M` for the box: the widest text it can read
// (the box is never narrower) and the call that writes it into the bottom
// edge, in the focus colour.
func listCounter(p *dialog.Position, cfg Config) *dialog.Counter {
	return &dialog.Counter{
		Widest: func() string { return dialog.Position{Cursor: max(p.Total, 1), Total: max(p.Total, 1)}.String() },
		Draw:   func(box string) string { return dialog.WithPositionCounter(box, *p, cfg, true) },
	}
}
