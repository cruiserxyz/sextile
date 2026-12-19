package astrolog

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/cruiserxyz/sextile/internal/recipe"
)

// ChartToSave is one birth record about to be written: the moment as civil
// time in the zone it was lived in, the coordinates, the two labels
// astrolog keeps in -zi, and the house system and zodiac it is shown in.
//
// When carries its own zone, and that zone's offset AT THAT INSTANT is what
// reaches the file. This type holds no separate offset field on purpose: two
// fields that can disagree about the same moment is the shape that puts a
// chart an hour out twice a year.
type ChartToSave struct {
	Name  string
	Place string
	When  time.Time
	Lon   float64
	Lat   float64

	Houses recipe.HouseSystem
	Zodiac recipe.Zodiac
}

// ChartRecord spawns astrolog to compose a chart-info record for c and returns
// the bytes astrolog wrote. It creates a temporary directory, runs there, and
// removes it before returning whatever the outcome; nothing is left behind and
// nothing is written where the operator's charts live. Placing the record is
// internal/store's job.
//
// Astrolog writes the record rather than Sextile formatting one, which is the
// whole point: the dialect, the field order and the rounding are then astrolog's
// own and cannot drift from what astrolog reads back.
//
// The coordinates in that record are the whole arc-minutes every cast of the
// floating chart sends (formatLon), so the saved chart is the chart that was on
// screen, within half an arc-minute of the place's own coordinates.
func ChartRecord(ctx context.Context, c ChartToSave) ([]byte, error) {
	// A label carrying a control character is refused before anything is
	// spawned. The record astrolog writes is LINE-BASED: a newline inside the
	// name splits the -zi line in two, and astrolog then refuses to read its
	// own file back --
	//
	//	$ astrolog -i split.as -w
	//	Astrolog: Too few parameters to switch -zi (1 given, 2 required)
	//
	// -- so the chart is written, LISTS in the picker (the header parser reads
	// it with a regex and is untroubled), and cannot be opened, ever. That is
	// worse than a refusal and worse than truncation, because it looks like a
	// saved chart until the moment someone needs it. Verified against astrolog
	// 8.00 on 2026-09-20.
	//
	// It is checked HERE rather than only at the perimeter because both this
	// function and lookup.SaveFloatingChart are exported, and this is the one
	// they both pass through.
	if err := refuseControlChars("name", c.Name); err != nil {
		return nil, err
	}
	if err := refuseControlChars("place", c.Place); err != nil {
		return nil, err
	}
	// The same defence for length: Astrolog writes a name of any size and then
	// segfaults reading it back (the specification). Nothing is spawned.
	if err := CheckLabelLength("name", c.Name); err != nil {
		return nil, err
	}
	if err := CheckLabelLength("place", c.Place); err != nil {
		return nil, err
	}
	if err := Available(); err != nil {
		return nil, err
	}
	dir, err := privateTempDir("sextile-save-*")
	if err != nil {
		return nil, fmt.Errorf("astrolog: ChartRecord: %w", err)
	}
	defer os.RemoveAll(dir)

	// chart.as is named relative to dir, which is also the process working
	// directory, so the path astrolog is handed carries no operator-controlled
	// text at all.
	const name = "chart.as"
	frame, err := savedFrame(c)
	if err != nil {
		return nil, err
	}
	argv := saveArgv(c, name)
	if err := validateArgv(argv); err != nil {
		return nil, err
	}
	out, _, err := spawn(ctx, newExempt("save-chart: writes a chart RECORD (name, moment, place) and prints no positions or aspects", argv...).inDir(dir).writer())
	if err != nil {
		// A binary that vanished between the probe above and this spawn keeps
		// its own identity, because the perimeter answers it with the install
		// sentence rather than with anything about this chart.
		if errors.Is(err, ErrNotInstalled) {
			return nil, err
		}
		// Everything else names the chart that was not saved and carries
		// astrolog's own first line: its usage errors say which parameter it
		// rejected, and that sentence is the whole diagnosis.
		return nil, fmt.Errorf("astrolog could not save %q: %w — %s", c.Name, err, firstLineOf(out))
	}

	// The file is READ BACK rather than the exit code believed. astrolog's
	// -o is a toggle, so an argv that accidentally carries two of them writes
	// nothing and still exits 0 — the save would report success having
	// produced no chart. =o below forces it on; this check is what makes that
	// a fact about the file rather than a fact about the switch we meant to
	// pass.
	record, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return nil, fmt.Errorf("astrolog wrote no chart file for %q: %s", c.Name, firstLineOf(out))
	}
	if len(record) == 0 {
		return nil, fmt.Errorf("astrolog wrote an empty chart file for %q: %s", c.Name, firstLineOf(out))
	}
	// Astrolog's writer states no house system and no zodiac.
	record = append(record, frame+"\n"...)
	if err := checkSaved(ctx, dir, c, string(record), frame); err != nil {
		return nil, err
	}
	return record, nil
}

