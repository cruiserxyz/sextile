package astrolog

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

// An instance is one Astrolog in its -Q0 loop, asked one question at a time
// (workbench/rebuild/step-0p.md in sextile-control). Its pipes live only here:
// nothing outside this file reads or writes them.
//
// A question goes as one loop line:
//
//	-YYt '<begin>' -i <settings> <question> -M0 1 "-YYt '<end>'" -~Q2 'Switch 1'
//
// The settings file is what Astrolog started from, written by itself, then
// CallHead. So the question is answered as a spawn with CallHead in front
// answers it; -YYt prints the begin token before the cast,
// and the macro hooked on ~Q2 prints the end token after the chart. The answer
// is the bytes between the two tokens. Every other event (a timeout, a short
// write, an exit, bytes outside a begin and end pair, a late stderr byte) kills
// the instance: it is never asked again, and the caller asks a spawn.
type instance struct {
	cmd      *exec.Cmd
	stdin    *os.File
	stdout   *os.File
	stderr   *os.File
	dir      string
	settings string // Astrolog's own settings at start (as -od writes them), then CallHead
	banner   string // what Astrolog prints before each question, its prompt last
	buf      []byte // stdout read past the last answer
	dead     bool
	asked    int
	lastLine string
}

// poolLineLimit is the longest loop line an instance is given. Past about 256
// characters Astrolog ignores the rest of a loop line (Adverserial
// q-loop-line-limit); the end macro is last on the line, so a cut line would
// lose it. The whole encoded line is measured.
const poolLineLimit = 250

// settingsName is an instance's settings file. The loop line names it without
// its folder, which is the one Astrolog runs in: a line carries the same
// questions wherever that folder is.
const settingsName = "s.as"

const loopPrompt = "Input command line > "

var (
	// errNotCarried: the question cannot be written as one loop line; ask a spawn.
	errNotCarried = errors.New("astrolog pool: the question cannot be carried on a loop line")
	// errInstanceGone: the instance was killed asking this question; ask a spawn.
	errInstanceGone = errors.New("astrolog pool: the instance was discarded")
)

// loopResets put back what Astrolog's settings dump does not hold, each at
// the value a fresh spawn starts with on Astrolog's defaults; the start's
// probe refuses a base that sets one otherwise:
//   - -x 1, the harmonic (Adverserial q-loop-leak-sweep);
//   - =a0 _a, the aspect summary on and the aspect list off: InitVariables
//     clears the summary, whose default is on (data.cpp:69).
//
// The object every aspect and transit must involve (-RO), which the dump
// never writes either, is put back by the call head (objectBand): -RO 28 on
// one question left the next day search finding no transit at all (the pool
// lane, 2026-11-26).
var loopResets = []string{"-x", "1", "=a0", "_a"}

// resetFile is CallHead and loopResets written as an Astrolog settings file.
func resetFile() ([]byte, error) {
	b, err := asFile(append(CallHead(), loopResets...))
	if err != nil {
		return nil, fmt.Errorf("astrolog pool: reset %w", err)
	}
	return b, nil
}

// asFile is words written as an Astrolog settings file, one switch with its
// parameters per line (one line of it all draws "Too many parameters!").
func asFile(words []string) ([]byte, error) {
	var b strings.Builder
	b.WriteString("@AS800\n")
	for i, tok := range words {
		w, err := loopWord(tok)
		if err != nil {
			return nil, fmt.Errorf("%q: %w", tok, err)
		}
		if i > 0 && isSwitch(tok) {
			b.WriteString("\n")
		} else if i > 0 {
			b.WriteString(" ")
		}
		b.WriteString(w)
	}
	b.WriteString("\n")
	return []byte(b.String()), nil
}

// chartOfNow is the dump's line that starts Astrolog with a chart of now.
// Read on a loop line it casts that chart and leaves its name and place
// ("Current moment now", the default place) on the question's own chart.
// No call asks for now (hostFollowed "n"), so the line is dropped.
var chartOfNow = regexp.MustCompile(`^-n(\s|;|$)`)

