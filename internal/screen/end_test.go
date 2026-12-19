package screen

import (
	"context"
	"slices"
	"testing"

	"github.com/cruiserxyz/sextile/internal/screen/features/choosers"
)

// tickAnAspect ticks one aspect in the Aspects chooser and closes it: the
// sitting holds it and the disk does not, until the session is written.
func tickAnAspect(t *testing.T) (*driver, string, []string) {
	t.Helper()
	d, dir := choosersScreen(t)
	_, before := onDisk(t, dir)
	d.opens("comma", choosers.KindAspects)
	for range choosers.FamilyRows() {
		d.press(down)
	}
	d.press(space, enter)
	ticked := d.m.sit.Lens().Aspects
	if _, text := onDisk(t, dir); text != before || !ticked.Explicit {
		t.Fatalf("written before the end, or nothing ticked (%+v):\n%s", ticked, text)
	}
	return d, dir, aspectNamesOf(ticked)
}

// A kill or a closed terminal ends the sitting as ctrl+c does: the session
// the screen holds is on disk once the program has ended.
func TestAnEndFromOutsideWritesTheSession(t *testing.T) {
	d, dir, want := tickAnAspect(t)
	d.quitBy(EndMsg{})
	if s, text := onDisk(t, dir); !slices.Equal(s.Aspects, want) || len(s.Slots) != 1 || s.Slots[0].Chart.Name == "" {
		t.Fatalf("the end wrote aspects %q and %d charts, want %q and the one chart:\n%s", s.Aspects, len(s.Slots), want, text)
	}
}

// EndMsg's command is the quit's: run, it closes the engine and answers that
// it has, so the loop goes on to the write with no reader out.
func TestEndMsgsCommandClosesTheEngine(t *testing.T) {
	d, _, _ := tickAnAspect(t)
	_, cmd := d.m.update(EndMsg{})
	if cmd == nil {
		t.Fatal("EndMsg gave no command")
	}
	if msg := cmd(); msg != (engineClosedMsg{}) {
		t.Fatalf("EndMsg's command answered %T, want engineClosedMsg", msg)
	}
	if _, ok := d.m.eng.Next(context.Background()); ok {
		t.Fatal("the engine still answers after EndMsg's command")
	}
	d.m.opt.Session.Close()
}

// A key still queued when the session has been written at the end changes
// nothing: what is on disk stays what the screen holds.
func TestAKeyAfterTheEndChangesNothing(t *testing.T) {
	d, _, _ := tickAnAspect(t)
	d.quitBy(EndMsg{})
	before := d.m.sit.Lens().Aspects
	for _, k := range []string{",", "a"} {
		next, cmd := d.m.Update(keyMsg(k))
		d.m = next.(Model)
		if cmd != nil {
			t.Fatalf("the key %q after the end asked for work", k)
		}
	}
	if len(d.m.popups) != 0 || !slices.Equal(d.m.sit.Lens().Aspects.Selected(), before.Selected()) {
		t.Fatalf("keys after the end reached the screen: popups %d", len(d.m.popups))
	}
}

// A program whose loop ended before any quit (the terminal gone under it)
// still writes the session it held, once; after a quit has written, the end
// outside writes nothing more.
func TestALoopEndedBeforeTheQuitStillWritesTheSession(t *testing.T) {
	t.Run("no quit", func(t *testing.T) {
		d, dir, want := tickAnAspect(t)
		m := d.m.EndOutside().(Model)
		if s, text := onDisk(t, dir); !slices.Equal(s.Aspects, want) || m.WriteErr() != nil {
			t.Fatalf("the end outside wrote aspects %q (error %v), want %q:\n%s", s.Aspects, m.WriteErr(), want, text)
		}
		m.opt.Session.Close()
		// the model it returned knows it has written: a closed handle is not written again
		if m = m.EndOutside().(Model); m.WriteErr() != nil {
			t.Fatalf("a second end outside wrote again: %v", m.WriteErr())
		}
	})
	t.Run("after the quit", func(t *testing.T) {
		d, dir, _ := tickAnAspect(t)
		m := d.quit()
		_, written := onDisk(t, dir)
		if m = m.EndOutside().(Model); m.WriteErr() != nil {
			t.Fatalf("the end outside after the quit wrote again: %v", m.WriteErr())
		}
		if _, text := onDisk(t, dir); text != written {
			t.Fatalf("the index changed after the quit:\n%s\nwas\n%s", text, written)
		}
	})
}
