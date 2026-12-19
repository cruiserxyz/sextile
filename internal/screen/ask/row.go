package ask

import (
	"context"
	"errors"
	"fmt"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/screen/state"
)

// Run is the work for one question: it asks under ctx, and returns ctx's
// error, or one wrapping it, when it was stopped.
type Run[T any] func(ctx context.Context) (T, error)

// Row is one long-lived asker, a surface or a writer: a stream of wants, each
// with its question. Its wants are numbered from 1; the screen hands the same
// number to the statechart (state.Want).
type Row[Q comparable, T any, M any] struct {
	e    *Engine[M]
	cfg  Config
	land func(Landing[Q, T]) M

	want    uint64 // the newest want
	act     Action // its action
	cur     Q      // its question
	run     Run[T] // its work
	open    bool   // the newest want still waits for its answer
	floor   uint64 // a want below it was fenced: its answers never land
	request uint64
	newest  map[Q]uint64 // the newest request of each question with a run not ended
	pending map[Q]int    // runs not ended, per question
	flight  *flight[Q]   // Hard, Polite: the run whose answer is awaited
	tick    uint64       // the rest's token: an older rest's firing is ignored
	resting func() bool  // stops the rest; nil once it ended
}

type flight[Q comparable] struct {
	a      Attempt[Q]
	want   uint64
	act    Action
	cancel context.CancelFunc
}

// NewRow adds a row to e. land turns an answer that counts into the screen's
// message; it is called with the engine held, so it must not call the
// engine.
func NewRow[Q comparable, T any, M any](e *Engine[M], cfg Config, land func(Landing[Q, T]) M) *Row[Q, T, M] {
	r := &Row[Q, T, M]{e: e, cfg: cfg, land: land, newest: map[Q]uint64{}, pending: map[Q]int{}}
	e.mu.Lock()
	e.stops = append(e.stops, r.fenceLocked)
	e.owed = append(e.owed, r.owedLocked)
	if cfg.Surface != "" {
		e.wanted = append(e.wanted, func(s state.Surface, w uint64) bool {
			return s == cfg.Surface && r.open && r.want == w
		})
	}
	e.mu.Unlock()
	return r
}

// Want registers a new want asking q, with run as its work, and returns its
// number. A run already in flight for q answers it; otherwise its run starts
// by the row's policy.
func (r *Row[Q, T, M]) Want(q Q, run Run[T]) uint64 {
	r.e.mu.Lock()
	defer r.e.mu.Unlock()
	return r.wantLocked(q, run, false)
}

// Identity is a change of what the row is about (another chart, another
// place): every earlier want is fenced, so no answer of theirs lands as
// current, the run in flight is cancelled, and q's run starts at once, with
// no rest. A writer's runs are never cancelled; their answers land with
// Current false.
func (r *Row[Q, T, M]) Identity(q Q, run Run[T]) uint64 {
	r.e.mu.Lock()
	defer r.e.mu.Unlock()
	r.fenceLocked()
	return r.wantLocked(q, run, true)
}

// Fence ends the row's wants with no new one: nothing asked so far lands as
// current, and the run in flight is cancelled (a surface hidden, a popup
// closed).
func (r *Row[Q, T, M]) Fence() {
	r.e.mu.Lock()
	defer r.e.mu.Unlock()
	r.fenceLocked()
}

// Answered is a new want the caller answers itself, at once (a frame from
// memory): every earlier want is fenced, the run in flight is cancelled, and
// the new want owes nothing and starts no run.
func (r *Row[Q, T, M]) Answered() uint64 {
	r.e.mu.Lock()
	defer r.e.mu.Unlock()
	if r.e.closed {
		return 0
	}
	r.fenceLocked()
	r.want++
	r.act = r.e.acting
	return r.want
}

// owedLocked is how many questions the row still owes; the engine held. A
// writer owes each run it started; any other row its newest want while that
// still waits for its answer.
func (r *Row[Q, T, M]) owedLocked() int {
	if r.cfg.Policy == Every {
		n := 0
		for _, k := range r.pending {
			n += k
		}
		return n
	}
	if r.open {
		return 1
	}
	return 0
}

func (r *Row[Q, T, M]) fenceLocked() {
	r.floor = r.want + 1
	r.open = false
	r.stop()
}

// stop cancels the run in flight and the rest; the engine held.
func (r *Row[Q, T, M]) stop() {
	if r.flight != nil {
		r.flight.cancel()
		r.flight = nil
	}
	if r.resting != nil {
		r.resting()
		r.resting = nil
	}
	r.tick++
}

func (r *Row[Q, T, M]) wantLocked(q Q, run Run[T], now bool) uint64 {
	if r.e.closed {
		return 0
	}
	r.want++
	r.act = r.e.acting
	r.cur, r.run, r.open = q, run, true
	if r.cfg.Policy == Every {
		r.start()
		return r.want
	}
	if r.flight != nil && r.flight.a.Question == q {
		return r.want // its answer is this want's
	}
	if r.flight != nil && r.cfg.Policy == Hard {
		r.flight.cancel()
		r.flight = nil
	}
	if r.flight == nil && (now || r.cfg.Leading || r.cfg.Debounce <= 0) {
		if r.resting != nil {
			r.resting()
			r.resting = nil
		}
		r.tick++
		r.start()
		return r.want
	}
	r.rest()
	return r.want
}

