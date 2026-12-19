package astrolog

import (
	"context"
	"runtime"
	"sync"
	"time"
)

// The door's slots and priorities (sextile-control workbench/rebuild/ask-lanes.md;
// decisions 0024, 0025): at most doorSlots Astrolog processes run at once; the
// chart's text goes first and does not wait behind other work; one slot is kept
// for the work the user looks at; later work holds the rest.
//
// A job holds its slot from the moment it may start until its runner says its
// process has ended: a job the door stops for the chart's text keeps the slot
// until its process is gone, so the limit holds while one process gives way to
// another.

// Priority ranks a question at the door. Lower runs first.
type Priority int

const (
	// PriorityText is the chart's text (Bodies and Aspects): running work of
	// a lower priority is stopped to make room for it.
	PriorityText Priority = iota
	// PriorityFocused is the focused panel's work, and a one-shot ask the
	// user just made. A question that names no priority has this one.
	PriorityFocused
	// PriorityVisible is the visible tab's work.
	PriorityVisible
	// PriorityLater is everything else: the wheel picture, hidden tabs, the
	// Moon list, prefetch.
	PriorityLater
)

type priorityKey struct{}

// WithPriority is ctx carrying the priority of the questions asked under it.
func WithPriority(ctx context.Context, p Priority) context.Context {
	return context.WithValue(ctx, priorityKey{}, p)
}

// PriorityOf is the priority ctx carries: PriorityFocused when it names none.
func PriorityOf(ctx context.Context) Priority {
	if p, ok := ctx.Value(priorityKey{}).(Priority); ok && p >= PriorityText && p <= PriorityLater {
		return p
	}
	return PriorityFocused
}

// doorSlots is the number of processes run at once: the cores less one, at
// most four, at least one.
func doorSlots() int {
	return min(4, max(1, runtime.NumCPU()-1))
}

// schedJob is one question at the scheduler.
type schedJob struct {
	id       uint64
	prio     Priority
	keep     bool   // never stopped: a call that writes a file
	started  uint64 // the start's sequence number
	stopping bool   // told to stop; still holds its slot
}

// sched decides what starts and what stops; it does nothing itself. It is
// pure, so its rules are tested without Astrolog (door_test.go). Every job is
// in exactly one place: a queue, or running (stopping included).
type sched struct {
	slots   int
	queues  [PriorityLater + 1][]*schedJob
	running map[uint64]*schedJob
	starts  uint64
}

func newSched(slots int) *sched {
	return &sched{slots: max(1, slots), running: map[uint64]*schedJob{}}
}

// schedStep is what the door must do after an event: start these, and tell
// these to stop.
type schedStep struct {
	start, stop []uint64
}

// submit queues j and says what to do.
func (s *sched) submit(j *schedJob) schedStep {
	s.queues[j.prio] = append(s.queues[j.prio], j)
	return s.dispatch()
}

// finish takes a running job out, stopping or not, and says what to do.
func (s *sched) finish(id uint64) schedStep {
	delete(s.running, id)
	return s.dispatch()
}

// yield puts a stopped job, its process ended, back at the head of its queue.
func (s *sched) yield(id uint64) schedStep {
	j, ok := s.running[id]
	if !ok {
		return schedStep{}
	}
	delete(s.running, id)
	j.stopping = false
	s.queues[j.prio] = append([]*schedJob{j}, s.queues[j.prio]...)
	return s.dispatch()
}

// cancel takes a queued job out; it never starts. A running job ends through
// finish, by its runner.
func (s *sched) cancel(id uint64) schedStep {
	for p := range s.queues {
		for i, j := range s.queues[p] {
			if j.id == id {
				s.queues[p] = append(s.queues[p][:i:i], s.queues[p][i+1:]...)
				return s.dispatch()
			}
		}
	}
	return schedStep{}
}

// dispatch starts what may start in the free slots, highest priority first,
// first come first served within one; then, while more of the chart's text
// waits than slots are being freed for it, tells one more running job to stop:
// the most recently started of the lowest priority, never the chart's text and
// never a job that writes.
func (s *sched) dispatch() schedStep {
	var step schedStep
	for len(s.running) < s.slots {
		j := s.next()
		if j == nil {
			break
		}
		s.starts++
		j.started = s.starts
		s.running[j.id] = j
		step.start = append(step.start, j.id)
	}
	for s.freeing() < len(s.queues[PriorityText]) {
		v := s.victim()
		if v == nil {
			break
		}
		v.stopping = true
		step.stop = append(step.stop, v.id)
	}
	return step
}

func (s *sched) freeing() int {
	n := 0
	for _, j := range s.running {
		if j.stopping {
			n++
		}
	}
	return n
}

// laterLimit is how many later jobs may hold a slot: all but the kept one, or
// the one slot when there is only one (the chart's text then stops it).
func (s *sched) laterLimit() int {
	if s.slots == 1 {
		return 1
	}
	return s.slots - 1
}

// next takes the first job that may start now, or nil.
func (s *sched) next() *schedJob {
	for p := PriorityText; p <= PriorityLater; p++ {
		if len(s.queues[p]) == 0 {
			continue
		}
		if p == PriorityLater {
			later := 0
			for _, j := range s.running {
				if j.prio == PriorityLater {
					later++
				}
			}
			if later >= s.laterLimit() {
				return nil
			}
		}
		j := s.queues[p][0]
		s.queues[p] = s.queues[p][1:]
		return j
	}
	return nil
}

