package choosers

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// With every body unticked the chart draws the default bodies (the sitting
// takes an empty choice as none): the chooser keeps the ticks as they are and
// says what is drawn, and says it only then.
func TestAnEmptyBodiesChooserSaysTheDefaultBodiesAreDrawn(t *testing.T) {
	reg := []aspect.RegistryObject{{Object: aspect.Object{Number: 1, Name: "Sun"}}, {Object: aspect.Object{Number: 2, Name: "Moon"}}}
	st := Open(reg, recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{1}}, nil)
	if got := ansi.Strip(renderBodyModal(st, plainCfg, 100, 40)); strings.Contains(got, NoneTicked) {
		t.Errorf("with the Sun ticked the chooser says %q:\n%s", NoneTicked, got)
	}
	st.Selected = map[int]bool{1: false}
	got := ansi.Strip(renderBodyModal(st, plainCfg, 100, 40))
	if !strings.Contains(got, NoneTicked) {
		t.Errorf("with none ticked the chooser does not say %q:\n%s", NoneTicked, got)
	}
	if strings.Contains(got, "✓") {
		t.Errorf("the ticks did not stay as the user left them:\n%s", got)
	}
	// the default bodies' own chooser is not the chart's: no line there
	def := bodiesPopup{Body: st, done: func(door.Facts, BodiesResult, *door.Act) {}}
	if box := ansi.Strip(def.Lend(door.Lent{Style: plainCfg, Chrome: testChrome}).Box(door.Facts{}, 100, 40)); strings.Contains(box, NoneTicked) {
		t.Errorf("the default bodies' chooser says %q:\n%s", NoneTicked, box)
	}
}