// savedFrame is the line of a saved file that states its house system and
// zodiac, as every call sends them.
func savedFrame(c ChartToSave) (string, error) {
	code, ok := houseCode(c.Houses)
	if !ok {
		return "", fmt.Errorf("astrolog: ChartRecord: unknown HouseSystem %d", int(c.Houses))
	}
	pin, ok := zodiacPin(c.Zodiac)
	if !ok {
		return "", fmt.Errorf("astrolog: ChartRecord: unknown Zodiac %v", c.Zodiac)
	}
	return "-c " + code + "\n" + strings.Join(pin, " "), nil
}

// ErrSavedOther means the record Astrolog wrote casts another chart than the
// one asked for.
var ErrSavedOther = errors.New("the file would cast another chart, so nothing was saved")

// savedSlack is how many floats the moment a record states may lie from the
// Julian Day sent: the file holds a clock, which Astrolog adds up again. Four
// are a fifth of a millisecond.
const savedSlack = 4

// checkSaved opens the record as any chart file is opened, and refuses one that
// opens at another instant than the one asked for, in another house system or
// zodiac, or under other labels. Then it asks Astrolog for the chart of the
// record and for the chart that was to be saved, and refuses a record that
// casts another (castFacts). A figure that changes its last digit within
// savedSlack may read as on either side.
func checkSaved(ctx context.Context, dir string, c ChartToSave, record, frame string) error {
	opened, err := ResolveChartBytes(ctx, []byte(record), "chart.as")
	if err != nil {
		return fmt.Errorf("astrolog: the saved file could not be read back: %w", err)
	}
	set, zodiac := FileZodiac(opened.Record)
	switch {
	case !opened.WhenUTC.Equal(c.When.Truncate(time.Second)):
		return fmt.Errorf("astrolog: %w (its moment)", ErrSavedOther)
	case !opened.HasHouses || opened.Houses != c.Houses || !set || zodiac != c.Zodiac:
		return fmt.Errorf("astrolog: %w (its houses or its zodiac)", ErrSavedOther)
	case opened.Name != RecordLabel(c.Name) || opened.PlaceLabel != RecordLabel(c.Place):
		return fmt.Errorf("astrolog: %w (its name or its place name)", ErrSavedOther)
	}
	labels := []string{"-zi", "title", "place"}
	_, got, err := castForCompare(ctx, dir, record, nil, labels)
	if err != nil {
		return fmt.Errorf("astrolog: the saved file could not be read back: %w", err)
	}
	same := make([]bool, len(got))
	for _, floats := range []int{0, -savedSlack, savedSlack} {
		text := "@AI800\n" + strings.Join(savedMoment(c, floats), " ") + "\n" + frame + "\n"
		_, want, err := castForCompare(ctx, dir, text, nil, labels)
		if err != nil {
			return fmt.Errorf("astrolog: the saved file could not be compared: %w", err)
		}
		if len(want) != len(got) {
			continue // a line more or less: the next may have as many
		}
		for i := range got {
			same[i] = same[i] || savedFigure(got[i]) == savedFigure(want[i])
		}
		if !slices.Contains(same, false) {
			return nil
		}
	}
	return fmt.Errorf("astrolog: %w", ErrSavedOther)
}

// savedFigure is a fact without what is noise within savedSlack: a body's
// speeds, whose last digits are, and none of which changes but with a position,
// the moment or the zodiac; and the sign of a latitude of zero.
func savedFigure(fact string) string {
	figure, _, _ := strings.Cut(fact, "]")
	return strings.Replace(figure, "- 0:00'00", "+ 0:00'00", 1)
}

