package screen

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/features/moment"
	"github.com/cruiserxyz/sextile/internal/screen/features/sessions"
	"github.com/cruiserxyz/sextile/internal/screen/features/timeline"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

var ctrlD = tea.KeyMsg{Type: tea.KeyCtrlD}

// momentScreen is the screen at now in Berlin with Go to a moment open.
// Its colours are off, so brackets mark the part under the cursor.
func momentScreen(t *testing.T, now time.Time) *driver {
	t.Helper()
	return clockScreen(t, now, offline(Options{Config: Config{Color: ColorNever}})).openMoment()
}

func (d *driver) openMoment() *driver {
	d.t.Helper()
	d.send(ctrlD)
	if !d.momentOpen() {
		d.t.Fatalf("ctrl+d opened %v", d.popupKinds())
	}
	return d
}

func (d *driver) momentOpen() bool {
	top, ok := d.m.topPopup()
	return ok && top.p.Kind() == moment.Kind
}

// types types s as a terminal hands it over, key by key.
func (d *driver) types(s string) *driver {
	for _, r := range s {
		d.send(keyMsg(string(r)))
	}
	return d
}

// momentLines are the popup's rows as drawn: the parts, and what is under them.
func (d *driver) momentLines() []string {
	d.t.Helper()
	top, ok := d.m.topPopup()
	if !ok {
		d.t.Fatal("no popup is open")
	}
	var out []string
	for _, l := range strings.Split(ansi.Strip(d.m.live(top.p).Box(d.m.facts(), d.m.width, d.m.height)), "\n") {
		if l = strings.TrimSpace(strings.Trim(l, "│|")); l != "" {
			out = append(out, l)
		}
	}
	return out[1 : len(out)-1] // without the edges
}

// under is everything the popup says under the parts, on one line.
func (d *driver) under() string { return strings.Join(d.momentLines()[1:], " ") }

// The popup opens by Ctrl+D and by the Commands key and `d`, whichever key that
// is, on Now's date and time at Now's place. `d` alone steps a day, Ctrl+D in
// Sessions still deletes, and with no city the command is refused.
func TestGoToAMomentOpens(t *testing.T) {
	zone := berlinZone(t)
	now := time.Date(2026, 11, 20, 23, 5, 45, 0, zone)
	want := "Date  [2026]-11-20   Time  23:05"
	t.Run("ctrl+d", func(t *testing.T) {
		d := momentScreen(t, now)
		if got := d.momentLines()[0]; got != want {
			t.Errorf("it opens on %q, want %q", got, want)
		}
	})
	t.Run("the Commands key and d", func(t *testing.T) {
		for _, leader := range []string{",", ";"} {
			d := clockScreen(t, now, offline(Options{}))
			if leader != "," {
				d.m.held = settingsOf(t, "version = 1\n[keys]\nleader = \";\"\n")
			}
			d.send(keyMsg(leader)).send(keyMsg("d"))
			if !d.momentOpen() {
				t.Errorf("%sd opened %v", leader, d.popupKinds())
			}
		}
	})
	t.Run("d alone", func(t *testing.T) {
		d := clockScreen(t, now, offline(Options{}))
		d.key("d")
		if len(d.popupKinds()) != 0 || !d.m.sit.Target().Equal(now.AddDate(0, 0, 1)) {
			t.Errorf("d went to %v with %v open", d.m.sit.Target(), d.popupKinds())
		}
	})
	t.Run("ctrl+d in Sessions", func(t *testing.T) {
		d := openerOf(t, sessions.KindDelete).model()
		if got := kinds(d); got[len(got)-1] != sessions.KindDelete {
			t.Errorf("ctrl+d in Sessions opened %v", got)
		}
	})
	t.Run("with an opened chart under the cursor", func(t *testing.T) {
		d := clockScreen(t, now, offline(Options{Config: Config{Color: ColorNever}}))
		d.m = withCharts(t, d.m, "Anna")
		if id := d.m.sit.Scene().Cursor.Chart.Name; id != "Anna" {
			t.Fatalf("fixture: the cursor is on %q", id)
		}
		if got := d.openMoment().momentLines()[0]; got != want {
			t.Errorf("it opens on %q, want Now's %q", got, want)
		}
	})
	t.Run("in the year 10000", func(t *testing.T) {
		d := momentScreen(t, time.Date(10000, 1, 1, 12, 0, 0, 0, zone))
		if got := d.momentLines()[0]; got != "Date  [10000]-01-01   Time  12:00" {
			t.Errorf("it opens on %q", got)
		}
		d.types("1")
		if got := d.momentLines()[0]; got != "Date  [1___]-01-01  (Julian)   Time  12:00" {
			t.Errorf("a digit makes it %q", got)
		}
	})
	t.Run("with no city", func(t *testing.T) {
		m := New(offline(Options{}))
		m.width, m.height = 132, 40
		if why := m.blocked(keys.BindingGoToMoment); why == "" {
			t.Error("with no city nothing refuses the command")
		}
		next, _ := m.Update(ctrlD)
		if got := kinds(next.(Model)); len(got) != 0 {
			t.Errorf("with no city ctrl+d opened %v", got)
		}
	})
}