// settingsFile is the dump without its chart-of-now line, then the reset
// file's lines after its header: one file, read first on every line.
func settingsFile(dumped string, reset []byte) ([]byte, error) {
	b, err := os.ReadFile(dumped)
	if err != nil {
		return nil, err
	}
	var kept []string
	dropped := 0
	for _, l := range strings.SplitAfter(string(b), "\n") {
		if chartOfNow.MatchString(l) {
			dropped++
			continue
		}
		kept = append(kept, l)
	}
	if dropped != 1 {
		return nil, fmt.Errorf("astrolog pool: the settings dump has %d chart-of-now lines, want 1", dropped)
	}
	out, err := transitRestrictionsAsTransit(strings.Join(kept, ""))
	if err != nil {
		return nil, err
	}
	if !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	_, body, ok := strings.Cut(string(reset), "\n")
	if !ok {
		return nil, fmt.Errorf("astrolog pool: a reset file without its header")
	}
	return []byte(out + body), nil
}

var number = regexp.MustCompile(`^-?[0-9.]+$`)

func isSwitch(tok string) bool {
	return tok != "" && strings.ContainsRune("-=_:", rune(tok[0])) && !number.MatchString(tok)
}

// loopWord is tok as Astrolog's line parser reads it back: bare when it holds
// no space or quote, else in the quote it does not hold. A token holding both
// quotes, a control character, or nothing printable it can quote is refused.
func loopWord(tok string) (string, error) {
	for _, r := range tok {
		if r < 0x20 || r == 0x7f {
			return "", errNotCarried
		}
	}
	switch {
	case tok == "":
		return `""`, nil
	case !strings.ContainsAny(tok, " \t'\""):
		return tok, nil
	case !strings.Contains(tok, `"`):
		return `"` + tok + `"`, nil
	case !strings.Contains(tok, "'"):
		return "'" + tok + "'", nil
	}
	return "", errNotCarried
}

func newToken() (string, error) {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "Q" + hex.EncodeToString(b), nil
}

