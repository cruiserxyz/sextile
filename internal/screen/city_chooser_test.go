package screen

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/features/choosers"
	settingspopup "github.com/cruiserxyz/sextile/internal/screen/features/settings"
	"github.com/cruiserxyz/sextile/internal/settings"
)

// Default city, chosen in the settings popup (Sprint III piece 1, decisions
// 0015 and 0087), typed as a user types it over a real settings folder.

var lisbonPT = location.PlaceInfo{Name: "Lisbon", Country: "PT", Lat: 38.7167, Lon: -9.1333, TZ: "Europe/Lisbon"}

const cityFile = "version = 1\n\n[place]\nname = \"Berlin\"\ncountry = \"DE\"\nzone = \"Europe/Berlin\"\nlatitude = 52.52\nlongitude = 13.405\n"

// Enter on "Default city" opens the city chooser over Settings; Lisbon chosen
// there is the file's place, every key of it, and Default city at once, asked
// again there; the chart open before keeps its own city; Settings shows the
// row's new value and is on top again.
func TestNowsCityIsChosenInSettingsAndMovesNowAlone(t *testing.T) {
	d := defaultsScreen(t, cityFile)
	d.openChartFile("anna")
	annaWas := d.chart("anna").Location
	d.toRow("Default city")
	d.press(keyMsg("enter"))
	if got := topKind(d.m); got != string(choosers.KindCity) {
		t.Fatalf("Enter on Default city opened %q", got)
	}
	if !strings.Contains(popupText(d.m), "City") || !strings.Contains(popupText(d.m), "Settings") {
		t.Fatalf("the city chooser is not drawn over Settings:\n%s", popupText(d.m))
	}
	d.typeAndEnter("lisbon pt")
	s, _, err := settings.Read()
	if err != nil {
		t.Fatal(err)
	}
	c, ok := s.Place()
	if !ok || c.Place.Name != "Lisbon" || c.Place.Country != "PT" || c.Place.TZ != "Europe/Lisbon" || c.Place.Lat != 38.7167 || c.Place.Lon != -9.1333 {
		t.Fatalf("the file's place is %+v (%v):\n%s", c.Place, ok, fileText(t))
	}
	if d.m.sit.Place() != lisbonPT {
		t.Errorf("Default city is %+v, want Lisbon, PT", d.m.sit.Place())
	}
	if got := d.chart("anna").Location; got != annaWas {
		t.Errorf("anna moved to %+v", got)
	}
	if q, _, ok := d.m.textWanted(); ok && q.place == lisbonPT && (!d.m.textAsked || d.m.textAsk != q) {
		t.Errorf("Now's text was not asked again at Lisbon")
	}
	if topKind(d.m) != string(settingspopup.Kind) || len(d.m.popups) != 1 {
		t.Fatalf("after the choice the stack is %q (%d)", topKind(d.m), len(d.m.popups))
	}
	if box := strings.Join(settingsBox(d.m), "\n"); !strings.Contains(box, "Default city Lisbon, PT") {
		t.Errorf("the row does not show Lisbon:\n%s", box)
	}
}

// The city Now already has, chosen again, writes nothing.
func TestTheSameCityWritesNothing(t *testing.T) {
	d := defaultsScreen(t, cityFile)
	d.toRow("Default city")
	d.press(keyMsg("enter"))
	d.typeAndEnter("berlin")
	if got := fileText(t); got != cityFile {
		t.Errorf("the file changed:\n%s", got)
	}
}

// A first start with no city is ready with no charts and opens Settings on
// Default city, the computer's zone typed as the search (decision 0015); the
// city chosen there casts the charts and the screen is no longer bare.
func TestAFirstStartOpensSettingsOnNowsCity(t *testing.T) {
	s := settingsFile(t, "version = 1\n")
	d := startDefaultsAt(t, s, false, settingspopup.Config{Zone: func() string { return "Europe/Lisbon" }})
	if d.m.st.Bare() == "" || d.m.sit.HasCharts() {
		t.Fatalf("no bare screen: bare %q, charts %v", d.m.st.Bare(), d.m.sit.HasCharts())
	}
	if got := topKind(d.m); got != string(choosers.KindCity) || len(d.m.popups) != 2 {
		t.Fatalf("the first start opened %q (%d popups)", got, len(d.m.popups))
	}
	text := popupText(d.m)
	if !strings.Contains(text, "Lisbon") || !strings.Contains(text, "Settings") {
		t.Fatalf("the chooser is not searched for the zone's city over Settings:\n%s", text)
	}
	d.press(keyMsg("enter"))
	if !d.m.sit.HasCharts() || d.m.st.Bare() != "" {
		t.Fatalf("no charts after the choice: bare %q", d.m.st.Bare())
	}
	if got := d.m.sit.Place(); got.Name != "Lisbon" || got.TZ == "" {
		t.Errorf("Default city is %+v", got)
	}
	if c, ok := d.m.held.Place(); !ok || c.Place.Name != "Lisbon" {
		t.Errorf("the settings held no Lisbon: %+v", c)
	}
	if topKind(d.m) != string(settingspopup.Kind) {
		t.Errorf("after the choice the top is %q, want Settings", topKind(d.m))
	}
	// The Log said the city was not set; its last City line now says which
	// city is, so the Log holds no line that is no longer true.
	var last string
	for _, l := range d.m.panelLines() {
		if l.Group == door.GroupCity {
			last = l.Text
		}
	}
	if last != "The default city is Lisbon, PT" {
		t.Errorf("after the choice the Log's last City line is %q", last)
	}
}

