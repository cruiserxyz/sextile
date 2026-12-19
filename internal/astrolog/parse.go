package astrolog

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/cruiserxyz/sextile/internal/astrologstyle"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// The two column widths Astrolog cuts an object's name to in an aspect list:
// the left name is printed right-aligned in seven cells (charts2.cpp:750,
// "%7.7s") and the right name in a ten-cell field. Both are resolved through
// the registry's ByCut, never through a table of Sextile's own.
const (
	leftNameWidth  = 7
	rightNameWidth = 10
)

// resolveSide resolves one printed object name of an aspect line through the
// registry: the Object, zero when the registry cannot resolve it.
func resolveSide(reg aspect.Registry, tok string, width int) aspect.Object {
	obj, _ := reg.ByCut(strings.TrimSpace(tok), width)
	return obj
}

// signAbbrev maps astrolog's 3-letter sign abbreviation to the pkg/aspect
// Sign enum.
var signAbbrev = map[string]aspect.Sign{
	"Ari": aspect.Aries,
	"Tau": aspect.Taurus,
	"Gem": aspect.Gemini,
	"Can": aspect.Cancer,
	"Leo": aspect.Leo,
	"Vir": aspect.Virgo,
	"Lib": aspect.Libra,
	"Sco": aspect.Scorpio,
	"Sag": aspect.Sagittarius,
	"Cap": aspect.Capricorn,
	"Aqu": aspect.Aquarius,
	"Pis": aspect.Pisces,
}

// readAspectKind reads the aspect an Astrolog list names by its three letters,
// through the aspect registry of the binary in use. Letters the registry does
// not hold are an error naming them: a list with such a row is refused whole,
// never read with the row left out.
func readAspectKind(reg aspect.AspectRegistry, abbrev string) (aspect.AspectKind, error) {
	row, ok := reg.ByAbbrev(abbrev)
	if !ok {
		return aspect.AspectKind{}, fmt.Errorf("astrolog: aspect %q is not in the aspect registry of this Astrolog", abbrev)
	}
	return row.Kind, nil
}

// bodyPositionPat matches one body-position line from astrolog's default
// chart output. Representative line:
//
//	Sun:  0Ari55   - 0:00' (X) [ 8th house] [-] +0.993  -  House cusp ...
//
// Capture groups, in order: body abbreviation, degree, sign abbreviation,
// minute, retrograde flag ("R" or empty), latitude sign ("+" or "-"),
// latitude degree, latitude minute, house number (1..12, may have leading
// space), ordinal suffix ("st"/"nd"/"rd"/"th"; ignored at extract time),
// velocity (signed).
// The trailing "- House cusp …" segment is optional: the last body row astrolog
// emits (Midheaven in the default chart) has no cusp after its velocity, so the
// velocity group anchors the match without requiring it.
// The name column is FOUR cells wide and right-padded, so a name is 1 to 4
// characters — not 3 to 4. Astrolog prints `Io  :` for Jupiter's moon, and a
// {3,4} bound matched no row at all for a chart containing it: zero positions
// parsed, and the panels drew nothing. Every other object in the shipped
// registry happens to be three or four, which is why the bound survived until a
// selector could put Io in a chart on its own.
var bodyPositionPat = regexp.MustCompile(
	`^(\w{1,4})\s*:\s+(\d+)([A-Z][a-z]{2})(\d+)\s+(R?)\s*([+-])\s*(\d+).(\d+)'.*?\[\s*(\d+)(st|nd|rd|th)\s+house\].*?\s([+-]\d+(?:\.\d+)?)`,
)

// aspectLinePat matches one aspect line from astrolog's -a output.
// Representative line:
//
//	1:     Sun (Ari) Con (Ari) Moon       - orb: +1:08' - power: 23.99
//
// The right name is a fixed ten-cell field that can abut or nearly abut the
// dash ("South Node - orb", "Descendant- orb"), so it is matched lazily and the
// space before the dash is optional.
//
// Body A is Astrolog's FIRST name, printed right-aligned in a seven-cell column
// and cut to fit (charts2.cpp:750, "%7.7s"): "North N", "East Po", "6th Cus",
// "11th Cu", "Kaus Au". It is read as whatever fills that column -- a word, a
// space, anything -- up to seven cells, so no cut of any object's name can drop
// the row (the specification C1). The sign is in (parens) or [brackets];
// <angle brackets> mean the body has no speed at all, which in practice is a
// body Astrolog could not compute (its ephemeris file is missing, so it sits
// at 0Ari00), and such a row is deliberately not read.
//
// Capture groups, in order: body A name,
// sign A, aspect abbreviation, sign B, body B name, orb marker, orb degrees,
// orb minutes, power (aspect strength). Power anchors the waterfall sort.
//
// The orb marker is `+`/`-` (offset from exact) under plain -a, or `a`/`s`
// (applying/separating, Astrolog's own velocity-based phase) under -aa, the
// mode the compiler emits:
//
//	1:   Venus (Tau) Squ (Leo) Midheaven  - orb: a0:20' - power:  9.51
var aspectLinePat = regexp.MustCompile(
	`^\s*\d+:\s+(\S(?:.{0,5}\S)?)\s+[\(\[]([A-Z][a-z]{2})[\)\]]\s+(` + astrologstyle.AspectLetters + `)\s+[\(\[]([A-Z][a-z]{2})[\)\]]\s+(\S+?(?:\s+\S+?)?)\s*-\s+orb:\s+([+-as])\s*(\d+)[^0-9](\d+)'\s+-\s+power:\s+([0-9.]+)`,
)

