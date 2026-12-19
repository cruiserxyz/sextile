package settings

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
	_ "time/tzdata" // a zone is checked against the same database wherever Sextile runs

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/store"
)

// FileName is the settings file's name in Dir.
const FileName = "settings.toml"

// Dir is the folder of the settings file: $XDG_CONFIG_HOME/sextile, else
// $HOME/.config/sextile.
func Dir() string { return filepath.Dir(store.PreferencesPath()) }

// Path is the settings file.
func Path() string { return filepath.Join(Dir(), FileName) }

// Fault is why a file cannot be used.
type Fault int

const (
	// Unreadable: the file does not parse as TOML from Line on.
	Unreadable Fault = iota + 1
	// Newer: the file's version is later than this Sextile's.
	Newer
	// BadValue: Line, a key of [place] or [chart] (or the version), holds a
	// value Sextile cannot use; Why says why, as the clause after "and".
	BadValue
)

// FileError is a settings file Sextile cannot use (decision 0078). The start
// stops on it and the file is left as it is.
type FileError struct {
	Path  string
	Fault Fault
	// Line is the 1-based line; Text the line as written, from the key to the
	// end of its value; Why the fault in plain words.
	Line int
	Text string
	Why  string
}

func (e *FileError) Error() string {
	switch e.Fault {
	case Unreadable:
		return fmt.Sprintf("%s cannot be read from line %d on", e.Path, e.Line)
	case Newer:
		return e.Path + " was written by a newer Sextile"
	}
	return fmt.Sprintf("line %d of %s says %s, and %s", e.Line, e.Path, e.Text, e.Why)
}

// value is one key the file sets, as read and checked.
type value struct {
	v    any
	line int
}

// Settings is the settings in force: the file's checked values over the
// built-in ones. The zero value is every setting built in.
type Settings struct {
	// Path is the file read; empty when there was none.
	Path string
	vals map[string]value
	// Notes are the Log's lines about the file: a bad value that took its
	// default, a key Sextile does not know (kept in the file), a key of the
	// old file that has no home.
	Notes []string
}

// Read reads the settings file. present is false when there is none, and the
// settings are then the built-in ones. An error is a *FileError for a file
// Sextile cannot use, else the reason the file could not be read at all.
func Read() (s Settings, present bool, err error) {
	path := Path()
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Settings{}, false, nil
	}
	if err != nil {
		return Settings{}, true, err
	}
	s, err = parse(path, data)
	return s, true, err
}

// parse checks data, the bytes of the file at path, against the schema.
func parse(path string, data []byte) (Settings, error) {
	var doc map[string]any
	if _, err := toml.Decode(string(data), &doc); err != nil {
		line := 1
		var pe toml.ParseError
		if errors.As(err, &pe) {
			// the parser names the line after one that ends too soon; the
			// byte it stopped at is on the line at fault
			line = pe.Position.Line
			if at := pe.Position.Start; at >= 0 && at < len(data) {
				line = bytes.Count(data[:at], []byte("\n")) + 1
			}
		}
		return Settings{}, &FileError{Path: path, Fault: Unreadable, Line: line}
	}
	sc := scanFile(data)
	at := func(p []string) (int, string) {
		if e, ok := sc.find(p); ok {
			return e.line, e.text
		}
		for _, h := range sc.headers {
			if equal(h.path, p) {
				if h.array {
					return h.line, "[[" + strings.Join(p, ".") + "]]"
				}
				return h.line, "[" + strings.Join(p, ".") + "]"
			}
		}
		return 0, strings.Join(p, ".")
	}
	s := Settings{Path: path, vals: map[string]value{}}
	if v, ok := doc["version"]; ok {
		n, whole := v.(int64)
		if whole && n > Version {
			return Settings{}, &FileError{Path: path, Fault: Newer}
		}
		if !whole || n < 1 {
			line, text := at([]string{"version"})
			return Settings{}, &FileError{Path: path, Fault: BadValue, Line: line, Text: text, Why: "Sextile knows only version 1"}
		}
	}
	for _, leaf := range leaves(doc, nil) {
		if len(leaf.path) == 1 && leaf.path[0] == "version" {
			continue
		}
		line, text := at(leaf.path)
		if leaf.table {
			// a table of the schema written as something else: its
			// settings cannot be read, so none of them is used
			why := "Sextile needs [" + strings.Join(leaf.path, ".") + "] as one table"
			if (Key{Table: leaf.path[0]}).Stops() {
				return Settings{}, &FileError{Path: path, Fault: BadValue, Line: line, Text: text, Why: why}
			}
			s.Notes = append(s.Notes, fmt.Sprintf("Settings: line %d says %s, and %s. The built-in values are used.", line, text, why))
			continue
		}
		k, known := lookup(leaf.path)
		if !known {
			s.Notes = append(s.Notes, fmt.Sprintf("Settings: line %d says %s, a setting Sextile does not know. It stays in the file.", line, text))
			continue
		}
		if why := k.check(leaf.v); why != "" {
			if k.Stops() {
				return Settings{}, &FileError{Path: path, Fault: BadValue, Line: line, Text: text, Why: why}
			}
			s.Notes = append(s.Notes, fmt.Sprintf("Settings: line %d says %s, and %s. %s is used.", line, text, why, builtIn(k)))
			continue
		}
		s.vals[k.Table+"."+leaf.path[len(leaf.path)-1]] = value{v: leaf.v, line: line}
	}
	if err := s.checkPairs(path, at); err != nil {
		return Settings{}, err
	}
	return s, nil
}

