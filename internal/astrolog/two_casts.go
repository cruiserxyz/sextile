package astrolog

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// two_casts.go checks what the guard left out of a chart file. The guard reads
// a line as Go reads it, and Astrolog may read a switch there that the guard
// took for an argument. So Astrolog casts the file as written and the file as
// the guard passes it on, and the two are compared on what the panels draw.

// asWrittenLimit is how long Astrolog may take over the file as written: an
// expression or a file it names may never end.
const asWrittenLimit = 10 * time.Second

// compareStarts are the settings before the file, in the two starts it is cast
// from. A file may state its houses, its zodiac or its Nodes, and Sextile's own
// take their place where it does not. A left-out switch that states what one
// start already holds shows from the other.
var compareStarts = [][]string{
	{"-c", "22", "_s", "0", "_c3", "_Yn", "_Ynn"},
	{"-c", "5", "=s", "3.7", "=c3", "=Yn", "=Ynn"},
}

// comparePins follow the file in both casts: no chart but the ones compared,
// and one text form, with seconds. They hold no switch that moves a position,
// a cusp or the moment: those must show.
var comparePins = []string{
	"_X", "_sz", "_J", "_v", "_w0", ":w", "0", "_g", "_aa", "_m", "_Z", "_S", "_l", "_j", "_7", "_L", "_K",
	"_dm", ":d", "48", "_D", "_E", "_P", "_Zd", "_B", "_N", "_8", "_Ux", "_v0",
	"_HO", "_HA", "_Hc", "_H", "_Y", "_HX", "_HC", "_HF", "_HS", "_H7", "_HI",
	"_k", "=b0", "_b1", "_b2", "=Yt", "_Yd", "_Yr", "_Y8", "_I", "_I0", "_Y0", "_5", ":I", "80", "_Yz1", "=v3", "0",
}

// compareCharts are the charts compared: the listing with its speeds, the
// wheel's centre, the aspects and the influences.
var compareCharts = []string{"=v", "=v0", "=w", "=aa", "=j0"}

// compareKinds are Astrolog's functions for the settings that make another kind
// of chart. Some show only under another house system, at another place or at
// night, so they are asked for as well as looked for in the chart. Astrolog
// matches these names in either case: `_Ycc` is -Yc, and `_Yc` would be -YC.
var compareKinds = []string{
	"_s", "_c", "_c3", "_h", "_x", "_1", "_3", "_4", "_9", "_f", "_G", "_sr", "_p",
	"_YT", "_YV", "_Yf", "_Yh", "_Ym", "_Ycc", "_Yp", "_Ys", "_Yn", "_Yn0", "_Yz0",
}

// kindAnswer opens Astrolog's answer to one of them.
const kindAnswer = "Expression returned: "

// compareObjects is every object Astrolog has data for: an exact list, so the
// file's own cannot take one away.
func compareObjects() []int {
	var nums []int
	av := CurrentAvailability()
	for n := 1; n <= 33; n++ {
		if !av.IsAbsent(n) {
			nums = append(nums, n)
		}
	}
	return nums
}

// leftOutLines is the lines of the file raw that its guarded copy sent does not
// hold, comments apart, and those apart that hold no more than the copy does
// but a Node switch: Sextile reads those itself (FileNodeForm).
func leftOutLines(raw, sent string) []fileLine {
	kept := chartFileLines(sent)
	var out []fileLine
	for _, l := range numberedLines(raw) {
		line, _, _ := takeNodeSwitches(l.text)
		toks := astrologTokens(line)
		if len(toks) == 0 || endsLine(toks[0]) || slices.Contains(kept, line) {
			continue
		}
		out = append(out, l)
	}
	return out
}

// readAnExpression is what a refusal says of a line with an Astrolog expression.
const readAnExpression = "an expression"

