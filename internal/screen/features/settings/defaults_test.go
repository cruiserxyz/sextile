package settings

import (
	"testing"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/features/choosers"
)

// No bodies ticked where the file sets none: nothing is written, and the Log
// still says the built-in set is drawn.
func TestNoBodiesChosenIsSaidWithoutAWrite(t *testing.T) {
	writes := 0
	p, f := opened(t, Config{
		SetAll: func([][2]string) error { writes++; return nil },
		Unset:  func(string) error { writes++; return nil },
	})
	act := &door.Act{}
	p.applyDefault(f, 1, defaultChange{same: true, say: choosers.NoBodiesChosen}, act)
	said := false
	for _, op := range act.Ops() {
		if s, ok := op.(door.SayOp); ok && s.Say.Line == choosers.NoBodiesChosen {
			said = true
		}
	}
	if !said || writes != 0 {
		t.Errorf("said %v, %d writes; want the line and no write", said, writes)
	}
}
