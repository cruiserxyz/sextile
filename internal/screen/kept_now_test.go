package screen

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/sitting"
)

// Once a chart file of a comparison with Now cannot be read nothing is cast,
// and the rows cast before go at once: whatever moves Now then, its date
// follows and no row of another moment or place is drawn beside it, not while
// the failure is on its way either. The failure reads nothing of Now, so it is
// said once however often Now moves.
func TestNoRowsStandWhenAChartFileIsUnread(t *testing.T) {
	for _, cursor := range []string{"Anna", "Now"} {
		t.Run(cursor, func(t *testing.T) {
			w, keys, run := pairWorld(t)
			if cursor == "Now" {
				keys("end")
				run("job 0")
			}
			for range 4 { // to the tab of a pair with Now
				if sc := w.m.sit.Scene(); sc.Pair != nil && sc.Pair.Right.Floating {
					break
				}
				keys("]")
				run("job 0")
			}
			if sc := w.m.sit.Scene(); sc.Pair == nil || !sc.Pair.Right.Floating || w.m.drawnFrame() == nil {
				t.Fatal("fixture: no comparison with Now is drawn")
			}
			dated := func(what string) {
				t.Helper()
				s := ansi.Strip(w.m.View())
				zone, err := time.LoadLocation(w.m.sit.Place().TZ)
				if err != nil {
					t.Fatal(err)
				}
				date := w.m.sit.Target().In(zone).Format("Mon Jan _2, 2006")
				if !strings.Contains(s, date) {
					t.Errorf("%s: the Chart panel does not show Now on %s:\n%s", what, date, s)
				}
				if w.m.drawnFrame() != nil {
					t.Errorf("%s: rows are still drawn:\n%s", what, s)
				}
				if body, _ := w.m.bodyAtCursor(); body.Name != "" {
					t.Errorf("%s: Details is still of %s", what, body.Name)
				}
			}
			act := func(does ...sitting.Action) {
				w.m, _ = w.m.apply(door.ActOf(func(a *door.Act) {
					for _, m := range does {
						a.Sitting(m)
					}
				}))
			}
			settled := func(what string) {
				t.Helper()
				dated(what + ", on its way")
				run("job 0")
				dated(what)
				if n := strings.Count(ansi.Strip(w.m.View()), "Couldn't cast"); n < 2 {
					t.Errorf("%s: Bodies and Aspects do not both say the cast failed (%d do)", what, n)
				}
			}
			act(sitting.FileUnreadable{File: sitting.SlotFile(w.m.sit.Scene().Shown[0]), Why: "refused", Sitting: w.m.sit.ID()})
			settled("the file refused")
			asked := w.m.textAsk
			keys("d")
			settled("a day on")
			act(sitting.PlaceChosen{Place: location.PlaceInfo{Name: "Tokyo", Country: "JP", Lat: 35.69, Lon: 139.69, TZ: "Asia/Tokyo"}})
			settled("another city")
			if w.m.textAsk != asked {
				t.Errorf("the failure is asked again when Now moves: %+v, was %+v", w.m.textAsk, asked)
			}
			keys("[")
			settled("another tab")
			keys("d", "]")
			settled("the pair again")
			for _, b := range w.broken {
				t.Error(b)
			}
		})
	}
}
