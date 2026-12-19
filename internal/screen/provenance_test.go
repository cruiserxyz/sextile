package screen

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// positionShape is a drawn position: sign, degrees and minutes.
var positionShape = regexp.MustCompile(`^[A-Z][a-z]{2} [ 0-9][0-9]°[0-5][0-9]'$`)

// drawnChecked draws d's screen and checks every listed value against the
// frame: its text stands where it says, it names its object and carries a
// command. It returns the values.
func drawnChecked(t *testing.T, d *driver) []DrawnValue {
	t.Helper()
	if d.m.drawn == nil {
		d.m.drawn = &drawnLog{}
	}
	lines := strings.Split(ansi.Strip(d.m.View()), "\n")
	vs := d.m.Drawn()
	for _, v := range vs {
		if v.Y >= len(lines) {
			t.Fatalf("%s %s: row %d is off the frame", v.Panel, v.Object, v.Y)
		}
		if got := ansi.Cut(lines[v.Y], v.X, v.X+ansi.StringWidth(v.Text)); got != v.Text {
			t.Errorf("%s %s column %d: listed %q at %d,%d, the frame has %q there", v.Panel, v.Object, v.Column, v.Text, v.Y, v.X, got)
		}
		if v.Panel != "Bodies" {
			continue
		}
		if !positionShape.MatchString(v.Text) || strings.ContainsAny(v.Heading, "°'0123456789") {
			t.Errorf("%s %s column %d: %q under %q is not a drawn position and its name", v.Panel, v.Object, v.Column, v.Text, v.Heading)
		}
		if v.Source == "" || v.Heading == "" || v.Object == "" || v.When.IsZero() || len(v.Zodiac) == 0 {
			t.Errorf("%s %s column %d: incomplete %+v", v.Panel, v.Object, v.Column, v)
		}
	}
	return vs
}

// Alone, every Bodies position drawn whole is listed where it stands, with the
// command it was read from and Anna's own moment.
func TestDrawnBodiesAloneStandWhereListed(t *testing.T) {
	d, _ := removeScreen(t, annaPlain)
	d.cursorOn("Anna")
	vs := drawnChecked(t, d)
	anna, bodies := d.slots().All()[chartAt(d, "Anna")], 0
	for _, v := range vs {
		if v.Panel == "Bodies" {
			bodies++
		}
		if v.Panel == "Bodies" && v.Column != -1 || !v.When.Equal(anna.Time) {
			t.Fatalf("alone on Anna: %+v", v)
		}
	}
	if bodies < 10 {
		t.Fatalf("%d positions listed on Anna, want every planet's", bodies)
	}
	if !strings.Contains(vs[0].Source, "-qa") && !strings.Contains(vs[0].Source, "-qj") && !strings.Contains(vs[0].Source, "-q") {
		t.Errorf("the source is not a cast: %s", vs[0].Source)
	}
}

// Comparing, each column's cells carry that column's chart and command, and a
// chart already cast (the memory) keeps its command.
func TestDrawnBodiesColumnsCarryTheirOwnCommand(t *testing.T) {
	d := selectAnnaThenNow(t)
	d.key("up") // Anna, from the memory
	vs := drawnChecked(t, d)
	byColumn := map[int]string{}
	for _, v := range vs {
		if v.Column < 0 {
			t.Fatalf("comparing, a value outside the columns: %+v", v)
		}
		if s, ok := byColumn[v.Column]; ok && s != v.Source {
			t.Fatalf("column %d holds two commands", v.Column)
		}
		byColumn[v.Column] = v.Source
	}
	if len(byColumn) != 2 || byColumn[0] == byColumn[1] {
		t.Fatalf("columns %v, want two with their own command", len(byColumn))
	}
}

// The Timeline lists every row it draws where it stands: an event row with
// the command that printed it, a daily search for its local day; a day row
// listed as not checked yet, with no command.
func TestDrawnTimelineRowsStandWhereListed(t *testing.T) {
	d, _ := timelineOn(t, time.Date(2026, 11, 14, 10, 0, 0, 0, berlinZone(t)))
	var events, days int
	for _, v := range drawnChecked(t, d) {
		if v.Panel != "Timeline" {
			continue
		}
		switch {
		case strings.HasPrefix(v.Kind, "none-yet: a day row"):
			days++
			if v.Source != "" {
				t.Errorf("a day row with a command: %+v", v)
			}
		case v.Kind == "":
			events++
			if events == 1 {
				t.Logf("an event row: %q under %q, %s %v to %v, from %s", v.Text, v.Heading, v.Mode, v.From, v.To, v.Source)
			}
			if v.Source == "" || v.Heading == "" || v.Mode == "" || !v.From.Before(v.To) {
				t.Errorf("an event row incomplete: %+v", v)
			}
			// the range is the month the state's Timeline lists, and the row's
			// own instant lies in it
			if v.From.Day() != 1 || v.To.Sub(v.From) < 28*24*time.Hour || v.At.Before(v.From) || !v.At.Before(v.To) {
				t.Errorf("a row's instant %v outside its Timeline month %v to %v", v.At, v.From, v.To)
			}
		default:
			t.Errorf("a row neither checked nor a day row: %+v", v)
		}
	}
	if events == 0 || days == 0 {
		t.Fatalf("%d event rows and %d day rows listed, want both", events, days)
	}
}
