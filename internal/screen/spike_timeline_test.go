package screen

import (
	"context"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/ask"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/features/timeline"
	"github.com/cruiserxyz/sextile/internal/screen/state"
)

// The Timeline spike through the doors (step 0b, "Save and the Timeline"):
// Enter's jump goes through the sitting's named action; a time step and Enter
// in one batch act on the newer moment; an older list never replaces a newer.
// The list is asked by the month Now is wanted in, so the steps here are month
// steps and the jump goes to a row of the next month.

// dayList is a recorded list around moment: an event two hours before, then
// two in the next month, a month and one and five hours after.
func dayList(moment time.Time) []question.TimelineRow {
	return []question.TimelineRow{
		{Instant: moment.Add(-2 * time.Hour), Line: "Moon Sex Venus"},
		{Instant: moment.AddDate(0, 1, 0).Add(time.Hour), Line: "Sun Tri Jupiter"},
		{Instant: moment.AddDate(0, 1, 0).Add(5 * time.Hour), Line: "Moon Squ Mars"},
	}
}

// timelineScreen is a started screen, Details attached on the Timeline, its
// first list asked; release, when not nil, holds each search until it gets a
// value.
func timelineScreen(t *testing.T, release chan struct{}) (Model, tea.Cmd) {
	t.Helper()
	search := func(ctx context.Context, moment time.Time, place location.PlaceInfo, _ question.Lens) ([]question.TimelineRow, error) {
		if release != nil {
			<-release
		}
		return dayList(moment), nil
	}
	m := New(Options{Unlisted: []door.Feature{timeline.Feature(timeline.Config{Search: listSearch(search)})}})
	m.width, m.height = 132, 40
	m.st, _ = state.Step(m.st, state.StartDone{OK: true})
	m = setUp(t, m).attachDetails() // the Chart's floating chart: Details opens on the Timeline
	m = m.reask()
	return m.keepListening()
}

func timelineRows(m Model) []question.TimelineRow {
	rows, _ := door.Answer[timeline.Rows](m.facts(), timeline.Surface)
	var out []question.TimelineRow
	for i := range rows.Len() {
		out = append(out, rows.At(i))
	}
	return out
}

// drain closes the engine and delivers every answer still to come.
func drain(t *testing.T, m Model) Model {
	t.Helper()
	m.eng.Close()
	for {
		msg := nextAnswer(m.eng)()
		if _, end := msg.(engineEndMsg); end {
			return m
		}
		m = deliver(t, m, msg)
	}
}

func TestTimelineEnterJumpsThroughTheSitting(t *testing.T) {
	m, reader := timelineScreen(t, nil)
	start := m.sit.Target()
	m = deliver(t, m, reader())
	if !state.Interactive(m.st, timeline.Surface) || len(timelineRows(m)) != 3 {
		t.Fatalf("the list did not land: %+v", m.st.Surfaces()[timeline.Surface])
	}
	row, _ := m.facts().Cursor(timeline.Surface)
	m, _ = keysIn(t, m, "down", "enter")
	want := dayList(start)[row+1].Instant.Add(59 * time.Second) // the last second of its minute (7b)
	if !m.sit.Target().Equal(want) {
		t.Fatalf("Enter on row %d moved Now to %v, not %v", row+1, m.sit.Target(), want)
	}
	if c := m.st.Surfaces()[timeline.Surface].Content; c.Kind != state.Waiting {
		t.Fatalf("after the jump the list does not wait for the new moment: %+v", c)
	}
}

// Enter on a row moves Now as a step does and ends the report's `/` query
// (old setFloatingTarget, clearDetailsFilters).
func TestTimelineEnterEndsTheReportQuery(t *testing.T) {
	m, reader := timelineScreen(t, nil)
	m = deliver(t, m, reader())
	m = m.withReportSearch(detailsSearch{query: "Sun"})
	start := m.sit.Target()
	m, _ = keysIn(t, m, "down", "enter")
	if m.sit.Target().Equal(start) {
		t.Fatal("fixture: Enter did not jump")
	}
	if m.reportSearch() != (detailsSearch{}) {
		t.Errorf("Enter on a Timeline row kept the report's query %+v", m.reportSearch())
	}
}

// A time step and Enter in one batch: the step makes the list wait at once,
// so Enter finds it dimmed and goes nowhere; Now is the stepped moment, never
// a row of the older list.
func TestTimelineStaleEnterGoesNowhere(t *testing.T) {
	m, reader := timelineScreen(t, nil)
	start := m.sit.Target()
	m = deliver(t, m, reader())
	m, _ = keysIn(t, m, "down", "o", "enter")
	if want := start.AddDate(0, 1, 0); !m.sit.Target().Equal(want) {
		t.Fatalf("Now is %v after a month step and a stale Enter, not %v", m.sit.Target(), want)
	}
}

