package astrolog

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cruiserxyz/sextile/internal/astrologstyle"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// The timeline is Astrolog's own dated-event searches read as one list:
// `-t` transits to a natal chart, `-d` the sky's own events a day at a time
// (skySegment), `-tr` returns (the specification). This file is the ONE seam all three are
// read through (D10), so the reading-contract migration (direction.md M1)
// replaces one function body and no caller.
//
// Astrolog computes every row; this file only reads when each row happened
// and keeps the row's text byte-for-byte (D9). It never rewrites a printed
// time — not even to correct a zone. See § The DST workaround in the spec for
// why a month may take more than one invocation per search.

// TimelineSource names which of the three searches emitted a row. The order
// of the constants is the tie-break order for rows that share an instant
// (C8): transit, then sky, then return.
type TimelineSource uint8

const (
	TimelineTransit TimelineSource = iota + 1 // `-t`, needs a natal chart
	TimelineSky                               // `-d` per day, needs none
	TimelineReturn                            // `-tr`, needs a natal chart
)

func (s TimelineSource) String() string {
	switch s {
	case TimelineTransit:
		return "transit"
	case TimelineSky:
		return "sky"
	case TimelineReturn:
		return "return"
	}
	return "unknown"
}

// Switch is Astrolog's own switch for the search: `-t`, `-d` or `-tr`. It is
// the name a failed search is reported under, spelled here so no caller
// outside this package writes an Astrolog switch.
func (s TimelineSource) Switch() string {
	switch s {
	case TimelineTransit:
		return "-t"
	case TimelineSky:
		return "-d"
	case TimelineReturn:
		return "-tr"
	}
	return s.String()
}

// TimelineRow is one dated event: the absolute instant Astrolog's printed
// local time denotes, and Astrolog's line exactly as printed. ParseTimeline
// fills only those two; ComputeTimeline adds which search emitted the row
// and the command that emitted it (gate 12: every displayed row traces to
// the argv that produced it).
type TimelineRow struct {
	Instant time.Time
	Line    string
	Source  TimelineSource
	Command string

	// The columns of Line, cut from the regex groups that already matched it
	// (never re-read from Line by a caller). Weekday is empty on a transit
	// row. Date and Time are Astrolog's own text ("10/ 1/2026", "9:25am").
	// Body is the first body's name; Rest is everything after it, exactly as
	// Astrolog wrote it. Together with the spaces between them they are Line.
	Weekday string
	Date    string
	Time    string
	Transit bool
	Body    string
	Rest    string
	// Julian is the branch Astrolog's reader took for the printed date: it
	// names a day before 15 Oct 1582 (the specification C7).
	Julian bool

	// What the row is and the words of its Rest, cut from the same match
	// (the specification rule 1). Aspect is Astrolog's
	// abbreviation ("Con", "Sex", "Squ"), Other the second body's name, for an
	// aspect row; Sign and Direction ("-->" or "<--") for an ingress; Station
	// ("S/R" or "S/D") for a station. Empty where the kind has none.
	Kind      TimelineKind
	Aspect    string
	Other     string
	Sign      string
	Direction string
	Station   string

	// The aspect resolved through the aspect registry, here because the ui may
	// not import this package (the specification rule 2). Resolved says every
	// name the kind needs resolved: an aspect row's two objects and its aspect,
	// an ingress or station's object. A name with no entry leaves it false, and
	// the row is unmarkable. An aspect the registry does not hold is not a row
	// at all: the list is refused.
	AspectID aspect.AspectKind
	Resolved bool

	// Object and OtherObject are Astrolog's objects for the two names, from
	// the registry the search carried (ByCut at the seven and ten cells the
	// columns are). Zero for a name the registry could not resolve, or that
	// the kind does not have.
	Object      aspect.Object
	OtherObject aspect.Object

	// The marks after the event, cut from the same match. Labels are
	// Astrolog's labels in order, without their parentheses ("Full Moon",
	// "Total Occultation", "Lunar Return"); Phase is the Sun-Moon phase one of
	// them names. Void says the row ends with the `(v/c H:MM)` mark, VoidFor
	// is its hours and minutes (Astrolog cuts them from seconds, so they are
	// not the printed end minus the printed start), and Bare is Line without
	// that mark.
	Labels  []string
	Phase   MoonPhaseKind
	Void    bool
	VoidFor time.Duration
	Bare    string
}

// MoonPhaseKind is the Sun-Moon phase a row's label names.
type MoonPhaseKind uint8

const (
	PhaseNone MoonPhaseKind = iota
	PhaseNew                // (New Moon)
	PhaseHalf               // (Half Moon)
	PhaseFull               // (Full Moon)
)

// phaseOfLabel is the phase a label names, PhaseNone for any other label.
func phaseOfLabel(label string) MoonPhaseKind {
	switch label {
	case "New Moon":
		return PhaseNew
	case "Half Moon":
		return PhaseHalf
	case "Full Moon":
		return PhaseFull
	}
	return PhaseNone
}

// TimelineKind says which of the three things a timeline row can be it is.
// The zero value is none: a row built by hand, or read from no grammar.
type TimelineKind int

const (
	TimelineKindNone TimelineKind = iota
	TimelineKindAspect
	TimelineKindIngress
	TimelineKindStation
	// TimelineKindHouse is a body entering a house of the birth chart, which a
	// transit search lists when the chart asks for 3D houses (`=c3`).
	TimelineKindHouse
)

