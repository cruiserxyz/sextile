package screen

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/astrologstyle"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// TestAPairCastsEveryChartInItsZodiac holds that in an "X in Y" view every
// degree is in Y's zodiac, whatever zodiac X's own file names: each column
// (Bob's, Now's, Anna's own), the cursor chart's bodies placed in the base's
// houses with their signs' colours, and the zodiac the drawn cells are
// recorded in. The oracle is each chart's Sun on the own tab, cast in its own
// zodiac: in the pair it must move by the ayanamsa (about 23.6° for 1985,
// 24.2° for Now), the way it turns, or not at all when it is already in Y's.
func TestAPairCastsEveryChartInItsZodiac(t *testing.T) {
	for _, tc := range []struct {
		name      string
		anna, bob string
		shift     float64 // Bob's Sun in the pair, less his Sun on his own tab
		nowShift  float64 // the same for Now, tropical on its own tab
	}{
		{"a tropical file in a Lahiri pair", "=s Lahiri\n", "_s\n", -23.6, -24.2},
		{"a Lahiri file in a tropical pair", "_s\n", "=s Lahiri\n", +23.6, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := framedScreen(t, true, []openChart{
				{file: "anna.as", text: annaPool + tc.anna, selected: true},
				{file: "bob.as", text: bobPool + tc.bob, selected: true},
			}, func(int, *store.FrameRecord) {})
			d.key("up").key("up").key("down").key("down").settle()
			own := sunOfColumn(t, d, "Bob")
			ownNow, ownAnna := sunOfColumn(t, d, "now"), sunOfColumn(t, d, "Anna")
			d.key("up").settle() // on Bob, his own tab: his Sun's own colour
			if c := d.m.sit.Scene().Cursor; c == nil || c.Chart.Name != "Bob" {
				t.Fatalf("the cursor is not on Bob: %+v", c)
			}
			ownStyle := sunRow(t, bodiesBag(*d.m.textFrame, bodiesMarks{}, 0, 0, 132, 40, true, d.m.style()))
			d.key("down").settle()
			d.key("]").key("up").settle()
			sc := d.m.sit.Scene()
			if sc.Pair == nil || sc.Pair.Right.Chart.Name != "Bob" || sc.Pair.Left.Chart.Name != "Anna" {
				t.Fatalf("not the pair Bob in Anna: %+v", sc.Pair)
			}
			paired := sunOfColumn(t, d, "Bob")
			if got := paired - own; math.Abs(got-tc.shift) > 0.3 {
				t.Errorf("Bob's column Sun in the pair %.3f, on his own tab %.3f: moved %.3f, want about %.1f (the pair's zodiac)", paired, own, got, tc.shift)
			}
			if got := sunOfColumn(t, d, "now") - ownNow; math.Abs(got-tc.nowShift) > 0.3 {
				t.Errorf("Now's column Sun moved %.3f in the pair, want about %.1f (the pair's zodiac)", got, tc.nowShift)
			}
			if got := sunOfColumn(t, d, "Anna"); math.Abs(got-ownAnna) > 0.001 {
				t.Errorf("Anna's column Sun %.3f in her own pair, %.3f on her own tab", got, ownAnna)
			}
			framed := sunOf(t, d.m.textFrame.framedPositions)
			if math.Abs(framed-paired) > 0.01 {
				t.Errorf("Bob's bodies placed in Anna's houses: Sun %.3f, his column in the pair %.3f: the placing is in another zodiac", framed, paired)
			}
			// Bob's Sun changes sign (Cancer and Gemini), so its colour must.
			bag := bodiesBag(*d.m.textFrame, bodiesMarks{}, 0, 0, 132, 40, true, d.m.style())
			if sunStyle(t, bag) == ownStyle.Position {
				t.Errorf("Bob's Sun keeps its own sign's colour %q in the pair, where it stands in the other sign", ownStyle.Position)
			}
			if got := sunRow(t, bag); got.Body != ownStyle.Body || got.House != ownStyle.House {
				t.Errorf("Bob's Sun's body and house colours %q %q in the pair, his own %q %q: only the sign's may change", got.Body, got.House, ownStyle.Body, ownStyle.House)
			}
			want, _ := astrolog.ZodiacSwitches(d.m.sit.PairLens(sc).Zodiac)
			recorded := map[int]bool{}
			for _, v := range drawnChecked(t, d) {
				if v.Panel != "Bodies" || v.Column < 0 {
					continue
				}
				recorded[v.Column] = true
				if !slices.Equal(v.Zodiac, want) {
					t.Errorf("column %d %s recorded in zodiac %v, the pair's is %v", v.Column, v.Object, v.Zodiac, want)
				}
			}
			for i := range sc.Shown {
				if !recorded[i] {
					t.Errorf("column %d: no cell recorded", i)
				}
			}
		})
	}
}

func sunOfColumn(t *testing.T, d *driver, name string) float64 {
	t.Helper()
	for _, c := range d.m.textFrame.columns {
		if strings.Contains(c.Label, name) {
			return sunOf(t, c.Positions)
		}
	}
	t.Fatalf("no column for %s", name)
	return 0
}

func sunStyle(t *testing.T, b panel.BodiesBag) astrologstyle.SGR {
	t.Helper()
	return sunRow(t, b).Position
}

func sunRow(t *testing.T, b panel.BodiesBag) astrologstyle.BodyRow {
	t.Helper()
	for o, st := range b.BodyStyles {
		if o.Name == "Sun" {
			return st
		}
	}
	t.Fatal("no style for the Sun")
	return astrologstyle.BodyRow{}
}

func sunOf(t *testing.T, ps []aspect.Position) float64 {
	t.Helper()
	for _, p := range ps {
		if p.Object.Name == "Sun" {
			return p.Longitude
		}
	}
	t.Fatalf("no Sun among %d positions", len(ps))
	return 0
}
