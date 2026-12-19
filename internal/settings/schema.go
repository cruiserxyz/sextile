// Package settings is Sextile's settings file, settings.toml in
// $XDG_CONFIG_HOME/sextile: one schema, one reader, one writer under one lock
// (decision 0070); the 0.1.x preferences.yaml is never read (decision 0133).
// The file belongs to the user: the reader checks every key against the schema and
// keeps what it does not know; the writer changes one value's bytes and
// nothing else, or refuses and writes nothing.
package settings

import (
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
)

// Version is the version of the file this Sextile writes and reads.
const Version = 1

// Kind is how a value is written in the file.
type Kind int

const (
	// Text is a quoted string.
	Text Kind = iota
	// Whole is a bare whole number.
	Whole
	// Number is a bare number with or without a fraction.
	Number
	// Names is a one-line list of quoted names.
	Names
	// Colour is a bare palette number or a quoted #rrggbb.
	Colour
)

// Key is one setting of the file.
type Key struct {
	// Table is the key's table, dotted for a nested one; Name its name in it.
	// The Name "*" stands for any name: the table holds one setting per
	// name the user writes.
	Table, Name string
	Kind        Kind
	// Default is the built-in value as the file writes it; empty for none.
	Default string
	// Words is the row the settings popup and `sextile settings` show.
	Words string
	// Comment is the line `sextile settings --defaults` writes above the key.
	Comment string
	// Example is what --defaults shows, commented out, for a key with no
	// default.
	Example string
	// check is the fault of a value, the clause after "and" in the screen
	// of a file Sextile cannot use; "" for a value it can use.
	check func(v any) string
}

// Path is the key as `table.name`.
func (k Key) Path() string { return k.Table + "." + k.Name }

// Stops says a bad value of this key stops the start: a chart cast on a
// guessed place or frame would look current and be wrong.
func (k Key) Stops() bool { return k.Table == "place" || k.Table == "chart" }

// Schema is every setting of the file, in the order the file, the popup and
// `sextile settings` list them.
var Schema = []Key{
	{Table: "place", Name: "name", Kind: Text, Words: "Default place", Comment: "The default city's name, as Astrolog's atlas spells it.", Example: `"Amsterdam"`, check: oneLineText("a name")},
	{Table: "place", Name: "country", Kind: Text, Words: "Default country", Comment: "The country's two-letter code, for a city whose name is in more than one country.", Example: `"NL"`, check: oneLineText("a country code")},
	{Table: "place", Name: "latitude", Kind: Number, Words: "Default latitude", Comment: "The latitude in degrees, north positive. With the longitude it places Now without the atlas.", Example: "52.37", check: degrees(90, "a latitude is a number from -90 to 90")},
	{Table: "place", Name: "longitude", Kind: Number, Words: "Default longitude", Comment: "The longitude in degrees, east positive.", Example: "4.89", check: degrees(180, "a longitude is a number from -180 to 180")},
	{Table: "place", Name: "zone", Kind: Text, Words: "Default time zone", Comment: "The time zone, by its name in the time zone database.", Example: `"Europe/Amsterdam"`, check: zone},
	{Table: "chart", Name: "houses", Kind: Text, Default: strconv.Quote(question.HouseName(question.Hellenistic.Houses)), Words: "House system", Comment: "The house system of a chart whose session and file name none.", check: houses},
	{Table: "chart", Name: "zodiac", Kind: Text, Default: strconv.Quote(question.Hellenistic.Zodiac.Name()), Words: "Zodiac", Comment: `The zodiac of a chart whose session names none, by Astrolog's name: "Tropical", "Lahiri", "Fagan-Bradley" and so on.`, check: zodiac},
	{Table: "chart", Name: "nodes", Kind: Text, Default: `"mean"`, Words: "Node", Comment: `The Moon's Node: "mean" or "true".`, check: oneOf("a form of the Node", "mean", "true")},
	{Table: "chart", Name: "lilith", Kind: Text, Default: `"mean"`, Words: "Lilith", Comment: `Lilith: "mean", "true" or "natural". The true Node goes with the true or the natural Lilith.`, check: oneOf("a form of Lilith", "mean", "true", "natural")},
	{Table: "chart", Name: "houses_shown_as", Kind: Text, Default: `"angularity"`, Words: "Houses shown as", Comment: `How Positions shows a body's house: "angularity", "quadrants", "number" or "marked".`, check: oneOf("a way of showing houses", HouseForms...)},
	{Table: "chart", Name: "aspects", Kind: Names, Words: "Aspects drawn", Comment: "The aspects a session with no choice of its own draws, by Astrolog's names. Without this line, Astrolog's own.", Example: `["Conjunction", "Opposition"]`, check: names},
	{Table: "chart", Name: "bodies", Kind: Names, Words: "Bodies drawn", Comment: "The bodies a session with no choice of its own draws, by Astrolog's names. Without this line, Astrolog's own.", Example: `["Sun", "Moon"]`, check: names},
	{Table: "clock", Name: "hours", Kind: Whole, Default: "24", Words: "Clock", Comment: "24 or 12 hours.", check: hours},
	{Table: "clock", Name: "dates", Kind: Text, Default: `"month-first"`, Words: "Dates", Comment: `"month-first" or "day-first".`, check: oneOf("a date order", "month-first", "day-first")},
	{Table: "keys", Name: "leader", Kind: Text, Default: `","`, Words: "Commands key", Comment: "The one key that opens the commands.", check: oneKey},
	{Table: "colours", Name: "focus", Kind: Colour, Default: "10", Words: "Focus colour", Comment: `The frame that has the keyboard: a colour from 0 to 255, or "#rrggbb".`, check: colour},
	{Table: "colours", Name: "cursor_row", Kind: Colour, Default: "4", Words: "Cursor row colour", Comment: `The cursor row's background: a colour from 0 to 255, or "#rrggbb".`, check: colour},
	{Table: "wheel", Name: "format", Kind: Text, Default: `"svg"`, Words: "Wheel image", Comment: `The wheel's image: "svg" or "png".`, check: oneOf("an image format", "svg", "png")},
	{Table: "wheel", Name: "shown", Kind: Text, Default: `"terminal"`, Words: "Wheel shown in", Comment: `Where the wheel is shown: "terminal", "browser" or "address".`, check: oneOf("a place to show the wheel", "terminal", "browser", "address")},
	{Table: "symbols.aspects", Name: "*", Kind: Text, Words: "Your sign for", Comment: "Your own sign for an aspect, by Astrolog's name for it.", Example: `Quintile = "Q"`, check: sign},
}

