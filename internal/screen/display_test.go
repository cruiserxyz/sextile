package screen

import (
	"context"
	"errors"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/astrologstyle"
	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/features/choosers"
	settingspopup "github.com/cruiserxyz/sextile/internal/screen/features/settings"
	"github.com/cruiserxyz/sextile/internal/screen/features/timeline"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/settings"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// A change made in the settings popup acts at once (decision 0076, UI rule
// B4): the popup writes the file, then puts the value in force through the
// door's Display verb, and every question that prints a time carries the
// clock it was made with.

// clockSpy is a report reader that records the clock each report was asked
// with, and answers with the text of the clock's form.
type clockSpy struct {
	mu     sync.Mutex
	clocks []astrolog.Clock
}

func (c *clockSpy) read(ctx context.Context, _ time.Time, _ location.PlaceInfo, _ question.Lens, req question.RawReportRequest) (string, string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	clock := astrolog.ClockOf(ctx)
	c.clocks = append(c.clocks, clock)
	return "Astrolog 8.00 chart for " + req.Object.Name + "\nclock " + clockName(clock) + "\n", "astrolog -fake", nil
}

func (c *clockSpy) seen() []astrolog.Clock {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]astrolog.Clock(nil), c.clocks...)
}

func clockName(c astrolog.Clock) string {
	h, d := "24h", "month-first"
	if c.Hours == astrolog.Hours12 {
		h = "12h"
	}
	if c.Dates == astrolog.DayFirst {
		d = "day-first"
	}
	return h + "/" + d
}

