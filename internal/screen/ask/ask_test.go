package ask

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/screen/state"
)

// L is the tests' landing: question and answer are strings.
type L = Landing[string, string]

func newRow(cfg Config) (*Engine[L], *Row[string, string, L]) {
	e := New[L]()
	return e, NewRow(e, cfg, func(l L) L { return l })
}

// take is every answer that counts so far, in order.
func take(e *Engine[L]) []L {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := e.out
	e.out = nil
	return out
}

// ask is a run the test ends: it answers what its channel is sent, or stops
// with ctx when stoppable.
type ask struct {
	started  chan time.Time
	answer   chan string
	stopped  bool
	priority astrolog.Priority
}

func newAsk() *ask { return &ask{started: make(chan time.Time, 8), answer: make(chan string, 1)} }

func (a *ask) run(stoppable bool) Run[string] {
	return func(ctx context.Context) (string, error) {
		a.priority = astrolog.PriorityOf(ctx)
		a.started <- time.Now()
		if !stoppable {
			v := <-a.answer
			if v == "fail" {
				return "", errors.New("astrolog said no")
			}
			return v, nil
		}
		select {
		case v := <-a.answer:
			if v == "fail" {
				return "", errors.New("astrolog said no")
			}
			return v, nil
		case <-ctx.Done():
			a.stopped = true
			return "", ctx.Err()
		}
	}
}

func starts(a *ask) int { return len(a.started) }

type got struct {
	Want     uint64
	Question string
	Value    string
	Leading  bool
	Current  bool
	Failed   bool
}

func gots(ls []L) []got {
	var g []got
	for _, l := range ls {
		g = append(g, got{l.Want, l.Attempt.Question, l.Value, l.Leading, l.Current, l.Err != nil})
	}
	return g
}

func want(t *testing.T, e *Engine[L], expect ...got) {
	t.Helper()
	if g := gots(take(e)); !slices.Equal(g, expect) {
		t.Fatalf("landed %+v, want %+v", g, expect)
	}
}

var text = Config{Policy: Polite, Debounce: 50 * time.Millisecond, Leading: true, Priority: astrolog.PriorityText}

// The chart's text: an idle row starts at once; a newer want of another
// question lets the run finish, its answer the leading frame, and the newer
// run starts when the rest ends.
func TestPoliteLeadingFrame(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e, r := newRow(text)
		a1, a2 := newAsk(), newAsk()
		t0 := time.Now()
		r.Want("12:00", a1.run(true))
		synctest.Wait()
		if starts(a1) != 1 {
			t.Fatal("an idle row's first want did not start at once")
		}
		time.Sleep(10 * time.Millisecond)
		r.Want("12:01", a2.run(true))
		time.Sleep(20 * time.Millisecond)
		a1.answer <- "noon"
		synctest.Wait()
		if a1.stopped {
			t.Fatal("a polite row stopped the run in flight")
		}
		want(t, e, got{Want: 1, Question: "12:00", Value: "noon", Leading: true})
		if starts(a2) != 0 {
			t.Fatal("the newer want's run started before its rest ended")
		}
		time.Sleep(30 * time.Millisecond)
		synctest.Wait()
		if starts(a2) != 1 {
			t.Fatal("the newer want's run did not start when its rest ended")
		}
		if at := <-a2.started; at.Sub(t0) != 60*time.Millisecond {
			t.Fatalf("the newer run started at %v, want 60ms (the rest after the last want)", at.Sub(t0))
		}
		a2.answer <- "a minute past"
		synctest.Wait()
		want(t, e, got{Want: 2, Question: "12:01", Value: "a minute past", Current: true})
	})
}

// A rest that ends while the run is still in flight starts the newer run the
// moment the older one ends.
func TestRestEndingDuringARunStartsAfterIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e, r := newRow(text)
		a1, a2 := newAsk(), newAsk()
		r.Want("12:00", a1.run(true))
		r.Want("12:01", a2.run(true))
		time.Sleep(200 * time.Millisecond)
		synctest.Wait()
		if starts(a2) != 0 {
			t.Fatal("a second run started while one was in flight")
		}
		a1.answer <- "noon"
		synctest.Wait()
		if starts(a2) != 1 {
			t.Fatal("the newer run did not start when the run in flight ended")
		}
		a2.answer <- "later"
		synctest.Wait()
		want(t, e,
			got{Want: 1, Question: "12:00", Value: "noon", Leading: true},
			got{Want: 2, Question: "12:01", Value: "later", Current: true})
	})
}

