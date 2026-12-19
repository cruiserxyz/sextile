package state

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/cruiserxyz/sextile/internal/ui/window"
)

const (
	text     Surface = "text"
	timeline Surface = "timeline"
)

var (
	bodiesOrder   = []Anchor{AnchorRemembered, AnchorSame, AnchorClamped} // decision 0039
	timelineOrder = []Anchor{AnchorPressed, AnchorNow, AnchorSame, AnchorClamped}
)

func fresh() State {
	s := New(map[Surface][]Anchor{text: bodiesOrder, timeline: timelineOrder}, map[Panel]Surface{PanelBodies: text, PanelChart: timeline})
	return steps(s, StartDone{OK: true})
}

func steps(s State, es ...Event) State {
	for _, e := range es {
		s, _ = Step(s, e)
	}
	return s
}

var t0 = time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)

// The content region's table (decisions 0025, 0035).
func TestTheContentTable(t *testing.T) {
	items := []string{"Sun", "Moon"}
	cases := []struct {
		name string
		es   []Event
		want ContentKind
		look Look
	}{
		{"nothing asked", nil, Empty, LookBlank},
		{"a want waits", []Event{Want{Surface: text, W: 1}}, Waiting, LookDimmed},
		{"its answer lands", []Event{Want{Surface: text, W: 1}, Answer{Surface: text, W: 1, OK: true, Items: items}}, Landed, LookBright},
		{"its failure fails", []Event{Want{Surface: text, W: 1}, Answer{Surface: text, W: 1}}, Failed, LookError},
		{"an older want's answer never lands", []Event{Want{Surface: text, W: 1}, Want{Surface: text, W: 2}, Answer{Surface: text, W: 1, OK: true, Items: items}}, Waiting, LookDimmed},
		{"a leading frame stays waiting, dimmed", []Event{Want{Surface: text, W: 1}, Want{Surface: text, W: 2}, Answer{Surface: text, W: 1, OK: true, Leading: true, Items: items}}, Waiting, LookDimmed},
		{"a new want after landing waits again", []Event{Want{Surface: text, W: 1}, Answer{Surface: text, W: 1, OK: true, Items: items}, Want{Surface: text, W: 2}}, Waiting, LookDimmed},
		{"a failed surface waits again on a want", []Event{Want{Surface: text, W: 1}, Answer{Surface: text, W: 1}, Want{Surface: text, W: 2}}, Waiting, LookDimmed},
		{"an answer when not waiting changes nothing", []Event{Answer{Surface: text, W: 1, OK: true, Items: items}}, Empty, LookBlank},
	}
	for _, c := range cases {
		s := steps(fresh(), c.es...)
		if got := s.surfaces[text].Content.Kind; got != c.want {
			t.Errorf("%s: content %v, want %v", c.name, got, c.want)
		}
		if got := LookOf(s, text); got != c.look {
			t.Errorf("%s: look %v, want %v", c.name, got, c.look)
		}
	}
}

// Before start is done, nothing is interactive.
func TestNothingIsInteractiveBeforeStart(t *testing.T) {
	s := New(map[Surface][]Anchor{text: bodiesOrder}, map[Panel]Surface{PanelBodies: text})
	s = steps(s, Want{Surface: text, W: 1}, Answer{Surface: text, W: 1, OK: true, Items: []string{"Sun"}})
	if Interactive(s, text) {
		t.Error("interactive while joining")
	}
	if steps(s, StartDone{OK: false}).start != Refused || steps(steps(s, StartDone{OK: true}), StartDone{OK: false}).start != Ready {
		t.Error("the start region does not end once")
	}
	if got := steps(s, StartDone{Refusal: "first"}, StartDone{Refusal: "second"}).Refusal(); got != "first" {
		t.Errorf("the refusal's words are %q, want the first's", got)
	}
	if got := steps(s, Quit{}, StartDone{Refusal: "late"}); got.start == Refused || got.Refusal() != "" {
		t.Error("a run that is ending was refused")
	}
}

// A ready screen with no city has no charts until a city is chosen: the
// charts cast then end its bare state, and only a ready screen's. A cast
// while joining leaves the start to its own end.
func TestChartsCastEndsTheBareScreen(t *testing.T) {
	s := New(map[Surface][]Anchor{text: bodiesOrder}, map[Panel]Surface{PanelBodies: text})
	bare := steps(s, StartDone{OK: true, Bare: "No city is set, so no chart is cast."})
	if bare.Bare() == "" {
		t.Fatal("no bare screen to end")
	}
	if got := steps(bare, ChartsCast{}); got.Bare() != "" || got.Start() != Ready {
		t.Errorf("after the cast: bare %q, start %v", got.Bare(), got.Start())
	}
	if got := steps(steps(s, ChartsCast{}), StartDone{OK: true, Bare: "x"}); got.Bare() != "x" {
		t.Errorf("a cast while joining ended the start's bare state: %q", got.Bare())
	}
}

