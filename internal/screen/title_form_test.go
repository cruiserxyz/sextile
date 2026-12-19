package screen

import (
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/store"
)

// The title form at a pick, ported from the old screen's title_form_test.go
// (its session cases) and copy_open_test.go.

// titledPool is the charts folder these tests pick from: an untitled chart
// with a place, one with neither, one with a title and no place, and a
// titled one.
func titledPool(t *testing.T) map[string]string {
	return map[string]string{
		"Equinox-2026-09.as": fixture(t, "Equinox-2026-09.as"),
		"NoPlace.as":         noPlaceAs,
		"TitledNoPlace.as":   strings.Replace(noPlaceAs, `-zi "" ""`, `-zi "Constructed Titled" ""`, 1),
		"anna.as":            annaPool,
	}
}

// Picking an untitled chart, or one with no place label, opens the form
// instead of reading it: the Title empty with the listed name as its hint, the
// Place name as the file states it; the line under the rule asks for what is
// missing, naming the file only without colour (old TestPickUntitledOpensTitleForm).
func TestPickUntitledOpensTitleForm(t *testing.T) {
	for _, tc := range []struct {
		file, titleHint, placeValue, plainInfo, colorInfo string
	}{
		{"Equinox-2026-09.as", "Equinox-2026-09", "Bremen, Germany", "Please enter a chart title for Equinox-2026-09.as.", "Please enter a chart title."},
		{"NoPlace.as", "NoPlace", "", "Please enter a chart title for NoPlace.as.", "Please enter a chart title."},
		{"TitledNoPlace.as", "Constructed Titled", "", "Please enter a place for TitledNoPlace.as.", "Please enter a place."},
	} {
		t.Run(tc.file, func(t *testing.T) {
			d, _ := chartsScreen(t, true, titledPool(t))
			d.openList()
			d.pick(tc.file)
			f, ok := d.form()
			if !ok {
				t.Fatalf("no title form: %v", kinds(d.m))
			}
			if d.m.eng.Pending() != 0 || copies(d.m) != 0 {
				t.Error("the pick read or copied instead of asking for a title")
			}
			if fl := f.fields.Fields; fl[0].Value != "" || fl[0].Placeholder != tc.titleHint || fl[1].Value != tc.placeValue {
				t.Errorf("fields = %+v", fl)
			}
			if plain := ansi.Strip(renderTitleForm(f, plainCfg, 132, 40)); !strings.Contains(plain, tc.plainInfo) {
				t.Errorf("the colourless form lacks %q:\n%s", tc.plainInfo, plain)
			}
			if coloured := renderTitleForm(f, Config{Color: ColorAlways}, 132, 40); !strings.Contains(coloured, tc.colorInfo) || strings.Contains(coloured, tc.file) {
				t.Errorf("the colour form lacks %q, or names the file:\n%s", tc.colorInfo, coloured)
			}
		})
	}
}

// Esc goes back to the list as the pick left it, and nothing is read
// (the old title form's C9).
func TestTitleFormEscGoesBackToTheList(t *testing.T) {
	d, _ := chartsScreen(t, true, titledPool(t))
	d.openList()
	d.pick("Equinox-2026-09.as")
	d.key(escKey)
	d.settle()
	if l, ok := d.list(); !ok || len(d.m.popups) != 1 || l.Matches[l.Cursor].Source.File != "Equinox-2026-09.as" {
		t.Fatalf("after Esc: %v", kinds(d.m))
	}
	if charts(d.m) != 0 || copies(d.m) != 0 {
		t.Errorf("Esc opened %d charts, %d copies", charts(d.m), copies(d.m))
	}
}

// Enter with an empty title, spaces only, writes nothing and opens the chart
// as listed; the next pick of it asks again (old TestTitleFormDismissAnchorsAsToday).
func TestTitleFormEmptyTitleOpensAsListed(t *testing.T) {
	d, dir := chartsScreen(t, true, titledPool(t))
	before := readFile(t, filepath.Join(dir, "Equinox-2026-09.as"))
	d.openList()
	d.pick("Equinox-2026-09.as")
	d.typed("   ")
	d.key(enterKey)
	d.settle()
	if got := opened(d.m); len(got) != 1 || got[0] != "Equinox-2026-09" {
		t.Fatalf("opened %v (reports %q)", got, d.m.Reports())
	}
	h := d.m.opt.Session
	cp, _ := h.CopyOf("Equinox-2026-09.as")
	if readFile(t, filepath.Join(dir, "Equinox-2026-09.as")) != before || readFile(t, filepath.Join(h.Dir(), cp.File)) != before {
		t.Error("a chart file changed")
	}
	d.openList()
	d.pick("Equinox-2026-09.as")
	if _, ok := d.form(); ok {
		t.Error("a chart the session holds asked for its title again")
	}
}

// A title with no place, on a chart that states none, is refused in the form
// with the cursor on the Place name; a place typed with no title is refused
// with the cursor on the Title (old TestTitleFormRefusesAnEmptyPlace, and
// the refusal of TestNameFormProposesTheNearestCityAndKeepsATypedPlace).
func TestTitleFormRefusesAMissingPlaceOrTitle(t *testing.T) {
	d, dir := chartsScreen(t, true, titledPool(t))
	d.openList()
	d.pick("NoPlace.as")
	d.typed("Constructed One")
	d.key(enterKey)
	f, _ := d.form()
	if f.refusal != emptyPlaceRefusal || f.fields.Focus != titlePlaceField || f.saving || d.m.eng.Pending() != 0 {
		t.Fatalf("an empty place: %+v", f)
	}
	if frame := boxText(d.m); !strings.Contains(frame, emptyPlaceRefusal) {
		t.Errorf("the refusal is not drawn:\n%s", frame)
	}
	d.key(escKey)
	d.pick("NoPlace.as")
	d.key(tea.KeyMsg{Type: tea.KeyTab})
	d.typed("Nowhere")
	d.key(enterKey)
	if f, _ = d.form(); f.refusal != noTitleRefusal || f.fields.Focus != 0 || f.fields.Value(titlePlaceField) != "Nowhere" {
		t.Errorf("a place with no title: %+v", f)
	}
	if readFile(t, filepath.Join(dir, "NoPlace.as")) != noPlaceAs || copies(d.m) != 0 {
		t.Error("something was written")
	}
}

