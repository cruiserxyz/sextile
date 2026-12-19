package astrolog

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func needLoop(t *testing.T) {
	t.Helper()
	for _, p := range []string{"astrolog", "stdbuf"} {
		if _, err := exec.LookPath(p); err != nil {
			t.Skipf("%s not on PATH", p)
		}
	}
}

const askTimeout = 10 * time.Second

func newInstance(t *testing.T) *instance {
	t.Helper()
	needLoop(t)
	in, err := startInstance(context.Background(), askTimeout)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(in.kill)
	return in
}

// Questions of several kinds, each a chart a spawn answers with no warning.
var loopQuestions = [][]string{
	{"-qa", "6", "1", "2000", "12:00", "0", "0E", "0N", "-v"},
	{"-qa", "6", "1", "2000", "12:00", "2", "4E54", "52N22", "-v", "-c", "1"},
	{"-qa", "3", "14", "1990", "8:30", "0", "4E54", "52N22", "-v", "-R0", "1", "2", "3"},
	{"-qa", "3", "14", "1990", "8:30", "0", "4E54", "52N22", "-v", "-s", "0"},
	// a house system the user's file sets: without the settings file read
	// first, the next question would draw Koch houses too
	{"-qa", "3", "14", "1990", "8:30", "0", "4E54", "52N22", "-v", "-c", "1"},
	{"-qa", "3", "14", "1990", "8:30", "0", "4E54", "52N22", "-v"},
	// a harmonic, then charts without one: -x 1 in the reset puts it back
	{"-qa", "3", "14", "1990", "8:30", "0", "4E54", "52N22", "-v", "-x", "2"},
	{"-qa", "3", "14", "1990", "8:30", "0", "4E54", "52N22", "-v"},
	// an object every aspect must involve, then a day search without one:
	// -RO -1 in the call head puts it back
	{"-qa", "3", "14", "1990", "8:30", "0", "4E54", "52N22", "-v", "-RO", "28"},
	{"-qd", "10", "7", "2026", "-d"},
	// the aspect list with its summary stated outright: carried
	{"-qa", "3", "14", "1990", "8:30", "0", "4E54", "52N22", "-a", "=a0"},
}

// On one instance, every question in turn, twice over and in reverse, is
// answered byte for byte as a fresh spawn answers it, warnings included.
func TestAnInstanceAnswersAsASpawn(t *testing.T) {
	in := newInstance(t)
	order := append(append([][]string{}, loopQuestions...), loopQuestions...)
	for i := len(loopQuestions) - 1; i >= 0; i-- {
		order = append(order, loopQuestions[i])
	}
	for _, q := range order {
		got, warn, err := in.ask(context.Background(), q, askTimeout)
		if err != nil {
			t.Fatalf("%q: %v", q, err)
		}
		want, wantWarn, err := spawnPlain(context.Background(), q)
		if err != nil || want == "" {
			t.Fatalf("%q spawned: %v, %d bytes", q, err, len(want))
		}
		if got != want || warn != wantWarn {
			t.Fatalf("%q: the instance's answer is not a spawn's:\ninstance %q\nspawn    %q\nwarnings %q / %q", q, trimTo(got, 300), trimTo(want, 300), warn, wantWarn)
		}
	}
}

// A warning is the question's own: the missing-ephemeris line a year-3000
// chart draws comes with each answer that casts the object, on one instance
// as on a spawn, and not with the clean answers between.
func TestAWarningComesWithItsAnswer(t *testing.T) {
	warned := []string{"-qa", "1", "1", "3000", "12:00", "0", "0E", "0N", "-v", "-R", "10", "11", "12", "13", "14", "15"}
	needLoop(t)
	if _, w, err := spawnPlain(context.Background(), warned); err != nil {
		t.Fatal(err)
	} else if w == "" {
		t.Skip("this host has the ephemeris for year 3000: no warning to test with")
	}
	in := newInstance(t)
	for range 3 {
		for _, q := range [][]string{warned, loopQuestions[0]} {
			got, warn, err := in.ask(context.Background(), q, askTimeout)
			if err != nil {
				t.Fatalf("%q: %v", q, err)
			}
			want, wantWarn, err := spawnPlain(context.Background(), q)
			if err != nil || want == "" {
				t.Fatalf("%q spawned: %v", q, err)
			}
			if got != want || warn != wantWarn {
				t.Fatalf("%q: answer or warning differs from a spawn's: warnings %q, spawn's %q", q, warn, wantWarn)
			}
		}
	}
}

// Every odd event discards the instance, and it is never asked again.
func TestAnInstanceIsDiscardedOnAnyOddEvent(t *testing.T) {
	needLoop(t)
	for _, tc := range []struct {
		what string
		q    []string
	}{
		// a line that defines no chart: Astrolog asks for chart data and
		// would eat the following lines
		{"a line that is no chart", []string{"-x", "5"}},
		{"a switch Astrolog refuses", []string{"-qa", "6", "1", "2000", "12:00", "0", "0", "0E", "0N", "-v"}},
	} {
		t.Run(tc.what, func(t *testing.T) {
			in := newInstance(t)
			_, _, err := in.ask(context.Background(), tc.q, 2*time.Second)
			if !errors.Is(err, errInstanceGone) {
				t.Fatalf("%q: %v, want the instance discarded", tc.q, err)
			}
			if _, _, err := in.ask(context.Background(), loopQuestions[0], askTimeout); !errors.Is(err, errInstanceGone) {
				t.Errorf("a discarded instance was asked again: %v", err)
			}
			if _, err := os.Stat(in.dir); !os.IsNotExist(err) {
				t.Errorf("a discarded instance left its folder: %v", err)
			}
		})
	}
}

