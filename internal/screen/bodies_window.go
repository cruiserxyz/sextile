package screen

import (
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/ui/window"
)

// Bodies' window (decision 0109): the line its cursor is drawn on and the
// first column a comparing Bodies shows are the statechart's, the text
// surface's Line and Columns.

// bodiesLine is the line the Bodies cursor is drawn on.
func (m Model) bodiesLine() window.Window { return m.st.Surfaces()[surfaceText].Cursor.Win }

// setBodiesLine sets the line the Bodies cursor is drawn on.
func (m Model) setBodiesLine(w window.Window) Model {
	m.st, _ = state.Step(m.st, state.Line{Surface: surfaceText, Win: w})
	return m
}

// bodiesFirstColumn is the first column a comparing Bodies shows.
func (m Model) bodiesFirstColumn() int { return m.st.Surfaces()[surfaceText].Cursor.Col }

// setBodiesFirstColumn sets the first column a comparing Bodies shows.
func (m Model) setBodiesFirstColumn(c int) Model {
	m.st, _ = state.Step(m.st, state.Columns{Surface: surfaceText, Col: c})
	return m
}
