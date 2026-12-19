package store

import (
	"bufio"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cruiserxyz/sextile/internal/location"
)

// session.go holds the session's workspace as the index remembers it: the charts
// in order with their selection and marks, the drawn set, the recent commands,
// the houses and zodiac chosen, and the session's name (index.go writes and reads
// it).
//
// A chart is named THREE ways over, because they fail differently: by library
// `id`, by the `file` it was read from in the charts folder, and by a full
// snapshot of that chart's moment and place. The id is the identity and the file
// is the locator; either can change without the other, since astrolog erases a
// chart file's `;sextile-id:` every time it rewrites the file while leaving the
// path alone. The file is what lets an edited chart file win on relaunch, the id
// is the library identity the next quit writes back, and the snapshot is what
// lets a deleted library file still come back.

// SessionChart is the anchored chart as the session file remembers it: which
// library row it came from, what it is called, and the moment and place it was
// cast for.
//
// It is deliberately NOT a NamedChart. A listing row carries no birth moment
// precisely so there is only ever one copy of that fact, read from the
// chart file at pick time. This type is that resolved pick, written down — a
// snapshot with a known staleness, not a second listing.
type SessionChart struct {
	ID    string             // library slug; empty when the anchor has no library row
	Name  string             // chart display label, e.g. "Constructed One"
	When  time.Time          // the authoritative birth moment, as resolved
	Place location.PlaceInfo // the casting place

	// Source is which file this chart was read from, and is the LOCATOR
	// half of naming a chart — ID is the identity half. They are recorded
	// separately because they fail separately: astrolog erases a chart file's
	// `;sextile-id:` whenever it rewrites the file, so
	// an id can change while the file stays exactly where it was. A restore
	// that only knew the id would lose the chart to the astrologer's own
	// edit; one that only knew the file could not tell that the file now
	// holds somebody else.
	//
	// Zero for an anchor with no library row at all, in which case the
	// snapshot beside it is the whole record.
	Source ChartSource

	// Label is what this chart's reports print as its name and place. It is
	// NOT part of the session file: the snapshot's Name is a display label that
	// also holds the file stem of an untitled chart, so a restored chart sends
	// no name until its file has been read again.
	Label ReportLabel
	// Record is the chart file's text from the read that resolved When, the
	// chart Astrolog casts (AnchorChart.Record). Not part of the session file
	// either: a restored chart casts from its snapshot until its file has been
	// read again.
	Record string
	// Clock is the chart's moment as Astrolog read it from the file, for its
	// row. Like Record, never stored and rebuilt at every read.
	Clock ChartClock
	// Differs is set while the pool file this chart was copied from casts
	// another chart than the copy does. It is never stored: the screen finds it
	// at each start and after each Yes.
	Differs bool
}

// Usable reports whether this record can anchor a workspace on its own: it has
// a label, a moment, a named place, coordinates that are places rather than
// arithmetic, and a timezone the host can load unless it is a chart file, which
// Astrolog casts from the file itself.
//
// It is the ONE predicate for that question, so a chart arriving from the
// library is held to the same bar as one arriving from the snapshot. Without
// that, a live chart file broken in a way LoadCharts still lists — no `place:`,
// a `lat:` of NaN — would outrank a perfectly good snapshot and anchor a
// workspace the compute cannot use.
//
// It cannot see whether a key was ABSENT or merely unparsable, because 0 is a
// real coordinate; a reader that still knows checks presence beside this.
func (c SessionChart) Usable() bool {
	return c.UnusableReason() == ""
}

// UnusableReason names the FIRST thing Usable found missing, in the operator's
// vocabulary, or "" when the record can anchor. Usable is defined in terms of
// it, so the two cannot drift into disagreeing about the same file.
//
// One reason and not a list, unlike NamedChart.IncompleteReason: this fragment
// is read on the error lane, whose line width is a contract, and it names the
// next thing to go and fix. Repair that and the following resolve names what is
// behind it, in the order the checks are written here.
//
// It exists because the library lists on a weaker bar than anchoring needs, by
// design, so a perfectly
// pickable row can still be uncastable — and a pick that refuses has to say
// which of the five it was.
func (c SessionChart) UnusableReason() string {
	switch {
	case c.Name == "":
		return "no name"
	case c.When.IsZero():
		return "no time"
	case c.Place.Name == "":
		return "no place"
	case !finite(c.Place.Lat) || !finite(c.Place.Lon):
		return "no coordinates"
	case c.Source.Kind != ChartKindFile && !loadableTimezone(c.Place.TZ):
		return "an unknown time zone"
	default:
		return ""
	}
}