// A newer want of the question in flight is answered by that run: no second
// run, and the answer lands for the newer want.
func TestTheSameQuestionIsAnsweredByTheRunInFlight(t *testing.T) {
	for _, p := range []Policy{Hard, Polite} {
		synctest.Test(t, func(t *testing.T) {
			e, r := newRow(Config{Policy: p, Leading: true})
			a1, a2 := newAsk(), newAsk()
			r.Want("12:00", a1.run(true))
			r.Want("12:00", a2.run(true))
			time.Sleep(time.Second)
			a1.answer <- "noon"
			synctest.Wait()
			if starts(a2) != 0 || a1.stopped {
				t.Fatalf("policy %d: the same question was asked twice, or its run stopped", p)
			}
			want(t, e, got{Want: 2, Question: "12:00", Value: "noon", Current: true})
		})
	}
}

// A hard row cancels the run in flight for a newer want of another question;
// a cancelled run lands nothing.
func TestHardCancelsTheRunInFlight(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e, r := newRow(Config{Policy: Hard, Debounce: 150 * time.Millisecond})
		a1, a2 := newAsk(), newAsk()
		r.Want("day 1", a1.run(true))
		time.Sleep(150 * time.Millisecond)
		synctest.Wait()
		if starts(a1) != 1 {
			t.Fatal("the run did not start when its rest ended")
		}
		r.Want("day 2", a2.run(true))
		synctest.Wait()
		if !a1.stopped {
			t.Fatal("a hard row let the older run go on")
		}
		want(t, e)
		time.Sleep(150 * time.Millisecond)
		a2.answer <- "the second day"
		synctest.Wait()
		want(t, e, got{Want: 2, Question: "day 2", Value: "the second day", Current: true})
	})
}

// A burst of wants asks once: the run starts a rest after the last want.
func TestABurstAsksOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e, r := newRow(Config{Policy: Hard, Debounce: 150 * time.Millisecond})
		asks := []*ask{newAsk(), newAsk(), newAsk(), newAsk()}
		t0 := time.Now()
		for i, a := range asks {
			r.Want(string(rune('a'+i)), a.run(true))
			time.Sleep(30 * time.Millisecond)
		}
		time.Sleep(time.Second)
		for i, a := range asks[:3] {
			if starts(a) != 0 {
				t.Fatalf("want %d of the burst started a run", i+1)
			}
		}
		if at := <-asks[3].started; at.Sub(t0) != 90*time.Millisecond+150*time.Millisecond {
			t.Fatalf("the burst's run started at %v, want 240ms", at.Sub(t0))
		}
		asks[3].answer <- "d"
		synctest.Wait()
		want(t, e, got{Want: 4, Question: "d", Value: "d", Current: true})
	})
}

// One question asked twice, the answers arriving in either order: only the
// newer attempt lands (design paper § 12).
func TestAnOlderAttemptOfTheSameQuestionNeverLands(t *testing.T) {
	for _, olderLast := range []bool{true, false} {
		synctest.Test(t, func(t *testing.T) {
			e, r := newRow(Config{Policy: Hard, Leading: true})
			first, other, second := newAsk(), newAsk(), newAsk()
			r.Want("day 1", first.run(false)) // does not stop when cancelled
			r.Want("day 2", other.run(true))
			r.Want("day 1", second.run(true))
			synctest.Wait()
			if starts(second) != 1 {
				t.Fatal("asking day 1 again did not start a second attempt")
			}
			if olderLast {
				second.answer <- "fresh"
				synctest.Wait()
				first.answer <- "stale"
			} else {
				first.answer <- "stale"
				synctest.Wait()
				second.answer <- "fresh"
			}
			synctest.Wait()
			want(t, e, got{Want: 3, Question: "day 1", Value: "fresh", Current: true})
		})
	}
}

// Different questions answered at once never land for each other.
func TestDifferentQuestionsAnsweredAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := New[L]()
		land := func(l L) L { return l }
		days := NewRow(e, Config{Policy: Hard}, land)
		voids := NewRow(e, Config{Policy: Hard}, land)
		d, v := newAsk(), newAsk()
		days.Want("the day list", d.run(true))
		voids.Want("the year's voids", v.run(true))
		synctest.Wait()
		d.answer <- "days"
		v.answer <- "voids"
		synctest.Wait()
		g := gots(take(e))
		slices.SortFunc(g, func(a, b got) int { return len(a.Question) - len(b.Question) })
		expect := []got{
			{Want: 1, Question: "the day list", Value: "days", Current: true},
			{Want: 1, Question: "the year's voids", Value: "voids", Current: true},
		}
		if !slices.Equal(g, expect) {
			t.Fatalf("landed %+v, want %+v", g, expect)
		}
	})
}

