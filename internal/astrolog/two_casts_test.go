package astrolog

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const twoCastsHead = "@AI800  ; Astrolog chart info.\n-qb Sep 23 1995 6:00:00pm DT 1E 11:34E 48:08N\n-zi \"Anna\" \"Munich\"\n"

// switchNames is the switches one name on a help screen stands for: `a[jonO]`
// is a, aj, ao, an and aO; `a[p,d]` a, ap and ad; `M[1-6][0]` M, M1 to M6, and
// each with a 0.
func switchNames(name string) []string {
	before, rest, ok := strings.Cut(name, "[")
	if !ok {
		return []string{name}
	}
	choice, after, ok := strings.Cut(rest, "]")
	if !ok {
		return []string{before}
	}
	letters := []string{""}
	if len(choice) == 3 && choice[1] == '-' {
		for c := choice[0]; c <= choice[2]; c++ {
			letters = append(letters, string(rune(c)))
		}
	} else {
		for _, r := range strings.ReplaceAll(choice, ",", "") {
			letters = append(letters, string(r))
		}
	}
	var out []string
	for _, l := range letters {
		for _, tail := range switchNames(after) {
			out = append(out, before+l+tail)
		}
	}
	return out
}

// helpSwitches is every switch on Astrolog's three help screens, each with no
// argument up to as many as its help names, as numbers and as words.
func helpSwitches(t *testing.T) []string {
	t.Helper()
	head := regexp.MustCompile(`^ [-_=:]([^ :]+)`)
	var out []string
	seen := map[string]bool{}
	for _, screen := range []string{"-H", "-Y", "-HX"} {
		text, _, err := spawn(context.Background(), newExempt("test: Astrolog's own switch list", screen))
		if err != nil {
			t.Fatal(err)
		}
		found := 0
		lines := strings.Split(text, "\n")
		for i, l := range lines {
			m := head.FindStringSubmatch(l)
			if m == nil {
				continue
			}
			found++
			if !strings.Contains(l, ":") && i+1 < len(lines) {
				l += lines[i+1]
			}
			named := strings.Count(l, "<")
			for _, name := range switchNames(m[1]) {
				for _, words := range [][]string{{"1", "2", "3", "4", "5", "6"}, {"Sun", "Leo", "5", "5", "5", "5"}} {
					for k := range named + 1 {
						sw := name
						for a := range k {
							sw += " " + words[a%len(words)]
						}
						if !seen[sw] {
							seen[sw] = true
							out = append(out, sw)
						}
					}
				}
			}
		}
		if found < 60 {
			t.Fatalf("astrolog %s lists %d switches: the list was not read", screen, found)
		}
	}
	for _, want := range []string{"r6", "M10", "aO", "s", "Yn"} {
		if !seen[want] {
			t.Fatalf("%q is not among the %d switches read", want, len(out))
		}
	}
	return out
}

// asked is one cast as Astrolog answers for it: the answers, none when the file
// turned its functions off, and the rows of the listing.
type asked struct{ answers, rows []string }