// Esc on the chooser at the first start leaves Settings open, its cursor on
// Default city (Enter opens the chooser again), the screen bare: a way to a
// city is still on screen.
func TestEscAtTheFirstStartLeavesSettingsOnTheCity(t *testing.T) {
	s := settingsFile(t, "version = 1\n")
	d := startDefaultsAt(t, s, false, settingspopup.Config{Zone: func() string { return "Etc/UTC" }})
	d.press(keyMsg("esc"))
	if topKind(d.m) != string(settingspopup.Kind) || d.m.st.Bare() == "" {
		t.Fatalf("after Esc the top is %q, bare %q", topKind(d.m), d.m.st.Bare())
	}
	d.press(keyMsg("enter"))
	if topKind(d.m) != string(choosers.KindCity) {
		t.Errorf("Enter on the city row opened %q", topKind(d.m))
	}
}

// I10, no dead end: with Settings and its chooser closed the bare screen's
// key bar offers Settings by its keys, and `, c s` opens it on Default city
// again. The rule breaks for the same screen drawn with a bar that does not
// name it, and holds on a screen with charts whatever its bar says.
func TestABareScreenOffersSettings(t *testing.T) {
	s := settingsFile(t, "version = 1\n")
	d := startDefaultsAt(t, s, false)
	before := d.m
	d.press(keyMsg("esc"), keyMsg("esc"))
	if len(d.m.popups) != 0 {
		t.Fatalf("two Esc left %d popups", len(d.m.popups))
	}
	bar := d.m.keyBar()
	if !strings.Contains(ansi.Strip(bar), "Settings") || !strings.Contains(ansi.Strip(bar), ", c s") {
		t.Errorf("the bare screen's bar offers no Settings: %q", ansi.Strip(bar))
	}
	if br := d.m.BrokenRules(before, nil); len(br) != 0 {
		t.Errorf("rules broken on the bare screen: %+v", br)
	}
	frame := d.m.View()
	lines := strings.Split(frame, "\n")
	lines[len(lines)-1] = " Quit: <q>"
	if said := d.m.deadEnd(strings.Join(lines, "\n")); said == "" {
		t.Error("I10 holds for a bare screen whose bar offers no Settings")
	}
	d.press(typed(","), typed("c"), typed("s"))
	if topKind(d.m) != string(choosers.KindCity) {
		t.Errorf("`, c s` on the bare screen opened %q", topKind(d.m))
	}
	c := defaultsScreen(t, cityFile)
	if said := c.m.deadEnd(" Quit: <q>"); said != "" {
		t.Errorf("I10 broke on a screen with charts: %s", said)
	}
	if strings.Contains(ansi.Strip(c.m.keyBar()), "Settings") {
		t.Errorf("a screen with charts offers Settings on its bar: %q", ansi.Strip(c.m.keyBar()))
	}
}

// `,l` and Ctrl+L open Default city chooser alone, over the charts: a choice
// moves Now as the row's chooser does and leaves no popup; Esc leaves it
// with the file as it was.
func TestCommaLAndCtrlLChooseNowsCity(t *testing.T) {
	for name, press := range map[string][]tea.KeyMsg{",l": {typed(","), typed("l")}, "ctrl+l": {{Type: tea.KeyCtrlL}}} {
		t.Run(name, func(t *testing.T) {
			d := defaultsScreen(t, cityFile)
			d.openChartFile("anna")
			annaWas := d.chart("anna").Location
			d.press(press...)
			if got := topKind(d.m); got != string(choosers.KindCity) || len(d.m.popups) != 1 {
				t.Fatalf("%s opened %q (%d popups)", name, got, len(d.m.popups))
			}
			d.press(keyMsg("esc"))
			if len(d.m.popups) != 0 || fileText(t) != cityFile {
				t.Fatalf("Esc left %d popups, the file:\n%s", len(d.m.popups), fileText(t))
			}
			d.press(press...)
			d.typeAndEnter("lisbon pt")
			if c, ok := d.m.held.Place(); !ok || c.Place.Name != "Lisbon" || d.m.sit.Place() != lisbonPT {
				t.Fatalf("held %+v, Default city %+v", c.Place, d.m.sit.Place())
			}
			if got := d.chart("anna").Location; got != annaWas {
				t.Errorf("anna moved to %+v", got)
			}
			if len(d.m.popups) != 0 {
				t.Errorf("after the choice %q is open", topKind(d.m))
			}
		})
	}
}

// With no charts `,l` opens as Settings does at a first start: Settings on
// Default city, the chooser over it.
func TestCommaLWithNoChartsOpensSettingsOnNowsCity(t *testing.T) {
	s := settingsFile(t, "version = 1\n")
	d := startDefaultsAt(t, s, false, settingspopup.Config{Zone: func() string { return "Etc/UTC" }})
	d.press(keyMsg("esc"), keyMsg("esc"))
	if len(d.m.popups) != 0 {
		t.Fatalf("Esc twice left %q", topKind(d.m))
	}
	d.press(typed(","), typed("l"))
	if got := topKind(d.m); got != string(choosers.KindCity) || len(d.m.popups) != 2 {
		t.Fatalf("`,l` opened %q (%d popups)", got, len(d.m.popups))
	}
}
