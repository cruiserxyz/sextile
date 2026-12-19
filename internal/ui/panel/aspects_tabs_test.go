package panel

import (
	"strings"
	"testing"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// The Aspects tabs' renderers, ported from the old screen's tabs_test.go (C13
// to C15) and aspect_waterfall_test.go.

// The panel body draws the angles as A/M/D/I.
func TestAspectsPanelShowsAngles(t *testing.T) {
	mk := func(b aspect.Object, pow float64) aspect.Aspect {
		a := aspect.NewObjectAspect(objSun, b, kindOf("Squ"), aspect.Orb(1))
		a.Power = pow
		return a
	}
	bag := AspectsBag{Settled: true, Rows: []aspect.Aspect{
		mk(objAscendant, 4), mk(objMidheaven, 3), mk(objDescendant, 2), mk(objNadir, 1),
	}}
	out := RenderAspectsTabRows(bag, 40, 4, plain)
	for _, want := range []string{"☉ □ A", "☉ □ M", "☉ □ D", "☉ □ I"} {
		if !strings.Contains(out, want) {
			t.Errorf("Aspects panel lacks %q:\n%s", want, out)
		}
	}
}

func ownAspects() []aspect.Aspect {
	mk := func(a, b aspect.Object, k aspect.AspectKind, orb, power float64) aspect.Aspect {
		asp := aspect.NewObjectAspect(a, b, k, aspect.Orb(orb))
		asp.Power = power
		return asp
	}
	return []aspect.Aspect{
		mk(objSun, objMoon, kindOf("Squ"), 0.5, 22),
		mk(objVenus, objJupiter, kindOf("Sex"), 3.0, 8.4),
	}
}

func crossAspects() []question.OverlayAspect {
	return []question.OverlayAspect{
		{TransitObject: objSaturn, NatalObject: objSun, Kind: kindOf("Squ"), Orb: 0.5, Power: 9, Applying: true},
		{TransitObject: objJupiter, NatalObject: objMoon, Kind: kindOf("Tri"), Orb: 1.4, Power: 6},
	}
}

// The own tab draws the chart's own waterfall and nothing of the pair; the
// pair tab draws the cross list over the full inner height, no header row.
func TestEachTabDrawsItsOwnList(t *testing.T) {
	bag := AspectsBag{Rows: ownAspects(), Cross: crossAspects(), Settled: true}
	own := RenderAspectsTabRows(bag, 64, 4, accessible)
	if own != renderAspectWaterfall(bag.Rows, nil, nil, 64, 4, accessible, EnteredMark{}, nil) || strings.Contains(own, BodyGlyph(objSaturn)) {
		t.Errorf("own tab body %q is not the chart's own waterfall", own)
	}
	cross := RenderAspectsTabCross(bag, 64, 4, accessible)
	if cross != renderCrossAspectWaterfall(bag.Cross, nil, nil, 64, 4, accessible, true, EnteredMark{}, nil) {
		t.Errorf("pair tab body %q is not the cross waterfall", cross)
	}
	if n := len(strings.Split(cross, "\n")); n != 4 {
		t.Errorf("pair tab used %d rows, want the full inner height 4", n)
	}
	if !strings.Contains(cross, "'A)") {
		t.Errorf("a pair with Now shows no phase: %q", cross)
	}
	bag.Synastry = true
	if two := RenderAspectsTabCross(bag, 64, 4, accessible); strings.Contains(two, "'A)") || strings.Contains(two, "'S)") || !strings.Contains(two, "(0°30')") {
		t.Errorf("a pair of two open charts shows a phase: %q", two)
	}
}

// A settled frame with no aspects says so; a frame not settled says nothing.
func TestAnEmptyListSaysSoOnlyWhenSettled(t *testing.T) {
	if got := RenderAspectsTabCross(AspectsBag{Rows: ownAspects(), Settled: true}, 64, 4, accessible); got != CrossEmptyLine {
		t.Errorf("empty pair tab = %q", got)
	}
	if got := RenderAspectsTabRows(AspectsBag{Settled: true}, 64, 4, accessible); got != OwnEmptyLine {
		t.Errorf("empty own tab = %q", got)
	}
	for _, got := range []string{RenderAspectsTabRows(AspectsBag{}, 64, 4, accessible), RenderAspectsTabCross(AspectsBag{}, 64, 4, accessible)} {
		if got != "" {
			t.Errorf("a frame not settled says %q", got)
		}
	}
}

// The rows a list holds at a width, for the scroll bar: each tab counts its
// own list.
func TestAspectRowsHeldCountsTheTabsList(t *testing.T) {
	bag := AspectsBag{Rows: ownAspects()[:1], Cross: crossAspects()}
	if got := AspectRowsHeld(bag, false, AspectColWidth, plain); got != 1 {
		t.Errorf("own list holds %d rows in one column, want 1", got)
	}
	if got := AspectRowsHeld(bag, true, AspectColWidth, plain); got != 2 {
		t.Errorf("pair list holds %d rows in one column, want 2", got)
	}
	if got := AspectRowsHeld(bag, true, 2*AspectColWidth, plain); got != 1 {
		t.Errorf("pair list holds %d rows in two columns, want 1", got)
	}
}