// askedCast is what Astrolog answers about the chart argv casts, asked for by
// its own functions: every body and cusp, the moment, the place and the zodiac.
func askedCast(argv []string) (asked, error) {
	var ask []string
	for n := 1; n <= 33; n++ {
		ask = append(ask, fmt.Sprintf("ObjLon %d", n), fmt.Sprintf("ObjLat %d", n), fmt.Sprintf("ObjDir %d", n), fmt.Sprintf("ObjDirY %d", n), fmt.Sprintf("ObjHouse %d", n))
	}
	for n := 1; n <= 12; n++ {
		ask = append(ask, fmt.Sprintf("Cusp %d", n))
	}
	ask = append(ask, "Lon", "Lat", "JulianT", "_s", "Mul 1000000.0 _s1", "_c", "_Yn")
	argv = append([]string{"-0on"}, argv...)
	// No help screen, whose text would run into an answer, and no search for a
	// day, which takes long and draws no chart. The switches that
	// also set progression (-dp, -T) stay as the file leaves them, and so do
	// the Nodes.
	argv = append(argv, "_X", "_H", "_HI", "_HF", "_He", "_Y", "_Zd", "=v0")
	for _, l := range [][]string{emitShowList(flagMainShow, compareObjects()), emitShowList(flagAspectShow, []int{1})} {
		argv = append(argv, l...)
	}
	hook := ""
	n := 0
	for group := range slices.Chunk(ask, 12) {
		n++
		argv = append(argv, "-M0", strconv.Itoa(n), "-~ '"+strings.Join(group, "' -~ '")+"'")
		if n > 1 {
			hook = "Do " + hook
		}
		hook += fmt.Sprintf(" Switch %d", n)
	}
	argv = append(argv, "-~q2", strings.TrimSpace(hook), "=v")
	ctx, cancel := context.WithTimeout(context.Background(), asWrittenLimit)
	defer cancel()
	out, _, err := spawn(ctx, newExempt("test: the cast, asked for by function", argv...).bounded())
	if err != nil {
		return asked{}, err
	}
	var got, rows []string
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "Expression returned") {
			got = append(got, l)
		}
		if strings.Contains(l, "house]") {
			rows = append(rows, l)
		}
	}
	if len(got) == 0 && len(rows) > 0 {
		return asked{rows: rows}, nil
	}
	if len(got) < len(ask) {
		return asked{}, fmt.Errorf("%d answers to %d questions", len(got), len(ask))
	}
	// The listing is the first chart printed; a file may ask for more after it.
	return asked{answers: got[:len(ask)], rows: rows}, nil
}

