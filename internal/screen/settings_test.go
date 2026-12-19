package screen

import (
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/settings"
	"github.com/cruiserxyz/sextile/internal/testenv"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// settingsOf is the settings a file of text gives, read as a start reads them.
func settingsOf(t *testing.T, text string) settings.Settings {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", testenv.Dir(t))
	if err := os.MkdirAll(settings.Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings.Path(), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	s, _, err := settings.Read()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// The screen takes its place, frame, house display and clock from the
// settings it is started with, not from preferences.yaml.
func TestTheScreenReadsTheSettings(t *testing.T) {
	s := settingsOf(t, `version = 1
[place]
name = "Berlin"
zone = "Europe/Berlin"
[chart]
houses = "Koch"
zodiac = "sidereal Lahiri"
nodes = "true"
lilith = "natural"
houses_shown_as = "number"
[clock]
hours = 12
dates = "day-first"
`)
	m := New(Options{Settings: s})
	batch, ok := m.startCmds()[3]().(tea.BatchMsg)
	if !ok {
		t.Fatal("the start's fourth command is not the batch of reads")
	}
	msg, ok := batch[0]().(prefsMsg)
	if !ok || msg.candidate == nil || msg.candidate.Place.Name != "Berlin" || msg.candidate.Place.TZ != "Europe/Berlin" {
		t.Fatalf("Now's place from the settings: %+v", msg)
	}
	next, _ := m.Update(msg)
	m = next.(Model)
	lahiri, _ := recipe.ParseZodiacRecord("sidereal Lahiri")
	if m.lens.Houses != recipe.Koch || m.lens.Zodiac != lahiri || m.lens.Objects.Nodes != recipe.NodesTrueNatural || m.houseForm() != panel.HouseNumber {
		t.Fatalf("the frame from the settings: %+v %v", m.lens, m.houseForm())
	}
	if c := m.clock(); !c.Hours12 || !c.DayFirst {
		t.Fatalf("the clock held: %+v", c)
	}
}

// A note of the reader (a bad value outside [place] and [chart], a key Sextile
// does not know) is one report each.
func TestTheSettingsNotesAreReported(t *testing.T) {
	s := settingsOf(t, "[clock]\nhours = 13\nseconds = true\n")
	m := New(Options{Settings: s}).applySettings(s)
	if len(m.Reports()) != 2 || !strings.Contains(m.Reports()[0], "line 2 says hours = 13") {
		t.Fatalf("reports: %q", m.Reports())
	}
}

// A settings file Sextile cannot use: decision 0078's words for each fault,
// on whole lines.
func TestASettingsFileSextileCannotUse(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		says       string
	}{
		{"a bad value", "version = 1\n[chart]\nhouses = \"Placidu\"\n", "Line 3 of %s" + ` says houses = "Placidu", and Placidu is not a house system Sextile knows; Placidus is. Your settings file was not changed.` + "\nCorrect that line, then start Sextile again."},
		{"does not parse", "version = 1\n\n[chart\n", "%s cannot be read from line 3 on. Your settings file was not changed.\nCorrect that line, then start Sextile again."},
		{"newer", "version = 2\n", "%s was written by a newer Sextile. Your settings file was not changed.\nStart that Sextile, or move the file somewhere safe and start again with the built-in settings."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", testenv.Dir(t))
			os.MkdirAll(settings.Dir(), 0o700)
			os.WriteFile(settings.Path(), []byte(tc.text), 0o600)
			_, _, err := settings.Read()
			if err == nil {
				t.Fatal("the file was used")
			}
			want := "Sextile can't start: " + strings.Replace(tc.says, "%s", settings.Path(), 1)
			if got := SettingsRefusal(err); got != want {
				t.Errorf("said\n%s\nwant\n%s", got, want)
			}
		})
	}
}

// `[keys] leader` is the key that opens the commands: the comma menu opens on
// it, the comma no longer does, and the key bar names it.
func TestTheLeaderKeyComesFromTheSettings(t *testing.T) {
	sessionSandbox(t)
	s := settingsOf(t, "version = 1\n[keys]\nleader = \";\"\n")
	m := New(offline(Options{Settings: s}))
	m.width, m.height = 132, 40
	m = setUp(t, m)
	m, _ = keysIn(t, m, ",")
	if m.st.Leader().Pending {
		t.Fatal("the comma opened the commands while the settings name ;")
	}
	m, _ = keysIn(t, m, ";")
	if !m.st.Leader().Pending {
		t.Fatal("; did not open the commands")
	}
	m, _ = keysIn(t, m, "esc")
	if bar := ansi.Strip(m.keyBar()); !strings.Contains(bar, ";") {
		t.Errorf("the key bar does not name the leader ;: %q", bar)
	}
}

// `[symbols.aspects]` reaches the Aspects panel as the screen draws it: a
// Quintile in the chart's frame is drawn with the user's sign.
func TestTheUsersAspectSignsReachTheAspectsPanel(t *testing.T) {
	s := settingsOf(t, "version = 1\n[symbols.aspects]\nQuintile = \"Q5\"\n")
	d, _ := removeScreen(t, annaPlain)
	d.m.held = s
	d.m.opt.Config = Config{Color: ColorNever}
	d.key("up") // Anna
	qui, ok := d.m.lens.AspectRegistry.ByAbbrev("Qui")
	if !ok {
		t.Fatal("fixture: this Astrolog has no Quintile")
	}
	f := *d.m.textFrame
	a := aspect.NewObjectAspect(objSun(), objMoon(), qui.Kind, aspect.Orb(20.0/60))
	a.Power = 1e6
	f.Aspects = append([]aspect.Aspect{a}, f.Aspects...)
	d.m.textFrame = &f
	_, rows := aspectsDrawn(t, d.m)
	if cell := rows[0][:max(strings.Index(rows[0], "("), 0)]; !strings.Contains(cell, "Q5") {
		t.Errorf("the first cell is %q, want the Quintile drawn with the user's sign Q5", rows[0])
	}
}
