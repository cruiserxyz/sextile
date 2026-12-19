package astrolog

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

func job(id uint64, p Priority) *schedJob { return &schedJob{id: id, prio: p} }

func wantStep(t *testing.T, label string, got schedStep, start, stop []uint64) {
	t.Helper()
	if !slices.Equal(got.start, start) || !slices.Equal(got.stop, stop) {
		t.Errorf("%s: start %v stop %v, want start %v stop %v", label, got.start, got.stop, start, stop)
	}
}

// With one slot, the chart's text stops the later work running; the text
// starts only once that process has ended, and the stopped work after it.
func TestTheChartTextNeverWaitsWithOneSlot(t *testing.T) {
	s := newSched(1)
	wantStep(t, "a later search", s.submit(job(1, PriorityLater)), []uint64{1}, nil)
	wantStep(t, "the chart text", s.submit(job(2, PriorityText)), nil, []uint64{1})
	wantStep(t, "more work while the search's process ends", s.submit(job(3, PriorityLater)), nil, nil)
	wantStep(t, "the search's process ended", s.yield(1), []uint64{2}, nil)
	wantStep(t, "the text answered", s.finish(2), []uint64{1}, nil)
}

// The chart's text never stops the chart's text: the second waits its turn.
func TestTextNeverStopsText(t *testing.T) {
	s := newSched(1)
	wantStep(t, "text", s.submit(job(1, PriorityText)), []uint64{1}, nil)
	wantStep(t, "more text", s.submit(job(2, PriorityText)), nil, nil)
	wantStep(t, "the first answered", s.finish(1), []uint64{2}, nil)
}

// One stop per waiting text, not more: a slot already being freed is not
// freed twice.
func TestOneStopPerWaitingText(t *testing.T) {
	s := newSched(2)
	s.submit(job(1, PriorityLater))
	s.submit(job(2, PriorityFocused))
	wantStep(t, "the chart text", s.submit(job(3, PriorityText)), nil, []uint64{1})
	wantStep(t, "more later work", s.submit(job(4, PriorityLater)), nil, nil)
	one := newSched(1)
	one.submit(job(1, PriorityLater))
	wantStep(t, "text on one slot", one.submit(job(2, PriorityText)), nil, []uint64{1})
	wantStep(t, "more text, nothing left to stop", one.submit(job(3, PriorityText)), nil, nil)
}

// A job that writes a file is never stopped.
func TestAWriterIsNeverStopped(t *testing.T) {
	s := newSched(1)
	s.submit(&schedJob{id: 1, prio: PriorityLater, keep: true})
	wantStep(t, "the chart text", s.submit(job(2, PriorityText)), nil, nil)
	wantStep(t, "the write ended", s.finish(1), []uint64{2}, nil)
	if !writesFile(newExempt("test", "-o", "x").inDir("/tmp")) || writesFile(newExempt("test", "-HO")) {
		t.Error("writesFile does not tell the chart writer from a list")
	}
	// A writer is known by its declaration or its output word, never by its
	// folder: an output switch with no folder, any prefix, is a writer; a
	// folder alone is not; a declared writer is one whatever its words.
	for _, w := range []ExemptCall{newExempt("t", "-o", "/abs/x.as"), newExempt("t", "=o0", "f"), newExempt("t", "_Xo", "p.bmp"), newExempt("t", "-YO", "s.as"), newExempt("t", "-HO").writer()} {
		if !writesFile(w) {
			t.Errorf("%v is not known as a writer", w.argv)
		}
	}
	for _, w := range []ExemptCall{newExempt("t", "-HO").inDir("/tmp"), newExempt("t", "-qa", "1", "-30")} {
		if writesFile(w) {
			t.Errorf("%v is taken for a writer", w.argv)
		}
	}
}