// A hold: the surfaces its key changed stay dimmed, and refuse their
// commands, even when their answer lands mid-hold; an unchanged one stays
// bright; the hold ends on a quiet longer than its interval (0027, 0031).
func TestAHeldKeyKeepsWhatItChangedDimmed(t *testing.T) {
	items := []string{"Sun"}
	s := steps(fresh(),
		Want{Surface: timeline, W: 1}, Answer{Surface: timeline, W: 1, OK: true, Items: items},
		KeyIn{Key: "ctrl+right", At: t0}, Want{Surface: text, W: 1}, Answer{Surface: text, W: 1, OK: true, Items: items})
	if !Interactive(s, text) {
		t.Fatal("a single press: its answer is not interactive once landed")
	}
	s = steps(s, KeyIn{Key: "ctrl+right", At: t0.Add(500 * time.Millisecond)}, Want{Surface: text, W: 2}, Answer{Surface: text, W: 2, OK: true, Items: items})
	if !s.repeat.Held || Interactive(s, text) || LookOf(s, text) != LookDimmed {
		t.Fatalf("held: interactive %v, look %v", Interactive(s, text), LookOf(s, text))
	}
	s = steps(s, Focus2(PanelBodies))
	if r := Route(s, ClassContent); r.Kind != TargetNone {
		t.Errorf("a content key reached a held surface: %+v", r)
	}
	if !Interactive(s, timeline) {
		t.Error("a surface the hold did not change was dimmed")
	}
	s = steps(s, Quiet{At: t0.Add(520 * time.Millisecond)})
	if !s.repeat.Held {
		t.Error("the hold ended before its quiet")
	}
	s = steps(s, Quiet{At: t0.Add(500*time.Millisecond + QuietAfter(s.repeat))})
	if s.repeat.Held || !Interactive(s, text) {
		t.Error("the hold did not end on its quiet")
	}
}

// Focus2 is FocusTo, short.
func Focus2(p Panel) Event { return FocusTo{Panel: p} }

// A different key ends a hold.
func TestAnotherKeyEndsAHold(t *testing.T) {
	s := steps(fresh(), KeyIn{Key: "a", At: t0}, KeyIn{Key: "a", At: t0.Add(400 * time.Millisecond)})
	if !s.repeat.Held {
		t.Fatal("no hold")
	}
	if steps(s, KeyIn{Key: "b", At: t0.Add(450 * time.Millisecond)}).repeat.Held {
		t.Error("another key did not end the hold")
	}
	if steps(fresh(), KeyIn{Key: "a", At: t0}).repeat.Held || steps(fresh(), KeyIn{Key: "a", At: t0}, KeyIn{Key: "a", At: t0.Add(time.Second)}).repeat.Held {
		t.Error("a single press or a slow second press is not a hold")
	}
}

// The router: the popup on top, a global command, the focused surface only
// when interactive (0035). The mode routes nothing yet.
func TestTheRouter(t *testing.T) {
	landed := steps(fresh(), Want{Surface: text, W: 1}, Answer{Surface: text, W: 1, OK: true, Items: []string{"Sun"}}, Focus2(PanelBodies))
	cases := []struct {
		name string
		s    State
		c    Class
		want TargetKind
	}{
		{"content to an interactive surface", landed, ClassContent, TargetSurface},
		{"content to a waiting one", steps(landed, Want{Surface: text, W: 2}), ClassContent, TargetNone},
		{"content to a failed one", steps(landed, Want{Surface: text, W: 2}, Answer{Surface: text, W: 2}), ClassContent, TargetNone},
		{"content where focus shows no surface goes to the panel", steps(landed, Focus2(PanelStatus)), ClassContent, TargetPanel},
		{"a global command while waiting", steps(landed, Want{Surface: text, W: 2}), ClassGlobal, TargetGlobal},
		{"anything under a popup", steps(landed, Open{Kind: "help"}), ClassGlobal, TargetPopup},
		{"the mode routes nothing: content while typing", steps(landed, SetMode{Mode: Typing}), ClassContent, TargetSurface},
	}
	for _, c := range cases {
		if got := Route(c.s, c.c); got.Kind != c.want {
			t.Errorf("%s: %+v, want kind %v", c.name, got, c.want)
		}
	}
}

// A popup's landing closes its own invocation, never a newer one of its kind.
func TestCloseTakesOnlyItsInvocation(t *testing.T) {
	s := steps(fresh(), Open{Kind: "save"})
	first := s.popups[0].Invocation
	s = steps(s, Close{Invocation: first}, Open{Kind: "save"})
	second := s.popups[0].Invocation
	s = steps(s, Close{Invocation: first})
	if len(s.popups) != 1 || s.popups[0].Invocation != second || second == first {
		t.Errorf("closing the old invocation touched the new one: %+v", s.popups)
	}
}

// The bar: the advertised entries, less the content entries while the
// focused surface is not interactive (0032, 0035).
func TestTheBar(t *testing.T) {
	adv := []BarItem{{"<enter> chart", ClassContent}, {"1-4 panel", ClassGlobal}, {"q quit", ClassGlobal}}
	landed := steps(fresh(), Want{Surface: text, W: 1}, Answer{Surface: text, W: 1, OK: true, Items: []string{"Sun"}}, Focus2(PanelBodies))
	if got := Bar(landed, adv); !slices.Equal(got, adv) {
		t.Errorf("landed: %v", got)
	}
	want := adv[1:]
	if got := Bar(steps(landed, Want{Surface: text, W: 2}), adv); !slices.Equal(got, want) {
		t.Errorf("waiting: %v, want %v", got, want)
	}
}