// SessionSlot is one anchored slot as the session file remembers it: the chart
// it holds, and the selection and body marks it carried.
//
// Usable is a read-side diagnostic: the index reader rebuilds it from the
// entry's text and the writer ignores it. A slot that is not usable could not anchor a
// workspace on its own and is dropped by whoever restores, which counts it.
type SessionSlot struct {
	Chart    SessionChart
	Usable   bool
	Selected bool
	Bodies   []string
}

// Session is one relaunch's worth of workspace state.
//
// Slots are the anchored slots in list order; empty when the operator quit
// with nothing anchored. The floating slot's own time is deliberately absent:
// a relaunch always shows current transits, so it is recreated at now
// (operator decision, 2026-08-25). Its selection and body marks are kept.
//
// Version and DroppedSelections are read-side diagnostics: the index reader
// fills them from the file's text and the writer ignores them.
type Session struct {
	// Version is the generation the file declared; zero on a hand-built
	// Session. A version-1 file restores exactly as it always did, including
	// the line it says when its one chart cannot.
	Version int

	// Name is the session's name, the top-level `name:` line.
	Name string

	// Drawn is the chooser's drawn set as Astrolog's object names, written as
	// the top-level `drawn:` line. Nil writes no line (the view follows the
	// defaults); an empty, non-nil list writes the bare line `drawn:`, which reads back
	// as an empty list. The ui reads that as no choice (the default set) and
	// never produces it. A reader before 0.1.3 ignores the line as an
	// unknown top-level key.
	Drawn []string

	// Aspects is the session's own choice of aspects as Astrolog's names,
	// written as the top-level `aspects:` line after `drawn:`, in its form:
	// nil writes no line (no choice: the defaults count), an empty, non-nil
	// list writes the bare `aspects:` line (none ticked).
	Aspects []string

	// View is the chosen view's lens name, the top-level `view:` line; ""
	// writes none (the built-in view).
	View string

	// Actions are the titles of the commands last run through the Actions
	// list, newest first, written as the top-level `actions:` block, one title
	// per item. Nil writes no block; an empty, non-nil list writes the bare
	// `actions:` line, which reads back as an empty list. The store keeps every
	// title as written: which ones still name a command is the ui's to judge.
	Actions []string

	Slots []SessionSlot

	// Copies are the chart files this session holds, each with the pool file it
	// was taken from, and Revisions the earlier versions of those files kept in
	// `.revisions/`. The store owns both: a Write keeps the handle's own, so a
	// caller's snapshot can neither drop nor invent one.
	Copies    []CopyEntry
	Revisions []RevisionEntry
	// Trash are the chart files moved to `.trash/`. The store owns it too.
	Trash []TrashEntry

	// FloatingSelected is whether the floating slot was selected.
	FloatingSelected bool

	// FloatingBodies are the objects marked in the floating slot, as the names
	// the file lists them (Astrolog's registry names, or a 0.1.2 wire name),
	// duplicates included. Resolving them and collapsing the duplicates belongs
	// to whoever applies them, since applying a name twice would toggle a
	// selection back off.
	FloatingBodies []string

	// DroppedSelections is how many selections beyond MaxSelectedSlots the
	// reader turned off: the first six selected in list order are kept.
	DroppedSelections int

	// Frames are the version-3 `frames:` records, first-wins. DroppedFrames is
	// how many entries (or blocks, or fields) the reader dropped, and
	// FrameNotes names each; a dropped entry makes the file count as refused
	// for the specification C1.
	Frames        []FrameRecord
	DroppedFrames int
	FrameNotes    []string

	// Left is when the session was last written, in UTC to the second: the
	// order of the sessions list, newest first. Version 2's `left:` line; the
	// store sets it at every write.
	Left time.Time

	// Focus is where the screen stood when the session was written: version
	// 2's `focus:` block. Its values are the screen's names; the store keeps
	// them as written and never reads them.
	Focus Focus

	// Aside are the chart entries a restore could not bring back, kept as they
	// were written: version 2's `aside:` block, the `charts:` grammar. The
	// store owns them, as it owns Copies: a Write keeps the handle's own.
	Aside []SessionSlot
}

// Focus is the screen's place in a session, by name and never by position:
// the focused chart (a chart's file and time, or "floating"), the focused
// panel, and one entry per panel whose tab was chosen. An empty Chart or
// Panel is none.
type Focus struct {
	Chart string
	Panel string
	Tabs  []string
}

