package screen

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
)

// A comparison run given up for the next key leaves its casts to the run
// after it, which asks Astrolog only for what it lacks (decision 0122;
// transfer bugs/20261210T231209Z): recording 04's race form, Anna selected,
// space on Now asks the comparison, and up onto Anna before that frame is
// taken in gives it up; Anna's comparison casts none of the charts the
// given-up run cast. On the base the comparison has no cross call, so it asks
// Astrolog nothing.
func TestAGivenUpComparisonsCastsAreNotAskedAgain(t *testing.T) {
	d, _ := removeScreen(t, annaPlain)
	d.key("up").key(" ").key("down")
	d.send(keyMsg(" "))
	var (
		raw  tea.Msg
		held textMsg
	)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		msg, ok := d.m.eng.Next(ctx)
		cancel()
		if !ok {
			t.Fatal("fixture: the day on's frame never came")
		}
		if tm, text := unacted(msg).(textMsg); text {
			raw, held = msg, tm
			break
		}
		d.send(msg)
	}
	var casts []string
	for _, c := range held.res.Commands {
		if !strings.Contains(c, " -r") {
			casts = append(casts, c)
		}
	}
	if held.err != nil || !held.res.cast.comparing || len(casts) == 0 {
		t.Fatalf("fixture: selecting Now cast no chart for a comparison (%v, %q)", held.err, held.res.Commands)
	}

	before := astrologAsked()
	d.send(keyMsg("up")).send(raw).settle()
	f := d.m.textFrame
	if f == nil || !f.cast.comparing || !bright(d) {
		t.Fatal("up onto Anna drew no comparison")
	}
	if n := astrologAsked() - before; n != len(f.Commands) {
		t.Errorf("up onto Anna made %d Astrolog calls, its frame names %d", n, len(f.Commands))
	}
	for _, c := range f.Commands {
		if slices.Contains(casts, c) {
			t.Errorf("a chart the given-up run cast was cast again: %q", c)
		}
	}
	// What the hold served is what the given-up run cast, chart by chart.
	if len(f.columns) != 2 || len(held.res.columns) != 2 {
		t.Fatalf("the comparisons draw %d and %d columns, want Anna's and Now's", len(f.columns), len(held.res.columns))
	}
	for _, col := range f.columns {
		i := slices.IndexFunc(held.res.columns, func(h panel.BodyColumn) bool { return h.Label == col.Label })
		if i < 0 || len(col.Positions) == 0 || !reflect.DeepEqual(col.Positions, held.res.columns[i].Positions) {
			t.Errorf("%s's column is not the cast the given-up run made", col.Label)
		}
	}

	// Removing a chart empties the hold, as it empties the memory.
	if len(d.m.givenUp.casts) == 0 {
		t.Fatal("fixture: the hold is empty before a chart is removed")
	}
	d.del("Anna")
	if _, ok := d.removeQuestion(); ok {
		d.key("y")
	}
	if n := len(d.m.givenUp.casts); n != 0 {
		t.Errorf("removing Anna left %d casts in the hold", n)
	}
}

// The hold is fenced by its emptyings and bounded by the charts: a cast is
// held as it ends, before its run returns; a run begun before a chart was
// opened or removed writes nothing after it; an emptying drops what was
// held; a chart keeps its newest cast in each lens; and the floating slot its
// two newest moments.
func TestTheCastHoldIsFencedAndBounded(t *testing.T) {
	h := newCastHold()
	when := time.Date(2026, 10, 25, 8, 0, 0, 0, time.UTC)
	anna := chartKey{when: when}
	// The two lenses share a name and differ in their houses alone.
	lens, other := question.Hellenistic, question.Hellenistic
	other.Houses = recipe.Koch
	cast := func(tag string) question.Result { return question.Result{Unavailable: []string{tag}} }
	tagOf := func(key chartKey, l question.Lens) string {
		r, ok := h.get(key, l)
		if !ok || len(r.Unavailable) != 1 {
			return ""
		}
		return r.Unavailable[0]
	}

	f := &resultFetcher{hold: h, gen: h.generation()}
	f.keep(anna, lens, cast("first"))
	if tagOf(anna, lens) != "first" {
		t.Fatal("a cast kept by a run is not held before the run returns")
	}
	old := f.gen
	h.empty()
	if tagOf(anna, lens) != "" {
		t.Error("a cast from before an emptying is held after it")
	}
	f.keep(anna, lens, cast("stale"))
	if tagOf(anna, lens) != "" {
		t.Error("a run begun before an emptying wrote after it")
	}

	now := h.generation()
	if now == old {
		t.Fatal("an emptying did not begin a new generation")
	}
	h.put(now, resultEntry{key: anna, lens: lens, res: cast("a")})
	h.put(now, resultEntry{key: anna, lens: other, res: cast("b")})
	h.put(now, resultEntry{key: anna, lens: lens, res: cast("c")})
	if tagOf(anna, lens) != "c" || tagOf(anna, other) != "b" {
		t.Errorf("a chart holds %q and %q, want its newest cast in each lens, c and b", tagOf(anna, lens), tagOf(anna, other))
	}
	at := func(h int) chartKey { return floatingKey(when.Add(time.Duration(h)*time.Hour), location.PlaceInfo{}) }
	h.put(now, resultEntry{key: at(0), lens: lens, res: cast("now")})
	h.put(now, resultEntry{key: at(0), lens: other, res: cast("now")})
	h.put(now, resultEntry{key: at(1), lens: lens, res: cast("now")})
	h.put(now, resultEntry{key: chartKey{when: when.Add(time.Minute)}, lens: lens, res: cast("bob")})
	if tagOf(at(0), lens) == "" || tagOf(at(0), other) == "" || tagOf(at(1), lens) == "" {
		t.Error("a second moment of Now or another chart's cast pushed out a lens of Now's first moment")
	}
	h.put(now, resultEntry{key: at(2), lens: lens, res: cast("now")})
	if tagOf(at(0), lens) != "" || tagOf(at(0), other) != "" || tagOf(at(1), lens) == "" || tagOf(at(2), lens) == "" {
		t.Error("the floating slot does not keep exactly its two newest moments")
	}
	if len(h.casts) != 5 {
		t.Errorf("the hold keeps %d casts, want 5: two lenses of Anna, Bob, and two moments of Now", len(h.casts))
	}
}
