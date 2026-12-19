// Command sextile starts the screen: it opens the scratch session, runs the
// screen on the alternate screen, and says on stderr what the screen could not
// say once it is gone. Cut from the old program (sextile-play c4607bad
// cmd/sextile/main.go) to what the new screen builds; what it does not build
// yet it refuses rather than ignores.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile"
	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/env"
	"github.com/cruiserxyz/sextile/internal/preview"
	"github.com/cruiserxyz/sextile/internal/screen"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/settings"
	"github.com/cruiserxyz/sextile/internal/store"
)

func main() {
	// Flags first: the flag package answers --help and -h itself and exits,
	// before anything else runs.
	opts := registerFlags(flag.CommandLine)
	flag.Parse()
	env.Load() // a dev .env can set the launcher's word, NO_COLOR and the XDG bases
	os.Exit(runMain(opts, flag.Args(), runProgram))
}

// runMain is the program after its flags and environment: it answers
// --version and `settings`, runs the screens, and at their end leaves nothing
// of the run behind, the wheel's picture and the run's folder included. It
// answers the exit status.
func runMain(opts *options, args []string, run func(tea.Model) ran) int {
	// --version answers before anything touches the screen, a chart folder or
	// a session
	if opts.version {
		return runVersion(os.Stdout)
	}
	if len(args) > 0 && args[0] == "settings" {
		return runSettings(opts, args[1:], os.Stdout, os.Stderr)
	}
	cfg := screen.Config{Accessible: opts.accessible, Color: resolveColorMode(opts.color), Version: runningVersion(), Copyright: sextile.Copyright()}
	l, err := prepareLaunch(opts)
	if err != nil {
		fmt.Fprintln(os.Stderr, screen.ChartsFolderRefusal("", err))
		return 2
	}
	switch {
	case l.unusable != nil:
		fmt.Fprintln(os.Stderr, screen.SettingsRefusal(l.unusable))
		return 1
	case l.refused != nil:
		fmt.Fprintln(os.Stderr, screen.SessionRefusal(l.refused))
		return 1
	}
	if err := recordLauncherWord(store.ChartsDir()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	// the folders a killed or crashed run left, its wheel picture among
	// them, go before this run makes its own; a refused start changes nothing
	_ = astrolog.SweepEndedRuns()
	m := screen.New(screen.Options{Config: cfg, Session: l.session, Settings: l.settings, Flags: startFlags(opts), StartNote: l.note})
	status := runScreens(m, &l, cfg, startFlags(opts), run)
	astrolog.ClosePool()  // os.Exit runs no deferred call: no instance's folder is left
	_ = preview.Cleanup() // the picture's server stops, its viewer and file go
	_ = astrolog.RemoveRunTemp()
	runtime.KeepAlive(l.session) // the descriptor holding the lock lives as long as the program
	return status
}

// switcher is the final model's switch: the session it ended to switch to.
type switcher interface{ SwitchTo() string }

var _ switcher = screen.Model{}

// ran is how one screen's run ended.
type ran struct {
	status int
	// switchTo is the session the run ended to switch to: "" when it ended
	// any other way, a signal or a failed run included.
	switchTo string
}

// runScreens runs the first screen, then one more for each switch: only the
// screen's start runs again, on the chosen session; the launcher's one-time
// actions ran once before. It returns the last run's status.
func runScreens(first screen.Model, l *launch, cfg screen.Config, flags settings.Flags, run func(tea.Model) ran) int {
	r := run(first)
	for r.switchTo != "" && l.session != nil {
		// the wheel of the session left is not shown in the next one
		_ = preview.Reset()
		next, err := nextScreen(r.switchTo, l, cfg, flags)
		if err != nil {
			fmt.Fprintln(os.Stderr, screen.SettingsRefusal(err))
			return 1
		}
		r = run(next)
	}
	return r.status
}

// openChosen opens the session a switch chose; a test watches the order.
var openChosen = store.OpenExisting

// openNew makes the fresh session a switch to door.NewSession chose.
var openNew = store.NewSession

// nextScreen is the screen a switch to identity starts. The chosen session is
// opened while the left one is still held; only once it is open is the left
// one closed. If it cannot be opened, the left one, never let go, is started
// again, and the screen says why. The settings are read again: the screen
// that ended may have changed them, and a file it cannot use is the error.
func nextScreen(identity string, l *launch, cfg screen.Config, flags settings.Flags) (screen.Model, error) {
	// The settings first: a refusal of them takes no lock on the chosen one.
	st, _, err := settings.Read()
	if err != nil {
		return screen.Model{}, err
	}
	opt := nextOptions(identity, l, flags)
	opt.Config, opt.Settings = cfg, st
	return screen.New(opt), nil
}

// nextOptions opens the chosen session, or keeps the left one with the
// reason it was refused.
func nextOptions(identity string, l *launch, flags settings.Flags) screen.Options {
	opt := screen.Options{Session: l.session, Flags: flags}
	open := openChosen
	if identity == door.NewSession {
		open = func(chartsDir, _ string) (*store.SessionHandle, error) { return openNew(chartsDir) }
	}
	chosen, err := open(store.ChartsDir(), identity)
	if err != nil {
		opt.SwitchRefused = err
		return opt
	}
	l.session.Close()
	l.session, opt.Session = chosen, chosen
	return opt
}

// startFlags are the flags the settings popup shows as "a flag": the
// colour, the accessible view and, when given, the charts folder as
// prepareLaunch made it absolute.
func startFlags(opts *options) settings.Flags {
	f := settings.Flags{Color: opts.color, Accessible: opts.accessible, WheelWay: wheelWay()}
	if opts.chartsDir != "" {
		f.ChartsDir = os.Getenv("SEXTILE_CHARTS_DIR")
	}
	return f
}

// recordLauncherWord writes the charts folder's position the launcher handed
// over, before the first frame: SEXTILE_ORIGINALS_SET=<word> is --originals,
// and a word that cannot be recorded stops the launch with the reason;
// SEXTILE_ORIGINALS_CREATED=1 means the launcher made the folder, which is
// recorded as add, and if that fails the folder stays at ask.
func recordLauncherWord(dir string) error {
	if w := os.Getenv("SEXTILE_ORIGINALS_SET"); w != "" {
		if err := store.SetPositionReplacing(dir, store.Position(w)); err != nil {
			return errors.New(screen.ChartsFolderRefusal(w, err))
		}
		return nil
	}
	if os.Getenv("SEXTILE_ORIGINALS_CREATED") == "1" {
		_ = store.SetPosition(dir, store.PositionAdd)
	}
	return nil
}

// launch is what the start found before the screen runs. At most one of
// unusable (a settings file Sextile cannot use) and refused (a session that
// could not be opened) is set, and then nothing after it was done.
type launch struct {
	session  *store.SessionHandle
	settings settings.Settings
	// note is what the start says about a session it did not open (openStart).
	note     string
	unusable error
	refused  error
}

// prepareLaunch is the launch's order, and the order is the safety: after
// the environment (loaded first in main), the charts folder, so
// --charts-dir takes precedence before anything reads it; then the settings
// file, which stops the start before anything is written when Sextile
// cannot use it; then the session, which takes its lock and reads its index
// whole before anything else is read. A session that cannot be used ends the
// launch having changed nothing but the folder and the lock it made. With no settings file the start runs on the built-in
// values (decision 0133). err is an unusable --charts-dir.
func prepareLaunch(opts *options) (l launch, err error) {
	if opts.chartsDir != "" {
		abs, err := filepath.Abs(opts.chartsDir)
		if err != nil {
			return l, err
		}
		if err := os.Setenv("SEXTILE_CHARTS_DIR", abs); err != nil {
			return l, err
		}
	}
	st, _, serr := settings.Read()
	if serr != nil {
		l.unusable = serr
		return l, nil
	}
	session, note, serr := openStart(opts.session)
	if serr != nil {
		l.refused = serr
		return l, nil
	}
	l.session, l.note = session, note
	l.settings = st
	return l, nil
}

// runSettings is `sextile settings`: the rows of what is in force, as plain
// lines, with nothing written; with --defaults, a settings file of the
// built-in values. It returns the exit status.
func runSettings(opts *options, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("sextile settings", flag.ContinueOnError)
	fs.SetOutput(stderr)
	defaults := fs.Bool("defaults", false, "print a settings file of the built-in values, one comment per key")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *defaults {
		io.WriteString(stdout, settings.Defaults())
		return 0
	}
	charts := opts.chartsDir
	if charts != "" {
		if abs, err := filepath.Abs(charts); err == nil {
			charts = abs
		}
	}
	st, _, err := settings.Read()
	if err != nil {
		fmt.Fprintf(stderr, "sextile: %v\n", err)
		return 1
	}
	for _, r := range st.Rows(settings.Flags{Color: opts.color, ChartsDir: charts, Accessible: opts.accessible, WheelWay: wheelWay()}, settings.InForce{}) {
		fmt.Fprintf(stdout, "%s  %s  %s\n", r.Words, r.Value, r.Origin)
	}
	for _, n := range st.Notes {
		fmt.Fprintln(stderr, n)
	}
	return 0
}

// Terminal title stack (xterm): push saves the terminal's own title, pop puts
// it back. One push before the program's first title, one pop on every way out.
var (
	titlePush = "\x1b[22" + semicolon + "0t"
	titlePop  = "\x1b[23" + semicolon + "0t"
)

// semicolon is spelled apart: the terminal's parameter separator is not text
// for a person.
const semicolon = "\x3b"

func runProgram(m tea.Model) ran {
	return ranFrom(runProgramOn(m, os.Stdout, os.Stdin, os.Stderr))
}

// ranFrom is a run's end: a switch only when the run ended well and no
// signal came, which asks the program to end.
func ranFrom(status int, final tea.Model, signalled bool) ran {
	r := ran{status: status}
	if s, ok := final.(switcher); ok && status == 0 && !signalled {
		r.switchTo = s.SwitchTo()
	}
	return r
}

// runProgramOn runs one model on the alternate screen and returns the exit
// status, the model it ended with, and whether a signal came during the run
// (then the run ends the program, even if a switch had written its session). The terminal's own title is pushed before the program can set one,
// and popped by the deferred call, so a quit, Ctrl+C, a refused start
// and a panic that unwinds through here all give it back.
//
// A kill (SIGTERM), an interrupt (SIGINT) or a closed terminal (SIGHUP) ends
// the screen as ctrl+c does, so the session is written; a second one ends the
// loop without waiting for the answers still coming. If the loop ended before
// the quit wrote the session (the terminal gone, or that second signal), it is
// written here, once the writers that had begun have ended. The watch lasts
// until then, so a signal during that write does not cut it short; a third
// signal ends the program even while a writer holds it.
func runProgramOn(m tea.Model, out io.Writer, in io.Reader, stderr io.Writer) (int, tea.Model, bool) {
	io.WriteString(out, titlePush)
	defer io.WriteString(out, titlePop)
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion(), tea.WithOutput(out), tea.WithInput(in),
		tea.WithoutSignalHandler())
	var signalled atomic.Bool
	stop := endOnSignal(p, exitAtThird, &signalled)
	defer stop() // a panic through here ends the watch too
	final, err := p.Run()
	if e, ok := final.(endOutsider); ok {
		final = e.EndOutside()
	}
	stop() // the watch has ended, and a signal still queued is counted
	return finish(final, err, stderr), final, signalled.Load()
}