// checkLeftOut compares the file as written with its guarded copy sent, when
// the guard left a line out. A file that casts another chart is refused, by the
// left-out line that does it, and so is one Astrolog cannot read as
// written. Where only the aspects, the names, the rulers or the influences
// differ, the chart opens with Sextile's own and the notes say so.
func checkLeftOut(ctx context.Context, raw, sent string, notes []FileNote) ([]FileNote, error) {
	left := leftOutLines(raw, sent)
	if len(left) == 0 {
		return notes, nil
	}
	// An expression may wait for a setting neither cast has, so no comparison
	// clears it. Astrolog reads none without this mark.
	for _, l := range left {
		if strings.Contains(l.text, "~") {
			return nil, &ChartRefused{Switch: astrologTokens(l.text)[0], Line: l.number, Text: l.text, Reads: readAnExpression}
		}
	}
	dir, err := privateTempDir("sextile-compare-*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	// The copy holds no Node switch: what the file states of them goes before
	// it, and the file itself states them over Astrolog's own default.
	var nodes, rawNodes []string
	if form, stated := FileNodeForm(raw); stated {
		sw := form.Switches()
		nodes, rawNodes = sw[:], []string{"_Yn", "_Ynn"}
	}
	want, facts, err := castForCompare(ctx, dir, sent, nodes, nil)
	if err != nil {
		return nil, err
	}
	got, gotFacts, err := castForCompare(ctx, dir, raw, rawNodes, nil)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil || !slices.Equal(gotFacts, facts) {
		refused := &ChartRefused{Unreadable: err != nil}
		if err == nil {
			refused.Reads = otherReading(facts, gotFacts)
		}
		if l, ok := refusingLine(ctx, dir, raw, left, rawNodes, facts); ok {
			refused.Switch, refused.Line, refused.Text = astrologTokens(l.text)[0], l.number, l.text
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, refused
	}
	said := slices.ContainsFunc(notes, func(n FileNote) bool { return n.Class == SwitchLens })
	if got != want && !said {
		notes = append(notes, FileNote{Switch: astrologTokens(left[0].text)[0], Class: SwitchLens})
	}
	return notes, nil
}

// refusingLine is the left-out line after which the chart of the file raw stays
// another than the facts: two lines may undo each other. It takes the left-out
// lines away from the last up, each time leaving what Sextile reads of them,
// until the chart is the one sent. False when it finds none in time.
func refusingLine(ctx context.Context, dir, raw string, left []fileLine, nodes, facts []string) (fileLine, bool) {
	if len(left) == 1 {
		return left[0], true
	}
	ctx, cancel := context.WithTimeout(ctx, asWrittenLimit)
	defer cancel()
	lines := numberedLines(raw)
	at := len(lines)
	for i := len(left) - 1; i >= 0; i-- {
		for at--; lines[at].number != left[i].number || lines[at].text != left[i].text; at-- {
		}
		lines[at].text = readOf(lines[at].text)
		var text strings.Builder
		for _, l := range lines {
			text.WriteString(l.text + "\n")
		}
		_, got, err := castForCompare(ctx, dir, text.String(), nodes, nil)
		if ctx.Err() != nil {
			return fileLine{}, false
		}
		if err == nil && slices.Equal(got, facts) {
			return left[i], true
		}
	}
	return fileLine{}, false
}

// readOf is what Sextile reads of a line it leaves out: its Node switches and
// what the guard keeps.
func readOf(line string) string {
	toks := astrologTokens(line)
	at, _ := nodeSwitchAt(toks)
	var parts []string
	for _, i := range at {
		parts = append(parts, toks[i])
	}
	if kept, _, err := guardLine(line); err == nil && kept != "" {
		parts = append(parts, kept)
	}
	return strings.Join(parts, " ")
}

// otherReading says in a few words how the chart of the facts got differs from
// the chart of the facts want: its zodiac, its kind, its houses, else its
// moment or place, its positions or its title. The facts are those of every start.
func otherReading(want, got []string) string {
	kinds := func(facts []string) (answers []string) {
		for _, f := range facts {
			if strings.HasPrefix(f, kindAnswer) {
				answers = append(answers, strings.TrimPrefix(f, kindAnswer))
			}
		}
		return answers
	}
	if slices.Contains(got, secondChart) {
		return secondChart
	}
	was, is := kinds(want), kinds(got)
	for i := range min(len(was), len(is)) {
		if was[i] == is[i] {
			continue
		}
		switch f := compareKinds[i%len(compareKinds)]; f {
		case "_s":
			if is[i] == "0" {
				return "the tropical zodiac"
			}
			return "a sidereal zodiac"
		case "_Yn":
			if is[i] == "0" {
				return "the mean Nodes"
			}
			return "the true Nodes"
		case "_p":
			return "a progressed chart"
		case "_Ycc":
			return centreWords["Yc"]
		case "_1":
			if strings.HasPrefix(is[i], "-") {
				return centreWords["2"]
			}
			return centreWords["1"]
		default:
			if words := centreWords[f[1:]]; words != "" {
				return words
			}
		}
	}
	moment, moved := false, false
	for _, row := range got {
		if slices.Contains(want, row) {
			continue
		}
		if strings.HasSuffix(row, " houses") {
			return row
		}
		if reBoxUT.MatchString(row) || reBoxZone.MatchString(row) || reBoxDate.MatchString(row) {
			moment = true
		}
		moved = moved || strings.HasPrefix(row, ":")
	}
	switch {
	case moment:
		return "another moment or place"
	case moved:
		return "other positions"
	}
	return "another title or place"
}

// castForCompare is what Astrolog prints for the chart file text from each of
// compareStarts, and the facts in it (castFacts). nodes are switches of the
// Nodes and Lilith that go before the file, over the start's own, and after is
// what follows it, over the file's. Astrolog may write no file and ask no
// network meanwhile, whatever the file says.
func castForCompare(ctx context.Context, dir, text string, nodes, after []string) (string, []string, error) {
	path := filepath.Join(dir, "chart.as")
	// The file may read no other: what that holds is not in its lines.
	// The tag's line ends where Astrolog's reader ends it (numberedLines).
	end := 0
	for end < len(text) && (text[end] >= ' ' || text[end] == '\t') {
		end++
	}
	text = text[:end] + "\n-0i" + text[end:]
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		return "", nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, asWrittenLimit)
	defer cancel()
	var all strings.Builder
	var facts []string
	objects := compareObjects()
	for _, start := range compareStarts {
		argv := append([]string{"-0on"}, reformPin...)
		argv = append(argv, start...)
		argv = append(argv, nodes...)
		argv = append(argv, "-i", path)
		argv = append(argv, after...)
		argv = append(argv, comparePins...)
		argv = append(argv, emitShowList(flagMainShow, objects)...)
		argv = append(argv, flagAspectShow)
		for n := 1; n <= mostAspects; n++ {
			argv = append(argv, strconv.Itoa(n))
		}
		for _, f := range compareKinds {
			argv = append(argv, "-~", f)
		}
		argv = append(argv, compareCharts...)
		out, _, err := spawn(ctx, newExempt("chart-file comparison: the file as written against its guarded copy; the two texts are compared and nothing of them is shown", argv...).bounded())
		if err != nil {
			return "", nil, fmt.Errorf("the chart file as written: %w", err)
		}
		f, ok := castFacts(out, len(objects))
		if !ok {
			return "", nil, errors.New("Astrolog's chart of the file could not be read")
		}
		all.WriteString(out)
		facts = append(facts, f...)
	}
	return all.String(), facts, nil
}

// mostAspects is how many aspects Astrolog has.
const mostAspects = 24

var (
	// reListRow is a row of the listing after its name, which is four bytes and
	// may end inside a letter.
	reListRow = regexp.MustCompile(`^: *[0-9]+[A-Z][a-z]{2}[0-9]`)
	// reNotPlace is the columns that say nothing of where a body is: the two
	// rulerships, and the mark R or S, which the speed holds and a file's own
	// limit for a station (-Yw) changes.
	reNotPlace = regexp.MustCompile(`\(.\)|\[.\]|" [RS ] `)
	// reWheelCusp is a house number or a cusp's position on the wheel's frame.
	reWheelCusp = regexp.MustCompile(`<[0-9]+>|[0-9]+[A-Z][a-z]{2}[0-9]+'[0-9]+"`)
	// reWheelEdge is the wheel's first or last row.
	reWheelEdge = regexp.MustCompile(`^\+-+ ?[0-9<].*<[0-9]+>.*-\+$`)
)

// wheelSide is the width of the wheel's outer houses, frame included. The
// centre between them may hold any character, in a name or a place.
const wheelSide = 20

// wheelRule is the line of the wheel above and below its centre.
var wheelRule = strings.Repeat("-", 37)

// secondChart is the fact that Astrolog casts more than one chart.
const secondChart = "a second chart"

// castFacts is what makes the chart that chart, out of castForCompare's text:
// each body's position, latitude, house and speed in the list's order, without
// the names and rulerships a file may set; from the wheel, the twelve cusps and
// the centre's rows, with the moment, the place, the house system, the zodiac
// and the centre; and the settings of compareKinds. False when the text does
// not hold them all, with a row for each of objects bodies.
func castFacts(out string, objects int) ([]string, bool) {
	var facts []string
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, kindAnswer) {
			facts = append(facts, l)
		}
	}
	if len(facts) < len(compareKinds) {
		return nil, false
	}
	bodies, cusps, centre := 0, 0, 0
	wheel, inCentre, drawn, whole := false, false, false, false
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimRight(l, " \r")
		frame := reWheelEdge.MatchString(l)
		if drawn {
			if frame || len(l) > 4 && reListRow.MatchString(l[4:]) {
				return append(facts, secondChart), whole
			}
			continue
		}
		if !wheel && !frame {
			if len(l) > 4 && reListRow.MatchString(l[4:]) {
				bodies++
				facts = append(facts, reNotPlace.ReplaceAllString(l[4:], ""))
			}
			continue
		}
		on := l
		if !frame {
			if len(l) < 2*wheelSide {
				return nil, false
			}
			left, right := l[:wheelSide], l[len(l)-wheelSide:]
			if left[0] == '<' {
				// The centre lies between the rows of the 12th and 2nd cusp.
				on = left + right
				for _, c := range reWheelCusp.FindAllString(on, -1) {
					switch c {
					case "<12>":
						inCentre = true
					case "<2>":
						inCentre = false
					}
				}
			} else {
				on = ""
			}
			cell := strings.TrimSpace(l[wheelSide : len(l)-wheelSide])
			if inCentre && cell != "" && cell != wheelRule {
				facts = append(facts, cell)
				centre++
			}
		}
		for _, c := range reWheelCusp.FindAllString(on, -1) {
			if c[0] == '<' {
				cusps++
			}
			facts = append(facts, c)
		}
		if frame && wheel {
			drawn, whole = true, bodies == objects && cusps == 12 && centre > 5
		}
		wheel = true
	}
	return facts, whole
}