// sessionNames is the names on the first column-zero line that starts with
// key (`drawn:`, `aspects:`), in the file's order and without repeats; nil
// when the file has no such line, and empty but not nil when the line names
// nothing.
func sessionNames(text, key string) []string {
	for _, line := range strings.Split(text, "\n") {
		if v, ok := strings.CutPrefix(strings.TrimRight(line, "\r"), key); ok {
			names := []string{}
			for _, n := range strings.Split(unquoteScalar(strings.TrimSpace(v)), ",") {
				if n = strings.TrimSpace(n); n != "" && !slices.Contains(names, n) {
					names = append(names, n)
				}
			}
			return names
		}
	}
	return nil
}

// sessionView is the value of the first column-zero `view:` line, "" when
// the file has none.
func sessionView(text string) string {
	for _, line := range strings.Split(text, "\n") {
		if v, ok := strings.CutPrefix(strings.TrimRight(line, "\r"), "view: "); ok {
			return unquoteScalar(strings.TrimSpace(v))
		}
	}
	return ""
}

// sessionActions is the items of the first column-zero `actions:` block, in
// the file's order, repeats included; nil when the file has no such block, and
// empty but not nil when the block holds no item. The block ends at the first
// line that is not an item.
func sessionActions(text string) []string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if strings.TrimRight(line, "\r") != "actions:" {
			continue
		}
		titles := []string{}
		for _, item := range lines[i+1:] {
			v, ok := strings.CutPrefix(strings.TrimRight(item, "\r"), "  - ")
			if !ok {
				break
			}
			titles = append(titles, unquoteScalar(strings.TrimSpace(v)))
		}
		return titles
	}
	return nil
}

// folderIDPattern is a FolderID as the writer emits it: 64 lowercase hex.
var folderIDPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

func validFolderID(id string) bool { return folderIDPattern.MatchString(id) }

// sessionWhen is the writer's own form of a moment: RFC 3339 in UTC, whose year
// is negative for a BC chart and runs to as many digits as the year has — Go
// formats both, and time.Parse reads neither. The writer has no year bound, so
// the reader takes any digit count from four up, and nothing the writer never
// emits.
var sessionWhen = regexp.MustCompile(`^(-?[0-9]{4,})-([0-9]{2})-([0-9]{2})T([0-9]{2}):([0-9]{2}):([0-9]{2})Z$`)

// parseSessionWhen reads a moment as time.RFC3339 does, and also the writer's
// negative and five-digit years. The result must format back to the same text,
// which rejects a date that does not exist (February 30th).
func parseSessionWhen(v string) (time.Time, bool) {
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t, true
	}
	m := sessionWhen.FindStringSubmatch(v)
	if m == nil {
		return time.Time{}, false
	}
	n := make([]int, 6)
	for i := range n {
		var err error
		if n[i], err = strconv.Atoi(m[i+1]); err != nil {
			return time.Time{}, false
		}
	}
	t := time.Date(n[0], time.Month(n[1]), n[2], n[3], n[4], n[5], 0, time.UTC)
	return t, t.Format(time.RFC3339) == v
}

// sessionMaxLine is the longest line (content bytes, newline not counted) either session reader will hold: 1 MiB,
// far past any name or place a chart carries. A longer one is refused whole
// (ErrSessionLineTooLong).
const sessionMaxLine = 1 << 20

// ErrSessionLineTooLong is a session file with a line the reader's scanner
// cannot hold. The file is refused whole rather than read up to it: reading on
// past it would lose every chart after it, and the next quit would write the
// shorter list over the file.
var ErrSessionLineTooLong = errors.New("a line is too long to read")

// scanErr is what a finished scan says about the file.
func scanErr(sc *bufio.Scanner) error {
	if err := sc.Err(); err != nil {
		return fmt.Errorf("%w (%v)", ErrSessionLineTooLong, err)
	}
	return nil
}

// chartFields reads one chart's keys, the same eleven in either generation, and
// remembers which were present, since 0 is a real coordinate and an absent
// `lat:` is not the same fact as an unparsable one.
type chartFields struct {
	c                                 SessionChart
	sawName, sawWhen, sawPlace, sawTZ bool
	okWhen, okLat, okLon              bool
}

