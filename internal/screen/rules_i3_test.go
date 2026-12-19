package screen

import (
	"strings"
	"testing"

	"github.com/cruiserxyz/sextile/internal/ui/panel"
)

// I3 holds after Enter on a sky aspect row: the lit cell is drawn in
// Aspects, and is the row's. Its reading fails by name for a frame that draws
// no lit cell, one that lights another cell, and one that does not show the
// cell where it is listed.
func TestTheLitCellIsInViewAfterEnter(t *testing.T) {
	d, _ := enteredScreen(t)
	d.key("enter")
	frame, log, err := drawnSafely(d.m)
	if err != nil {
		t.Fatal(err)
	}
	if said := d.m.litOutOfView(frame, log); said != "" {
		t.Errorf("I3 broken after Enter: %s", said)
	}
	for _, b := range d.m.BrokenRules(d.m, nil) {
		if b.Rule == "I3" {
			t.Errorf("BrokenRules says I3 after Enter: %s", b.Said)
		}
	}

	at := -1
	for i, c := range log.aspects {
		if c.Lit {
			at = i
		}
	}
	if at < 0 {
		t.Fatal("no cell is listed lit after Enter")
	}
	for _, c := range []struct {
		name, want string
		edit       func(*panel.AspectCell)
	}{
		{"the cell drawn unlit", "does not draw its cell", func(c *panel.AspectCell) { c.Lit = false }},
		{"another cell lit", "not the entered row's cell", func(c *panel.AspectCell) { c.First = c.Second }},
		{"the cell elsewhere", "not where Aspects lists it", func(c *panel.AspectCell) { c.Line++ }},
	} {
		edited := &drawnLog{aspects: append([]panel.AspectCell(nil), log.aspects...)}
		c.edit(&edited.aspects[at])
		if got := d.m.litOutOfView(frame, edited); !strings.Contains(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	if got := d.m.litOutOfView(frame, &drawnLog{}); !strings.Contains(got, "does not draw its cell") {
		t.Errorf("no cell listed: %q, want the break", got)
	}
}
