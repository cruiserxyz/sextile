package sitting

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

var (
	berlin = location.PlaceInfo{Name: "Berlin", Country: "DE", Lat: 52.52, Lon: 13.4, TZ: "Europe/Berlin"}
	moon   = aspect.Object{Number: 2, Name: "Moon"}
	sun    = aspect.Object{Number: 1, Name: "Sun"}
)

func slotsAt(t *testing.T) *store.Slots {
	t.Helper()
	s, err := store.NewSlots(time.Date(2026, 11, 20, 2, 45, 0, 0, time.UTC), berlin)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestApply(t *testing.T) {
	s := New()
	if s.HasCharts() {
		t.Fatal("a new sitting has charts")
	}
	s = Apply(s, ChartsSetUp{Slots: slotsAt(t), Lens: question.Hellenistic})
	if !s.HasCharts() || s.Place() != berlin || s.Cursor() != 0 || len(s.Slots().All()) != 1 {
		t.Fatalf("the charts are not set up: %+v", s)
	}
}

// Nothing in a sitting is shared (decision 0041): not with the slots an action
// carried, not with what an accessor returned, not with an older sitting.
func TestNoAliasing(t *testing.T) {
	given := slotsAt(t)
	floating := len(given.All()) - 1
	given.MarkObject(floating, moon, true) // a mark before, so the map exists
	s := Apply(New(), ChartsSetUp{Slots: given})
	given.MarkObject(floating, moon, false)
	given.MarkObject(floating, sun, true)
	given.SetFloatingTime(time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC))
	if !s.Slots().ObjectSelected(floating, moon.Number) || s.Slots().ObjectSelected(floating, sun.Number) || s.Slots().Floating().Time.Year() == 2030 {
		t.Fatal("a change to the slots an action carried reached the sitting")
	}
	read := s.Slots()
	read.MarkObject(floating, moon, false)
	read.KeepMark(floating, "Vesta")
	if !s.Slots().ObjectSelected(floating, moon.Number) || len(s.Slots().KeptMarks(floating)) != 0 {
		t.Fatal("a change to the slots an accessor returned reached the sitting")
	}
	s = Apply(New(), ChartsSetUp{Slots: slotsAt(t)})
	older := s
	_ = Apply(s, SelectionToggled{Index: 0})
	if older.Slots().SlotSelected(0) {
		t.Fatal("a later action changed an older sitting")
	}
}

// parsed is this package's source, tests left out.
func parsed(t *testing.T) []*ast.File {
	t.Helper()
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", func(fi fs.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	var files []*ast.File
	for _, p := range pkgs {
		for _, f := range p.Files {
			files = append(files, f)
		}
	}
	return files
}

// Every type with the action method is named in Apply's switch: found from
// the source, not a list kept by hand.
func TestApplyNamesEveryAction(t *testing.T) {
	var actions, cases []string
	for _, f := range parsed(t) {
		ast.Inspect(f, func(n ast.Node) bool {
			fd, ok := n.(*ast.FuncDecl)
			if !ok {
				return true
			}
			if fd.Name.Name == "action" && fd.Recv != nil {
				typ := fd.Recv.List[0].Type
				if st, ok := typ.(*ast.StarExpr); ok {
					typ = st.X
				}
				actions = append(actions, typ.(*ast.Ident).Name)
			}
			if fd.Name.Name == "Apply" && fd.Recv == nil {
				ast.Inspect(fd.Body, func(n ast.Node) bool {
					if cc, ok := n.(*ast.CaseClause); ok {
						for _, e := range cc.List {
							if st, ok := e.(*ast.StarExpr); ok {
								e = st.X
							}
							if id, ok := e.(*ast.Ident); ok {
								cases = append(cases, id.Name)
							}
						}
					}
					return true
				})
			}
			return false
		})
	}
	if len(actions) < 2 {
		t.Fatalf("found only %v actions: the search is broken", actions)
	}
	for _, a := range actions {
		if !slices.Contains(cases, a) {
			t.Errorf("Apply does not name %s", a)
		}
	}
}

