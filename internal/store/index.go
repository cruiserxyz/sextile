package store

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// index.go is the session's index: the one file `index` in the session folder
// that arranges and links. It holds the order of the charts, the selection, each
// chart's marked bodies, the drawn set, the chosen aspects, the chosen view, the
// recent commands, each chart's chosen houses, zodiac and Nodes (`frames:`), and
// the session's name. The `aspects:` and `view:` lines are optional: a session
// without them is byte for byte what it was before they existed. A chart in it is
// a reference to a chart file in the charts folder with the snapshot of its
// moment and place; the charts folder is only ever read.
//
// It is machine-managed and has its own first generation, IndexVersion 1,
// independent of the preferences file's generation. It is read WHOLE or not at
// all: the text is parsed by the readers below and then written back out by
// formatIndex, and only a text that comes out byte for byte the same is the
// writer's. Anything else (an unknown key, a repeated one, a comment, a cut
// entry, a dropped selection, a newer generation) is an index this build cannot
// read whole, and it opens nothing and writes nothing.

// IndexVersion is the generation of the index this build writes. It reads
// this one and indexV1, each by its own form: version 2 adds the `left:` line
// after the name, and the `focus:` and `aside:` blocks after `floating:`, all
// three always written, so a version-2 text without one of them is not the
// writer's, and a version-1 text holding one is not either.
const IndexVersion = 2

// indexV1 is the first generation: no `left:`, `focus:` or `aside:`.
const indexV1 = 1

// errIndexUnreadable is an index this build cannot read whole.
var errIndexUnreadable = errors.New("the session's index cannot be read whole")

// bodyNames joins a list of object names into the file's `bodies:` value,
// separated by the bare comma. An empty name is not a name and is dropped.
func bodyNames(names []string) string {
	out := make([]string, 0, len(names))
	for _, n := range names {
		if strings.TrimSpace(n) == "" {
			continue
		}
		out = append(out, n)
	}
	return strings.Join(out, ",")
}

// splitNames reads a `bodies:` value: it splits on the comma and trims, and an
// empty entry is skipped, so a trailing comma is not a name and a hand-written
// ", " line reads like the writer's.
func splitNames(val string) []string {
	var out []string
	for _, name := range strings.Split(val, ",") {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		out = append(out, name)
	}
	return out
}

// formatIndex renders the whole index. The conventions are the other files':
// the version line first, values through yamlEscape, floats through
// FormatFloat's shortest round-trip form, the moment as RFC3339 in UTC.
//
// One `charts:` sequence holds an entry per anchored slot in list order, then a
// `floating:` block holds the floating slot's selection. Empty body lists are
// written as no key rather than as an empty one.
func formatIndex(s Session) string { return formatIndexAs(s, IndexVersion) }

// formatIndexAs renders the index in generation v: the writer's, or indexV1
// for the reader's byte check of a version-1 text.
func formatIndexAs(s Session, v int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "version: %d\n", v)
	fmt.Fprintf(&b, "name: %s\n", yamlEscape(s.Name))
	if v >= 2 {
		left := ""
		if !s.Left.IsZero() {
			left = s.Left.UTC().Format(time.RFC3339)
		}
		fmt.Fprintf(&b, "left: %s\n", yamlEscape(left))
	}
	if len(s.Drawn) > 0 {
		fmt.Fprintf(&b, "drawn: %s\n", yamlEscape(strings.Join(s.Drawn, ",")))
	} else if s.Drawn != nil {
		b.WriteString("drawn:\n")
	}
	if len(s.Aspects) > 0 {
		fmt.Fprintf(&b, "aspects: %s\n", yamlEscape(strings.Join(s.Aspects, ",")))
	} else if s.Aspects != nil {
		b.WriteString("aspects:\n")
	}
	if s.View != "" {
		fmt.Fprintf(&b, "view: %s\n", yamlEscape(s.View))
	}
	if s.Actions != nil {
		b.WriteString("actions:\n")
		for _, a := range s.Actions {
			fmt.Fprintf(&b, "  - %s\n", yamlEscape(a))
		}
	}
	writeCopies(&b, s)
	if len(s.Slots) > 0 {
		b.WriteString("charts:\n")
	}
	writeEntries(&b, s.Slots)
	b.WriteString("floating:\n")
	fmt.Fprintf(&b, "  selected: %t\n", s.FloatingSelected)
	if names := bodyNames(s.FloatingBodies); names != "" {
		fmt.Fprintf(&b, "  bodies: %s\n", yamlEscape(names))
	}
	if v >= 2 {
		b.WriteString("focus:\n")
		fmt.Fprintf(&b, "  chart: %s\n", yamlEscape(s.Focus.Chart))
		fmt.Fprintf(&b, "  panel: %s\n", yamlEscape(s.Focus.Panel))
		for _, t := range s.Focus.Tabs {
			fmt.Fprintf(&b, "  tab: %s\n", yamlEscape(t))
		}
		b.WriteString("aside:\n")
		writeEntries(&b, s.Aside)
	}
	writeFrames(&b, s.Frames)
	return b.String()
}