// victim is the running job the chart's text may stop, or nil.
func (s *sched) victim() *schedJob {
	var v *schedJob
	for _, j := range s.running {
		if j.prio == PriorityText || j.keep || j.stopping {
			continue
		}
		if v == nil || j.prio > v.prio || j.prio == v.prio && j.started > v.started {
			v = j
		}
	}
	return v
}

// door runs sched against real runners. One per process (theDoor).
type door struct {
	mu      sync.Mutex
	s       *sched
	nextID  uint64
	tickets map[uint64]*ticket
	live    int // processes running now
	stats   DoorStats
}

// ticket is a job's signals. start is made when the job is queued and closed
// when it may run; stop is made when it starts and closed when it must stop.
// The runner reads both under the door's lock, after the event that made them,
// so it always holds the current run's.
type ticket struct {
	start, stop chan struct{}
}

// DoorStats counts what the door did since the program started.
type DoorStats struct {
	Asked, Stopped, Cancelled int
	Busy                      time.Duration // time Astrolog processes ran
	Peak                      int           // the most processes running at once
	// the pool (poolgate.go): answers given by an instance, instances
	// started, and instances killed for a failure, a stop or a cancel
	PoolAnswered, PoolStarted, PoolDiscarded int
	Spawned                                  int // questions answered by a fresh process
}

// note changes the counts under the door's lock.
func (d *door) note(f func(*DoorStats)) {
	d.mu.Lock()
	defer d.mu.Unlock()
	f(&d.stats)
}

func newDoor(slots int) *door {
	return &door{s: newSched(slots), tickets: map[uint64]*ticket{}}
}

var theDoor = newDoor(doorSlots())

// Stats is the door's counts so far.
func Stats() DoorStats {
	theDoor.mu.Lock()
	defer theDoor.mu.Unlock()
	return theDoor.stats
}

// apply carries out a step, under d.mu.
func (d *door) apply(step schedStep) {
	for _, id := range step.start {
		t := d.tickets[id]
		t.stop = make(chan struct{})
		close(t.start)
	}
	for _, id := range step.stop {
		close(d.tickets[id].stop)
		d.stats.Stopped++
	}
}

// slot is one question's place at the door.
type slot struct {
	d    *door
	id   uint64
	stop <-chan struct{} // the current run's
}

// enter queues a question and returns its slot once it may start, or the
// context's error when it is cancelled first (it then never starts).
func (d *door) enter(ctx context.Context, p Priority, keep bool) (*slot, error) {
	if err := ctx.Err(); err != nil {
		// never queued, so it stops nothing
		d.mu.Lock()
		d.stats.Asked++
		d.stats.Cancelled++
		d.mu.Unlock()
		return nil, err
	}
	d.mu.Lock()
	d.nextID++
	id := d.nextID
	d.tickets[id] = &ticket{start: make(chan struct{})}
	d.stats.Asked++
	d.apply(d.s.submit(&schedJob{id: id, prio: p, keep: keep}))
	d.mu.Unlock()
	sl := &slot{d: d, id: id}
	if err := sl.wait(ctx); err != nil {
		return nil, err
	}
	return sl, nil
}

// wait blocks until the job may run, or ctx ends: then it is cancelled under
// the lock that starts jobs, so a cancelled job never runs. A context already
// ended wins over a slot already given; that slot is handed straight back.
func (sl *slot) wait(ctx context.Context) error {
	d := sl.d
	d.mu.Lock()
	start := d.tickets[sl.id].start
	d.mu.Unlock()
	if ctx.Err() == nil {
		select {
		case <-start:
			d.mu.Lock()
			sl.stop = d.tickets[sl.id].stop
			d.mu.Unlock()
			return nil
		case <-ctx.Done():
		}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.stats.Cancelled++
	select {
	case <-start:
		d.apply(d.s.finish(sl.id))
	default:
		d.apply(d.s.cancel(sl.id))
	}
	delete(d.tickets, sl.id)
	return ctx.Err()
}

// stopping is closed when the door stops this run for the chart's text.
func (sl *slot) stopping() <-chan struct{} { return sl.stop }

// processStarted and processEnded keep the count of processes running.
func (sl *slot) processStarted() {
	sl.d.mu.Lock()
	defer sl.d.mu.Unlock()
	sl.d.live++
	sl.d.stats.Peak = max(sl.d.stats.Peak, sl.d.live)
}

func (sl *slot) processEnded() {
	sl.d.mu.Lock()
	defer sl.d.mu.Unlock()
	sl.d.live--
}

// yield gives the slot back after a stopped run's process has ended, and
// waits for the slot again.
func (sl *slot) yield(ctx context.Context, busy time.Duration) error {
	d := sl.d
	d.mu.Lock()
	d.stats.Busy += busy
	d.tickets[sl.id].start = make(chan struct{})
	d.apply(d.s.yield(sl.id))
	d.mu.Unlock()
	return sl.wait(ctx)
}

// leave gives the slot back for good: the question is answered or failed, or
// it was cancelled while running.
func (sl *slot) leave(busy time.Duration, cancelled bool) {
	d := sl.d
	d.mu.Lock()
	defer d.mu.Unlock()
	d.stats.Busy += busy
	if cancelled {
		d.stats.Cancelled++
	}
	d.apply(d.s.finish(sl.id))
	delete(d.tickets, sl.id)
}