// HouseForms are the words of "Houses shown as", in the order the popup
// lists them.
var HouseForms = []string{"angularity", "quadrants", "number", "marked"}

// lookup is the schema's key for a path of parts as the file names them (a
// table named "symbols.aspects" in quotes is not [symbols.aspects]), the
// table's "*" key for a name in a table of names.
func lookup(p []string) (Key, bool) {
	if len(p) < 2 {
		return Key{}, false
	}
	name := p[len(p)-1]
	for _, k := range Schema {
		if equal(strings.Split(k.Table, "."), p[:len(p)-1]) && (k.Name == name || k.Name == "*") {
			return k, true
		}
	}
	return Key{}, false
}

// tables are the schema's tables, in order.
func tables() []string {
	var out []string
	for _, k := range Schema {
		if len(out) == 0 || out[len(out)-1] != k.Table {
			out = append(out, k.Table)
		}
	}
	return out
}

func oneLineText(what string) func(any) string {
	return func(v any) string {
		s, ok := v.(string)
		if !ok || strings.TrimSpace(s) == "" || strings.ContainsAny(s, "\r\n") {
			return "Sextile needs " + what + " in quotes here"
		}
		return ""
	}
}

func degrees(limit float64, fault string) func(any) string {
	return func(v any) string {
		f, ok := number(v)
		if !ok || math.IsNaN(f) || f < -limit || f > limit {
			return fault
		}
		return ""
	}
}

