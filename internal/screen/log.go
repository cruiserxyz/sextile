package screen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/cruiserxyz/sextile/internal/screen/door"
)

// Lane is which part of the Log a line belongs to, set by its writer and
// never read from its words (play model.go logLane).
type Lane uint8

const (
	// LaneNote is a line the Log panel shows: what happened to the user's
	// charts and requests.
	LaneNote Lane = iota
	// LaneError is a note that says something failed: drawn in the error
	// colour, never dropped.
	LaneError
	// LaneAsk is an Astrolog command, or an Ask line in plain words, in the
	// large Log only (A's part: the-live-log.md § The seam).
	LaneAsk
)

// LogLine is one line of the Log: the panel's lines and the large Log's.
type LogLine struct {
	Lane  Lane
	Group door.Group // the rewording table's group; none on an Ask line
	Text  string     // the words; on an Ask line the whole quoted command
	// Of names the action an Ask line answers; Action is that input's id,
	// by which the large Log groups its lines (A).
	Of     string
	Action uint64
	// Words says an Ask line is plain words, not a command.
	Words bool
	// Failed says an Ask line's call ended in an error.
	Failed bool
	// Answer names the answer an Ask line came from: its surface and the
	// answer's key (A).
	Answer string
	// Held says an Ask line's answer is still drawn on screen: the cap never
	// drops it. Only logAsk and logDrawn set it.
	Held bool
}

// MaxAskLines is how many Ask lines the Log keeps: past it the oldest that is
// not held goes. Notes and errors are never dropped (play layout.go
// MaxLogLines).
const MaxAskLines = 200

// logBuffer is everything the Log has said this run, oldest first, and the
// large Log's standing lines, replaced whole.
type logBuffer struct {
	lines    []LogLine
	standing []string
	// drawn are the answers logDrawn was last told the screen draws, each
	// at its showing; showings counts the showings so far.
	drawn    []string
	showings int
}

// add appends l and applies the cap. The buffer is copied, never edited in
// place: earlier Models share it.
func (b logBuffer) add(l LogLine) logBuffer {
	b.lines = append(slices.Clip(b.lines), l)
	if l.Lane == LaneAsk {
		b.lines = capAsk(b.lines)
	}
	return b
}

// capAsk drops the oldest Ask lines that are not held until at most
// MaxAskLines of them are left.
func capAsk(lines []LogLine) []LogLine {
	excess := -MaxAskLines
	for _, l := range lines {
		if l.Lane == LaneAsk {
			excess++
		}
	}
	if excess <= 0 {
		return lines
	}
	out := make([]LogLine, 0, len(lines)-excess)
	for _, l := range lines {
		if l.Lane == LaneAsk && !l.Held && excess > 0 {
			excess--
			continue
		}
		out = append(out, l)
	}
	return out
}

// say puts a note in the Log.
func (m Model) say(g door.Group, text string) Model {
	m.log = m.log.add(LogLine{Lane: LaneNote, Group: g, Text: text})
	return m
}

// sayError puts a line that says something failed in the Log.
func (m Model) sayError(g door.Group, text string) Model {
	m.log = m.log.add(LogLine{Lane: LaneError, Group: g, Text: text})
	return m
}

// sayOnce is say for a line the Log says once a run: it is not said again
// when the Log already holds it.
func (m Model) sayOnce(g door.Group, text string) Model {
	if slices.ContainsFunc(m.log.lines, func(l LogLine) bool { return l.Group == g && l.Text == text }) {
		return m
	}
	return m.say(g, text)
}

// said puts a feature's line in the Log.
func (m Model) said(s door.Said) Model {
	if s.Error {
		return m.sayError(s.Group, s.Line)
	}
	return m.say(s.Group, s.Line)
}

// logAsk puts an Ask line in the large Log (A's one writer of it), when a
// surface on screen first draws its answer: the line is held from then on,
// until logDrawn says its answer has left the screen.
func (m Model) logAsk(l LogLine) Model {
	l.Lane, l.Held = LaneAsk, true
	m.log = m.log.add(l)
	return m
}

// atTheStart titles the large Log's lines of the start.
const atTheStart = "At the start"

// sayBehind puts a line of the start in the large Log only.
func (m Model) sayBehind(text string) Model {
	m.log = m.log.add(LogLine{Lane: LaneAsk, Words: true, Of: atTheStart, Text: text})
	return m
}

// writeSwitches are the switches by which an Astrolog call writes a file:
// a save's chart (=o) and the wheel's picture (-Xo).
func writeSwitches() []string { return []string{"=o", "-Xo"} }

// askNamesAWrite is the first Ask line that holds a call writing a file, and
// "" when none does (rule L6).
func (m Model) askNamesAWrite() string {
	for _, l := range m.log.lines {
		if l.Lane != LaneAsk || l.Words {
			continue
		}
		for _, f := range strings.Fields(l.Text) {
			if slices.Contains(writeSwitches(), strings.Trim(f, `'"`)) {
				return fmt.Sprintf("the Ask line %q writes a file (%s)", l.Text, f)
			}
		}
	}
	return ""
}

// logDrawn says which answers the screen draws now: every Ask line whose
// Answer is among them is held, every other one is not, and the cap is
// applied again.
func (m Model) logDrawn(answers []string) Model {
	lines := slices.Clone(m.log.lines)
	for i, l := range lines {
		if l.Lane == LaneAsk {
			lines[i].Held = slices.Contains(answers, l.Answer)
		}
	}
	m.log.lines = capAsk(lines)
	m.log.drawn = slices.Clone(answers)
	return m
}

// logStanding replaces the large Log's standing lines, one per panel, drawn
// at its end below a dividing line; they are not Log lines and never counted
// by the cap.
func (m Model) logStanding(lines []string) Model {
	m.log.standing = slices.Clone(lines)
	return m
}

// LogLines is everything the Log has said this run, oldest first.
func (m Model) LogLines() []LogLine { return slices.Clone(m.log.lines) }

// Reports are the Log panel's lines' words, oldest first: what the judge
// holds to the old Log while the panel is not drawn.
func (m Model) Reports() []string {
	var out []string
	for _, l := range m.log.lines {
		if l.Lane == LaneNote || l.Lane == LaneError {
			out = append(out, l.Text)
		}
	}
	return out
}