// writeEntries writes chart entries in the `charts:` grammar, under the block
// line the caller wrote.
func writeEntries(b *strings.Builder, slots []SessionSlot) {
	for _, slot := range slots {
		c := slot.Chart
		fmt.Fprintf(b, "  - id: %s\n", yamlEscape(c.ID))
		// The locator is written only when there IS one this build reads: a
		// chart file in the charts folder. A record with no file writes no
		// locator at all, and an absent pair reads back as exactly that.
		if c.Source.Kind == ChartKindFile && c.Source.File != "" {
			fmt.Fprintf(b, "    kind: %s\n", yamlEscape(c.Source.Kind.String()))
			fmt.Fprintf(b, "    file: %s\n", yamlEscape(c.Source.File))
		}
		fmt.Fprintf(b, "    name: %s\n", yamlEscape(c.Name))
		fmt.Fprintf(b, "    when: %s\n", yamlEscape(c.When.UTC().Format(time.RFC3339)))
		fmt.Fprintf(b, "    place: %s\n", yamlEscape(c.Place.Name))
		fmt.Fprintf(b, "    country: %s\n", yamlEscape(c.Place.Country))
		fmt.Fprintf(b, "    lat: %s\n", strconv.FormatFloat(c.Place.Lat, 'f', -1, 64))
		fmt.Fprintf(b, "    lon: %s\n", strconv.FormatFloat(c.Place.Lon, 'f', -1, 64))
		fmt.Fprintf(b, "    tz: %s\n", yamlEscape(c.Place.TZ))
		fmt.Fprintf(b, "    selected: %t\n", slot.Selected)
		// Always written, even empty: the last line of an entry is what tells a
		// reader the entry was not cut short.
		fmt.Fprintf(b, "    bodies: %s\n", yamlEscape(bodyNames(slot.Bodies)))
	}
}

// ParseIndex reads an index text whole, or says it cannot: for a caller that
// has the bytes of an index and no lock on its session, such as a test of the
// window that holds it.
func ParseIndex(b []byte) (Session, error) { return parseIndex(b) }

// parseIndex reads an index whole, or says it cannot. The readers it leans on
// are the strict `charts:` reader and the tolerant ones for the other blocks;
// the check that makes the whole file strict is the last one: what was read,
// written out again, must be the text that was read.
func parseIndex(b []byte) (Session, error) {
	text := string(b)
	v := 0
	for _, g := range []int{IndexVersion, indexV1} {
		if strings.HasPrefix(text, fmt.Sprintf("version: %d\nname: ", g)) {
			v = g
		}
	}
	if v == 0 {
		return Session{}, fmt.Errorf("%w: it is neither generation %d nor %d", errIndexUnreadable, indexV1, IndexVersion)
	}
	s, err := parseSession(text)
	if err != nil {
		return Session{}, fmt.Errorf("%w: %v", errIndexUnreadable, err)
	}
	for _, slots := range [][]SessionSlot{s.Slots, s.Aside} {
		for _, slot := range slots {
			if !slot.Usable {
				return Session{}, fmt.Errorf("%w: a chart entry is not the writer's", errIndexUnreadable)
			}
		}
	}
	if s.DroppedSelections > 0 {
		return Session{}, fmt.Errorf("%w: more selections than Sextile allows", errIndexUnreadable)
	}
	var dropped int
	s.Frames, dropped, _ = parseFrames(text)
	if dropped > 0 {
		return Session{}, fmt.Errorf("%w: a saved choice of houses or zodiac is not the writer's", errIndexUnreadable)
	}
	s.Version = v
	s.Drawn = sessionNames(text, "drawn:")
	s.Aspects = sessionNames(text, "aspects:")
	s.View = sessionView(text)
	s.Actions = sessionActions(text)
	if s.Copies, s.Revisions, s.Trash, err = parseCopies(text); err != nil {
		return Session{}, fmt.Errorf("%w: %v", errIndexUnreadable, err)
	}
	line := strings.SplitN(text, "\n", 3)[1]
	s.Name = unquoteScalar(strings.TrimPrefix(line, "name: "))
	if v >= 2 {
		s.Left, s.Focus = sessionLeft(text), sessionFocus(text)
	}
	if formatIndexAs(s, v) != text {
		return Session{}, fmt.Errorf("%w: it holds something the writer does not write", errIndexUnreadable)
	}
	return s, nil
}