// applyingMarker is the -aa orb marker for an applying aspect; `s` marks a
// separating one and `+`/`-` (plain -a) carry no phase at all.
const applyingMarker = "a"

// crossAspectLinePat matches one aspect line from astrolog's -r0 relationship
// output. Representative lines (verified, astrolog 7.80):
//
//	1:     Sun (Gem) Squ with (Pis) Jupiter   - orb: +0:22' - power: 15.26
//	22: Mercury (Can) Opp with [Cap] North Node- orb: -0:09' - power:  5.51
//
// The LEFT body (group 1, truncated to 7 chars) is from the first chart, the
// RIGHT body (group 3, full name, after "with") from the second — membership is
// POSITIONAL, not encoded by the (paren)/[bracket]/<angle> sign tags (those
// mark direct, retrograde and no speed, charts2.cpp: a Krusinski cusp, or a
// body the chart did not compute, and are discarded). The right body may abut "- orb" with no
// space (a fixed-width field, as in line 22), so its capture is non-greedy up to
// "- orb". Groups: leftBody, aspect, rightBody, orbMarker, orbDeg, orbMin,
// power. The orb marker is `a`/`s` under -aa (see aspectLinePat), `+`/`-`
// under plain -a.
// (?m) so ^ anchors each line: parseCrossAspects matches per split line (where
// it is a no-op), while checkCrossAspectSanity matches against the whole stdout.
var crossAspectLinePat = regexp.MustCompile(
	`(?m)^\s*\d+:\s+(.+?)\s+[\(\[<][A-Z][a-z]{2}[\)\]>]\s+(` + astrologstyle.AspectLetters + `)\s+with\s+[\(\[<][A-Z][a-z]{2}[\)\]>]\s*(.+?)\s*-\s+orb:\s+([+-as])\s*(\d+)[^0-9](\d+)'\s+-\s+power:\s+([0-9.]+)`,
)

// parseCrossAspects extracts cross-aspects from astrolog's -r0/-rt -aa output.
// Roles are preserved (Primary = left/first chart, Secondary = right/second
// chart) — NOT canonicalized like parseAspects. Lines that don't match are
// skipped; a line whose aspect the registry does not hold refuses the whole
// list. Every side is KEPT, told apart by its Object in PrimaryObject/SecondaryObject.
// Applying is Astrolog's own `a`/`s` marker; its semantics follow the
// relation switch the list ran under (see aspect.CrossAspect).
func parseCrossAspects(stdout string, reg aspect.Registry, aspects aspect.AspectRegistry) ([]aspect.CrossAspect, error) {
	if text := aspects.Refusal(); text != "" {
		return nil, &AspectsRefusedError{Text: text}
	}
	var out []aspect.CrossAspect
	stdout = astrologstyle.StripSGR(stdout)
	for _, line := range strings.Split(stdout, "\n") {
		m := crossAspectLinePat.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		primaryObj := resolveSide(reg, m[1], leftNameWidth)
		kind, err := readAspectKind(aspects, m[2])
		if err != nil {
			return nil, err
		}
		secondaryObj := resolveSide(reg, m[3], rightNameWidth)
		orbDeg, _ := strconv.Atoi(m[5])
		orbMin, _ := strconv.Atoi(m[6])
		power, _ := strconv.ParseFloat(m[7], 64)
		out = append(out, aspect.CrossAspect{
			PrimaryObject:   primaryObj,
			SecondaryObject: secondaryObj,
			Kind:            kind,
			Orb:             aspect.Orb(float64(orbDeg) + float64(orbMin)/60.0),
			Power:           power,
			Applying:        m[4] == applyingMarker,
		})
	}
	return out, nil
}

// isNoDataRow reports whether a matched body row is Astrolog's no-data
// sentinel. All three fields must be exactly zero: the angles carry a zero
// latitude but a real velocity, and the nodes carry a zero latitude and a small
// one — so any looser predicate would start dropping bodies that have
// positions. Measured against this Astrolog: 40 of its 134 objects show the
// signature and every one of the other 94 shows a real position.
func isNoDataRow(m []string) bool {
	return m[2] == "0" && m[3] == "Ari" && m[4] == "00" && // 0Ari00
		m[7] == "0" && m[8] == "00" && // 0:00' latitude
		(m[11] == "+0.000" || m[11] == "-0.000") // zero velocity
}

