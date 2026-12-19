package settings

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/store"
)

// The groups of the settings popup, in its order (decision 0076).
const (
	GroupChangedHere = "Changed here"
	GroupInFile      = "Changed in your file"
	GroupAtStart     = "Set when Sextile starts"
)

// KeyPlace is the key of Now's city's row: its chooser writes every place key
// (Settings.PlaceKeys).
const KeyPlace = "place.name"

// The origins a row names (decision 0076).
const (
	FromBuiltIn     = "built in"
	FromFile        = "your file"
	FromAstrolog    = "Astrolog"
	FromEnvironment = "the environment"
	FromFlag        = "a flag"
)

// Row is one line of the settings popup and of `sextile settings`.
type Row struct {
	Group string
	// Key is the setting's `table.name` the popup changes; empty for a row
	// that is not one key of the file (Now's city, whether colour is used,
	// the charts folder).
	Key    string
	Words  string
	Value  string
	Origin string
}

// Flags are the flags a row reads: --color and --charts-dir as given, empty
// when not given ("auto" counts as not given for --color), and --accessible.
type Flags struct {
	Color, ChartsDir string
	Accessible       bool
	// WheelWay is the way to show the wheel the environment sets
	// (SEXTILE_PREVIEW_MODE, which the launcher always sets), in the
	// setting's words: preview.FromEnvironment. Empty when it sets none.
	WheelWay string
}

// Ticks are the default aspects or bodies, as only the screen knows them: how
// many are chosen of how many Astrolog lists. The zero value is no count, as
// `sextile settings` has it.
type Ticks struct {
	Chosen, Of int
}

// InForce is what the screen adds to the rows: the aspects and the bodies.
type InForce struct {
	Aspects, Bodies Ticks
}

// HouseFormWords are the forms of "Houses shown as" as the screen words
// them, by the word the file carries (HouseForms).
var HouseFormWords = map[string]string{
	"angularity": "Angularity at a glance",
	"quadrants":  "True quadrants",
	"number":     "Plain number",
	"marked":     "Number + angularity",
}

// Rows are what is in force, in the popup's groups and order (decision
// 0076): what the popup changes, what only the file changes, then what is
// set when Sextile starts.
func (s Settings) Rows(f Flags, in InForce) []Row {
	row := func(group, key, words, value string) Row {
		r := Row{Group: group, Key: key, Words: words, Value: value, Origin: FromBuiltIn}
		if s.Set(key) {
			r.Origin = FromFile
		}
		return r
	}
	form, _ := s.HousesShownAs()
	clock, dates := "24 hours", "Month first"
	if s.Hours12() {
		clock = "12 hours"
	}
	if s.DayFirst() {
		dates = "Day first"
	}
	houses, _ := s.Houses()
	zodiac, _ := s.Zodiac()
	out := []Row{
		row(GroupChangedHere, "chart.houses_shown_as", "Houses shown as", HouseFormWords[form]),
		row(GroupChangedHere, "clock.hours", "Clock", clock),
		row(GroupChangedHere, "clock.dates", "Dates", dates),
		row(GroupChangedHere, "chart.houses", "Houses", question.HouseName(houses)),
		row(GroupChangedHere, "chart.zodiac", "Zodiac", zodiac.Name()),
		s.nodesRow(),
		s.ticksRow("chart.aspects", "Aspects", in.Aspects),
		s.ticksRow("chart.bodies", "Bodies", in.Bodies),
		s.cityRow(),
		row(GroupChangedHere, "keys.leader", keyOf("keys.leader").Words, s.Leader()),
		row(GroupChangedHere, "colours.focus", "Focus colour", cmpOr(s.FocusColour(), BuiltIn("colours.focus"))),
		row(GroupChangedHere, "colours.cursor_row", "Cursor row colour", cmpOr(s.CursorRowColour(), BuiltIn("colours.cursor_row"))),
	}
	out = append(out, s.wheelRows(f.WheelWay)...)
	signs := s.AspectSigns()
	names := make([]string, 0, len(signs))
	for n := range signs {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		out = append(out, Row{Group: GroupInFile, Key: "symbols.aspects." + n, Words: "Sign for " + n, Value: signs[n], Origin: FromFile})
	}
	return append(out, colourRow(f), chartsRow(f.ChartsDir))
}

// wheelRows are the wheel's way and its picture's format, as in force: the
// environment's way wins over the file's, and the terminal way always shows
// a PNG, so the file's format is not claimed there.
func (s Settings) wheelRows(env string) []Row {
	shown := Row{Group: GroupInFile, Key: "wheel.shown", Words: keyOf("wheel.shown").Words, Value: s.WheelShown(), Origin: FromBuiltIn}
	format := Row{Group: GroupInFile, Key: "wheel.format", Words: keyOf("wheel.format").Words, Value: strings.ToUpper(s.WheelFormat()), Origin: FromBuiltIn}
	for _, r := range []*Row{&shown, &format} {
		if s.Set(r.Key) {
			r.Origin = FromFile
		}
	}
	if env != "" {
		shown.Value, shown.Origin = env, FromEnvironment
	}
	if shown.Value == "terminal" {
		format.Value, format.Origin = "PNG", shown.Origin
	}
	return []Row{shown, format}
}