// The two line grammars, anchored at BOTH ends: a line is a dated event only
// if the whole of it has one of the shapes Astrolog was measured to print
// (spec § What the three grammars look like; census of 2026: every -dy row
// and every -t/-tr row of twelve months). A prefix match would accept a line
// cut short or reshaped by a format change, which is the change D10 exists to
// make loud.
const (
	// tlName is any registry name as Astrolog prints it: the 134 names of
	// testdata/ho-all.txt are letters, digits, dots and single spaces
	// (`11th Cusp`, `Zeta Retic.`, `Rigil Kent.`), so a word may start with a
	// digit and carry digits.
	tlName = `[A-Za-z0-9][A-Za-z0-9.]*(?: [A-Za-z0-9][A-Za-z0-9.]*)*`
	tlBody = `(?P<body>` + tlName + `)`
	// tlBodyOther is the same shape without a capture: only the FIRST body
	// is a column.
	tlBodyOther = tlName
	tlSign      = `(?:\([A-Z][a-z]{2}\)|\[[A-Z][a-z]{2}\]|<[A-Z][a-z]{2}>)`
	// tlAsp is the aspect letters, the one grammar (astrologstyle.AspectLetters).
	tlAsp   = astrologstyle.AspectLetters
	tlLabel = `\([A-Z][A-Za-z ]*\)`
	// (v/c HH:MM) marks the Moon's last major aspect in its sign: HH:MM is how
	// long it stays void of course, the hours and minutes until the next Moon
	// ingress (checked against the October 2026 rows). It is a duration, not a
	// clock time, only ever the LAST thing on a line, and the event's own time
	// is read from its fixed place after the date, never from here.
	// The void over the calendar's reform has three digits of hours (cutMarks).
	tlVoid = `\(v/c (?P<voidh>[0-9]{1,3}):(?P<voidm>[0-9]{2})\)`
	// tlLabels is the run of labels, one group: the parser cuts it into its
	// labels (labelWord).
	tlLabels = `(?P<labels>(?: ` + tlLabel + `)*)`
	tlTail   = tlLabels + `(?P<void> ` + tlVoid + `)?`
)

// VoidMark is the void-of-course mark's word as Astrolog prints it, for a
// label that names it; the mark itself is read only here.
const VoidMark = "v/c"

// reformDropped is the hours of the ten dates between 4 and 15 October 1582.
const reformDropped = 240

// labelWord is one label of a matched label run, its words without the
// parentheses.
var labelWord = regexp.MustCompile(`\(([A-Z][A-Za-z ]*)\)`)

// tlDate is the date and time columns in the form the held clock preference
// pins (the specification C3). Astrolog prints exactly one of four forms
// for a given pair of pins, so the grammar is the preference's and no other:
// a row in another form is refused, never guessed (` 1-10-2026` read
// month-first is 10 January).
//
//	24h month-first  10/ 1/2026  0:40        12h month-first  10/ 1/2026 12:40am
//	24h day-first     1-10-2026  0:40        12h day-first     1-10-2026 12:40am
func tlDate(c Clock) string {
	// Astrolog prints the month and the day space-padded to two cells and the
	// year to four, with a minus sign for a year before 1 (year 0 is 1 BC):
	// ` 3/ 1/   5`, ` 3/ 1/-100`, `1- 3-1500`.
	date := `(?P<date>(?P<mo>[0-9]{1,2})/ *(?P<day>[0-9]{1,2})/ *(?P<year>-?[0-9]{1,5}))`
	if c.Dates == DayFirst {
		date = `(?P<date>(?P<day>[0-9]{1,2})- *(?P<mo>[0-9]{1,2})- *(?P<year>-?[0-9]{1,5}))`
	}
	clock := `(?P<time>(?P<hour>[0-9]{1,2}):(?P<min>[0-9]{2}))`
	if c.Hours == Hours12 {
		clock = `(?P<time>(?P<hour>[0-9]{1,2}):(?P<min>[0-9]{2})(?P<ampm>am|pm))`
	}
	return date + ` +` + clock
}

// timelineGrammar is the pair of line grammars for a clock, anchored at BOTH
// ends. The sky grammar (-d, -dY) is a weekday, the date and time, then an aspect
// between two bodies, a sign ingress (--> forward, <-- by retrograde) or a
// station (S/R, S/D), then optional labels and void. The transit grammar
// (-t/-tr) is the date and time, Astrolog's `trans` and `natal` markers around
// an aspect, then an optional label such as (Solar Return); or, for a chart
// with 3D houses, the house of the birth chart a body enters.
func timelineGrammar(c Clock) (sky, transit *regexp.Regexp) {
	grammarMu.Lock()
	defer grammarMu.Unlock()
	if g, ok := grammars[c]; ok {
		return g[0], g[1]
	}
	d := tlDate(c)
	sky = regexp.MustCompile(`^(?P<wd>Sun|Mon|Tue|Wed|Thu|Fri|Sat) +` + d + ` +` +
		tlBody + `(?P<rest> ` + tlSign + ` (?:(?P<asp>` + tlAsp + `) ` + tlSign + ` (?P<other>` + tlBodyOther + `)|(?P<dir>-->|<--) (?P<ingress>[A-Z][a-z]+)|(?P<station>S/[RD]))` + tlTail + `)$`)
	transit = regexp.MustCompile(`^ *` + d + ` trans +` +
		tlBody + `(?P<rest> ` + tlSign + ` (?:(?P<asp>` + tlAsp + `) natal ` + tlSign + ` (?P<other>` + tlBodyOther + `)` + tlLabels + `|(?P<dir>-->|<--) natal (?P<house>[0-9]{1,2}(?:st|nd|rd|th) 3D House)))$`)
	grammars[c] = [2]*regexp.Regexp{sky, transit}
	return sky, transit
}

var (
	grammarMu sync.Mutex
	grammars  = map[Clock][2]*regexp.Regexp{}
)

// The two lines Astrolog prints when a search has no events at all: `-t`/`-tr`
// print the first, `-d` and `-dm` the second (one Astrolog function prints both). A band that hides every body a month
// would have named (the operator unticked the only body with events, or chose
// none) makes this the ordinary result, not a format change, so they read as
// an empty list. Measured on 8.00, 2026-10-03: `-dm -R0` and `-t 10 2026 -R0`.
const (
	noTransitsFound  = "No transits found."
	noSkyEventsFound = "No transit events found."
)