// builtIn is how a note names a key's built-in value.
func builtIn(k Key) string {
	if k.Default == "" {
		return "Nothing"
	}
	return "The built-in " + k.Default
}

// checkPairs checks what is checked together: the Node with Lilith, and a
// latitude with a longitude.
func (s Settings) checkPairs(path string, at func([]string) (int, string)) error {
	_, nodeSet := s.vals["chart.nodes"]
	_, lilithSet := s.vals["chart.lilith"]
	if (nodeSet || lilithSet) && !s.nodesCast() {
		key := []string{"chart", "nodes"}
		if !nodeSet {
			key = []string{"chart", "lilith"}
		}
		line, text := at(key)
		return &FileError{Path: path, Fault: BadValue, Line: line, Text: text, Why: "Astrolog cannot cast the true Node with the mean Lilith"}
	}
	_, lat := s.vals["place.latitude"]
	_, lon := s.vals["place.longitude"]
	if _, zone := s.vals["place.zone"]; lat && lon && !zone {
		line, text := at([]string{"place", "latitude"})
		return &FileError{Path: path, Fault: BadValue, Line: line, Text: text, Why: "Sextile needs the time zone beside it"}
	}
	if lat != lon {
		key, other := []string{"place", "latitude"}, "longitude"
		if lon {
			key, other = []string{"place", "longitude"}, "latitude"
		}
		line, text := at(key)
		return &FileError{Path: path, Fault: BadValue, Line: line, Text: text, Why: "Sextile needs the " + other + " beside it"}
	}
	return nil
}

func (s Settings) nodesCast() bool {
	_, ok := recipe.NodeFormFromWords(s.text("chart.nodes"), s.text("chart.lilith"))
	return ok
}

type leaf struct {
	path []string
	v    any
	// table says path is a table of the schema, and v not one table.
	table bool
}

// leaves are every value of doc that is not a table, by path (its parts as
// the file names them), in path order; a table of the schema in another
// shape is one leaf.
func leaves(doc map[string]any, under []string) []leaf {
	names := make([]string, 0, len(doc))
	for n := range doc {
		names = append(names, n)
	}
	sort.Strings(names)
	var out []leaf
	for _, n := range names {
		p := append(append([]string(nil), under...), n)
		sub, isTable := doc[n].(map[string]any)
		switch {
		case isTable && !isKey(p):
			// a table: its keys are the leaves; an empty one sets nothing
			out = append(out, leaves(sub, p)...)
		case !isTable && isTablePath(p):
			out = append(out, leaf{path: p, v: doc[n], table: true})
		default:
			out = append(out, leaf{path: p, v: doc[n]})
		}
	}
	return out
}

// isKey says p names a setting of the schema rather than a table.
func isKey(p []string) bool {
	_, ok := lookup(p)
	return ok
}

// isTablePath says p names a table of the schema, or one a table of it is
// nested in.
func isTablePath(p []string) bool {
	for _, k := range Schema {
		if hasPrefix(strings.Split(k.Table, "."), p) {
			return true
		}
	}
	return false
}

// get is the file's value of key, and whether the file set it.
func (s Settings) get(key string) (any, bool) {
	v, ok := s.vals[key]
	return v.v, ok
}

// text is a text key's value: the file's, else the built-in one.
func (s Settings) text(key string) string {
	if v, ok := s.get(key); ok {
		if str, ok := v.(string); ok {
			return str
		}
	}
	for _, k := range Schema {
		if k.Path() == key {
			if d, err := strconv.Unquote(k.Default); err == nil {
				return d
			}
		}
	}
	return ""
}

// Set says the file sets key (`table.name`).
func (s Settings) Set(key string) bool {
	_, ok := s.vals[key]
	return ok
}

