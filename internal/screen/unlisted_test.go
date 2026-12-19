package screen

import (
	"os"
	"testing"
)

// unlistedUntil names, for each feature folder not in listed, the step that
// lists it (decision 0033): a spike cannot stay unlisted past its step
// without this table saying so.
var unlistedUntil = map[string]string{}

func TestEveryUnlistedFeatureNamesItsStep(t *testing.T) {
	dirs, err := os.ReadDir("features")
	if err != nil {
		t.Fatal(err)
	}
	listedNames := map[string]bool{}
	for _, f := range listed(Options{}, newVoidHold(), newCycleHold()) {
		listedNames[f.Name] = true
	}
	for _, d := range dirs {
		if !d.IsDir() || listedNames[d.Name()] {
			continue
		}
		if unlistedUntil[d.Name()] == "" {
			t.Errorf("features/%s is unlisted and names no step that lists it", d.Name())
		}
	}
	for name := range unlistedUntil {
		if listedNames[name] {
			t.Errorf("%s is listed and still in the unlisted table", name)
		}
	}
}