// An older list's late answer never replaces a newer one: the engine drops
// it when it ends after the newer want, and the statechart drops it when it
// was queued before.
func TestTimelineOlderListNeverReplacesNewer(t *testing.T) {
	for _, queued := range []bool{false, true} {
		t.Run(map[bool]string{false: "still running", true: "already queued"}[queued], func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				release := make(chan struct{}, 2)
				m, reader := timelineScreen(t, release)
				start := m.sit.Target()
				var old tea.Msg
				if queued {
					release <- struct{}{}
					old = reader()
				}
				m, _ = keysIn(t, m, "o")
				if queued {
					next, cmd := m.Update(old)
					m = next.(Model)
					if cmd == nil {
						t.Fatal("no reader after the older answer")
					}
					if len(timelineRows(m)) != 0 {
						t.Fatalf("the older list landed: %+v", timelineRows(m))
					}
					reader = cmd
				}
				release <- struct{}{}
				if !queued {
					release <- struct{}{}
				}
				m = deliver(t, m, reader())
				synctest.Wait() // every run has ended: nothing later is cut off by the close
				m.readers = 0
				m = drain(t, m) // every later answer, the older one included, comes in
				rows := timelineRows(m)
				if len(rows) != 3 || !rows[0].Instant.Equal(dayList(start.AddDate(0, 1, 0))[0].Instant) {
					t.Fatalf("the list shown is not the newer moment's: %+v", rows)
				}
			})
		})
	}
}

// probeTab is a tab, on the Aspects panel, whose landing says a line, points its cursor at row 0
// before it lands, then lands one row.
func probeTab(gate chan struct{}) door.Feature {
	return door.Feature{Name: "probe", Tab: &door.Tab{Surface: "probe", Panel: state.PanelAspects, Policy: ask.Hard,
		Ask: func(f door.Facts) (door.SurfaceAsk, bool) {
			id := f.Sitting().ID()
			return door.SurfaceAsk{Key: f.Sitting().Moment().UnixNano(), Run: func(context.Context) func(*door.Act) {
				if gate != nil {
					<-gate
				}
				return func(a *door.Act) {
					a.Say(door.GroupSextile, fmt.Sprintf("probe landed for %d", id))
					a.Point("probe", 0, "one")
					a.Land([]string{"one", "two"}, 1, "value")
				}
			}}, f.Sitting().HasCharts()
		}}}
}

// A landing the statechart rejects applies none of its verbs: one delivered
// twice applies them once, and one asked under a sitting since replaced, by
// one asking the same question, none.
func TestARejectedLandingDoesNothing(t *testing.T) {
	m := New(Options{Unlisted: []door.Feature{probeTab(nil)}})
	m = setUp(t, m)
	m, reader := m.keepListening()
	msg := reader()
	m = deliver(t, m, msg)
	m = deliver(t, m, msg)
	if n := said(m, "probe landed"); n != 1 {
		t.Fatalf("a landing delivered twice said %d times", n)
	}

	for _, queued := range []bool{true, false} {
		synctest.Test(t, func(t *testing.T) {
			gate := make(chan struct{})
			m := New(Options{Unlisted: []door.Feature{probeTab(gate)}})
			m = setUp(t, m)
			old := fmt.Sprintf("probe landed for %d", m.sit.ID())
			m, reader := m.keepListening()
			var msg tea.Msg
			if queued {
				close(gate)
				msg = reader()
			}
			m = setUp(t, m) // the same question, another sitting
			if queued {
				m = deliver(t, m, msg)
			} else {
				close(gate)
			}
			synctest.Wait()
			m.readers = 0
			m = drain(t, m)
			if said(m, old) != 0 {
				t.Errorf("queued %v: an answer asked under the replaced sitting landed: %q", queued, m.Reports())
			}
		})
	}
}

// A landing's verbs apply in order: a Point before its Land finds the
// surface still waiting and does nothing.
func TestALandingIsAppliedInOrder(t *testing.T) {
	m := New(Options{Unlisted: []door.Feature{probeTab(nil)}})
	m.st, _ = state.Step(m.st, state.StartDone{OK: true})
	m = setUp(t, m)
	m, reader := m.keepListening()
	m = deliver(t, m, reader())
	if v, _ := door.Answer[string](m.facts(), "probe"); v != "value" || m.st.Surfaces()["probe"].Content.Kind != state.Landed {
		t.Fatalf("the Land did not land: %q, %+v", v, m.st.Surfaces()["probe"].Content)
	}
	if c := m.st.Surfaces()["probe"].Cursor; c.Kind == state.Placed {
		t.Fatalf("a Point before the Land moved the cursor: %+v", c)
	}
}

// listSearch is a test's row list as the Timeline's searches: the Timeline
// asks it, the Moon list gets no rows.
func listSearch(rows func(ctx context.Context, moment time.Time, place location.PlaceInfo, lens question.Lens) ([]question.TimelineRow, error)) func(context.Context, question.TimelineRequest) (question.TimelineResult, error) {
	return func(ctx context.Context, req question.TimelineRequest) (question.TimelineResult, error) {
		if req.Moon {
			return question.TimelineResult{}, nil
		}
		got, err := rows(ctx, req.When, req.Place, req.Lens)
		return question.TimelineResult{Rows: got}, err
	}
}