// saveArgv is the write invocation. The instant crosses into Astrolog as a
// Julian Day; Astrolog, not Go, chooses the calendar label written into the
// record, and `=b0` makes its writer keep the second.
//
// The instant is the second Sextile shows, by truncation (SlotJD), sent one
// float above (sentJD): the saved row and the row it was saved from name the
// same second. The writer keeps a zone only to the minute (Astrolog NEXT.md
// BUG 10), so the zone handed to it is one it writes exactly (saveZone), and a
// zone's seconds move into the clock: the moment stays exact.
//
// The zone comes after the place: `-zZ LMT` is the local mean time of the
// longitude in force, so a zone before `-zl` would be the default place's.
// Inside the 1582 window no zone is sent, as for every call (zoneArgs), and
// the record is written in UT. The reform date is pinned first, as for every
// read of a chart file.
func saveArgv(c ChartToSave, dest string) []string {
	argv := append(append([]string(nil), reformPin...), savedMoment(c, 0)...)
	return append(argv,
		"-zi", c.Name, c.Place,
		"=b0",
		// =o, never -o: -o is a toggle (ast80src/astrolog.cpp:2214,
		// SwitchF(us.fWriteFile)), so two of them write nothing and exit 0.
		"=o", dest,
	)
}

// savedMoment is the switches of c's moment, place and zone (saveArgv), the
// Julian Day moved by a number of floats.
func savedMoment(c ChartToSave, floats int) []string {
	when := c.When.Truncate(time.Second)
	jd := sentJD(when.Unix())
	sent := jd
	for range max(floats, -floats) {
		sent = math.Nextafter(sent, math.Inf(floats))
	}
	argv := []string{
		"-qj", strconv.FormatFloat(sent, 'f', -1, 64),
		"-zl", formatLon(c.Lon), formatLat(c.Lat),
	}
	zone, dst, offset := saveZone(when, c.Lon)
	if !jdWindow(jd, offset) {
		// -zZ, unlike plain -z, applies the zone and adjusts the civil clock
		// while preserving the instant.
		argv = append(argv, "-zZ", zone, dst)
	}
	return argv
}

// saveZone is the zone and daylight flag a save hands Astrolog's writer for
// the instant t in its own zone. Before the zone's standard time (Go's `LMT`)
// it is Astrolog's `LMT`: the local mean time of the chart's longitude. A
// one-hour daylight shift is DT with the standard offset, as the chart call
// sends it (localClock); any other offset is ST with the offset in effect.
// The offset is rounded to the whole minute, the precision the writer keeps.
// offset is what Astrolog adds to UT for them, in seconds: not always t's own.
func saveZone(t time.Time, lon float64) (zone, dst string, offset int) {
	if name, _ := t.Zone(); name == "LMT" {
		return lmtName, "0", zoneOffset(t.In(meanTimeZone(lon)))
	}
	standard, dst, daylight := zoneOffset(t), "0", 0
	if DaylightHour(t) {
		standard, dst, daylight = standard-3600, "1", 3600
	}
	standard = int(math.Round(float64(standard)/60)) * 60
	return formatSearchZone(standard), dst, standard + daylight
}

// ErrLabelHasControlChar means a chart label carried a control character.
// Separate from every other save failure because it is the operator's input
// that is wrong, not the machine's state, and the prompt answers it by asking
// for a different name rather than by reporting a fault.
var ErrLabelHasControlChar = errors.New("astrolog: a chart label may not contain control characters")

// refuseControlChars rejects a label astrolog could not write and read back.
// Tab and newline are the ones a paste actually delivers; the rest are
// refused with them because none of them belongs in a person's name and
// allowing any would need the same argument about the round trip.
func refuseControlChars(what, s string) error {
	for i, r := range s {
		if unicode.IsControl(r) {
			return fmt.Errorf("%w: the %s contains %s at position %d",
				ErrLabelHasControlChar, what, strconv.QuoteRune(r), i)
		}
	}
	return nil
}

// firstLineOf reduces astrolog's combined output to the one line worth putting
// in a refusal. Its usage errors are a single line on stdout; the rest of a
// failed run is noise the operator cannot act on.
func firstLineOf(out string) string {
	for i, r := range out {
		if r == '\n' {
			out = out[:i]
			break
		}
	}
	if out == "" {
		return "it printed nothing"
	}
	return out
}
