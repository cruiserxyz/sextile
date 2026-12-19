package settings

import (
	"strings"
	"testing"

	"github.com/cruiserxyz/sextile/internal/recipe"
)

// The zodiac is read by Astrolog's name alone (decision 0082) and in the form
// written before it, so a file of Sprint I's build still starts; any other
// spelling is refused by name.
func TestTheZodiacIsReadByItsNameAndInTheFormerForm(t *testing.T) {
	lahiri, ok := recipe.ParseZodiacRecord("sidereal Lahiri")
	if !ok {
		t.Fatal("fixture: no Lahiri")
	}
	for text, want := range map[string]recipe.Zodiac{
		`"Lahiri"`:          lahiri,
		`"sidereal Lahiri"`: lahiri,
		`"Tropical"`:        recipe.Tropical,
		`"tropical"`:        recipe.Tropical,
	} {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		writeFile(t, "version = 1\n[chart]\nzodiac = "+text+"\n")
		s, _, err := Read()
		if err != nil {
			t.Errorf("zodiac = %s: refused: %v", text, err)
			continue
		}
		if got, set := s.Zodiac(); !set || got != want {
			t.Errorf("zodiac = %s: read %v (set %v), want %v", text, got, set, want)
		}
	}
	for _, text := range []string{`"lahiri"`, `"sidereal lahiri"`, `"Sidereal"`} {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		writeFile(t, "version = 1\n[chart]\nzodiac = "+text+"\n")
		if _, _, err := Read(); err == nil || !strings.Contains(err.Error(), "is not a zodiac Sextile knows") {
			t.Errorf("zodiac = %s: %v, want refused as a zodiac Sextile does not know", text, err)
		}
	}
}

// The built-in zodiac is printed by its name.
func TestTheDefaultZodiacIsWrittenByItsName(t *testing.T) {
	for _, k := range Schema {
		if k.Table == "chart" && k.Name == "zodiac" {
			if k.Default != `"Tropical"` {
				t.Errorf("the default is %s, want \"Tropical\"", k.Default)
			}
			return
		}
	}
	t.Fatal("no chart.zodiac in the schema")
}
