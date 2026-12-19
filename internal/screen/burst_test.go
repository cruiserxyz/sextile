package screen

import "testing"

// Fast typing (Sprint IIa item 4): the terminal hands keys typed faster than
// a read over as one key with several runes. Each acts as if typed slowly.

// Two day steps typed at once move Now two days, as two typed slowly do.
func TestAFastPairOfStepsMovesAsTwo(t *testing.T) {
	d := startRestored(t)
	was := d.m.sit.Target()
	d.send(runes("dd"))
	if got, want := d.m.sit.Target(), was.AddDate(0, 0, 2); !got.Equal(want) {
		t.Errorf("dd typed at once moves Now from %v to %v, want %v", was, got, want)
	}
}

// A quit inside a burst ends it: what follows does not act.
func TestAQuitEndsABurst(t *testing.T) {
	d := startRestored(t)
	was := d.m.sit.Target()
	d.send(runes("dqd"))
	if !d.m.isQuitting() {
		t.Fatal("dqd typed at once does not quit")
	}
	if got, want := d.m.sit.Target(), was.AddDate(0, 0, 1); !got.Equal(want) {
		t.Errorf("the d after q acted: Now at %v, want %v", got, want)
	}
}

// A paste is text, not keys: a pasted dd moves nothing and quits nothing.
func TestAPasteIsNotABurst(t *testing.T) {
	d := startRestored(t)
	was := d.m.sit.Target()
	k := runes("dqd")
	k.Paste = true
	d.send(k)
	if d.m.isQuitting() || !d.m.sit.Target().Equal(was) {
		t.Errorf("a pasted dqd acted: quitting %v, Now %v from %v", d.m.isQuitting(), d.m.sit.Target(), was)
	}
}
