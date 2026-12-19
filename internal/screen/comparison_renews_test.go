package screen

import (
	"fmt"
	"strings"
	"testing"

	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
)

// Every input that recasts a selected chart's column asks the comparison
// again, whichever chart the cursor is on (transfer
// bugs/20261212T000422Z): Anna and Now selected and the comparison drawn, the
// input changes one chart that is not under the cursor, and that chart's
// column is cast again, never kept bright from the cast before it.
func TestAnInputThatRecastsAChartRenewsTheComparison(t *testing.T) {
	annaOf := func(d *driver) (int, store.SessionChart) {
		for i, s := range d.m.sit.Slots().All() {
			if !s.Floating {
				return i, s.Chart
			}
		}
		d.t.Fatal("fixture: Anna is not open")
		return 0, store.SessionChart{}
	}
	target := func(d *driver) sitting.Target {
		i, _ := annaOf(d)
		tg, ok := d.m.sit.TargetAt(i)
		if !ok {
			d.t.Fatal("fixture: no target for Anna")
		}
		return tg
	}
	for _, row := range []struct {
		name    string
		onAnna  bool   // the cursor on Anna; else on Now
		changed string // the column that must be cast again
		act     func(d *driver, a *door.Act)
	}{
		{"Now's city", true, "now", func(_ *driver, a *door.Act) {
			a.Sitting(sitting.PlaceChosen{Place: lisbonPT})
		}},
		{"another chart's file", false, "Anna", func(d *driver, a *door.Act) {
			_, anna := annaOf(d)
			edited := anna
			// A line Astrolog casts with: the same moment, place and name.
			edited.Record = anna.Record + "-s 2.5\n"
			a.Sitting(sitting.ChartReplaced{Was: store.SessionChart{Source: anna.Source}, Chart: edited, Sitting: d.m.sit.ID()})
		}},
		{"another chart's houses", false, "Anna", func(d *driver, a *door.Act) {
			a.Sitting(sitting.HousesChosen{Target: target(d), Houses: recipe.Koch})
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			d, _ := removeScreen(t, annaPlain)
			d.key("up").key(" ").key("down").key(" ")
			if row.onAnna {
				d.key("up")
			}
			d.settle()
			if f := d.m.textFrame; !f.cast.comparing || !bright(d) || len(f.columns) != 2 {
				t.Fatal("fixture: no comparison of Anna and Now drawn")
			}
			was, wasSrc := castFor(d.m.textFrame.columnsFor), columnSources(d.m.textFrame.columns)
			asked := astrologAsked()
			m, _ := d.m.apply(actOf(func(a *door.Act) { row.act(d, a) }))
			d.m = m
			if bright(d) {
				t.Errorf("%s changed: the comparison cast before it is still drawn bright", row.name)
			}
			d.settle()
			if astrologAsked() == asked {
				t.Errorf("%s changed asked Astrolog nothing", row.name)
			}
			now, nowSrc := castFor(d.m.textFrame.columnsFor), columnSources(d.m.textFrame.columns)
			if !bright(d) || now[row.changed] == "" || now[row.changed] == was[row.changed] {
				t.Errorf("%s changed left %s's column as it was cast before", row.name, row.changed)
			}
			if nowSrc[row.changed] == "" || strings.SplitN(nowSrc[row.changed], "\n", 2)[0] == strings.SplitN(wasSrc[row.changed], "\n", 2)[0] {
				t.Errorf("%s changed: %s's column shows what Astrolog answered before\n%s", row.name, row.changed, nowSrc[row.changed])
			}
		})
	}
}

// castFor is what each column of a frame was cast from and in, by the chart
// it shows.
func castFor(cols columnsFor) map[string]string {
	out := map[string]string{}
	for _, c := range cols {
		for _, name := range []string{"Anna", "now"} {
			if strings.Contains(c.label, name) {
				out[name] = fmt.Sprintf("%+v", c)
			}
		}
	}
	return out
}

// columnSources is what each column draws, by the chart it shows: its
// positions and house cusps, and the Astrolog command they came from.
func columnSources(cols []panel.BodyColumn) map[string]string {
	out := map[string]string{}
	for _, c := range cols {
		for _, name := range []string{"Anna", "now"} {
			if strings.Contains(c.Label, name) && len(c.Positions) > 0 {
				out[name] = fmt.Sprintf("%v %v\n%s", c.Positions, c.Cusps, c.Source)
			}
		}
	}
	return out
}