// Every switch Astrolog lists, in each way a chart file can hold it: with each
// prefix, and hidden from the guard behind a display switch or a name's empty
// argument. The file casts the chart Astrolog casts from it as written, or it is
// refused. Astrolog's own answers decide, not the text the check compares.
func TestNoSwitchInAChartFileChangesTheChartInSilence(t *testing.T) {
	if err := Available(); err != nil {
		t.Skip(err)
	}
	// Each switch in one form, the forms in turn; SEXTILE_SWITCHES=all takes
	// every switch in every form (some minutes).
	var lines []string
	forms := []string{"-", "=Yt ", "=", `-YD Sun "" =`, "_", ":", "/", `-YD Sun "" _`}
	for i, sw := range helpSwitches(t) {
		for j, form := range forms {
			if i%len(forms) == j || os.Getenv("SEXTILE_SWITCHES") == "all" {
				lines = append(lines, form+sw)
			}
		}
	}
	// The two starts are the test's own: what a switch sets may be what one of
	// them holds already.
	starts := [][]string{{"_s", "0", "_Yn", "_Ynn", "-c", "2"}, {"=s", "11", "=Yn", "=Ynn", "-c", "Porphyry"}}
	cast := func(start int, rest ...string) (asked, error) {
		return askedCast(slices.Concat(reformPin, starts[start], rest))
	}
	var plain [2]asked
	for i := range starts {
		var err error
		if plain[i], err = cast(i, "-i", writeTestFile(t, t.TempDir(), "plain.as", twoCastsHead)); err != nil || len(plain[i].answers) == 0 {
			t.Fatal(plain[i], err)
		}
	}
	var mu sync.Mutex
	opened, refused, said := 0, 0, 0
	var wg sync.WaitGroup
	next := make(chan string)
	for range 4 {
		dir := t.TempDir()
		wg.Go(func() {
			for line := range next {
				raw := twoCastsHead + line + "\n"
				sent, notes, err := GuardChartFile(raw)
				if err == nil {
					notes, err = checkLeftOut(context.Background(), raw, sent, notes)
				}
				var no *ChartRefused
				if errors.As(err, &no) {
					// A refusal for other positions is true: one start at least
					// casts other answers.
					if no.Reads == "other positions" && !slices.ContainsFunc([]int{0, 1}, func(i int) bool {
						w, err := cast(i, "-i", writeTestFile(t, dir, "refused.as", raw))
						return err != nil || !slices.Equal(w.answers, plain[i].answers)
					}) {
						t.Errorf("%q is refused for other positions, and Astrolog casts the same", line)
					}
					mu.Lock()
					refused++
					mu.Unlock()
					continue
				}
				if err != nil {
					t.Errorf("%q: %v", line, err)
					continue
				}
				mu.Lock()
				opened++
				if len(notes) > 0 {
					said++
				}
				mu.Unlock()
				path := writeTestFile(t, dir, "written.as", raw)
				for i := range starts {
					form, stated := FileNodeForm(raw)
					asWritten := []string{"-i", path}
					if stated {
						// Over Astrolog's own default, as Sextile reads them.
						asWritten = []string{"_Yn", "_Ynn", "-i", path}
					}
					want, wantErr := cast(i, asWritten...)
					got, gotErr := plain[i], error(nil)
					if sent != twoCastsHead || stated {
						rest := InlineRecord(sent)
						if sw := form.Switches(); stated {
							rest = append(sw[:], rest...)
						}
						got, gotErr = cast(i, rest...)
					}
					if wantErr != nil || gotErr != nil {
						// The chart read itself reports a file Astrolog refuses both ways.
						if wantErr == nil || gotErr == nil {
							t.Errorf("%q opens: as written %v, as sent %v", line, wantErr, gotErr)
						}
						continue
					}
					a, b := got.answers, want.answers
					if len(b) == 0 {
						a, b = got.rows, want.rows
					}
					if !slices.Equal(a, b) {
						t.Errorf("%q opens as another chart without a word, start %d:\n as sent    %q\n as written %q", line, i, a, b)
						break
					}
				}
			}
		})
	}
	for _, l := range lines {
		next <- l
	}
	close(next)
	wg.Wait()
	t.Logf("%d lines: %d open (%d with a word in the Log), %d refused", len(lines), opened, said, refused)
	if opened < 300 || refused < 300 || said < 50 {
		t.Errorf("%d open, %d say so, %d refused: the lines no longer try what they should", opened, said, refused)
	}
}