// notOnALine is whether a word cannot go on a loop line. The instance keeps
// one folder for its life where a spawn gets a fresh one, so a switch that
// reads or writes a file (-o…, -i…, -r…, the picture switches -X…, the
// command-line files -Yq…, -Yo…, -Yi…) could find what an earlier question
// left, or overwrite the settings file every line reads; and a switch that
// reaches the loop itself (-Q…), a macro (-M…) or an expression or hook
// (-~…) could move the end marker; and a help listing (-H…) casts no chart,
// so the end marker, written after a chart's display, never comes. Such a
// question goes to a spawn.
// Astrolog reads a switch with any of its prefixes (-, =, _, :, /) or none
// at all ("i file" reads the file), so every word is read as one, prefix or
// not: data spelled like a switch (a chart named "irene") is refused too,
// and a spawn answers it, never wrongly.
func notOnALine(tok string) bool {
	if number.MatchString(tok) {
		return false
	}
	name := strings.TrimLeft(tok, "-=_:/")
	for _, p := range []string{"o", "i", "r", "X", "Q", "M", "~", "H", "Yq", "Yo", "YO", "Yi", "YI", "YY"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// encodeLine is the loop line for argv with the given tokens, or
// errNotCarried. A token that occurs in the question is refused here, so the
// caller draws new ones.
func encodeLine(argv []string, begin, end string) (string, error) {
	words := []string{"-YYt", "'" + begin + "'", "-i", settingsName}
	for _, tok := range argv {
		if notOnALine(tok) {
			return "", errNotCarried
		}
		if strings.Contains(tok, begin) || strings.Contains(tok, end) {
			return "", errTokenInQuestion
		}
		w, err := loopWord(tok)
		if err != nil {
			return "", err
		}
		words = append(words, w)
	}
	words = append(words, "-M0", "1", `"-YYt '`+end+`'"`, "-~Q2", "'Switch 1'")
	line := strings.Join(words, " ")
	if len(line) > poolLineLimit {
		return "", errNotCarried
	}
	return line, nil
}

var errTokenInQuestion = errors.New("astrolog pool: a token occurs in the question")

// startInstance starts one Astrolog in its loop, in a fresh empty folder (as a
// spawn runs, so no astrolog.as of the working folder is read), stdout line
// buffered through stdbuf (over a plain pipe the loop holds every answer until
// it exits: Adverserial q-loop-stderr-order). It asks a probe question and
// returns the instance only when the answer comes in time and equals what the
// probe's spawn prints.
func startInstance(ctx context.Context, timeout time.Duration) (*instance, error) {
	stdbuf, err := exec.LookPath("stdbuf")
	if err != nil {
		return nil, fmt.Errorf("astrolog pool: no stdbuf: %w", err)
	}
	if _, err := exec.LookPath(binary); err != nil {
		return nil, ErrNotInstalled
	}
	reset, err := resetFile()
	if err != nil {
		return nil, err
	}
	dir, err := privateTempDir("sextile-pool-*")
	if err != nil {
		return nil, err
	}
	in := &instance{dir: dir, settings: filepath.Join(dir, settingsName)}
	dumped := filepath.Join(dir, "d.as")
	// The settings a fresh spawn starts from (Astrolog's defaults, then the
	// user's astrolog.as), written by Astrolog itself. CallHead resets only
	// what it names; a setting Sextile leaves to the user's file (the house
	// system, the aspect set) would otherwise carry from one question to the
	// next. Read first on every line, it puts them back.
	dump := astrologCommand(ctx, nil, "-od", dumped, "-n")
	dump.Dir = dir
	if err := dump.Run(); err != nil {
		in.kill()
		return nil, fmt.Errorf("astrolog pool: the settings dump: %w", err)
	}
	settings, err := settingsFile(dumped, reset)
	if err != nil {
		in.kill()
		return nil, err
	}
	if err := os.WriteFile(in.settings, settings, 0o600); err != nil {
		in.kill()
		return nil, err
	}
	inTime, stop := context.WithTimeout(ctx, timeout)
	err = baseAspectsInOrder(inTime, dir)
	stop()
	if err != nil {
		in.kill()
		return nil, err
	}
	var opened []*os.File // every pipe end, closed on a failure before the instance holds them
	failStart := func(err error) (*instance, error) {
		for _, f := range opened {
			f.Close()
		}
		in.kill()
		return nil, err
	}
	pipe := func() (*os.File, *os.File, error) {
		r, w, err := os.Pipe()
		if err == nil {
			opened = append(opened, r, w)
		}
		return r, w, err
	}
	inR, inW, err := pipe()
	if err != nil {
		return failStart(err)
	}
	outR, outW, err := pipe()
	if err != nil {
		return failStart(err)
	}
	errR, errW, err := pipe()
	if err != nil {
		return failStart(err)
	}
	in.cmd = astrologCommand(context.Background(), []string{stdbuf, "-oL"}, "-Q0")
	in.cmd.Dir = dir
	// A stdbuf may unpack its library into a folder of its own in TMPDIR and
	// leave it there (the Rust coreutils' does): its TMPDIR is the instance's
	// private folder, which goes with the instance.
	in.cmd.Env = append(in.cmd.Environ(), "TMPDIR="+dir)
	in.cmd.Stdin, in.cmd.Stdout, in.cmd.Stderr = inR, outW, errW
	if err := in.cmd.Start(); err != nil {
		return failStart(err)
	}
	inR.Close()
	outW.Close()
	errW.Close()
	in.stdin, in.stdout, in.stderr = inW, outR, errR
	// The banner and prompt come only once Astrolog reads its first line:
	// stdin is a pipe, so nothing flushes the prompt before. The probe's
	// answer brings them, and every later answer is held to them.
	// The probe also holds the instance to the base where the loop resets
	// what the dump does not hold (loopResets: the harmonic, the required
	// object, the aspect summary): a base that sets one otherwise answers
	// this chart and its aspect list unlike a spawn, and is refused.
	probe := []string{"-qa", "1", "1", "2000", "12:00", "0", "0E", "0N", "-v", "-aa"}
	got, warn, err := in.ask(ctx, probe, timeout)
	if err != nil {
		in.kill()
		return nil, fmt.Errorf("astrolog pool: the probe: %w", err)
	}
	want, wantWarn, err := spawnPlain(ctx, probe)
	if err != nil {
		in.kill()
		return nil, fmt.Errorf("astrolog pool: the probe's spawn: %w", err)
	}
	if got != want || warn != wantWarn {
		in.kill()
		return nil, fmt.Errorf("%w: the probe's answer is not a spawn's", errBaseUnlike)
	}
	return in, nil
}

// spawnPlain is a spawn as spawn() makes one (CallHead in front, a fresh empty
// folder), its two streams apart. It is what an instance's answers are held to.
func spawnPlain(ctx context.Context, argv []string) (stdout, stderr string, err error) {
	dir, err := privateTempDir("sextile-s-*")
	if err != nil {
		return "", "", err
	}
	defer os.RemoveAll(dir)
	cmd := astrologCommand(ctx, nil, append(CallHead(), argv...)...)
	cmd.Dir = dir
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	err = cmd.Run()
	return o.String(), e.String(), err
}

// ask asks one question and returns its stdout and the stderr written while
// it was answered. On any error but errNotCarried the instance is dead.
func (in *instance) ask(ctx context.Context, argv []string, timeout time.Duration) (stdout, stderr string, err error) {
	if in.dead {
		return "", "", errInstanceGone
	}
	var line, begin, end string
	for range 3 {
		if begin, err = newToken(); err != nil {
			return "", "", in.fail("no token: %v", err)
		}
		if end, err = newToken(); err != nil {
			return "", "", in.fail("no token: %v", err)
		}
		line, err = encodeLine(argv, begin, end)
		if !errors.Is(err, errTokenInQuestion) {
			break
		}
	}
	if err != nil {
		return "", "", errNotCarried
	}
	// No warning may have come since the last answer.
	if late, err := in.drain(in.stderr); late != "" || err != nil {
		return "", "", in.fail("a warning after the last answer: %q (%v)", late, err)
	}
	in.asked++
	in.lastLine = line
	if n, werr := in.stdin.WriteString(line + "\n"); werr != nil || n != len(line)+1 {
		return "", "", in.fail("a short write (%d of %d): %v", n, len(line)+1, werr)
	}
	deadline := time.Now().Add(timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	// A cancelled question ends the wait at once; the instance, mid-answer,
	// is discarded.
	stop := context.AfterFunc(ctx, func() { in.stdout.SetReadDeadline(time.Now()) })
	defer stop()
	if err := in.readUntil(ctx, end, deadline); err != nil {
		return "", "", in.fail("no end marker: %v", err)
	}
	// What follows the end marker (the next banner, flushed line by line) is
	// kept: it is the next question's prelude.
	cut := bytes.Index(in.buf, []byte(end)) + len(end)
	got := string(in.buf[:cut])
	in.buf = append([]byte(nil), in.buf[cut:]...)
	// In front of the answer: the loop's banner and prompt the first time,
	// later the prompt alone (the banner came after the last answer, checked
	// there); then the newline Astrolog writes on reading the line, and the
	// begin marker. Anything else is output the instance was not asked for.
	head := "\n" + begin
	at := strings.Index(got, head)
	if at < 0 || strings.Count(got, begin) != 1 {
		return "", "", in.fail("no begin marker: %q", trimTo(got, 80))
	}
	prelude := got[:at]
	switch {
	case in.banner == "":
		if !strings.HasPrefix(prelude, "** Astrolog version ") || !strings.HasSuffix(prelude, loopPrompt) {
			return "", "", in.fail("an unknown banner: %q", trimTo(prelude, 80))
		}
		in.banner = prelude
	case prelude != loopPrompt:
		return "", "", in.fail("output between answers: %q", trimTo(prelude, 80))
	}
	answer := strings.TrimSuffix(got[at+len(head):], end)
	// Warnings come before the end marker (Adverserial q-loop-stderr-order):
	// what stderr holds now is this question's.
	warn, err := in.drain(in.stderr)
	if err != nil {
		return "", "", in.fail("stderr: %v", err)
	}
	// After the end marker the loop prints two newlines and its banner, and
	// nothing else; its prompt waits for the next line. Output there is the
	// rest of an answer the end marker cut short (a =v0 listing of one to
	// three objects prints its banner there): the answer is not returned.
	tail := "\n\n" + strings.TrimSuffix(in.banner, loopPrompt)
	if err := in.readUntilLen(ctx, len(tail), deadline); err != nil || string(in.buf[:len(tail)]) != tail {
		return "", "", in.fail("output after the end marker: %q", trimTo(string(in.buf), 80))
	}
	in.buf = append([]byte(nil), in.buf[len(tail):]...)
	// Nothing after the banner: the prompt waits for the next line.
	extra, derr := in.drain(in.stdout)
	if len(in.buf) > 0 || extra != "" || derr != nil {
		return "", "", in.fail("output after the banner: %q (%v)", trimTo(string(in.buf)+extra, 80), derr)
	}
	// The banner is flushed after the answer's display; a warning written by
	// then is this question's too. One written later still would be lost to
	// this answer and refused at the next question; Astrolog writes none so
	// (Adverserial q-loop-stderr-order: no stderr write between an end
	// marker and the next read of stdin).
	more, err := in.drain(in.stderr)
	if err != nil {
		return "", "", in.fail("stderr: %v", err)
	}
	return answer, warn + more, nil
}

// readUntilLen reads stdout into in.buf until it holds n bytes.
func (in *instance) readUntilLen(ctx context.Context, n int, deadline time.Time) error {
	chunk := make([]byte, 4096)
	for len(in.buf) < n {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := in.stdout.SetReadDeadline(deadline); err != nil {
			return err
		}
		// a cancel between the check above and this deadline would be
		// overwritten by it: look again, after
		if err := ctx.Err(); err != nil {
			return err
		}
		m, err := in.stdout.Read(chunk)
		in.buf = append(in.buf, chunk[:m]...)
		if err != nil {
			return err
		}
	}
	return nil
}

func trimTo(s string, n int) string {
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

// readUntil reads stdout into in.buf until it holds mark, or fails at the
// deadline or at the end of the stream.
func (in *instance) readUntil(ctx context.Context, mark string, deadline time.Time) error {
	chunk := make([]byte, 4096)
	for !bytes.Contains(in.buf, []byte(mark)) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := in.stdout.SetReadDeadline(deadline); err != nil {
			return err
		}
		// a cancel between the check above and this deadline would be
		// overwritten by it: look again, after
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := in.stdout.Read(chunk)
		in.buf = append(in.buf, chunk[:n]...)
		if err != nil {
			return err
		}
	}
	return nil
}

// drain reads what f holds now, without waiting. A read deadline of now is
// not that: Go's poller refuses a read whose deadline has passed before it
// asks the pipe, so bytes already there would go unseen.
func (in *instance) drain(f *os.File) (string, error) {
	rc, err := f.SyscallConn()
	if err != nil {
		return "", err
	}
	var out []byte
	chunk := make([]byte, 4096)
	for {
		var n int
		var rerr error
		if err := rc.Read(func(fd uintptr) bool {
			n, rerr = syscall.Read(int(fd), chunk)
			return true // never wait
		}); err != nil {
			return string(out), err
		}
		if n > 0 {
			out = append(out, chunk[:n]...)
			continue
		}
		if errors.Is(rerr, syscall.EAGAIN) {
			return string(out), nil // nothing more now
		}
		if rerr == nil {
			// a stream that has ended: the loop closed it, and a warning it
			// would write can no longer be seen
			return string(out), io.EOF
		}
		return string(out), rerr
	}
}

func (in *instance) fail(format string, args ...any) error {
	in.kill()
	return fmt.Errorf("%w: %s", errInstanceGone, fmt.Sprintf(format, args...))
}

// kill ends the instance for good and removes its folder, as spawn removes
// its own.
func (in *instance) kill() {
	if in.dead {
		return
	}
	in.dead = true
	if in.cmd != nil && in.cmd.Process != nil {
		_ = in.cmd.Process.Kill()
		_ = in.cmd.Wait()
	}
	for _, f := range []*os.File{in.stdin, in.stdout, in.stderr} {
		if f != nil {
			f.Close()
		}
	}
	if in.dir != "" {
		_ = os.RemoveAll(in.dir)
	}
}

// errBaseUnlike: the base sets something the loop puts back otherwise, so an
// instance on it answers unlike a spawn.
var errBaseUnlike = errors.New("astrolog pool: an instance on the base answers unlike a spawn")

// errBaseAspects: the base's aspect set cannot be put back between questions.
var errBaseAspects = errors.New("astrolog pool: the base's aspects are not 1 to n, or its expressions are off")

// baseAspectsInOrder checks that the base's aspects on are 1 to n with none
// off between them: the dump writes the set back only as -A n (the pool rule,
// poolAdmitAspectPrefix), and a call's -RA0 1 ... k would leave a gap of the
// base's undone. Astrolog prints no aspect set, so a month's day search is
// asked under a filter that holds only when the set is in order, and under one
// that never holds: the first must list more. A gap lists as little as the
// second, expressions off list the same in both, and so does a month with no
// events (a damaged ephemeris): none of those proves the set, and each is
// errBaseAspects. A probe that fails or runs out of time proves nothing about
// the base: its error is another, and the next call starts again.
func baseAspectsInOrder(ctx context.Context, dir string) error {
	lines := func(expr string) (int, error) {
		// -YQ 0 as CallHead: without it Astrolog waits for a key after a
		// screenful, and with no input it crashes
		cmd := astrologCommand(ctx, nil, "-YQ", "0", "-qm", "1", "2026", "-dm", "-~d", expr)
		cmd.Dir = dir
		out, err := cmd.Output()
		if err != nil && ctx.Err() != nil {
			return 0, ctx.Err() // the start was stopped: nothing is known
		}
		if err != nil {
			return 0, fmt.Errorf("astrolog pool: the aspect probe failed: %w", err)
		}
		n := 0
		for _, l := range strings.Split(string(out), "\n") {
			if strings.TrimSpace(l) != "" {
				n++
			}
		}
		return n, nil
	}
	never, err := lines("0")
	if err != nil {
		return err
	}
	inOrder, err := lines(aspectsInOrder)
	if err != nil {
		return err
	}
	if inOrder <= never {
		return errBaseAspects
	}
	return nil
}

// aspectsInOrder holds when every aspect up to the count is on: And over
// "Or Gt k Asps AspOn k" for each of Astrolog's 24 aspects.
var aspectsInOrder = func() string {
	e := "Or Gt 24 Asps AspOn 24"
	for k := 23; k >= 1; k-- {
		e = fmt.Sprintf("And Or Gt %d Asps AspOn %d %s", k, k, e)
	}
	return e
}()

// transitLineAsMain is how Astrolog 8.00's dump misnames the transit
// restrictions of objects 52 to 133 (io.cpp:1623-1630): -YR, the main
// restrictions' switch, with the transit values. Read back as they are, they
// would write the transit values over the main restrictions and never put the
// transit ones back.
var transitLineAsMain = regexp.MustCompile(`(?m)^-YR (52|79|84|109) `)

// transitRestrictionsAsTransit names those four lines -YRT, in the transit
// section only, and refuses a dump without exactly those four, in order.
func transitRestrictionsAsTransit(dump string) (string, error) {
	head, transit, ok := strings.Cut(dump, "; DEFAULT TRANSIT RESTRICTIONS:")
	if !ok {
		return "", fmt.Errorf("astrolog pool: the settings dump has no transit restrictions")
	}
	section, rest, _ := strings.Cut(transit, "\n\n-YR0 ")
	var firsts []string
	for _, m := range transitLineAsMain.FindAllStringSubmatch(section, -1) {
		firsts = append(firsts, m[1])
	}
	if strings.Join(firsts, " ") != "52 79 84 109" {
		return "", fmt.Errorf("astrolog pool: the settings dump's transit restrictions named -YR start at %v, want 52 79 84 109", firsts)
	}
	section = transitLineAsMain.ReplaceAllString(section, "-YRT $1 ")
	if rest != "" {
		section += "\n\n-YR0 " + rest
	}
	return head + "; DEFAULT TRANSIT RESTRICTIONS:" + section, nil
}
