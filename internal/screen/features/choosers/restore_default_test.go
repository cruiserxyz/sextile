package choosers

import (
	"slices"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// sittingWithFileBodies is a sitting whose settings file draws the Sun and the
// Moon by default and whose session chose Mars alone.
func sittingWithFileBodies(t *testing.T, own bool) sitting.Sitting {
	t.Helper()
	before := astrolog.CurrentAvailability()
	astrolog.SetAvailability(astrolog.Availability{Default: []int{1, 2, 3}})
	t.Cleanup(func() { astrolog.SetAvailability(before) })
	place := location.PlaceInfo{Name: "Berlin", Country: "DE", Lat: 52.52, Lon: 13.4, TZ: "Europe/Berlin"}
	slots, err := store.NewSlots(time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC), place)
	if err != nil {
		t.Fatal(err)
	}
	lens := question.Hellenistic
	lens.Registry = aspect.Registry{
		{Object: aspect.Object{Number: 1, Name: "Sun"}},
		{Object: aspect.Object{Number: 2, Name: "Moon"}},
		{Object: aspect.Object{Number: 3, Name: "Mars"}},
	}
	file := recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{1, 2}}
	lens.Objects = file
	if own {
		lens.Objects = recipe.ObjectPolicy{Baseline: recipe.Explicit, Selection: []int{3}}
	}
	return sitting.Apply(sitting.New(), sitting.ChartsSetUp{Slots: slots, Lens: lens,
		Defaults: sitting.Defaults{Bodies: file}, BodiesOwn: own})
}

// run runs one input against a popup and the sitting; it returns the popup
// and the sitting after the transaction.
func run(t *testing.T, sit sitting.Sitting, p door.Popup, k tea.KeyMsg) (door.Popup, sitting.Sitting) {
	t.Helper()
	f := door.NewFacts(sit, state.State{}, nil, 132, 40)
	act := door.ActOf(func(a *door.Act) { p = p.Update(f, 1, k, a) })
	for _, o := range act.Ops() {
		if so, ok := o.(door.SittingOp); ok {
			sit = sitting.Apply(sit, so.Action)
		}
	}
	return p, sit
}

// openBodiesOn opens the bodies chooser on sit and returns its popup.
func openBodiesOn(t *testing.T, sit sitting.Sitting) bodiesPopup {
	t.Helper()
	for _, c := range Feature(Config{}).Commands {
		if c.ID != keys.BindingBodies {
			continue
		}
		act := door.ActOf(func(a *door.Act) { c.Run(door.NewFacts(sit, state.State{}, nil, 132, 40), a) })
		for _, o := range act.Ops() {
			if push, ok := o.(door.PushOp); ok {
				return push.Popup.(bodiesPopup)
			}
		}
	}
	t.Fatal("the bodies chooser did not open")
	return bodiesPopup{}
}

func tickedOf(p bodiesPopup) []int {
	var out []int
	for n, on := range p.Selected {
		if on {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

// The Restore row ticks the sitting's default bodies (the file's Sun and
// Moon), not the built-in ones; the close keeps them as no choice; and a
// chooser opened again shows them ticked (section 1 (c)).
func TestRestoreTicksAndClosesOnTheSittingsDefaultBodies(t *testing.T) {
	sit := sittingWithFileBodies(t, true)
	p := openBodiesOn(t, sit)
	if !slices.Equal(p.Defaults, []int{1, 2}) || !slices.Equal(tickedOf(p), []int{3}) {
		t.Fatalf("defaults %v, ticked %v", p.Defaults, tickedOf(p))
	}
	var next door.Popup = p
	next, sit = run(t, sit, next, tea.KeyMsg{Type: tea.KeyUp})
	next, sit = run(t, sit, next, tea.KeyMsg{Type: tea.KeyEnter})
	if got := tickedOf(next.(bodiesPopup)); !slices.Equal(got, []int{1, 2}) {
		t.Fatalf("Restore ticked %v, want the file's Sun and Moon", got)
	}
	if sit.BodiesOwn() || !slices.Equal(sit.Lens().Objects.Selected(), []int{1, 2}) {
		t.Fatalf("after Restore: own %v, drawn %v", sit.BodiesOwn(), sit.Lens().Objects.Selected())
	}
	_, sit = run(t, sit, next, tea.KeyMsg{Type: tea.KeyEsc})
	if sit.BodiesOwn() || !slices.Equal(sit.Lens().Objects.Selected(), []int{1, 2}) {
		t.Fatalf("after the close: own %v, drawn %v", sit.BodiesOwn(), sit.Lens().Objects.Selected())
	}
	if out := sit.ToWrite(store.Session{}); out.Drawn != nil {
		t.Fatalf("the close wrote drawn %q", out.Drawn)
	}
	if got := tickedOf(openBodiesOn(t, sit)); !slices.Equal(got, []int{1, 2}) {
		t.Fatalf("reopened with %v ticked, want Sun and Moon", got)
	}
}
