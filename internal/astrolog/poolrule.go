package astrolog

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The pool rule (sextile-control engine/decisions/0120): a call may be asked
// of a long-running instance only when every switch in it is a line of
// poolRule, read against Astrolog 8.00's source: what the switch writes, and
// what puts that back before the next question reads it. The reset an
// instance reads before each question is the -od dump of the base settings
// (the -n line dropped, the transit restrictions named -YRT), then CallHead,
// then loopResets; Astrolog's InitVariables (astrolog.cpp:346) clears the
// chart types. A spawn reads the base settings, then CallHead. So a value the
// head sets is the same on both; a value only the dump sets is the same where
// the dump prints it exactly; a value loopResets sets is the base's when the
// start's probe answers as a spawn does. A switch with no line keeps its call on a spawn: a
// new switch in Sextile's calls needs its line here first.
//
// The reading behind each line: sextile-control
// tmp/scratch/2026-12-07-pool/rule/progress.md and placed-audit.md.

// poolAdmit is what the rule does with a call that holds a switch.
type poolAdmit int

const (
	// admitted: what it writes is put back before it is read.
	poolAdmitted poolAdmit = iota
	// admitted when every staged file it reads passes the rule as a chart:
	// a chart file is a switch file, each of its lines run as switches.
	poolAdmitFiles
	// admitted only as moonEventFilter writes it (0120).
	poolAdmitMoonFilter
	// admitted only with a list 1..k or none: the dump puts the aspects back
	// as -A n, which turns on those from the old count to n and off those
	// above (astrolog.cpp:2382): a gap below the old count would stay. The base's own set must be such a prefix
	// too: the pool checks that when it starts an instance.
	poolAdmitAspectPrefix
	// admitted only as reformPin writes it.
	poolAdmitReformPin
	// never: it acts outside the answer (writes a file) or leaves state no
	// reset puts back.
	poolNever
)

// poolKind is the chart a switch asks for, as far as the chart's name goes.
type poolKind int

const (
	poolNoChart poolKind = iota
	// prints a header with the chart's name (charts1.cpp:66)
	poolHeader
	// a day search: labels its events from ciDefa.loc, no name (charts3.cpp:224)
	poolSearch
)

// poolSwitch is one line of the rule.
type poolSwitch struct {
	args   int  // the words it takes after it; with list, the fewest
	list   bool // then any run of object or aspect numbers
	opt    bool // or a number after it, which its case reads as its own
	text   bool // its words are strings Astrolog keeps whole, a switch's spelling included
	admit  poolAdmit
	kind   poolKind // the chart it asks for, where its header matters
	writes string   // what it changes in Astrolog, at its case in the source
	back   string   // what puts that back, or why nothing needs to
}

const (
	byHead  = "CallHead sets it on every call, after the dump"
	byDump  = "the -od dump of the base writes it back"
	byInit  = "InitVariables clears it before each question (astrolog.cpp:346)"
	byOwnQ  = "every call that reads the chart sets it itself"
	byOwnC  = "every call that reads houses sends its own -c"
	ciDefaW = "ciDefa: the dump writes -zl to the second (io.cpp:1425), so the default location is exact on whole seconds; the pool runs only on the lane's base, which the settings gate enforces. Before that gate goes: dump under =b1 and a lane fixture with a 6-decimal base location"
	ignoreW = "ignore[]/ignore2[]: the dump writes both arrays in full, the transit lines of objects 52 to 133 misnamed -YR (io.cpp:1623), which settingsFile names -YRT"
	graphic = "graphics state the dump does not write (gs.ft, gi.szFileOut, gs.fAlt, gs.fText): CallHead's _X turns the picture off, but a later picture question would draw with this one's"
)

