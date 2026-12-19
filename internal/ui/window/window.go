// Package window is a list's one window state, the line its cursor is drawn
// on (decision 0109), and the arithmetic of a scroll offset. It imports
// nothing from the module: the statechart holds a Window.
package window

// Window is the one window state a list keeps between frames: the line its
// cursor is drawn on, counted from the window's first line (decision 0109).
// A list never keeps its first drawn row: it derives it on every frame from
// the cursor and this line (First), so rows that open, close or arrive above
// or below the cursor leave the cursor where it is drawn and change only the
// rows around it. Only a key that moves the cursor sets the line (At).
//
// Every list counts in the lines it draws: cur is the cursor's drawn line
// and total the lines the list draws, so a list whose rows are not one line
// each (a rule, a gap, rows under others) converts before it asks.
//
// The zero Window has no line yet: the first frame centres the cursor, and
// that centred line holds until a key sets one. A list that starts at its
// top instead takes TopWindow.
type Window struct {
	line    int
	set     bool
	fromTop bool
}

// TopWindow is a Window with no line yet whose list starts at its first
// line: the cursor is drawn on its own line while it fits, else on the last.
func TopWindow() Window { return Window{fromTop: true} }

// First is the first line drawn of total in a window of visible lines with
// the cursor on line cur: the cursor stays on its line, except at the list's
// ends, where the list starts at its first line or ends at its last and the
// cursor is drawn nearer that edge (no blank lines are drawn), and in a
// window too short for the line, where it is drawn on the last line.
func (w Window) First(cur, total, visible int) int {
	if visible <= 0 || total <= 0 {
		return 0
	}
	line := visible / 2
	if w.fromTop {
		line = min(cur, visible-1)
	}
	if w.set {
		line = min(w.line, visible-1)
	}
	return ClampOffset(cur-max(line, 0), total, visible)
}

// At is the window with the cursor on line cur and the window starting at
// first: what a key that moved the cursor, or the window, leaves.
func (w Window) At(cur, first int) Window {
	return Window{line: cur - first, set: true, fromTop: w.fromTop}
}

// Placed says a key has set the line.
func (w Window) Placed() bool { return w.set }

// ClampOffset holds a scroll offset inside [0, Total-Visible]. Content that
// fits pins the offset at 0.
func ClampOffset(offset, total, visible int) int {
	if offset < 0 {
		return 0
	}
	limit := total - visible
	if limit < 0 {
		limit = 0
	}
	if offset > limit {
		return limit
	}
	return offset
}
