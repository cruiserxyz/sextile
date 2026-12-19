package screen

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/store"
)

// A comparison run given up for the next key leaves its cross list to the
// runs after it, as it leaves its casts (transfer bugs/20261210T231209Z,
// recording 05's race form), and only a given-up run's: a frame that lands
// takes its own list out of the hold. Anna and Now selected, `]` on Now's tab asks the
// pair "Now in Anna"; up onto Anna before that frame is taken in gives it up,
// and down comes back to the same pair, whose frame asks Astrolog none of the
// cross list the given-up run asked.
func TestAGivenUpComparisonsCrossListIsNotAskedAgain(t *testing.T) {
	d := framedScreen(t, true, []openChart{{file: "anna.as", text: annaPool, selected: true}}, func(int, *store.FrameRecord) {})
	if sc := d.m.sit.Scene(); !sc.Comparing || sc.Pair != nil || sc.Cursor == nil || !sc.Cursor.Floating {
		t.Fatalf("fixture: want Now's own tab with Anna selected, got %+v", sc)
	}
	d.send(keyMsg("]"))
	var (
		raw  tea.Msg
		held textMsg
	)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		msg, ok := d.m.eng.Next(ctx)
		cancel()
		if !ok {
			t.Fatal("fixture: the pair's frame never came")
		}
		if tm, text := unacted(msg).(textMsg); text && tm.res.cast.comparing && len(tm.res.cross.Commands) > 0 {
			raw, held = msg, tm
			break
		}
		d.send(msg)
	}
	if held.err != nil {
		t.Fatalf("fixture: the pair's run failed: %v", held.err)
	}
	if !slices.ContainsFunc(held.res.cross.Commands, func(c string) bool { return strings.Contains(c, " -rt ") }) {
		t.Fatalf("fixture: the pair's cross list is not an -rt call: %q", held.res.cross.Commands)
	}

	// Up onto Anna gives the pair's run up (its frame comes in stale); down
	// comes back to the same pair (the chosen pair tab stays).
	d.send(keyMsg("up")).send(raw).settle()
	if f := d.m.textFrame; f == nil || f.cast.comparing && len(f.cross.Commands) > 0 && slices.Equal(f.cross.Commands, held.res.cross.Commands) {
		t.Fatal("fixture: the given-up frame was drawn on Anna")
	}
	before := astrologAsked()
	d.key("down")
	if sc := d.m.sit.Scene(); sc.Pair == nil || sc.Cursor == nil || !sc.Cursor.Floating {
		t.Fatalf("fixture: down did not come back to the pair Now in Anna: %+v", sc.Pair)
	}
	f := d.m.textFrame
	if f == nil || !f.cast.comparing || !bright(d) || len(f.cross.Aspects) == 0 {
		t.Fatal("coming back to the pair drew no cross list")
	}
	// A run stages its files under its own folder, so the cross call is
	// known by its switch (-rt, Now's pair), not by its words.
	for _, c := range f.Commands {
		if strings.Contains(c, " -rt ") {
			t.Errorf("the given-up run's cross list was asked again: %q", c)
		}
	}
	if n := astrologAsked() - before; n != 0 {
		t.Errorf("coming back to the pair made %d Astrolog calls, want none: every chart and the cross list were answered by the given-up run", n)
	}
	// A frame that lands takes its list out of the hold: the old screen asks
	// a pair's list again each time a run comes back to it (recording 32's
	// step 25, the cursor to the pair's other chart).
	if f.crossRun == 0 || f.crossRun != held.res.crossRun {
		t.Fatalf("the pair's frame drew the list of run %d, want the given-up run's %d", f.crossRun, held.res.crossRun)
	}
	if slices.ContainsFunc(d.m.givenUp.crosses, func(e crossEntry) bool { return e.run == f.crossRun }) {
		t.Error("the pair's list stays in the hold after its frame landed")
	}
	if !reflect.DeepEqual(f.cross.Aspects, held.res.cross.Aspects) || !reflect.DeepEqual(f.cross.AspectStyles, held.res.cross.AspectStyles) || f.cross.Report != held.res.cross.Report {
		t.Errorf("the pair shows another cross list than the given-up run found: %d aspects, %d found", len(f.cross.Aspects), len(held.res.cross.Aspects))
	}
}