// A title at the pick changes the session's copy, never the charts folder's
// file; the chart opens under the new title, its id kept, and the Log says it
// once (old TestATitleAtThePickChangesTheCopyAndNotThePool,
// TestTitledChartAnchorsUnderItsNewTitle, TestTitleWriteLogLine).
func TestATitleAtThePickChangesTheCopyAndNotThePool(t *testing.T) {
	d, dir := chartsScreen(t, true, titledPool(t))
	before := readFile(t, filepath.Join(dir, "Equinox-2026-09.as"))
	d.openList()
	d.pick("Equinox-2026-09.as")
	d.typed("Constructed One")
	d.key(enterKey)
	if f, _ := d.form(); !f.saving {
		t.Fatalf("Enter on a filled form started no write (refusal %q)", f.refusal)
	}
	d.settle()
	s := d.m.sit.Slots().All()[0]
	if charts(d.m) != 1 || s.Chart.Name != "Constructed One" || s.Chart.ID != "equinox-2026-09" || !store.IsCopyFile(s.Chart.Source.File) {
		t.Fatalf("opened %+v (reports %q)", s.Chart, d.m.Reports())
	}
	if readFile(t, filepath.Join(dir, "Equinox-2026-09.as")) != before {
		t.Error("the charts folder's file changed")
	}
	h := d.m.opt.Session
	if !strings.Contains(readFile(t, filepath.Join(h.Dir(), s.Chart.Source.File)), "Constructed One") || len(h.Session().Revisions) != 1 {
		t.Errorf("the copy is not retitled: revisions %+v", h.Session().Revisions)
	}
	if n := said(d.m, `Equinox-2026-09.as is now named "Constructed One"`); n != 1 || len(d.m.popups) != 0 {
		t.Errorf("reports %q, popups %v", d.m.Reports(), kinds(d.m))
	}
}

// Esc while the write runs closes the form: the write finishes, its result is
// said once, and nothing opens (the old A8 for the title).
func TestEscDuringTheTitleWriteSaysItOnce(t *testing.T) {
	d, _ := chartsScreen(t, true, titledPool(t))
	d.openList()
	d.pick("Equinox-2026-09.as")
	d.typed("Constructed One")
	d.key(enterKey, escKey)
	if l, ok := d.list(); !ok || len(d.m.popups) != 1 || l.Kind() != kindOpenChart {
		t.Fatalf("Esc during the write: %v", kinds(d.m))
	}
	d.settle()
	if n := said(d.m, `Equinox-2026-09.as is now named "Constructed One"`); n != 1 || charts(d.m) != 0 {
		t.Errorf("said %d times, %d charts open (reports %q)", n, charts(d.m), d.m.Reports())
	}
	if _, ok := d.list(); !ok {
		t.Error("the late write closed the list")
	}
}

// A file that states no place gets the nearest atlas city as its place name;
// a name typed over it is taken as typed and no longer called proposed (old
// TestNameFormProposesTheNearestCityAndKeepsATypedPlace).
func TestNameFormProposesTheNearestCityAndKeepsATypedPlace(t *testing.T) {
	d, _ := chartsScreen(t, true, nil)
	d.m.opt.Config = Config{Accessible: true, Color: ColorNever}
	d.m.atlas = location.NewIndex([]location.PlaceInfo{
		{Name: "Edinburgh", Country: "GB", Lon: -3.1965, Lat: 55.9521, TZ: "Europe/London"},
		{Name: "Amsterdam", Country: "NL", Lon: 4.8897, Lat: 52.374, TZ: "Europe/Amsterdam"},
	})
	noplace := store.NamedChart{ID: "noplace", Name: "No place", Untitled: true, Place: location.PlaceInfo{Name: "3°12'W 55°57'N", Lon: -3.2, Lat: 55.95},
		Source: store.ChartSource{Kind: store.ChartKindFile, File: "NoPlace.as"}}
	d.m = d.m.openTitleForm(pickChain{}, noplace, false)
	f, _ := d.form()
	if got := f.fields.Value(titlePlaceField); got != "Edinburgh, GB" {
		t.Fatalf("the place name holds %q", got)
	}
	frame := boxText(d.m)
	for _, want := range []string{"Name this chart", "Coordinates: 3°12'W 55°57'N", "from the file, not changed here", "The nearest city is proposed as the place name."} {
		if !strings.Contains(frame, want) {
			t.Errorf("the form lacks %q:\n%s", want, frame)
		}
	}
	f.fields.Focus = titlePlaceField
	f.fields.Fields[titlePlaceField].Value = "Amsterda"
	d.m = d.m.setPopup(d.m.stack()[0].inv, f)
	d.typed("m")
	if frame = boxText(d.m); strings.Contains(frame, "proposed") {
		t.Errorf("a typed name is still called proposed:\n%s", frame)
	}
	d.key(enterKey)
	if f, _ = d.form(); f.refusal != noTitleRefusal || f.fields.Value(titlePlaceField) != "Amsterdam" {
		t.Errorf("Enter with a typed place and no title: refusal %q, place %q", f.refusal, f.fields.Value(titlePlaceField))
	}
}
