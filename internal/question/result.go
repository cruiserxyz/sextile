package question

import (
	"github.com/cruiserxyz/sextile/internal/astrologstyle"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// Result is one stateless arrangement of astrolog-served data. cp2's first
// cut carries body positions + aspects — exactly what FirstCallTransits
// returns from a `-qj -zl` chart compute.
//
// Result is a payload-shaped value; this package's functions create it but do
// not change it after return. The screen reads it only.
type Result struct {
	Positions []aspect.Position
	// Unavailable names the objects the operator selected that this Astrolog
	// cannot compute. Carried from payload unchanged; the UI reports it once
	// per change rather than once per frame.
	Unavailable []string
	// LeftOutLines is Astrolog's own warning lines about them, carried from
	// payload for the large log.
	LeftOutLines []string
	BodyStyles   astrologstyle.Bodies
	Aspects      []aspect.Aspect
	AspectStyles astrologstyle.Aspects
	// AspectsReport is Astrolog's printed aspect list for this chart (the
	// -aa stdout minus color) — what Aspects were parsed from.
	AspectsReport string
	// AspectsColour is the same list in Astrolog's colours
	// (astrologstyle.Report).
	AspectsColour string
	// Commands is every Astrolog spawn behind this arrangement, one
	// ready-to-paste line each, ordered by the moment each spawn completed.
	// Carried from payload unchanged; present beside the error
	// too when a spawn ran and then failed (C14).
	Commands []string
	// Calls are the calls the answer was made from, one ready-to-paste line
	// each: Commands of the run that cast it, kept where Commands is cleared
	// (the memory), so an answer drawn from the memory names its calls too.
	Calls []string
	// Source is the command whose output Positions were read from: a fact of
	// the answer, kept where Commands (what ran this run) is cleared.
	Source string
	// AspectsSource is the command whose output Aspects were read from.
	AspectsSource string
	// Cusps is this chart's house frame, carried so another chart's bodies
	// can be placed into these houses — the difference between "where is
	// this body in a chart cast for now" and "which of the client's houses
	// is it transiting".
	Cusps aspect.Cusps
	// HousesUsed is the house system Astrolog's own header says it used, ""
	// when it printed none (the specification C7).
	HousesUsed string
	// Nodes is the form of the Nodes and Lilith the call cast (the two switches
	// of its argv), which the Bodies letters and the Details title name.
	Nodes recipe.NodeForm
}

// Empty reports whether the arrangement has no data to render. An empty
// Result is a legitimate steady state (e.g. the chart-compute path failed
// upstream and the ui chose to render an empty body table rather than an
// error overlay).
func (r Result) Empty() bool { return len(r.Positions) == 0 && len(r.Aspects) == 0 }

// Clone is a copy of r that shares no slice or map with it.
func (r Result) Clone() Result {
	r.Positions = append([]aspect.Position(nil), r.Positions...)
	r.Unavailable = append([]string(nil), r.Unavailable...)
	r.LeftOutLines = append([]string(nil), r.LeftOutLines...)
	r.Aspects = append([]aspect.Aspect(nil), r.Aspects...)
	r.Commands = append([]string(nil), r.Commands...)
	r.Calls = append([]string(nil), r.Calls...)
	if r.BodyStyles != nil {
		b := make(astrologstyle.Bodies, len(r.BodyStyles))
		for k, v := range r.BodyStyles {
			b[k] = v
		}
		r.BodyStyles = b
	}
	if r.AspectStyles != nil {
		a := make(astrologstyle.Aspects, len(r.AspectStyles))
		for k, v := range r.AspectStyles {
			a[k] = v
		}
		r.AspectStyles = a
	}
	return r
}
