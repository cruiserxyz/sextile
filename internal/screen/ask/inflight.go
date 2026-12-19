package ask

import "sync"

// inFlight counts the questions running at once over every engine of the
// process, and the most there have been: the test scheduler's first seam
// (decision 0045: the race pool keyed by question waits for the step that
// first runs two questions at once; the judge's test holds step 2 to one).
var inFlight flights

type flights struct {
	mu        sync.Mutex
	now, most int
}

func (f *flights) started() {
	f.mu.Lock()
	f.now++
	f.most = max(f.most, f.now)
	f.mu.Unlock()
}

func (f *flights) ended() {
	f.mu.Lock()
	f.now--
	f.mu.Unlock()
}

// MostInFlight is the most questions that ran at once in this process so
// far, over every engine.
func MostInFlight() int {
	inFlight.mu.Lock()
	defer inFlight.mu.Unlock()
	return inFlight.most
}