// A date and time pasted as written, and one read from the terminal in one
// burst, fill the five parts.
func TestGoToAMomentTakesAPaste(t *testing.T) {
	now := time.Date(2026, 11, 20, 10, 5, 0, 0, berlinZone(t))
	for _, paste := range []bool{true, false} {
		d := momentScreen(t, now)
		d.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("1987-03-14 16:30"), Paste: paste})
		if got := d.momentLines()[0]; got != "Date  1987-03-14   Time  16:[30]" {
			t.Errorf("paste %v: %q", paste, got)
		}
	}
}

// The line under the parts is the moment as the Chart panel words it once
// Enter has gone there: its date, clock, zone and place.
func TestMomentPreview(t *testing.T) {
	now := time.Date(2026, 11, 20, 10, 5, 0, 0, berlinZone(t))
	for _, c := range []struct{ typed, parts, line string }{
		{"1987-03-14 16:30", "Date  1987-03-14   Time  16:[30]", "Sat Mar 14, 1987  16:30:00  +1  Berlin, DE"},
		{"-0044-03-15 12:00", "Date  -0044-03-15  (45 BC, Julian)   Time  12:[00]", ""},
		{"1500-06-01 08:00", "Date  1500-06-01  (Julian)   Time  08:[00]", ""},
		{"2026-10-25 02:30", "Date  2026-10-25   Time  02:[30]", "Sun Oct 25, 2026  2:30:00  +2 DT  Berlin, DE"},
	} {
		d := momentScreen(t, now)
		d.types(c.typed)
		lines := d.momentLines()
		if lines[0] != c.parts {
			t.Errorf("%s: the parts read %q, want %q", c.typed, lines[0], c.parts)
		}
		if c.line != "" && lines[1] != c.line {
			t.Errorf("%s: the line reads %q, want %q", c.typed, lines[1], c.line)
		}
		d.send(enterKey).settle()
		row := strings.Join(strings.Fields(floatingChartRow(t, d.m)), " ")
		if shown := strings.Join(strings.Fields(lines[1]), " "); !strings.Contains(row, shown) {
			t.Errorf("%s: the popup showed %q, the Chart panel shows %q", c.typed, shown, row)
		}
		if twice := strings.Contains(strings.Join(lines, " "), "[02:30] This time came twice; this is the first"); twice != (c.typed[:7] == "2026-10") {
			t.Errorf("%s: said to come twice: %v (%q)", c.typed, twice, lines)
		}
	}
}