// settingsFile writes the settings file of the sandbox and reads it as a
// start reads it.
func settingsFile(t *testing.T, text string) settings.Settings {
	t.Helper()
	sessionSandbox(t)
	if err := os.MkdirAll(settings.Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings.Path(), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	s, _, err := settings.Read()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// withHouses is a chart whose Sun stands in house 3 and whose Moon in 9.
func withHouses() question.Result {
	r := chartOf(sun, moon)
	r.Positions[0].House, r.Positions[1].House = 3, 9
	return r
}

// popupScreen is a started screen in the sandbox, its chart text landed, the
// settings popup handed in (unlisted), reports read by read.
func popupScreen(t *testing.T, text string, flags settings.Flags, read func(context.Context, time.Time, location.PlaceInfo, question.Lens, question.RawReportRequest) (string, string, error)) Model {
	t.Helper()
	s := settingsFile(t, text)
	o := offline(Options{Settings: s})
	if read != nil {
		o.Reports = fromText(read)
	}
	o.Unlisted = append(o.Unlisted, settingspopup.Feature(settingspopup.Config{Flags: flags}))
	m := New(o)
	m.width, m.height = 132, 40
	m.sit = textScreen().sit
	m = m.applySettings(s)
	m = answer(wantText(m, 1), 1, false, withHouses())
	m.st, _ = state.Step(m.st, state.StartDone{OK: true})
	return m
}

// openSettings is `,cs`.
func openSettings(t *testing.T, m Model) Model {
	t.Helper()
	return pressAll(t, m, ",", "c", "s")
}

// popupText is the screen with colours off.
func popupText(m Model) string { return ansi.Strip(m.View()) }

// popupWords is the words inside the popup titled title, its rows joined with
// one space: what it says whatever width it wraps at. "" when the popup is not
// drawn.
func popupWords(m Model, title string) string {
	var words []string
	left, right := -1, 0
	for _, line := range strings.Split(popupText(m), "\n") {
		if left < 0 {
			before, box, ok := strings.Cut(line, "╭─"+title+"─")
			if !ok {
				continue
			}
			top, _, _ := strings.Cut(box, "╮")
			left = ansi.StringWidth(before)
			right = left + ansi.StringWidth("╭─"+title+"─"+top)
			continue
		}
		inside := ansi.Cut(line, left, right)
		if strings.HasPrefix(inside, "╰") {
			break
		}
		words = append(words, strings.Fields(strings.TrimLeft(inside, "│├"))...)
	}
	return strings.Join(words, " ")
}

// drawnRow is the popup's row of name and a value matching valueRe: the name
// right-aligned, one space, the value (decision 0083). The name starts the
// match after a space or the box edge, so "Houses" is not "Houses shown as",
// and only padding follows the value, so a drawn origin fails it.
func drawnRow(name, valueRe string) *regexp.Regexp {
	return regexp.MustCompile(`(^|[ │])` + regexp.QuoteMeta(name) + ` ` + valueRe + ` *(│|$)`)
}

// rowOf is the program's row of the setting called words, for the facts of m
// and the flags it was started with: every row, drawn or not, with its origin.
func rowOf(t *testing.T, m Model, flags settings.Flags, words string) settings.Row {
	t.Helper()
	for _, r := range settingspopup.Rows(m.facts(), flags) {
		if r.Words == words {
			return r
		}
	}
	t.Fatalf("the program has no settings row %q", words)
	return settings.Row{}
}

// wantOrigin fails unless the program's row words has this origin.
func wantOrigin(t *testing.T, m Model, flags settings.Flags, words, origin string) {
	t.Helper()
	if got := rowOf(t, m, flags, words).Origin; got != origin {
		t.Errorf("the %s row comes from %q, want %q", words, got, origin)
	}
}

// notDrawn fails when the popup's frame names a row that left it.
func notDrawn(t *testing.T, view, words string) {
	t.Helper()
	if strings.Contains(view, words) {
		t.Errorf("the popup draws %q, a row that left it:\n%s", words, view)
	}
}

const angularityText = "version = 1\n# mine\n[chart]\nhouses_shown_as = \"angularity\"   # kept\n\n[clock]\nhours = 24\n"

// houseColumn is the column Bodies draws for house h in form.
func houseColumn(form panel.HouseForm, h aspect.House) string {
	return panel.HouseColumn(form, h, 0, false, astrologstyle.SGR(""), false)
}

// Enter on "Houses shown as" changes Bodies' house column for the Sun to the
// next form's own mark in the next frame; settings.toml differs in exactly the
// houses_shown_as line, byte for byte; reopening `,cs` shows the new value, which
// the program's row says comes from "your file".
func TestHousesShownAsChangesBodiesAtOnce(t *testing.T) {
	m := popupScreen(t, angularityText, settings.Flags{}, nil)
	was, next := houseColumn(panel.HouseAngularity, 3), houseColumn(panel.HouseQuadrants, 3)
	if was == next {
		t.Fatal("fixture: the two forms draw house 3 alike")
	}
	if got := bodiesRow(m, "Sun"); !strings.Contains(got, was) {
		t.Fatalf("before: the Sun's row %q does not carry the angularity mark %q", got, was)
	}
	m = openSettings(t, m)
	m = pressAll(t, m, "enter", "esc") // "Houses shown as" is the first row
	if got := bodiesRow(m, "Sun"); !strings.Contains(got, next) || strings.Contains(got, was) {
		t.Fatalf("Bodies' house column did not change at once: %q, want the mark %q", got, next)
	}
	if got, want := readFile(t, settings.Path()), strings.Replace(angularityText, `"angularity"`, `"quadrants"`, 1); got != want {
		t.Fatalf("settings.toml after Enter:\n%s\nwant\n%s", got, want)
	}
	m = openSettings(t, m)
	if !drawnRow("Houses shown as", `True quadrants`).MatchString(popupText(m)) {
		t.Fatalf("reopened, the popup does not show the new form:\n%s", popupText(m))
	}
	wantOrigin(t, m, settings.Flags{}, "Houses shown as", "your file")
	if got := rowOf(t, m, settings.Flags{}, "Houses shown as").Value; got != "True quadrants" {
		t.Errorf("the program's row holds %q, want True quadrants", got)
	}
}

// A refused write changes nothing on screen and leaves its foot line.
func TestARefusedWriteDisplaysNothing(t *testing.T) {
	multi := "version = 1\n[chart]\nhouses_shown_as = \"\"\"\nangularity\"\"\"\n"
	m := popupScreen(t, multi, settings.Flags{}, nil)
	was := houseColumn(panel.HouseAngularity, 3)
	m = openSettings(t, m)
	m = pressAll(t, m, "enter")
	if !strings.Contains(popupWords(m, "Settings"), "Not saved: your file writes this setting in a form Sextile does not change") {
		t.Fatalf("the foot line is missing:\n%s", popupText(m))
	}
	m = pressAll(t, m, "esc")
	if got := bodiesRow(m, "Sun"); !strings.Contains(got, was) {
		t.Fatalf("a refused write changed the house column: %q", got)
	}
	if readFile(t, settings.Path()) != multi {
		t.Fatal("the file changed")
	}
}

// pressClock is the popup's Clock row, Enter on it.
func pressClock(t *testing.T, m Model) Model {
	t.Helper()
	return pressAll(t, openSettings(t, m), "down", "enter", "esc")
}

// holdClock is pressClock without settling: the replacement chart answer is
// left on its way, and the popup left open.
func holdClock(t *testing.T, m Model) Model {
	t.Helper()
	for _, k := range []string{",", "c", "s", "down", "enter"} {
		m = deliver(t, m, keyMsg(k))
	}
	return m
}

// The clock to 12 hours with the replacement chart answer held: the report
// on screen is dimmed at once (never bright in the old clock) although its new
// question cannot be asked before the chart text lands; after the release it
// reads in 12 hours; a replacement that fails does not bring the old report
// back.
func TestAReportOfTheOldClockIsNotBrightWhileTheNewOneWaits(t *testing.T) {
	spy := &clockSpy{}
	m := popupScreen(t, angularityText, settings.Flags{}, spy.read)
	q, _, _ := m.textWanted()
	m.textAsk, m.textAsked = q, true // the chart text asked as a running screen has it
	m = pressAll(t, m, "0")
	if look := state.LookOf(m.st, surfaceReport); look != state.LookBright {
		t.Fatalf("fixture: the 24-hour report is %v, want bright", look)
	}
	held := holdClock(t, m)
	if c := held.st.Surfaces()[surfaceText].Content; c.Kind != state.Waiting {
		t.Fatalf("fixture: the chart text does not wait for the new clock: %+v", c)
	}
	if look := state.LookOf(held.st, surfaceReport); look != state.LookDimmed {
		t.Fatalf("with the chart text held the report is %v, want dimmed", look)
	}
	released := settle(t, answer(held, held.st.Surfaces()[surfaceText].Content.Want, false, withHouses()))
	if body, ok := door.Answer[reportAnswer](released.facts(), surfaceReport); !ok || !strings.Contains(body.body.Text, "clock 12h/month-first") || state.LookOf(released.st, surfaceReport) != state.LookBright {
		t.Fatalf("after the release the report is %+v, want the 12-hour one, bright", body)
	}
	w := held.st.Surfaces()[surfaceText].Content.Want
	failed := deliver(t, held, textMsg{answer: state.Answer{Surface: surfaceText, W: w}, err: errors.New("no cast")})
	if look := state.LookOf(failed.st, surfaceReport); look == state.LookBright || look == state.LookBlank {
		t.Fatalf("after the replacement failed the report is %v, want an error or dimmed, never the old one bright", look)
	}
}

// A report the screen keeps while Details shows another tab is no more bright
// in the old clock than the one on screen: after the clock change, with the
// replacement chart answer held, coming back to its tab shows it dimmed; the
// release brings the 12-hour one; a failed replacement never brings it back.
func TestAHiddenReportOfTheOldClockIsNotBrightOnReturn(t *testing.T) {
	spy := &clockSpy{}
	m := popupScreen(t, angularityText, settings.Flags{}, spy.read)
	q, _, _ := m.textWanted()
	m.textAsk, m.textAsked = q, true
	m = pressAll(t, m, "0")
	if look := state.LookOf(m.st, surfaceReport); look != state.LookBright {
		t.Fatalf("fixture: the 24-hour report is %v, want bright", look)
	}
	m = pressAll(t, m, "0") // the report's tab is hidden
	if m.detailsActive() != TabDetailsTimeline {
		t.Fatalf("fixture: Details shows %s, want the Timeline", m.detailsActive())
	}
	held := deliver(t, holdClock(t, m), keyMsg("esc"))
	if c := held.st.Surfaces()[surfaceText].Content; c.Kind != state.Waiting {
		t.Fatalf("fixture: the chart text does not wait for the new clock: %+v", c)
	}
	back := deliver(t, held, keyMsg("0"))
	if back.detailsActive() != TabDetailsReport {
		t.Fatalf("fixture: Details shows %s, want the report", back.detailsActive())
	}
	if look := state.LookOf(back.st, surfaceReport); look == state.LookBright {
		t.Fatalf("back on the report tab the 24-hour report is %v, want dimmed", look)
	}
	w := held.st.Surfaces()[surfaceText].Content.Want
	released := settle(t, answer(back, w, false, withHouses()))
	if body, ok := door.Answer[reportAnswer](released.facts(), surfaceReport); !ok || !strings.Contains(body.body.Text, "clock 12h/month-first") || state.LookOf(released.st, surfaceReport) != state.LookBright {
		t.Fatalf("after the release the report is %+v, want the 12-hour one, bright", body)
	}
	failed := deliver(t, back, textMsg{answer: state.Answer{Surface: surfaceText, W: w}, err: errors.New("no cast")})
	if look := state.LookOf(failed.st, surfaceReport); look == state.LookBright || look == state.LookBlank {
		t.Fatalf("after the replacement failed the report is %v, want an error or dimmed, never the old one bright", look)
	}
}

// The clock to 12 hours: the chart table's time cell reads in 12 hours, the
// Details report is asked again with the 12-hour clock (its question carries
// it, and the Astrolog call pins it), and the 24-hour one is not read again.
func TestTheClockChangesTheCellsAndTheReportAtOnce(t *testing.T) {
	spy := &clockSpy{}
	m := popupScreen(t, angularityText, settings.Flags{}, spy.read)
	m = pressAll(t, m, "0") // the Chart's Influence report
	if got := spy.seen(); len(got) != 1 || got[0] != (astrolog.Clock{}) {
		t.Fatalf("the first report was asked with %v, want the 24-hour clock once", got)
	}
	if view := popupText(m); !strings.Contains(view, " 3:45:00 ") || strings.Contains(view, "3:45:00am") {
		t.Fatalf("before: the time cell is not in 24 hours:\n%s", view)
	}
	m = pressClock(t, m)
	if view := popupText(m); !strings.Contains(view, "3:45:00am") {
		t.Fatalf("the time cell does not read in 12 hours at once:\n%s", view)
	}
	if got := spy.seen(); len(got) != 2 || got[1] != (astrolog.Clock{Hours: astrolog.Hours12}) {
		t.Fatalf("after the change the report was asked with %v, want the 24-hour then the 12-hour clock", got)
	}
	if body, ok := door.Answer[reportAnswer](m.facts(), surfaceReport); !ok || !strings.Contains(body.body.Text, "clock 12h/month-first") {
		t.Fatalf("the report on screen is %+v, want the 12-hour one", body)
	}
}

// The clock to 12 hours on a real Astrolog: the report's call carries the
// 12-hour pin instead of the 24-hour one, and its time line reads am or pm.
func TestTheReportCallPinsTheNewClock(t *testing.T) {
	var mu sync.Mutex
	var commands []string
	read := func(ctx context.Context, when time.Time, place location.PlaceInfo, lens question.Lens, req question.RawReportRequest) (string, string, error) {
		report, command, err := question.ComputeRawReport(ctx, when, place, lens, req)
		mu.Lock()
		commands = append(commands, command)
		mu.Unlock()
		return report.Text, command, err
	}
	d := keepAndPopup(t, displayKeep, settings.Flags{}, nil, read)
	d.key("0") // the Chart's Influence report
	d.press(typed(","), typed("c"), typed("s"), down, enter, esc)
	mu.Lock()
	defer mu.Unlock()
	if len(commands) != 2 || !strings.Contains(commands[0], "=Yt") || strings.Contains(commands[0], "_Yt") || !strings.Contains(commands[1], "_Yt") || strings.Contains(commands[1], "=Yt") {
		t.Fatalf("the Astrolog calls: %q", commands)
	}
	if body, ok := door.Answer[reportAnswer](d.m.facts(), surfaceReport); !ok || !regexp.MustCompile(`\d:\d\d(:\d\d)?[ap]m`).MatchString(body.body.Text) {
		t.Fatalf("the report's time line is not in 12 hours:\n%s", body.body.Text)
	}
}

// Dates to day first: the Chart's date cell reads in the new order at once.
func TestTheDateOrderChangesTheCellsAtOnce(t *testing.T) {
	m := popupScreen(t, angularityText, settings.Flags{}, nil)
	if view := popupText(m); !strings.Contains(view, "Nov 20, 2026") {
		t.Fatalf("before: the date cell is not month first:\n%s", view)
	}
	m = pressAll(t, openSettings(t, m), "down", "down", "enter", "esc")
	if view := popupText(m); !strings.Contains(view, "20 Nov 2026") || strings.Contains(view, "Nov 20, 2026") {
		t.Fatalf("the date cell does not read day first at once:\n%s", view)
	}
}

// The one event the held searches print, as Astrolog prints it in each clock:
// the parser must read both as the same instant.
const (
	timelineLine24 = "Fri 10/ 2/2026 20:54    Moon (Gem) --> Cancer"
	timelineLine12 = "Fri 10/ 2/2026  8:54pm    Moon (Gem) --> Cancer"
)

// clockTimeline is a screen whose Timeline search is held until its clock's
// channel is released; the search prints the event in the clock it was asked
// with and reads it with the real Timeline parser, in the clock its question
// carries. `c` changes the clock to 12 hours through the door.
func clockTimeline(t *testing.T, hold map[astrolog.Clock]chan struct{}, asked *[]astrolog.Clock) (Model, tea.Cmd) {
	t.Helper()
	settingsFile(t, "version = 1\n")
	search := func(ctx context.Context, moment time.Time, _ location.PlaceInfo, lens question.Lens) ([]question.TimelineRow, error) {
		clock := astrolog.ClockOf(ctx)
		*asked = append(*asked, clock)
		<-hold[clock]
		out := timelineLine24
		if clock.Hours == astrolog.Hours12 {
			out = timelineLine12
		}
		rows, err := astrolog.ParseTimeline(out, clock, time.UTC, lens.Registry, lens.AspectRegistry)
		if err != nil {
			return nil, err
		}
		var got []question.TimelineRow
		for _, r := range rows {
			got = append(got, question.TimelineRow{Instant: r.Instant, Line: r.Line})
		}
		return got, nil
	}
	change := door.Feature{Name: "display", Commands: []door.Command{{Key: "c", Run: func(_ door.Facts, a *door.Act) {
		a.Display(door.Display{HouseForm: "angularity", Hours12: true})
	}}}}
	m := New(Options{Unlisted: []door.Feature{timeline.Feature(timeline.Config{Search: listSearch(search)}), change}})
	m.width, m.height = 132, 40
	m.st, _ = state.Step(m.st, state.StartDone{OK: true})
	m = setUp(t, m).attachDetails()
	m = m.reask()
	return m.keepListening()
}

// A Timeline search asked in 24 hours whose answer is held back, the clock
// changed, the old answer then delivered: it is not landed, at no moment; the
// search asked again in 12 hours lands, and its 12-hour line went through the
// real parser (the clock reached it).
func TestAnOldClockTimelineAnswerNeverLands(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		hold := map[astrolog.Clock]chan struct{}{{}: make(chan struct{}, 1), {Hours: astrolog.Hours12}: make(chan struct{}, 1)}
		var asked []astrolog.Clock
		m, _ := clockTimeline(t, hold, &asked)
		synctest.Wait()
		m, _ = keysIn(t, m, "c")
		synctest.Wait()
		hold[astrolog.Clock{}] <- struct{}{} // the old answer is on its way
		hold[astrolog.Clock{Hours: astrolog.Hours12}] <- struct{}{}
		synctest.Wait()
		m.eng.Close()
		for {
			msg := nextAnswer(m.eng)()
			if _, end := msg.(engineEndMsg); end {
				break
			}
			m = deliver(t, m, msg)
			for _, r := range timelineRows(m) {
				if strings.Contains(r.Line, "20:54") {
					t.Fatalf("a row of the old clock landed: %+v", r)
				}
			}
		}
		rows := timelineRows(m)
		if len(rows) != 1 || !strings.Contains(rows[0].Line, "8:54pm") || rows[0].Instant.UTC().Hour() != 20 || rows[0].Instant.UTC().Minute() != 54 {
			t.Fatalf("the list shown is %+v, want the one 12-hour row read as 20:54", rows)
		}
		if len(asked) != 2 || asked[0] != (astrolog.Clock{}) || asked[1] != (astrolog.Clock{Hours: astrolog.Hours12}) {
			t.Fatalf("the searches were asked with %v, want the 24-hour then the 12-hour clock", asked)
		}
	})
}