// exitAtThird is how the third signal ends the program.
var exitAtThird = os.Exit

// endOnSignal watches SIGTERM, SIGINT and SIGHUP: the first sends the
// screen its EndMsg, the second kills the program's loop, the third calls
// exit(1). Each one sets signalled. The returned stop ends the watch.
func endOnSignal(p *tea.Program, exit func(int), signalled *atomic.Bool) (stop func()) {
	sig := make(chan os.Signal, 3)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	done, ended := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(ended)
		for n := 1; ; n++ {
			select {
			case <-done:
				return
			case <-sig:
				signalled.Store(true)
				switch n {
				case 1:
					go p.Send(screen.EndMsg{}) // returns at once once the loop has ended
				case 2:
					p.Kill()
				default:
					exit(1)
					return
				}
			}
		}
	}()
	return sync.OnceFunc(func() {
		signal.Stop(sig)
		close(done)
		<-ended
		if len(sig) > 0 {
			signalled.Store(true)
		}
	})
}

// endOutsider is the final model's end when its loop ended before its quit
// had written the session.
type endOutsider interface{ EndOutside() tea.Model }

var _ endOutsider = screen.Model{}

// finish reports what the program left unsaid once the screen is restored,
// and returns the exit status: 1 if the program itself failed, else 0. A
// session that could not be written at quit is one line on stderr and does
// not change the status. A start that was refused says why, and its status is
// 1. A write to stderr that fails is ignored; there is nowhere left to report
// it.
func finish(final tea.Model, runErr error, stderr io.Writer) int {
	status := 0
	if runErr != nil {
		fmt.Fprintf(stderr, "sextile: %v\n", runErr)
		status = 1
	}
	if m, ok := final.(sessionReporter); ok {
		if err := m.WriteErr(); err != nil {
			fmt.Fprintf(stderr, "sextile: %v\n", err)
		}
	}
	if m, ok := final.(refusedStart); ok {
		if said := m.Refused(); said != "" {
			fmt.Fprintln(stderr, said)
			status = 1
		}
	}
	return status
}

