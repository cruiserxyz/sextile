package panel

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// Every cell the grid draws is listed where it stands, and nothing else is: a
// cell off the grid is not listed, and the entered row's, which would fall off
// it, is listed lit in the last cell.
func TestEveryAspectCellDrawnIsListedWhereItStands(t *testing.T) {
	trine := aspect.AspectKind{Name: "Trine"}
	rows := []aspect.Aspect{
		{AObject: objSun, BObject: objMoon, Kind: trine, Power: 9, Orb: 1},
		{AObject: objSun, BObject: objSaturn, Kind: trine, Power: 8, Orb: 2},
		{AObject: objMoon, BObject: objSaturn, Kind: trine, Power: 7, Orb: 3},
		{AObject: objMoon, BObject: objMars, Kind: trine, Power: 6, Orb: 4},
		{AObject: objMars, BObject: objSaturn, Kind: trine, Power: 5, Orb: 5},
	}
	var cells []AspectCell
	bag := AspectsBag{Rows: rows, Settled: true, Listed: &cells, Entered: EnteredMark{Tab: "Aspects", First: objSaturn, Other: objMars, Kind: trine}}
	body := strings.Split(ansi.Strip(RenderAspectsTabRows(bag, 2*AspectColWidth, 2, colour)), "\n")
	if len(cells) != 4 {
		t.Fatalf("%d cells listed on a grid of four", len(cells))
	}
	for _, c := range cells {
		if got := ansi.Cut(body[c.Line], c.Col, c.Col+ansi.StringWidth(c.Text)); got != c.Text || got == "" {
			t.Errorf("%s %s: %q drawn at line %d cell %d, listed %q", c.First.Name, c.Second.Name, got, c.Line, c.Col, c.Text)
		}
		if want := c.First == objMars; c.Lit != want {
			t.Errorf("%s %s: lit %v, want %v", c.First.Name, c.Second.Name, c.Lit, want)
		}
	}
}