// bodyRow is one body row of a positions chart and the object it is.
type bodyRow struct {
	object aspect.Object
	fields []string // bodyPositionPat's groups
}

// bodyRows reads the body rows of a positions chart. Astrolog prints one row
// per object asked for, in ascending object number, and the row's own label is
// only four characters (Titan and Titania both print `Tita`), so a row takes
// its identity from its place: the printed rows are zipped with asked, sorted
// ascending and without repeats (an absent object still prints one). A count
// that differs is an error naming what was asked, never a guessed identity.
//
// A line that does not match the body-position pattern at all is not a body row
// and is skipped.
func bodyRows(stdout string, asked []int, reg aspect.Registry) ([]bodyRow, error) {
	nums := askedNumbers(asked)
	var rows []bodyRow
	for _, line := range strings.Split(astrologstyle.StripSGR(stdout), "\n") {
		if m := bodyPositionPat.FindStringSubmatch(line); m != nil {
			rows = append(rows, bodyRow{fields: m})
		}
	}
	if len(rows) != len(nums) {
		return nil, fmt.Errorf("astrolog: positions: %d rows printed for %d objects asked (%s)", len(rows), len(nums), joinNumbers(nums))
	}
	for i, r := range rows {
		object, ok := reg.ByNumber(nums[i])
		if !ok {
			return nil, fmt.Errorf("astrolog: positions: object %d is not in Astrolog's object list", nums[i])
		}
		// The place names the row; its own label must not disagree. A host
		// astrolog.as with a -U star sort prints the star rows in another order,
		// and a label that resolves to a different object means the rows are not
		// in the order asked. A label that resolves to nothing (Titan and
		// Titania both print `Tita`) stays governed by place.
		if printed, ok := reg.ByCut(r.fields[1], 4); ok && printed.Number != object.Number {
			return nil, fmt.Errorf("astrolog: positions: row %d reads %s, asked %s (the host sorts its objects, and Sextile reads rows by their order)", i+1, printed.Name, object.Name)
		}
		rows[i].object = object
	}
	return rows, nil
}

// noDataObjects is every object Astrolog printed with the no-data sentinel, in
// the order it printed them: what lets the UI say which objects were left out
// instead of leaving the operator to notice a row that never appeared. Nil
// for an output that is not a positions chart of the objects asked.
func noDataObjects(stdout string, asked []int, reg aspect.Registry) []aspect.Object {
	rows, err := bodyRows(stdout, asked, reg)
	if err != nil {
		return nil
	}
	var out []aspect.Object
	for _, r := range rows {
		if isNoDataRow(r.fields) {
			out = append(out, r.object)
		}
	}
	return out
}

// parsePositions extracts body positions from astrolog's default chart output.
//
// A row at the no-data sentinel is DROPPED. It has an identity (bodyRows) but
// no position, because this Astrolog has no ephemeris file for it.
// noDataObjects names those so the perimeter can say so.
func parsePositions(stdout string, asked []int, reg aspect.Registry) ([]aspect.Position, error) {
	rows, err := bodyRows(stdout, asked, reg)
	if err != nil {
		return nil, err
	}
	var positions []aspect.Position
	for _, r := range rows {
		m := r.fields
		sign, ok := signAbbrev[m[3]]
		if !ok {
			continue
		}
		deg, _ := strconv.Atoi(m[2])
		min, _ := strconv.Atoi(m[4])
		latDeg, _ := strconv.Atoi(m[7])
		latMin, _ := strconv.Atoi(m[8])
		houseNum, _ := strconv.Atoi(m[9])
		veloc, _ := strconv.ParseFloat(m[11], 64)

		longitude := float64(int(sign-1))*30 + float64(deg) + float64(min)/60.0
		latitude := float64(latDeg) + float64(latMin)/60.0
		if m[6] == "-" {
			latitude = -latitude
		}
		var house aspect.House
		if houseNum >= 1 && houseNum <= 12 {
			house = aspect.House(houseNum)
		}
		// An object this Astrolog has no ephemeris file for comes back as the
		// no-data sentinel: 0Ari00, zero latitude, zero velocity, all three
		// exactly. Astrolog says so on stderr too, but names the FILE
		// ('s136199s.se1'), not the object, so the row itself is the only
		// thing that identifies which body is missing.
		//
		// It is DROPPED rather than shown. A row reading `Eris  Ari 0°00'` is
		// not a body Sextile could not name — it is a body with no position,
		// and an astrologer reads it as Eris at 0° Aries. The row is dropped;
		// noDataObjects collects the names so the perimeter can note it.
		if isNoDataRow(m) {
			continue
		}
		positions = append(positions, aspect.Position{
			Object:    r.object,
			Longitude: longitude,
			Latitude:  latitude,
			Speed:     veloc,
			House:     house,
		})
	}
	return positions, nil
}