// poolRule is the rule, one line per switch as Sextile writes it, prefix
// included. TestPoolRuleCoversEveryRecordedSwitch holds it to every call in
// the judge's recordings.
var poolRule = map[string]poolSwitch{
	// The moment, the place and the labels (astrolog.cpp:1942-2151).
	"-qj":  {args: 1, writes: "is.JD, ciCore MM..AA (lon/lat from ciDefa), is.fHaveInfo", back: byOwnQ + "; " + byInit},
	"-qb":  {args: 8, writes: "ciCore MM..AA, is.fHaveInfo", back: byOwnQ + "; " + byInit},
	"-qd":  {args: 3, writes: "ciCore MM..AA (dst, zone, lon, lat from ciDefa), is.fHaveInfo", back: byOwnQ + "; ciDefa: " + ciDefaW},
	"-qm":  {args: 2, writes: "ciCore MM..AA (day 1, time 0, dst, zone, lon, lat from ciDefa), is.fHaveInfo", back: byOwnQ + "; " + ciDefaW},
	"-qy":  {args: 1, writes: "ciCore MM..AA (1 January, time 0, dst, zone, lon, lat from ciDefa), is.fHaveInfo", back: byOwnQ + "; " + ciDefaW},
	"-qag": {args: 7, admit: poolAdmitReformPin, writes: "ciGreg (the Gregorian changeover chart), which neither the dump nor InitVariables puts back", back: "admitted only as reformPin, Astrolog's own default (data.cpp:173), so what it leaves is what a spawn starts with"},
	"-z":   {args: 1, writes: "ciCore.zon, ciDefa.zon", back: "the dump writes ciDefa.zon back; a call that reads it (-qd, -qm, -qy, -t, -tr) sends its own -z where Sextile's zone matters"},
	"-zl":  {args: 2, writes: "ciCore and ciDefa lon/lat", back: ciDefaW},
	"-zZ":  {args: 2, writes: "ciCore zone and dst, and its time and date with them (AdjustTimeZone)", back: byOwnQ},
	"-zi":  {args: 2, writes: "ciCore.nam, ciCore.loc", back: "every call that prints a chart header sends -zi; the day searches print none (charts3.cpp:247)"},

	// The frame (frameBand): each a pin.
	"-c":   {args: 1, writes: "us.nHouseSystem", back: byOwnC + "; the dump prints 4 letters, wrong for systems 23-39, so it is not relied on"},
	"_s":   {opt: true, writes: "us.fSidereal off, and rZodiacOffset when a number follows", back: byHead + " (_s 0)"},
	"=s":   {args: 1, writes: "us.fSidereal, rZodiacOffset", back: byHead + " (_s 0)"},
	"_Ys":  {writes: "us.fSidereal2 off", back: byHead + "; never with a number after it (that would write rZodiacOffsetAll, which nothing puts back)"},
	"_sr0": {writes: "us.fEquator2 off", back: byHead},
	":sz":  {writes: "us.nDegForm", back: byHead},
	"=Yt":  {writes: "us.fEuroTime", back: byDump + " (rare switches, exact)"},
	"_Yd":  {writes: "us.fEuroDate", back: byDump + " (exact)"},
	"_Yn":  {writes: "us.fTrueNode off", back: byHead + " and " + byDump},
	"_Ynn": {writes: "us.fNaturalNode off", back: byHead},
	"=b0":  {writes: "us.fSeconds", back: byHead + " (_b0)"},
	"_b1":  {writes: "us.fSecond1K off", back: byHead},
	"_b2":  {writes: "us.fSecondHide off", back: byHead},
	"_Yz1": {writes: "us.fOffsetOnly", back: byHead + " and " + byDump},
	"-YzO": {args: 1, writes: "us.rObjAddition", back: byHead + " (-YzO 0)"},
	"-YzC": {args: 1, writes: "us.rCuspAddition", back: byHead + " (-YzC 0)"},

	// The lens: objects and aspects (astrolog.cpp:2238-2306).
	"-R":   {list: true, writes: "ignore[] (toggles)", back: ignoreW},
	"-R0":  {list: true, writes: "ignore[] (all off, then the listed on)", back: ignoreW},
	"-R1":  {list: true, writes: "ignore[] (all on, then the objects listed)", back: ignoreW},
	"-R2":  {list: true, writes: "ignore[] from ignore2[], then the objects listed", back: ignoreW},
	"-RT0": {list: true, writes: "ignore2[] (all off, then the listed on)", back: ignoreW},
	"-RA0": {list: true, admit: poolAdmitAspectPrefix, writes: "ignorea[] (all off, then the listed on), nAsp", back: "the dump writes -A n only (aspects above n off); exact while the base keeps a prefix 1..k of aspects and the list is a prefix, as Sextile sends it"},
	"-RO":  {args: 1, writes: "us.objRequire", back: "the call head sends -RO -1 (objectBand; the dump leaves it out)"},
	"-aa":  {kind: poolHeader, writes: "us.fAspList, us.nAppSep; prints the aspect summary while us.fAspSummary is on, which InitVariables clears though its default is on (data.cpp:69) and the dump does not hold", back: byInit + "; loopResets turns the summary back on (=a0 _a)"},

	// The chart asked for (InitVariables clears the chart types).
	"-v":  {kind: poolHeader, writes: "us.fListing", back: byInit},
	"=v0": {admit: poolNever, writes: "us.fVelocity; with one to three objects listed, Astrolog prints its banner after the end marker on a fresh instance (2026-12-08, carriage not fixed), and no longer one is carried on a loop line", back: byHead + " (_v0)"},
	"-w":  {kind: poolHeader, writes: "us.fWheel", back: byInit},
	"-Z":  {kind: poolHeader, writes: "us.fHorizon", back: byInit},
	"-HO": {kind: poolHeader, writes: "us.fObject (the objects table)", back: byInit},
	"-HA": {kind: poolHeader, writes: "us.fAspect (the aspects table)", back: byInit},
	"=j0": {kind: poolHeader, writes: "us.fInfluence, us.fInfluenceSign", back: byInit},
	"-k":  {writes: "us.fAnsiColor, us.fAnsiChar", back: byHead + " (_k)"},
	"-k0": {writes: "us.fAnsiChar (toggles)", back: byHead + " (_k turns both off)"},
	"-Yw": {args: 1, writes: "the stationary threshold (the dump keeps 5 decimals)", back: byHead + " (-Yw 0.0)"},

	// Searches (astrolog.cpp:1514-1840).
	"-d":  {kind: poolSearch, writes: "us.fInDay", back: byInit},
	"-dm": {kind: poolSearch, writes: "us.fInDay, us.fInDayMonth, us.fInDayYear, is.fProgress off (astrolog.cpp:1620)", back: byInit + "; no admitted switch turns is.fProgress on"},
	"-dY": {args: 1, kind: poolSearch, writes: "us.fInDay, us.fInDayMonth, us.fInDayYear, is.fProgress off (cleared by InitVariables, or never on), us.nEphemYears (not)", back: "nEphemYears is set by every switch that reads it (charts3.cpp:271) and read otherwise only by AstroExpression EY, which no call sends"},
	"-t":  {args: 2, kind: poolHeader, writes: "us.fTransit, us.fInDayMonth, us.fInDayYear, is.fProgress off, ciTran (zone and place from ciDefa) (astrolog.cpp:1703)", back: byInit + "; ciTran is set by every call that reads it; " + ciDefaW},
	"-tr": {args: 2, kind: poolHeader, writes: "us.fTransit, is.fReturn (toggled), us.fInDayMonth, us.fInDayYear, is.fProgress off, ciTran (astrolog.cpp:1703)", back: byHead + " (_tr 1 2000); " + byInit},
	"-~d": {args: 1, admit: poolAdmitMoonFilter, writes: "us.szExpDay; an expression error sets us.fExpOff (express.cpp:2230), which nothing puts back", back: byHead + " (-~d \"\"); the one expression Sextile sends has no operator that can fail"},

	// Chart files: each file is a switch file (FInputData, io.cpp:2535).
	"-i":  {args: 1, admit: poolAdmitFiles, writes: "ciCore from the file, and whatever its switches write", back: "the file's switches, each by its own line here"},
	"-r0": {args: 2, admit: poolAdmitFiles, writes: "us.nRel (cleared by InitVariables), ciCore and ciTwin from the files, cp1/cp2", back: "the files' switches, each by its own line here; cp1/cp2 are written by every relationship chart before it reads them"},
	"-rt": {args: 2, admit: poolAdmitFiles, writes: "us.nRel, ciCore and ciTwin from the files, cp1/cp2", back: "as -r0"},

	// Never: writes a file, or leaves state no reset puts back.
	"-M20": {args: 3, text: true, admit: poolNever, writes: "the macro strings 20 to 22: a pair's two -R0 lists and their union (charts2.cpp:466 and 484)", back: "nothing: no reset clears them, and a later pair call would read this one's sets"},
	"_~0":  {admit: poolNever, writes: "us.fExpOff off: expressions on, against a host's =~0 or -~0", back: "nothing: a pooled question would run with expressions on where the base has them off"},
	"-~A":  {args: 1, admit: poolNever, writes: "us.szExpAsp, the aspect hook; an expression error sets us.fExpOff (express.cpp:2230)", back: "nothing the dump writes; only a pair's call carries one with an expression"},
	"=o":   {args: 1, admit: poolNever, writes: "us.fWriteFile, is.szFileOut: every later question would write its chart over the file (astrolog.cpp:333)", back: "nothing: not cleared, not in the dump"},
	"-Xbp": {admit: poolNever, writes: graphic, back: "nothing"},
	"-Xo":  {args: 1, admit: poolNever, writes: graphic, back: "nothing"},
	"-Xw":  {args: 1, admit: poolNever, writes: graphic, back: "nothing"},
	"_XJ":  {admit: poolNever, writes: graphic, back: "nothing"},
	"=Xm":  {admit: poolNever, writes: graphic, back: "nothing"},
	"=XQ":  {admit: poolNever, writes: graphic, back: "nothing"},
	"=XQ0": {admit: poolNever, writes: graphic, back: "nothing"},
	"=Xv0": {admit: poolNever, writes: graphic, back: "nothing"},
	":Xv":  {args: 1, admit: poolNever, writes: graphic, back: "nothing"},
	":YXG": {args: 1, admit: poolNever, writes: graphic, back: "nothing"},
	":Xs":  {args: 1, admit: poolNever, writes: graphic, back: "nothing"},
	":XS":  {args: 1, admit: poolNever, writes: graphic, back: "nothing"},
	":XI0": {args: 2, admit: poolNever, writes: graphic, back: "nothing"},
	":Xkv": {args: 1, admit: poolNever, writes: graphic, back: "nothing"},
	":YXf": {args: 1, admit: poolNever, writes: graphic, back: "nothing"},
	":YXg": {args: 1, admit: poolNever, writes: graphic, back: "nothing"},
	":YXx": {args: 1, admit: poolNever, writes: graphic, back: "nothing"},
	"=Xi":  {admit: poolNever, writes: graphic, back: "nothing"},
	"=XA":  {admit: poolNever, writes: graphic, back: "nothing"},
	"=XL":  {admit: poolNever, writes: graphic, back: "nothing"},
	"-Xs":  {args: 1, admit: poolNever, writes: graphic, back: "nothing"},
	"-XS":  {args: 1, admit: poolNever, writes: graphic, back: "nothing"},
	"=Xx":  {admit: poolNever, writes: graphic, back: "nothing"},
	"=Xx0": {admit: poolNever, writes: graphic, back: "nothing"},
	"=Xr":  {admit: poolNever, writes: graphic, back: "nothing"},
	"_Xu":  {admit: poolNever, writes: graphic, back: "nothing"},
	"_Xt":  {admit: poolNever, writes: graphic, back: "nothing"},
}