// Only Apply and New write a sitting's fields: no other function of this
// package assigns, increments or writes through one.
func TestOnlyApplyWrites(t *testing.T) {
	fields := map[string]bool{}
	files := parsed(t)
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			if ts, ok := n.(*ast.TypeSpec); ok && ts.Name.Name == "Sitting" {
				for _, fl := range ts.Type.(*ast.StructType).Fields.List {
					for _, nm := range fl.Names {
						fields[nm.Name] = true
					}
				}
			}
			return true
		})
	}
	if len(fields) < 5 {
		t.Fatalf("found only %v fields: the search is broken", fields)
	}
	writes := func(e ast.Expr) string {
		for {
			switch x := e.(type) {
			case *ast.SelectorExpr:
				if fields[x.Sel.Name] {
					return x.Sel.Name
				}
				e = x.X
			case *ast.IndexExpr:
				e = x.X
			case *ast.StarExpr:
				e = x.X
			default:
				return ""
			}
		}
	}
	for _, f := range files {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || (fd.Recv == nil && (fd.Name.Name == "Apply" || fd.Name.Name == "New")) || fd.Body == nil {
				continue
			}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				var lhs []ast.Expr
				switch x := n.(type) {
				case *ast.AssignStmt:
					lhs = x.Lhs
				case *ast.IncDecStmt:
					lhs = []ast.Expr{x.X}
				}
				for _, l := range lhs {
					if name := writes(l); name != "" {
						t.Errorf("%s writes the sitting's %s", fd.Name.Name, name)
					}
				}
				return true
			})
		}
	}
}

// A saved chart is applied only to the consultation that asked.
func TestSavedCharts(t *testing.T) {
	s := Apply(New(), ChartsSetUp{Slots: slotsAt(t)})
	start, id := s.Moment(), s.ID()
	if id == 0 || Apply(s, ChartsSetUp{Slots: slotsAt(t)}).ID() == id {
		t.Fatal("setting the charts up anew keeps the consultation's id")
	}
	chart := store.SessionChart{ID: "anna", Name: "Anna", When: start, Place: berlin}
	if n := Apply(s, ChartSaved{Chart: chart, Sitting: id}).Slots().AnchoredCount(); n != 1 {
		t.Fatalf("a saved chart added %d charts", n)
	}
	other := Apply(s, ChartsSetUp{Slots: slotsAt(t)})
	if n := Apply(other, ChartSaved{Chart: chart, Sitting: id}).Slots().AnchoredCount(); n != 0 {
		t.Fatalf("a chart saved under another consultation added %d charts", n)
	}
}

// Now's two moments and its flag: the target and the following flag move by
// StepTime, JumpTo and Now, the committed moment by MomentLanded alone.
func TestTargetMomentAndFollows(t *testing.T) {
	before := New()
	if !before.Target().IsZero() || before.FollowsClock() {
		t.Fatalf("before the charts: target %v, follows %v", before.Target(), before.FollowsClock())
	}
	for _, a := range []Action{StepTime{Unit: Day, By: 1, To: time.Now()}, JumpTo{At: time.Now()}, Now{At: time.Now()}, MomentLanded{At: time.Now()}} {
		if got := Apply(before, a); got.HasCharts() || !got.Target().IsZero() || got.FollowsClock() {
			t.Errorf("%T before the charts changed the sitting", a)
		}
	}
	s := Apply(New(), ChartsSetUp{Slots: slotsAt(t)})
	start := s.Moment()
	if !s.Target().Equal(start) || !s.FollowsClock() {
		t.Fatalf("at the start: target %v, follows %v; want %v and true", s.Target(), s.FollowsClock(), start)
	}
	day, jump, clock := start.AddDate(0, 0, 1), start.Add(90*time.Minute), start.Add(3*time.Hour)
	steps := []struct {
		name    string
		a       Action
		target  time.Time
		follows bool
	}{
		{"a step", StepTime{Unit: Day, By: 1, To: day}, day, false},
		{"a jump", JumpTo{At: jump}, jump, false},
		{"Now", Now{At: clock}, clock, true},
	}
	for _, c := range steps {
		got := Apply(s, c.a)
		if !got.Target().Equal(c.target) || got.FollowsClock() != c.follows {
			t.Errorf("%s: target %v follows %v, want %v %v", c.name, got.Target(), got.FollowsClock(), c.target, c.follows)
		}
		if !got.Moment().Equal(start) {
			t.Errorf("%s moved the committed moment to %v", c.name, got.Moment())
		}
	}
	// A step with no resolved moment changes nothing.
	if got := Apply(s, StepTime{Unit: Day, By: 1}); !got.Target().Equal(start) || !got.FollowsClock() {
		t.Errorf("a step with no moment: target %v follows %v", got.Target(), got.FollowsClock())
	}
	// Now after a step follows the clock again.
	moved := Apply(Apply(s, StepTime{Unit: Hour, By: -1, To: start.Add(-time.Hour)}), Now{At: clock})
	if !moved.FollowsClock() || !moved.Target().Equal(clock) {
		t.Errorf("Now after a step: target %v follows %v", moved.Target(), moved.FollowsClock())
	}
	// MomentLanded alone moves the committed moment, and leaves the target and
	// the flag.
	stepped := Apply(s, StepTime{Unit: Day, By: 1, To: day})
	landed := Apply(stepped, MomentLanded{At: day})
	if !landed.Moment().Equal(day) || !landed.Slots().Floating().Time.Equal(day) {
		t.Errorf("MomentLanded: the committed moment is %v, want %v", landed.Moment(), day)
	}
	if !landed.Target().Equal(day) || landed.FollowsClock() {
		t.Errorf("MomentLanded changed the target or the flag: %v %v", landed.Target(), landed.FollowsClock())
	}
	if !stepped.Moment().Equal(start) || !s.Moment().Equal(start) {
		t.Error("an action changed an older sitting")
	}
	// A new start follows the clock again, at its own moment.
	if again := Apply(stepped, ChartsSetUp{Slots: slotsAt(t)}); !again.FollowsClock() || !again.Target().Equal(start) {
		t.Errorf("the charts set up anew: target %v follows %v", again.Target(), again.FollowsClock())
	}
}