// The line follows the clock setting, names a place with no name by its
// coordinates, and is worked out for the last day of a leap year far ahead.
func TestMomentPreviewElsewhere(t *testing.T) {
	now := time.Date(2026, 11, 20, 10, 5, 0, 0, berlinZone(t))
	unnamed := &location.PlaceInfo{Country: "DE", Lat: 52.52, Lon: 13.405, TZ: "Europe/Berlin"}
	for _, c := range []struct {
		name, settings string
		place          *location.PlaceInfo
		typed, line    string
	}{
		{"12 hours", "version = 1\n[clock]\nhours = 12\ndates = \"day-first\"\n", nil, "1987-03-14 16:30", "Sat 14 Mar 1987  4:30:00pm  +1  Berlin, DE"},
		{"no name", "", unnamed, "1987-03-14 16:30", "Sat Mar 14, 1987  16:30:00  +1  13°24'18\"E 52°31'12\"N"},
		{"31 December 2040", "", nil, "2040-12-31 12:00", "Mon Dec 31, 2040  12:00:00  +1  Berlin, DE"},
		{"45 BC", "", nil, "-0044-03-15 12:00", "Tue Mar 15, -44 Jul  12:00:00  LMT  Berlin, DE"},
	} {
		d := clockScreen(t, now, offline(Options{Config: Config{Color: ColorNever}}))
		if c.settings != "" {
			d.m.held = settingsOf(t, c.settings)
		}
		if c.place != nil {
			d.m, _ = d.m.apply(door.ActOf(func(a *door.Act) { a.Sitting(sitting.PlaceChosen{Place: *c.place}) }))
		}
		if got := d.openMoment().types(c.typed).momentLines()[1]; got != c.line {
			t.Errorf("%s: the line reads %q, want %q", c.name, got, c.line)
		}
	}
}

// Where the parts are no moment the line says why, the key bar does not offer
// Go, and Enter changes nothing.
func TestMomentRefusals(t *testing.T) {
	now := time.Date(2026, 11, 20, 10, 5, 0, 0, berlinZone(t))
	d := momentScreen(t, now)
	if b := bar(d.m); !strings.Contains(b, "Go: <enter>") {
		t.Fatalf("the bar as it opens is %q", b)
	}
	for _, c := range []struct{ typed, why string }{
		{"1987-02-30 16:30", "[1987-02-30] February 1987 has 28 days"},
		{"1987-13-01 16:30", "[1987-13-01] The months are 01 to 12"},
		{"1987-00-01 16:30", "[1987-00-01] The months are 01 to 12"},
		{"1987-04-00 16:30", "[1987-04-00] April 1987 has 30 days"},
		{"1987-04-01 24:00", "[24:00] The hours are 00 to 23"},
		{"1987-04-01 12:60", "[12:60] The minutes are 00 to 59"},
		{"1582-10-10 12:00", "[1582-10-10] In 1582, 4 October was followed by 15 October"},
		{"2026-03-29 02:30", "[2026-03-29 02:30] The clock went from 01:59 to 03:00"},
		{"1893-04-01 00:03", "[1893-04-01 00:03] The clock went from 00:00:07 to 00:06:32"},
		{"-4713-06-01 12:00", "[-4713-06-01] The earliest moment Astrolog can cast is in 4713 BC"},
		{"1987-04-01 1", ""},
	} {
		d.send(escKey)
		d.openMoment().types(c.typed)
		if c.why == "" {
			d.send(tea.KeyMsg{Type: tea.KeyTab}).send(tea.KeyMsg{Type: tea.KeyBackspace})
			c.why = "[01:__] The minute is empty"
		}
		if !strings.Contains(c.why, "_") {
			c.why = term.ErrorLinePrefix + c.why // a failure, with colours off
		}
		if got := d.under(); got != c.why {
			t.Errorf("%s: %q, want %q", c.typed, got, c.why)
		}
		if b := bar(d.m); strings.Contains(b, "Go") || !strings.Contains(b, "Cancel: <esc>") {
			t.Errorf("%s: the bar is %q", c.typed, b)
		}
		d.send(enterKey)
		if !d.momentOpen() || !d.m.sit.Target().Equal(now) || !d.m.sit.FollowsClock() {
			t.Errorf("%s: Enter left %v open with Now wanted at %v", c.typed, d.popupKinds(), d.m.sit.Target())
		}
	}
}

