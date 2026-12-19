package screen

import "github.com/cruiserxyz/sextile/internal/screen/state"

// The run's end is the statechart's End: a quit began (Ending), the session
// is written (Ended), by finishQuit's write or EndOutside's.

// isQuitting says a quit began, or the run ended. A switch leaving is not a
// quit: its answers still land as current (run_switch.go).
func (m Model) isQuitting() bool { return m.st.End() == state.Ending || m.st.End() == state.Ended }

// isEnded says the session is written and nothing changes any more.
func (m Model) isEnded() bool { return m.st.End() == state.Ended }
