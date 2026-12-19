package screen

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/screen/features/choosers"
	"github.com/cruiserxyz/sextile/internal/settings"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// The settings files these tests start from: a comment, a blank line, a city
// and a setting that is no chart default; and preferences.yaml.
const (
	keepSettings = "# my settings\nversion = 1\n\n[place]\nname = \"Utrecht\"\ncountry = \"NL\"\nlatitude = 52.09\nlongitude = 5.12\nzone = \"Europe/Amsterdam\"\n\n[clock]\nhours = 12\n"
	// noCoords names its city alone, found in the atlas by name.
	noCoords  = "version = 1\n[place]\nname = \"Utrecht\"\nzone = \"Europe/Amsterdam\"\n"
	keepPrefs = "version: 1\nhouse_display: marked\nlocation:\n  name: Utrecht\n"
)

// keptAspects are the two first aspects this Astrolog counts, by name.
func keptAspects(t *testing.T) []string {
	t.Helper()
	_, rows := registries()
	var out []string
	for _, r := range rows {
		if r.CountsAnything() && len(out) < 2 {
			out = append(out, r.Kind.Name)
		}
	}
	if len(out) != 2 {
		t.Fatal("this Astrolog counts fewer than two aspects")
	}
	return out
}

// keepSetup is the sandbox with the settings file text, preferences.yaml, and
// a session whose own choice is the aspects and bodies given, Now cast in
// Koch, sidereal Lahiri and the true Node with the true Lilith. It returns the
// session folder.
func keepSetup(t *testing.T, text string, aspects, bodies []string) string {
	t.Helper()
	dir := sessionSandbox(t)
	if err := os.MkdirAll(settings.Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	writeText(t, settings.Path(), text)
	writeText(t, filepath.Join(settings.Dir(), "preferences.yaml"), keepPrefs)
	h := open(t)
	sess := h.Session()
	sess.Aspects, sess.Drawn = aspects, bodies
	sess.Frames = []store.FrameRecord{{Floating: true, Houses: recipe.Koch, HasHouses: true, From: store.FrameFromChosen,
		Zodiac: recipe.Lahiri.RecordName(), HasZodiac: true, Nodes: recipe.NodesTrue, HasNodes: true}}
	writeSession(t, h, sess)
	return dir
}

// keepStart starts the screen on the session and settings file now on disk.
func keepStart(t *testing.T) *driver {
	t.Helper()
	s, _, err := settings.Read()
	if err != nil {
		t.Fatal(err)
	}
	m := New(offline(Options{Session: open(t), Settings: s, Now: func() time.Time { return restoreNow }}))
	m.width, m.height = 132, 40
	d := &driver{t: t, m: m}
	for _, msg := range []tea.Msg{probedMsg{}, ephemerisMsg{}, prefsMsg{candidate: &berlinCity, settings: s},
		atlasMsg{index: []location.Indexed{}}, objectsMsg{rows: restoreRegistry()}, aspectsMsg{rows: func() []aspect.RegistryAspect { _, a := registries(); return a }()}} {
		d.send(msg)
	}
	return d.settle()
}

func writeText(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// bodyNumbers are the numbers of the named bodies, ascending.
func bodyNumbers(names ...string) []int {
	var out []int
	for _, n := range names {
		out = append(out, object(n).Number)
	}
	slices.Sort(out)
	return out
}

// aspectIndices are the indices of the named aspects, ascending.
func aspectIndices(t *testing.T, names []string) []int {
	t.Helper()
	_, rows := registries()
	var out []int
	for _, n := range names {
		i := slices.IndexFunc(rows, func(r aspect.RegistryAspect) bool { return r.Kind.Name == n })
		if i < 0 {
			t.Fatalf("no aspect %q", n)
		}
		out = append(out, rows[i].Kind.Index)
	}
	slices.Sort(out)
	return out
}

// With the file's default aspects and bodies, a session that chose nothing
// casts them (Astrolog's -RA0 and -R0 argv and the drawn set) and its quit
// writes no `aspects:` and no `drawn:`: the file's defaults are not the
// session's choice (section 1 (a)).
func TestTheFilesDefaultsAreCastWithoutBeingTheSessionsChoice(t *testing.T) {
	aspects := keptAspects(t)
	dir := keepSetup(t, keepSettings+"\n[chart]\naspects = [\""+strings.Join(aspects, "\", \"")+"\"]\nbodies = [\"Sun\", \"Moon\"]\n", nil, nil)
	d := keepStart(t)
	wantA, wantB := aspectIndices(t, aspects), bodyNumbers("Sun", "Moon")
	if got := d.m.sit.Lens().Aspects; !got.Explicit || !slices.Equal(got.Selected(), wantA) {
		t.Fatalf("the aspects cast: %+v, want %v", got, wantA)
	}
	drawn, _ := d.m.sit.Lens().VisibleObjectNumbers()
	if !slices.Equal(drawn, wantB) {
		t.Fatalf("the bodies drawn: %v, want %v", drawn, wantB)
	}
	if cmds := d.chartCommands(); !argvHolds(cmds, "-RA0", wantA) || !argvHolds(cmds, "-R0", wantB) {
		t.Fatalf("Astrolog was not asked for the kept aspects and bodies: %q", cmds)
	}
	d.quit()
	if s, text := onDisk(t, dir); s.Aspects != nil || s.Drawn != nil || strings.Contains(text, "aspects:") || strings.Contains(text, "drawn:") {
		t.Fatalf("the quit wrote the file's defaults as the session's choice:\n%s", text)
	}
}

// A session's own lines beat the file's defaults, and its quit writes them
// back (section 1 (b)).
func TestTheSessionsOwnLinesBeatTheFilesDefaults(t *testing.T) {
	aspects := keptAspects(t)
	dir := keepSetup(t, keepSettings+"\n[chart]\naspects = [\""+strings.Join(aspects, "\", \"")+"\"]\nbodies = [\"Sun\", \"Moon\"]\n",
		aspects[:1], []string{"Mars"})
	d := keepStart(t)
	if got := d.m.sit.Lens().Aspects.Selected(); !slices.Equal(got, aspectIndices(t, aspects[:1])) {
		t.Fatalf("the aspects cast: %v", got)
	}
	if drawn, _ := d.m.sit.Lens().VisibleObjectNumbers(); !slices.Equal(drawn, bodyNumbers("Mars")) {
		t.Fatalf("the bodies drawn: %v", drawn)
	}
	if got := d.m.sit.DefaultBodies().Selected(); !slices.Equal(got, bodyNumbers("Sun", "Moon")) {
		t.Fatalf("the default bodies: %v", got)
	}
	d.quit()
	if s, text := onDisk(t, dir); !slices.Equal(s.Aspects, aspects[:1]) || !slices.Equal(s.Drawn, []string{"Mars"}) {
		t.Fatalf("the quit wrote aspects %q, drawn %q:\n%s", s.Aspects, s.Drawn, text)
	}
}

// The Restore row, with the file's bodies Sun and Moon and the session's Mars:
// after the close the chart draws Sun and Moon, the quit writes no `drawn:`,
// and the next start draws them again; the reopened chooser's ticks are the
// choosers package's test (section 1 (c)).
func TestRestoreReturnsToTheFilesBodies(t *testing.T) {
	dir := keepSetup(t, keepSettings+"\n[chart]\nbodies = [\"Sun\", \"Moon\"]\n", nil, []string{"Mars"})
	d := keepStart(t)
	d.opens("comma", choosers.KindBodies).press(keyMsg("up"), enter, esc)
	if len(d.m.popups) != 0 {
		t.Fatalf("Esc left %v open", d.popupKinds())
	}
	want := bodyNumbers("Sun", "Moon")
	if drawn, _ := d.m.sit.Lens().VisibleObjectNumbers(); !slices.Equal(drawn, want) || d.m.sit.BodiesOwn() {
		t.Fatalf("after the close: drawn %v, own %v, want %v", drawn, d.m.sit.BodiesOwn(), want)
	}
	d.quit()
	if s, text := onDisk(t, dir); s.Drawn != nil || strings.Contains(text, "drawn:") {
		t.Fatalf("a drawn line was written after Restore:\n%s", text)
	}
	again := keepStart(t)
	if drawn, _ := again.m.sit.Lens().VisibleObjectNumbers(); !slices.Equal(drawn, want) {
		t.Fatalf("the next start draws %v, want %v", drawn, want)
	}
}

// A session whose `drawn:` names nothing this Astrolog can draw draws the
// file's bodies, but its own choice is the names it kept alone: the quit
// writes them verbatim, not the file's bodies, and a file changed later
// still sets what the chart draws.
func TestTheFilesBodiesAreNotWrittenWhenTheSessionsNamesDrawNothing(t *testing.T) {
	dir := keepSetup(t, keepSettings+"\n[chart]\nbodies = [\"Sun\", \"Moon\"]\n", nil, []string{"Nosuchbody"})
	d := keepStart(t)
	if drawn, _ := d.m.sit.Lens().VisibleObjectNumbers(); !slices.Equal(drawn, bodyNumbers("Sun", "Moon")) {
		t.Fatalf("the chart draws %v, want the file's Sun and Moon", drawn)
	}
	d.quit()
	if s, text := onDisk(t, dir); !slices.Equal(s.Drawn, []string{"Nosuchbody"}) {
		t.Fatalf("the quit wrote drawn %q, want the kept name alone:\n%s", s.Drawn, text)
	}
	writeText(t, settings.Path(), keepSettings+"\n[chart]\nbodies = [\"Mars\"]\n")
	again := keepStart(t)
	if drawn, _ := again.m.sit.Lens().VisibleObjectNumbers(); !slices.Equal(drawn, bodyNumbers("Mars")) {
		t.Fatalf("the next start draws %v, want the changed file's Mars", drawn)
	}
}
