package screen

import (
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
)

// consoleScreen is logScreen with Ask lines of two actions and the standing
// lines in the buffer: a note, two commands of one action (the second
// failed), a note, a line in words of a second action.
func consoleScreen(t *testing.T) *chartsDriver {
	t.Helper()
	d := logScreen(t, "first")
	d.m = d.m.logAsk(LogLine{Action: 1, Of: "Next chart", Text: "astrolog -qa 1 2 2026"})
	d.m = d.m.logAsk(LogLine{Action: 1, Of: "Next chart", Text: "astrolog -qb 2", Failed: true})
	d.m = d.m.say(door.GroupChart, "between")
	d.m = d.m.logAsk(LogLine{Action: 2, Of: "Open chart Anna", Text: "The sky, May 2026", Words: true})
	return d
}

// consoleRows are the console's rows on screen, as plain text, the border's
// sides and the cursor column left out.
func consoleRows(t *testing.T, m Model) []string {
	t.Helper()
	r, ok := m.consoleRect()
	if !ok {
		t.Fatal("no console rectangle")
	}
	view := strings.Split(ansi.Strip(m.View()), "\n")
	var out []string
	for y := r.y + 1; y < r.y+r.h-1 && y < len(view); y++ {
		row := []rune(view[y])
		if r.x+r.w > len(row) {
			continue
		}
		out = append(out, strings.TrimSpace(string(row[r.x+1:r.x+r.w-1])))
	}
	return out
}

// The console shows every line in the order said: notes as the panel draws
// them, the commands under one sentence, each action's lines under its title
// once, a failed call behind "!", the standing lines last below a dividing
// line.
func TestTheConsoleShowsEveryLineInOrder(t *testing.T) {
	d := consoleScreen(t)
	d.key(runes(","), runes("L"), runes("l"))
	if !d.m.consoleHasKeys() {
		t.Fatalf("`l` in the Log: mode %v, want the console", d.m.st.Mode())
	}
	want := []string{
		"Chart     first",
		consoleCommandsLine,
		"Next chart",
		"astrolog -qa 1 2 2026",
		"! astrolog -qb 2",
		"Chart     between",
		"Open chart Anna",
		"The sky, May 2026",
		"─",
		"Chart: Anna, tropical, Placidus",
		"Details: Anna",
	}
	rows := consoleRows(t, d.m)
	at := 0
	for _, row := range rows {
		if at < len(want) && strings.HasPrefix(row, want[at]) {
			at++
		}
	}
	if at < len(want) {
		t.Fatalf("the console's rows lack %q in order:\n%s", want[at], strings.Join(rows, "\n"))
	}
	for _, once := range []string{consoleCommandsLine, "Next chart"} {
		if n := strings.Count(strings.Join(rows, "\n"), once); n != 1 {
			t.Errorf("%q is drawn %d times, want once", once, n)
		}
	}
}

// Enter copies the cursor's line: a command its Text, untouched; a note as
// the panel copies it. `,y` copies every line, the standing lines not.
func TestTheConsoleCopiesACommandUntouched(t *testing.T) {
	d := consoleScreen(t)
	var got []string
	d.m.opt.Clipboard = func(text string) error { got = append(got, text); return nil }
	d.key(runes(","), runes("L"), runes("l"))
	d.key(tea.KeyMsg{Type: tea.KeyUp}, tea.KeyMsg{Type: tea.KeyUp}, tea.KeyMsg{Type: tea.KeyEnter})
	d.key(tea.KeyMsg{Type: tea.KeyUp}, tea.KeyMsg{Type: tea.KeyEnter})
	want := []string{"astrolog -qb 2", "astrolog -qa 1 2 2026"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Enter on the two commands copied %q, want %q", got, want)
	}
	d.key(runes(","), runes("y"))
	all := strings.Split(got[len(got)-1], "\n")
	if len(all) != len(consoleScreen(t).m.log.lines) || strings.Contains(got[len(got)-1], "Chart: Anna, tropical") {
		t.Errorf("`,y` in the console copied %q", all)
	}
}

// The console gives the keys back where they were: Esc and `l` to the Log
// when it was opened from there, Esc to the main screen otherwise; a panel's
// digit leaves for that panel; any other key does nothing.
func TestTheConsoleGivesTheKeysBack(t *testing.T) {
	d := consoleScreen(t)
	focus := d.m.focused()
	d.key(runes(","), runes("L"), runes("l"), tea.KeyMsg{Type: tea.KeyEsc})
	if !d.m.logHasKeys() {
		t.Errorf("Esc in a console opened from the Log: mode %v, want the Log", d.m.st.Mode())
	}
	d.key(runes("l"), runes("l"))
	if !d.m.logHasKeys() {
		t.Errorf("`l` in a console opened from the Log: mode %v, want the Log", d.m.st.Mode())
	}
	d.key(tea.KeyMsg{Type: tea.KeyEsc})
	tm, _ := d.m.runCommand(keys.BindingConsole)
	d.m = tm.(Model)
	sit := d.m.sit
	d.key(runes("x"), runes("l"), runes("J"))
	if !d.m.consoleHasKeys() || !reflect.DeepEqual(d.m.sit, sit) || d.m.focused() != focus {
		t.Errorf("keys not the console's: mode %v, focus %v; want the console, %v, nothing changed", d.m.st.Mode(), d.m.focused(), focus)
	}
	d.key(tea.KeyMsg{Type: tea.KeyEsc})
	if d.m.st.Mode() != state.Normal {
		t.Errorf("Esc in a console opened from the main screen: mode %v, want normal", d.m.st.Mode())
	}
	d.m = d.m.openConsole()
	d.key(runes("3"))
	if d.m.st.Mode() != state.Normal || d.m.focused() != PanelBodies {
		t.Errorf("3 in the console: mode %v, focus %v; want normal, Bodies", d.m.st.Mode(), d.m.focused())
	}
}

// The console draws the buffer as it is: a line said while it is open is
// drawn at its end, and the cursor stays on its line.
func TestTheConsoleShowsALineSaidWhileOpen(t *testing.T) {
	d := consoleScreen(t)
	d.key(runes(","), runes("L"), runes("l"), tea.KeyMsg{Type: tea.KeyUp})
	cur := d.m.cursorOf(d.m.list())
	d.m = d.m.say(door.GroupChart, "later")
	if c := d.m.cursorOf(d.m.list()); c != cur {
		t.Errorf("a line said moved the cursor from %d to %d", cur, c)
	}
	d.key(runes("G"))
	if rows := consoleRows(t, d.m); !strings.Contains(strings.Join(rows, "\n"), "Chart     later") {
		t.Errorf("the console lacks the line said while it was open:\n%s", strings.Join(rows, "\n"))
	}
}