// cityRow is Now's city: the file's place, by its name and country, or by
// its latitude and longitude when it names none. Its chooser writes every
// place key together.
func (s Settings) cityRow() Row {
	r := Row{Group: GroupChangedHere, Key: KeyPlace, Words: "Default city", Value: "none", Origin: FromBuiltIn}
	c, ok := s.Place()
	if !ok {
		return r
	}
	p := c.Place
	switch {
	case p.Name != "" && p.Country != "":
		r.Value = p.Name + ", " + p.Country
	case p.Name != "":
		r.Value = p.Name
	default:
		r.Value = strconv.FormatFloat(p.Lat, 'f', -1, 64) + ", " + strconv.FormatFloat(p.Lon, 'f', -1, 64)
	}
	r.Origin = FromFile
	return r
}

// nodesRow is the form of the Nodes and Lilith, in the Nodes and Lilith
// chooser's words, from two keys of the file.
func (s Settings) nodesRow() Row {
	form, set := s.Nodes()
	node, lilith := form.Words()
	r := Row{Group: GroupChangedHere, Key: "chart.nodes", Words: "Nodes and Lilith", Value: strings.ToUpper(node[:1]) + node[1:] + " Node, " + lilith + " Lilith", Origin: FromBuiltIn}
	if set {
		r.Origin = FromFile
	}
	return r
}

// ticksRow is the default aspects or bodies: the file's, else Astrolog's own
// (decision 0071; the settings popup shows the default its chooser changes,
// decision 0086). A count is "N of M chosen"; without one, the file's names.
func (s Settings) ticksRow(key, words string, t Ticks) Row {
	r := Row{Group: GroupChangedHere, Key: key, Words: words, Value: "Astrolog's own", Origin: FromAstrolog}
	names, inFile := s.list(key)
	if !inFile {
		return r
	}
	r.Origin = FromFile
	switch {
	case t.Of > 0:
		r.Value = fmt.Sprintf("%d of %d chosen", t.Chosen, t.Of)
	case len(names) == 0:
		r.Value = "none"
	default:
		r.Value = strings.Join(names, ", ")
	}
	return r
}

// keyOf is the schema's key of path.
// BuiltIn is the value of key while the file sets none, as its row shows it.
func BuiltIn(key string) string { return shown(keyOf(key).Default) }

func keyOf(path string) Key {
	for _, k := range Schema {
		if k.Path() == path {
			return k
		}
	}
	return Key{}
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// shown is a default literal as a row shows it: unquoted, "none" for none.
func shown(lit string) string {
	if lit == "" {
		return "none"
	}
	if s, err := strconv.Unquote(lit); err == nil {
		return s
	}
	return lit
}

// colourRow is whether colour is used, as the program resolves it
// (cmd/sextile resolveColorMode, Config.UseColor): NO_COLOR, then --color,
// then SEXTILE_COLOR when the flag is not given, then --accessible, then
// built in.
func colourRow(f Flags) Row {
	r := Row{Group: GroupAtStart, Words: "Colour", Value: "on", Origin: FromBuiltIn}
	mode, origin := strings.ToLower(strings.TrimSpace(f.Color)), FromFlag
	if mode == "" || mode == "auto" {
		mode, origin = strings.ToLower(strings.TrimSpace(os.Getenv("SEXTILE_COLOR"))), FromEnvironment
	}
	switch {
	case os.Getenv("NO_COLOR") != "":
		r.Value, r.Origin = "off", FromEnvironment
	case mode == "always" || mode == "on" || mode == "force":
		r.Value, r.Origin = "on", origin
	case mode == "never" || mode == "off" || mode == "none":
		r.Value, r.Origin = "off", origin
	case f.Accessible:
		r.Value, r.Origin = "off", FromFlag
	}
	return r
}

// chartsRow is the charts folder: --charts-dir, then SEXTILE_CHARTS_DIR, then
// built in; the home folder as `~`.
func chartsRow(flag string) Row {
	r := Row{Group: GroupAtStart, Words: "Charts folder", Value: HomeTilde(store.ChartsDir()), Origin: FromBuiltIn}
	switch {
	case flag != "":
		r.Value, r.Origin = HomeTilde(flag), FromFlag
	case os.Getenv("SEXTILE_CHARTS_DIR") != "":
		r.Origin = FromEnvironment
	}
	return r
}

// HomeTilde is path with the home folder written as `~`.
func HomeTilde(path string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	home = filepath.Clean(home)
	switch {
	case path == home:
		return "~"
	case strings.HasPrefix(path, home+string(filepath.Separator)):
		return "~" + path[len(home):]
	}
	return path
}

// Defaults is a settings file of the built-in values, one comment per key; a
// key with no built-in value is shown commented out.
func Defaults() string {
	var b strings.Builder
	b.WriteString("# Sextile's settings. A line you leave out takes the built-in value shown here.\n")
	fmt.Fprintf(&b, "version = %d\n", Version)
	table := ""
	for _, k := range Schema {
		if k.Table != table {
			table = k.Table
			fmt.Fprintf(&b, "\n[%s]\n", table)
		}
		fmt.Fprintf(&b, "# %s\n", k.Comment)
		switch {
		case k.Name == "*":
			fmt.Fprintf(&b, "# %s\n", k.Example)
		case k.Default == "":
			fmt.Fprintf(&b, "# %s = %s\n", k.Name, k.Example)
		default:
			fmt.Fprintf(&b, "%s = %s\n", k.Name, k.Default)
		}
	}
	return b.String()
}