// Enter moves Now as a step in time does: cast there, the Timeline's filter
// ended and its cursor on the event nearest, the popup closed. Unchanged parts
// and Esc move nothing: Now keeps its second and the clock.
func TestGoToAMomentMovesNow(t *testing.T) {
	zone := berlinZone(t)
	now := time.Date(2026, 11, 20, 10, 5, 45, 0, zone)
	t.Run("another moment", func(t *testing.T) {
		d, _ := timelineOn(t, now)
		d.key("/").types("Sun")
		d.send(enterKey).settle()
		if line := timeline.Query(d.m.facts()); line != "Sun" {
			t.Fatalf("fixture: the filter is %q", line)
		}
		d.openMoment().types("2026-06-14 16:30")
		d.send(enterKey).settle()
		want := time.Date(2026, 6, 14, 16, 30, 0, 0, zone)
		if len(d.popupKinds()) != 0 || !d.m.sit.Target().Equal(want) || !d.m.sit.Moment().Equal(want) || d.m.sit.FollowsClock() {
			t.Errorf("Enter: %v open, Now wanted at %v, cast at %v, following %v", d.popupKinds(), d.m.sit.Target(), d.m.sit.Moment(), d.m.sit.FollowsClock())
		}
		if line := timeline.Query(d.m.facts()); line != "" {
			t.Errorf("the Timeline's filter is still %q", line)
		}
		row := paintTimeline(t, d.m).row
		d.key("k")
		if up := paintTimeline(t, d.m).row; row.Instant.Before(want) || up.Group == nil && !up.Instant.Before(want) {
			t.Errorf("the Timeline's cursor is on %q (%v) after %q (%v), want the first event from %v", row.Line, row.Instant, up.Line, up.Instant, want)
		}
	})
	t.Run("the clock at its second showing", func(t *testing.T) {
		second := time.Date(2026, 10, 25, 1, 30, 45, 0, time.UTC) // 2:30 winter time
		d := momentScreen(t, second)
		if got := d.under(); !strings.Contains(got, "2:30:45  +1  Berlin") {
			t.Errorf("the line reads %q", got)
		}
		d.send(enterKey)
		if len(d.popupKinds()) != 0 || !d.m.sit.Target().Equal(second) || !d.m.sit.FollowsClock() {
			t.Errorf("Enter on Now as it is went to %v, following %v", d.m.sit.Target(), d.m.sit.FollowsClock())
		}
	})
	t.Run("changed and changed back", func(t *testing.T) {
		d := momentScreen(t, now)
		d.send(keyMsg("up")).send(keyMsg("down")).send(enterKey)
		if len(d.popupKinds()) != 0 || !d.m.sit.Target().Equal(now) || !d.m.sit.FollowsClock() {
			t.Errorf("Enter went to %v, following %v", d.m.sit.Target(), d.m.sit.FollowsClock())
		}
	})
	// opened at the first 2:05, changed, and left until the second 2:05: the
	// parts changed back are the first, though Now reads the same
	t.Run("the clock comes back to the time it opened on", func(t *testing.T) {
		first := time.Date(2026, 10, 25, 0, 5, 45, 0, time.UTC)
		d, clk := timelineOn(t, first)
		d.openMoment()
		for range 4 {
			d.send(tea.KeyMsg{Type: tea.KeyTab})
		}
		d.types("4")
		*clk = first.Add(time.Hour)
		d.tick()
		d.send(keyMsg("up"))
		if got := d.under(); !strings.Contains(got, "2:05:00  +2 DT") {
			t.Errorf("the line reads %q, want the first 2:05", got)
		}
		d.send(enterKey).settle()
		if want := first.Truncate(time.Minute); !d.m.sit.Target().Equal(want) || d.m.sit.FollowsClock() {
			t.Errorf("Enter went to %v, following %v; want %v", d.m.sit.Target(), d.m.sit.FollowsClock(), want)
		}
	})
	t.Run("esc", func(t *testing.T) {
		d := momentScreen(t, now)
		d.types("1987").send(escKey)
		if len(d.popupKinds()) != 0 || !d.m.sit.Target().Equal(now) || !d.m.sit.FollowsClock() {
			t.Errorf("Esc left %v open, Now at %v", d.popupKinds(), d.m.sit.Target())
		}
	})
	t.Run("the clock moves under it", func(t *testing.T) {
		d, clk := timelineOn(t, now)
		d.openMoment()
		*clk = now.Add(2 * time.Minute)
		d.tick()
		if got := d.momentLines(); got[0] != "Date  2026-11-20   Time  10:07" || !strings.Contains(got[1], "10:07:") {
			t.Errorf("after two minutes it reads %q", got)
		}
	})
	// `5_` typed at the second 2:04 is the first 2:05, and stays it when the
	// clock comes to the second one.
	t.Run("the clock comes to what is being typed", func(t *testing.T) {
		second := time.Date(2026, 10, 25, 1, 4, 55, 0, time.UTC)
		first := time.Date(2026, 10, 25, 0, 5, 0, 0, time.UTC)
		d, clk := timelineOn(t, second)
		d.openMoment()
		for range 4 {
			d.send(tea.KeyMsg{Type: tea.KeyTab})
		}
		d.types("5")
		before := d.under()
		if !strings.Contains(before, "2:05:00  +2 DT") {
			t.Fatalf("fixture: the line reads %q", before)
		}
		*clk = second.Add(10 * time.Second)
		d.tick()
		if got := d.under(); got != before {
			t.Errorf("a tick turned %q into %q", before, got)
		}
		d.send(enterKey).settle()
		if !d.m.sit.Target().Equal(first) || d.m.sit.FollowsClock() {
			t.Errorf("Enter went to %v, following %v; want the first 2:05, %v", d.m.sit.Target(), d.m.sit.FollowsClock(), first)
		}
	})
}