// What the reading of a chart file says and refuses, through the read itself: a
// refusal names the line by its number and what Astrolog makes of it.
func TestAChartFilesLeftOutLines(t *testing.T) {
	if err := Available(); err != nil {
		t.Skip(err)
	}
	const cannot = "cannot read"
	for _, tc := range []struct {
		lines, refused string
		line           int
		reads, said    string
	}{
		// another chart, behind a switch or an argument the guard passes over
		{lines: `=Yt s Lahiri`, refused: "=Yt", line: 4, reads: "a sidereal zodiac"},
		{lines: `-YD Sun ";" =s Lahiri`, refused: "-YD", line: 4, reads: "a sidereal zodiac"},
		{lines: `-YD Sun "" =s Lahiri`, refused: "-YD", line: 4, reads: "a sidereal zodiac"},
		{lines: "=s Lahiri\n=Yt s", refused: "=Yt", line: 5, reads: "the tropical zodiac"},
		{lines: "=s Lahiri\n-YD Sun \"\" =s 12", refused: "-YD", line: 5, reads: "other positions"},
		{lines: "=b0\n\n=Yt h", refused: "=Yt", line: 6, reads: "a heliocentric chart"},
		{lines: `=Yt 3`, refused: "=Yt", line: 4, reads: "decan positions"},
		{lines: `=Yt c Koch`, refused: "=Yt", line: 4, reads: "Koch houses"},
		{lines: `=Yt qb Jun 1 1991 16:30 DT 1E 4:53E 52:22N`, refused: "=Yt", line: 4, reads: "another moment or place"},
		{lines: `=Yt Yc`, refused: "=Yt", line: 4, reads: "cusps as house positions"},
		{lines: `=Yt zi Bert Bonn`, refused: "=Yt", line: 4, reads: "another title or place"},
		// what one start of the comparison holds already
		{lines: `=Yt c Placidus`, refused: "=Yt", line: 4, reads: "Placidus houses"},
		{lines: `-YD Sun "" _s`, refused: "-YD", line: 4, reads: "the tropical zodiac"},
		{lines: `=Yt Yn`, refused: "=Yt", line: 4, reads: "the true Nodes"},
		{lines: "=Yn\n=Yt Yn", refused: "=Yt", line: 5, reads: "the mean Nodes"},
		{lines: `=Yt Ynn`, refused: "=Yt", line: 4, reads: "other positions"},
		// two lines that undo each other, then the one that does it
		{lines: "=Yt h\n=Yt h\n=Yt 3", refused: "=Yt", line: 6, reads: "decan positions"},
		{lines: "-Yn =Yt\n=Yt 3", refused: "=Yt", line: 5, reads: "decan positions"},
		{lines: "=Yt s\n=s Lahiri\n=Yt 3", refused: "=Yt", line: 6, reads: "decan positions"},
		{lines: strings.Repeat("=b0\n", 25) + "=Yt 3", refused: "=Yt", line: 29, reads: "decan positions"},
		// waits for a setting, or stands in another file
		{lines: "=Yt M0 1 h\n=Yt ~1 \"If Equ _s1 11 Switch 1\"", refused: "=Yt", line: 5, reads: "an expression"},
		{lines: `=Yt i other.as`, refused: "=Yt", line: 4, reads: cannot},
		// a chart after the first
		{lines: `=Yt Yq2 "" h`, refused: "=Yt", line: 4, reads: "a second chart"},
		{lines: `=Yt 2`, refused: "=Yt", line: 4, reads: "a body on the Midheaven"},
		// an offset that is another kind of chart to Astrolog
		{lines: `=s 10000`, refused: "=s", line: 4},
		{lines: `=s 10000.0`, refused: "=s", line: 4},
		// never ends, or stops
		{lines: `-YD Sun "" =0q`, refused: "-YD", line: 4, reads: cannot},
		{lines: `=Yt qz`, refused: "=Yt", line: 4, reads: cannot},
		// only what Sextile shows its own way
		{lines: `-Ao Con 3`, said: "-Ao"},
		{lines: `-YD Sun Zon`, said: "-YD"},
		{lines: `-YD Sun "" =Ao Con 1`, said: "-YD"},
		{lines: `-YD Sun "Étoile"`, said: "-YD"},
		{lines: `=Yt Ao 10 1`, said: "=Yt"},
		{lines: "=Yn\n-Ao Con 3", said: "-Ao"},
		// nothing on screen
		{lines: "-YZ 1\n=Yt sd\n=Yt J\n-w0 3\n-; =s Lahiri"},
		{lines: "=b0\n=Yt _Yd\n-w 3\n-g\n; =s Lahiri"},
		{lines: `=Yn`},
		{lines: `=s Lahiri`},
	} {
		cf, err := ResolveChartBytes(context.Background(), []byte(twoCastsHead+tc.lines+"\n"), "anna.as")
		var no *ChartRefused
		switch {
		case tc.refused != "":
			if !errors.As(err, &no) {
				t.Errorf("%q: err = %v, want a refusal", tc.lines, err)
				continue
			}
			text := strings.Split(twoCastsHead+tc.lines, "\n")[tc.line-1]
			got, want := *no, ChartRefused{Switch: tc.refused, Line: tc.line, Text: text, Reads: tc.reads}
			if tc.reads == cannot {
				want.Reads, want.Unreadable = "", true
			}
			if got != want {
				t.Errorf("%q: refused with %+v, want %+v", tc.lines, got, want)
			}
		case err != nil:
			t.Errorf("%q: %v", tc.lines, err)
		case tc.said == "" && len(cf.Notes) > 0, tc.said != "" && (len(cf.Notes) != 1 || cf.Notes[0] != FileNote{Switch: tc.said, Class: SwitchLens}):
			t.Errorf("%q: the notes are %v, want %q", tc.lines, cf.Notes, tc.said)
		}
	}
}

