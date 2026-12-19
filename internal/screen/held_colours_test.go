package screen

import (
	"testing"

	"github.com/cruiserxyz/sextile/internal/settings"
)

// The colours drawn are the held settings' at every draw: once the held
// settings take a new focus colour, the screen draws it, with no second copy
// left behind at its start value.
func TestTheColoursDrawnAreTheHeldSettings(t *testing.T) {
	m := New(Options{Settings: settingsOf(t, "[colours]\nfocus = 10\n")})
	m = m.applySettings(m.opt.Settings)
	if got := m.style().FocusColourName; got != "10" {
		t.Fatalf("fixture: the focus colour drawn is %q", got)
	}
	w, err := settings.Written([][2]string{{"colours.focus", "12"}})
	if err != nil {
		t.Fatal(err)
	}
	m.held = m.held.Take(w, "colours.focus")
	if got := m.style().FocusColourName; got != "12" {
		t.Errorf("the held settings say focus 12, the screen draws %q", got)
	}
}