// chartFile is an anchored chart read from file name.
func chartFile(name string, when time.Time) store.SessionChart {
	return store.SessionChart{ID: name, Name: name, When: when, Place: berlin,
		Source: store.ChartSource{Kind: store.ChartKindFile, File: name + ".as"}}
}

// Opening charts: one file is one row (an open chart takes the file's record in
// place, keeping its selection), others are added above Now; the cursor goes to
// the chart opened; a landing under another consultation changes nothing.
func TestOpenSelectMoveRemove(t *testing.T) {
	s := Apply(New(), ChartsSetUp{Slots: slotsAt(t)})
	when := time.Date(1980, 5, 1, 12, 0, 0, 0, time.UTC)
	anna, ben := chartFile("anna", when), chartFile("ben", when)
	s = Apply(s, ChartOpened{Chart: anna, Sitting: s.ID()})
	s = Apply(s, ChartOpened{Chart: ben, Sitting: s.ID()})
	if s.Slots().AnchoredCount() != 2 || s.Cursor() != 1 {
		t.Fatalf("two charts opened: %d charts, cursor %d", s.Slots().AnchoredCount(), s.Cursor())
	}
	if Apply(s, ChartOpened{Chart: chartFile("cleo", when), Sitting: s.ID() + 99}).Slots().AnchoredCount() != 2 {
		t.Fatal("a chart opened under another consultation was added")
	}
	s = Apply(s, SelectionToggled{Index: 0})
	edited := anna
	edited.Name = "Anna B."
	s = Apply(s, ChartOpened{Chart: edited, Sitting: s.ID()})
	if s.Slots().AnchoredCount() != 2 || s.Cursor() != 0 || s.Slots().All()[0].Chart.Name != "Anna B." || !s.Slots().SlotSelected(0) {
		t.Fatalf("an open chart opened again was not taken in place: cursor %d, %+v", s.Cursor(), s.Slots().All()[0])
	}
	s = Apply(s, ChartMoved{Index: 0, By: 1})
	if s.Slots().All()[1].Chart.Name != "Anna B." || s.Cursor() != 1 || !s.Slots().SlotSelected(1) {
		t.Fatalf("a moved chart: cursor %d, order %q, %q", s.Cursor(), s.Slots().All()[0].Chart.Name, s.Slots().All()[1].Chart.Name)
	}
	if Apply(s, ChartMoved{Index: 1, By: 1}).Slots().All()[1].Chart.Name != "Anna B." {
		t.Fatal("a chart moved below Now")
	}
	s = Apply(s, CursorTo{Index: 2})
	// Index 0 now holds ben: the removal names anna, so anna goes
	s = Apply(s, ChartRemoved{Index: 0, Chart: edited, Sitting: s.ID()})
	if s.Slots().AnchoredCount() != 1 || s.Slots().All()[0].Chart.Name != "ben" || s.Cursor() != 1 {
		t.Fatalf("removing anna by name: %d charts, cursor %d", s.Slots().AnchoredCount(), s.Cursor())
	}
	s = Apply(s, ChartReplaced{Was: ben, Chart: chartFile("ben", when.AddDate(1, 0, 0)), Sitting: s.ID()})
	if got := s.Slots().All()[0].Time.Year(); got != 1981 {
		t.Fatalf("a replaced chart's moment is %d", got)
	}
}

