// Package ask is the new screen's one engine for work handed to Astrolog or
// the disk (design paper § 6, step 0b piece 2). It schedules and nothing else:
// when a run starts, which runs are cancelled, and which answers still count.
// What an answer shows is the statechart's (package state): a row turns each
// answer that counts into the screen's message, in the order it was decided.
//
// Freshness (design paper § 12): every answer carries its attempt, the
// question it answers and its request number. An answer counts for the
// current want only when its question is the current want's and it is the
// newest attempt of that question; an older attempt, success or failure,
// never lands.
package ask

import (
	"context"
	"sync"
	"time"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/screen/state"
)

// Policy is what a newer want does to a run in flight.
type Policy int

const (
	// Hard: a newer want of another question cancels the run in flight.
	Hard Policy = iota
	// Polite: the run in flight finishes; its answer lands as the leading
	// frame of the newer want (decision 0025), and the newer want's run
	// starts after it.
	Polite
	// Every: the writers. Each want starts its run at once, no run is ever
	// cancelled, and every answer lands, even after its asker is gone.
	Every
)

// Config is a row's scheduling.
type Config struct {
	Policy Policy
	// Debounce is the rest after the last want before its run starts
	// (Hard, Polite). Zero starts it at once.
	Debounce time.Duration
	// Leading starts a want's run at once when nothing is in flight: the
	// first frame of a burst is not held back by the rest.
	Leading bool
	// Priority is the door's rank of the row's questions.
	Priority astrolog.Priority
	// Name names the row in its work's keys (Key): what it asks about, the
	// same in every run of the program ("text", "read <file>"), never the
	// order rows were made in.
	Name string
	// Surface is the surface the row's wants are for, "" for a row no surface
	// waits on (a writer, a read).
	Surface state.Surface
}

// Key names one piece of an engine's work for a Runner: a row's run of a
// question, or its rest. No two pieces at once share a key.
type Key struct {
	Row      string // the row's Config.Name
	Rest     bool   // a rest, not a run
	Question string // the question, as %v prints it
	N        uint64 // the run's request number, or the rest's generation
}

// Runner starts an engine's work. Go runs a question's job and After fires a
// rest after d; both are called with the engine held, so neither may run its
// function inside the call. Closing is called once, by Close, with the
// engine not held, before Close waits for every run to end.
type Runner interface {
	Go(k Key, job func())
	After(k Key, d time.Duration, fire func()) (stop func() bool)
	Closing()
}

// Failer is a Runner that may end a run with an error in place of asking:
// Fails is asked as the run begins, and a non-nil error is the run's answer.
// A test walks every failure path with it (Astrolog missing, refused, timed
// out) without a host that fails; the program's runner is not one.
type Failer interface {
	Fails(k Key) error
}

// realRunner is the program's runner: a goroutine per run, a timer per rest.
type realRunner struct{}

func (realRunner) Go(_ Key, job func()) { go job() }

func (realRunner) After(_ Key, d time.Duration, fire func()) func() bool {
	return time.AfterFunc(d, fire).Stop
}

func (realRunner) Closing() {}

// Attempt is one run's identity: the question it asks and its request
// number, unique in its row.
type Attempt[Q comparable] struct {
	Question Q
	Request  uint64
}

// Action is one input to the screen (a key, a click, a popup's choice, the
// start, the clock): its id, new at every input, and its plain title. Every
// want carries the action in force when it was made, and its answer lands
// with it, so the large Log puts the answer under what the user did.
type Action struct {
	ID    uint64
	Title string
}

// Landing is an answer that counts.
type Landing[Q comparable, T any] struct {
	// Action is the action of the want the answer is drawn for: the newest
	// want's when it answers that, the older want's for a leading frame.
	Action Action
	// Want is the want it lands for: the current want, or for a leading
	// frame the older want it was asked for.
	Want    uint64
	Attempt Attempt[Q]
	// Leading marks an older want's answer to another question.
	Leading bool
	// Current is false for a writer's answer whose want is no longer the
	// row's newest, or was fenced: its asker is gone.
	Current bool
	Value   T
	Err     error
}

