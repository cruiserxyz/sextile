package state

import "testing"

// TestTheWheelRegion walks the wheel region through 0.1.4's wheel: a press
// opens it, a publish at an address makes the next press close it, a viewer
// with no address is opened again by a press, and an answer to an older press
// changes nothing.
func TestTheWheelRegion(t *testing.T) {
	start := func() State {
		s := New(map[Surface][]Anchor{WheelSurface: nil}, nil)
		s, _ = Step(s, StartDone{OK: true})
		return s
	}
	step := func(t *testing.T, s State, e Event) State {
		t.Helper()
		s, _ = Step(s, e)
		if err := Valid(s); err != nil {
			t.Fatalf("after %T: %v", e, err)
		}
		return s
	}
	wants := func(s State) ContentKind { return s.Surfaces()[WheelSurface].Content.Kind }

	t.Run("a closed wheel asks for no picture", func(t *testing.T) {
		s := step(t, start(), Want{Surface: WheelSurface, W: 1})
		if wants(s) != Empty || WheelPublishes(s) {
			t.Fatalf("closed, the wheel surface is %v and publishes %v", wants(s), WheelPublishes(s))
		}
	})
	t.Run("served at an address, a press closes it", func(t *testing.T) {
		s := step(t, start(), WheelPress{})
		s = step(t, s, Want{Surface: WheelSurface, W: 1, Identity: true})
		if s.Wheel().Kind != WheelOpening || wants(s) != Waiting || !WheelPublishes(s) {
			t.Fatalf("opening: %+v, surface %v", s.Wheel(), wants(s))
		}
		s = step(t, s, WheelPublished{Seq: 1, Addr: "http://127.0.0.1:5307"})
		if s.Wheel() != (Wheel{Kind: WheelOpen, Seq: 1, Addr: "http://127.0.0.1:5307"}) {
			t.Fatalf("published: %+v", s.Wheel())
		}
		s = step(t, s, WheelPress{})
		if s.Wheel() != (Wheel{Kind: WheelClosed, Seq: 1}) || wants(s) != Empty {
			t.Fatalf("pressed again: %+v, surface %v", s.Wheel(), wants(s))
		}
	})
	t.Run("a viewer with no address is opened again, not closed", func(t *testing.T) {
		s := step(t, start(), WheelPress{})
		s = step(t, s, WheelPublished{Seq: 1})
		s = step(t, s, Want{Surface: WheelSurface, W: 1, Identity: true})
		s = step(t, s, WheelPress{})
		if s.Wheel() != (Wheel{Kind: WheelOpening, Seq: 2}) {
			t.Fatalf("a press over the terminal viewer: %+v", s.Wheel())
		}
		if wants(s) != Empty {
			t.Fatalf("the picture asked under the first press is still wanted: %v", wants(s))
		}
	})
	t.Run("an older press's answers change nothing", func(t *testing.T) {
		s := step(t, start(), WheelPress{})
		s = step(t, s, WheelPublished{Seq: 1})
		s = step(t, s, WheelPress{})
		s = step(t, s, WheelStop{Seq: 1})
		s = step(t, s, WheelPublished{Seq: 1, Addr: "http://127.0.0.1:5307"})
		if s.Wheel() != (Wheel{Kind: WheelOpening, Seq: 2}) {
			t.Fatalf("after the first press's answers: %+v", s.Wheel())
		}
	})
	t.Run("a switch closes the wheel, cancelled or not", func(t *testing.T) {
		open := func() State {
			s := step(t, start(), WheelPress{})
			s = step(t, s, Want{Surface: WheelSurface, W: 1, Identity: true})
			return step(t, s, WheelPublished{Seq: 1, Addr: "http://127.0.0.1:5307"})
		}
		s := step(t, open(), Switch{Identity: "s_b"})
		s = step(t, s, SwitchCancelled{})
		if s.Wheel().Kind != WheelClosed || wants(s) != Empty {
			t.Fatalf("a cancelled switch: %+v, surface %v", s.Wheel(), wants(s))
		}
		s = step(t, open(), Switch{Identity: "s_b"})
		s = step(t, s, SwitchWritten{})
		if s.Wheel().Kind != WheelClosed || wants(s) != Empty {
			t.Fatalf("after the switch: %+v, surface %v", s.Wheel(), wants(s))
		}
	})
	t.Run("a closed viewer stops the following until a press", func(t *testing.T) {
		s := step(t, start(), WheelPress{})
		s = step(t, s, Want{Surface: WheelSurface, W: 1, Identity: true})
		s = step(t, s, WheelStop{Seq: 1})
		if s.Wheel().Kind != WheelStopped || wants(s) != Empty || WheelPublishes(s) {
			t.Fatalf("stopped: %+v, surface %v", s.Wheel(), wants(s))
		}
		s = step(t, s, WheelPress{})
		if s.Wheel() != (Wheel{Kind: WheelOpening, Seq: 2}) {
			t.Fatalf("pressed after the stop: %+v", s.Wheel())
		}
	})
	t.Run("quit closes it and a press after quit opens nothing", func(t *testing.T) {
		s := step(t, start(), WheelPress{})
		s = step(t, s, WheelPublished{Seq: 1, Addr: "http://127.0.0.1:5307"})
		s = step(t, s, Quit{})
		s = step(t, s, WheelPress{})
		if s.Wheel().Kind != WheelClosed || WheelPublishes(s) {
			t.Fatalf("after quit: %+v", s.Wheel())
		}
	})
}
