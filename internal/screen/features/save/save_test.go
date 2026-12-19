// All chart values in this file are constructed synthetic test inputs.
package save

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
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
	"github.com/cruiserxyz/sextile/internal/testenv"
)

// The write, ported from the old screen's lookup/savechart_test.go and
// second_window_save_test.go (play c4607bad). Astrolog writes and reads each
// chart; the screen's own tests (internal/screen/save_test.go) drive it by keys.

func TestMain(m *testing.M) { os.Exit(testenv.Run(m.Run)) }

func amsterdamPlace() location.PlaceInfo {
	return location.PlaceInfo{Name: "Amsterdam", Country: "NL", Lat: 52.3667, Lon: 4.9, TZ: "Europe/Amsterdam"}
}

func amsterdamMoment() time.Time {
	return time.Date(1987, 3, 14, 16, 30, 0, 0, time.FixedZone("CEST", 2*3600))
}

func saveIn(dir, name string, when time.Time, place location.PlaceInfo) (SavedChart, error) {
	return saveChart(context.Background(), astrolog.ChartRecord, dir, name, when, place, recipe.Placidus, recipe.Tropical, store.MakeNone)
}

// A slug the folder already owns is refused, nothing is written, the file
// found keeps its bytes, and the refusal names it: by its own name, and by a
// stem spelled otherwise that makes the same slug.
func TestSaveRefusesASlugTheFolderOwns(t *testing.T) {
	const slug = "test-person"
	for _, tc := range []struct{ name, file, contents string }{
		{"a chart of that name", slug + ".as", "@AI800  ; someone else's chart\n"},
		{"a chart whose stem makes that slug", "Test Person.as", "@AI800  ; someone else's chart\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, tc.file)
			if err := os.WriteFile(path, []byte(tc.contents), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := saveIn(dir, "Test Person", amsterdamMoment(), amsterdamPlace())
			var taken *ErrSlugTaken
			if !errors.As(err, &taken) || taken.File != tc.file {
				t.Fatalf("err = %v, want ErrSlugTaken naming %s", err, tc.file)
			}
			if got, _ := os.ReadFile(path); string(got) != tc.contents {
				t.Errorf("the existing chart changed: %q", got)
			}
			if entries, _ := os.ReadDir(dir); len(entries) != 1 {
				t.Errorf("the refused save left %d entries", len(entries))
			}
		})
	}
}