// Answer is the statechart's event for l on surface s; the surface adds its
// rows.
func (l Landing[Q, T]) Answer(s state.Surface) state.Answer {
	return state.Answer{Surface: s, W: l.Want, OK: l.Err == nil, Leading: l.Leading}
}

// Engine holds every row's runs and the answers that count, in order.
type Engine[M any] struct {
	mu      sync.Mutex
	out     []M
	ready   chan struct{} // closed and replaced on each change: wakes every reader
	closed  bool
	runs    int // runs not yet ended
	wg      sync.WaitGroup
	closing sync.Once // Close calls the runner's Closing once, however often it is called
	stops   []func()
	// owed is, per row, how many questions it still owes.
	owed []func() int
	// wanted is, per row, whether it still owes surface s its want w.
	wanted []func(s state.Surface, w uint64) bool
	// runner starts the work; waiters are the readers inside Next, by
	// their contexts.
	runner  Runner
	waiters map[*context.Context]struct{}
	// acting is the action in force: every want made now carries it;
	// minted counts the actions minted; stamp, when set, gives an answer's
	// message its action and its hand-in ticket as the reader takes it.
	acting Action
	minted uint64
	stamp  func(M, Action, uint64) M
	// handIns are the answers stamped and not yet handed in, by ticket:
	// each decides again, the engine held, whether its answer still lands.
	handIns map[uint64]handIn[M]
	ticket  uint64
}

// Mint is a new action titled title, in force from now: an input entered.
func (e *Engine[M]) Mint(title string) Action {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.minted++
	e.acting = Action{ID: e.minted, Title: title}
	return e.acting
}

// Act puts a back in force: an answer of a's is handled, and a want it makes
// (a deferred ask) belongs to a.
func (e *Engine[M]) Act(a Action) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.acting = a
}

// Acting is the action in force.
func (e *Engine[M]) Acting() Action {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.acting
}

// Stamp sets how an answer's message carries its action and its hand-in
// ticket (HandIn); nil leaves the message as its row made it, decided once.
func (e *Engine[M]) Stamp(f func(M, Action, uint64) M) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.stamp = f
}

// HandIn is the answer of ticket as it stands now, when the screen takes it
// in: an answer is decided where its run ends, and a Fence or a newer
// Identity made since reaches it here. A writer's answer fenced since lands
// with Current false; any other row's is dropped (false). Ticket 0, an
// answer not stamped, is m as decided, as is every answer once the engine is
// closed (the quit drains what it queued); a ticket handed in already is
// dropped.
func (e *Engine[M]) HandIn(ticket uint64, m M) (M, bool) {
	if ticket == 0 {
		return m, true
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	again, ok := e.handIns[ticket]
	if !ok {
		var zero M
		return zero, false
	}
	delete(e.handIns, ticket)
	if e.closed {
		// the quit fenced every row; what it queued is taken in as decided
		return m, true
	}
	return again.decide()
}

// handIn is an answer stamped and not yet handed in: the surface and want it
// was decided for, and how it is decided again.
type handIn[M any] struct {
	surface state.Surface
	want    uint64
	decide  func() (M, bool)
}

// Owes says surface s's want w has its answer still to come: resting, running,
// or decided and not handed in. A surface that waits for a want nothing owes
// waits for ever.
func (e *Engine[M]) Owes(s state.Surface, w uint64) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, owes := range e.wanted {
		if owes(s, w) {
			return true
		}
	}
	for _, h := range e.handIns {
		if h.surface == s && h.want == w {
			return true
		}
	}
	return false
}

// New is an engine with no rows, run by goroutines and timers.
func New[M any]() *Engine[M] {
	return NewRun[M](nil)
}