// Later work never holds the kept slot: the focused panel's work starts at
// once with later work waiting.
func TestLaterWorkNeverHoldsTheKeptSlot(t *testing.T) {
	s := newSched(4)
	for id := uint64(1); id <= 5; id++ {
		s.submit(job(id, PriorityLater))
	}
	if n := len(s.running); n != 3 {
		t.Fatalf("%d later jobs run on four slots, want 3", n)
	}
	wantStep(t, "the focused panel", s.submit(job(9, PriorityFocused)), []uint64{9}, nil)
}

// Strictly by priority: text, focused, visible, later; first come first
// served within one.
func TestWorkStartsByPriority(t *testing.T) {
	s := newSched(1)
	s.submit(job(1, PriorityText))
	s.submit(job(2, PriorityLater))
	s.submit(job(3, PriorityVisible))
	s.submit(job(4, PriorityFocused))
	s.submit(job(5, PriorityFocused))
	var order []uint64
	for id := uint64(1); len(order) < 4; {
		step := s.finish(id)
		if len(step.start) != 1 {
			t.Fatalf("after %d: %v", id, step)
		}
		id = step.start[0]
		order = append(order, id)
	}
	if want := []uint64{4, 5, 3, 2}; !slices.Equal(order, want) {
		t.Errorf("started %v, want %v", order, want)
	}
}

// The stopped job is the most recently started of the lowest priority
// running, and goes back to the head of its queue once its process ended.
func TestTheStoppedJobIsTheNewestOfTheLowest(t *testing.T) {
	s := newSched(3)
	s.submit(job(1, PriorityLater))
	s.submit(job(2, PriorityLater))
	s.submit(job(3, PriorityFocused))
	s.submit(job(4, PriorityLater)) // queued: the later limit is reached
	wantStep(t, "text on full slots", s.submit(job(5, PriorityText)), nil, []uint64{2})
	wantStep(t, "its process ended", s.yield(2), []uint64{5}, nil)
	if q := s.queues[PriorityLater]; len(q) != 2 || q[0].id != 2 || q[1].id != 4 {
		t.Errorf("the later queue is %v, want the stopped job first", q)
	}
}

// A cancelled queued job never starts.
func TestACancelledJobNeverStarts(t *testing.T) {
	s := newSched(1)
	s.submit(job(1, PriorityLater))
	s.submit(job(2, PriorityFocused))
	wantStep(t, "cancel the queued", s.cancel(2), nil, nil)
	wantStep(t, "the running answered", s.finish(1), nil, nil)
}

// A question that names no priority is the focused panel's.
func TestAQuestionWithoutAPriorityIsFocused(t *testing.T) {
	if p := PriorityOf(context.Background()); p != PriorityFocused {
		t.Errorf("%v", p)
	}
	if p := PriorityOf(WithPriority(context.Background(), PriorityLater)); p != PriorityLater {
		t.Errorf("%v", p)
	}
}

// empty fails unless the door holds no job anywhere: nothing leaked.
func empty(t *testing.T, d *door) {
	t.Helper()
	d.mu.Lock()
	defer d.mu.Unlock()
	queued := 0
	for _, q := range d.s.queues {
		queued += len(q)
	}
	if len(d.s.running) != 0 || queued != 0 || len(d.tickets) != 0 {
		t.Errorf("the door still holds jobs: %d running, %d queued, %d tickets", len(d.s.running), queued, len(d.tickets))
	}
}

func stats(d *door) DoorStats {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.stats
}

// soon waits up to a second for cond.
func soon(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("not within a second: %s", what)
}