// The anchors (decisions 0036, 0039), each case from the old screen's
// catalogue.
func TestTheAnchors(t *testing.T) {
	land := func(s State, id Surface, w uint64, a Answer) State {
		a.Surface, a.W, a.OK = id, w, true
		return steps(s, Want{Surface: id, W: w}, a)
	}
	// Bodies: the same body, else the same row
	s := land(fresh(), text, 1, Answer{Items: []string{"Sun", "Moon", "Chiron", "Pluto"}, Chart: "c"})
	s = steps(s, Focus2(PanelBodies))
	s = steps(s, MoveCursor{Surface: text, Row: 1, Item: "Moon"})
	if got := land(s, text, 2, Answer{Items: []string{"Moon", "Sun"}, Chart: "c"}).surfaces[text].Cursor; got.Item != "Moon" || got.Row != 0 {
		t.Errorf("Bodies, the body still listed: %+v", got)
	}
	s = steps(s, MoveCursor{Surface: text, Row: 2, Item: "Chiron"})
	if got := land(s, text, 2, Answer{Items: []string{"Sun", "Moon", "Pluto"}, Chart: "c"}).surfaces[text].Cursor; got.Row != 2 || got.Item != "Pluto" {
		t.Errorf("Bodies, the body gone: the same row: %+v", got)
	}
	// Bodies, another chart: its remembered row
	other := land(s, text, 2, Answer{Items: []string{"Sun", "Moon", "Chiron"}, Chart: "d"})
	other = steps(other, MoveCursor{Surface: text, Row: 0, Item: "Sun"})
	back := land(other, text, 3, Answer{Items: []string{"Sun", "Moon", "Chiron", "Pluto"}, Chart: "c"})
	if got := back.surfaces[text].Cursor; got.Row != 2 {
		t.Errorf("Bodies, back on chart c: row %d, want the remembered 2", got.Row)
	}
	// Timeline: a time step follows the moment (the screen sends Follow)
	tl := land(fresh(), timeline, 1, Answer{Items: []string{"e1", "e2", "e3"}, NowRow: 0})
	tl = steps(tl, MoveCursor{Surface: timeline, Row: 2, Item: "e3"})
	tl = steps(tl, Follow{Surface: timeline, At: InstantOf(time.Unix(1, 0))}, Want{Surface: timeline, W: 2}, Answer{Surface: timeline, W: 2, OK: true, Items: []string{"e1", "e2", "e3"}, NowRow: 1})
	if got := tl.surfaces[timeline].Cursor; got.Row != 1 || got.Kind != Following {
		t.Errorf("Timeline after a time step: %+v, want row 1 following", got)
	}
	// Timeline: placed by the user, found again by identity
	tl = steps(tl, MoveCursor{Surface: timeline, Row: 2, Item: "e3"})
	tl = land(tl, timeline, 3, Answer{Items: []string{"e0", "e1", "e2", "e3"}, NowRow: 0})
	if got := tl.surfaces[timeline].Cursor; got.Item != "e3" {
		t.Errorf("Timeline placed: %+v, want e3", got)
	}
	// Timeline: Enter's event, while the moment is the one jumped to
	tl = steps(tl, Press{Surface: timeline, Row: 1, Item: "e1", Moment: 42})
	tl = land(tl, timeline, 4, Answer{Items: []string{"x", "y", "e1"}, NowRow: 0, Moment: 42})
	if got := tl.surfaces[timeline].Cursor; got.Item != "e1" {
		t.Errorf("Timeline pressed: %+v, want e1", got)
	}
}

// A command aiming at a row is refused on a surface not interactive.
func TestARowCommandIsRefusedUnlessInteractive(t *testing.T) {
	s := steps(fresh(), Want{Surface: timeline, W: 1})
	if got := steps(s, MoveCursor{Surface: timeline, Row: 3, Item: "e"}).surfaces[timeline].Cursor; got.Kind != Unplaced {
		t.Errorf("a waiting surface took a cursor command: %+v", got)
	}
}

// Step never changes the state it was given.
func TestStepLeavesItsInputAlone(t *testing.T) {
	s := steps(fresh(), Want{Surface: text, W: 1}, Answer{Surface: text, W: 1, OK: true, Items: []string{"Sun"}, Chart: "c"},
		Want{Surface: text, W: 2}, Answer{Surface: text, W: 2, OK: true, Items: []string{"Sun"}, Chart: "d"},
		KeyIn{Key: "a", At: t0}, KeyIn{Key: "a", At: t0.Add(400 * time.Millisecond)}, Want{Surface: text, W: 3})
	content, changed, remembered := s.surfaces[text].Content, len(s.repeat.Changed), len(s.surfaces[text].Cursor.Remembered)
	if changed != 1 || remembered != 1 {
		t.Fatalf("the setup: %d changed, %d remembered", changed, remembered)
	}
	_ = steps(s, Want{Surface: timeline, W: 1}, Answer{Surface: text, W: 3, OK: true, Items: []string{"Moon"}, Chart: "e"}, Open{Kind: "x"})
	if s.surfaces[text].Content != content || len(s.repeat.Changed) != changed || len(s.popups) != 0 || len(s.surfaces[text].Cursor.Remembered) != remembered {
		t.Error("Step changed the state it was given")
	}
}