// NewRun is an engine with no rows run by r; nil is New's.
func NewRun[M any](r Runner) *Engine[M] {
	if r == nil {
		r = realRunner{}
	}
	return &Engine[M]{ready: make(chan struct{}), runner: r, waiters: map[*context.Context]struct{}{}}
}

// signal wakes every reader waiting in Next; the engine held.
func (e *Engine[M]) signal() {
	close(e.ready)
	e.ready = make(chan struct{})
}

// Next is the next answer that counts, in the order the engine decided them.
// It waits for one; false when ctx ends (a reader whose context has ended
// takes no answer, though one waits), or the engine is closed, every run has
// ended and every answer was taken. Several readers may wait at once and
// none is left waiting; the order holds for one reader, as the screen is.
func (e *Engine[M]) Next(ctx context.Context) (M, bool) {
	for {
		e.mu.Lock()
		// A reader whose context has ended takes no answer: it waits for
		// the next reader, the same on every schedule.
		if ctx.Err() != nil {
			e.mu.Unlock()
			var zero M
			return zero, false
		}
		if len(e.out) > 0 {
			m := e.out[0]
			e.out = e.out[1:]
			e.mu.Unlock()
			return m, true
		}
		done := e.closed && e.runs == 0
		ready := e.ready
		if !done {
			e.waiters[&ctx] = struct{}{}
		}
		e.mu.Unlock()
		var zero M
		if done {
			return zero, false
		}
		select {
		case <-ready:
		case <-ctx.Done():
		}
		e.mu.Lock()
		delete(e.waiters, &ctx)
		e.mu.Unlock()
	}
}

// Pending is how many questions the engine still owes: each row's open want
// (resting out its debounce or running), a writer's every run, and the
// answers decided and not yet taken by a reader. A run cancelled or fenced
// owes nothing, though it may not have ended yet. The judge counts the new
// screen's open work by it, in the old screen's unit (one per question),
// since the screen keeps one reader out for all of them.
func (e *Engine[M]) Pending() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := len(e.out)
	for _, owed := range e.owed {
		n += owed()
	}
	return n
}

// Idle says no run is going and no answer waits to be taken. It does not see
// a want resting out its debounce, which the statechart shows as waiting, nor
// an answer a reader has taken and not yet delivered: a caller asking between
// deliveries, as the judge does, is not misled by either.
func (e *Engine[M]) Idle() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.runs == 0 && len(e.out) == 0
}

// Waiting is how many readers wait inside Next and will go on waiting until
// a run ends or the engine closes: none while an answer is waiting to be
// taken or the engine is done, and no reader whose context has ended. A test
// driving the engine through a Runner waits until each reader it started has
// returned or waits here before it decides what runs next.
func (e *Engine[M]) Waiting() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.out) > 0 || (e.closed && e.runs == 0) {
		return 0
	}
	n := 0
	for ctx := range e.waiters {
		if (*ctx).Err() == nil {
			n++
		}
	}
	return n
}

// Stop ends the sitting at once and does not wait: it fences every row
// (nothing asked lands as current, a writer's answer included), cancels every
// run but the writers', stops every rest and refuses new wants. A run that had
// not begun when the sitting ended never begins, a writer's included; a writer
// that had begun finishes what it began. Calling it again does nothing.
func (e *Engine[M]) Stop() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.stopLocked()
}

func (e *Engine[M]) stopLocked() {
	if e.closed {
		return
	}
	e.closed = true
	for _, fence := range e.stops {
		fence()
	}
	e.signal()
}

// Close is Stop, then returns once every run has ended. Its answers stay
// queued for Next.
func (e *Engine[M]) Close() {
	e.mu.Lock()
	e.stopLocked()
	e.mu.Unlock()
	e.closing.Do(e.runner.Closing)
	e.wg.Wait()
}

// begins says whether a run may begin: only while the sitting is open. It is
// asked once, as the run's job starts, so a run the runner had not started
// when Stop came never begins.
func (e *Engine[M]) begins() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return !e.closed
}