// A .yaml is not a chart, so a stray one of the same stem owns no slug.
func TestSaveIgnoresAStrayYAMLOfTheSameName(t *testing.T) {
	dir := t.TempDir()
	const contents = "name: Someone Else\n"
	path := filepath.Join(dir, "test-person.yaml")
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := saveIn(dir, "Test Person", amsterdamMoment(), amsterdamPlace()); err != nil {
		t.Fatalf("a stray .yaml blocked the save: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "test-person.as")); err != nil {
		t.Errorf("no test-person.as: %v", err)
	}
	if got, _ := os.ReadFile(path); string(got) != contents {
		t.Errorf("the stray .yaml changed: %q", got)
	}
}

// After a save the charts folder lists one row for the slug, under the name
// Astrolog recorded, and reading it gives back the saved moment.
func TestSavedChartListsAndReadsBack(t *testing.T) {
	dir := t.TempDir()
	when := amsterdamMoment()
	saved, err := saveIn(dir, "Test Person", when, amsterdamPlace())
	if err != nil || saved.ID != "test-person" {
		t.Fatalf("saved %+v, %v", saved, err)
	}
	lib, err := question.LoadChartLibraryIn(dir)
	if err != nil {
		t.Fatal(err)
	}
	var rows []store.NamedChart
	for _, c := range lib.Charts {
		if c.ID == saved.ID {
			rows = append(rows, c)
		}
	}
	if len(rows) != 1 || rows[0].Name != saved.Name {
		t.Fatalf("rows %+v, want one named %q (drops %+v)", rows, saved.Name, lib.Drops)
	}
	p, err := question.ResolvePickedChartIn(context.Background(), dir, rows[0])
	if err != nil {
		t.Fatal(err)
	}
	if !p.When.UTC().Truncate(time.Minute).Equal(when.UTC().Truncate(time.Minute)) {
		t.Errorf("read back %s, want %s", p.When.UTC(), when.UTC())
	}
}

// The prompt saves Now's own zodiac and house system, read when Enter starts
// the write.
func TestTheSaveStatesNowsOwnZodiacAndHouses(t *testing.T) {
	slots, err := store.NewSlots(amsterdamMoment(), amsterdamPlace())
	if err != nil {
		t.Fatal(err)
	}
	lens := question.Hellenistic
	lens.Houses, lens.Zodiac = recipe.Koch, recipe.Lahiri
	sit := sitting.Apply(sitting.New(), sitting.ChartsSetUp{Slots: slots, Lens: lens})
	var asked astrolog.ChartToSave
	p := newPrompt(Config{Record: func(_ context.Context, c astrolog.ChartToSave) ([]byte, error) {
		asked = c
		return nil, astrolog.ErrSavedOther
	}})
	p.dest = t.TempDir()
	p.fields, _ = p.fields.UpdateKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("Anna")})
	f := door.NewFacts(sit, state.State{}, nil, 132, 40)
	act := door.Landing(f)
	p.start(f, 1, store.MakeNone, act)
	for _, op := range act.Ops() {
		if ask, ok := op.(door.AskOp); ok {
			ask.Ask.Run(context.Background())(door.Landing(f))
		}
	}
	if asked.Name != "Anna" || asked.Houses != recipe.Koch || asked.Zodiac != recipe.Lahiri {
		t.Errorf("asked to save %+v, want Koch and Lahiri", asked)
	}
}

// A chart saved at an atlas place lists at that place, for places of every
// hemisphere, neighbours within an arc-minute and labels that are cut: an even
// sample of the atlas, and every place of it with SEXTILE_FULL_ATLAS_SAVE=1.
func TestAChartSavedAtAnAtlasPlaceListsThere(t *testing.T) {
	path, err := location.AtlasPath()
	if err != nil {
		t.Skip(err)
	}
	atlas, err := location.LoadAtlas(path)
	if err != nil {
		t.Skip(err)
	}
	step := 400
	if os.Getenv("SEXTILE_FULL_ATLAS_SAVE") != "" {
		step = 1
	}
	cuts := 0
	for i, e := range atlas {
		label, cut := savedPlaceLabel(e)
		if cut != "" {
			cuts++
		}
		if i%step != 0 && (cut == "" || cuts > 12) && !(e.Country == "DE" && (strings.HasPrefix(e.Name, "Berlin") || e.Name == "Mitte")) {
			continue
		}
		dir := t.TempDir()
		saved, err := saveIn(dir, "Saved", amsterdamMoment(), e)
		if err != nil {
			t.Errorf("%s: %v", e.Display(), err)
			continue
		}
		h, err := astrolog.ReadChartFileHeader(saved.Path)
		if err != nil {
			t.Fatal(err)
		}
		const halfMinute = 0.5/60 + 1e-9
		if h.PlaceLabel != astrolog.RecordLabel(label) || math.Abs(h.Lon-e.Lon) > halfMinute || math.Abs(h.Lat-e.Lat) > halfMinute {
			t.Errorf("%s (%v %v) reads back as %s (%v %v)", e.Display(), e.Lon, e.Lat, h.PlaceLabel, h.Lon, h.Lat)
		}
	}
	if cuts == 0 {
		t.Error("no place name was long enough to be cut")
	}
}

