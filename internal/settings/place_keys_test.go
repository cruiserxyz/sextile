package settings

import (
	"slices"
	"testing"

	"github.com/cruiserxyz/sextile/internal/location"
)

// A place is written whole, in one order, read back as the same place; one
// with no country writes none, and cannot replace a country the file names.
func TestPlaceKeysWriteThePlaceWhole(t *testing.T) {
	unsetWorld(t, "version = 1\n")
	s, _, err := Read()
	if err != nil {
		t.Fatal(err)
	}
	lisbon := location.PlaceInfo{Name: "Lisbon", Country: "PT", Lat: 38.7167, Lon: -9.1333, TZ: "Europe/Lisbon"}
	pairs, fault := s.PlaceKeys(lisbon)
	want := [][2]string{{"place.zone", "Europe/Lisbon"}, {"place.name", "Lisbon"}, {"place.country", "PT"},
		{"place.latitude", "38.7167"}, {"place.longitude", "-9.1333"}}
	if fault != "" || !slices.Equal(pairs, want) {
		t.Fatalf("Lisbon: %v, %q", pairs, fault)
	}
	if err := SetAll(pairs); err != nil {
		t.Fatal(err)
	}
	s, _, err = Read()
	if err != nil {
		t.Fatal(err)
	}
	c, ok := s.Place()
	if got := c.Place; !ok || got.Name != "Lisbon" || got.Country != "PT" || got.TZ != "Europe/Lisbon" || got.Lat != 38.7167 || got.Lon != -9.1333 {
		t.Fatalf("read back %+v (%v)", got, ok)
	}
	nowhere := location.PlaceInfo{Name: "Sea", Lat: 1, Lon: 2, TZ: "Etc/GMT"}
	if _, fault := s.PlaceKeys(nowhere); fault == "" {
		t.Error("a place with no country replaced the file's country")
	}
	unsetWorld(t, "version = 1\n")
	fresh, _, _ := Read()
	if pairs, fault := fresh.PlaceKeys(nowhere); fault != "" || slices.ContainsFunc(pairs, func(p [2]string) bool { return p[0] == "place.country" }) {
		t.Errorf("a place with no country in a file with none: %v, %q", pairs, fault)
	}
}