// The hold's cross lists are fenced as its casts are, replace their pair's in
// the same lens, tell one lens or one order of the pair from another, hold no
// failed list, and keep the newest heldCrosses.
func TestTheHeldCrossListsAreFencedAndBounded(t *testing.T) {
	h := newCastHold()
	when := time.Date(2026, 10, 25, 8, 0, 0, 0, time.UTC)
	anna, bob := chartKey{when: when}, chartKey{when: when.Add(time.Hour)}
	lens, other := question.Hellenistic, question.Hellenistic
	other.Houses = recipe.Koch
	list := func(tag string) question.OverlayAspects { return question.OverlayAspects{Report: tag} }
	held := func(e crossEntry) bool { _, ok := h.cross(e); return ok }
	tagOf := func(e crossEntry) string {
		r, ok := h.cross(e)
		if !ok {
			return ""
		}
		return r.res.Report
	}
	pair := crossEntry{left: anna, right: bob, lens: lens}

	f := &resultFetcher{hold: h, gen: h.generation(), run: h.newRun()}
	asked := 0
	got, err := f.cross(pair, func() (question.OverlayAspects, error) {
		asked++
		r := list("first")
		r.Commands = []string{"astrolog -rt"}
		return r, nil
	})
	if err != nil || asked != 1 || got.Report != "first" || len(got.Commands) != 1 {
		t.Fatalf("a run's own list: %+v %v, asked %d", got, err, asked)
	}
	again, _ := f.cross(pair, func() (question.OverlayAspects, error) { asked++; return list("x"), nil })
	if asked != 1 || again.Report != "first" || len(again.Commands) != 0 {
		t.Errorf("a held list was asked again (%d) or carries the spawn's commands %q", asked, again.Commands)
	}
	if f.drew != f.run {
		t.Errorf("a run drew the list of run %d, want its own %d", f.drew, f.run)
	}
	cleo := crossEntry{left: anna, right: chartKey{when: when.Add(-time.Hour)}, lens: lens}
	if _, err := f.cross(cleo, func() (question.OverlayAspects, error) { return question.OverlayAspects{}, errors.New("x") }); err == nil || held(cleo) {
		t.Error("a failed list was held")
	}
	swapped := lens
	swapped.Pair = &recipe.PairBodies{First: []int{1}, Second: []int{0}}
	lens.Pair = &recipe.PairBodies{First: []int{0}, Second: []int{1}}
	pair.lens = lens
	h.putCross(f.gen, crossEntry{left: anna, right: bob, lens: lens, res: list("first"), run: f.run})
	for name, e := range map[string]crossEntry{
		"another house system":  {left: anna, right: bob, lens: other},
		"the pair turned round": {left: bob, right: anna, lens: lens},
		"another chart read":    {left: cleo.right, right: bob, lens: lens},
		"another chart read in": {left: anna, right: cleo.right, lens: lens},
		"the body sets swapped": {left: anna, right: bob, lens: swapped},
	} {
		if held(e) {
			t.Errorf("a list is held for %s", name)
		}
	}

	// A list belongs to the run that listed it: a later run that draws it
	// names that run, and taking one run's frame in leaves another run's list.
	g := &resultFetcher{hold: h, gen: h.generation(), run: h.newRun()}
	if _, err := g.cross(pair, func() (question.OverlayAspects, error) { t.Error("a held list was asked again"); return list("x"), nil }); err != nil || g.drew != f.run {
		t.Errorf("a run that drew a held list names run %d, want the lister %d (%v)", g.drew, f.run, err)
	}
	k := &resultFetcher{hold: h, gen: h.generation(), run: h.newRun()}
	bobsNow := crossEntry{left: bob, right: chartKey{when: when.Add(2 * time.Hour)}, lens: lens}
	if _, err := k.cross(bobsNow, func() (question.OverlayAspects, error) { return list("bob"), nil }); err != nil || k.drew != k.run {
		t.Fatalf("fixture: Bob's list: %v, drew %d", err, k.drew)
	}
	h.forgetRun(f.run)
	if held(pair) || tagOf(bobsNow) != "bob" {
		t.Errorf("forgetting run %d left its list (%v) or took another run's (%q)", f.run, held(pair), tagOf(bobsNow))
	}
	h.forgetRun(k.run)
	h.forgetRun(0)
	if held(bobsNow) {
		t.Error("a run's own list stays after its frame was taken in")
	}
	old := f.gen
	h.empty()
	if held(pair) {
		t.Error("a list from before an emptying is held after it")
	}
	h.putCross(old, crossEntry{left: anna, right: bob, lens: lens, res: list("stale"), run: f.run})
	if held(pair) {
		t.Error("a run begun before an emptying wrote after it")
	}
	now := h.generation()
	h.putCross(now, crossEntry{left: anna, right: bob, lens: lens, res: list("a")})
	h.putCross(now, crossEntry{left: anna, right: bob, lens: other, res: list("b")})
	h.putCross(now, crossEntry{left: anna, right: bob, lens: lens, res: list("c")})
	if tagOf(pair) != "c" || tagOf(crossEntry{left: anna, right: bob, lens: other}) != "b" || len(h.crosses) != 2 {
		t.Errorf("the pair holds %q and %q in %d entries, want its newest list in each lens, c and b", tagOf(pair), tagOf(crossEntry{left: anna, right: bob, lens: other}), len(h.crosses))
	}
	// The newest lists stay by when they were held, not by their charts'
	// moments: these go back in time, as a step backwards does.
	var last crossEntry
	for i := range heldCrosses {
		last = crossEntry{left: anna, right: chartKey{when: when.Add(-time.Duration(i+2) * time.Hour)}, lens: lens, res: list("n")}
		h.putCross(now, last)
	}
	if len(h.crosses) != heldCrosses || held(pair) || held(crossEntry{left: anna, right: bob, lens: other}) || !held(last) {
		t.Errorf("the hold keeps %d lists (want the %d newest), or one of the two oldest stayed, or the newest went", len(h.crosses), heldCrosses)
	}
}

// A prefetch taken into the memory is a run taken in: its cross list does not
// stay in the hold for a later run, which the old screen would ask again.
// Anna and Now selected, the pair "Now in Anna"; an hour step, then an idle
// period casts the next hour of the pair, and nothing was given up.
func TestAPrefetchedPairLeavesNoCrossListHeld(t *testing.T) {
	d := framedScreen(t, true, []openChart{{file: "anna.as", text: annaPool, selected: true}}, func(int, *store.FrameRecord) {})
	d.key("]")
	d.key("h")
	if sc := d.m.sit.Scene(); sc.Pair == nil || len(d.m.givenUp.crosses) != 0 {
		t.Fatalf("fixture: want the pair Now in Anna with no list held, got %+v and %d lists", sc.Pair, len(d.m.givenUp.crosses))
	}
	before := astrologAsked()
	d.idle()
	if astrologAsked() == before || d.m.pre.out {
		t.Fatal("fixture: the idle period cast nothing")
	}
	if n := len(d.m.givenUp.crosses); n != 0 {
		t.Errorf("the prefetch taken into the memory left %d cross lists in the hold, want none", n)
	}
}
