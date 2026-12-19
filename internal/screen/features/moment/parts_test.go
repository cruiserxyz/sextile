package moment

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/screen/door"
)

// keysOf are the keys of a script: `<name>` is a named key, anything else a
// typed character.
func keysOf(t *testing.T, script string) []tea.KeyMsg {
	t.Helper()
	named := map[string]tea.KeyMsg{"tab": {Type: tea.KeyTab}, "stab": {Type: tea.KeyShiftTab}, "left": {Type: tea.KeyLeft},
		"right": {Type: tea.KeyRight}, "up": {Type: tea.KeyUp}, "down": {Type: tea.KeyDown}, "bs": {Type: tea.KeyBackspace},
		"space": {Type: tea.KeySpace, Runes: []rune(" ")}}
	var out []tea.KeyMsg
	for i := 0; i < len(script); i++ {
		if script[i] != '<' {
			out = append(out, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(script[i : i+1])})
			continue
		}
		j := i + 1
		for script[j] != '>' {
			j++
		}
		k, ok := named[script[i+1:j]]
		if !ok {
			t.Fatalf("no key %q", script[i+1:j])
		}
		out, i = append(out, k), j
	}
	return out
}

// Each key does its one thing to the part under the cursor, from
// 2026-11-20 10:05 with the cursor on the year.
func TestMomentParts(t *testing.T) {
	was := partsOf(astrolog.Fields{Year: 2026, Month: 11, Day: 20, Hour: 10, Minute: 5})
	for _, c := range []struct {
		script, want string
		at           part
	}{
		{"", "2026-11-20 10:05", year},
		{"1987", "1987-11-20 10:05", month},
		{"19", "19__-11-20 10:05", year},
		{"19<tab>", "0019-11-20 10:05", month},
		{"1987-03-14 16:30", "1987-03-14 16:30", minute},
		{"1987-3-4 6:5", "1987-03-04 06:5_", minute},
		{"198703141630", "1987-03-14 16:30", minute},
		{"198703141630:45", "1987-03-14 16:30", minute},
		{"-0044-03-15 12:00", "-0044-03-15 12:00", minute},
		{"-44-03-15<space>12:00", "-0044-03-15 12:00", minute},
		{"--44", "-44__-11-20 10:05", year},
		{"-", "-____-11-20 10:05", year},
		{"<tab>-", "2026-11-20 10:05", month},
		{"<tab>:", "2026-11-20 10:05", month},
		{"<tab><space>", "2026-11-20 10:05", month},
		{"<tab>1-", "2026-01-20 10:05", day},
		{"<tab><tab><stab>", "2026-11-20 10:05", month},
		{"<right><right><left>", "2026-11-20 10:05", month},
		{"<stab>", "2026-11-20 10:05", year},
		{"<tab><tab><tab><tab><tab><tab>", "2026-11-20 10:05", minute},
		{"<up>", "2027-11-20 10:05", year},
		{"<down><down>", "2024-11-20 10:05", year},
		{"<up>1", "1___-11-20 10:05", year},
		{"<tab><up><up><up>", "2026-12-20 10:05", month},
		{"202402<left><down>", "2024-01-20 10:05", month},
		{"202402<up><up><up><up><up><up><up><up><up><up><up>", "2024-02-29 10:05", day},
		{"<bs>", "____-11-20 10:05", year},
		{"<bs><bs>", "____-11-20 10:05", year},
		{"<tab><bs>", "2026-__-20 10:05", month},
		{"<tab><bs><bs>", "2026-__-20 10:05", year},
		{"<tab><bs><up>", "2026-11-20 10:05", month},
		{"9999<left><up>", "9999-11-20 10:05", year},
		{"-4712<left><down>", "-4712-11-20 10:05", year},
		{"0000<left><down>", "-0001-11-20 10:05", year},
		{"qQjk?,/ab", "2026-11-20 10:05", year},
	} {
		var p door.Popup = Popup{was: was, field: field{parts: was}}
		for _, k := range keysOf(t, c.script) {
			p = p.Update(door.Facts{}, 1, k, &door.Act{})
		}
		got := p.(Popup).field
		if s := wholeOf(got.parts); s != c.want || got.at != c.at {
			t.Errorf("%q: %s on the %s, want %s on the %s", c.script, s, names[got.at], c.want, names[c.at])
		}
	}
}

// The year BC and the calendar stand beside the date, each by its own rule.
func TestMomentNote(t *testing.T) {
	for date, want := range map[[3]int]string{
		{-44, 3, 15}: "(45 BC, Julian)", {0, 1, 1}: "(1 BC, Julian)", {1, 1, 1}: "(Julian)", {1500, 6, 1}: "(Julian)",
		{1582, 10, 4}: "(Julian)", {1582, 10, 10}: "", {1582, 10, 15}: "", {1582, 11, 1}: "", {1987, 3, 14}: "",
	} {
		v := partsOf(astrolog.Fields{Year: date[0], Month: date[1], Day: date[2]})
		if got := note(v); got != want {
			t.Errorf("%v: %q, want %q", date, got, want)
		}
	}
	if got := note(parts{"1582", "", "20", "10", "00"}); got != "" {
		t.Errorf("1582 with no month is called %q", got)
	}
}