// sessionReporter is the final model's one question after quit.
type sessionReporter interface{ WriteErr() error }

var _ sessionReporter = screen.Model{}

// refusedStart is the final model's words for a start that was refused.
type refusedStart interface{ Refused() string }

var _ refusedStart = screen.Model{}

type options struct {
	chartsDir  string
	accessible bool
	color      string
	version    bool
	session    string
}

func registerFlags(fs *flag.FlagSet) *options {
	opts := &options{}
	fs.StringVar(&opts.chartsDir, "charts-dir", "", "the `folder` your chart files are in")
	fs.BoolVar(&opts.accessible, "accessible", false, "draw everything with plain characters, names and numbers in place of signs and bars, and without colour unless --color says always")
	fs.StringVar(&opts.color, "color", "", "`when` to use colour: auto (the default), always or never")
	fs.StringVar(&opts.session, "session", "", "start in the session called `name`, capitals or not; if it cannot be opened, Sextile says so and starts as usual")
	fs.BoolVar(&opts.version, "version", false, "print Sextile's version and the Astrolog it finds, then stop; Astrolog is asked only for its version")
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "Sextile shows Astrolog's charts in the terminal.\n\nUse: sextile [options]\n\nOptions:\n")
		fs.PrintDefaults()
	}
	return opts
}

// resolveColorMode maps the --color flag and the environment to a colour
// mode. NO_COLOR forces Never; an explicit --color=always|never wins next; a
// flag left at "auto" defers to SEXTILE_COLOR; anything unrecognised is Auto.
func resolveColorMode(flagVal string) screen.ColorMode {
	if os.Getenv("NO_COLOR") != "" {
		return screen.ColorNever
	}
	mode := strings.ToLower(strings.TrimSpace(flagVal))
	if mode == "" || mode == "auto" {
		mode = strings.ToLower(strings.TrimSpace(os.Getenv("SEXTILE_COLOR")))
	}
	switch mode {
	case "always", "on", "force":
		return screen.ColorAlways
	case "never", "off", "none":
		return screen.ColorNever
	default:
		return screen.ColorAuto
	}
}

// wheelWay is the way to show the wheel the environment sets, for the
// settings rows.
func wheelWay() string {
	w, _ := preview.FromEnvironment()
	return w
}
