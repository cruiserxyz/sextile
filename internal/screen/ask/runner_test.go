package ask

import (
	"context"
	"sync"
	"testing"
	"time"
)

// queueRunner keeps every run and rest until the test runs it.
type queueRunner struct {
	mu      sync.Mutex
	keys    []Key
	jobs    []func()
	closing int
}

func (q *queueRunner) Go(k Key, job func()) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.keys, q.jobs = append(q.keys, k), append(q.jobs, job)
}

func (q *queueRunner) After(k Key, _ time.Duration, fire func()) func() bool {
	q.Go(k, fire)
	return func() bool { return false }
}

func (q *queueRunner) Closing() {
	q.mu.Lock()
	q.closing++
	jobs := q.jobs
	q.jobs = nil
	q.mu.Unlock()
	for _, j := range jobs {
		j()
	}
}

// runOne runs the i-th piece of work still queued.
func (q *queueRunner) runOne(i int) {
	q.mu.Lock()
	j := q.jobs[i]
	q.jobs = append(q.jobs[:i:i], q.jobs[i+1:]...)
	q.mu.Unlock()
	j()
}

func (q *queueRunner) runAll() {
	q.mu.Lock()
	jobs := q.jobs
	q.jobs = nil
	q.mu.Unlock()
	for _, j := range jobs {
		j()
	}
}

// An engine made with a runner starts nothing itself: each run and rest is
// handed to the runner under its row's name, question and number.
func TestARunnerStartsTheWork(t *testing.T) {
	q := &queueRunner{}
	e := NewRun[string](q)
	r := NewRow(e, Config{Policy: Hard, Leading: true, Name: "text"}, func(l Landing[string, string]) string { return l.Value })
	r.Want("now", func(context.Context) (string, error) { return "answer", nil })
	if len(q.keys) != 1 || q.keys[0] != (Key{Row: "text", Question: "now", N: 1}) {
		t.Fatalf("keys %+v", q.keys)
	}
	if e.Pending() != 1 {
		t.Errorf("pending %d before the run, want 1", e.Pending())
	}
	q.runAll()
	if m, ok := e.Next(context.Background()); !ok || m != "answer" {
		t.Errorf("Next %q %v", m, ok)
	}
	// a rest is handed over with its own key
	slow := NewRow(e, Config{Policy: Hard, Debounce: time.Hour, Name: "slow"}, func(l Landing[string, string]) string { return l.Value })
	slow.Want("x", func(context.Context) (string, error) { return "x", nil })
	if k := q.keys[len(q.keys)-1]; k != (Key{Row: "slow", Rest: true, Question: "x", N: 1}) {
		t.Errorf("the rest's key %+v", k)
	}
}

// Close hands the queue to the runner (Closing) before it waits, so a
// writer's run still queued ends and Close returns. Not begun when the sitting
// ended, it ends without writing (TestAWriterNotBegunAtStopNeverRuns).
func TestCloseLetsTheRunnerFinish(t *testing.T) {
	q := &queueRunner{}
	e := NewRun[string](q)
	w := NewRow(e, Config{Policy: Every, Name: "writer"}, func(l Landing[string, string]) string { return l.Value })
	wrote := false
	w.Want("file", func(context.Context) (string, error) { wrote = true; return "w", nil })
	done := make(chan struct{})
	go func() { e.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not return")
	}
	if q.closing != 1 || wrote {
		t.Errorf("closing %d, written %v", q.closing, wrote)
	}
}

// Waiting counts the readers that will go on waiting: none while an answer
// waits to be taken, none whose context ended.
func TestWaitingCountsTheReadersThatWait(t *testing.T) {
	q := &queueRunner{}
	e := NewRun[string](q)
	r := NewRow(e, Config{Policy: Hard, Leading: true, Name: "text"}, func(l Landing[string, string]) string { return l.Value })
	ctx, stop := context.WithCancel(context.Background())
	got := make(chan string, 1)
	go func() { m, _ := e.Next(ctx); got <- m }()
	waitFor := func(n int) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for e.Waiting() != n {
			if time.Now().After(deadline) {
				t.Fatalf("Waiting %d, want %d", e.Waiting(), n)
			}
			time.Sleep(time.Millisecond)
		}
	}
	waitFor(1)
	r.Want("now", func(context.Context) (string, error) { return "a", nil })
	q.runAll()
	if m := <-got; m != "a" {
		t.Errorf("the reader returned %q", m)
	}
	waitFor(0)
	// a reader whose context ends is not counted, even before it returns
	go func() { e.Next(ctx); got <- "stopped" }()
	waitFor(1)
	stop()
	if e.Waiting() != 0 {
		t.Errorf("a stopped reader is counted: %d", e.Waiting())
	}
	<-got
}