// rest arms the rest: the newest want's run starts Debounce after it, or
// when the run in flight ends.
func (r *Row[Q, T, M]) rest() {
	if r.resting != nil {
		r.resting()
	}
	r.tick++
	t := r.tick
	r.resting = r.e.runner.After(Key{Row: r.cfg.Name, Rest: true, Question: fmt.Sprint(r.cur), N: t}, r.cfg.Debounce, func() {
		r.e.mu.Lock()
		defer r.e.mu.Unlock()
		if t != r.tick {
			return
		}
		r.resting = nil
		r.startIfOpen() // or, with a run in flight, when it ends
	})
}

func (r *Row[Q, T, M]) startIfOpen() {
	if r.open && r.flight == nil && !r.e.closed {
		r.start()
	}
}

// start runs the newest want's question; the engine held.
func (r *Row[Q, T, M]) start() {
	r.request++
	a := Attempt[Q]{Question: r.cur, Request: r.request}
	r.newest[a.Question] = a.Request
	r.pending[a.Question]++
	ctx, cancel := context.WithCancel(astrolog.WithPriority(context.Background(), r.cfg.Priority))
	f := &flight[Q]{a: a, want: r.want, act: r.act, cancel: cancel}
	if r.cfg.Policy != Every {
		r.flight = f
	}
	run := r.run
	r.e.runs++
	r.e.wg.Add(1)
	inFlight.started()
	k := Key{Row: r.cfg.Name, Question: fmt.Sprint(a.Question), N: a.Request}
	r.e.runner.Go(k, func() {
		var v T
		err := errNeverBegan
		if r.e.begins() {
			err = nil
			if fl, ok := r.e.runner.(Failer); ok {
				err = fl.Fails(k)
			}
			if err == nil {
				v, err = run(ctx)
			}
		}
		inFlight.ended()
		r.ended(f, v, err)
		cancel()
		r.e.wg.Done()
	})
}

// errNeverBegan ends a run the sitting had ended before it began: it asked
// nothing and lands nothing.
var errNeverBegan = errors.New("the sitting ended before the run began")

// ended decides whether a run's answer counts, and starts the next run.
func (r *Row[Q, T, M]) ended(f *flight[Q], v T, err error) {
	r.e.mu.Lock()
	defer r.e.mu.Unlock()
	defer r.e.signal()
	r.e.runs--
	q := f.a.Question
	newest := r.newest[q] == f.a.Request
	if r.pending[q]--; r.pending[q] == 0 {
		delete(r.pending, q)
		delete(r.newest, q)
	}
	if r.flight == f {
		r.flight = nil
	}
	if l, ok := r.decide(f, newest, v, err); ok {
		m := r.land(l)
		if r.e.stamp != nil {
			r.e.ticket++
			if r.e.handIns == nil {
				r.e.handIns = map[uint64]handIn[M]{}
			}
			r.e.handIns[r.e.ticket] = handIn[M]{r.cfg.Surface, l.Want, r.handIn(l, f.want)}
			m = r.e.stamp(m, l.Action, r.e.ticket)
		}
		r.e.out = append(r.e.out, m)
	}
	if r.cfg.Policy != Every && r.flight == nil && r.resting == nil {
		r.startIfOpen()
	}
}

// handIn decides l again when the screen takes it in, the engine held: a
// writer's answer is current only while its want, asked, is the row's newest
// and not fenced; any other row's answer is dropped once its want is fenced.
func (r *Row[Q, T, M]) handIn(l Landing[Q, T], asked uint64) func() (M, bool) {
	return func() (M, bool) {
		if r.cfg.Policy == Every {
			l.Current = l.Current && asked == r.want && asked >= r.floor
			return r.land(l), true
		}
		if l.Want < r.floor {
			var zero M
			return zero, false
		}
		return r.land(l), true
	}
}

func (r *Row[Q, T, M]) decide(f *flight[Q], newest bool, v T, err error) (Landing[Q, T], bool) {
	l := Landing[Q, T]{Want: f.want, Action: f.act, Attempt: f.a, Value: v, Err: err}
	if errors.Is(err, errNeverBegan) {
		return l, false // nothing happened, a writer's included: nothing lands
	}
	if r.cfg.Policy == Every {
		l.Current = f.want == r.want && f.want >= r.floor
		return l, true
	}
	switch {
	case errors.Is(err, context.Canceled), f.want < r.floor, !newest:
		return l, false
	case r.open && f.a.Question == r.cur:
		r.open = false
		l.Want, l.Action, l.Current = r.want, r.act, true
		return l, true
	case r.cfg.Policy == Polite && err == nil && f.want < r.want:
		l.Leading = true
		return l, true
	}
	return l, false
}