// Labels are in the labels' colour and values are not.
func TestMomentRoles(t *testing.T) {
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(prev) })
	now := time.Date(2026, 11, 20, 10, 5, 0, 0, berlinZone(t))
	d := clockScreen(t, now, offline(Options{})).openMoment()
	label := func(s string) string { return term.KeyStyle.Render(s) }
	failed := func(s string) string { return lipgloss.NewStyle().Foreground(term.ErrorColour).Render(s) }
	if label("x") == failed("x") {
		t.Fatal("fixture: a label and a failure are one colour")
	}
	// red is the label of a date or a time that is none; one not typed out yet
	// is no failure, nor is a time that came twice
	for _, c := range []struct {
		typed              string
		labels, red, plain []string
	}{
		{"-0044-03-15 12:00", []string{"Date", "Time"}, nil, []string{"03", "15", "(45 BC, Julian)", "Berlin, DE"}},
		{"1987-02-30 16:30", []string{"Date", "Time"}, []string{"[1987-02-30]"}, []string{"February 1987 has 28 days"}},
		{"1987-02-30 1", []string{"Date", "Time"}, []string{"[1987-02-30]"}, []string{"February 1987 has 28 days"}},
		{"1987-0", []string{"Date", "Time", "[1987-0_-20]"}, nil, []string{"The months are 01 to 12"}},
		{"2026-10-25 02:30", []string{"Date", "Time", "[02:30]"}, nil, []string{"This time came twice"}},
	} {
		d.send(escKey)
		d.openMoment().types(c.typed)
		top, _ := d.m.topPopup()
		box := d.m.live(top.p).Box(d.m.facts(), d.m.width, d.m.height)
		for _, s := range c.labels {
			if !strings.Contains(box, label(s)) {
				t.Errorf("%s: %q is not in the labels' colour:\n%q", c.typed, s, box)
			}
		}
		for _, s := range c.red {
			if !strings.Contains(box, failed(s)) {
				t.Errorf("%s: %q is not in the colour of a failure:\n%q", c.typed, s, box)
			}
		}
		for _, s := range c.plain {
			if strings.Contains(box, label(s)) || strings.Contains(box, failed(s)) || !strings.Contains(box, s) {
				t.Errorf("%s: %q is no plain value:\n%q", c.typed, s, box)
			}
		}
		if strings.Contains(box, "["+"00]") {
			t.Errorf("%s: brackets mark the part where colours are on", c.typed)
		}
	}
}

