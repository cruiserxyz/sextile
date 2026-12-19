package screen

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
)

// logScreen is a running screen with the Log on screen and lines in it.
func logScreen(t *testing.T, lines ...string) *chartsDriver {
	t.Helper()
	d, _ := chartsScreen(t, true, nil)
	d.m.st, _ = state.Step(d.m.st, state.StartDone{OK: true})
	d.m = withCharts(t, d.m, "Anna")
	d.m.log = logBuffer{}
	for _, l := range lines {
		d.m = d.m.say(door.GroupChart, l)
	}
	if !d.m.logOnScreen() {
		t.Fatalf("the screen at %dx%d draws no Log", d.m.width, d.m.height)
	}
	return d
}

// `,L` hands the Log the keys, its cursor on the newest line; up and down
// move the cursor, Enter copies its line as the panel shows it, Esc gives the
// keys back. No panel's focus changes on the way.
func TestTheLogTakesTheKeysAndGivesThemBack(t *testing.T) {
	d := logScreen(t, "first", "second", "third")
	focus := d.m.focused()
	var got []string
	d.m.opt.Clipboard = func(text string) error { got = append(got, text); return nil }

	d.key(runes(","), runes("L"))
	if !d.m.logHasKeys() || d.m.logCursor() != 2 {
		t.Fatalf(",L: the Log has the keys %v, cursor %d; want true, 2", d.m.logHasKeys(), d.m.logCursor())
	}
	d.key(tea.KeyMsg{Type: tea.KeyUp}, tea.KeyMsg{Type: tea.KeyEnter})
	if len(got) != 1 || got[0] != "Chart     second" {
		t.Fatalf("Enter on the second line copied %q, want \"Chart     second\"", got)
	}
	if n := d.m.st.Notice().Text; n != "Copied" {
		t.Errorf("the key bar says %q, want \"Copied\"", n)
	}
	if last := d.m.Reports()[len(d.m.Reports())-1]; last != "third" {
		t.Errorf("copying one line wrote %q to the Log", last)
	}
	d.key(tea.KeyMsg{Type: tea.KeyEsc})
	if d.m.logHasKeys() || d.m.focused() != focus {
		t.Errorf("Esc: the Log has the keys %v, focus %v; want false, %v", d.m.logHasKeys(), d.m.focused(), focus)
	}
}

// A key the Log does not own gives the keys back and runs from the main
// screen: `3` focuses Bodies.
func TestAKeyNotTheLogsRunsFromTheMainScreen(t *testing.T) {
	d := logScreen(t, "first")
	d.key(runes(","), runes("L"), runes("3"))
	if d.m.logHasKeys() || d.m.focused() != PanelBodies {
		t.Errorf("3 in the Log: the Log has the keys %v, focus %v; want false, Bodies", d.m.logHasKeys(), d.m.focused())
	}
}

// With one line, up and down are still the Log's: the cursor stays on its
// line, the keys stay with the Log, and no panel moves.
func TestOneLineKeepsTheLogsCursorKeys(t *testing.T) {
	d := logScreen(t, "first")
	focus, sit := d.m.focused(), d.m.sit
	d.key(runes(","), runes("L"), tea.KeyMsg{Type: tea.KeyUp}, tea.KeyMsg{Type: tea.KeyDown}, tea.KeyMsg{Type: tea.KeyHome})
	if !d.m.logHasKeys() || d.m.logCursor() != 0 || d.m.focused() != focus {
		t.Errorf("up, down, home on one line: the Log has the keys %v, cursor %d, focus %v; want true, 0, %v", d.m.logHasKeys(), d.m.logCursor(), d.m.focused(), focus)
	}
	if !reflect.DeepEqual(d.m.sit, sit) {
		t.Error("up, down, home on one line moved the sitting")
	}
}

// `,y` with the Log holding the keys copies all its lines and says so; the
// Log keeps the keys.
func TestCopyInTheLogTakesAllItsLines(t *testing.T) {
	d := logScreen(t, "first", "second")
	var got []string
	d.m.opt.Clipboard = func(text string) error { got = append(got, text); return nil }
	d.key(runes(","), runes("L"), runes(","), runes("y"))
	if len(got) != 1 || got[0] != "Chart     first\nChart     second" {
		t.Fatalf(",y copied %q", got)
	}
	if last := d.m.Reports()[len(d.m.Reports())-1]; last != "2 lines copied" {
		t.Errorf("the Log says %q, want \"2 lines copied\"", last)
	}
	if !d.m.logHasKeys() {
		t.Error(",y took the keys from the Log")
	}
}

