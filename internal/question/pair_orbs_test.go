package question_test

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/panel"
	"github.com/cruiserxyz/sextile/internal/ui/term"
)

// plainStyle draws no colour.
type plainStyle struct{ term.Style }

func (plainStyle) UseColor() bool { return false }
func (plainStyle) UseASCII() bool { return false }

// pairLine is a row of Astrolog's list between two charts: its number, the
// first name's last seven cells, the aspect, the second's ten, the orb and
// whether it is applying.
var pairLine = regexp.MustCompile(`(?m)^ *(\d+): (.{7}) .[A-Z][a-z]{2}. (\S{3}) with .[A-Z][a-z]{2}. (.{10}) *- orb: ([as]) *(\d+)°(\d\d)'`)

// pairFaults says each cell of a pair's Aspects list, drawn whole, that is not
// Astrolog's line of its number: the two bodies on their own sides, the
// aspect, the orb to the minute, and beside Now applying or separating. It
// returns how many cells it compared.
func pairFaults(c question.OverlayAspects, synastry bool, cells []panel.AspectCell) (int, []string) {
	lines := pairLine.FindAllStringSubmatch(c.Report, -1)
	if len(lines) != len(cells) {
		return 0, []string{fmt.Sprintf("%d cells drawn, Astrolog lists %d aspects", len(cells), len(lines))}
	}
	cut := func(s string, n int) string { return strings.TrimSpace(s[:min(len(s), n)]) }
	var faults []string
	for _, cell := range cells {
		l := lines[cell.Rank]
		// a cell prints the cursor's body first: chart 1 of -r0, chart 2 of -rt
		one, two := cell.First.Name, cell.Second.Name
		orb := "(" + l[6] + "°" + l[7] + "')"
		if !synastry {
			one, two = two, one
			orb = strings.TrimSuffix(orb, ")") + strings.ToUpper(l[5]) + ")"
		}
		if l[1] != fmt.Sprint(cell.Rank+1) || cut(one, 7) != strings.TrimSpace(l[2]) || l[3] != cell.Kind.Abbrev || cut(two, 10) != strings.TrimSpace(l[4]) || !strings.HasSuffix(cell.Text, orb) {
			faults = append(faults, fmt.Sprintf("%s %s %s drawn %q, Astrolog's line is %q", cell.First.Name, cell.Kind.Abbrev, cell.Second.Name, cell.Text, l[0]))
		}
	}
	return len(cells), faults
}

// Every orb between two shown charts is Astrolog's, to the minute: the
// recordings' charts, each with each other and with Now in every month of a
// year, the lists drawn whole. A minute more or less fails by name.
func TestEveryOrbBetweenTwoChartsIsAstrologs(t *testing.T) {
	if _, err := exec.LookPath("astrolog"); err != nil {
		t.Skip("astrolog not on PATH")
	}
	files, err := filepath.Glob("../astrolog/testdata/charts/*-*.as")
	if err != nil || len(files) < 5 {
		t.Fatalf("the recordings' charts: %v, %v", files, err)
	}
	lens := question.Hellenistic
	place := location.PlaceInfo{Name: "Berlin", Country: "DE", Lat: 52.52, Lon: 13.4, TZ: "Europe/Berlin"}
	charts := map[string]store.AnchorChart{}
	for _, f := range files {
		src := store.ChartSource{Kind: store.ChartKindFile, File: filepath.Base(f)}
		p, err := question.ResolvePickedChartIn(context.Background(), filepath.Dir(f), store.NamedChart{Source: src})
		if err != nil {
			t.Fatal(err)
		}
		charts[src.File] = store.AnchorChart{When: p.When, Place: p.Place, Label: p.Label, Record: p.Record}
	}
	checked := map[bool]int{}
	var last struct {
		c        question.OverlayAspects
		synastry bool
		cells    []panel.AspectCell
	}
	check := func(name string, synastry bool, c question.OverlayAspects, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var cells []panel.AspectCell
		panel.RenderAspectsTabCross(panel.AspectsBag{Cross: c.Aspects, CrossStyles: c.AspectStyles, Synastry: synastry, Settled: true, Listed: &cells}, 60, len(c.Aspects)+1, plainStyle{})
		n, faults := pairFaults(c, synastry, cells)
		checked[synastry] += n
		for _, f := range faults {
			t.Errorf("%s: %s", name, f)
		}
		if n > 0 {
			last.c, last.synastry, last.cells = c, synastry, cells
		}
	}
	for file, base := range charts {
		for other, cursor := range charts {
			if other != file {
				c, err := question.SynastryCrossAspects(context.Background(), lens, base, cursor)
				check(other+" in "+file, true, c, err)
			}
		}
		for month := range 12 {
			now := time.Date(2026, time.Month(month+1), 3+2*month, month*2, 17, 0, 0, time.UTC)
			c, err := question.OverlayCrossAspects(context.Background(), lens, base, now, place)
			check(now.Format(time.DateTime)+" in "+file, false, c, err)
		}
	}
	t.Logf("%d orbs of two charts and %d of a chart and Now are Astrolog's", checked[true], checked[false])
	if checked[true] < 1000 || checked[false] < 1000 {
		t.Errorf("too few orbs compared: %v", checked)
	}
	// The control: one orb a minute off is named.
	off := append([]panel.AspectCell(nil), last.cells...)
	minute := strings.Index(off[0].Text, "'") - 1
	digit := off[0].Text[minute]
	off[0].Text = off[0].Text[:minute] + string('0'+(digit-'0'+1)%10) + off[0].Text[minute+1:]
	if _, faults := pairFaults(last.c, last.synastry, off); len(faults) != 1 || !strings.HasPrefix(faults[0], off[0].First.Name+" ") {
		t.Errorf("an orb a minute off: %v", faults)
	}
}
