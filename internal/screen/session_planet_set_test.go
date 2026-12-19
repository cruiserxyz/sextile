package screen

import (
	"strings"
	"testing"

	"github.com/cruiserxyz/sextile/internal/store"
)

// A session's drawn set is the planet set of every panel: restored with the
// Sun, the Moon and Pluto alone, the Aspects panel draws Anna's Sun sextile
// Pluto and names no other body.
func TestARestoredPlanetSetReachesTheAspectsPanel(t *testing.T) {
	sessionSandbox(t)
	pool(t, "anna.as", annaPool)
	h := open(t)
	anna := copyIn(t, h, "anna.as")
	s := h.Session()
	s.Name = "scratch"
	s.Drawn = []string{"Sun", "Moon", "Pluto"}
	s.Slots = []store.SessionSlot{{Chart: anna, Usable: true, Selected: true}}
	writeSession(t, h, s)

	d := startRestored(t)
	d.key("up") // Anna
	_, rows := aspectsDrawn(t, d.m)
	if !strings.Contains(strings.Join(rows, "\n"), "☉ ⚹ ♇") {
		t.Fatalf("the Aspects panel does not draw the Sun sextile Pluto: %q (reports %q)", rows, d.m.Reports())
	}
	for _, other := range []string{"Mercury", "Venus", "Mars", "Jupiter", "Saturn", "Uranus", "Neptune", "Chiron", "☿", "♀", "♂", "♃", "♄", "♅", "♆", "⚷", "☊"} {
		for _, row := range rows {
			if strings.Contains(row, other) {
				t.Errorf("the session draws the Sun, the Moon and Pluto alone, and an Aspects row names %s: %q", other, row)
			}
		}
	}
}