var (
	// poolValue is a word that may stand where a switch takes a value while
	// spelled like a switch: a signed number, a zone or a time.
	poolValue = regexp.MustCompile(`^-?[0-9][0-9.:]*$`)
	// poolListItem is an object or aspect number in a -R list.
	poolListItem = regexp.MustCompile(`^[0-9]+$`)
	// poolNumber is a word a switch with an optional number would take as its
	// own (_s, _Ys, :sz, -w, -d ...: their cases read a following number).
	poolNumber = regexp.MustCompile(`^[-+]?[0-9.]`)
)

// poolSwitches cuts a call's own words (CallHead not included) into its
// switches by the rule's argument shapes. A word in a switch's place that the
// rule has no line for, a value spelled like a switch that is not a number,
// or a call that ends inside a switch's values is an error naming it.
func poolSwitches(argv []string) (sw []string, at []int, err error) {
	for i := 0; i < len(argv); {
		name := argv[i]
		line, ok := poolRule[name]
		if !ok {
			return nil, nil, fmt.Errorf("%q has no line in the pool rule", name)
		}
		sw, at = append(sw, name), append(at, i)
		i++
		if i+line.args > len(argv) {
			return nil, nil, fmt.Errorf("%q takes %d words, the call ends first", name, line.args)
		}
		for _, v := range argv[i : i+line.args] {
			if !line.text && v != "" && strings.ContainsRune("-=_:", rune(v[0])) && !poolValue.MatchString(v) {
				return nil, nil, fmt.Errorf("%q takes %q as its value, a word spelled like a switch", name, v)
			}
		}
		i += line.args
		switch {
		case line.list:
			for i < len(argv) && poolListItem.MatchString(argv[i]) {
				i++
			}
		case line.opt:
			if i < len(argv) && poolNumber.MatchString(argv[i]) {
				i++
			}
		case line.args == 0 && i < len(argv) && poolNumber.MatchString(argv[i]):
			return nil, nil, fmt.Errorf("%q is followed by %q, which Astrolog may read as its value", name, argv[i])
		}
	}
	return sw, at, nil
}