// number is a TOML number as a float: a whole number or one with a fraction.
func number(v any) (float64, bool) {
	switch n := v.(type) {
	case int64:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}

func zone(v any) string {
	s, ok := v.(string)
	if !ok || s == "" {
		return "Sextile needs a time zone in quotes here"
	}
	if _, err := time.LoadLocation(s); err != nil || strings.EqualFold(s, "local") {
		return notKnown(s, "a time zone", nil)
	}
	return ""
}

func houses(v any) string {
	s, ok := v.(string)
	if !ok {
		return "Sextile needs a house system in quotes here"
	}
	if _, ok := HouseSystem(s); !ok {
		var known []string
		for n := range recipe.HouseSystemCount {
			known = append(known, question.HouseName(recipe.HouseSystem(n)))
		}
		return notKnown(s, "a house system", known)
	}
	return ""
}

// HouseSystem reads a house system as the file writes it: Sextile's name
// for it, in any case, or Astrolog's header name.
func HouseSystem(s string) (recipe.HouseSystem, bool) {
	s = strings.TrimSpace(s)
	if hs, ok := recipe.ParseHouseSystem(s); ok {
		return hs, true
	}
	for n := 0; n < recipe.HouseSystemCount; n++ {
		if strings.EqualFold(question.HouseName(recipe.HouseSystem(n)), s) {
			return recipe.HouseSystem(n), true
		}
	}
	return 0, false
}

// ZodiacNamed is the zodiac a settings value names: Astrolog's name alone,
// "Lahiri" or "Tropical" (decision 0082), or the form written before it,
// "tropical" or "sidereal Lahiri".
func ZodiacNamed(v string) (recipe.Zodiac, bool) {
	for _, z := range recipe.NamedZodiacs() {
		if z.Name() == v {
			return z, true
		}
	}
	return recipe.ParseZodiacRecord(v)
}

func zodiac(v any) string {
	s, ok := v.(string)
	if !ok {
		return "Sextile needs a zodiac in quotes here"
	}
	if _, ok := ZodiacNamed(s); !ok {
		var known []string
		for _, z := range recipe.NamedZodiacs() {
			known = append(known, z.Name())
		}
		return notKnown(s, "a zodiac", known)
	}
	return ""
}

func oneOf(what string, words ...string) func(any) string {
	return func(v any) string {
		s, ok := v.(string)
		if !ok {
			return "Sextile needs " + what + " in quotes here"
		}
		for _, w := range words {
			if s == w {
				return ""
			}
		}
		return notKnown(s, what, words)
	}
}

// notKnown is the fault of a name Sextile does not know, with the nearest of
// the names it takes here when one is near: no more than a third of the
// letters, and at least one, differ.
func notKnown(s, what string, known []string) string {
	said := s + " is not " + what + " Sextile knows"
	if strings.TrimSpace(s) == "" {
		return "the name is empty"
	}
	best, near := "", 0
	for _, k := range known {
		d := lettersApart(strings.ToLower(s), strings.ToLower(k))
		if d <= max(1, utf8.RuneCountInString(k)/3) && (best == "" || d < near) {
			best, near = k, d
		}
	}
	if best == "" {
		return said
	}
	return said + "; " + best + " is"
}

// lettersApart is the number of letters to add, drop or change to make one
// word the other.
func lettersApart(a, b string) int {
	x, y := []rune(a), []rune(b)
	row := make([]int, len(y)+1)
	for j := range row {
		row[j] = j
	}
	for i := range x {
		last := row[0] // the row above, one to the left
		row[0] = i + 1
		for j := range y {
			change := last
			if x[i] != y[j] {
				change++
			}
			last = row[j+1]
			row[j+1] = min(change, row[j+1]+1, row[j]+1)
		}
	}
	return row[len(y)]
}

func names(v any) string {
	list, ok := v.([]any)
	if !ok {
		return "Sextile needs a list of names here"
	}
	for _, e := range list {
		if s, ok := e.(string); !ok || strings.TrimSpace(s) == "" || strings.ContainsAny(s, "\r\n,") {
			return "Sextile needs a list of names here"
		}
	}
	return ""
}

func hours(v any) string {
	if n, ok := v.(int64); ok && (n == 24 || n == 12) {
		return ""
	}
	return "the clock has 24 or 12 hours"
}

// oneKey takes what the old program took for its leader (c4607bad
// internal/ui/leader.go applyKeyConfig): one key, but not q, the only way to
// quit the main screen.
func oneKey(v any) string {
	s, ok := v.(string)
	if !ok || utf8.RuneCountInString(s) != 1 {
		return "the commands key is one key in quotes"
	}
	if unicode.IsControl([]rune(s)[0]) {
		// tab, Esc, Enter and the Ctrl keys reach the screen by their names
		return "the commands key is a key that types a character"
	}
	if s == "q" {
		return "q is how Sextile quits"
	}
	return ""
}

var hexColour = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func colour(v any) string {
	switch c := v.(type) {
	case int64:
		if c >= 0 && c <= 255 {
			return ""
		}
	case string:
		if hexColour.MatchString(c) {
			return ""
		}
		if n, err := strconv.Atoi(c); err == nil && n >= 0 && n <= 255 {
			return ""
		}
	}
	return `a colour is a number from 0 to 255 or "#rrggbb"`
}

func sign(v any) string {
	s, ok := v.(string)
	// The Aspects panel gives a mark three cells, as Astrolog's letters.
	if !ok || s == "" || strings.IndexFunc(s, unicode.IsControl) >= 0 || strings.TrimSpace(s) != s || ansi.StringWidth(s) > 3 {
		return "a sign is one to three characters in quotes"
	}
	return ""
}

// colourName is a colour value as the theme takes it: the number or the
// #rrggbb.
func colourName(v any) string {
	if n, ok := v.(int64); ok {
		return strconv.FormatInt(n, 10)
	}
	return fmt.Sprint(v)
}
