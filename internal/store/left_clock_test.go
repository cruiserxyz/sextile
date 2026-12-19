package store

import (
	"testing"
	"time"
)

// The store's tests compare written indexes byte for byte, so in this test
// binary, and in the child processes it starts, a write stamps no time.
// TestAWriteStampsTheTimeItLeft is the one place the clock runs.
func init() { leftNow = func() time.Time { return time.Time{} } }

// Every write stamps `left:` with its time, in UTC to the second, and the
// stamp reads back: the sessions list's order rests on it.
func TestAWriteStampsTheTimeItLeft(t *testing.T) {
	at := time.Date(2026, 12, 10, 8, 30, 15, 999, time.FixedZone("CET", 3600))
	old := leftNow
	leftNow = func() time.Time { return at }
	t.Cleanup(func() { leftNow = old })
	sessionSandbox(t)
	h := openOrFatal(t)
	if err := h.Write(fullIndexSession()); err != nil {
		t.Fatal(err)
	}
	if got, want := h.Session().Left, at.UTC().Truncate(time.Second); !got.Equal(want) || got.Location() != time.UTC || got.Nanosecond() != 0 {
		t.Errorf("before a reopen the handle says left %v, want %v in UTC", got, want)
	}
	h.Close()
	h = openOrFatal(t)
	defer h.Close()
	if got, want := h.Session().Left, at.UTC().Truncate(time.Second); !got.Equal(want) || got.Location() != time.UTC {
		t.Errorf("left = %v, want %v in UTC", got, want)
	}
}