// poolAdmits says whether a call may be asked of an instance, and if not, why.
// files holds the text of each staged chart file by the index of its path in
// argv; a file switch whose files are not all given keeps its call on a spawn.
func poolAdmits(argv []string, files map[int]string) (bool, string) {
	sw, at, err := poolSwitches(argv)
	if err != nil {
		return false, err.Error()
	}
	for k, name := range sw {
		line := poolRule[name]
		switch line.admit {
		case poolNever:
			return false, fmt.Sprintf("%q is never pooled: %s", name, line.writes)
		case poolAdmitMoonFilter:
			if !isMoonEventFilter(argv[at[k]+1]) {
				return false, fmt.Sprintf("%q with an expression other than the Moon filter", name)
			}
		case poolAdmitReformPin:
			if !slices.Equal(argv[at[k]:at[k]+1+line.args], reformPin) {
				return false, fmt.Sprintf("%q with a changeover other than %q", name, strings.Join(reformPin[1:], " "))
			}
		case poolAdmitAspectPrefix:
			end := len(argv)
			if k+1 < len(at) {
				end = at[k+1]
			}
			for n, w := range argv[at[k]+1 : end] {
				if w != strconv.Itoa(n+1) {
					return false, fmt.Sprintf("%q with a list that is not 1, 2, 3 ...", name)
				}
			}
		case poolAdmitFiles:
			for j := at[k] + 1; j <= at[k]+line.args; j++ {
				text, ok := files[j]
				if !ok {
					return false, fmt.Sprintf("%q reads a file the pool was not given", name)
				}
				if why := poolChartFileProblem(text); why != "" {
					return false, fmt.Sprintf("%q reads a file the rule does not cover: %s", name, why)
				}
			}
		}
	}
	if why := poolNameProblem(sw); why != "" {
		return false, why
	}
	if why := poolMomentProblem(sw); why != "" {
		return false, why
	}
	return true, ""
}