// ParseTimeline reads the output of one `-t`, `-d`, `-dY` or `-tr` search whose
// times are expressed in zone, and returns each dated event line's instant
// and the line byte-identically (C1). The same output under a different zone
// resolves to different instants (C1a): the zone is the reader's to supply,
// because the text carries only a local clock.
//
// It recognises and drops exactly these non-event lines: blank, a chart header
// beginning `Astrolog ` with every line after it up to the blank line (a
// titled chart's date line, `Thu Dec 27, 1571 2:37pm (ST Zone LMT) …`, or an
// untitled chart's place line, `Bassum, Germany   8:43E 52:51N`), a search
// header beginning `Transits during ` (C4),
// and the two "no events" notices above. Every other line must be a dated event, or the
// whole parse fails naming it and returns no rows (C2) — including a line
// that looks dated but whose date or time cannot be read (C55). A format
// change is meant to be loud here rather than to lose a row silently.
func ParseTimeline(out string, clock Clock, zone *time.Location, reg aspect.Registry, aspects aspect.AspectRegistry) ([]TimelineRow, error) {
	if zone == nil {
		return nil, fmt.Errorf("astrolog: ParseTimeline: no zone to read the printed times in")
	}
	if text := aspects.Refusal(); text != "" {
		return nil, &AspectsRefusedError{Text: text}
	}
	var rows []TimelineRow
	// inHeader: a chart header runs from its `Astrolog ` line to the first blank
	// line. Its second line is the date of a titled chart, or the place of an
	// untitled one; neither is an event.
	inHeader := false
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "Astrolog ") {
			inHeader = true
		}
		if strings.TrimSpace(line) == "" {
			inHeader = false
		}
		if strings.TrimSpace(line) == "" ||
			inHeader ||
			strings.HasPrefix(line, "Transits during ") ||
			line == noTransitsFound || line == noSkyEventsFound {
			continue
		}
		row, err := timelineRow(line, clock, zone, reg, aspects)
		if err != nil {
			return nil, &TimelineLineError{Line: line, Reason: err.Error()}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// TimelineLineError is ParseTimeline's refusal: the line it could not read,
// and why. It is typed so the perimeter can name the line to the operator
// (C41) instead of reducing it to a generic failure.
type TimelineLineError struct {
	Line   string
	Reason string
}

func (e *TimelineLineError) Error() string {
	return fmt.Sprintf("astrolog: ParseTimeline: %s: %q", e.Reason, e.Line)
}

// timelineRow reads one event line: its instant (date and clock time in
// zone) and its columns, cut from the groups of the grammar that matched.
func timelineRow(line string, clock Clock, zone *time.Location, reg aspect.Registry, aspects aspect.AspectRegistry) (TimelineRow, error) {
	var re *regexp.Regexp
	var m []string
	transit := false
	skyLine, transitLine := timelineGrammar(clock)
	if m = skyLine.FindStringSubmatch(line); m != nil {
		re = skyLine
	} else if m = transitLine.FindStringSubmatch(line); m != nil {
		re, transit = transitLine, true
	} else {
		return TimelineRow{}, fmt.Errorf("not a dated event line")
	}
	g := func(name string) string {
		if i := re.SubexpIndex(name); i >= 0 {
			return m[i]
		}
		return ""
	}
	weekday := ""
	if !transit {
		weekday = g("wd")
	}
	ampm := ""
	if clock.Hours == Hours12 {
		ampm = g("ampm")
	}
	parsed, err := timelineInstant(weekday, []string{g("mo"), g("day"), g("year"), g("hour"), g("min"), ampm}, zone)
	if err != nil {
		return TimelineRow{}, err
	}
	row := TimelineRow{Instant: parsed.Instant, Line: line, Weekday: weekday, Date: g("date"), Time: g("time"),
		Transit: transit, Body: g("body"), Rest: g("rest"), Julian: parsed.Julian}
	if house := g("house"); house != "" {
		row.Object, row.Resolved = reg.ByCut(row.Body, leftNameWidth)
		row.Kind, row.Direction, row.Other, row.Bare = TimelineKindHouse, g("dir"), house, line
		return row, nil
	}
	if err := row.cutKind(reg, aspects, g("asp"), g("other"), g("dir"), g("ingress"), g("station")); err != nil {
		return TimelineRow{}, err
	}
	if err := row.cutMarks(g("labels"), g("void"), g("voidh"), g("voidm")); err != nil {
		return TimelineRow{}, err
	}
	return row, nil
}

// cutMarks fills the mark fields from the groups of the match: the label run
// cut into its labels, the phase one of them names, and the void mark with its
// hours and minutes.
func (r *TimelineRow) cutMarks(labels, void, hours, minutes string) error {
	for _, m := range labelWord.FindAllStringSubmatch(labels, -1) {
		r.Labels = append(r.Labels, m[1])
		if p := phaseOfLabel(m[1]); p != PhaseNone {
			r.Phase = p
		}
	}
	r.Bare = strings.TrimSuffix(r.Line, void)
	if void == "" {
		return nil
	}
	h, herr := strconv.Atoi(hours)
	m, merr := strconv.Atoi(minutes)
	if herr != nil || merr != nil || m > 59 {
		return fmt.Errorf("unreadable void mark %q", void)
	}
	// Astrolog counts the ten dates the reform of October 1582 dropped in the
	// length of the void that runs over them: they are taken off, in the row's
	// words too. No void lasts four days.
	if h >= 100 {
		reform := time.Date(1582, time.October, 15, 0, 0, 0, 0, r.Instant.Location())
		if h -= reformDropped; h < 0 || h >= 100 || !r.Julian || reform.Sub(r.Instant) > 100*time.Hour {
			return fmt.Errorf("unreadable void mark %q", void)
		}
		mark := fmt.Sprintf(" (%s %d:%s)", VoidMark, h, minutes)
		r.Line, r.Rest = r.Bare+mark, strings.TrimSuffix(r.Rest, void)+mark
	}
	r.Void, r.VoidFor = true, time.Duration(h)*time.Hour+time.Duration(m)*time.Minute
	return nil
}

// unmarked is the row without its void mark.
func (r TimelineRow) unmarked() TimelineRow {
	r.Rest = strings.TrimSuffix(r.Rest, strings.TrimPrefix(r.Line, r.Bare))
	r.Line, r.Void, r.VoidFor = r.Bare, false, 0
	return r
}

// cutKind fills the kind columns from the groups of the match and resolves the
// names through the registry the search carried (rule 2 of the
// specification). Only the groups that matched are set.
func (r *TimelineRow) cutKind(reg aspect.Registry, aspects aspect.AspectRegistry, asp, other, dir, ingress, station string) error {
	object, bodyOK := reg.ByCut(r.Body, leftNameWidth)
	r.Object = object
	switch {
	case asp != "":
		r.Kind, r.Aspect, r.Other = TimelineKindAspect, asp, other
		second, otherOK := reg.ByCut(other, rightNameWidth)
		kind, err := readAspectKind(aspects, asp)
		if err != nil {
			return err
		}
		r.OtherObject, r.AspectID = second, kind
		r.Resolved = bodyOK && otherOK
	case dir != "":
		r.Kind, r.Direction, r.Sign = TimelineKindIngress, dir, ingress
		r.Resolved = bodyOK
	case station != "":
		r.Kind, r.Station = TimelineKindStation, station
		r.Resolved = bodyOK
	}
	return nil
}

// timelineInstant reads one event's date and clock time in zone, in Astrolog's
// calendar (AstrologCalendar.ParseIn): a date before 15 Oct 1582 is a Julian
// date, 29 February 1500 is a real day, and a month, day, hour or minute that is
// not one is refused, never normalised into another date.
func timelineInstant(weekday string, fields []string, zone *time.Location) (Parsed, error) {
	n := make([]int, 5)
	for i := range n {
		v, err := strconv.Atoi(fields[i])
		if err != nil {
			return Parsed{}, fmt.Errorf("unreadable number %q", fields[i])
		}
		n[i] = v
	}
	month, day, year, hour, minute := n[0], n[1], n[2], n[3], n[4]
	if fields[5] == "" {
		// 24-hour form: 0:00 to 23:59.
		if hour > 23 || minute > 59 {
			return Parsed{}, fmt.Errorf("impossible clock time %d:%02d", hour, minute)
		}
	} else {
		if hour < 1 || hour > 12 || minute > 59 {
			return Parsed{}, fmt.Errorf("impossible clock time %d:%02d%s", hour, minute, fields[5])
		}
		hour %= 12
		if fields[5] == "pm" {
			hour += 12
		}
	}
	p, err := AstrologCalendar{}.ParseIn(Fields{Year: year, Month: month, Day: day, Hour: hour, Minute: minute}, zone)
	if err != nil {
		return Parsed{}, err
	}
	if weekday != "" && p.Weekday.String()[:3] != weekday {
		return Parsed{}, fmt.Errorf("weekday %s does not match the date %d/%d/%d", weekday, month, day, year)
	}
	return p, nil
}

// TimelineSegment is one offset segment (C45): a maximal half-open instant
// interval [Start, End) over which the floating zone holds a single UTC
// offset, intersected with the month. Offset is seconds east of UTC.
//
// Segments exist ONLY to work around an Astrolog defect: its searches apply
// one fixed offset to every day of the span (charts3.cpp passes the constant
// Dst/Zon into each day's conversion), so no single `-z` can print a DST
// transition month correctly. Reported upstream.
// When that is fixed, segments, TimelineSegments and their tests go in one
// change and each search returns to one call per month (spec § The DST
// workaround — temporary, and why it is here).
type TimelineSegment struct {
	Start, End time.Time
	Offset     int
}

// TimelineSegments divides the month of the given year, in zone, into offset
// segments. The month is Astrolog's: it starts on the first of the month in the
// calendar Astrolog names it in (AstrologCalendar.MonthBounds), so a month before
// the Gregorian reform is bounded by its Julian days. Boundaries are INSTANTS,
// never dates: Amsterdam's 2026 fall-back is at 03:00 local on 25 October, inside
// a date, and a date-grained split has no correct place for that day. A month
// with no transition is one segment. A month that does not exist has none.
func TimelineSegments(year int, month time.Month, zone *time.Location) []TimelineSegment {
	segs, _ := timelineSegments(year, month, zone)
	return segs
}

func timelineSegments(year int, month time.Month, zone *time.Location) ([]TimelineSegment, error) {
	start, end, err := AstrologCalendar{}.MonthBounds(year, month, zone)
	if err != nil {
		return nil, fmt.Errorf("astrolog: timeline: %w", err)
	}
	if err := refuseBeforeJD0(start.Unix()); err != nil {
		return nil, fmt.Errorf("astrolog: timeline: %d-%02d: %w", year, int(month), err)
	}
	var segs []TimelineSegment
	for cur := start; cur.Before(end); {
		_, offset := cur.Zone()
		segEnd := end
		// Past the zone file's table Go counts every year as 365 days: on 31
		// December of a leap year the end it gives is behind, and the offset
		// holds to the year's end.
		if _, zoneEnd := cur.ZoneBounds(); zoneEnd.After(cur) && !zoneEnd.IsZero() && zoneEnd.Before(end) {
			segEnd = zoneEnd
		}
		// A zone change that keeps the offset (an abbreviation change) is
		// not a boundary: segments are maximal.
		if n := len(segs); n > 0 && segs[n-1].Offset == offset {
			segs[n-1].End = segEnd
		} else {
			segs = append(segs, TimelineSegment{Start: cur, End: segEnd, Offset: offset})
		}
		cur = segEnd
	}
	return segs, nil
}

// TimelineNatal is the anchored chart as a search's natal input: an absolute
// moment and a place. It carries no zone, because the moment is an instant —
// it is entered in UT, so the floating zone the search reports in can never
// move it (C6).
//
// Objects is the object policy of the searches run against this chart: the
// slot's own lens with its own marks (Only), so each natal of a comparing
// timeline narrows its own side (TimelineRequest.Objects is the sky search's).
type TimelineNatal struct {
	When     time.Time
	Lon, Lat float64
	Objects  recipe.ObjectPolicy
	// Record is the chart file's text for a natal cast from its file: the
	// search reads it (`-i`), so the natal is the file's exactly. Empty for a
	// natal with no file behind it, which goes as `-qj` and `-zl`.
	Record string
}

// TimelineRequest is everything the searches depend on: the floating slot's
// month and IANA zone, the anchored chart when there is one, and the lens's
// object and aspect policy — so the choosers reach every search the way they
// reach the chart (the specification).
//
// Defaults are the two object sets Astrolog lists unfiltered, as read from the
// binary (ReadDefaultSets): the timeline's body band is compared against them
// and the transiting side keeps the binary's own exclusions (timelineBand).
//
// Objects is the object policy of the sky search; a natal search takes
// Natal.Objects.
type TimelineRequest struct {
	Year  int
	Month time.Month
	Zone  *time.Location
	Natal *TimelineNatal

	// Houses and Zodiac are the lens's reference frame; TimelineCall pins them
	// with the same band every chart call carries (the specification C5).
	// The zero values are Placidus and Tropical.
	Houses recipe.HouseSystem
	Zodiac recipe.Zodiac

	// Clock is how the searches print their times and the parser reads them:
	// part of the question, so a request made with another clock is another
	// request.
	Clock Clock

	Objects  recipe.ObjectPolicy
	Aspects  recipe.AspectPolicy
	Defaults DefaultSets
	// Registry is the binary's object list, handed to the call for its parser.
	Registry aspect.Registry
	// AspectRegistry is the binary's aspect list, handed to the call the same
	// way. The Timeline does not go through ChartSpec, so it carries its own.
	AspectRegistry aspect.AspectRegistry

	// Voids answers the void search the sky rows' marks come from, the
	// month's at the segment's offset; a sky without one is refused. The
	// screen hands the void's owner (question).
	Voids VoidSource

	// Moon makes this the Moon list: the sky's day searches carry the Moon
	// event filter, and the transiting side of a transit search is the Moon
	// alone. The Moon is the registry's own entry named "Moon".
	Moon bool

	// LeftOut, when set, collects what the searches left out because the
	// ephemeris does not reach the date (see LeftOut).
	LeftOut *LeftOut
}

// moonNumber is the registry number of the Moon a Moon-list request names, or 0
// for a request that is not the Moon list. A registry without a Moon fails with
// ErrVoidRegistry.
func (req TimelineRequest) moonNumber() (int, error) {
	if !req.Moon {
		return 0, nil
	}
	moon, ok := req.Registry.ByName("Moon")
	if !ok {
		return 0, ErrVoidRegistry
	}
	return moon.Number, nil
}

// TimelineCall is one search as a body call: the argv and the chooser band the
// compiler issued for it.
//
// ORDER IS THE CONTRACT (C6, spec § The zone hazard): `-z` comes FIRST, so it
// sets the default zone the search reports in, and the natal `-qj` that
// follows resets the zone to UT and is not moved by it. Put `-z` after `-qj`
// and Astrolog rewrites the natal chart into the floating zone.
// The frame band, then the chooser band, follow the mode switch's month and year.
//
// Sextile's anchored chart is an instant, not a local time with a zone, so
// the natal is entered as `-qj <jd> -zl <lon> <lat>` — its UT moment, the very
// Julian Day every other call for the slot sends, never calendar fields built in
// Go (the specification C1). The spec's measurements used `-qa <local time>
// <zone>`; the UT form was measured to emit byte-identical rows (2026-09-30).
//
// The sky's call is Astrolog's day search for the local day seg starts in, at
// seg's offset, in Astrolog's own calendar (Julian before its reform).
func TimelineCall(src TimelineSource, seg TimelineSegment, req TimelineRequest) (BodyCall, error) {
	return timelineCall(src, seg, req, false)
}

// timelineCall is TimelineCall, or, for a transit or return search with oneDay,
// Astrolog's search (`-td`, `-trd`) of the local day seg starts in alone.
func timelineCall(src TimelineSource, seg TimelineSegment, req TimelineRequest, oneDay bool) (BodyCall, error) {
	if req.Month < time.January || req.Month > time.December {
		return BodyCall{}, fmt.Errorf("astrolog: TimelineArgv: month %d out of range", int(req.Month))
	}
	if _, err := timelineSegments(req.Year, req.Month, time.UTC); err != nil {
		return BodyCall{}, err
	}
	zone := []string{"-z", formatSearchZone(seg.Offset)}
	month, year := strconv.Itoa(int(req.Month)), strconv.Itoa(req.Year)
	var argv []string
	switch src {
	case TimelineSky:
		y, m, d := AstrologCalendar{}.DateOf(seg.Start, seg.Offset)
		argv = append(zone, "-qd", strconv.Itoa(int(m)), strconv.Itoa(d), strconv.Itoa(y), "-d")
	case TimelineTransit, TimelineReturn:
		if req.Natal == nil {
			return BodyCall{}, fmt.Errorf("astrolog: TimelineArgv: the %s search needs a natal chart", src)
		}
		// The same second and the same Julian Day every other call for this slot
		// names (momentArg): the moment is never built from Go's calendar
		// fields, which would drift before the Gregorian reform.
		natalJD, err := momentArg(SlotJD(req.Natal.When))
		if err != nil {
			return BodyCall{}, fmt.Errorf("astrolog: TimelineArgv: %w", err)
		}
		mode := "-t"
		if src == TimelineReturn {
			mode = "-tr"
		}
		if req.Natal.Record != "" {
			// The natal's own record (InlineRecord), AFTER `-z`: the zone the
			// rows print in is the floating one, and the natal keeps its own
			// (measured: the record before `-z` re-zones the natal's clock and
			// moves its moment).
			argv = append(zone, InlineRecord(req.Natal.Record)...)
		} else {
			argv = append(zone, "-qj", natalJD, "-zl", formatLon(req.Natal.Lon), formatLat(req.Natal.Lat))
		}
		if oneDay {
			y, m, d := AstrologCalendar{}.DateOf(seg.Start, seg.Offset)
			argv = append(argv, mode+"d", strconv.Itoa(int(m)), strconv.Itoa(d), strconv.Itoa(y))
		} else {
			argv = append(argv, mode, month, year)
		}
	default:
		return BodyCall{}, fmt.Errorf("astrolog: TimelineArgv: unknown source %d", int(src))
	}
	// The frame band follows the mode switch and its month and year, before the
	// chooser band, and is the very band chart calls carry (frameBand). Without
	// it a host astrolog.as with `=s` searches the sidereal sky while the list
	// is labelled by a tropical lens (the specification C5).
	frame, err := frameBand(req.Houses, req.Zodiac)
	if err != nil {
		return BodyCall{}, err
	}
	argv = append(argv, frame...)
	argv = append(argv, reformPin...)
	argv = append(argv, req.Clock.Pins()...)
	objects, transitMarks := req.Objects, recipe.ObjectSet(nil)
	if src != TimelineSky {
		// The natal side takes the chart's policy and marks; the transiting
		// side the now slot's marks, which the sky search's policy carries. A
		// mark on a body that policy leaves out is no mark.
		objects, transitMarks = req.Natal.Objects, maps.Clone(req.Objects.Only)
		listed := deltaSet(req.Objects, Availability{Default: req.Defaults.Main})
		maps.DeleteFunc(transitMarks, func(n int, _ bool) bool { return !listed[n] })
	}
	moon, err := req.moonNumber()
	if err != nil {
		return BodyCall{}, err
	}
	band, err := timelineBand(src, objects, transitMarks, req.Aspects, req.Defaults, moon)
	if err != nil {
		return BodyCall{}, err
	}
	if src == TimelineSky && moon != 0 {
		band = newBand(band.tokens, moonEventFilter(moon))
	}
	call := newBodyCall(append(argv, band.tokens...), band).asSearch()
	call.Registry, call.Aspects, call.Objects = req.Registry, req.AspectRegistry, bandObjects(band, req.Defaults)
	call.Clock = req.Clock
	if src != TimelineSky {
		call.sides = sidesOfBand(band, req.Defaults, src == TimelineTransit)
		call.Objects = call.sides.objects()
	}
	if req.LeftOut != nil {
		call = call.reportingLeftOut(&req.LeftOut.Bodies).reportingLeftOutLines(&req.LeftOut.Lines)
	}
	return call, nil
}

// LeftOut is what a search leaves out: the objects whose ephemeris does not
// reach one of its dates, and Astrolog's own lines about them. A transit search
// leaves an object out of that date alone. It is for the large
// log only, never for a screen.
type LeftOut struct {
	Bodies []string
	Lines  []string
}

// bandObjects is the objects a band draws, ascending: the numbers of its
// show-lists, and Astrolog's default main set where the band lists none.
func bandObjects(b Band, d DefaultSets) []int {
	var nums []int
	listed, inList := false, false
	for _, t := range b.tokens {
		if t == flagMainShow || t == flagTransitShow {
			listed, inList = listed || t == flagMainShow, true
			continue
		}
		if n, err := strconv.Atoi(t); inList && err == nil {
			nums = append(nums, n)
			continue
		}
		inList = false
	}
	if !listed {
		nums = append(nums, d.Main...)
	}
	slices.Sort(nums)
	return slices.Compact(nums)
}

// formatSearchZone renders an offset (seconds east) as Astrolog's `-z` value,
// which counts hours WEST: `-z 2` prints `2W`, so UTC+2 is `-2`. Asserted,
// never inferred (spec § The zone hazard).
func formatSearchZone(offset int) string {
	west := -offset
	sign := ""
	if west < 0 {
		sign, west = "-", -west
	}
	h, m, s := west/3600, west%3600/60, west%60
	// Astrolog reads the sign from the HOURS field, so `-0:19:32` parses as
	// 0:19:32 WEST (measured 2026-10-03: `-z -0:19:32` lists the same times as
	// `-z 0:19:32W`). An east zone under one hour — Amsterdam Time, +0:19:32,
	// until 1940; most local mean times east of Greenwich — takes Astrolog's
	// explicit `E` suffix instead, which it honours.
	if sign == "-" && h == 0 {
		if s != 0 {
			return fmt.Sprintf("0:%02d:%02dE", m, s)
		}
		return fmt.Sprintf("0:%02dE", m)
	}
	switch {
	case s != 0:
		return fmt.Sprintf("%s%d:%02d:%02d", sign, h, m, s)
	case m != 0:
		return fmt.Sprintf("%s%d:%02d", sign, h, m)
	}
	return fmt.Sprintf("%s%d", sign, h)
}

// TimelineSearcher runs one search call and returns Astrolog's output and the
// command that ran (empty when no process started). RunTimelineSearch is the
// real one; lookup's tests inject canned output through the same shape. The
// call carries its band so the real searcher reaches Astrolog only as a body
// call.
type TimelineSearcher func(ctx context.Context, call BodyCall) (out, command string, err error)

// RunTimelineSearch spawns Astrolog for one search, as a body call.
func RunTimelineSearch(ctx context.Context, call BodyCall) (string, string, error) {
	if err := validateArgv(call.argv); err != nil {
		return "", "", err
	}
	out, command, err := spawn(ctx, call)
	if err != nil {
		return out, command, fmt.Errorf("astrolog: timeline search: %w (output: %.400s)", err, out)
	}
	return out, command, nil
}

// ComputeTimeline runs the given searches for the request's month — each
// once per offset segment (C24, C46), the sky a day at a time (skySegment) —
// and returns their rows in source order
// (the order of srcs), each source's rows in Astrolog's output order. It does
// not merge, sort or deduplicate: arranging the union is lookup's job.
//
// A row is kept iff the instant read from its printed time at its segment's
// offset falls inside that segment (C46). Each invocation returns the whole
// month at its own offset, so in a transition month every event comes back
// once per segment and exactly one copy resolves into its own segment —
// including both occurrences of the repeated hour of a fall-back.
//
// Every row carries the command of the invocation that emitted it (C5). The
// commands of every spawn that started are returned in spawn order, on the
// error path too. Any failed or unreadable search fails the whole timeline.
func ComputeTimeline(ctx context.Context, req TimelineRequest, srcs []TimelineSource, search TimelineSearcher) ([]TimelineRow, []string, error) {
	if req.Zone == nil {
		return nil, nil, fmt.Errorf("astrolog: ComputeTimeline: no floating zone")
	}
	if search == nil {
		search = RunTimelineSearch
	}
	segs, err := timelineSegments(req.Year, req.Month, req.Zone)
	if err != nil {
		return nil, nil, err
	}
	if err := requireReadableAspects(req.AspectRegistry); err != nil {
		return nil, nil, fmt.Errorf("astrolog: ComputeTimeline: %w", err)
	}
	var rows []TimelineRow
	var commands []string
	for _, src := range srcs {
		for _, seg := range segs {
			got, spawned, err := timelineSegment(ctx, req, src, seg, search)
			commands = append(commands, spawned...)
			if err != nil {
				return nil, commands, err
			}
			rows = append(rows, got...)
		}
	}
	return rows, commands, nil
}

// skyOverflowLine is the line Astrolog 8.00 can print in a month search (`-dm`,
// the void search's) that is a miscount, not a loss (the specification). It is printed
// inside the day loop, so event rows may follow it. A day search (`-d`) holds
// nothing back, so there it comes only with 300 rows on its day, past the bound
// below, and is refused.
const skyOverflowLine = "Too many transit events found."

// skyDayRowBound is the printed-date row count at which a sky output carrying
// skyOverflowLine is refused instead of read. It is a conservative refusal
// bound, not a claim that this many rows on one day imply loss.
//
// The proof, from charts3.cpp ChartInDaySearch in Astrolog 8.00, with hooks
// cleared as every Sextile call clears them: at each day's start B events are
// held back for the void-of-course mark, and that day collects at most 300-B.
// An event is lost only when one day finds 300-B or more. Mid-month, held
// events are flushed 75 at a time once more than 150 are held, so while every
// day finds fewer than 75 events, B never exceeds 150. Hence if no day has 75
// or more rows no day can have reached its limit, and the line, wherever it
// appears, is a false alarm: on the last day it adds the held events to the
// day's count and compares with a limit already reduced by them. If some day
// has 75 or more rows the month may really be cut short, so we refuse.
const skyDayRowBound = 75

// parseSearchOutput is ParseTimeline for one search call's output. Only the
// sky search, where the source is known, tolerates skyOverflowLine, and only
// when no printed date has skyDayRowBound or more rows (counted over this
// one invocation's raw rows, before the segment filter). Every other case is
// ParseTimeline's own refusal.
func parseSearchOutput(src TimelineSource, out string, clock Clock, zone *time.Location, reg aspect.Registry, aspects aspect.AspectRegistry) ([]TimelineRow, error) {
	rows, err := ParseTimeline(out, clock, zone, reg, aspects)
	var lineErr *TimelineLineError
	if err == nil || src != TimelineSky || !errors.As(err, &lineErr) || lineErr.Line != skyOverflowLine {
		return rows, err
	}
	var kept []string
	for _, line := range strings.Split(out, "\n") {
		if line != skyOverflowLine {
			kept = append(kept, line)
		}
	}
	stripped, serr := ParseTimeline(strings.Join(kept, "\n"), clock, zone, reg, aspects)
	if serr != nil {
		return nil, serr
	}
	perDate := map[string]int{}
	for _, row := range stripped {
		perDate[row.Date]++
		if perDate[row.Date] >= skyDayRowBound {
			return nil, err
		}
	}
	return stripped, nil
}

// timelineSegment is one source over one offset segment: one search call, or
// the sky's calls (skySegment), and the days of a body whose ephemeris begins
// or ends in the month (edgeSegment). It returns the rows that fall inside the
// segment, the commands of the spawns that started, and the error, if any.
func timelineSegment(ctx context.Context, req TimelineRequest, src TimelineSource, seg TimelineSegment, search TimelineSearcher) ([]TimelineRow, []string, error) {
	if src == TimelineSky {
		return skySegment(ctx, req, seg, search)
	}
	if req.Year == 1582 && req.Month == time.October {
		return reformSegment(ctx, req, src, seg, search)
	}
	// What this call leaves out is heard apart from the other calls': a body
	// it names may still be placed on some of its days (edgeSegment).
	into, left := req.LeftOut, LeftOut{}
	req.LeftOut = &left
	if into != nil {
		defer func() {
			into.Bodies, into.Lines = appendNew(into.Bodies, left.Bodies), appendNew(into.Lines, left.Lines)
		}()
	}
	call, err := TimelineCall(src, seg, req)
	if err != nil {
		return nil, nil, err
	}
	rows, command, err := searchCall(ctx, call, src, seg, search)
	commands := recordCommand(nil, command)
	if err != nil || len(left.Bodies) == 0 {
		return rows, commands, err
	}
	onDays, more, err := edgeSegment(ctx, req, src, seg, call, left.Bodies, search)
	commands = append(commands, more...)
	if err != nil {
		return nil, commands, err
	}
	rows = append(rows, onDays...)
	slices.SortStableFunc(rows, func(a, b TimelineRow) int { return a.Instant.Compare(b.Instant) })
	return rows, commands, nil
}

// reformSegment is the transits or returns of one offset segment of October
// 1582, searched by the day: Astrolog's month search steps through 31 dates and
// reads the ten the reform dropped, the 5th to the 14th, as the 15th to the
// 24th, so it lists their events twice and false ones where it turns back.
func reformSegment(ctx context.Context, req TimelineRequest, src TimelineSource, seg TimelineSegment, search TimelineSearcher) ([]TimelineRow, []string, error) {
	var rows []TimelineRow
	var commands []string
	for _, day := range skyDays(seg) {
		call, err := timelineCall(src, day, req, true)
		if err != nil {
			return nil, commands, err
		}
		got, command, err := searchCall(ctx, call, src, day, search)
		commands = recordCommand(commands, command)
		if err != nil {
			return nil, commands, err
		}
		rows = append(misdatedOut(rows, got, day), got...)
	}
	return rows, commands, nil
}

// misdatedOut is rows without those the search of day shows to be a day early:
// a day's search (`-td`, `-trd`) prints an event at the very midnight it ends
// at as 0:00 of its own date, and the next day's prints it again as its own.
func misdatedOut(rows, got []TimelineRow, day TimelineSegment) []TimelineRow {
	return slices.DeleteFunc(rows, func(r TimelineRow) bool {
		return r.Instant.Equal(day.Start.AddDate(0, 0, -1)) && slices.ContainsFunc(got, func(g TimelineRow) bool {
			return g.Instant.Equal(day.Start) && g.Object == r.Object && g.AspectID == r.AspectID && g.OtherObject == r.OtherObject
		})
	})
}

// skySegment is the sky over one offset segment: Astrolog's day search (`-d`)
// for each local day of it, because its month search drops events once a month
// averages more than 75 a day (Astrolog_8.0 NEXT.md BUG 8: the planets' moons
// alone make 95 to 129), and the void search (void.go, the month's Moon rows
// over few objects) for the void-of-course marks. A day search prints marks of
// its own, from the bodies chosen and only when the Moon changes sign that same
// day: none of them is kept. A day row the void search printed with a mark is
// that void row, its own command with it; the void search's other rows are not
// used. A void whose sign change falls in the next
// month has no mark in either search (Astrolog_8.0 NEXT.md BUG 9). The Moon
// event filter (`-~d`) is the one hook a call sets (hooks.go); ReadVoidSearch
// and the day rows below refuse output it did not apply to. Any failed call
// fails the segment, the void search included, but for one case: with
// expressions off, the sky without the Moon list goes on without the void's
// marks (below).
func skySegment(ctx context.Context, req TimelineRequest, seg TimelineSegment, search TimelineSearcher) ([]TimelineRow, []string, error) {
	var commands []string
	if req.Voids == nil {
		return nil, nil, errors.New("astrolog: Timeline: the sky has no void source")
	}
	var before Engine
	if req.Moon {
		before = EngineNow()
	}
	res, spawned, err := req.Voids(ctx, VoidRequest{Year: req.Year, Month: req.Month, Offset: seg.Offset, Houses: req.Houses, Zodiac: req.Zodiac, Clock: req.Clock, Registry: req.Registry, AspectRegistry: req.AspectRegistry, LeftOut: req.LeftOut})
	if spawned {
		commands = recordCommand(commands, res.Command)
	}
	if err != nil && (req.Moon || !errors.Is(err, ErrExpressionsOff)) {
		return nil, commands, err
	}
	if err != nil {
		res = VoidResult{}
	}
	// Without expressions the sky goes on without the void's marks: they mark
	// only Moon rows, which the sky without the Moon list leaves out but for
	// its phases; the Moon list itself is refused.
	moon, err := req.moonNumber()
	if err != nil {
		return nil, commands, err
	}
	// The Timeline's sky leaves the Moon's rows to the Moon list, except the
	// phases (a day search without the Moon filter prints them all).
	timelineMoon := 0
	if !req.Moon {
		if o, ok := req.Registry.ByName("Moon"); ok {
			timelineMoon = o.Number
		}
	}
	marked := map[string]TimelineRow{}
	for _, row := range res.Rows {
		if row.Void {
			marked[row.Bare] = row
		}
	}
	var rows []TimelineRow
	for _, day := range skyDays(seg) {
		call, err := TimelineCall(TimelineSky, day, req)
		if err != nil {
			return nil, commands, err
		}
		got, command, err := searchCall(ctx, call, TimelineSky, day, search)
		commands = recordCommand(commands, command)
		if err != nil {
			return nil, commands, err
		}
		for _, row := range got {
			// An AstroExpression filter that fails does so silently: the Moon
			// list refuses a row the filter should have left out.
			if moon != 0 && row.Object.Number != moon && row.OtherObject.Number != moon {
				return nil, commands, refuseSuspect(ctx, needOnAsIs, fmt.Errorf("astrolog: Moon list: the Moon filter did not apply: %q", row.Line))
			}
			if LeavesTimeline(row, timelineMoon) {
				continue
			}
			if m, ok := marked[row.Bare]; ok {
				row = m
			} else {
				row = row.unmarked()
			}
			rows = append(rows, row)
		}
	}
	// Under a lock the filter empties a day without a word: where a file of
	// Astrolog's changed since the month's search, expressions must still be on.
	if moon != 0 && EngineNow() != before {
		if err := expressionsAllow(ctx, needOnAsIs); err != nil {
			return nil, commands, err
		}
	}
	return rows, commands, nil
}

// skyDays cuts an offset segment into the local days, at its offset, that
// Astrolog's day search covers, each cut to the segment: a transition day is
// one day in each of its two segments.
func skyDays(seg TimelineSegment) []TimelineSegment {
	const day = 86400
	off, end := int64(seg.Offset), seg.End.Unix()
	var days []TimelineSegment
	for t := floorDiv(seg.Start.Unix()+off, day)*day - off; t < end; t += day {
		from, to := time.Unix(t, 0).UTC(), time.Unix(t+day, 0).UTC()
		if from.Before(seg.Start) {
			from = seg.Start
		}
		if to.After(seg.End) {
			to = seg.End
		}
		days = append(days, TimelineSegment{Start: from, End: to, Offset: seg.Offset})
	}
	return days
}

// searchCall runs one call and keeps the rows that fall inside seg, each with
// its source and the call's command.
func searchCall(ctx context.Context, call BodyCall, src TimelineSource, seg TimelineSegment, search TimelineSearcher) ([]TimelineRow, string, error) {
	out, command, err := search(ctx, call)
	if err != nil {
		return nil, command, err
	}
	parsed, err := parseSearchOutput(src, out, call.Clock, time.FixedZone("", seg.Offset), call.Registry, call.Aspects)
	if err != nil {
		return nil, command, err
	}
	var rows []TimelineRow
	for _, row := range parsed {
		if row.Instant.Before(seg.Start) || !row.Instant.Before(seg.End) {
			continue
		}
		// `-tr` and `-trd` print every 3D house a body enters besides its
		// returns. The transit search lists those, and the Moon list the Moon's.
		if src == TimelineReturn && row.Kind == TimelineKindHouse {
			continue
		}
		row.Source, row.Command = src, command
		rows = append(rows, row)
	}
	return rows, command, nil
}

// TimelineCallResult is one segment's own outcome: the source and segment it
// ran, the rows it contributed, the commands of its spawns (the sky's are one
// a day and its void search) and its error. A failed segment has no rows.
type TimelineCallResult struct {
	Source   TimelineSource
	Segment  TimelineSegment
	Rows     []TimelineRow
	Commands []string
	Err      error
}

// ComputeTimelineCalls runs one source over each offset segment of the
// request's month, like ComputeTimeline, but isolates failure at the CALL: a
// failed segment is that call's Err and the next segment still runs, so a DST
// month does not lose a successful segment to its sibling's failure (C17).
// Results come in segment order, one per call. A cancelled context stops the
// run: the call that saw it is the last result. ComputeTimeline is unchanged
// and still fails whole.
func ComputeTimelineCalls(ctx context.Context, req TimelineRequest, src TimelineSource, search TimelineSearcher) ([]TimelineCallResult, error) {
	if req.Zone == nil {
		return nil, fmt.Errorf("astrolog: ComputeTimelineCalls: no floating zone")
	}
	if search == nil {
		search = RunTimelineSearch
	}
	segs, err := timelineSegments(req.Year, req.Month, req.Zone)
	if err != nil {
		return nil, err
	}
	if err := requireReadableAspects(req.AspectRegistry); err != nil {
		return nil, fmt.Errorf("astrolog: ComputeTimelineCalls: %w", err)
	}
	var results []TimelineCallResult
	for _, seg := range segs {
		rows, commands, err := timelineSegment(ctx, req, src, seg, search)
		results = append(results, TimelineCallResult{Source: src, Segment: seg, Rows: rows, Commands: commands, Err: err})
		if ctx.Err() != nil {
			break
		}
	}
	return results, nil
}
