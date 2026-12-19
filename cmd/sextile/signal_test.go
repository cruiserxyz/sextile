package main

import (
	"io"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/screen"
)

// endProbe is a screen that says when it runs, and what ended it: it quits
// at the screen's EndMsg, or holds on when hold is set.
type endProbe struct {
	running chan<- struct{}
	ended   chan<- string
	hold    bool
	// outside, when set, holds EndOutside until it is closed, as a writer
	// still running holds the screen's
	outside <-chan struct{}
}

func (p endProbe) Init() tea.Cmd {
	return func() tea.Msg { return startedMsg{} }
}

type startedMsg struct{}

func (p endProbe) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg.(type) {
	case startedMsg:
		close(p.running)
	case screen.EndMsg:
		p.ended <- "end"
		if !p.hold {
			return p, tea.Quit
		}
	}
	return p, nil
}

func (p endProbe) View() string { return "" }

// EndOutside says it was called, as the screen's writes the session there.
func (p endProbe) EndOutside() tea.Model {
	p.ended <- "outside"
	if p.outside != nil {
		<-p.outside
	}
	return p
}

// runProbe runs p through runProgramOn, sends sigs once it runs, and
// returns its exit status and stderr.
func runProbe(t *testing.T, p endProbe, running <-chan struct{}, sigs ...syscall.Signal) (int, string) {
	t.Helper()
	return runProbeOn(t, p, running, nil, sigs...)
}

// runProbeOn is runProbe whose input is failed with inputErr, when not nil,
// once the program runs.
func runProbeOn(t *testing.T, p endProbe, running <-chan struct{}, inputErr error, sigs ...syscall.Signal) (int, string) {
	t.Helper()
	in, w := io.Pipe()
	defer w.Close()
	var stderr strings.Builder
	done := make(chan int, 1)
	go func() { status, _, _ := runProgramOn(p, io.Discard, in, &stderr); done <- status }()
	select {
	case <-running:
	case <-time.After(10 * time.Second):
		t.Fatal("the program never ran")
	}
	if inputErr != nil {
		w.CloseWithError(inputErr)
	}
	for _, s := range sigs {
		if err := syscall.Kill(os.Getpid(), s); err != nil {
			t.Fatal(err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	select {
	case status := <-done:
		return status, stderr.String()
	case <-time.After(10 * time.Second):
		t.Fatal("the program did not end")
		return 0, ""
	}
}

// A kill, an interrupt or a closed terminal reaches the screen as its
// EndMsg, so the screen ends as ctrl+c ends it and writes the session; the
// program does not end under it.
func TestASignalEndsTheScreenAsCtrlCDoes(t *testing.T) {
	for _, s := range []syscall.Signal{syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP} {
		t.Run(s.String(), func(t *testing.T) {
			running, ended := make(chan struct{}), make(chan string, 4)
			status, stderr := runProbe(t, endProbe{running: running, ended: ended}, running, s)
			if status != 0 || stderr != "" {
				t.Errorf("exit %d, stderr %q; want 0 and nothing", status, stderr)
			}
			if got := drain(ended); !slices.Equal(got, []string{"end", "outside"}) {
				t.Errorf("the screen had %q, want its EndMsg, then EndOutside", got)
			}
		})
	}
}

// drain is what ch holds now.
func drain(ch <-chan string) []string {
	var out []string
	for {
		select {
		case s := <-ch:
			out = append(out, s)
		default:
			return out
		}
	}
}

// A loop ended under the screen, its terminal gone (input failing as a
// closed terminal's does), still gives the screen its EndOutside, where the
// session is written.
func TestALoopEndedUnderTheScreenStillEndsIt(t *testing.T) {
	running, ended := make(chan struct{}), make(chan string, 4)
	status, _ := runProbeOn(t, endProbe{running: running, ended: ended, hold: true}, running, syscall.EIO)
	if status != 1 {
		t.Errorf("exit %d, want 1 (the input failed)", status)
	}
	if got := drain(ended); !slices.Equal(got, []string{"outside"}) {
		t.Errorf("the screen had %q, want EndOutside alone", got)
	}
}

// A second signal does not wait for a screen that has not ended: the
// program stops, and the screen had its one EndMsg.
func TestASecondSignalDoesNotWait(t *testing.T) {
	running, ended := make(chan struct{}), make(chan string, 4)
	status, _ := runProbe(t, endProbe{running: running, ended: ended, hold: true}, running, syscall.SIGTERM, syscall.SIGTERM)
	if status != 1 {
		t.Errorf("exit %d, want 1 (the program killed)", status)
	}
	if got := drain(ended); !slices.Equal(got, []string{"end", "outside"}) {
		t.Errorf("the screen had %q, want its EndMsg, then EndOutside", got)
	}
}

// While the end outside waits on a writer, a first and a second signal do
// not cut it short, and a third ends the program.
func TestSignalsDuringTheEndOutside(t *testing.T) {
	exits := make(chan int, 4)
	old := exitAtThird
	exitAtThird = func(code int) { exits <- code }
	t.Cleanup(func() { exitAtThird = old })

	running, ended, release := make(chan struct{}), make(chan string, 4), make(chan struct{})
	in, w := io.Pipe()
	defer w.Close()
	done := make(chan int, 1)
	p := endProbe{running: running, ended: ended, hold: true, outside: release}
	go func() { status, _, _ := runProgramOn(p, io.Discard, in, io.Discard); done <- status }()
	<-running
	w.CloseWithError(syscall.EIO) // the terminal gone: the loop ends under the screen
	if got := <-ended; got != "outside" {
		t.Fatalf("the screen had %q, want EndOutside", got)
	}
	for i := 1; i <= 2; i++ {
		if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		time.Sleep(50 * time.Millisecond)
		select {
		case code := <-exits:
			t.Fatalf("signal %d during the end outside exited %d", i, code)
		case <-done:
			t.Fatalf("signal %d during the end outside ended it", i)
		default:
		}
	}
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case code := <-exits:
		if code != 1 {
			t.Errorf("the third signal exited %d, want 1", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the third signal did not end the program")
	}
	close(release)
	<-done
}