// poolNameProblem: no -q form but -qc writes the chart's name and place
// (astrolog.cpp:2125), so a call that casts a chart and prints its header
// shows the last question's name on an instance, the base's on a spawn
// (2026-12-08: "chart for Foo" after a -zi Foo question). Such a call must
// carry its own -zi. A day search alone prints no chart name (it labels
// events from ciDefa.loc, charts3.cpp:224); beside a chart with a header it
// does not spare it. A chart file must hold -zi itself.
func poolNameProblem(sw []string) string {
	casts, names, headers, searches := false, false, false, false
	for _, name := range sw {
		switch name {
		case "-qj", "-qb", "-qd", "-qm", "-qy":
			casts = true
		case "-zi":
			names = true
		}
		switch poolRule[name].kind {
		case poolHeader:
			headers = true
		case poolSearch:
			searches = true
		}
	}
	if casts && !names && (headers || !searches) {
		return "a chart cast without its name and place (-zi)"
	}
	return ""
}

// poolMomentProblem: -qag casts the changeover chart and then puts the
// chart before it back, with is.fHaveInfo set (astrolog.cpp:2145), so a call
// that holds it and no chart of its own prints the last question's chart on an
// instance and the base's on a spawn. Such a call must cast or read its chart.
func poolMomentProblem(sw []string) string {
	changeover, chart := false, false
	for _, name := range sw {
		switch name {
		case "-qag":
			changeover = true
		case "-qj", "-qb", "-qd", "-qm", "-qy", "-i", "-r0", "-rt":
			chart = true
		}
	}
	if changeover && !chart {
		return "the changeover (-qag) without a chart of its own"
	}
	return ""
}