// Place is Now's place as the file gives it, and whether it gives one.
func (s Settings) Place() (location.Candidate, bool) {
	var raw location.RawPlace
	found := false
	if v, ok := s.get("place.name"); ok {
		raw.Name, found = v.(string), true
	}
	if v, ok := s.get("place.country"); ok {
		raw.Country, found = v.(string), true
	}
	if v, ok := s.get("place.zone"); ok {
		raw.TZ, found = v.(string), true
	}
	if v, ok := s.get("place.latitude"); ok {
		raw.Lat, _ = number(v)
		raw.LatPresent, found = true, true
	}
	if v, ok := s.get("place.longitude"); ok {
		raw.Lon, _ = number(v)
		raw.LonPresent, found = true, true
	}
	if !found {
		return location.Candidate{}, false
	}
	return location.Candidate{Source: "stored-location", Place: raw}, true
}

// PlaceKeys are the keys that write p as Now's place, the place whole: its
// zone, name, country, latitude and longitude, written together whatever the
// file held before (two atlas entries can share a name and a zone). fault is
// why p cannot be written, "" when it can: a place with no country cannot
// take a country the file names out of it.
func (s Settings) PlaceKeys(p location.PlaceInfo) (pairs [][2]string, fault string) {
	pairs = [][2]string{{"place.zone", p.TZ}, {"place.name", p.Name}}
	switch {
	case p.Country != "":
		pairs = append(pairs, [2]string{"place.country", p.Country})
	case s.Set("place.country"):
		fault = "Your settings file names a country, and " + p.Name + " has none."
	}
	return append(pairs,
		[2]string{"place.latitude", strconv.FormatFloat(p.Lat, 'f', -1, 64)},
		[2]string{"place.longitude", strconv.FormatFloat(p.Lon, 'f', -1, 64)}), fault
}

// Houses is the default house system, and whether the file sets it.
func (s Settings) Houses() (recipe.HouseSystem, bool) {
	hs, _ := HouseSystem(s.text("chart.houses"))
	return hs, s.Set("chart.houses")
}

// Zodiac is the default zodiac, and whether the file sets it.
func (s Settings) Zodiac() (recipe.Zodiac, bool) {
	z, _ := ZodiacNamed(s.text("chart.zodiac"))
	return z, s.Set("chart.zodiac")
}

// Nodes is the default form of the Node and Lilith, and whether the file
// sets either.
func (s Settings) Nodes() (recipe.NodeForm, bool) {
	f, _ := recipe.NodeFormFromWords(s.text("chart.nodes"), s.text("chart.lilith"))
	return f, s.Set("chart.nodes") || s.Set("chart.lilith")
}

// HousesShownAs is how Bodies shows a house, one of HouseForms, and whether
// the file sets it.
func (s Settings) HousesShownAs() (string, bool) {
	return s.text("chart.houses_shown_as"), s.Set("chart.houses_shown_as")
}

// Aspects are the aspects a session with no choice of its own draws, by
// Astrolog's names; ok is false when the file names none.
func (s Settings) Aspects() (names []string, ok bool) { return s.list("chart.aspects") }

// Bodies are the bodies a session with no choice of its own draws.
func (s Settings) Bodies() (names []string, ok bool) { return s.list("chart.bodies") }

func (s Settings) list(key string) ([]string, bool) {
	v, ok := s.get(key)
	if !ok {
		return nil, false
	}
	out := []string{}
	for _, e := range v.([]any) {
		out = append(out, e.(string))
	}
	return out, true
}

// Hours12 says the clock has 12 hours.
func (s Settings) Hours12() bool {
	v, ok := s.get("clock.hours")
	return ok && v.(int64) == 12
}

// DayFirst says dates put the day before the month.
func (s Settings) DayFirst() bool { return s.text("clock.dates") == "day-first" }

// Leader is the key that opens the commands.
func (s Settings) Leader() string { return s.text("keys.leader") }

// FocusColour is the focus colour the file sets, "" for the built-in one.
func (s Settings) FocusColour() string { return s.colour("colours.focus") }

// CursorRowColour is the cursor row's colour the file sets, "" for the
// built-in one.
func (s Settings) CursorRowColour() string { return s.colour("colours.cursor_row") }

func (s Settings) colour(key string) string {
	if v, ok := s.get(key); ok {
		return colourName(v)
	}
	return ""
}

// WheelFormat is the wheel image's format, "svg" or "png".
func (s Settings) WheelFormat() string { return s.text("wheel.format") }

// WheelShown is where the wheel is shown.
func (s Settings) WheelShown() string { return s.text("wheel.shown") }

// AspectSigns are the user's own signs, by Astrolog's name of the aspect.
func (s Settings) AspectSigns() map[string]string {
	out := map[string]string{}
	for key, v := range s.vals {
		if name, ok := strings.CutPrefix(key, "symbols.aspects."); ok {
			out[name] = v.v.(string)
		}
	}
	return out
}
