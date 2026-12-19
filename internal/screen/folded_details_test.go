package screen

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/features/timeline"
	"github.com/cruiserxyz/sextile/internal/store"
)

// Decision 0122 for Details: a tab is asked only while Details is on screen
// in the layout the input leads to. Selecting Now beside one open chart makes
// Bodies show two charts, and at 132 columns two charts leave Details no room
// beside them: it folds once their picture lands. Until then the screen draws
// Details beside the one chart it draws.

// timelineCounts is how often the Timeline's searches ran: its own, the Moon
// list's, and the natal searches the requests carried.
type timelineCounts struct {
	mu                sync.Mutex
	sky, moon, natals int
}

func (c *timelineCounts) get() (sky, moon, natals int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sky, c.moon, c.natals
}

// timelineBeside is a 132x40 screen with Anna open and selected, the cursor
// on Now and Details showing the Timeline beside the panels, its searches
// counted and answered with no rows.
func timelineBeside(t *testing.T) (*driver, *timelineCounts) {
	t.Helper()
	c := &timelineCounts{}
	search := func(_ context.Context, req question.TimelineRequest) (question.TimelineResult, error) {
		c.mu.Lock()
		defer c.mu.Unlock()
		if req.Moon {
			c.moon++
		} else {
			c.sky++
		}
		c.natals += len(req.Natals)
		return question.TimelineResult{}, nil
	}
	sessionSandbox(t)
	h := open(t)
	s := h.Session()
	pool(t, annaSelected.file, annaSelected.text)
	s.Slots = append(s.Slots, store.SessionSlot{Chart: copyIn(t, h, annaSelected.file), Usable: true, Selected: true})
	writeSession(t, h, s)
	tl := timeline.Feature(timeline.Config{Search: search})
	m := New(Options{Session: open(t), Now: func() time.Time { return restoreNow }, Unlisted: []door.Feature{tl}, Reports: fromText(fakeReport), NoLane: true})
	m.width, m.height = 132, 40
	d := &driver{t: t, m: m}
	_, aspects := registries()
	for _, msg := range []tea.Msg{probedMsg{}, ephemerisMsg{}, prefsMsg{candidate: &berlinCity},
		atlasMsg{index: []location.Indexed{}}, objectsMsg{rows: restoreRegistry()}, aspectsMsg{rows: aspects}} {
		d.send(msg)
	}
	d.settle()
	d.key("2")
	for range 3 {
		d.key("down")
	}
	if !d.m.detailsShown() || d.m.detailsSurface() != timeline.Surface || d.m.sit.Scene().Comparing {
		t.Fatalf("fixture: Details shown %v with %v, comparing %v; want the Timeline beside one chart", d.m.detailsShown(), d.m.detailsSurface(), d.m.sit.Scene().Comparing)
	}
	if sky, moon, _ := c.get(); sky != 1 || moon != 1 {
		t.Fatalf("fixture: the Timeline was searched %d times and the Moon list %d; want once each", sky, moon)
	}
	return d, c
}

// Selecting Now folds Details once the comparison lands: the Timeline is not
// searched again, and Details stays drawn until the picture lands.
func TestASelectionThatFoldsDetailsAsksNoTimeline(t *testing.T) {
	d, c := timelineBeside(t)
	d.send(keyMsg(" "))
	if !d.m.detailsShown() || !strings.Contains(ansi.Strip(d.m.View()), "╭─[0] ") {
		t.Error("Details left the screen before the comparison's picture landed")
	}
	if stale := d.m.staleBright(); len(stale) > 0 {
		t.Errorf("before the picture landed, %v drawn bright with the answer to a question no longer asked", stale)
	}
	d.settle()
	if !d.m.sit.Scene().Comparing || d.m.detailsShown() {
		t.Fatalf("fixture: comparing %v, Details shown %v; want a comparison with Details folded", d.m.sit.Scene().Comparing, d.m.detailsShown())
	}
	if sky, moon, natals := c.get(); sky != 1 || moon != 1 || natals != 0 {
		t.Errorf("%s: selecting Now folded Details and searched the Timeline %d times, the Moon list %d, %d natal searches; want 1, 1 and 0 (the start's)", "details-off-screen", sky, moon, natals)
	}
}

// Opening Details then asks the Timeline once, for the comparison.
func TestOpeningFoldedDetailsAsksTheTimelineOnce(t *testing.T) {
	d, c := timelineBeside(t)
	d.key(" ")
	sky0, moon0, natals0 := c.get()
	d.key("enter")
	if !d.m.detailsShown() || d.m.detailsSurface() != timeline.Surface {
		t.Fatalf("fixture: Details shown %v with %v; want the Timeline", d.m.detailsShown(), d.m.detailsSurface())
	}
	sky, moon, natals := c.get()
	if sky-sky0 != 1 || moon-moon0 != 1 || natals-natals0 != 2 {
		t.Errorf("opening Details searched the Timeline %d times, the Moon list %d, with %d natal searches; want 1, 1 and 2 (once, Anna in each)", sky-sky0, moon-moon0, natals-natals0)
	}
}
