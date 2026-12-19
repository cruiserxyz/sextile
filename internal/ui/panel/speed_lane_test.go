package panel

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/astrologstyle"
	"github.com/cruiserxyz/sextile/internal/ui/term"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// A blank speed lane keeps the lane's width and shows no bar, station mark or
// Moon word; the ℞ cell stays, as Astrolog's sign of the speed.
func TestNoSpeedLaneIsBlankAndAsWide(t *testing.T) {
	sun := aspect.Position{Object: aspect.Object{Number: 1, Name: "Sun"}, Speed: 1.0}
	moon := aspect.Position{Object: aspect.Object{Number: 2, Name: "Moon"}, Speed: 13.0}
	ov := HouseOverlay{MoonLane: map[int]string{2: MoonLaneVoid}, Stations: map[int]Station{1: StationRetro}}
	blank := ov
	blank.NoSpeedLane = true
	for _, p := range []aspect.Position{sun, moon} {
		_, full := speedField(p, ov, colour)
		_, empty := speedField(p, blank, colour)
		if ansi.StringWidth(full) != ansi.StringWidth(empty) {
			t.Errorf("%s: the blank lane is %d cells, the lane %d", p.Object.Name, ansi.StringWidth(empty), ansi.StringWidth(full))
		}
		if strings.TrimSpace(empty) != "" {
			t.Errorf("%s: the blank lane shows %q", p.Object.Name, empty)
		}
	}
	retro := aspect.Position{Object: aspect.Object{Number: 3, Name: "Mercury"}, Speed: -0.5}
	if rx, lane := speedField(retro, blank, colour); rx != "℞" || lane != "   " {
		t.Errorf("a retrograde body's blank lane: %q %q, want the ℞ kept", rx, lane)
	}
}

// Under --accessible a Bodies row is Astrolog's own text: no glyph, 20Sco58,
// R, and the speed whole as its listing prints it; its house column stands
// where the drawn row has it.
func TestAPlainRowIsAstrologsText(t *testing.T) {
	ov := HouseOverlay{Stations: map[int]Station{7: StationRetro}}
	for _, c := range []struct {
		p    aspect.Position
		want string
	}{
		{aspect.Position{Object: objMercury, Longitude: 230.97, Speed: -0.026}, "Mercury   20Sco58 R -0.026"},
		{aspect.Position{Object: objMoon, Longitude: 5.14, Speed: 13.18}, "Moon       5Ari08   +13.18"},
		{aspect.Position{Object: objSaturn, Longitude: 5.14, Speed: -95.7}, "Saturn     5Ari08   S/R"},
		{aspect.Position{Object: objAscendant, Longitude: 5.14}, "Asc        5Ari08"},
	} {
		c.p.House = 5
		row := term.Plain(FormatPositionRowStyled(c.p, astrologstyle.BodyRow{}, accessible, ov))
		if got := strings.TrimRight(row[:bodyLeadWidth], " "); got != c.want {
			t.Errorf("%s: %q, want %q", c.p.Object.Name, got, c.want)
		}
		drawn := FormatPositionRowStyled(c.p, astrologstyle.BodyRow{}, plain, ov)
		if ansi.StringWidth(drawn) != len(row) || !strings.HasSuffix(drawn, row[bodyLeadWidth:]) {
			t.Errorf("%s: the house column moved: %q, drawn %q", c.p.Object.Name, row, drawn)
		}
	}
	if got := SpeedFigure(-95.7); got != "-95.70" {
		t.Errorf("a fast speed: %q, want -95.70, Astrolog's six characters", got)
	}
}

// Under --accessible an aspect cell is three letters a part, every cell of a
// list as wide.
func TestAPlainAspectCellIsAstrologsLetters(t *testing.T) {
	for want, a := range map[string]aspect.Aspect{
		"Sun Sep Moo (0:20'S) ": {AObject: objSun, BObject: objMoon, Kind: kindOf("Sep"), Orb: 0.34},
		"Mer Squ Asc(10:30'A) ": {AObject: objMercury, BObject: objAscendant, Kind: kindOf("Squ"), Orb: 10.5, Applying: true},
	} {
		if got := term.Plain(entry(a, astrologstyle.AspectStyle{}, accessible)); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