// An empty Log with the keys says it has nothing yet; up, which it cannot
// use, gives the keys back.
func TestAnEmptyLogSaysSo(t *testing.T) {
	d := logScreen(t)
	d.key(runes(","), runes("L"))
	if !strings.Contains(ansi.Strip(d.m.View()), logEmptyLine) {
		t.Errorf("the empty Log with the keys does not say %q", logEmptyLine)
	}
	d.key(tea.KeyMsg{Type: tea.KeyUp})
	if d.m.logHasKeys() {
		t.Error("up in the empty Log kept the keys there")
	}
}

// logPanelText is the Log panel's rows as drawn, inside its border.
func logPanelText(t *testing.T, m Model) []string {
	t.Helper()
	r, ok := m.layout().rects[PanelLog]
	if !ok {
		t.Fatal("no Log panel in the layout")
	}
	view := strings.Split(ansi.Strip(m.View()), "\n")
	var out []string
	for y := r.y + 1; y < r.y+r.h-1 && y < len(view); y++ {
		out = append(out, ansi.Cut(view[y], r.x+1, r.x+r.w-1))
	}
	return out
}

// A Log line longer than its row carries on below, under its words, and is
// never cut: every word is drawn, in order, the group once, no "…". With the
// keys the cursor's line is drawn whole, and down moves by lines.
func TestALongLogLineWrapsUnderItsWordsAndIsNeverCut(t *testing.T) {
	long := "Anna was not opened, its file kept changing while it was read and the words of this line go on well past the room of one row in the Log panel"
	d := logScreen(t, long, "short")
	for _, keys := range []bool{false, true} {
		if keys {
			d.key(runes(","), runes("L"), tea.KeyMsg{Type: tea.KeyUp})
		}
		rows := logPanelText(t, d.m)
		head := slices.IndexFunc(rows, func(r string) bool { return strings.Contains(r, "Chart     Anna was") })
		if head < 0 {
			t.Fatalf("keys %v: no row starts the long line:\n%s", keys, strings.Join(rows, "\n"))
		}
		at := ansi.StringWidth(rows[head][:strings.Index(rows[head], "Anna")])
		var words []string
		k := head
		for ; k < len(rows) && !strings.Contains(rows[k], "short"); k++ {
			if k > head && strings.TrimSpace(ansi.Cut(rows[k], 0, at)) != "" {
				t.Errorf("keys %v: continuation row %q is not under the words (column %d)", keys, rows[k], at)
			}
			words = append(words, strings.Fields(ansi.Cut(rows[k], at, ansi.StringWidth(rows[k])))...)
		}
		if k == head+1 || k == len(rows) {
			t.Fatalf("keys %v: the long line took one row, or the next line is gone:\n%s", keys, strings.Join(rows, "\n"))
		}
		if got := strings.Join(words, " "); got != long {
			t.Errorf("keys %v: the line reads %q, want %q", keys, got, long)
		}
		if strings.Contains(strings.Join(rows, "\n"), "…") {
			t.Errorf("keys %v: a row is cut:\n%s", keys, strings.Join(rows, "\n"))
		}
	}
	if d.m.logCursor() != 0 {
		t.Fatalf("up from the newest line: cursor %d, want 0", d.m.logCursor())
	}
	d.key(tea.KeyMsg{Type: tea.KeyDown})
	if d.m.logCursor() != 1 {
		t.Errorf("down from the long line: cursor %d, want 1", d.m.logCursor())
	}
}

