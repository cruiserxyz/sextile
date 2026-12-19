package screen

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/screen/features/choosers"
	"github.com/cruiserxyz/sextile/internal/screen/state"
)

// The chart text's memory, ported from the old screen's memory_test.go: the
// screen is driven by its keys and every chart is cast by the real Astrolog;
// a call is counted at Astrolog's door.

// astrologAsked is the number of questions put to Astrolog so far.
func astrologAsked() int { return astrolog.Stats().Asked }

// callsOf presses k, delivers what it asks and counts the Astrolog calls.
func (d *driver) callsOf(k string) int {
	d.t.Helper()
	before := astrologAsked()
	d.key(k)
	return astrologAsked() - before
}

// judgeClock is the judge's frozen clock: Sun 25 Oct 2026, 09:00 in Berlin.
var judgeClock = time.Date(2026, 10, 25, 8, 0, 0, 0, time.UTC)

// A step back lands from memory: no Astrolog call, at once, in the key's own
// Update, the frame the first visit drew, its moment committed.
func TestAStepBackLandsFromMemory(t *testing.T) {
	d := clockScreen(t, restoreNow, offline(Options{}))
	start, first := d.m.sit.Moment(), slices.Clone(d.m.textFrame.Commands)
	if n := d.callsOf("d"); n != 2 {
		t.Fatalf("fixture: a day on asked %d calls, want 2", n)
	}
	before := astrologAsked()
	d.send(keyMsg("D"))
	if d.m.eng.Pending() != 0 || d.m.st.Surfaces()[surfaceText].Content.Kind != state.Landed {
		t.Error("a step back asked the text row")
	}
	if !slices.Equal(d.m.textFrame.Commands, first) || !d.m.sit.Moment().Equal(start) || !bright(d) {
		t.Errorf("a step back drew %v at %v, want the first frame at %v", d.m.textFrame.Commands, d.m.sit.Moment(), start)
	}
	if !rowShows(d.m, floatingChartRow(t, d.m), start) {
		t.Errorf("the Chart row after a step back is %q", floatingChartRow(t, d.m))
	}
	d.settle()
	if n := astrologAsked() - before; n != 0 {
		t.Errorf("a step back made %d Astrolog calls", n)
	}
}

// Script 03's keys, the Moon phase keys left out (not built), make the chart
// text's Astrolog calls of the old recording, key by key: two for a moment
// not yet drawn, none for one drawn before (recording 03-time-step, its
// "astrolog calls" less the Timeline's searches; the Timeline asks nothing
// here).
func TestScript03CallsPerKey(t *testing.T) {
	d := clockScreen(t, judgeClock, offline(Options{}))
	for _, s := range []struct {
		key   string
		calls int
	}{
		{"d", 2}, {"d", 2}, {"D", 0}, {"h", 2}, {"H", 0}, {"w", 2}, {"m", 2}, {"M", 0},
		{"o", 2}, {"O", 0}, {"y", 2}, {"Y", 0}, {"n", 0},
	} {
		if n := d.callsOf(s.key); n != s.calls {
			t.Errorf("%s: %d Astrolog calls, the old screen made %d", s.key, n, s.calls)
		}
	}
}

// A frame cast under another lens is not drawn (old textKey: the lens is
// part of the key): after a change of houses, a moment drawn before in the
// first houses is cast again, and frames cast in Koch are drawn from memory.
func TestALensChangeDrawsNoFrameOfAnotherLens(t *testing.T) {
	d := clockScreen(t, restoreNow, offline(Options{}))
	d.callsOf("d")
	d.opens("comma", choosers.KindHouses).press(typed("koch"), enter)
	for _, s := range []struct {
		key   string
		calls int
	}{{"D", 2}, {"d", 0}, {"D", 0}} { // the change itself cast the day on in Koch
		if n := d.callsOf(s.key); n != s.calls {
			t.Errorf("%s in Koch: %d calls, want %d", s.key, n, s.calls)
		}
	}
}

// An open chart opened empties the memory (old forgetMemory on every chart
// pick): a step back to a moment drawn before is cast again.
func TestAChartOpenedEmptiesTheMemory(t *testing.T) {
	d, _ := removeScreen(t)
	d.callsOf("d")
	pool(t, "anna.as", annaPool)
	d.pickFromList("anna.as")
	d.key("down")
	if n := d.callsOf("D"); n != 2 {
		t.Errorf("a step back after a chart was opened made %d calls, want 2", n)
	}
}

// The memory holds 64 frames: the 65th drops the least recently used.
func TestTheMemoryIsBounded(t *testing.T) {
	t.Run("lru", func(t *testing.T) {
		var mem textMemory
		for i := range memoryBound + 6 {
			mem = mem.put(textQuestion{at: int64(i)}, chartFrame{})
			if i == memoryBound-1 {
				_, mem, _ = mem.use(textQuestion{at: 0}) // used: the newest when the rest come
			}
		}
		if len(mem.entries) != memoryBound || !mem.has(textQuestion{at: 0}) || mem.has(textQuestion{at: 1}) || !mem.has(textQuestion{at: memoryBound + 5}) {
			t.Errorf("%d entries; the used one kept %v, the oldest unused dropped %v", len(mem.entries), mem.has(textQuestion{at: 0}), !mem.has(textQuestion{at: 1}))
		}
		before := mem
		_ = mem.put(textQuestion{at: 1000}, chartFrame{})
		if len(before.entries) != memoryBound || before.has(textQuestion{at: 1000}) {
			t.Error("put changed the memory it was called on")
		}
	})
	t.Run("by keys", func(t *testing.T) {
		d := clockScreen(t, restoreNow, offline(Options{}))
		for range memoryBound {
			d.key("d")
		}
		if len(d.m.mem.entries) != memoryBound {
			t.Fatalf("%d frames remembered after %d steps, want %d", len(d.m.mem.entries), memoryBound, memoryBound)
		}
		if n := d.callsOf("n"); n != 2 {
			t.Errorf("Now after 64 steps made %d calls, want 2: the start's frame was the 65th back", n)
		}
	})
}

// A reorder keeps the memory (old forgetMemory ran on a chart pick, a close
// or a city, never on K or J): the memory's charts do not name their order.
// Recording 32-aspects-pairs holds the effect: J after K asks nothing.
func TestAReorderKeepsTheMemory(t *testing.T) {
	d, _ := removeScreen(t, annaSelected, bobSelected, cleoSelected)
	d.key("up").settle() // Cleo, below the base
	order := func() string {
		var b []string
		for _, s := range d.m.sit.Slots().All() {
			b = append(b, s.Chart.Name)
		}
		return strings.Join(b, " ")
	}
	before, was := d.m.mem.charts, order()
	d.key("K").settle()
	if order() == was {
		t.Fatalf("fixture: K left the charts in order %q", was)
	}
	if d.m.mem.charts != before {
		t.Errorf("K emptied the memory: its charts went from %q to %q", before, d.m.mem.charts)
	}
}