// A report cached in 24 hours is asked again after the clock changed: the
// reader runs a second time (it is a miss, not a draw from the memory), and
// the old report is not what is shown.
func TestACachedReportOfTheOldClockIsAMiss(t *testing.T) {
	spy := &clockSpy{}
	m := popupScreen(t, angularityText, settings.Flags{}, spy.read)
	m = pressAll(t, m, "0")
	m = pressAll(t, m, "3") // another subject, then back: the first is in memory
	m = pressAll(t, m, "2")
	before := len(spy.seen())
	m = pressAll(t, m, "3", "2")
	if len(spy.seen()) != before {
		t.Fatalf("fixture: an unchanged clock read a cached report again (%d reads, then %d)", before, len(spy.seen()))
	}
	m = pressClock(t, m)
	if got := spy.seen(); len(got) <= before || got[len(got)-1].Hours != astrolog.Hours12 {
		t.Fatalf("the cached 24-hour report was drawn again after the clock changed: %v", got)
	}
	if body, ok := door.Answer[reportAnswer](m.facts(), surfaceReport); !ok || strings.Contains(body.body.Text, "clock 24h") {
		t.Fatalf("the report shown is %+v, want the 12-hour one", body)
	}
}

// displayKeep is a settings file naming Utrecht, which Default city (Berlin)
// is kept over.
const displayKeep = "# my settings\nversion = 1\n\n[place]\nname = \"Utrecht\"\ncountry = \"NL\"\nlatitude = 52.09\nlongitude = 5.12\nzone = \"Europe/Amsterdam\"\n"