// The aspect list's summary ("Sum power: …") is on by default; the loop's
// InitVariables turns it off before each question and the dump does not hold
// it, so loopResets turns it back on. An instance answers an aspect list as a
// spawn does, summary included, after any other chart.
func TestTheLoopKeepsTheAspectSummary(t *testing.T) {
	in := newInstance(t)
	cast := []string{"-qa", "3", "14", "1990", "8:30", "0", "4E54", "52N22"}
	for _, chart := range []string{"-a", "-v", "-aa", "-a"} {
		q := append(append([]string{}, cast...), chart)
		got, _, err := in.ask(context.Background(), q, askTimeout)
		if err != nil {
			t.Fatalf("%q: %v", q, err)
		}
		want, _, err := spawnPlain(context.Background(), q)
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(chart, "-a") && !strings.Contains(want, "Sum power: ") {
			t.Fatalf("%q: the spawn prints no summary to hold the instance to", q)
		}
		if got != want {
			t.Errorf("%q: the instance answers unlike a spawn:\ninstance %q\nspawn    %q", q, trimTo(got[max(0, len(got)-200):], 200), trimTo(want[max(0, len(want)-200):], 200))
		}
	}
}

// What cannot go as one loop line is refused before anything is written, and
// the instance lives on.
func TestWhatALineCannotCarryIsRefused(t *testing.T) {
	in := newInstance(t)
	long := append([]string{}, loopQuestions[0]...)
	for len(strings.Join(long, " ")) < poolLineLimit {
		long = append(long, "-R0")
	}
	for _, q := range [][]string{
		long,
		append(append([]string{}, loopQuestions[0]...), "-zl", "a\nb"),
		append(append([]string{}, loopQuestions[0]...), "-zl", `it's "here"`),
	} {
		if _, _, err := in.ask(context.Background(), q, askTimeout); !errors.Is(err, errNotCarried) {
			t.Errorf("%q: %v, want refused as not carried", trimTo(strings.Join(q, " "), 60), err)
		}
	}
	if _, _, err := in.ask(context.Background(), loopQuestions[0], askTimeout); err != nil {
		t.Errorf("the instance did not live on after a refusal: %v", err)
	}
}

// A token is never part of the question: one that occurs in it is drawn again.
func TestATokenInTheQuestionIsRefused(t *testing.T) {
	if _, err := encodeLine([]string{"-zl", "xQabcx"}, "Qabc", "Qdef"); !errors.Is(err, errTokenInQuestion) {
		t.Errorf("a begin token inside the question: %v", err)
	}
	if _, err := encodeLine([]string{"-zl", "xQdefx"}, "Qabc", "Qdef"); !errors.Is(err, errTokenInQuestion) {
		t.Errorf("an end token inside the question: %v", err)
	}
}

// The reset file is CallHead, one switch with its parameters per line, then
// loopResets; read back word by word it is CallHead and loopResets again.
func TestTheResetFileIsCallHead(t *testing.T) {
	b, err := resetFile()
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	if lines[0] != "@AS800" || lines[len(lines)-1] != loopResets[len(loopResets)-1] {
		t.Fatalf("the reset file's first or last line: %q, %q", lines[0], lines[len(lines)-1])
	}
	var words []string
	for _, l := range lines[1:] {
		f := strings.Fields(l)
		if !isSwitch(f[0]) {
			t.Errorf("a line that does not start with a switch: %q", l)
		}
		for _, w := range f[1:] {
			if isSwitch(w) {
				t.Errorf("a line with a second switch: %q", l)
			}
		}
		words = append(words, splitLoopWords(l)...)
	}
	want := append(CallHead(), loopResets...)
	if strings.Join(words, "\x00") != strings.Join(want, "\x00") {
		t.Errorf("the reset file does not read back as CallHead:\n got %q\nwant %q", words, want)
	}
}

// splitLoopWords reads a line as loopWord writes it.
func splitLoopWords(l string) []string {
	var out []string
	for l = strings.TrimLeft(l, " "); l != ""; l = strings.TrimLeft(l, " ") {
		if q := l[0]; q == '"' || q == '\'' {
			end := strings.IndexByte(l[1:], q) + 1
			out = append(out, l[1:end])
			l = l[end+1:]
			continue
		}
		end := strings.IndexByte(l, ' ')
		if end < 0 {
			end = len(l)
		}
		out = append(out, l[:end])
		l = l[end:]
	}
	return out
}

// The dump's transit restrictions are renamed only in their own section and
// only when Astrolog wrote them as 8.00 does: four lines named -YR.
func TestTheTransitRestrictionsAreRenamedOnlyAsWritten(t *testing.T) {
	section := func(lines ...string) string {
		return "-YR 52 78 1\n; DEFAULT TRANSIT RESTRICTIONS:\n\n-YRT 0 10 1\n" + strings.Join(lines, "") + "\n-YR0 0 0\n"
	}
	four := []string{"-YR 52 78 1\n", "-YR 79 83 1\n", "-YR 84 108 1\n", "-YR 109 133 1\n"}
	got, err := transitRestrictionsAsTransit(section(four...))
	if err != nil {
		t.Fatal(err)
	}
	if want := section("-YRT 52 78 1\n", "-YRT 79 83 1\n", "-YRT 84 108 1\n", "-YRT 109 133 1\n"); got != want {
		t.Errorf("renamed:\n%s\nwant\n%s", got, want)
	}
	for name, dump := range map[string]string{
		"no transit section": "-YR 52 78 1\n-YR0 0 0\n",
		"three lines":        section(four[:3]...),
		"five lines":         section(append(four, "-YR 52 78 0\n")...),
		"a line twice":       section(four[0], four[0], four[2], four[3]),
	} {
		if _, err := transitRestrictionsAsTransit(dump); err == nil {
			t.Errorf("%s: renamed, want refused", name)
		}
	}
}