// Seven selections are refused: at most six slots are selected.
func TestSelectionCap(t *testing.T) {
	s := Apply(New(), ChartsSetUp{Slots: slotsAt(t)})
	when := time.Date(1980, 5, 1, 12, 0, 0, 0, time.UTC)
	for _, n := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		s = Apply(s, ChartOpened{Chart: chartFile(n, when), Sitting: s.ID()})
	}
	for i := 0; i < 7; i++ {
		s = Apply(s, SelectionToggled{Index: i})
	}
	if n := s.Slots().SelectedCount(); n != store.MaxSelectedSlots {
		t.Fatalf("%d slots selected", n)
	}
}

// A quit writes the charts in order with their selection and marks, and Now's,
// the frame records, the drawn set, the aspects and the view the sitting
// holds, and keeps every other field of the session as the handle holds it.
func TestToWriteKeepsEveryOtherField(t *testing.T) {
	when := time.Date(1980, 5, 1, 12, 0, 0, 0, time.UTC)
	s := Apply(New(), ChartsSetUp{Slots: slotsAt(t), Frames: []store.FrameRecord{{File: "anna.as"}}, DrawnKept: []string{"Sun", "Vesta"}, BodiesOwn: true})
	s = Apply(s, ChartOpened{Chart: chartFile("anna", when), Sitting: s.ID()})
	s = Apply(s, ChartOpened{Chart: chartFile("ben", when), Sitting: s.ID()})
	s = Apply(s, SelectionToggled{Index: 1})
	s = Apply(s, SelectionToggled{Index: 2})
	current := store.Session{Version: 2, Name: "consult", Drawn: []string{"Sun", "Vesta"}, Actions: []string{"Open chart"},
		Frames: []store.FrameRecord{{File: "anna.as"}}}
	out := s.ToWrite(current)
	if out.Version != 2 || out.Name != "consult" || !slices.Equal(out.Drawn, current.Drawn) || !slices.Equal(out.Actions, current.Actions) || len(out.Frames) != 1 {
		t.Fatalf("fields this step does not use were changed: %+v", out)
	}
	if len(out.Slots) != 2 || out.Slots[0].Chart.Name != "anna" || out.Slots[0].Selected || !out.Slots[1].Selected || !out.FloatingSelected {
		t.Fatalf("the charts written: %+v, Now selected %v", out.Slots, out.FloatingSelected)
	}
	if before := Apply(New(), ChartsSetUp{Slots: slotsAt(t)}).ToWrite(current); before.Name != "consult" {
		t.Fatal("no charts opened, and the session changed")
	}
}

// compared is a sitting with `anchored` charts open, every one selected, Now
// selected or not, the comparison chosen by the selections themselves, and the
// cursor on row cursor (an arrival).
func compared(t *testing.T, anchored int, now bool, cursor int) Sitting {
	t.Helper()
	when := time.Date(1980, 5, 1, 12, 0, 0, 0, time.UTC)
	s := Apply(New(), ChartsSetUp{Slots: slotsAt(t)})
	for i := range anchored {
		s = Apply(s, ChartOpened{Chart: chartFile(fmt.Sprintf("c%d", i+1), when.AddDate(i, 0, 0)), Sitting: s.ID()})
	}
	rows := anchored
	if now {
		rows++
	}
	for i := range rows {
		s = Apply(Apply(s, CursorTo{Index: i}), SelectionToggled{Index: i})
	}
	return Apply(s, CursorTo{Index: cursor})
}

// pairNumerals spells the active pair as `<right> in <left>`, or "own".
func pairNumerals(s Sitting) string {
	sc := s.Scene()
	if sc.Pair == nil {
		return "own"
	}
	return fmt.Sprintf("%d in %d", sc.Numeral(sc.Pair.Right), sc.Numeral(sc.Pair.Left))
}

