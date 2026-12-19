package state

import (
	"reflect"
	"testing"

	"github.com/cruiserxyz/sextile/internal/ui/window"
)

// The Log mode gives the Log the keys beside the panel ring: the focused
// panel stays, so Details and the wheel never notice the Log being read; a
// popup or a typed line takes the keys from it, and it is never entered under
// a popup.
func TestTheLogModeHoldsTheKeysBesideTheRing(t *testing.T) {
	s := steps(New(nil, nil), StartDone{OK: true}, FocusTo{Panel: PanelBodies})
	in := steps(s, SetMode{Mode: Log, Line: "text"})
	if in.Mode() != Log || in.Line() != "" {
		t.Fatalf("entering the Log: mode %v, line %q", in.Mode(), in.Line())
	}
	if !reflect.DeepEqual(in.Focus(), s.Focus()) {
		t.Errorf("entering the Log moved the focus: %+v, was %+v", in.Focus(), s.Focus())
	}
	if out := steps(in, SetMode{Mode: Normal}); !reflect.DeepEqual(out.Focus(), s.Focus()) || out.Mode() != Normal {
		t.Errorf("leaving the Log: mode %v, focus %+v, was %+v", out.Mode(), out.Focus(), s.Focus())
	}
	if p := steps(in, Open{Kind: "p"}); p.Mode() != Normal {
		t.Errorf("a popup over the Log leaves the mode %v", p.Mode())
	}
	if typed := steps(in, SetMode{Mode: Typing, Line: "text"}); typed.Mode() != Typing {
		t.Errorf("a typed line over the Log leaves the mode %v", typed.Mode())
	}
	if under := steps(s, Open{Kind: "p"}, SetMode{Mode: Log}); under.Mode() == Log {
		t.Error("the Log took the keys under a popup")
	}
}

// The Log's line is a window, set only by LogLine (0109).
func TestTheLogLineIsAWindow(t *testing.T) {
	w := window.TopWindow().At(3, 1)
	s := steps(New(nil, nil), LogLine{Win: w})
	if s.Focus().Log != w {
		t.Errorf("the Log's line is %+v, want %+v", s.Focus().Log, w)
	}
}

// The console takes the keys from the Log or the main screen, never under a
// popup, and gives them back where they were: to the Log only when the Log
// had them.
func TestTheConsoleGivesTheKeysBackWhereTheyWere(t *testing.T) {
	s := steps(New(nil, nil), StartDone{OK: true}, FocusTo{Panel: PanelBodies})
	for _, c := range []struct {
		name string
		from []Event
		back Mode
	}{
		{"from the main screen", nil, Normal},
		{"from the Log", []Event{SetMode{Mode: Log}}, Log},
		{"from the Log, opened twice", []Event{SetMode{Mode: Log}, SetMode{Mode: Console}}, Log},
	} {
		in := steps(s, append(c.from, SetMode{Mode: Console, Line: "text"})...)
		if in.Mode() != Console || in.Line() != "" || !reflect.DeepEqual(in.Focus(), s.Focus()) {
			t.Fatalf("%s: mode %v, line %q, focus %+v", c.name, in.Mode(), in.Line(), in.Focus())
		}
		if out := steps(in, LeaveConsole{}); out.Mode() != c.back {
			t.Errorf("%s: leaving the console gave the keys to mode %v, want %v", c.name, out.Mode(), c.back)
		}
		if p := steps(in, Open{Kind: "p"}); p.Mode() != Normal {
			t.Errorf("%s: a popup over the console leaves the mode %v", c.name, p.Mode())
		}
	}
	if under := steps(s, Open{Kind: "p"}, SetMode{Mode: Console}); under.Mode() == Console {
		t.Error("the console took the keys under a popup")
	}
	if again := steps(s, SetMode{Mode: Log}, SetMode{Mode: Console}, SetMode{Mode: Normal}, SetMode{Mode: Console}, LeaveConsole{}); again.Mode() != Normal {
		t.Errorf("a console opened from the main screen after one from the Log gave the keys to %v", again.Mode())
	}
}

// The console covers Details while it holds the keys, and only then.
func TestTheConsoleCoversDetailsWhileOpen(t *testing.T) {
	s := steps(New(nil, nil), StartDone{OK: true})
	if Covered(s) || Covered(steps(s, SetMode{Mode: Log})) {
		t.Error("Details is covered with no console open")
	}
	open := steps(s, SetMode{Mode: Console})
	if !Covered(open) || Covered(steps(open, LeaveConsole{})) || Covered(steps(open, Open{Kind: "p"})) {
		t.Errorf("covered while open %v, after leaving %v, under a popup %v; want true, false, false",
			Covered(open), Covered(steps(open, LeaveConsole{})), Covered(steps(open, Open{Kind: "p"})))
	}
}