// With the keys the cursor's line is drawn whole where the window holds it:
// `,L` on a long newest line under short ones shows every row of it, and page
// down from the top reaches it without stopping on a line it already holds.
func TestTheLogsCursorLineIsDrawnWhole(t *testing.T) {
	d := logScreen(t, "one", "two", "three", "four")
	vis := d.m.logVisible()
	room := d.m.logRoom(d.m.layout().rects[PanelLog].w, d.m.style())
	words := strings.Repeat("word ", (room*(vis-1))/5+1)
	d.m = d.m.say(door.GroupChart, strings.TrimSpace(words))
	d.key(runes(","), runes("L"))
	if rows := len(d.m.logPanelRows(d.m.style())[4]); rows < 2 || rows > vis {
		t.Fatalf("the long line takes %d rows of %d; the test wants it wrapped and fitting", rows, vis)
	}
	shown := strings.Join(logPanelText(t, d.m), "\n")
	if got, want := strings.Count(shown, "word"), strings.Count(words, "word"); got != want {
		t.Errorf("the cursor's line shows %d of its %d words:\n%s", got, want, shown)
	}
	d.key(tea.KeyMsg{Type: tea.KeyHome})
	for range 5 {
		d.key(tea.KeyMsg{Type: tea.KeyPgDown})
	}
	if d.m.logCursor() != 4 {
		t.Errorf("page down from the top stops on line %d, want the newest, 4", d.m.logCursor())
	}
	// A line taller than the window: page down moves on past it.
	tall := logScreen(t, "one")
	tall.m = tall.m.say(door.GroupChart, strings.TrimSpace(strings.Repeat("word ", (room*(vis+1))/5)))
	tall.m = tall.m.say(door.GroupChart, "two")
	tall.key(runes(","), runes("L"), tea.KeyMsg{Type: tea.KeyHome})
	for range 3 {
		tall.key(tea.KeyMsg{Type: tea.KeyPgDown})
	}
	if tall.m.logCursor() != 2 {
		t.Errorf("page down past a line taller than the window stops on line %d, want 2", tall.m.logCursor())
	}
}

// A word wider than a Log row, or one Wrap leaves a cell over at a hyphen, is
// broken inside it: no row is wider than its room, and nothing is lost.
func TestALogRowIsNeverWiderThanItsRoom(t *testing.T) {
	const room = 56
	for _, words := range []string{"-" + strings.Repeat("x", 56), strings.Repeat("y", 130), "a " + strings.Repeat("z-", 40)} {
		pieces := logPieces(words, room)
		for _, p := range pieces {
			if w := ansi.StringWidth(p); w > room {
				t.Errorf("%q: a row of %d cells, room %d", words, w, room)
			}
		}
		if got := strings.ReplaceAll(strings.Join(pieces, ""), " ", ""); got != strings.ReplaceAll(words, " ", "") {
			t.Errorf("%q drawn as %q", words, pieces)
		}
	}
}

// Page down onto a line that wraps holds the line whole in the window.
func TestPageDownOntoAWrappedLineShowsItWhole(t *testing.T) {
	d := logScreen(t, "one", "two", "three")
	room := d.m.logRoom(d.m.layout().rects[PanelLog].w, d.m.style())
	words := strings.TrimSpace(strings.Repeat("word ", room/5+2))
	d.m = d.m.say(door.GroupChart, words)
	d.m = d.m.say(door.GroupChart, "four")
	d.key(runes(","), runes("L"), tea.KeyMsg{Type: tea.KeyHome}, tea.KeyMsg{Type: tea.KeyPgDown})
	if d.m.logCursor() != 3 {
		t.Fatalf("page down from the top: line %d, want the wrapped one, 3", d.m.logCursor())
	}
	shown := strings.Join(logPanelText(t, d.m), "\n")
	if got, want := strings.Count(shown, "word"), strings.Count(words, "word"); got != want {
		t.Errorf("the cursor's line shows %d of its %d words:\n%s", got, want, shown)
	}
}

// Without colour an error's continuation rows stand under its words, not
// under its "! ".
func TestAnErrorsContinuationStandsUnderItsWords(t *testing.T) {
	rows := renderPanelLine(LogLine{Group: door.GroupChart, Lane: LaneError, Text: strings.Repeat("word ", 20)}, 30, Config{Color: ColorNever})
	if len(rows) < 2 {
		t.Fatalf("not wrapped: %q", rows)
	}
	at := strings.Index(rows[0], "word")
	for _, r := range rows {
		if w := ansi.StringWidth(r); w > logGroupCells+1+30 {
			t.Errorf("row %q is %d cells, more than its room", r, w)
		}
	}
	for _, r := range rows[1:] {
		if strings.Index(r, "word") != at {
			t.Errorf("continuation %q starts at %d, the words at %d", r, strings.Index(r, "word"), at)
		}
	}
}