// set reads one key of a chart. It reports whether the key was one of the
// chart's own; the callers handle the rest.
func (f *chartFields) set(key, val string) bool {
	c := &f.c
	switch key {
	case "id":
		c.ID = val
	case "kind":
		c.Source.Kind = ParseChartKind(val)
	case "file":
		c.Source.File = val
	case "name":
		c.Name = val
		f.sawName = true
	case "when":
		f.sawWhen = true
		if t, ok := parseSessionWhen(val); ok {
			c.When = t
			f.okWhen = true
		}
	case "place":
		c.Place.Name = val
		f.sawPlace = true
	case "country":
		c.Place.Country = val
	case "lat":
		if v, err := parseFinite(val); err == nil {
			c.Place.Lat = v
			f.okLat = true
		}
	case "lon":
		if v, err := parseFinite(val); err == nil {
			c.Place.Lon = v
			f.okLon = true
		}
	case "tz":
		c.Place.TZ = val
		f.sawTZ = true
	default:
		return false
	}
	return true
}

// complete reports whether every key was present and parsed and the record
// could anchor on its own. Presence is checked separately from parseability: a
// lat: line that says "abc" leaves Lat at 0, which is a real coordinate, so the
// file having tried and failed has to be its own fact.
func (f *chartFields) complete() bool {
	return f.sawName && f.sawWhen && f.okWhen && f.sawPlace &&
		f.okLat && f.okLon && f.sawTZ && f.c.Usable()
}

// v2KeyOrder is the order the writer emits an entry's keys in. A reader that
// accepts only the exact layout accepts them only in this order, each at most
// once, which is what makes a swapped, doubled or cut-short entry detectable.
var v2KeyOrder = map[string]int{
	"id": 0, "kind": 1, "file": 2, "name": 3, "when": 4, "place": 5,
	"country": 6, "lat": 7, "lon": 8, "tz": 9, "selected": 10, "bodies": 11,
}

// v2Entry is one `charts:` entry being read.
type v2Entry struct {
	f       chartFields
	slot    SessionSlot
	last    int // v2KeyOrder of the last key read, -1 before the marker
	lastKey string
	seen    map[string]bool
	bad     bool
	// stray marks a span that no valid marker opened: it still counts as one
	// dropped entry.
	stray bool
	// aside is an entry of the `aside:` block, not of `charts:`.
	aside bool
}

// canonicalValue reports whether raw is a value in the form the writer emits
// for key, and returns it decoded. Anything else — a quote the writer would not
// have used, a float spelt another way, stray spaces — is not the writer's.
func canonicalValue(key, raw string) (string, bool) {
	switch key {
	case "lat", "lon":
		f, err := parseFinite(raw)
		return raw, err == nil && strconv.FormatFloat(f, 'f', -1, 64) == raw
	case "selected":
		return raw, raw == "true" || raw == "false"
	case "when":
		v := unquoteScalar(raw)
		t, ok := parseSessionWhen(v)
		return v, ok && yamlEscape(t.UTC().Format(time.RFC3339)) == raw
	case "bodies":
		v := unquoteScalar(raw)
		if yamlEscape(v) != raw {
			return "", false
		}
		if v == "" {
			return v, true
		}
		// Exactly the writer's join; anything else (", " included) is unknown content.
		return v, bodyNames(splitNames(v)) == v
	case "kind":
		return raw, raw == ChartKindFile.String()
	default: // id, file, name, place, country, tz
		v := unquoteScalar(raw)
		return v, yamlEscape(v) == raw
	}
}