// stripOf is the comparison's tabs, the own tab first, numerals as digits.
func stripOf(s Sitting) string {
	sc := s.Scene()
	parts := []string{"Aspects"}
	for _, p := range sc.Pairs {
		parts = append(parts, fmt.Sprintf("%d in %d", sc.Numeral(p.Right), sc.Numeral(p.Left)))
	}
	return strings.Join(parts, "|")
}

// wantStrip is the strip the rule gives, spelled from the selection alone: on
// ①'s row the own tab and every pair with ①; on another row the own tab and
// that row's pair with ①.
func wantStrip(row, selected int) string {
	if row == 0 {
		parts := []string{"Aspects"}
		for k := 2; k <= selected; k++ {
			parts = append(parts, fmt.Sprintf("%d in 1", k))
		}
		return strings.Join(parts, "|")
	}
	return fmt.Sprintf("Aspects|%d in 1", row+1)
}

func baseName(s Sitting) string {
	if b := s.Scene().Baseline; b != nil {
		return b.Chart.Name
	}
	return ""
}

// The base stays ① while the cursor walks every row (UI rule B5, decision
// 0064; old base_stays_test.go TestBaseStaysWhileTheCursorWalks): on a chart's
// row the tab is that chart in ①, arriving on ①'s row shows ①'s own aspects,
// and its strip offers every pair with ①.
func TestBaseStaysWhileTheCursorWalks(t *testing.T) {
	for _, anchored := range []int{2, 3, 4} {
		for _, now := range []bool{false, true} {
			t.Run(fmt.Sprintf("%d charts, now %v", anchored, now), func(t *testing.T) {
				s := compared(t, anchored, now, 0)
				selected := anchored
				if now {
					selected++
				}
				rows := len(s.Slots().All())
				var walk []int
				for i := 0; i < rows; i++ {
					walk = append(walk, i)
				}
				for i := rows - 1; i >= 0; i-- {
					walk = append(walk, i)
				}
				for _, row := range walk {
					s = Apply(s, CursorTo{Index: row})
					if baseName(s) != "c1" {
						t.Fatalf("row %d: the base moved off ① to %q", row, baseName(s))
					}
					sc := s.Scene()
					if !sc.Comparing {
						if row != anchored || now {
							t.Fatalf("row %d: no comparison", row)
						}
						continue // an unselected Now shows its own chart
					}
					if row == 0 {
						if got := pairNumerals(s); got != "own" {
							t.Fatalf("arriving on ①: the tab is %q, want ①'s own aspects", got)
						}
					} else if got, want := pairNumerals(s), fmt.Sprintf("%d in 1", row+1); got != want || sc.Pair.Left != sc.Baseline || sc.Frame != sc.Baseline {
						t.Fatalf("row %d: the tab is %q, want %q in ①", row, got, want)
					}
					if got, want := stripOf(s), wantStrip(row, selected); got != want {
						t.Fatalf("row %d: the strip is %q, want %q", row, got, want)
					}
				}
			})
		}
	}
}

// Now follows the same rule: "now in ①" on Now's row, and one of the tabs on
// ①'s row (old TestBaseStaysNowFollowsTheSameRule).
func TestBaseStaysNowFollowsTheSameRule(t *testing.T) {
	s := compared(t, 1, true, 1)
	if got := pairNumerals(s); got != "2 in 1" || !s.Scene().Pair.Right.Floating {
		t.Errorf("on Now's row the tab is %q, want now in ①", got)
	}
	s = Apply(s, CursorTo{Index: 0})
	if got := stripOf(s); got != "Aspects|2 in 1" {
		t.Errorf("on ①'s row the strip is %q, want the own tab and now in ①", got)
	}
	s = Apply(s, PairChosen{Step: +1})
	if p := s.Scene().Pair; p == nil || !p.Right.Floating {
		t.Errorf("the tab key on ①'s row did not pick now in ①: %+v", p)
	}
}

