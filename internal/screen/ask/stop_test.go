package ask

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

// A writer asked before the sitting ended but not begun when Stop came never
// runs: the quit came first, as on the old screen, where a command not yet run
// at the quit key was never run. Nothing of it lands as current.
func TestAWriterNotBegunAtStopNeverRuns(t *testing.T) {
	q := &queueRunner{}
	e := NewRun[Landing[string, string]](q)
	w := NewRow(e, Config{Policy: Every, Name: "writers"}, func(l Landing[string, string]) Landing[string, string] { return l })
	var ran atomic.Int32
	w.Want("refresh", func(context.Context) (string, error) { ran.Add(1); return "written", nil })
	e.Stop()
	q.runAll()
	if n := ran.Load(); n != 0 {
		t.Fatalf("the writer ran %d time(s) after the sitting ended before it began", n)
	}
	e.Close()
	if l, ok := e.Next(context.Background()); ok {
		t.Errorf("the writer that never began landed: %+v", l)
	}
	if n := e.Pending(); n != 0 {
		t.Errorf("pending %d after a run that never began", n)
	}
}

// A writer that had begun when Stop came finishes what it began; its answer
// lands fenced, never as current.
func TestAWriterBegunBeforeStopFinishes(t *testing.T) {
	q := &queueRunner{}
	e := NewRun[Landing[string, string]](q)
	w := NewRow(e, Config{Policy: Every, Name: "writers"}, func(l Landing[string, string]) Landing[string, string] { return l })
	began := make(chan struct{})
	release := make(chan struct{})
	var cancelled atomic.Bool
	w.Want("refresh", func(ctx context.Context) (string, error) {
		close(began)
		<-release
		cancelled.Store(ctx.Err() != nil)
		return "written", nil
	})
	go q.runAll()
	<-began
	e.Stop()
	closed := make(chan struct{})
	go func() { e.Close(); close(closed) }()
	select {
	case <-closed:
		t.Fatal("Close returned while a begun writer was still writing")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not return once the writer ended")
	}
	if cancelled.Load() {
		t.Error("Stop cancelled a begun writer's context")
	}
	l, ok := e.Next(context.Background())
	if !ok || l.Err != nil || l.Value != "written" {
		t.Fatalf("the begun writer's answer: %+v %v", l, ok)
	}
	if l.Current {
		t.Error("an answer that ended after the sitting ended lands as current")
	}
}

// Stop, then Close, then Stop and Close again: the sitting ends once, the
// runner hears Closing once, and Close still waits for every run.
func TestStopThenCloseEndsOnce(t *testing.T) {
	q := &queueRunner{}
	e := NewRun[string](q)
	r := NewRow(e, Config{Policy: Hard, Leading: true, Name: "text"}, func(l Landing[string, string]) string { return l.Value })
	r.Want("now", func(ctx context.Context) (string, error) { return "", ctx.Err() })
	e.Stop()
	if r.Want("later", func(context.Context) (string, error) { return "later", nil }) != 0 {
		t.Error("a want after Stop was taken")
	}
	e.Close()
	e.Stop()
	e.Close() // the quit's command and the program's end outside can both close
	if q.closing != 1 {
		t.Errorf("Closing called %d times, want 1", q.closing)
	}
	if e.Pending() != 0 {
		t.Errorf("pending %d after Close", e.Pending())
	}
}

// Stop cancels a begun run of a row that is not a writer, and stops a rest:
// what it rested for never begins.
func TestStopCancelsABegunReaderAndARest(t *testing.T) {
	q := &queueRunner{}
	e := NewRun[string](q)
	r := NewRow(e, Config{Policy: Hard, Leading: true, Name: "text"}, func(l Landing[string, string]) string { return l.Value })
	began := make(chan struct{})
	var got error
	r.Want("now", func(ctx context.Context) (string, error) {
		close(began)
		<-ctx.Done()
		got = ctx.Err()
		return "", ctx.Err()
	})
	done := make(chan struct{})
	go func() { q.runOne(0); close(done) }()
	<-began
	slow := NewRow(e, Config{Policy: Hard, Debounce: time.Hour, Name: "slow"}, func(l Landing[string, string]) string { return l.Value })
	var rested atomic.Int32
	slow.Want("x", func(context.Context) (string, error) { rested.Add(1); return "x", nil })
	e.Stop()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("a begun reader was not cancelled by Stop")
	}
	if !errors.Is(got, context.Canceled) {
		t.Errorf("the reader's context: %v", got)
	}
	q.runAll() // the rest fires: nothing may begin from it
	e.Close()
	if n := rested.Load(); n != 0 {
		t.Errorf("a run began from a rest after Stop: %d", n)
	}
}

// A run that never begins still wakes a reader already waiting in Next: once
// the sitting is over and the run has ended, Next returns, so a quit never
// hangs on a reader.
func TestARunThatNeverBeganWakesAWaitingReader(t *testing.T) {
	q := &queueRunner{}
	e := NewRun[string](q)
	r := NewRow(e, Config{Policy: Hard, Leading: true, Name: "text"}, func(l Landing[string, string]) string { return l.Value })
	r.Want("now", func(context.Context) (string, error) { return "now", nil })
	returned := make(chan bool, 1)
	go func() {
		_, ok := e.Next(context.Background())
		returned <- ok
	}()
	for e.Waiting() == 0 {
		time.Sleep(time.Millisecond)
	}
	e.Stop()
	time.Sleep(20 * time.Millisecond) // the reader wakes on Stop and waits again: a run is still out
	q.runAll()                        // the run never begins
	select {
	case ok := <-returned:
		if ok {
			t.Error("Next returned an answer for a run that never began")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a reader waiting in Next was never woken once the run that never began ended")
	}
}

// stopRunner is a queueRunner whose rests record that they were stopped.
type stopRunner struct {
	queueRunner
	stopped atomic.Int32
}

func (s *stopRunner) After(k Key, d time.Duration, fire func()) func() bool {
	s.queueRunner.Go(k, fire)
	return func() bool { s.stopped.Add(1); return true }
}

// Stop stops a rest's timer, not only its firing: a rest left armed would hold
// the row and the engine until it fired.
func TestStopStopsARestsTimer(t *testing.T) {
	s := &stopRunner{}
	e := NewRun[string](s)
	slow := NewRow(e, Config{Policy: Hard, Debounce: time.Hour, Name: "slow"}, func(l Landing[string, string]) string { return l.Value })
	slow.Want("x", func(context.Context) (string, error) { return "x", nil })
	e.Stop()
	if n := s.stopped.Load(); n != 1 {
		t.Errorf("the rest's timer was stopped %d time(s), want 1", n)
	}
	e.Close()
}
