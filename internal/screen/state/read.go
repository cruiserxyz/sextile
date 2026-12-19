package state

import (
	"maps"
	"slices"
)

// The statechart is read through these methods alone. Each returns a copy:
// a map or slice it hands out is the caller's own, so nothing outside Step
// can change the state through what it read. The regions' own fields stay
// exported, since they are reached only through such copies.

// Start is where the start stands.
func (s State) Start() Start { return s.start }

// Bare is why the ready screen has no charts, "" when it has them or is not
// ready: a panel with no chart says it instead of a waiting mark.
func (s State) Bare() string {
	if s.start != Ready {
		return ""
	}
	return s.bare
}

// Refusal is why the start cannot be made, "" unless it was refused.
func (s State) Refusal() string { return s.refusal }

// End is where the run's end stands.
func (s State) End() End { return s.end }

// SwitchTo is the session a switch leaves for, while Leaving and once the
// switch ended the run; "" otherwise.
func (s State) SwitchTo() string { return s.switchTo }

// Popups is the popup stack, the top last.
func (s State) Popups() []Popup { return slices.Clone(s.popups) }

// Leader is the comma menu's region.
func (s State) Leader() Leader {
	l := s.leader
	l.Seq = slices.Clone(l.Seq)
	return l
}

// Mode is the input mode.
func (s State) Mode() Mode { return s.mode }

// Wheel is the wheel region.
func (s State) Wheel() Wheel { return s.wheel }

// Line is the surface whose line has the keys while Mode is Typing.
func (s State) Line() Surface { return s.line }

// Back is the mode the console gives the keys back to.
func (s State) Back() Mode { return s.back }

// Notice is the key bar's notice region.
func (s State) Notice() Notice { return s.notice }

// Focus is the focused panel and Details' region.
func (s State) Focus() Focus {
	f := s.focus
	f.Details.Tab = maps.Clone(f.Details.Tab)
	return f
}

// Surfaces is every surface's state.
func (s State) Surfaces() map[Surface]SurfaceState {
	if s.surfaces == nil {
		return nil
	}
	out := make(map[Surface]SurfaceState, len(s.surfaces))
	for id, sf := range s.surfaces {
		out[id] = sf.clone()
	}
	return out
}

// Shows says which surface a panel shows its rows from.
func (s State) Shows() map[Panel]Surface { return maps.Clone(s.shows) }

// clone is a surface's state with its own anchors and remembered rows.
func (sf SurfaceState) clone() SurfaceState {
	sf.Anchors = slices.Clone(sf.Anchors)
	sf.Cursor.Remembered = maps.Clone(sf.Cursor.Remembered)
	return sf
}