// Reordering makes the new upper chart the base; deselecting ① makes the next
// selected chart ①, and the comparison stays (old
// TestBaseStaysFollowsOrderAndSelection).
func TestBaseStaysFollowsOrderAndSelection(t *testing.T) {
	s := compared(t, 3, false, 1)
	s = Apply(s, ChartMoved{Index: 1, By: -1})
	if sc := s.Scene(); baseName(s) != "c2" || len(sc.Pairs) != 2 || sc.Pairs[0].Left != sc.Baseline || sc.Pairs[1].Left != sc.Baseline {
		t.Fatalf("after K the base is %q, pairs %+v", baseName(s), sc.Pairs)
	}
	if got := pairNumerals(s); got != "own" {
		t.Errorf("after K the cursor is on ① and the tab is %q, want its own aspects", got)
	}
	s = Apply(s, SelectionToggled{Index: 0}) // ① deselected with the cursor on it
	if baseName(s) != "c1" {
		t.Fatalf("after deselecting ① the base is %q, want the next selected chart", baseName(s))
	}
	s = Apply(s, CursorTo{Index: 1})
	if sc := s.Scene(); !sc.Comparing || len(sc.Pairs) != 1 || sc.Pairs[0].Left.Chart.Name != "c1" {
		t.Fatalf("on the new ①'s row: comparing %v, pairs %+v", sc.Comparing, sc.Pairs)
	}
	s = Apply(s, CursorTo{Index: 2})
	if p := s.Scene().Pair; p == nil || p.Left.Chart.Name != "c1" {
		t.Errorf("the pair on the third chart's row is %+v, want it read in the new ①", p)
	}
}

// On another row the tab keys switch between its pair with ① and its own
// aspects; no pair with another base is offered, and the base never moves
// (old TestBaseStaysTabKeysOnAnotherRow).
func TestBaseStaysTabKeysOnAnotherRow(t *testing.T) {
	s := compared(t, 4, true, 2)
	if got := stripOf(s); got != "Aspects|3 in 1" {
		t.Fatalf("the strip is %q, want the own tab and the one pair with ①", got)
	}
	for _, want := range []string{"own", "3 in 1", "own"} {
		s = Apply(s, PairChosen{Step: +1})
		if got := pairNumerals(s); got != want || baseName(s) != "c1" {
			t.Fatalf("after a tab key the tab is %q with base %q, want %q in c1", got, baseName(s), want)
		}
	}
	s = Apply(s, PairChosen{Step: -1})
	if got := pairNumerals(s); got != "3 in 1" {
		t.Errorf("`[` gave %q, want \"3 in 1\"", got)
	}
}

// On ①'s row the tab keys walk ①'s own aspects and every pair with ①. A pair
// picked there holds while the cursor stays on the row, and the next arrival
// shows ①'s own aspects again (old TestBaseStaysTabKeysWalkThePairsOnTheBaseRow).
func TestBaseStaysTabKeysWalkThePairsOnTheBaseRow(t *testing.T) {
	s := compared(t, 3, true, 0)
	for _, want := range []string{"2 in 1", "3 in 1", "4 in 1", "own"} {
		s = Apply(s, PairChosen{Step: +1})
		if got := pairNumerals(s); got != want || baseName(s) != "c1" {
			t.Fatalf("the tab key walked to %q with base %q, want %q", got, baseName(s), want)
		}
	}
	s = Apply(Apply(s, PairChosen{Step: +1}), PairChosen{Step: +1})
	if got := pairNumerals(s); got != "3 in 1" {
		t.Fatalf("fixture: picked %q", got)
	}
	// Deselecting another chart, or the cursor put on the row it is on, is not
	// an arrival here.
	s = Apply(Apply(s, SelectionToggled{Index: 3}), CursorTo{Index: 0})
	if got := pairNumerals(s); got != "3 in 1" {
		t.Errorf("the pick did not hold while the cursor stayed: %q", got)
	}
	s = Apply(Apply(s, CursorTo{Index: 1}), CursorTo{Index: 0})
	if got := pairNumerals(s); got != "own" {
		t.Errorf("the next arrival on ①'s row shows %q, want ①'s own aspects", got)
	}
}

// On ①'s row the frame is the cursor's own chart, with a pair picked or not:
// Bodies there has no second house column. On any other row with the pair
// chosen the frame is ① (old TestBaseStaysBodiesOnTheBaseRowHaveOneHouseColumn).
func TestBaseStaysFrameOnTheBaseRowIsItsOwn(t *testing.T) {
	s := compared(t, 3, false, 2)
	if sc := s.Scene(); sc.Frame == sc.Cursor || sc.Frame != sc.Baseline {
		t.Fatal("fixture: a chart read in ① is framed by itself")
	}
	on := Apply(s, CursorTo{Index: 0})
	if sc := on.Scene(); sc.Frame != sc.Cursor || !sc.OnBaseRow() {
		t.Error("①'s row is framed by another chart")
	}
	picked := Apply(on, PairChosen{Step: +1})
	if sc := picked.Scene(); sc.Pair == nil || sc.Frame != sc.Cursor {
		t.Error("①'s row with a pair picked is framed by another chart")
	}
}

