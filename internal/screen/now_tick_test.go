package screen

import (
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// The now tick, ported from the old screen's live_tick_test.go: the screen is
// started on a clock the test moves, and each tick goes through Update, its
// chart text asked from the real Astrolog and its frame drawn.

// tickScreen is clockScreen on a clock the test moves through the returned
// pointer.
func tickScreen(t *testing.T, start time.Time) (*driver, *time.Time) {
	t.Helper()
	clk := start
	d := clockScreen(t, start, offline(Options{}))
	d.m.opt.Now = func() time.Time { return clk }
	return d, &clk
}

// tick delivers the latest minute timer's message, and what it asks.
func (d *driver) tick() *driver {
	d.t.Helper()
	return d.send(nowTickMsg{gen: d.m.nowTickGen}).settle()
}

// A screen that starts with Now on the clock arms the minute timer, and the
// timer ends at the next minute boundary.
func TestTheStartArmsTheMinuteTimer(t *testing.T) {
	start := restoreNow.Add(20 * time.Second)
	d, _ := tickScreen(t, start)
	if d.m.nowTickGen == 0 {
		t.Fatal("the start armed no minute timer")
	}
	if got := d.m.untilNextMinute(); got != 40*time.Second {
		t.Errorf("at %v the timer runs %v, want 40s", start, got)
	}
	m := New(offline(Options{Now: func() time.Time { return start }}))
	if next, cmd := m.armNowTick(); cmd != nil || next.nowTickGen != 0 {
		t.Error("a timer was armed before the charts were set up")
	}
}

// At the next minute the tick moves Now to the clock: its target, its frame
// and its row, still `~ Now`; and the next timer is armed.
func TestATickDrawsTheNextMinute(t *testing.T) {
	d, clk := tickScreen(t, restoreNow)
	*clk = restoreNow.Add(time.Minute)
	gen := d.m.nowTickGen
	d.tick()
	if !d.m.sit.Target().Equal(*clk) || !d.m.sit.Moment().Equal(*clk) || !d.m.sit.FollowsClock() {
		t.Errorf("after the tick: target %v, moment %v, follows %v", d.m.sit.Target(), d.m.sit.Moment(), d.m.sit.FollowsClock())
	}
	row := floatingChartRow(t, d.m)
	if !attachedTitle(row) || !rowShows(d.m, row, *clk) {
		t.Errorf("after the tick Now's row is %q", row)
	}
	if d.m.nowTickGen != gen+1 {
		t.Errorf("the tick armed generation %d, want %d", d.m.nowTickGen, gen+1)
	}
}

// A tick on the minute Now is at already asks nothing and arms the next.
func TestATickOnTheSameMinuteAsksNothing(t *testing.T) {
	d, _ := tickScreen(t, restoreNow)
	gen := d.m.nowTickGen
	next, cmd := d.m.Update(nowTickMsg{gen: gen})
	m := next.(Model)
	if m.eng.Pending() != 0 || m.nowTickGen != gen+1 || cmd == nil {
		t.Errorf("pending %d, generation %d (want %d), command %v", m.eng.Pending(), m.nowTickGen, gen+1, cmd != nil)
	}
}

// A tick of a timer since replaced does nothing and arms nothing.
func TestAStaleTickDoesNothing(t *testing.T) {
	d, clk := tickScreen(t, restoreNow)
	d.key("n") // arms again: the start's timer is retired
	stale := d.m.nowTickGen - 1
	*clk = restoreNow.Add(time.Minute)
	gen := d.m.nowTickGen
	d.send(nowTickMsg{gen: stale}).settle()
	if !d.m.sit.Target().Equal(restoreNow) || d.m.nowTickGen != gen {
		t.Errorf("a stale tick moved Now to %v, generation %d (want %d)", d.m.sit.Target(), d.m.nowTickGen, gen)
	}
}

// Once a step has moved Now off the clock a tick does nothing and arms
// nothing; `n` arms it again.
func TestAStepStopsTheTick(t *testing.T) {
	d, clk := tickScreen(t, restoreNow)
	d.key("h")
	stepped := d.m.sit.Target()
	*clk = restoreNow.Add(time.Minute)
	gen := d.m.nowTickGen
	d.tick()
	if !d.m.sit.Target().Equal(stepped) || d.m.nowTickGen != gen {
		t.Errorf("a tick after a step moved Now to %v, generation %d (want %d)", d.m.sit.Target(), d.m.nowTickGen, gen)
	}
	if _, cmd := d.m.armNowTick(); cmd != nil {
		t.Error("a timer is armed while Now is off the clock")
	}
	d.key("n")
	if d.m.nowTickGen != gen+1 {
		t.Errorf("n armed generation %d, want %d", d.m.nowTickGen, gen+1)
	}
}

// A tick and a key in one batch, in both orders: the key's moment stands.
func TestATickAndAKeyTheKeyStands(t *testing.T) {
	t.Run("tick then key, the tick's answer still owed", func(t *testing.T) {
		d, clk := tickScreen(t, restoreNow)
		*clk = restoreNow.Add(time.Minute)
		d.send(nowTickMsg{gen: d.m.nowTickGen})
		d.send(keyMsg("h")).settle()
		want := restoreNow.Add(time.Minute + time.Hour)
		if !d.m.sit.Target().Equal(want) || !d.m.sit.Moment().Equal(want) || d.m.sit.FollowsClock() {
			t.Errorf("target %v, moment %v, follows %v; want %v off the clock", d.m.sit.Target(), d.m.sit.Moment(), d.m.sit.FollowsClock(), want)
		}
		if row := floatingChartRow(t, d.m); !movedTitle(row) || !rowShows(d.m, row, want) {
			t.Errorf("Now's row is %q", row)
		}
	})
	t.Run("key then tick", func(t *testing.T) {
		d, clk := tickScreen(t, restoreNow)
		d.send(keyMsg("h"))
		*clk = restoreNow.Add(time.Minute)
		d.send(nowTickMsg{gen: d.m.nowTickGen}).settle()
		want := restoreNow.Add(time.Hour)
		if !d.m.sit.Target().Equal(want) || !d.m.sit.Moment().Equal(want) || d.m.sit.FollowsClock() {
			t.Errorf("target %v, moment %v, follows %v; want %v off the clock", d.m.sit.Target(), d.m.sit.Moment(), d.m.sit.FollowsClock(), want)
		}
	})
}

// A tick keeps the report's `/` query, as `n` does; a step ends it
// (TestAStepEndsTheReportQuery).
func TestATickKeepsTheReportQuery(t *testing.T) {
	d, clk := tickScreen(t, restoreNow)
	d.m = d.m.withReportSearch(detailsSearch{query: "Sun"})
	*clk = restoreNow.Add(time.Minute)
	d.tick()
	if !d.m.sit.Target().Equal(*clk) {
		t.Fatalf("the tick did not move Now: %v", d.m.sit.Target())
	}
	if d.m.reportSearch().query != "Sun" {
		t.Errorf("a tick ended the report's query: %+v", d.m.reportSearch())
	}
}

// The minute timer is a declared long timer.
func TestTheMinuteTimerIsDeclared(t *testing.T) {
	if k := TimerKindOf(nowTickMsg{}); k != "minute" {
		t.Errorf("the minute tick's kind is %q", k)
	}
	var _ tea.Msg = nowTickMsg{}
}
