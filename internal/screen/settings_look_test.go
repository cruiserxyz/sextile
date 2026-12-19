package screen

import (
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/cruiserxyz/sextile/internal/screen/features/choosers"
	"github.com/cruiserxyz/sextile/internal/settings"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
)

// The Commands key and the two colours, changed in the settings popup (Sprint
// III piece 2, decisions 0083 and 0076), typed as a user types them over a real
// settings folder.

// Enter on "Commands key" opens its chooser over Settings; "." chosen there is
// the file's commands key and the screen's at once: "." opens the commands and
// "," no longer does.
func TestTheCommandsKeyIsChosenInSettingsAndHoldsAtOnce(t *testing.T) {
	d := defaultsScreen(t, cityFile)
	d.toRow("Commands key")
	d.press(keyMsg("enter"))
	if got := topKind(d.m); got != string(choosers.KindCommandsKey) {
		t.Fatalf("Enter on Commands key opened %q", got)
	}
	d.typeAndEnter(".")
	s, _, err := settings.Read()
	if err != nil {
		t.Fatal(err)
	}
	if !s.Holds("keys.leader", ".") {
		t.Fatalf("the file's commands key is %q:\n%s", s.Leader(), fileText(t))
	}
	if box := strings.Join(settingsBox(d.m), "\n"); !strings.Contains(box, "Commands key .") {
		t.Errorf("the row does not show the new key:\n%s", box)
	}
	d.press(keyMsg("esc"))
	d.press(typed(","))
	if d.m.st.Leader().Pending {
		t.Errorf("`,` still opens the commands")
	}
	d.press(typed("."))
	if !d.m.st.Leader().Pending {
		t.Errorf("`.` does not open the commands")
	}
}

// The Commands key chooser offers only keys that type a sign and that no key
// of the main screen or of Details runs: never a letter, a digit, q or `?`, so
// no key stops doing what it did. The key in force is among them.
func TestTheCommandsKeyChooserOffersOnlyFreeKeys(t *testing.T) {
	free := commandsKeys(keys.DefaultKeys())
	if !slices.Contains(free, ",") || !slices.Contains(free, ".") {
		t.Fatalf("the free keys are %q", free)
	}
	for _, k := range free {
		r := []rune(k)
		if len(r) != 1 || unicode.IsLetter(r[0]) || unicode.IsDigit(r[0]) || unicode.IsSpace(r[0]) || k == "?" {
			t.Errorf("%q is offered", k)
		}
		for _, table := range [][]keys.BindingEntry{mainBindings(keys.DefaultKeys()), detailsBindings(keys.DefaultKeys())} {
			if id := keys.MatchBinding(typed(k), table); id != keys.BindingNone {
				t.Errorf("%q is offered but runs binding %d", k, id)
			}
		}
	}
}

// Enter on each colour row opens its chooser over Settings; the colour chosen
// there is the file's and in force at once.
func TestTheColoursAreChosenInSettingsAndHoldAtOnce(t *testing.T) {
	for _, c := range []struct {
		row, key, typed string
		kind            string
		inForce         func(Config) string
	}{
		{"Focus colour", "colours.focus", "9", string(choosers.KindFocusColour), func(c Config) string { return c.FocusColourName }},
		{"Cursor row colour", "colours.cursor_row", "200", string(choosers.KindCursorRowColour), func(c Config) string { return c.CursorRowColourName }},
	} {
		t.Run(c.row, func(t *testing.T) {
			d := defaultsScreen(t, cityFile)
			d.toRow(c.row)
			d.press(keyMsg("enter"))
			if got := topKind(d.m); got != c.kind {
				t.Fatalf("Enter on %s opened %q", c.row, got)
			}
			d.typeAndEnter(c.typed)
			s, _, err := settings.Read()
			if err != nil {
				t.Fatal(err)
			}
			if !s.Holds(c.key, c.typed) {
				t.Fatalf("the file does not hold %s = %s:\n%s", c.key, c.typed, fileText(t))
			}
			if got := c.inForce(d.m.style()); got != c.typed {
				t.Errorf("the colour in force is %q, want %q", got, c.typed)
			}
			if box := strings.Join(settingsBox(d.m), "\n"); !strings.Contains(box, c.row+" "+c.typed) {
				t.Errorf("the row does not show %s:\n%s", c.typed, box)
			}
		})
	}
}

// The colour in force, chosen again, writes nothing.
func TestTheSameColourWritesNothing(t *testing.T) {
	d := defaultsScreen(t, cityFile)
	d.toRow("Focus colour")
	d.press(keyMsg("enter"))
	d.typeAndEnter("10")
	if got := fileText(t); got != cityFile {
		t.Errorf("the file changed:\n%s", got)
	}
}