// parseSession reads the index's `charts:` sequence and its `floating:`
// block. The index is machine-managed, so the charts block is read STRICTLY
// (operator, 2026-10-04, "option 1, strict"): an entry is exactly one marker
// line `  - id: <value>` followed by `    <key>: <value>` lines, keys from the
// writer's set, in the writer's order, each at most once, values in the form the
// writer emits, ending with `bodies:`. Any other line inside `charts:` — other
// indentation, a tab, a column-zero or bare `-`, an unknown or repeated or
// out-of-order key, a nested block, a blank or comment, a value in another form
// — makes the entry it falls in unusable, and the lines after it are skipped to
// the next valid marker: the whole span is ONE dropped entry, never partially
// restored. Top-level keys and `floating:` are read as before (C26).
//
// More than MaxSelectedSlots selections — counting the usable entries in list
// order and then the floating slot — keeps the first six and counts the rest.
func parseSession(text string) (Session, error) {
	s := Session{Version: IndexVersion}
	var cur *v2Entry

	flush := func() {
		if cur == nil {
			return
		}
		e := cur
		cur = nil
		required := []string{"id", "name", "when", "place", "country", "lat", "lon", "tz", "selected", "bodies"}
		for _, k := range required {
			if !e.seen[k] {
				e.bad = true
			}
		}
		if e.seen["kind"] != e.seen["file"] {
			e.bad = true
		}
		e.slot.Chart = e.f.c
		e.slot.Usable = !e.bad && !e.stray && e.f.complete() && (e.f.c.ID != "" || e.f.c.Source.File != "")
		if e.aside {
			s.Aside = append(s.Aside, e.slot)
			return
		}
		s.Slots = append(s.Slots, e.slot)
	}
	inCharts, inFloating, inAside := false, false, false
	// invalid is a line that is not the writer's: it spoils the entry it falls
	// in, or opens a dropped span when it falls in none.
	invalid := func() {
		if cur == nil {
			cur = &v2Entry{bad: true, stray: true, last: -1, aside: inAside}
			return
		}
		cur.bad = true
	}

	scanner := bufio.NewScanner(strings.NewReader(text))
	scanner.Buffer(make([]byte, 0, 64*1024), sessionMaxLine+1) // +1: the newline after a full line
	for scanner.Scan() {
		raw := scanner.Text()
		if key, ok := topLevelKey(raw); ok && !strings.HasPrefix(raw, "-") {
			flush()
			inCharts = key == "charts"
			inFloating = key == "floating"
			inAside = key == "aside"
			continue
		}
		if inCharts || inAside {
			var rest string
			marker := false
			switch {
			case strings.HasPrefix(raw, "  - ") && len(raw) > 4 && raw[4] != ' ' && raw[4] != '\t':
				rest, marker = raw[4:], true
			case strings.HasPrefix(raw, "    ") && len(raw) > 4 && raw[4] != ' ' && raw[4] != '\t':
				rest = raw[4:]
			default:
				invalid()
				continue
			}
			idx := strings.Index(rest, ": ")
			if idx < 0 {
				invalid()
				continue
			}
			key, rawVal := rest[:idx], rest[idx+2:]
			pos, known := v2KeyOrder[key]
			val, formOK := canonicalValue(key, rawVal)
			if !known || !formOK || marker != (key == "id") {
				invalid()
				continue
			}
			if marker {
				flush()
				cur = &v2Entry{last: -1, seen: map[string]bool{}, aside: inAside}
			}
			if cur == nil || cur.bad {
				invalid()
				continue
			}
			// The writer's order, each key once; `file` only straight after `kind`.
			if pos <= cur.last || (cur.lastKey == "kind" && key != "file") || (key == "file" && cur.lastKey != "kind") {
				cur.bad = true
				continue
			}
			cur.last, cur.lastKey = pos, key
			cur.seen[key] = true
			switch key {
			case "selected":
				cur.slot.Selected = val == "true"
			case "bodies":
				cur.slot.Bodies = splitNames(val) // val is canonicalValue's decoded form
			default:
				cur.f.set(key, val)
			}
			continue
		}
		trimmed := strings.TrimSpace(raw)
		if inFloating && trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			key, val, ok := splitKV(trimmed)
			if !ok {
				continue
			}
			switch key {
			case "selected":
				s.FloatingSelected = val == "true"
			case "bodies":
				s.FloatingBodies = splitNames(val) // splitKV has already decoded it
			}
		}
	}
	if err := scanErr(scanner); err != nil {
		return Session{}, err
	}
	flush()

	kept := 0
	for i := range s.Slots {
		if !s.Slots[i].Usable || !s.Slots[i].Selected {
			continue
		}
		if kept == MaxSelectedSlots {
			s.Slots[i].Selected = false
			s.DroppedSelections++
			continue
		}
		kept++
	}
	if s.FloatingSelected {
		if kept == MaxSelectedSlots {
			s.FloatingSelected = false
			s.DroppedSelections++
		}
	}
	return s, nil
}

// parseFinite parses a coordinate and refuses the values that parse but are
// not places: NaN and the infinities. astrolog would take them and produce
// nonsense, which is worse than declining to restore the chart.
func parseFinite(val string) (float64, error) {
	f, err := strconv.ParseFloat(val, 64)
	if err != nil {
		return 0, err
	}
	if !finite(f) {
		return 0, fmt.Errorf("store: %q is not a coordinate", val)
	}
	return f, nil
}

// finite refuses the values that parse as float64 but are not places. astrolog
// would take a NaN latitude and produce nonsense, which is worse than declining
// to restore the chart at all.
func finite(f float64) bool { return !math.IsNaN(f) && !math.IsInf(f, 0) }

// loadableTimezone reports whether the host can load the IANA name. A chart
// cast in a timezone this machine does not have is not restorable here, and
// saying so beats casting it an hour off.
func loadableTimezone(tz string) bool {
	if tz == "" {
		return false
	}
	_, err := time.LoadLocation(tz)
	return err == nil
}