// The current want's failure lands, as a failure; an older want's failure
// does not.
func TestFailures(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e, r := newRow(text)
		a1, a2 := newAsk(), newAsk()
		r.Want("12:00", a1.run(true))
		r.Want("12:01", a2.run(true))
		a1.answer <- "fail"
		synctest.Wait()
		want(t, e)
		time.Sleep(time.Second)
		a2.answer <- "fail"
		synctest.Wait()
		want(t, e, got{Want: 2, Question: "12:01", Current: true, Failed: true})
	})
}

// An identity change fences every earlier want: the run in flight is
// cancelled, an answer it gives anyway never lands, and the new run starts at
// once, with no rest.
func TestIdentityFences(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e, r := newRow(Config{Policy: Polite, Debounce: time.Hour})
		a1, a2 := newAsk(), newAsk()
		r.Want("Amsterdam", a1.run(false))
		time.Sleep(time.Hour)
		synctest.Wait()
		r.Identity("Berlin", a2.run(true))
		synctest.Wait()
		if starts(a2) != 1 {
			t.Fatal("an identity change waited for the rest")
		}
		a1.answer <- "Amsterdam's chart"
		synctest.Wait()
		want(t, e)
		a2.answer <- "Berlin's chart"
		synctest.Wait()
		want(t, e, got{Want: 2, Question: "Berlin", Value: "Berlin's chart", Current: true})
	})
}

// Fence with no new want: nothing asked so far lands, and the run in flight
// is stopped.
func TestFence(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e, r := newRow(text)
		a := newAsk()
		r.Want("12:00", a.run(true))
		synctest.Wait()
		r.Fence()
		synctest.Wait()
		if !a.stopped {
			t.Fatal("a fence left the run going")
		}
		want(t, e)
	})
}

// A writer: each want starts at once, none is cancelled by a newer want, a
// fence or the end of the sitting, and every answer lands; one whose asker is
// gone lands not current.
func TestEveryWriterLandsAndOutlivesItsAsker(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e, r := newRow(Config{Policy: Every, Debounce: time.Hour})
		w1, w2 := newAsk(), newAsk()
		r.Want("Anna.as", w1.run(true))
		r.Want("Ben.as", w2.run(true))
		synctest.Wait()
		if starts(w1) != 1 || starts(w2) != 1 {
			t.Fatal("a writer waited")
		}
		r.Fence()
		closed := make(chan bool)
		go func() { e.Close(); closed <- true }()
		synctest.Wait()
		if w1.stopped || w2.stopped {
			t.Fatal("a writer was stopped")
		}
		select {
		case <-closed:
			t.Fatal("the sitting ended before its writers")
		default:
		}
		w2.answer <- "written"
		w1.answer <- "written"
		<-closed
		g := gots(take(e))
		slices.SortFunc(g, func(a, b got) int { return int(a.Want) - int(b.Want) })
		expect := []got{
			{Want: 1, Question: "Anna.as", Value: "written"},
			{Want: 2, Question: "Ben.as", Value: "written"},
		}
		if !slices.Equal(g, expect) {
			t.Fatalf("landed %+v, want %+v (both, neither current after the fence)", g, expect)
		}
	})
}

// A writer's answer while its want is still the newest lands current.
func TestEveryCurrent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e, r := newRow(Config{Policy: Every})
		w := newAsk()
		r.Want("Anna.as", w.run(true))
		w.answer <- "written"
		synctest.Wait()
		want(t, e, got{Want: 1, Question: "Anna.as", Value: "written", Current: true})
		if starts(w) != 1 {
			t.Fatal("a writer ran twice")
		}
	})
}

// The end of the sitting stops every run but the writers' and asks nothing
// more.
func TestCloseStopsRuns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e, r := newRow(text)
		a, b := newAsk(), newAsk()
		r.Want("12:00", a.run(true))
		synctest.Wait()
		e.Close()
		if !a.stopped {
			t.Fatal("the end of the sitting left a run going")
		}
		if w := r.Want("12:01", b.run(true)); w != 0 {
			t.Fatal("a want after the end of the sitting was registered")
		}
		time.Sleep(time.Hour)
		synctest.Wait()
		if starts(b) != 0 {
			t.Fatal("a want after the end of the sitting asked")
		}
		if _, ok := e.Next(context.Background()); ok {
			t.Fatal("Next gave an answer after the end of the sitting")
		}
	})
}

