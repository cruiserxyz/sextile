package screen

import (
	"context"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/rules"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/features/templatetab"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/templates"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
)

// The body template's Details tab (step 8), on the real program.

const venusTab = TabID(tabTemplatePrefix + "body-inferior-planet")

// onVenus is the restored screen with Bodies in focus and its cursor on
// Venus, the template's tab chosen and its lines landed.
func onVenus(t *testing.T) *driver {
	t.Helper()
	return onVenusIn(t, "")
}

// onVenusIn is onVenus with the sitting's view named view first.
func onVenusIn(t *testing.T, view string) *driver {
	t.Helper()
	d := startRestored(t)
	if view != "" {
		d.m.sit = sitting.Apply(d.m.sit, sitting.ViewChosen{Name: view})
	}
	d.key("3")
	for range 20 {
		f := d.m.textFrame
		if o, ok := panel.ObjectAtCursor(f.Positions, f.Cusps, d.m.bodiesCursor()); ok && o.Name == "Venus" {
			break
		}
		d.key("down")
	}
	tabs := d.m.detailsTabs()
	if len(tabs) != 2 || tabs[1].ID != venusTab || tabs[1].Title != "Details" {
		t.Fatalf("on Venus Details offers %+v", tabs)
	}
	d.m = d.m.withDetailsTab(PanelBodies, venusTab).reask()
	d.settle()
	if _, ok := door.Answer[templatetab.Lines](d.m.facts(), templatetab.Surface); !ok {
		t.Fatal("the template's lines did not land")
	}
	return d
}

// detailsText is Details' body as drawn, plain.
func detailsText(d *driver) string {
	r := d.m.layout().rects[PanelDetails]
	lines := strings.Split(ansi.Strip(d.m.View()), "\n")
	var out []string
	for _, ln := range lines[r.y+1 : r.y+r.h-1] {
		out = append(out, strings.TrimSpace(strings.Trim(ansi.Cut(ln, r.x, r.x+r.w), "│┃")))
	}
	return strings.Join(out, "\n")
}

// With Bodies on Venus, Details offers the tab "Details" and draws the
// template's lines; off Venus the tab is gone.
func TestVenusHasTheTemplatesTab(t *testing.T) {
	d := onVenus(t)
	body := detailsText(d)
	for _, want := range []string{"elongation", "magnitude", "inner conjunction"} {
		if !strings.Contains(body, want) {
			t.Errorf("the tab draws no %q:\n%s", want, body)
		}
	}
	d.key("up")
	if tabs := d.m.detailsTabs(); len(tabs) != 1 {
		t.Errorf("off Venus Details offers %+v", tabs)
	}
}

// The jump door: a line's moment, read as the tab rendered it, handed to the
// jump path, lands Now there.
func TestALinesMomentLandsNowThere(t *testing.T) {
	d := onVenusIn(t, "a test view")
	l, _ := door.Answer[templatetab.Lines](d.m.facts(), templatetab.Surface)
	var at templates.Line
	for _, ln := range l.Rendered() {
		if !ln.At.IsZero() {
			at = ln
			break
		}
	}
	if at.At.IsZero() {
		t.Fatal("no line carries the moment of its fact")
	}
	if at.View != d.m.sit.View() || at.View == "" {
		t.Errorf("the line's view is %q, the sitting's %q", at.View, d.m.sit.View())
	}
	next, _ := d.m.applyKey(door.ActOf(func(a *door.Act) { a.Sitting(sitting.JumpTo{At: at.At}) }))
	d.m = next.(Model)
	d.settle()
	if !d.m.sit.Moment().Equal(at.At) {
		t.Errorf("the jump to %q landed Now at %v, want %v", at.Label+" "+at.Value, d.m.sit.Moment(), at.At)
	}
}

// The rule door: a rule file added through the program's loader, over a
// measure the program computes and with its own terms, shows its evaluated
// line in the tab; no Go changes.
func TestARuleFileShowsItsLineInTheTab(t *testing.T) {
	fsys := fstest.MapFS{}
	copyDir(t, fsys, "../rules")
	copyDir(t, fsys, "../templates")
	fsys["wide.yaml"] = &fstest.MapFile{Data: []byte(`rule: test.wide
kind: within
measure: elongation.lon.abs
verdict: wide-yes
otherwise: wide-no
rows:
  - id: test.wide/180
    label: anywhere
    threshold: 180°
    inclusive: yes
    citation:
      author: Ptolemy
      work: This test
      edition: 2026
      locator: here
    grade: primary
terms:
  - id: wide-yes
    display: whole circle
    grade: plain
  - id: wide-no
    display: outside the circle
    grade: plain
`)}
	md := string(fsys["body-inferior-planet.md"].Data)
	fsys["body-inferior-planet.md"] = &fstest.MapFile{Data: []byte(strings.Replace(md, "{rule:solar.cazimi}\n", "{rule:solar.cazimi}\n{rule:test.wide}\n", 1))}
	set, err := rules.LoadFS(fsys)
	if err != nil {
		t.Fatal(err)
	}
	ts, err := templates.LoadFS(fsys, templatetab.Registry{}, set)
	if err != nil {
		t.Fatal(err)
	}
	was := shippedTemplate
	shippedTemplate = templatetab.Config{Text: surfaceText, Templates: ts, Rules: set}
	t.Cleanup(func() { shippedTemplate = was })
	d := onVenus(t)
	if body := detailsText(d); !strings.Contains(body, "whole circle") {
		t.Errorf("the rule's line is not in the tab:\n%s", body)
	}
}

// copyDir puts the files of the package directory dir into fsys.
func copyDir(t *testing.T, fsys fstest.MapFS, dir string) {
	t.Helper()
	src := os.DirFS(dir)
	err := fs.WalkDir(src, ".", func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() || strings.HasSuffix(p, ".go") {
			return err
		}
		b, err := fs.ReadFile(src, p)
		fsys[p] = &fstest.MapFile{Data: b}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The cycle search (about two seconds) is made once for its 13-year span:
// two day steps on the template's tab hand the facts the held search, and
// make none of their own (Sprint IIa item 2c).
func TestTheCycleSearchIsReusedAcrossSteps(t *testing.T) {
	var searched, reused int
	var cycleRan []string
	was := bodyFacts
	bodyFacts = func(ctx context.Context, req question.BodyFactsRequest) (question.BodyFactsResult, error) {
		if req.Cycle == nil {
			searched++
			res, err := was(ctx, req)
			cycleRan = res.Cycle.Commands
			return res, err
		}
		reused++
		return was(ctx, req)
	}
	t.Cleanup(func() { bodyFacts = was })
	d := onVenus(t)
	if searched != 1 {
		t.Fatalf("fixture: the tab made %d cycle searches, want 1", searched)
	}
	d.key("d")
	d.settle()
	d.key("d")
	d.settle()
	if searched != 1 || reused != 2 {
		t.Errorf("two day steps: %d cycle searches in all and %d reused, want 1 and 2", searched, reused)
	}
	l, ok := door.Answer[templatetab.Lines](d.m.facts(), templatetab.Surface)
	if !ok {
		t.Fatal("after the steps the template's lines are gone")
	}
	// the reused cycle is still what the lines were made from
	if len(cycleRan) == 0 || len(l.Calls()) <= len(cycleRan) || !slices.Equal(l.Calls()[:len(cycleRan)], cycleRan) {
		t.Errorf("after the steps the lines name the calls %q, want the cycle search's %q first, then the Sun pair's", l.Calls(), cycleRan)
	}
}