// isMoonEventFilter says the expression is moonEventFilter's, for some object.
func isMoonEventFilter(expr string) bool {
	f := strings.Fields(expr)
	if len(f) != 11 {
		return false
	}
	n, err := strconv.Atoi(f[3])
	return err == nil && n >= 0 && moonEventFilter(n)[1] == expr
}

// poolChartFiles are the switches a pooled chart file may hold: the moment,
// the place, the labels and the frame, each read like a call's own.
var poolChartFiles = map[string]bool{"-qj": true, "-qb": true, "-zl": true, "-zZ": true, "-zi": true, "-c": true, "_s": true, "=s": true, "_Ys": true}

// poolChartFileProblem says what keeps a staged chart file off the pool, or
// "": every line's switches must be lines of the rule a chart file may hold,
// each line whole (Astrolog runs a file line by line, FProcessSwitchFile,
// io.cpp:234), and the file must set the whole chart: a moment (-qj or -qb)
// and, after it, -zi, since no -q form but -qc sets the name and place and a
// pooled instance would otherwise show the last question's.
func poolChartFileProblem(text string) string {
	lines := chartFileLines(text)
	if len(lines) == 0 || !strings.HasPrefix(lines[0], "@") {
		return "not a switch file"
	}
	moment, labels := false, false
	for n, l := range lines {
		toks := astrologTokens(l)
		if n == 0 {
			toks = toks[1:] // the @ word is a no-op (astrolog.cpp:2912)
		}
		for k, t := range toks {
			if strings.HasPrefix(t, ";") {
				toks = toks[:k] // the rest of the line is not read (astrolog.cpp:2909)
				break
			}
		}
		sw, _, err := poolSwitches(toks)
		if err != nil {
			return fmt.Sprintf("line %d: %v", n+1, err)
		}
		for _, s := range sw {
			if !poolChartFiles[s] {
				return fmt.Sprintf("line %d: %q", n+1, s)
			}
			switch s {
			case "-qj", "-qb":
				moment, labels = true, false
			case "-zi":
				labels = moment
			}
		}
	}
	if !moment || !labels {
		return "it does not set the moment and, after it, the name and place"
	}
	return ""
}

// poolChartFileMax is the most a staged chart file may hold to be read for
// admission; Sextile's own are under a kilobyte.
const poolChartFileMax = 64 << 10

// poolAdmitsCall is poolAdmits over a call as it will run: the files its file
// switches name are read from disk.
func poolAdmitsCall(argv []string) (bool, string) {
	sw, at, err := poolSwitches(argv)
	if err != nil {
		return false, err.Error()
	}
	files := map[int]string{}
	for k, name := range sw {
		line := poolRule[name]
		if line.admit != poolAdmitFiles {
			continue
		}
		for j := at[k] + 1; j <= at[k]+line.args; j++ {
			b, err := readChartFile(argv[j])
			if err != nil {
				return false, fmt.Sprintf("%q: %v", name, err)
			}
			files[j] = b
		}
	}
	return poolAdmits(argv, files)
}

func readChartFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, poolChartFileMax+1))
	if err != nil {
		return "", err
	}
	if len(b) > poolChartFileMax {
		return "", fmt.Errorf("a chart file over %d bytes", poolChartFileMax)
	}
	return string(b), nil
}