// Next gives the answers in the order they were decided, and waits for one.
func TestNextWaitsAndKeepsOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e, r := newRow(text)
		a1, a2 := newAsk(), newAsk()
		var seen []string
		done := make(chan bool)
		go func() {
			for range 2 {
				l, _ := e.Next(context.Background())
				seen = append(seen, l.Value)
			}
			done <- true
		}()
		r.Want("12:00", a1.run(true))
		r.Want("12:01", a2.run(true))
		a1.answer <- "first"
		time.Sleep(time.Second)
		a2.answer <- "second"
		<-done
		if !slices.Equal(seen, []string{"first", "second"}) {
			t.Fatalf("Next gave %v", seen)
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, ok := e.Next(ctx); ok {
			t.Fatal("Next gave an answer when there was none")
		}
	})
}

// Each row asks at its own rank at the door.
func TestPriorityPerRank(t *testing.T) {
	for _, p := range []astrolog.Priority{astrolog.PriorityText, astrolog.PriorityFocused, astrolog.PriorityVisible, astrolog.PriorityLater} {
		synctest.Test(t, func(t *testing.T) {
			_, r := newRow(Config{Policy: Hard, Priority: p})
			a := newAsk()
			r.Want("q", a.run(true))
			synctest.Wait()
			a.answer <- "a"
			synctest.Wait()
			if a.priority != p {
				t.Fatalf("asked at %d, want %d", a.priority, p)
			}
		})
	}
}

// The engine's answers drive the statechart: a leading frame keeps the
// surface waiting, dimmed with the older frame; the current answer lands it.
func TestAnswersDriveTheStatechart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const bodies state.Surface = "text"
		e := New[state.Event]()
		r := NewRow(e, text, func(l Landing[string, string]) state.Event {
			a := l.Answer(bodies)
			a.Items = []string{l.Value}
			return a
		})
		s := state.New(map[state.Surface][]state.Anchor{bodies: {state.AnchorSame, state.AnchorClamped}}, nil)
		a1, a2 := newAsk(), newAsk()
		s, _ = state.Step(s, state.Want{Surface: bodies, W: r.Want("12:00", a1.run(true))})
		s, _ = state.Step(s, state.Want{Surface: bodies, W: r.Want("12:01", a2.run(true))})
		a1.answer <- "Sun"
		synctest.Wait()
		ev, _ := e.Next(context.Background())
		s, _ = state.Step(s, ev)
		if c := s.Surfaces()[bodies].Content; c.Kind != state.Waiting || !c.Leading || c.Want != 2 {
			t.Fatalf("after the leading frame: %+v", c)
		}
		time.Sleep(time.Second)
		a2.answer <- "Moon"
		synctest.Wait()
		ev, _ = e.Next(context.Background())
		s, _ = state.Step(s, ev)
		if c := s.Surfaces()[bodies].Content; c.Kind != state.Landed || c.Want != 2 {
			t.Fatalf("after the answer: %+v", c)
		}
	})
}

// The end of the sitting fences every row: a writer that ends after it
// began lands, and not as current.
func TestCloseFencesWriters(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e, r := newRow(Config{Policy: Every})
		w := newAsk()
		r.Want("Anna.as", w.run(true))
		synctest.Wait()
		closed := make(chan bool)
		go func() { e.Close(); closed <- true }()
		synctest.Wait()
		w.answer <- "written"
		<-closed
		if ls := gots(take(e)); len(ls) != 1 || ls[0].Current {
			t.Fatalf("a writer ending after Close began: %+v", ls)
		}
	})
}

// Several readers waiting in Next are all woken: none hangs when the engine
// closes, and every answer is taken by one of them.
func TestNextWithSeveralReaders(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e, r := newRow(Config{Policy: Every})
		got := make(chan string, 4)
		for range 4 {
			go func() {
				l, ok := e.Next(context.Background())
				if ok {
					got <- l.Value
				} else {
					got <- "none"
				}
			}()
		}
		synctest.Wait()
		a, b := newAsk(), newAsk()
		r.Want("a", a.run(true))
		r.Want("b", b.run(true))
		a.answer <- "a"
		b.answer <- "b"
		synctest.Wait()
		e.Close()
		synctest.Wait()
		var seen []string
		for range 4 {
			seen = append(seen, <-got)
		}
		slices.Sort(seen)
		if !slices.Equal(seen, []string{"a", "b", "none", "none"}) {
			t.Fatalf("the readers took %v", seen)
		}
	})
}
