package store

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// leftNow is the clock a write stamps `left:` with when the handle was given
// none (SetClock); a test sets it.
var leftNow = time.Now

// stamped is s as a write commits it: in the writer's generation, left now,
// and with a focus of its own, so a caller changing its tabs afterwards
// changes nothing the handle keeps. Aside is the handle's already (Write puts
// it in).
func stamped(s Session, now func() time.Time) Session {
	s.Version = IndexVersion
	s.Left = now().UTC().Truncate(time.Second)
	s.Focus.Tabs = slices.Clone(s.Focus.Tabs)
	return s
}

// withLeft is s with left as its time.
func withLeft(s Session, left time.Time) Session {
	s.Left = left
	return s
}

// readsBack refuses an index text the next open would refuse whole: one it
// cannot read for its size, or cannot parse. Nothing is committed that cannot
// be opened again.
func readsBack(text []byte) error {
	if len(text) > maxFileRead {
		return fmt.Errorf("the session cannot be written so that it reads back: %d bytes is more than an open reads", len(text))
	}
	if _, err := parseIndex(text); err != nil {
		return fmt.Errorf("the session cannot be written so that it reads back: %w", err)
	}
	return nil
}

// cloneSlots copies slots with their body lists.
func cloneSlots(slots []SessionSlot) []SessionSlot {
	if slots == nil {
		return nil
	}
	out := slices.Clone(slots)
	for i := range out {
		out[i].Bodies = slices.Clone(out[i].Bodies)
	}
	return out
}

// sessionLeft is the `left:` line's time; zero when the line is empty or not
// a time, which the reader's byte check then refuses.
func sessionLeft(text string) time.Time {
	for _, line := range strings.Split(text, "\n") {
		if v, ok := strings.CutPrefix(line, "left: "); ok {
			t, err := time.Parse(time.RFC3339, unquoteScalar(v))
			if err != nil {
				return time.Time{}
			}
			return t.UTC()
		}
	}
	return time.Time{}
}

// sessionFocus is the `focus:` block: its `chart:` and `panel:` lines and every
// `tab:` line in order. A line it does not know is left for the byte check.
func sessionFocus(text string) Focus {
	var f Focus
	in := false
	for _, line := range strings.Split(text, "\n") {
		if key, ok := topLevelKey(line); ok {
			in = key == "focus"
			continue
		}
		if !in {
			continue
		}
		switch {
		case strings.HasPrefix(line, "  chart: "):
			f.Chart = unquoteScalar(strings.TrimPrefix(line, "  chart: "))
		case strings.HasPrefix(line, "  panel: "):
			f.Panel = unquoteScalar(strings.TrimPrefix(line, "  panel: "))
		case strings.HasPrefix(line, "  tab: "):
			f.Tabs = append(f.Tabs, unquoteScalar(strings.TrimPrefix(line, "  tab: ")))
		}
	}
	return f
}
