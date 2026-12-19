package screen

import "testing"

// A comparison's line is its two charts' names in plain words.
func TestAComparisonIsWords(t *testing.T) {
	if got := comparisonWords("Anna", "Now"); got != "Anna with Now, comparison" {
		t.Errorf("comparisonWords = %q", got)
	}
}
