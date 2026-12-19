package ask

import (
	"testing"
	"testing/synctest"
	"time"
)

// Pending counts what the engine still owes, one per question: a want
// resting out its debounce, then its run, then its answer until a reader
// takes it; nothing once it is taken, nor once the row is fenced.
func TestPendingCountsWhatIsOwed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e, r := newRow(Config{Policy: Hard, Debounce: 150 * time.Millisecond})
		if n := e.Pending(); n != 0 {
			t.Fatalf("a new engine owes %d", n)
		}
		a := newAsk()
		r.Want("day 1", a.run(true))
		if n := e.Pending(); n != 1 {
			t.Fatalf("a resting want: pending %d, want 1", n)
		}
		time.Sleep(150 * time.Millisecond)
		synctest.Wait()
		if n := e.Pending(); n != 1 || starts(a) != 1 {
			t.Fatalf("its run: pending %d, want 1", n)
		}
		a.answer <- "the day"
		synctest.Wait()
		if n := e.Pending(); n != 1 {
			t.Fatalf("its answer not yet taken: pending %d, want 1", n)
		}
		take(e)
		if n := e.Pending(); n != 0 {
			t.Fatalf("all taken: pending %d, want 0", n)
		}
		b := newAsk()
		r.Want("day 2", b.run(true))
		time.Sleep(150 * time.Millisecond)
		synctest.Wait()
		r.Fence()
		if n := e.Pending(); n != 0 {
			t.Fatalf("a fenced run: pending %d, want 0", n)
		}
	})
}
