package screen

import (
	"context"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/astrolog"
)

// The package's tests run with no idle rest: a key's command is what the key
// asked, and the prefetch's tests deliver the rest's end themselves.
func init() {
	idleTimer = func(func(time.Duration) <-chan time.Time, time.Duration, func(time.Time) tea.Msg) tea.Cmd { return nil }
}

// The prefetch, ported from the old screen's prefetch_test.go.

// idle ends the rest of the period now, and delivers what it asks.
func (d *driver) idle() *driver {
	d.t.Helper()
	return d.send(prefetchIdleMsg{seq: d.m.pre.seq}).settle()
}

// An idle period casts the chart text one more of the last time step on, two
// calls, at the door's last rank; it lands as nothing on screen, and the same
// key again then makes no call. Before any step, and after a move of Now that
// is no step (n), nothing is cast; an hour step casts an hour on, not a day
// (decision 0122).
func TestAPrefetchedStepAnswersTheNext(t *testing.T) {
	d := clockScreen(t, restoreNow, offline(Options{}))
	before := astrologAsked()
	d.idle()
	if n := astrologAsked() - before; n != 0 {
		t.Fatalf("an idle period before any step made %d calls, want 0", n)
	}
	d.key("d")
	start, frame, want := d.m.sit.Moment(), d.m.textFrame, textWant(d)
	before = astrologAsked()
	d.idle()
	if n := astrologAsked() - before; n != 2 {
		t.Fatalf("the idle period after d made %d calls, want 2 (a day on)", n)
	}
	if d.m.textFrame != frame || textWant(d) != want || !d.m.sit.Moment().Equal(start) || !bright(d) {
		t.Fatal("a prefetched frame landed as the current one")
	}
	if n := d.callsOf("d"); n != 0 {
		t.Errorf("d after the idle period made %d calls, want 0", n)
	}
	d.key("h")
	d.idle()
	if n := d.callsOf("h"); n != 0 {
		t.Errorf("h after an idle period that followed h made %d calls, want 0", n)
	}
	d.key("n")
	before = astrologAsked()
	d.idle()
	if n := astrologAsked() - before; n != 0 {
		t.Errorf("an idle period after n made %d calls, want 0", n)
	}
}

// The prefetch casts at the door's last rank, below the chart text: its run
// is handed the priority the door ranks it by.
func TestThePrefetchAsksLast(t *testing.T) {
	d := clockScreen(t, restoreNow, offline(Options{}))
	got := make(chan astrolog.Priority, 1)
	row := newPrefetchRow(d.m.eng)
	row.Want(prefetchAsk{seq: 1}, func(ctx context.Context) (chartFrame, error) {
		got <- astrolog.PriorityOf(ctx)
		return chartFrame{}, nil
	})
	select {
	case p := <-got:
		if p != astrolog.PriorityLater {
			t.Errorf("the prefetch asks at %v, want the door's last rank %v", p, astrolog.PriorityLater)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the prefetch's run never started")
	}
}

// Nothing is cast ahead after a step with the cursor on an open chart, or
// with a popup over the screen; a key ends the period.
func TestThePrefetchStops(t *testing.T) {
	t.Run("on an open chart", func(t *testing.T) {
		d, _ := removeScreen(t, annaPlain)
		d.cursorOn("Anna")
		d.key("d")
		before := astrologAsked()
		d.idle()
		if n := astrologAsked() - before; n != 0 {
			t.Errorf("an idle period on Anna made %d calls", n)
		}
	})
	t.Run("under a popup", func(t *testing.T) {
		d := clockScreen(t, restoreNow, offline(Options{}))
		d.key("d").key("?")
		before := astrologAsked()
		d.idle()
		if n := astrologAsked() - before; n != 0 {
			t.Errorf("an idle period under Keybindings made %d calls", n)
		}
	})
	t.Run("a key ends the period", func(t *testing.T) {
		d := clockScreen(t, restoreNow, offline(Options{}))
		d.key("d")
		d.send(prefetchIdleMsg{seq: d.m.pre.seq})
		if !d.m.pre.out {
			t.Fatal("fixture: the idle period cast nothing")
		}
		seq := d.m.pre.seq
		d.send(keyMsg("1"))
		if d.m.pre.out || d.m.pre.seq == seq || len(d.m.pre.queue) != 0 {
			t.Errorf("a key left the period on: out %v, seq %d", d.m.pre.out, d.m.pre.seq)
		}
		d.settle()
		if len(d.m.mem.entries) != 2 {
			t.Errorf("a cast of the ended period was remembered: %d frames", len(d.m.mem.entries))
		}
	})
}

// One rest is timed at a time: the start's end times one, keys during it time
// none of their own; its end after a key times a new rest, whose end starts
// the period.
func TestOneRestIsTimedAtATime(t *testing.T) {
	// The judge's decided line "timers prefetch-rest" (decision 0119) names this test.
	const judged = "prefetch-rest"
	timed := 0
	was := idleTimer
	idleTimer = func(func(time.Duration) <-chan time.Time, time.Duration, func(time.Time) tea.Msg) tea.Cmd {
		timed++
		return nil
	}
	t.Cleanup(func() { idleTimer = was })
	d := clockScreen(t, restoreNow, offline(Options{}))
	if timed != 1 {
		t.Fatalf("the start timed %d rests, want 1", timed)
	}
	started := d.m.pre.seq
	for _, k := range []string{"1", "d", "1"} {
		d.send(keyMsg(k)).settle()
	}
	if timed != 1 {
		t.Fatalf("three keys during a rest timed %d rests, want none", timed-1)
	}
	d.send(prefetchIdleMsg{seq: started})
	if timed != 2 || d.m.pre.out {
		t.Fatalf("the end of a rest keys came during: %d rests timed, cast out %v; want a second rest and no cast", timed, d.m.pre.out)
	}
	d.send(prefetchIdleMsg{seq: d.m.pre.seq})
	if !d.m.pre.out {
		t.Error("the end of a rest no key came during cast nothing")
	}
}