// A refused line's number is the one a text editor shows.
func TestARefusedLineHasItsEditorsNumber(t *testing.T) {
	// A lone return is followed by a byte Astrolog drops.
	for _, end := range []string{"\n", "\r\n", "\r "} {
		_, _, err := GuardChartFile("@AI800" + end + end + "-zi \"A\" \"B\"" + end + "=h" + end)
		var no *ChartRefused
		if !errors.As(err, &no) || no.Line != 4 || no.Text != "=h" {
			t.Errorf("lines ending in %q: refused with %+v, want line 4, =h", end, no)
		}
	}
}

// The reader of a cast finds every fact in any chart: cusps of one digit, all
// twelve houses, marks in a name that the wheel's own frame uses.
func TestTheFactsOfEveryCastAreFound(t *testing.T) {
	if err := Available(); err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	for i, place := range []string{"1E 4:53E 52:22N", "0 0:07W 0:30S", "12E 178:00E 41:00S", "5W 70:00W 60:00N"} {
		for month := 1; month <= 12; month++ {
			for _, houses := range []string{"-c Koch", "-c Whole"} {
				year := []int{-500, 1571, 1991, 2400}[(month+i)%4]
				text := fmt.Sprintf("@AI800\n-qb %d %d %d %d:30 ST %s\n-zi \"An|na <2>\" \"-----\"\n%s\n", month, month*2, year, month*7%24, place, houses)
				_, facts, err := castForCompare(context.Background(), dir, text, nil, nil)
				if err != nil {
					t.Fatalf("%q: %v", text, err)
				}
				cusps := 0
				for _, f := range facts {
					if reWheelCusp.FindString(f) == f && f[0] != '<' {
						cusps++
					}
				}
				if cusps != 24 {
					t.Errorf("%q: %d cusps in the facts of two casts, want 24", text, cusps)
				}
				for _, want := range []string{"An|na <2>", "-----", strings.TrimPrefix(houses, "-c ") + " houses", "Tropical, Geocentric", "Sidereal, Geocentric"} {
					if !slices.Contains(facts, want) {
						t.Errorf("%q: no %q in the facts %q", text, want, facts)
					}
				}
			}
		}
	}
}

// The tag's line holds nothing Astrolog would act on, behind an empty argument
// neither.
func TestNoSwitchBehindTheTag(t *testing.T) {
	for head, opens := range map[string]bool{`@AI800`: true, `@AI800  ; a note -h`: true, `@AI800 "" ; a note`: true, `@AI800 "" -h`: false, `@AI800 -h`: false} {
		_, _, err := GuardChartFile(head + "\n-qb 1 1 1990 12:00 ST 0 0:00E 0:00N\n")
		if (err == nil) != opens {
			t.Errorf("%q: err = %v, want it to open: %v", head, err, opens)
		}
	}
}

// A file that reads another is refused however its lines end.
func TestAFileMayNotReadAnother(t *testing.T) {
	if err := Available(); err != nil {
		t.Skip(err)
	}
	other := writeTestFile(t, t.TempDir(), "other.as", "@AI800\n-YR 1 1 0\n")
	for _, end := range []string{"\n", "\r\n", "\r "} {
		raw := strings.ReplaceAll(twoCastsHead+"=Yt i "+other+"\n", "\n", end)
		_, err := ResolveChartBytes(context.Background(), []byte(raw), "anna.as")
		var no *ChartRefused
		if !errors.As(err, &no) || !no.Unreadable || no.Line != 4 {
			t.Errorf("lines ending in %q: err = %v (%+v), want line 4 refused", end, err, no)
		}
	}
}