// The statechart's invariants hold after any sequence of events (decision
// 0038's property test).
func TestTheInvariantsHoldAfterAnySequence(t *testing.T) {
	surfaces := []Surface{text, timeline, WheelSurface}
	rapid.Check(t, func(rt *rapid.T) {
		s := New(map[Surface][]Anchor{text: bodiesOrder, timeline: timelineOrder, WheelSurface: nil}, map[Panel]Surface{PanelBodies: text, PanelChart: timeline})
		now := t0
		for range rapid.IntRange(1, 60).Draw(rt, "n") {
			now = now.Add(time.Duration(rapid.IntRange(1, 900).Draw(rt, "ms")) * time.Millisecond)
			surf := rapid.SampledFrom(surfaces).Draw(rt, "surface")
			w := uint64(rapid.IntRange(1, 5).Draw(rt, "want"))
			items := rapid.SliceOfN(rapid.SampledFrom([]string{"a", "b", "c", "d"}), 0, 4).Draw(rt, "items")
			// an open popup's invocation, or one no popup has
			invocation := func() uint64 {
				if len(s.popups) > 0 {
					return s.popups[rapid.IntRange(0, len(s.popups)-1).Draw(rt, "which")].Invocation
				}
				return 99
			}
			moment := func() int64 { return int64(rapid.IntRange(1, 3).Draw(rt, "moment")) }
			var e Event
			// the current press, or one before it
			seq := func() uint64 { return s.wheel.Seq - uint64(rapid.IntRange(0, 1).Draw(rt, "older")) }
			switch rapid.IntRange(0, 38).Draw(rt, "kind") {
			case 0:
				if rapid.Bool().Draw(rt, "cast") {
					e = ChartsCast{}
					break
				}
				e = StartDone{OK: rapid.Bool().Draw(rt, "ok"), Bare: rapid.SampledFrom([]string{"", "No city is set, so no chart is cast."}).Draw(rt, "bare"), Refusal: "no Astrolog"}
			case 1:
				e = KeyIn{Key: rapid.SampledFrom([]string{"a", "b"}).Draw(rt, "key"), At: now}
			case 2:
				e = Quiet{At: now}
			case 3:
				e = SetMode{Mode: Mode(rapid.IntRange(0, 3).Draw(rt, "mode")), Line: rapid.SampledFrom(append([]Surface{""}, surfaces...)).Draw(rt, "line")}
			case 4:
				e = FocusTo{Panel: Panel(rapid.IntRange(0, 4).Draw(rt, "panel"))}
			case 5:
				e = Open{Kind: "p"}
			case 6:
				e = Close{Invocation: invocation()}
			case 7:
				e = Want{Surface: surf, W: w, Identity: rapid.Bool().Draw(rt, "identity")}
			case 8, 9:
				e = Answer{Surface: surf, W: w, OK: rapid.Bool().Draw(rt, "aok"), Leading: rapid.Bool().Draw(rt, "lead"), Items: items, NowRow: rapid.IntRange(-1, 4).Draw(rt, "now"), Chart: rapid.SampledFrom([]string{"c", "d"}).Draw(rt, "chart"), Of: rapid.SampledFrom([]string{"", "c with d", "c with e"}).Draw(rt, "of"), Moment: moment()}
			case 10:
				e = MoveCursor{Surface: surf, Row: rapid.IntRange(0, 3).Draw(rt, "row"), Item: "a"}
			case 11:
				e = Press{Surface: surf, Row: 0, Item: "a", Moment: moment()}
			case 12:
				e = Attach{On: rapid.Bool().Draw(rt, "on"), Restore: "timeline", HasRestore: rapid.Bool().Draw(rt, "restore")}
			case 13:
				e = Show{Panel: PanelDetails, Surface: rapid.SampledFrom(append([]Surface{""}, surfaces...)).Draw(rt, "shown")}
			case 14:
				e = Withdraw{Surface: surf}
			case 15:
				e = Replace{Invocation: invocation(), Kind: rapid.SampledFrom([]PopupKind{"p", "q"}).Draw(rt, "kind")}
			case 16:
				e = LeaderArm{Over: invocation()}
			case 17:
				e = LeaderType{Key: rapid.SampledFrom([]string{"a", "b"}).Draw(rt, "leaderkey")}
			case 18:
				e = LeaderClear{}
			case 19:
				e = Follow{Surface: surf, At: InstantOf(time.Unix(moment(), 0))}
			case 20:
				e = Line{Surface: surf, Win: window.TopWindow().At(rapid.IntRange(0, 5).Draw(rt, "cur"), 0)}
			case 21:
				e = Columns{Surface: surf, Col: rapid.IntRange(0, 3).Draw(rt, "col")}
			case 22:
				e = Quit{}
			case 23:
				e = EndDone{}
			case 25:
				e = DetailsTop{Top: rapid.IntRange(0, 9).Draw(rt, "top"), Of: DetailsPlace{Tab: "report"}}
			case 26:
				e = Notify{Text: rapid.SampledFrom([]string{"", "Defaults saved"}).Draw(rt, "notice")}
			case 27:
				e = NoticeOver{Gen: uint64(rapid.IntRange(0, 3).Draw(rt, "gen"))}
			case 29:
				e = Switch{Identity: rapid.SampledFrom([]string{"", "s_b"}).Draw(rt, "switchto")}
			case 30:
				e = SwitchWritten{}
			case 31:
				e = SwitchCancelled{}
			case 28:
				e = ChartLine{Win: window.TopWindow().At(rapid.IntRange(0, 5).Draw(rt, "chartcur"), 0)}
			case 32:
				e = WheelPress{}
			case 33:
				e = WheelPublished{Seq: seq(), Addr: rapid.SampledFrom([]string{"", "http://127.0.0.1:5307"}).Draw(rt, "addr")}
			case 34:
				e = WheelStop{Seq: seq()}
			case 35:
				c := rapid.IntRange(0, 5).Draw(rt, "logcur")
				e = LogLine{Cursor: c, Win: window.TopWindow().At(c, 0)}
			case 36:
				c := rapid.IntRange(0, 5).Draw(rt, "consolecur")
				e = ConsoleLine{Cursor: c, Win: window.TopWindow().At(c, 0)}
			case 37:
				e = LeaveConsole{}
			case 38:
				e = Unasked{Surface: surf}
			case 24:
				e = DetailsTab{Panel: PanelChart, Tab: rapid.SampledFrom([]string{"", "report", "timeline"}).Draw(rt, "tab")}
			}
			before := s
			s, _ = Step(s, e)
			if err := Valid(s); err != nil {
				rt.Fatal(err)
			}
			// the presses only count up, and nothing is published once the run ends
			if s.wheel.Seq < before.wheel.Seq {
				rt.Fatalf("%T took the wheel's presses from %d to %d", e, before.wheel.Seq, s.wheel.Seq)
			}
			if s.end != Running && WheelPublishes(s) {
				rt.Fatalf("the wheel publishes while the run is %v", s.end)
			}
			// a list's line (Cursor.Win) changes only by a Line event: rows that
			// arrive, open or close and an answer that lands keep it (0109)
			for _, id := range surfaces {
				if l, ok := e.(Line); (!ok || l.Surface != id) && s.surfaces[id].Cursor.Win != before.surfaces[id].Cursor.Win {
					rt.Fatalf("%T moved %s's line from %+v to %+v", e, id, before.surfaces[id].Cursor.Win, s.surfaces[id].Cursor.Win)
				}
			}
			// the Chart list's line changes only by a ChartLine event (0109)
			if _, ok := e.(ChartLine); !ok && s.focus.Chart != before.focus.Chart {
				rt.Fatalf("%T moved the Chart list's line from %+v to %+v", e, before.focus.Chart, s.focus.Chart)
			}
			// the Log's line changes only by a LogLine event (0109)
			if _, ok := e.(LogLine); !ok && (s.focus.Log != before.focus.Log || s.focus.LogCursor != before.focus.LogCursor) {
				rt.Fatalf("%T moved the Log's line from %+v to %+v", e, before.focus.Log, s.focus.Log)
			}
			// the console's line changes only by a ConsoleLine event (0109)
			if _, ok := e.(ConsoleLine); !ok && (s.focus.Console != before.focus.Console || s.focus.ConsoleCursor != before.focus.ConsoleCursor) {
				rt.Fatalf("%T moved the console's line from %+v to %+v", e, before.focus.Console, s.focus.Console)
			}
			// leaving the console gives the keys back to the Log only when the
			// Log had them as it opened
			if _, ok := e.(LeaveConsole); ok && before.mode == Console && s.mode != before.back {
				rt.Fatalf("leaving the console gave the keys to mode %d, it was opened from %d", s.mode, before.back)
			}
			// the mode never moves the focus: the Log is read beside the ring,
			// and leaving it gives the keys back where they were
			if _, ok := e.(SetMode); ok && !reflect.DeepEqual(s.focus, before.focus) {
				rt.Fatalf("%+v moved the focus from %+v to %+v", e, before.focus, s.focus)
			}
			// a cursor changes only by landing or by a command to an interactive surface
			for _, id := range surfaces {
				if mc, ok := e.(MoveCursor); ok && mc.Surface == id && !Interactive(before, id) && s.surfaces[id].Cursor.Kind != before.surfaces[id].Cursor.Kind {
					rt.Fatalf("%s took a cursor command while not interactive", id)
				}
			}
		}
	})
}