// A reader whose context has ended takes no answer, though one waits: the
// answer waits for the next reader.
func TestAStoppedReaderTakesNoAnswer(t *testing.T) {
	q := &queueRunner{}
	e := NewRun[string](q)
	r := NewRow(e, Config{Policy: Hard, Leading: true, Name: "text"}, func(l Landing[string, string]) string { return l.Value })
	r.Want("now", func(context.Context) (string, error) { return "a", nil })
	q.runAll()
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if m, ok := e.Next(ctx); ok {
		t.Errorf("a stopped reader took %q", m)
	}
	next, done := context.WithTimeout(context.Background(), 5*time.Second)
	defer done()
	if m, ok := e.Next(next); !ok || m != "a" {
		t.Errorf("the next reader got %q %v", m, ok)
	}
}

// Each run's key carries its own request number: a Hard row asking A, B, A
// before any run starts hands over three keys.
func TestEachRunHasItsOwnKey(t *testing.T) {
	q := &queueRunner{}
	e := NewRun[string](q)
	r := NewRow(e, Config{Policy: Hard, Leading: true, Name: "text"}, func(l Landing[string, string]) string { return l.Value })
	run := func(context.Context) (string, error) { return "", nil }
	r.Want("A", run)
	r.Want("B", run)
	r.Want("A", run)
	want := []Key{{Row: "text", Question: "A", N: 1}, {Row: "text", Question: "B", N: 2}, {Row: "text", Question: "A", N: 3}}
	if len(q.keys) != 3 || q.keys[0] != want[0] || q.keys[1] != want[1] || q.keys[2] != want[2] {
		t.Errorf("keys %+v, want %+v", q.keys, want)
	}
}

// A stopped rest that fires changes nothing: two wants in one row's rest
// hand over two rests; the first, stopped, still fires (as a timer whose
// function had started) and starts no run; the newest rest then runs the
// newest want.
func TestAStoppedRestChangesNothing(t *testing.T) {
	q := &queueRunner{}
	e := NewRun[string](q)
	r := NewRow(e, Config{Policy: Hard, Debounce: time.Second, Name: "slow"}, func(l Landing[string, string]) string { return l.Value })
	r.Want("x", func(context.Context) (string, error) { return "x", nil })
	r.Want("y", func(context.Context) (string, error) { return "y", nil })
	runs := func() int {
		n := 0
		for _, k := range q.keys {
			if !k.Rest {
				n++
			}
		}
		return n
	}
	q.runOne(0) // the stopped rest
	if runs() != 0 {
		t.Fatalf("the stopped rest started a run: keys %+v", q.keys)
	}
	q.runAll() // the newest rest
	q.runAll() // the run it started
	if m, ok := e.Next(context.Background()); runs() != 1 || !ok || m != "y" {
		t.Errorf("%d runs (keys %+v), Next %q %v; want one run, y", runs(), q.keys, m, ok)
	}
}

// A reader already waiting when an answer arrives and its context ends, both
// before it resumes, takes no answer: a check made only when Next is entered
// leaves this race open.
func TestAWaitingReaderStoppedTakesNoAnswer(t *testing.T) {
	for range 20 {
		e := NewRun[string](&queueRunner{})
		ctx, stop := context.WithCancel(context.Background())
		type got struct {
			m  string
			ok bool
		}
		res := make(chan got, 1)
		go func() { m, ok := e.Next(ctx); res <- got{m, ok} }()
		deadline := time.Now().Add(5 * time.Second)
		for e.Waiting() != 1 {
			if time.Now().After(deadline) {
				t.Fatal("the reader never waited")
			}
			time.Sleep(time.Millisecond)
		}
		// the answer and the end, both before the reader can resume
		e.mu.Lock()
		e.out = append(e.out, "a")
		close(e.ready)
		e.ready = make(chan struct{})
		stop()
		e.mu.Unlock()
		if r := <-res; r.ok {
			t.Fatalf("a stopped reader took %q", r.m)
		}
		if e.Pending() != 1 {
			t.Fatalf("the answer did not wait for the next reader: %d pending", e.Pending())
		}
	}
}
