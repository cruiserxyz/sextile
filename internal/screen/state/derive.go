package state

import "slices"

// Everything here is computed from the regions; nothing is stored.

// Anchor is one rule for where a cursor lands (decision 0036).
type Anchor int

const (
	// AnchorPressed: the item Enter jumped to, while the content was cast at
	// the moment jumped to.
	AnchorPressed Anchor = iota
	// AnchorNow: the first row at or after the floating moment, while the
	// cursor follows the moment.
	AnchorNow
	// AnchorSame: the same item, by identity.
	AnchorSame
	// AnchorRemembered: the row last had for this chart, when the chart
	// changed.
	AnchorRemembered
	// AnchorClamped: the same row number, kept within the content.
	AnchorClamped
)

// land places the cursor of a surface whose content lands with answer e, by
// the surface's anchor order; the first anchor that finds a row wins.
func land(sf SurfaceState, e Answer) Cursor {
	c := sf.Cursor
	row := -1
	for _, a := range sf.Anchors {
		switch a {
		case AnchorPressed:
			if c.Kind == Pressed && e.Moment == c.Moment {
				row = slices.Index(e.Items, c.Item)
			}
		case AnchorNow:
			if (c.Kind == Following || c.Kind == Unplaced) && e.NowRow >= 0 && e.NowRow < len(e.Items) {
				row = e.NowRow
			}
		case AnchorSame:
			if c.Kind != Unplaced || c.Item != "" {
				row = slices.Index(e.Items, c.Item)
			}
		case AnchorRemembered:
			if e.Chart != sf.Chart {
				if r, ok := c.Remembered[e.Chart]; ok {
					row = min(r, len(e.Items)-1)
				}
			}
		case AnchorClamped:
			row = max(0, min(c.Row, len(e.Items)-1))
		}
		if row >= 0 {
			break
		}
	}
	if len(e.Items) == 0 {
		row = 0
	}
	if row < 0 {
		row = 0
	}
	c.Row = row
	c.Item = ""
	if row < len(e.Items) {
		c.Item = e.Items[row]
	}
	if c.Remembered == nil {
		c.Remembered = map[string]int{}
	}
	if sf.Chart != "" && sf.Chart != e.Chart {
		// leaving a chart keeps its row as the cursor last had it
		c.Remembered[sf.Chart] = sf.Cursor.Row
	}
	return c
}

// Interactive is the one predicate drawing, routing and the bar read
// (decision 0035): a surface shows its cursor and takes its own commands only
// when its content has landed for its current want and no key still held has
// changed it.
func Interactive(s State, id Surface) bool {
	sf, ok := s.surfaces[id]
	if !ok || s.start != Ready || sf.Content.Kind != Landed || sf.Unasked {
		return false
	}
	return !(s.repeat.Held && s.repeat.Changed[id])
}

// Covered says the console stands over Details: no surface Details shows is
// on screen, so none asks (decision 0122).
func Covered(s State) bool { return s.mode == Console }

// Look is how a surface is drawn.
type Look int

const (
	LookBlank  Look = iota // nothing to draw yet
	LookBright             // its content, its cursor shown
	LookDimmed             // its content (or an older frame), dimmed, "…", no cursor
	LookError              // its error frame, bright, no cursor
)

// LookOf is how a surface is drawn.
func LookOf(s State, id Surface) Look {
	sf, ok := s.surfaces[id]
	if !ok {
		return LookBlank
	}
	switch sf.Content.Kind {
	case Empty:
		return LookBlank
	case Waiting:
		return LookDimmed
	case Failed:
		return LookError
	case Landed:
		if Interactive(s, id) {
			return LookBright
		}
		return LookDimmed
	}
	return LookBlank
}

// WheelPublishes says a picture of the wheel surface may be published now:
// the wheel follows the cursor and Sextile is running. The screen asks it
// as it takes the bytes to publish.
func WheelPublishes(s State) bool {
	return following(s) && s.end == Running
}

// FailedKeeps says a surface whose want failed keeps its older content,
// dimmed: the want was of what that content is of. A failure of another chart
// or another pair keeps none, so no rows are drawn under another's name.
func FailedKeeps(s State, id Surface) bool {
	sf, ok := s.surfaces[id]
	return ok && sf.Content.Kind == Failed && sf.Drawn != "" && sf.Drawn == sf.Content.For
}

// Class is what kind of input the screen says an input is.
type Class int

const (
	// ClassGlobal: quit, focus, help, preferences, opening a popup, and every
	// command that changes an astrological parameter (time, location,
	// bodies, zodiac, houses).
	ClassGlobal Class = iota
	// ClassContent: acts on the focused panel's rows: the cursor, scrolling,
	// paging, Enter, the filter, Space, the wheel or a click on a row, any
	// command aiming at a row.
	ClassContent
)

// Target is where the router sends an input.
type Target struct {
	Kind    TargetKind
	Surface Surface // TargetSurface
	Panel   Panel   // TargetPanel
}

// TargetKind is a kind of target.
type TargetKind int

const (
	TargetNone TargetKind = iota
	TargetPopup
	TargetGlobal
	TargetSurface
	// TargetPanel: the focused panel, which shows no surface.
	TargetPanel
)

// Route is the only router, for keys, the wheel and clicks alike: the popup
// on top takes everything; then a global command; then the focused panel's surface, only when it is
// interactive, or the focused panel itself when it shows none. An input with
// nowhere to go goes nowhere.
func Route(s State, c Class) Target {
	if len(s.popups) > 0 {
		return Target{Kind: TargetPopup}
	}
	switch c {
	case ClassGlobal:
		return Target{Kind: TargetGlobal}
	case ClassContent:
		p := s.contentPanel()
		id, ok := s.shows[p]
		if !ok {
			return Target{Kind: TargetPanel, Panel: p}
		}
		if Interactive(s, id) {
			return Target{Kind: TargetSurface, Surface: id}
		}
	}
	return Target{Kind: TargetNone}
}

// contentPanel is the panel whose rows take content input: attached Details,
// else the focused panel.
func (s State) contentPanel() Panel {
	if s.focus.Details.Attached {
		return PanelDetails
	}
	return s.focus.Panel
}

// BarItem is one entry the key bar may name.
type BarItem struct {
	Name  string
	Class Class
}

// Bar is the bar shown: the advertised entries (decision 0032: the old
// screen's whole bar), less the content entries while the focused panel's
// surface is not interactive (decision 0035). The order is kept.
func Bar(s State, advertised []BarItem) []BarItem {
	id, shows := s.shows[s.contentPanel()]
	live := !shows || Interactive(s, id)
	var out []BarItem
	for _, b := range advertised {
		if b.Class == ClassContent && !live {
			continue
		}
		out = append(out, b)
	}
	return out
}

// Settled says the view is finished (decision 0046): the start is over, no
// surface waits for an answer and no key is held. It is what a recorder or a
// key player waits for; a frame drawn while it is false is an in-between frame.
func Settled(s State) bool {
	if s.start == Joining || s.repeat.Held {
		return false
	}
	for _, sf := range s.surfaces {
		if sf.Content.Kind == Waiting {
			return false
		}
	}
	return true
}
