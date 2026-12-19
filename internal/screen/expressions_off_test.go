package screen

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/testenv/astrodir"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// A settings file that locks Astrolog's expressions off (-0~) cannot narrow a
// pair to each chart's chosen bodies. The chart keeps its bodies and the pair
// tab says its rows are not shown: never the unfiltered rows, never "no
// aspects". The Log says why once, however many frames land.
func TestALockedOffHostWithholdsThePairsRows(t *testing.T) {
	astrodir.Reduced(t, nil, "-0~")
	d, _ := removeScreen(t, openChart{file: "anna.as", text: annaPool, selected: true, bodies: []string{"Sun", "Moon"}},
		openChart{file: "bob.as", text: bobPool, selected: true, bodies: []string{"Mars"}})
	d.key("up").key("]").settle() // Bob in Anna
	f := d.m.textFrame
	if f == nil {
		t.Fatalf("no frame landed; the Log holds %q", d.m.Reports())
	}
	if !f.crossWithheld || len(f.cross.Aspects) != 0 || len(f.Positions) == 0 {
		t.Fatalf("the frame is withheld %v with %d pair rows and %d bodies, want withheld, no rows, the bodies kept",
			f.crossWithheld, len(f.cross.Aspects), len(f.Positions))
	}
	body := panel.RenderAspectsTabCross(aspectsBag(*f, true, nil), 120, 20, d.m.opt.Config)
	if !strings.Contains(body, panel.CrossWithheldLine) || strings.Contains(body, panel.CrossEmptyLine) {
		t.Errorf("the pair tab says %q, want %q", body, panel.CrossWithheldLine)
	}
	d.key("]").key("]").settle() // more frames land
	said := 0
	for _, r := range d.m.Reports() {
		if r == panel.PairExpressionsOffLog {
			said++
		}
		if strings.Contains(r, " was not cast") || strings.Contains(r, "astrolog:") {
			t.Errorf("the Log says %q", r)
		}
	}
	if said != 1 {
		t.Errorf("the Log says the expressions are off %d times, want once: %q", said, d.m.Reports())
	}
}

// A void month is held for the settings file it was read with: asked again
// under the same one it is not searched, and once the file locks expressions
// off no month read before stands for it, in the Timeline or the Moon's lane.
func TestAVoidMonthIsHeldForTheSettingsItWasReadWith(t *testing.T) {
	astrodir.Reduced(t, nil)
	ctx := context.Background()
	objects, aspects := registries()
	h := newVoidHold()
	req := astrolog.VoidRequest{Year: 2026, Month: time.October, Registry: aspect.Registry(objects), AspectRegistry: question.NewAspectRegistry(aspects)}
	for n, want := range []bool{true, false} {
		if _, asked, err := h.month(ctx, req); err != nil || asked != want {
			t.Fatalf("ask %d: searched %v, %v; want searched %v", n+1, asked, err, want)
		}
	}
	astrodir.Reduced(t, nil, "-0~")
	if res, _, err := h.month(ctx, req); !errors.Is(err, astrolog.ErrExpressionsOff) {
		t.Errorf("under the lock the month answers %d rows, %v; want ErrExpressionsOff", len(res.Rows), err)
	}
	if n := len(h.all()); n != 0 {
		t.Errorf("%d months read before the lock are still held", n)
	}
}

// The control: the same pair on the stock settings file shows its rows.
func TestTheStockHostShowsThePairsRows(t *testing.T) {
	astrodir.Reduced(t, nil)
	d, _ := removeScreen(t, openChart{file: "anna.as", text: annaPool, selected: true, bodies: []string{"Sun", "Moon"}},
		openChart{file: "bob.as", text: bobPool, selected: true, bodies: []string{"Mars"}})
	d.key("up").key("]").settle()
	if f := d.m.textFrame; f == nil || f.crossWithheld || len(f.cross.Aspects) == 0 {
		t.Fatalf("the stock host shows no pair rows: %+v", f)
	}
}

// The withheld line fits the narrowest Aspects panel whole: its reason is
// never cut off.
func TestTheWithheldLineFitsTheNarrowestPanel(t *testing.T) {
	if w := lipgloss.Width(panel.CrossWithheldLine); w > MinPanelWidth-2 {
		t.Errorf("the withheld line is %d cells, the narrowest panel holds %d", w, MinPanelWidth-2)
	}
}
