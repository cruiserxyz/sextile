package keys

import (
	"slices"
	"testing"
)

// A lower-case letter derives its Ctrl key by one rule: ctrl+letter. A capital
// derives none; the letters the terminal owns are refused by Validate.
func TestCtrlKeyDerivesFromTheLetter(t *testing.T) {
	for _, l := range []string{"o", "s", "l", "z", "a", "b", "x", "y", "w", "p", "u", "h", "c", "m"} {
		if got, want := CtrlKey(l), "ctrl+"+l; got != want {
			t.Errorf("CtrlKey(%q) = %q, want %q", l, got, want)
		}
	}
	for _, l := range []string{"O", "L", "A", "Z", "", "oo", "1"} {
		if got := CtrlKey(l); got != "" {
			t.Errorf("CtrlKey(%q) = %q, want none", l, got)
		}
	}
}

// CommandCtrl is the Ctrl key only of a one-key lower-case row the terminal
// does not own.
func TestCommandCtrlRefusesWhatTheTerminalOwns(t *testing.T) {
	if k, ok := CommandCtrl(Command{Letter: "o"}); !ok || k != "ctrl+o" {
		t.Errorf("o: %q %v", k, ok)
	}
	for _, c := range []Command{{Letter: "h"}, {Letter: "c"}, {Letter: "O"}, {Letter: "c", Then: "d"}} {
		if k, ok := CommandCtrl(c); ok {
			t.Errorf("%+v gave %q", c, k)
		}
	}
}

// The table holds thirteen one-key rows in the menu's order, most used first, then
// the two-key row `c s`, the group named settings… (decision 0075: the
// settings popup, with no Ctrl key).
func TestCommandsTableShape(t *testing.T) {
	cs := Commands()
	if len(cs) != 14 {
		t.Fatalf("%d commands, want 14", len(cs))
	}
	var order string
	for _, c := range cs[:13] {
		order += c.Letter
		if c.Then != "" {
			t.Errorf("%q has a second key %q", c.Letter, c.Then)
		}
	}
	if order != "oslduzabxyeLt" {
		t.Errorf("order %q", order)
	}
	if r := cs[13]; r.Letter != "c" || r.Then != "s" || r.ID != BindingSettings || r.Word != "settings" || r.PrefixWord != "settings…" || r.Title != "Settings" || !r.Opens {
		t.Errorf("row 14 %+v, want c s opening Settings, the group named settings…", r)
	}
	if k, ok := CommandCtrl(cs[13]); ok {
		t.Errorf("c s has the Ctrl key %q", k)
	}
}

// The records make the main screen's entries: one for each command, with its
// Ctrl key where the terminal leaves it free, and a command placed on the
// main bar offered there by its chord, only while its place says so.
func TestCommandEntriesAreMadeFromTheRecords(t *testing.T) {
	es := CommandEntries()
	if len(es) != len(Commands()) {
		t.Fatalf("%d entries for %d records", len(es), len(Commands()))
	}
	for i, c := range Commands() {
		e := es[i]
		k, has := CommandCtrl(c)
		if c.ID == BindingSettings {
			k = ", c s"
		}
		if e.ID != c.ID || e.Title != c.Title || e.Opens != c.Opens || !e.Palette || e.BarKey != k || (len(e.Binding.Keys()) > 0) != has {
			t.Errorf("%q: entry %+v does not follow its record", c.Title, e)
		}
		if placed := c.ID == BindingSettings; e.Bar != placed || (e.BarWhen != nil) != placed {
			t.Errorf("%q: on the main bar %v, want %v", c.Title, e.Bar, placed)
		}
	}
	i := slices.IndexFunc(es, func(e BindingEntry) bool { return e.ID == BindingSettings })
	s := es[i]
	if s.BarWhen(Context{}) || !s.BarWhen(Context{Main: MainFacts{NoCity: true}}) {
		t.Error("Settings is not on the main bar exactly while there is no city")
	}
	if got := s.BarKeyFn(Context{Leader: LeaderFacts{Key: ";"}}); got != "; c s" {
		t.Errorf("the chord from the leader ; is %q", got)
	}
}

// A place gives its owner the command: the bar entry spells the chord from the
// configured leader, the owner offers it only where the record says so, and
// RunsIn follows the record.
func TestPlacesFollowTheRecords(t *testing.T) {
	e := PlaceEntry(OwnerLog, VariantDefault, BindingCopy)
	if e.ID != BindingCopy || e.Title != "Copy all" || !e.Bar || e.BarKeyFn(Context{Leader: LeaderFacts{Key: `\`}}) != `\ y` {
		t.Errorf("the Log's Copy entry %+v", e)
	}
	if e := PlaceEntry(OwnerDetails, VariantDefault, BindingCopy); e.Title != "Copy" || e.Group != GroupGlobal {
		t.Errorf("Details' Copy entry %+v", e)
	}
	if e := PlaceEntry(OwnerCity, VariantDefault, BindingCopy); e.Title != "" {
		t.Errorf("a place no record names gave an entry %+v", e)
	}
	if got := OfferedIn(OwnerConsole, VariantDefault); len(got) != 1 || got[0] != BindingCopy {
		t.Errorf("the console offers %v, want Copy", got)
	}
	if got := OfferedIn(OwnerDetails, VariantDefault); len(got) != 0 {
		t.Errorf("attached Details takes every chord and offers %v", got)
	}
	for _, o := range []Owner{OwnerMain, OwnerLog, OwnerConsole} {
		if !RunsIn(BindingCopy, o) {
			t.Errorf("Copy does not run in owner %d", o)
		}
	}
	if RunsIn(BindingCopy, OwnerCity) || RunsIn(BindingOpenCharts, OwnerLog) || !RunsIn(BindingLogConsole, OwnerLog) {
		t.Error("RunsIn does not follow the records")
	}
}