// A name with no letters or digits is refused before anything is written.
func TestSaveRefusesAnEmptySlug(t *testing.T) {
	dir := t.TempDir()
	if _, err := saveIn(dir, "!!! ???", amsterdamMoment(), amsterdamPlace()); !errors.Is(err, ErrEmptySlug) {
		t.Fatalf("err = %v, want ErrEmptySlug", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("a refused save wrote %d files", len(entries))
	}
}

// The save writes where it was told, and its collision scan reads the same
// folder, whatever store.ChartsDir() says.
func TestSaveWritesWhereItWasTold(t *testing.T) {
	told, elsewhere := t.TempDir(), t.TempDir()
	t.Setenv("SEXTILE_CHARTS_DIR", elsewhere)
	saved, err := saveIn(told, "Test Person", amsterdamMoment(), amsterdamPlace())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(told, saved.File)); err != nil {
		t.Errorf("not in the folder it was told: %v", err)
	}
	if _, err := os.Stat(filepath.Join(elsewhere, saved.File)); err == nil {
		t.Error("written where ChartsDir points")
	}
	if _, err := saveIn(told, "Test Person", amsterdamMoment(), amsterdamPlace()); err == nil {
		t.Error("the second save was not refused: the scan read another folder")
	}
}

// A moment that arrives in UT is saved in the place's own clock, to the
// second.
func TestSaveWritesThePlacesClockToTheSecond(t *testing.T) {
	dir := t.TempDir()
	saved, err := saveIn(dir, "Next phase", time.Date(2026, 11, 17, 11, 47, 31, 996_000_000, time.UTC), amsterdamPlace())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, saved.File))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "-qb Nov 17 2026 12:47:31pm ST 1:00E") {
		t.Errorf("the file does not state the Amsterdam clock to the second:\n%s", raw)
	}
}

// Two windows save one name at once: both pass the scan, and the exclusive
// create lets only one write; the other's chart keeps its bytes.
func TestTwoWindowsSavingOneName(t *testing.T) {
	dir := t.TempDir()
	var other SavedChart
	var otherErr error
	var otherBytes []byte
	prev := beforePlace
	t.Cleanup(func() { beforePlace = prev })
	beforePlace = func() {
		beforePlace = prev // the other window's own save runs straight through
		other, otherErr = saveIn(dir, "client a", amsterdamMoment(), amsterdamPlace())
		if otherErr == nil {
			otherBytes, otherErr = os.ReadFile(other.Path)
		}
	}
	_, err := saveIn(dir, "Client A", amsterdamMoment(), amsterdamPlace())
	if otherErr != nil {
		t.Fatalf("the other window's save: %v", otherErr)
	}
	if !errors.Is(err, store.ErrChartExists) {
		t.Fatalf("err = %v, want store.ErrChartExists", err)
	}
	if got, _ := os.ReadFile(other.Path); string(got) != string(otherBytes) {
		t.Errorf("the refused save changed the other window's chart: %q", got)
	}
}

// A folder that does not exist is made only as agreed: not at all unless
// told, once with no position, or always with add.
func TestSaveMakesAMissingFolderOnlyAsAgreed(t *testing.T) {
	for _, tc := range []struct {
		making store.Making
		made   bool
		add    bool
	}{{store.MakeNone, false, false}, {store.MakeOnce, true, false}, {store.MakeAlways, true, true}} {
		dir := filepath.Join(t.TempDir(), "charts")
		_, err := saveChart(context.Background(), astrolog.ChartRecord, dir, "Anna", amsterdamMoment(), amsterdamPlace(), recipe.Placidus, recipe.Tropical, tc.making)
		_, statErr := os.Stat(filepath.Join(dir, "anna.as"))
		if (statErr == nil) != tc.made || (err == nil) != tc.made {
			t.Errorf("making %d: err %v, the chart %v", tc.making, err, statErr)
		}
		if r := store.ReadPosition(dir); (r.Stored == store.PositionAdd) != tc.add {
			t.Errorf("making %d: position %+v", tc.making, r)
		}
	}
}