// enums reads each of the package's enumerated types with its every value,
// from the source: a const group whose first line is "X T = iota" declares T's
// values, its lines after it too.
func enums(t *testing.T) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	for _, f := range parseDir(t, ".") {
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.CONST {
				continue
			}
			typ := ""
			for _, sp := range g.Specs {
				v := sp.(*ast.ValueSpec)
				if v.Type != nil {
					typ = ""
					if id, ok := v.Type.(*ast.Ident); ok && len(v.Values) == 1 {
						if iota, ok := v.Values[0].(*ast.Ident); ok && iota.Name == "iota" {
							typ = id.Name
						}
					}
				} else if len(v.Values) > 0 {
					typ = ""
				}
				if typ == "" {
					continue
				}
				for _, n := range v.Names {
					out[typ] = append(out[typ], n.Name)
				}
			}
		}
	}
	if len(out) == 0 {
		t.Fatal("no enumerated type read from the package's source")
	}
	return out
}

// Every switch in this package that names a value of one of its enumerated
// types (a region's states, the panels, the targets) names all its values:
// adding a value fails here until each switch handles it. The types and their
// values are read from the source.
func TestSwitchesNameEveryState(t *testing.T) {
	all := enums(t)
	owner := map[string]string{}
	for typ, vals := range all {
		for _, v := range vals {
			owner[v] = typ
		}
	}
	for name, file := range nonTestFiles(t) {
		ast.Inspect(file, func(n ast.Node) bool {
			sw, ok := n.(*ast.SwitchStmt)
			if !ok {
				return true
			}
			named := map[string]map[string]bool{}
			for _, st := range sw.Body.List {
				for _, x := range st.(*ast.CaseClause).List {
					if id, ok := x.(*ast.Ident); ok {
						if typ, ok := owner[id.Name]; ok {
							if named[typ] == nil {
								named[typ] = map[string]bool{}
							}
							named[typ][id.Name] = true
						}
					}
				}
			}
			for typ, got := range named {
				for _, v := range all[typ] {
					if !got[v] {
						t.Errorf("%s: a switch over %s does not name %s", name, typ, v)
					}
				}
			}
			return true
		})
	}
}

// nonTestFiles are the package's own files, parsed, by name.
func nonTestFiles(t *testing.T) map[string]*ast.File {
	t.Helper()
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]*ast.File{}
	for _, f := range names {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		out[f] = file
	}
	return out
}

// notGenerated are the event types, and fields of them, that
// TestTheInvariantsHoldAfterAnySequence does not draw, each with why. The list
// may only shrink. Empty today: the generator draws every event and field.
var notGenerated = map[string]string{}