func isClosed(c <-chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

// The door: a question cancelled while it waits never starts, and says so.
func TestTheDoorNeverStartsACancelledQuestion(t *testing.T) {
	d := newDoor(1)
	running, err := d.enter(context.Background(), PriorityLater, false)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	got := make(chan error, 1)
	go func() {
		_, err := d.enter(ctx, PriorityFocused, false)
		got <- err
	}()
	soon(t, "the second question queued", func() bool { return stats(d).Asked == 2 })
	cancel()
	if err := <-got; !errors.Is(err, context.Canceled) {
		t.Fatalf("%v, want the cancel", err)
	}
	running.leave(0, false)
	empty(t, d)
	if s := stats(d); s.Cancelled != 1 {
		t.Errorf("cancelled %d, want 1", s.Cancelled)
	}
}

// The door: the text arrives before the running question looks at its stop
// signal; the signal it then reads is already given. The text runs only after
// the stopped one gives its slot back, and nothing is left behind.
func TestTheDoorsStopIsNeverMissed(t *testing.T) {
	d := newDoor(1)
	later, err := d.enter(context.Background(), PriorityLater, false)
	if err != nil {
		t.Fatal(err)
	}
	textIn := make(chan *slot, 1)
	go func() {
		sl, err := d.enter(context.Background(), PriorityText, false)
		if err != nil {
			t.Error(err)
		}
		textIn <- sl
	}()
	soon(t, "the stop given", func() bool { return stats(d).Stopped == 1 })
	if !isClosed(later.stopping()) {
		t.Fatal("the running question reads a stop signal that was never given")
	}
	select {
	case <-textIn:
		t.Fatal("the text started before the stopped question gave its slot back")
	case <-time.After(20 * time.Millisecond):
	}
	resumed := make(chan error, 1)
	go func() { resumed <- later.yield(context.Background(), 0) }()
	text := <-textIn
	text.leave(0, false)
	if err := <-resumed; err != nil {
		t.Fatal(err)
	}
	later.leave(0, false)
	empty(t, d)
}

// The door: a stop that arrives as the question finishes leaves no job
// behind; the finished answer is kept and the text runs after it.
func TestAStopRacingTheEndLeaksNothing(t *testing.T) {
	d := newDoor(1)
	later, _ := d.enter(context.Background(), PriorityLater, false)
	textIn := make(chan *slot, 1)
	go func() {
		sl, _ := d.enter(context.Background(), PriorityText, false)
		textIn <- sl
	}()
	soon(t, "the stop given", func() bool { return stats(d).Stopped == 1 })
	later.leave(0, false) // it had already answered
	(<-textIn).leave(0, false)
	empty(t, d)
}

// The door: a stopped question cancelled while it waits again ends there,
// counted once, nothing left behind.
func TestACancelWhileWaitingAgainEndsIt(t *testing.T) {
	d := newDoor(1)
	ctx, cancel := context.WithCancel(context.Background())
	later, _ := d.enter(ctx, PriorityLater, false)
	textIn := make(chan *slot, 1)
	go func() {
		sl, _ := d.enter(context.Background(), PriorityText, false)
		textIn <- sl
	}()
	soon(t, "the stop given", func() bool { return stats(d).Stopped == 1 })
	resumed := make(chan error, 1)
	go func() { resumed <- later.yield(ctx, 0) }()
	text := <-textIn
	cancel()
	if err := <-resumed; !errors.Is(err, context.Canceled) {
		t.Fatalf("%v, want the cancel", err)
	}
	text.leave(0, false)
	empty(t, d)
	if s := stats(d); s.Cancelled != 1 {
		t.Errorf("cancelled %d, want 1", s.Cancelled)
	}
}

// The door: a question whose context has ended when it is given a slot hands
// it straight back, counted once as cancelled.
func TestACancelAtTheMomentOfStartLeaksNothing(t *testing.T) {
	d := newDoor(1)
	ctx, cancel := context.WithCancel(context.Background())
	sl, err := d.enter(ctx, PriorityLater, false)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	if err := sl.yield(ctx, 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("%v, want the cancel", err)
	}
	empty(t, d)
	if s := stats(d); s.Cancelled != 1 {
		t.Errorf("cancelled %d, want 1", s.Cancelled)
	}
}

// A question whose context has already ended is never queued: it stops
// nothing, and is counted as cancelled.
func TestAnEndedQuestionStopsNothing(t *testing.T) {
	d := newDoor(1)
	later, _ := d.enter(context.Background(), PriorityLater, false)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := d.enter(ctx, PriorityText, false); !errors.Is(err, context.Canceled) {
		t.Fatalf("%v, want the cancel", err)
	}
	if s := stats(d); s.Stopped != 0 || s.Cancelled != 1 {
		t.Errorf("stopped %d, cancelled %d; want 0 and 1", s.Stopped, s.Cancelled)
	}
	later.leave(0, false)
	empty(t, d)
}

// panicky is a context whose spawn environment cannot be read.
type panicky struct{ context.Context }

func (p panicky) Value(k any) any {
	if _, ok := k.(spawnEnvKey); ok {
		panic("test: the environment cannot be read")
	}
	return p.Context.Value(k)
}

// A panic after a call took its slot hands the slot back.
func TestAPanicHandsTheSlotBack(t *testing.T) {
	old := theDoor
	theDoor = newDoor(1)
	t.Cleanup(func() { theDoor = old })
	func() {
		defer func() { _ = recover() }()
		spawn(panicky{context.Background()}, newExempt("test: a list", "-HO"))
	}()
	empty(t, theDoor)
}

// With real Astrolog: a search cancelled while its process runs is counted as
// cancelled, and leaves nothing behind.
func TestACancelledRunningSearchIsCounted(t *testing.T) {
	needAstrolog(t)
	old := theDoor
	theDoor = newDoor(1)
	t.Cleanup(func() { theDoor = old })
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, _, err := spawn(ctx, newExempt("test: a long search", "-qy", "2026", "-dY", "1"))
		done <- err
	}()
	soon(t, "the search running", func() bool { return stats(theDoor).Peak == 1 })
	cancel()
	if err := <-done; err == nil {
		t.Fatal("a cancelled search answered")
	}
	empty(t, theDoor)
	if s := stats(theDoor); s.Cancelled != 1 {
		t.Errorf("cancelled %d, want 1", s.Cancelled)
	}
}

