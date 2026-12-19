package state

import (
	"fmt"
	"slices"
)

// Valid says whether s keeps the statechart's invariants, the first it breaks
// as the error: what the screen draws and routes agrees with the regions, and
// no two popups share an invocation. Step keeps them for any sequence of
// events (TestTheInvariantsHoldAfterAnySequence); the screen's tests ask it
// after every message (the screen's Rooted).
func Valid(s State) error {
	if s.leader.Pending && s.leader.Over != topInvocation(s) {
		return fmt.Errorf("the leader waits over popup %d while the top popup is %d", s.leader.Over, topInvocation(s))
	}
	for id, sf := range s.surfaces {
		if Interactive(s, id) && (sf.Content.Kind != Landed || s.start != Ready) {
			return fmt.Errorf("%s interactive while %v (start %v)", id, sf.Content.Kind, s.start)
		}
		if s.repeat.Held && s.repeat.Changed[id] && Interactive(s, id) {
			return fmt.Errorf("%s interactive while a held key changed it", id)
		}
		if (LookOf(s, id) == LookBright) != Interactive(s, id) {
			return fmt.Errorf("%s drawn %v while interactive is %v", id, LookOf(s, id), Interactive(s, id))
		}
		if sf.Content.Kind == Landed && sf.Cursor.Row < 0 {
			return fmt.Errorf("%s landed with a cursor row %d", id, sf.Cursor.Row)
		}
	}
	for _, c := range []Class{ClassGlobal, ClassContent} {
		r := Route(s, c)
		if r.Kind == TargetSurface && !Interactive(s, r.Surface) {
			return fmt.Errorf("routed to %s, not interactive", r.Surface)
		}
		if len(s.popups) > 0 && r.Kind != TargetPopup {
			return fmt.Errorf("under a popup an input went to %+v", r)
		}
	}
	adv := []BarItem{{"enter", ClassContent}, {"quit", ClassGlobal}}
	bar := Bar(s, adv)
	if !slices.Contains(bar, adv[1]) {
		return fmt.Errorf("the bar lost a global entry: %v", bar)
	}
	id, ok := s.shows[s.contentPanel()]
	if live := !ok || Interactive(s, id); slices.Contains(bar, adv[0]) != live {
		return fmt.Errorf("the bar names the content key %v while the focused panel takes content %v: %v", slices.Contains(bar, adv[0]), live, bar)
	}
	if r := Route(s, ClassContent); len(s.popups) == 0 && s.mode == Normal && !ok && (r.Kind != TargetPanel || r.Panel != s.contentPanel()) {
		return fmt.Errorf("content on a panel with no surface went to %+v", r)
	}
	if (s.mode == Log || s.mode == Console) && (len(s.popups) > 0 || s.line != "") {
		return fmt.Errorf("mode %d holds the keys under %d popups, line %q", s.mode, len(s.popups), s.line)
	}
	if s.back != Normal && (s.mode != Console || s.back != Log) {
		return fmt.Errorf("the console gives the keys back to mode %d in mode %d", s.back, s.mode)
	}
	if err := validWheel(s); err != nil {
		return err
	}
	seen := map[uint64]bool{}
	for _, p := range s.popups {
		if seen[p.Invocation] {
			return fmt.Errorf("two popups share invocation %d", p.Invocation)
		}
		seen[p.Invocation] = true
	}
	return nil
}

// topInvocation is the top popup's invocation, 0 with none open.
func topInvocation(s State) uint64 {
	if len(s.popups) == 0 {
		return 0
	}
	return s.popups[len(s.popups)-1].Invocation
}

// validWheel holds the wheel region's invariants: a wheel that does not follow
// the cursor asks for no picture and holds none, an address is named only
// while the wheel is open at it, and a run that is ending has no wheel.
func validWheel(s State) error {
	w := s.wheel
	if (w.Kind == WheelOpen) != (w.Addr != "") {
		return fmt.Errorf("the wheel is %v with address %q", w.Kind, w.Addr)
	}
	if s.end != Running && w.Kind != WheelClosed && w.Kind != WheelStopped {
		return fmt.Errorf("the wheel is %v while the run is %v", w.Kind, s.end)
	}
	if sf, ok := s.surfaces[WheelSurface]; ok && !following(s) && sf.Content.Kind != Empty {
		return fmt.Errorf("the wheel is %v and its surface holds %v", w.Kind, sf.Content.Kind)
	}
	return nil
}