// The property test can send every event the package declares, with every
// field set: an event or a field it never draws is a part of the statechart
// its invariants are never held to.
func TestTheGeneratorSendsEveryEvent(t *testing.T) {
	fields := map[string][]string{} // event type -> its fields
	for _, typ := range eventTypes(t) {
		fields[typ] = nil
	}
	for _, f := range nonTestFiles(t) {
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.TYPE {
				continue
			}
			for _, sp := range g.Specs {
				ts := sp.(*ast.TypeSpec)
				st, ok := ts.Type.(*ast.StructType)
				if _, event := fields[ts.Name.Name]; !ok || !event {
					continue
				}
				for _, fl := range st.Fields.List {
					for _, n := range fl.Names {
						fields[ts.Name.Name] = append(fields[ts.Name.Name], n.Name)
					}
				}
			}
		}
	}
	file, err := parser.ParseFile(token.NewFileSet(), "state_test.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var gen *ast.FuncDecl
	for _, d := range file.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Name.Name == "TestTheInvariantsHoldAfterAnySequence" {
			gen = fn
		}
	}
	if gen == nil {
		t.Fatal("state_test.go has no TestTheInvariantsHoldAfterAnySequence")
	}
	drawn := map[string]bool{} // "Want" and "Want.Identity"
	ast.Inspect(gen.Body, func(n ast.Node) bool {
		lit, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		id, ok := lit.Type.(*ast.Ident)
		if !ok {
			return true
		}
		if _, event := fields[id.Name]; !event {
			return true
		}
		drawn[id.Name] = true
		for _, el := range lit.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				if k, ok := kv.Key.(*ast.Ident); ok {
					drawn[id.Name+"."+k.Name] = true
				}
			}
		}
		return true
	})
	for name := range notGenerated {
		typ, _, _ := strings.Cut(name, ".")
		if _, ok := fields[typ]; !ok || drawn[name] {
			t.Errorf("notGenerated names %s, which is not an event or field the generator lacks: take its line off", name)
		}
	}
	for typ, fs := range fields {
		for _, name := range append([]string{typ}, prefixed(typ, fs)...) {
			if !drawn[name] && notGenerated[name] == "" {
				t.Errorf("the property test never sends %s", name)
			}
		}
	}
}

func prefixed(typ string, fs []string) []string {
	out := make([]string, len(fs))
	for i, f := range fs {
		out[i] = typ + "." + f
	}
	return out
}

// An older want's answer queued before an identity change never leads after
// it: the old chart's frame is not shown, even dimmed.
func TestIdentityFencesTheLeadingFrame(t *testing.T) {
	s := steps(fresh(), Want{Surface: text, W: 1}, Want{Surface: text, W: 2, Identity: true},
		Answer{Surface: text, W: 1, OK: true, Leading: true, Items: []string{"Sun"}})
	if c := s.surfaces[text].Content; c.Leading {
		t.Fatalf("an answer from before the identity change leads: %+v", c)
	}
	s = steps(fresh(), Want{Surface: text, W: 1}, Want{Surface: text, W: 2},
		Answer{Surface: text, W: 1, OK: true, Leading: true, Items: []string{"Sun"}})
	if c := s.surfaces[text].Content; !c.Leading {
		t.Fatalf("without an identity change the older answer does not lead: %+v", c)
	}
}

func TestSettled(t *testing.T) {
	s := New(map[Surface][]Anchor{text: bodiesOrder}, map[Panel]Surface{PanelBodies: text})
	if Settled(s) {
		t.Fatal("settled while the start joins")
	}
	s = steps(s, StartDone{OK: true})
	if !Settled(s) {
		t.Fatal("not settled after the start with nothing asked")
	}
	if s = steps(s, Want{Surface: text, W: 1}); Settled(s) {
		t.Fatal("settled while a surface waits")
	}
	if s = steps(s, Answer{Surface: text, W: 1, OK: true, Items: []string{"Sun"}}); !Settled(s) {
		t.Fatal("not settled once the answer landed")
	}
	s.repeat.Held = true
	if Settled(s) {
		t.Fatal("settled while a key is held")
	}
}

// Replace changes only its own invocation's kind, in place; a closed
// invocation is not brought back.
func TestReplaceChangesOnlyItsInvocation(t *testing.T) {
	s := steps(fresh(), Open{Kind: "prompt"}, Open{Kind: "help"})
	low, top := s.popups[0].Invocation, s.popups[1].Invocation
	s = steps(s, Replace{Invocation: low, Kind: "question"})
	if s.popups[0] != (Popup{Kind: "question", Invocation: low}) || s.popups[1] != (Popup{Kind: "help", Invocation: top}) {
		t.Fatalf("replace: %+v", s.popups)
	}
	if r := Route(s, ClassGlobal); r.Kind != TargetPopup || s.popups[len(s.popups)-1].Invocation != top {
		t.Fatalf("the top changed: %+v, %+v", r, s.popups)
	}
	s = steps(steps(s, Close{Invocation: low}), Replace{Invocation: low, Kind: "prompt"})
	if len(s.popups) != 1 || s.popups[0].Invocation != top {
		t.Fatalf("a closed invocation was replaced: %+v", s.popups)
	}
}

// The comma menu's region: armed with nothing typed, keeps what begins a
// sequence, and clears whole; a key typed while it does not wait is dropped.
func TestTheLeaderRegion(t *testing.T) {
	s := steps(fresh(), LeaderType{Key: "c"})
	if s.leader.Pending || len(s.leader.Seq) != 0 {
		t.Fatalf("a key typed with no leader waiting was kept: %+v", s.leader)
	}
	s = steps(steps(s, LeaderArm{}), LeaderType{Key: "c"})
	if !s.leader.Pending || len(s.leader.Seq) != 1 || s.leader.Seq[0] != "c" {
		t.Fatalf("armed and typed: %+v", s.leader)
	}
	before := s
	_ = steps(s, LeaderType{Key: "d"})
	if len(before.leader.Seq) != 1 {
		t.Fatal("Step changed the sequence it was given")
	}
	if s = steps(s, LeaderClear{}); s.leader.Pending || s.leader.Seq != nil {
		t.Fatalf("cleared: %+v", s.leader)
	}
	if s = steps(steps(s, LeaderArm{}), LeaderArm{}); !s.leader.Pending || len(s.leader.Seq) != 0 {
		t.Fatalf("armed again: %+v", s.leader)
	}
}