// With real Astrolog and one slot: a chart asked while a year search runs is
// answered without the two processes ever running at once; the year search,
// stopped and run again, answers as a fresh spawn of it does.
func TestTheChartTextOvertakesAYearSearch(t *testing.T) {
	needAstrolog(t)
	old := theDoor
	theDoor = newDoor(1)
	t.Cleanup(func() { theDoor = old })
	year := newExempt("test: a long search", "-qy", "2026", "-dY", "1")
	want, _, err := spawn(context.Background(), year)
	if err != nil {
		t.Fatal(err)
	}
	searching := make(chan string, 1)
	go func() {
		out, _, err := spawn(WithPriority(context.Background(), PriorityLater), year)
		if err != nil {
			out = "error: " + err.Error()
		}
		searching <- out
	}()
	soon(t, "the search running", func() bool { return stats(theDoor).Asked == 2 && stats(theDoor).Peak == 1 })
	time.Sleep(30 * time.Millisecond)
	at := time.Now()
	chart := newExempt("test: the chart text", "-qa", "3", "14", "1990", "8:30", "0", "4E54", "52N22", "-v")
	if _, _, err := spawn(WithPriority(context.Background(), PriorityText), chart); err != nil {
		t.Fatal(err)
	}
	took := time.Since(at)
	if got := <-searching; got != want {
		t.Errorf("the stopped search, run again, answers otherwise: %.200s", firstDifference(got, want))
	}
	s := stats(theDoor)
	if s.Stopped != 1 || s.Peak != 1 {
		t.Errorf("stopped %d times with at most %d processes at once; want 1 and 1", s.Stopped, s.Peak)
	}
	if took > 200*time.Millisecond {
		t.Errorf("the chart text took %v with a year search running: it waited for the search", took)
	}
	empty(t, theDoor)
	t.Logf("the chart text answered in %v with a year search running", took)
}
