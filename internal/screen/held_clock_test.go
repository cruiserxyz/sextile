package screen

import (
	"os"
	"testing"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/settings"
)

// The settings popup wrote the 12-hour clock and the file cannot be read
// after: the chart text's clock and the settings in force (which the popup
// and the chart list read) still agree, on what was written.
func TestTheClockWrittenIsHeldWhenTheFileCannotBeRead(t *testing.T) {
	m := popupScreen(t, angularityText, settings.Flags{}, nil)
	if m.held.Hours12() || clockOf(m.held).Hours12 {
		t.Fatal("fixture: the clock is already 12 hours")
	}
	// the file is written, then cannot be read: a folder in its place
	if err := os.Remove(settings.Path()); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(settings.Path(), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, _, err := settings.Read(); err == nil {
		t.Fatal("fixture: the settings file still reads")
	}
	form, _ := m.held.HousesShownAs()
	m = m.display(door.Display{HouseForm: form, Hours12: true, DayFirst: m.held.DayFirst()})
	if !m.held.Hours12() {
		t.Error("the settings in force did not take the 12-hour clock written")
	}
	q, _, _ := m.textWanted()
	if want := clockOf(m.held).Clock(); q.clock != want {
		t.Errorf("the chart text is asked with the clock %+v, the settings in force spell %+v", q.clock, want)
	}
}

// After a write of the settings, a file that cannot be read back keeps the
// settings in force as they were, and the footer says so.
func TestASettingsFileThatCannotBeReadBackIsSaid(t *testing.T) {
	m := popupScreen(t, angularityText, settings.Flags{}, nil)
	if err := os.Remove(settings.Path()); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(settings.Path(), 0o700); err != nil {
		t.Fatal(err)
	}
	held := m.held
	m = m.takeSettings("clock.hours", "place.")
	if got := m.st.Notice().Text; got != "Your settings were written, but the file could not be read back." {
		t.Errorf("the footer says %q", got)
	}
	if clockOf(m.held) != clockOf(held) {
		t.Error("the settings in force changed on a read that failed")
	}
}