// The popup is whole in the smallest window and in wider ones.
func TestMomentFrames(t *testing.T) {
	now := time.Date(2026, 11, 20, 10, 5, 0, 0, berlinZone(t))
	for _, size := range [][2]int{{66, 15}, {80, 24}, {132, 40}} {
		for _, typed := range []string{"1987-03-14 16:30", "-0044-03-15 12:00", "1987-02-30 16:30", "2026-03-29 02:30", "2026-10-25 02:30", "1893-04-01 00:03", "-4713-06-01 12:00"} {
			d := momentScreen(t, now)
			d.m.width, d.m.height = size[0], size[1]
			d.types(typed)
			frame := ansi.Strip(d.m.View())
			for _, l := range d.momentLines() {
				if !strings.Contains(frame, l) || strings.Contains(l, "…") {
					t.Errorf("%dx%d %s: %q is not whole on screen", size[0], size[1], typed, l)
				}
			}
			if b := bar(d.m); !strings.Contains(b, "Cancel: <esc>") || !strings.Contains(b, "Change: <up>/<down>") {
				t.Errorf("%dx%d %s: the bar is %q", size[0], size[1], typed, b)
			}
			if testing.Verbose() && (size[0] == 66 || typed[:4] == "1987") {
				t.Logf("%dx%d %s\n%s", size[0], size[1], typed, frame)
			}
		}
	}
}

// The longest refusal, of a day a place never had, is whole in the smallest
// window, both sides of the jump included.
func TestMomentSkippedDayFrame(t *testing.T) {
	d := clockScreen(t, time.Date(2026, 11, 20, 10, 5, 0, 0, time.UTC), offline(Options{Config: Config{Color: ColorNever}}))
	d.m, _ = d.m.apply(door.ActOf(func(a *door.Act) {
		a.Sitting(sitting.PlaceChosen{Place: location.PlaceInfo{Name: "Apia", Country: "WS", Lat: -13.8333, Lon: -171.7333, TZ: "Pacific/Apia"}})
	}))
	d.m.width, d.m.height = 66, 15
	d.openMoment().types("2011-12-30 12:00")
	const want = "! [2011-12-30 12:00] The clock went from 2011-12-29 23:59 to 2011-12-31 00:00"
	if got := d.under(); got != want {
		t.Errorf("under the parts: %q, want %q", got, want)
	}
	frame := ansi.Strip(d.m.View())
	for _, l := range d.momentLines() {
		if !strings.Contains(frame, l) {
			t.Errorf("%q is not whole on screen:\n%s", l, frame)
		}
	}
}

// A zone that is not known is refused as a failure, though its name has the
// sign of a digit still to type.
func TestMomentUnknownZone(t *testing.T) {
	d := clockScreen(t, time.Date(2026, 11, 20, 10, 5, 0, 0, time.UTC), offline(Options{Config: Config{Color: ColorNever}}))
	d.m, _ = d.m.apply(door.ActOf(func(a *door.Act) {
		a.Sitting(sitting.PlaceChosen{Place: location.PlaceInfo{Name: "Port of Spain", Country: "TT", Lat: 10.65, Lon: -61.5167, TZ: "America/Port_of_Spian"}})
	}))
	d.openMoment().types("1987-03-14 16:30")
	if got, want := d.under(), "! [America/Port_of_Spian] Sextile does not know this time zone"; got != want {
		t.Errorf("under the parts: %q, want %q", got, want)
	}
	if b := bar(d.m); strings.Contains(b, "Go") {
		t.Errorf("the bar is %q", b)
	}
}