// Selecting the second chart opens the comparison on its pair; a session set
// up anew starts on the chart's own tab, the comparison still there; the scene
// is a clone (decision 0041).
func TestTheComparisonOpensAndStartsAnew(t *testing.T) {
	s := compared(t, 1, true, 1)
	if got := pairNumerals(s); got != "2 in 1" {
		t.Fatalf("selecting Now beside ① opened %q, want now in ①", got)
	}
	again := Apply(s, ChartsSetUp{Slots: s.Slots(), Cursor: 1})
	if sc := again.Scene(); !sc.Comparing || sc.Pair != nil {
		t.Errorf("set up anew: comparing %v, pair %+v, want the comparison on its own tab", sc.Comparing, sc.Pair)
	}
	sc := s.Scene()
	sc.Slots.SetSlotSelected(0, false)
	sc.Slots.SetFloatingTime(time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC))
	if !s.Slots().SlotSelected(0) || s.Slots().Floating().Time.Year() == 2030 {
		t.Error("a change to a scene's slots reached the sitting")
	}
	if alone := Apply(s, SelectionToggled{Index: 1}).Scene(); alone.Comparing || len(alone.Shown) != 1 {
		t.Errorf("one chart left selected and the scene still compares: %+v", alone)
	}
}

// Of two charts of one file, a replacement takes the one it names exactly.
func TestAReplacementTakesTheChartItNames(t *testing.T) {
	when := time.Date(1980, 5, 1, 12, 0, 0, 0, time.UTC)
	slots := slotsAt(t)
	anna := chartFile("anna", when)
	beth := anna
	beth.Name = "Beth"
	for _, c := range []store.SessionChart{anna, beth} {
		if err := slots.AddAnchored(c, c.When, c.Place); err != nil {
			t.Fatal(err)
		}
	}
	s := Apply(New(), ChartsSetUp{Slots: slots})
	copied := beth
	copied.Source.File = "c_1.as"
	s = Apply(s, ChartReplaced{Was: beth, Chart: copied, Sitting: s.ID()})
	all := s.Slots().All()
	if all[0].Chart.Name != "anna" || all[0].Chart.Source.File != "anna.as" || all[1].Chart.Source.File != "c_1.as" {
		t.Errorf("after Beth's replacement: %s %s, %s %s", all[0].Chart.Name, all[0].Chart.Source.File, all[1].Chart.Name, all[1].Chart.Source.File)
	}
}

// A mark carries the state it sets: marking twice is marking once, an unmark
// of an unmarked body changes nothing, and a mark on one chart is that chart's
// alone.
func TestBodyMarkedSetsTheMarkItCarries(t *testing.T) {
	s := Apply(New(), ChartsSetUp{Slots: slotsAt(t)})
	floating := len(s.Slots().All()) - 1
	once := Apply(s, BodyMarked{Index: floating, Object: moon, Marked: true})
	twice := Apply(once, BodyMarked{Index: floating, Object: moon, Marked: true})
	if !once.Slots().ObjectSelected(floating, moon.Number) || !reflect.DeepEqual(once.Slots().SelectedObjects(floating), twice.Slots().SelectedObjects(floating)) {
		t.Fatalf("marking twice is not marking once: %v, %v", once.Slots().SelectedObjects(floating), twice.Slots().SelectedObjects(floating))
	}
	if s.Slots().HasMarks(floating) {
		t.Fatal("the mark reached the sitting it was applied to")
	}
	off := Apply(twice, BodyMarked{Index: floating, Object: moon, Marked: false})
	if off.Slots().HasMarks(floating) {
		t.Fatal("an unmark left the Moon marked")
	}
	if again := Apply(off, BodyMarked{Index: floating, Object: moon, Marked: false}); again.Slots().HasMarks(floating) {
		t.Fatal("an unmark of an unmarked body marked it")
	}
	if bad := Apply(once, BodyMarked{Index: 99, Object: sun, Marked: true}); bad.Slots().ObjectSelected(floating, sun.Number) {
		t.Fatal("a mark on a chart that is not there landed elsewhere")
	}
}