// unknownEvent is an event of no type Step knows: only a test in this package
// can make one.
type unknownEvent struct{}

func (unknownEvent) event() {}

// Step says what each event did; every outcome is produced by a case here,
// the outcome's values read from the source.
func TestEachOutcomeIsProduced(t *testing.T) {
	waiting := steps(fresh(), Want{Surface: text, W: 3, Identity: true}, Want{Surface: text, W: 5})
	cases := []struct {
		name string
		s    State
		e    Event
		want Outcome
	}{
		{"a focus move", fresh(), FocusTo{Panel: PanelBodies}, OutcomeNone},
		{"a Show of none clears", fresh(), Show{Panel: PanelDetails}, OutcomeNone},
		{"the answer waited for", waiting, Answer{Surface: text, W: 5, OK: true}, OutcomeLanded},
		{"an older want's answer leads", waiting, Answer{Surface: text, W: 4, OK: true, Leading: true}, OutcomeLeading},
		{"the answer waited for fails", waiting, Answer{Surface: text, W: 5}, OutcomeFailed},
		{"another want's answer", waiting, Answer{Surface: text, W: 4, OK: true}, OutcomeFenced},
		{"a leading answer below the floor", waiting, Answer{Surface: text, W: 2, OK: true, Leading: true}, OutcomeFenced},
		{"a failed leading answer", waiting, Answer{Surface: text, W: 4, Leading: true}, OutcomeFenced},
		{"an answer to a surface not waiting", fresh(), Answer{Surface: text, W: 1, OK: true}, OutcomeFenced},
		{"an answer to an unknown surface", fresh(), Answer{Surface: "nowhere", W: 1, OK: true}, OutcomeInvalid},
		{"a want of an unknown surface", fresh(), Want{Surface: "nowhere", W: 1}, OutcomeInvalid},
		{"a Show of an unknown surface", fresh(), Show{Panel: PanelDetails, Surface: "nowhere"}, OutcomeInvalid},
		{"a Show on no panel", fresh(), Show{Panel: PanelDetails + 1, Surface: text}, OutcomeInvalid},
		{"a cursor on an unknown surface", fresh(), MoveCursor{Surface: "nowhere"}, OutcomeInvalid},
		{"an event of no known type", fresh(), unknownEvent{}, OutcomeInvalid},
	}
	seen := map[Outcome]bool{}
	for _, c := range cases {
		if _, got := Step(c.s, c.e); got != c.want {
			t.Errorf("%s: outcome %d, want %d", c.name, got, c.want)
		}
		seen[c.want] = true
	}
	if n := len(enums(t)["Outcome"]); len(seen) != n {
		t.Errorf("the cases produce %d outcomes of %d", len(seen), n)
	}
}

// With PanicOnInvalid set, as the screen's and the judge's tests set it, an
// event the statechart does not know panics, naming the event.
func TestPanicOnInvalidNamesTheEvent(t *testing.T) {
	PanicOnInvalid = true
	defer func() {
		PanicOnInvalid = false
		r := recover()
		if msg, _ := r.(string); !strings.Contains(msg, "state.Want") || !strings.Contains(msg, "nowhere") {
			t.Fatalf("the panic was %v, want one naming the Want of nowhere", r)
		}
	}()
	Step(fresh(), Want{Surface: "nowhere", W: 1})
}

// Line and Columns set a surface's window whatever its content's state, a
// waiting one included; an answer that lands keeps them.
func TestLineAndColumnsSetTheWindow(t *testing.T) {
	w := window.TopWindow().At(3, 1)
	s := steps(fresh(), Want{Surface: text, W: 1}, Line{Surface: text, Win: w}, Columns{Surface: text, Col: 2})
	if c := s.surfaces[text].Cursor; c.Win != w || c.Col != 2 {
		t.Fatalf("on a waiting surface the window is %+v, column %d; want %+v, 2", c.Win, c.Col, w)
	}
	s = steps(s, Answer{Surface: text, W: 1, OK: true, Items: []string{"a", "b"}, NowRow: -1})
	if c := s.surfaces[text].Cursor; c.Win != w || c.Col != 2 {
		t.Fatalf("an answer that landed moved the window to %+v, column %d", c.Win, c.Col)
	}
	if _, out := Step(fresh(), Line{Surface: "nowhere", Win: w}); out != OutcomeInvalid {
		t.Errorf("a Line of an unknown surface: outcome %d", out)
	}
	if _, out := Step(fresh(), Columns{Surface: "nowhere"}); out != OutcomeInvalid {
		t.Errorf("a Columns of an unknown surface: outcome %d", out)
	}
}

// A quit begins the end once; the written session ends it, from a quit or
// from outside; Start is not touched.
func TestTheRunEnds(t *testing.T) {
	s := steps(fresh(), Quit{})
	if s.end != Ending || s.start != Ready {
		t.Fatalf("after a quit: end %v, start %v", s.end, s.start)
	}
	if s = steps(s, Quit{}, EndDone{}); s.end != Ended {
		t.Fatalf("after the session was written: end %v", s.end)
	}
	if s = steps(s, Quit{}); s.end != Ended {
		t.Fatalf("a quit after the end: end %v", s.end)
	}
	if s := steps(fresh(), EndDone{}); s.end != Ended {
		t.Fatalf("ended from outside: end %v", s.end)
	}
}

