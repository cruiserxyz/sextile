package question

import (
	"context"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/recipe"
)

// p and P land where Enter on the phase's row would, the last second of its
// minute, from held months only: December 2026's Half Moon of 30 December
// 19:59 (UTC+1); past December's last phase, January 2027 only when it is held;
// nothing with the month not held, or held under another frame.
func TestNextPhaseLandsFromHeldMonthsOnly(t *testing.T) {
	frame := voidFrame(t)
	ctx := context.Background()
	month := func(y int, m time.Month) VoidMonth {
		t.Helper()
		got, err := heldSearch(ctx, frame.request(y, m, 3600))
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	dec, jan := month(2026, time.December), month(2027, time.January)
	half := at(2026, time.December, 30, 19, 59).Add(59 * time.Second)
	if got, ok := NextPhase(at(2026, time.December, 30, 12, 0), +1, plusOne, frame, []VoidMonth{dec}); !ok || !got.Equal(half) {
		t.Errorf("p from 30 December noon: %v %v, want %v", got, ok, half)
	}
	if got, ok := NextPhase(at(2026, time.December, 30, 20, 30), -1, plusOne, frame, []VoidMonth{dec}); !ok || !got.Equal(half) {
		t.Errorf("P from 30 December 20:30: %v %v, want %v", got, ok, half)
	}
	late := at(2026, time.December, 31, 12, 0)
	if got, ok := NextPhase(late, +1, plusOne, frame, []VoidMonth{dec}); ok {
		t.Errorf("p past December's last phase, January not held: %v", got)
	}
	got, ok := NextPhase(late, +1, plusOne, frame, []VoidMonth{dec, jan})
	if !ok || got.In(plusOne).Month() != time.January || !got.After(late) {
		t.Errorf("p past December's last phase, January held: %v %v", got, ok)
	}
	if got, ok := NextPhase(at(2026, time.December, 30, 12, 0), +1, plusOne, frame, nil); ok {
		t.Errorf("p with nothing held: %v", got)
	}
	// December not held, January held: that day's Half Moon is not skipped
	if got, ok := NextPhase(at(2026, time.December, 30, 12, 0), +1, plusOne, frame, []VoidMonth{jan}); ok {
		t.Errorf("p with only January held skipped December's Half Moon to %v", got)
	}
	other := frame
	other.Zodiac = recipe.Lahiri
	if got, ok := NextPhase(at(2026, time.December, 30, 12, 0), +1, plusOne, other, []VoidMonth{dec}); ok {
		t.Errorf("p under another zodiac, December held under the tropical: %v", got)
	}
}