// keepAndPopup is a started screen on the scratch session, Now in Berlin, with
// `,cd` and `,cs` handed in; fileText, when given, is what the file holds after
// the start read text; reports, when given, reads Details' reports.
func keepAndPopup(t *testing.T, text string, flags settings.Flags, fileText *string, reports func(context.Context, time.Time, location.PlaceInfo, question.Lens, question.RawReportRequest) (string, string, error)) *driver {
	t.Helper()
	_, rows := registries()
	return keepAndPopupRows(t, text, flags, fileText, reports, rows)
}

// keepAndPopupRows is keepAndPopup with the aspects Astrolog lists given.
func keepAndPopupRows(t *testing.T, text string, flags settings.Flags, fileText *string, reports func(context.Context, time.Time, location.PlaceInfo, question.Lens, question.RawReportRequest) (string, string, error), aspectRows []aspect.RegistryAspect) *driver {
	t.Helper()
	s := settingsFile(t, text)
	if fileText != nil {
		if err := os.WriteFile(settings.Path(), []byte(*fileText), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	o := offline(Options{Session: open(t), Settings: s, Now: func() time.Time { return restoreNow }})
	if reports != nil {
		o.Reports = fromText(reports)
	}
	o.Unlisted = append(o.Unlisted, settingspopup.Feature(settingspopup.Config{Flags: flags}))
	m := New(o)
	m.width, m.height = 132, 40
	d := &driver{t: t, m: m}
	for _, msg := range []tea.Msg{probedMsg{}, ephemerisMsg{}, prefsMsg{candidate: &berlinCity, settings: s},
		atlasMsg{index: testAtlas}, objectsMsg{rows: restoreRegistry()}, aspectsMsg{rows: aspectRows}} {
		d.send(msg)
	}
	return d.settle()
}

// The popup shows a city chosen with `,l` a moment ago, and the program's
// row says it comes from your file.
func TestThePopupShowsTheCityChosenAtCommaL(t *testing.T) {
	d := keepAndPopup(t, displayKeep, settings.Flags{}, nil, nil)
	d.press(typed(","), typed("c"), typed("s"))
	if !drawnRow("Default city", `Utrecht, NL`).MatchString(popupText(d.m)) {
		t.Fatalf("before the keep the popup does not show the file's city:\n%s", popupText(d.m))
	}
	if r := rowOf(t, d.m, settings.Flags{}, "Default city"); r.Value != "Utrecht, NL" || r.Origin != "your file" {
		t.Fatalf("before the keep the program's city row is %+v, want Utrecht, NL from your file", r)
	}
	d.press(keyMsg("esc"))
	d.press(typed(","), typed("l"))
	for _, r := range "berlin" {
		d.press(typed(string(r)))
	}
	d.press(keyMsg("enter"))
	d.press(typed(","), typed("c"), typed("s"))
	if !drawnRow("Default city", `Berlin, DE`).MatchString(popupText(d.m)) {
		t.Fatalf("after `,l` the popup does not show Berlin:\n%s", popupText(d.m))
	}
	if r := rowOf(t, d.m, settings.Flags{}, "Default city"); r.Value != "Berlin, DE" || r.Origin != "your file" {
		t.Fatalf("after `,l` the program's city row is %+v, want Berlin, DE from your file", r)
	}
}

// What the screen holds is what the popup shows, whatever the file says now:
// started with settings that name Berlin and a file that names none, the
// popup shows Berlin, and the program's rows for the two settings a flag gave
// say "a flag" (the popup no longer draws them or any origin).
func TestThePopupReadsTheFactNotTheFile(t *testing.T) {
	held := "version = 1\n[place]\nname = \"Berlin\"\ncountry = \"DE\"\nzone = \"Europe/Berlin\"\n"
	other := "version = 1\n"
	flags := settings.Flags{Color: "never", ChartsDir: "/tmp/charts"}
	d := keepAndPopup(t, held, flags, &other, nil)
	d.press(typed(","), typed("c"), typed("s"))
	view := popupText(d.m)
	if !drawnRow("Default city", `Berlin, DE`).MatchString(view) {
		t.Errorf("the popup does not show Berlin:\n%s", view)
	}
	wantOrigin(t, d.m, flags, "Default city", "your file")
	for _, want := range []struct{ words, value string }{{"Colour", "off"}, {"Charts folder", "/tmp/charts"}} {
		if got := rowOf(t, d.m, flags, want.words).Value; got != want.value {
			t.Errorf("the program's %s row holds %q, want %q", want.words, got, want.value)
		}
		wantOrigin(t, d.m, flags, want.words, "a flag")
		notDrawn(t, view, want.words)
	}
}

// The comma menu's `c` group offers the settings popup (decision 0075), and the leader's `cs` opens the popup titled "Settings" on
// a screen started with the listed features alone.
func TestTheListedScreenOpensSettingsAtCommaCS(t *testing.T) {
	const command = "cs"
	m := pressAll(t, readyScreen(), ",", command[:1])
	if menu := popupText(m); !strings.Contains(menu, "s settings") {
		t.Fatalf("after ,c the menu does not offer Settings:\n%s", menu)
	}
	m = pressAll(t, m, command[1:])
	top, ok := m.topPopup()
	if !ok {
		t.Fatalf("`,%s` opened no popup:\n%s", command, popupText(m))
	}
	if top.p.Kind() != settingspopup.Kind || !strings.Contains(popupText(m), "Settings") {
		t.Fatalf("`,%s` opened %q, not the settings popup:\n%s", command, top.p.Kind(), popupText(m))
	}
}

// The Aspects and Bodies rows are the defaults (decision 0086): a session
// that inherits the file's lists reads `your file`, and a tick in the
// session's own chooser leaves the default and its origin as they were; the
// popup draws their values.
func TestThePopupNamesTheOriginOfAspectsAndBodiesFromTheFile(t *testing.T) {
	aspects := keptAspects(t)
	file := displayKeep + "\n[chart]\naspects = [\"" + strings.Join(aspects, "\", \"") + "\"]\nbodies = [\"Sun\", \"Moon\"]\n"
	d := keepAndPopup(t, file, settings.Flags{}, nil, nil)
	d.press(typed(","), typed("c"), typed("s"))
	view := popupText(d.m)
	for _, name := range []string{"Aspects", "Bodies"} {
		if want := drawnRow(name, `2 of \d+ chosen`); !want.MatchString(view) {
			t.Fatalf("a fresh session that inherits the file does not draw %v:\n%s", want, view)
		}
		wantOrigin(t, d.m, settings.Flags{}, name, "your file")
	}
	d.press(esc)
	d.opens("comma", choosers.KindBodies).press(typed("vesta"), space, esc)
	d.press(typed(","), typed("c"), typed("s"))
	view = popupText(d.m)
	if !drawnRow("Bodies", `\d+ of \d+ chosen`).MatchString(view) || !drawnRow("Aspects", `2 of \d+ chosen`).MatchString(view) {
		t.Fatalf("after a tick the popup does not draw the Bodies and Aspects counts:\n%s", view)
	}
	wantOrigin(t, d.m, settings.Flags{}, "Bodies", "your file")
	wantOrigin(t, d.m, settings.Flags{}, "Aspects", "your file")
	if !drawnRow("Bodies", `2 of \d+ chosen`).MatchString(view) {
		t.Errorf("the session's tick changed the default Bodies row:\n%s", view)
	}
}

// A file list naming nothing Astrolog lists leaves Astrolog's own set in
// force: the popup shows it, and the program's row says it is Astrolog's.
func TestThePopupShowsAstrologsOwnWhenTheFilesListResolvesToNothing(t *testing.T) {
	d := keepAndPopup(t, displayKeep+"\n[chart]\nbodies = [\"No such body\"]\n", settings.Flags{}, nil, nil)
	d.press(typed(","), typed("c"), typed("s"))
	if view := popupText(d.m); !drawnRow("Bodies", `Astrolog's own`).MatchString(view) {
		t.Fatalf("a list that resolves to nothing is not shown as Astrolog's own:\n%s", view)
	}
	wantOrigin(t, d.m, settings.Flags{}, "Bodies", "Astrolog")
}

// The popup's Aspects and Bodies values, and the origin of the program's rows, are what is in force, by the rules the
// chart uses at start: an aspect whose orb is zero counts for nothing, a name
// twice is one body, and a body whose ephemeris file is missing is not drawn.
func TestThePopupCountsAspectsAndBodiesAsTheChartDoes(t *testing.T) {
	_, rows := registries()
	zeroed := append([]aspect.RegistryAspect(nil), rows...)
	var zeroOrb string
	for i, r := range zeroed {
		if r.CountsAnything() {
			zeroOrb, zeroed[i].Orb = r.Kind.Name, 0
			break
		}
	}
	if zeroOrb == "" {
		t.Fatal("fixture: no aspect to give a zero orb")
	}
	moon := object("Moon").Number
	was := astrolog.CurrentAvailability()
	absent := was
	absent.Absent = map[int]string{moon: "seas_18.se1"}
	t.Cleanup(func() { astrolog.SetAvailability(was) })
	cases := []struct {
		name, text   string
		rows         []aspect.RegistryAspect
		absent       bool
		words, value string
		origin       string
	}{
		{"an aspect with a zero orb", "\n[chart]\naspects = [\"" + zeroOrb + "\"]\n", zeroed, false, "Aspects", `Astrolog's own`, "Astrolog"},
		{"a name twice", "\n[chart]\nbodies = [\"Sun\", \"Sun\"]\n", rows, false, "Bodies", `1 of \d+ chosen`, "your file"},
		{"a body with no ephemeris", "\n[chart]\nbodies = [\"Sun\", \"Moon\"]\n", rows, true, "Bodies", `1 of \d+ chosen`, "your file"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.absent {
				astrolog.SetAvailability(absent)
			} else {
				astrolog.SetAvailability(was)
			}
			d := keepAndPopupRows(t, displayKeep+c.text, settings.Flags{}, nil, nil, c.rows)
			d.press(typed(","), typed("c"), typed("s"))
			if view := popupText(d.m); !drawnRow(c.words, c.value).MatchString(view) {
				t.Fatalf("the popup does not draw %s as %q:\n%s", c.words, c.value, view)
			}
			wantOrigin(t, d.m, settings.Flags{}, c.words, c.origin)
		})
	}
}

// The production Timeline search, asked in a 12-hour context on a real
// Astrolog, prints its times in 12 hours: its request carries the context's
// clock, so its rows' lines end in am or pm and its instants are read the same.
func TestTheProductionTimelineSearchReadsTheContextsClock(t *testing.T) {
	objects, aspects := registries()
	lens := question.Hellenistic
	lens.Registry, lens.AspectRegistry = aspect.Registry(objects), question.NewAspectRegistry(aspects)
	place := location.PlaceInfo{Name: "Berlin", Country: "DE", Lat: 52.52, Lon: 13.405, TZ: "Europe/Berlin"}
	moment := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	req := question.TimelineRequest{When: moment, Place: place, Lens: lens}
	res12, err := newVoidHold().timelineSearch(astrolog.WithClock(context.Background(), astrolog.Clock{Hours: astrolog.Hours12}), req)
	rows12 := res12.Rows
	if err != nil {
		t.Fatal(err)
	}
	if len(rows12) == 0 {
		t.Fatal("the month's search found no event")
	}
	twelve := regexp.MustCompile(`\d:\d\d[ap]m`)
	for _, r := range rows12 {
		if !twelve.MatchString(r.Line) {
			t.Fatalf("a 12-hour search printed %q, want a time in am or pm", r.Line)
		}
	}
	res24, err := newVoidHold().timelineSearch(context.Background(), req)
	rows24 := res24.Rows
	if err != nil {
		t.Fatal(err)
	}
	if len(rows24) != len(rows12) {
		t.Fatalf("the same month has %d rows in 24 hours and %d in 12", len(rows24), len(rows12))
	}
	for i := range rows12 {
		if !rows12[i].Instant.Equal(rows24[i].Instant) {
			t.Fatalf("row %d is at %v in 12 hours and %v in 24", i, rows12[i].Instant, rows24[i].Instant)
		}
	}
}

// The chart list spells its dates in the clock the screen holds, read when it
// draws: after the dates change to day first, the list reads `15 Jun 1980`.
func TestTheChartListSpellsDatesInTheHeldClock(t *testing.T) {
	c := testChart("Fixed")
	c.Month, c.Day = 6, 15
	p := loadedList(c)
	p.cfg = plainCfg
	draw := func(text string) string {
		s := settingsFile(t, text)
		m := New(offline(Options{Settings: s})).applySettings(s)
		return ansi.Strip(p.Box(m.facts(), 100, 24))
	}
	if got := draw("version = 1\n"); !strings.Contains(got, "Jun 15, 1980") {
		t.Fatalf("month first: %s", got)
	}
	if got := draw("version = 1\n[clock]\ndates = \"day-first\"\n"); !strings.Contains(got, "15 Jun 1980") {
		t.Fatalf("day first: %s", got)
	}
}

// What is in force changes by what Sextile wrote, never by an outside edit
// made meanwhile: with the leader `,` and 24 hours in force, the file edited by
// hand to `;` and 12 hours, a change of "Houses shown as" in the popup holds
// the new form alone; a change of Dates after it leaves the clock at 24 hours.
func TestAWriteTakesOnlyTheKeyItWrote(t *testing.T) {
	m := popupScreen(t, angularityText, settings.Flags{}, nil)
	if m.held.Hours12() || m.held.Leader() != "," {
		t.Fatalf("fixture: held %v hours12, leader %q", m.held.Hours12(), m.held.Leader())
	}
	edited := "version = 1\n# mine\n[chart]\nhouses_shown_as = \"angularity\"   # kept\n\n[clock]\nhours = 12\n\n[keys]\nleader = \";\"\n"
	if err := os.WriteFile(settings.Path(), []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	m = pressAll(t, openSettings(t, m), "enter", "esc")
	if word, _ := m.held.HousesShownAs(); word != "quadrants" {
		t.Fatalf("the popup's own write is not held: houses shown as %q", word)
	}
	if m.held.Hours12() || m.held.Leader() != "," || m.clock().Hours12 {
		t.Fatalf("an outside edit came into force: hours12 %v, leader %q, clock %+v", m.held.Hours12(), m.held.Leader(), m.clock())
	}
	if view := popupText(openSettings(t, m)); !strings.Contains(view, "24 hours") {
		t.Errorf("the popup does not show the clock in force:\n%s", view)
	}
	m = pressAll(t, openSettings(t, m), "down", "down", "enter", "esc")
	if !m.clock().DayFirst || m.clock().Hours12 {
		t.Fatalf("after Dates the clock is %+v, want day first and 24 hours", m.clock())
	}
}