// askedNumbers is the object numbers a call asked for, ascending and without
// repeats: the order Astrolog prints its rows in.
func askedNumbers(asked []int) []int {
	nums := append([]int(nil), asked...)
	sort.Ints(nums)
	return slices.Compact(nums)
}

func joinNumbers(nums []int) string {
	parts := make([]string, len(nums))
	for i, n := range nums {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, " ")
}

// houseCuspPat matches one house-cusp field from Astrolog's default chart.
// The cusps print in the right-hand column of the same body rows
// parsePositions already reads, so recovering the frame costs no extra
// invocation and no extra switch.
//
//	House cusp  1: 22Leo22
//
// Capture groups: house number (1..12), degree, sign abbreviation, minute.
var houseCuspPat = regexp.MustCompile(`House cusp\s+(\d+):\s+(\d+)([A-Z][a-z]{2})(\d+)`)

// reColumnHouses is the "<Name> Houses" label that ends the positions chart's
// column-header row. The row is matched from its own first column, `Body`: the
// chart's name and place print on the two lines above it, and a label reading
// `Veloc. Campanus Houses` must not be taken for the house system
// (the specification C3, N17, N22).
var reColumnHouses = regexp.MustCompile(`(?m)^\s*Body\s+Locat\..*?Veloc\.\s+(\S.*?) Houses\s*$`)

// parseHousesUsed returns the house system Astrolog reports it USED for a
// positions chart (its own header, not a latitude test), or "" if absent.
func parseHousesUsed(stdout string) string {
	m := reColumnHouses.FindStringSubmatch(astrologstyle.StripSGR(stdout))
	if m == nil {
		return ""
	}
	return m[1]
}

// parseCusps extracts the twelve house cusp longitudes — the chart's house
// frame — from the same stdout parsePositions reads.
//
// The frame is what makes a house number a claim about a particular chart,
// and it is what lets one chart's body be located in another chart's houses.
// Astrolog has always printed it; the per-body house was parsed and the cusps
// that produced it discarded.
//
// Returns the zero Cusps when fewer than twelve are found. A partial frame is
// refused whole: it would place some bodies plausibly and others wrongly, with
// nothing on screen to say which.
func parseCusps(stdout string) aspect.Cusps {
	stdout = astrologstyle.StripSGR(stdout)
	var cusps aspect.Cusps
	var seen [12]bool
	for _, m := range houseCuspPat.FindAllStringSubmatch(stdout, -1) {
		num, _ := strconv.Atoi(m[1])
		if num < 1 || num > 12 {
			continue
		}
		sign, ok := signAbbrev[m[3]]
		if !ok {
			continue
		}
		deg, _ := strconv.Atoi(m[2])
		min, _ := strconv.Atoi(m[4])
		seen[num-1] = true
		cusps[num-1] = float64(int(sign-1))*30 + float64(deg) + float64(min)/60.0
	}
	if slices.Contains(seen[:], false) {
		return aspect.Cusps{}
	}
	return cusps
}

// parseAspects extracts aspects from astrolog's -aa output. Lines that do
// not match are skipped; a line whose aspect the registry does not hold
// refuses the whole list. Each side is kept with its Object. Each aspect is canonicalised through
// aspect.NewObjectAspect so that (Mars, Venus, Con) and (Venus, Mars, Con)
// collapse to a single record. Applying is Astrolog's `a` marker;
// a plain -a list (+/- orbs) parses with Applying false throughout.
func parseAspects(stdout string, reg aspect.Registry, aspects aspect.AspectRegistry) ([]aspect.Aspect, error) {
	if text := aspects.Refusal(); text != "" {
		return nil, &AspectsRefusedError{Text: text}
	}
	var out []aspect.Aspect
	stdout = astrologstyle.StripSGR(stdout)
	for _, line := range strings.Split(stdout, "\n") {
		m := aspectLinePat.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		objA := resolveSide(reg, m[1], leftNameWidth)
		objB := resolveSide(reg, m[5], rightNameWidth)
		kind, err := readAspectKind(aspects, m[3])
		if err != nil {
			return nil, err
		}
		orbDeg, _ := strconv.Atoi(m[7])
		orbMin, _ := strconv.Atoi(m[8])
		orb := aspect.Orb(float64(orbDeg) + float64(orbMin)/60.0)
		power, _ := strconv.ParseFloat(m[9], 64)
		a := aspect.NewObjectAspect(objA, objB, kind, orb)
		a.Power = power
		a.Applying = m[6] == applyingMarker
		out = append(out, a)
	}
	return out, nil
}