// A switch leaves only a running, started screen; while leaving a quit waits
// its turn; the write ends the run for the switch, a cancel runs on, and an
// end from outside ends it as a quit.
func TestASwitchLeavesThenEnds(t *testing.T) {
	if s := steps(fresh(), Switch{Identity: "s_b"}); s.end != Leaving || s.SwitchTo() != "s_b" {
		t.Fatalf("after a switch: end %v, to %q", s.end, s.SwitchTo())
	}
	for name, s := range map[string]State{
		"joining":      steps(New(map[Surface][]Anchor{text: bodiesOrder}, nil), Switch{Identity: "s_b"}),
		"quitting":     steps(fresh(), Quit{}, Switch{Identity: "s_b"}),
		"no session":   steps(fresh(), Switch{}),
		"cannot start": steps(New(map[Surface][]Anchor{text: bodiesOrder}, nil), StartDone{OK: false}, Switch{Identity: "s_b"}),
	} {
		if s.end == Leaving || s.SwitchTo() != "" {
			t.Errorf("%s: a switch began (end %v, to %q)", name, s.end, s.SwitchTo())
		}
	}
	s := steps(fresh(), Switch{Identity: "s_b"}, Quit{}, Switch{Identity: "s_c"})
	if s.end != Leaving || s.SwitchTo() != "s_b" {
		t.Errorf("a quit or a second switch while leaving changed it: end %v, to %q", s.end, s.SwitchTo())
	}
	if w := steps(s, SwitchWritten{}); w.end != Ended || w.SwitchTo() != "s_b" {
		t.Errorf("after the write: end %v, to %q", w.end, w.SwitchTo())
	}
	if c := steps(s, SwitchCancelled{}); c.end != Running || c.SwitchTo() != "" {
		t.Errorf("after a cancel: end %v, to %q", c.end, c.SwitchTo())
	}
	if o := steps(s, EndDone{}); o.end != Ended || o.SwitchTo() != "" {
		t.Errorf("ended from outside while leaving: end %v, to %q", o.end, o.SwitchTo())
	}
	if r := steps(fresh(), SwitchWritten{}, SwitchCancelled{}); r.end != Running {
		t.Errorf("a write or a cancel with no switch moved the end to %v", r.end)
	}
}

// The Chart's tab, the empty choice included, is put back when Details
// detaches; a tab chosen for another panel stays.
func TestDetailsPutsTheChartsTabBack(t *testing.T) {
	s := steps(fresh(), DetailsTab{Panel: PanelBodies, Tab: "timeline"},
		Attach{On: true, Restore: "", HasRestore: true}, DetailsTab{Panel: PanelChart, Tab: "timeline"},
		Attach{On: false})
	d := s.focus.Details
	if tab, ok := d.Tab[PanelChart]; !ok || tab != "" || d.HasRestore || d.Attached {
		t.Fatalf("after the detach: the Chart's tab %q (%v), restore pending %v, attached %v", tab, ok, d.HasRestore, d.Attached)
	}
	if d.Tab[PanelBodies] != "timeline" {
		t.Fatalf("the Bodies' tab: %q", d.Tab[PanelBodies])
	}
}

// A notice stays until its own end: the end of an earlier one leaves a later
// one shown.
func TestANoticeEndsOnlyAtItsOwnEnd(t *testing.T) {
	s := New(nil, nil)
	s, _ = Step(s, Notify{Text: "Defaults saved"})
	first := s.Notice().Gen
	s, _ = Step(s, Notify{Text: "Only Now can be saved. Move the cursor to Now."})
	s, _ = Step(s, NoticeOver{Gen: first})
	if got := s.Notice().Text; got != "Only Now can be saved. Move the cursor to Now." {
		t.Fatalf("the first notice's end ended the second: %q", got)
	}
	s, _ = Step(s, NoticeOver{Gen: s.Notice().Gen})
	if got := s.Notice().Text; got != "" {
		t.Errorf("the second notice's end left %q", got)
	}
}

// Unasked dims a landed surface, takes its cursor out of force, and a Want
// asks it again; a surface that waits or never landed is left as it is.
func TestAnUnaskedSurfaceIsDimmedUntilItIsAskedAgain(t *testing.T) {
	s := steps(fresh(), StartDone{OK: true}, Want{Surface: timeline, W: 1}, Answer{Surface: timeline, W: 1, OK: true, Items: []string{"a"}}, Unasked{Surface: timeline})
	if LookOf(s, timeline) != LookDimmed || Interactive(s, timeline) {
		t.Errorf("an unasked landed surface is drawn %v, interactive %v; want dimmed, not interactive", LookOf(s, timeline), Interactive(s, timeline))
	}
	if s2, _ := Step(s, MoveCursor{Surface: timeline, Row: 0, Item: "a"}); s2.surfaces[timeline].Cursor.Kind == Placed {
		t.Error("the cursor of an unasked surface moved")
	}
	s = steps(s, Want{Surface: timeline, W: 2})
	if s.surfaces[timeline].Unasked {
		t.Error("a Want left the surface unasked")
	}
	s = steps(s, Unasked{Surface: timeline})
	if s.surfaces[timeline].Unasked || s.surfaces[timeline].Content.Kind != Waiting {
		t.Errorf("Unasked changed a waiting surface: unasked %v, %v", s.surfaces[timeline].Unasked, s.surfaces[timeline].Content.Kind)
	}
	s = steps(s, Answer{Surface: timeline, W: 2, OK: true, Items: []string{"a"}})
	if LookOf(s, timeline) != LookBright {
		t.Errorf("the answer to the new want is drawn %v; want bright", LookOf(s, timeline))
	}
}
