package timeline

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/door"
)

// Words are the Timeline's lines for the large Log: one per kind of search
// the rows on screen come from, with the month, in plain words. The kinds
// are the sky, and for each selected chart its transits and its returns; a
// kind with no event row shown (a closed day's rows, rows a query hides) has
// no line. Then the bodies the searches left out, with Astrolog's own words.
// name is a selected chart's name by its numeral.
func Words(f door.Facts, rows Rows, name func(numeral int) string) []string {
	type kind struct {
		src     astrolog.TimelineSource
		numeral int
	}
	seen := map[kind]bool{}
	var kinds []kind
	for _, r := range shownRows(f, rows, viewOf(f, rows)) {
		k := kind{r.Search, r.Numeral}
		if r.Group != nil || seen[k] {
			continue
		}
		seen[k] = true
		kinds = append(kinds, k)
	}
	order := map[astrolog.TimelineSource]int{astrolog.TimelineSky: 0, astrolog.TimelineTransit: 1, astrolog.TimelineReturn: 2}
	slices.SortFunc(kinds, func(a, b kind) int {
		return cmp.Or(cmp.Compare(order[a.src], order[b.src]), cmp.Compare(a.numeral, b.numeral))
	})
	month := time.Date(rows.in.year, rows.in.month, 1, 0, 0, 0, 0, time.UTC).Format("January 2006")
	var out []string
	for _, k := range kinds {
		switch k.src {
		case astrolog.TimelineSky:
			out = append(out, "The sky, "+month)
		case astrolog.TimelineTransit:
			out = append(out, fmt.Sprintf("Transits to %s, %s", name(k.numeral), month))
		case astrolog.TimelineReturn:
			out = append(out, fmt.Sprintf("%s's returns, %s", name(k.numeral), month))
		}
	}
	if len(rows.left.Bodies) > 0 {
		out = append(out, "The Timeline leaves out "+strings.Join(rows.left.Bodies, ", ")+", Astrolog has no data in "+month)
		for _, l := range rows.left.Lines {
			out = append(out, "Astrolog said: "+l)
		}
	}
	return out
}

// bothLeftOut is what two searches left out, each body and line once.
func bothLeftOut(a, b question.LeftOut) question.LeftOut {
	join := func(x, y []string) (out []string) {
		for _, s := range slices.Concat(x, y) {
			if !slices.Contains(out, s) {
				out = append(out, s)
			}
		}
		return out
	}
	return question.LeftOut{Bodies: join(a.Bodies, b.Bodies), Lines: join(a.Lines, b.Lines)}
}

// unreadPart is a part of the list that could not be read, and why.
type unreadPart struct {
	what string
	why  error
}

// unreadOf are the searches that failed while others succeeded, each once: a
// month of two clocks runs one search in parts.
func unreadOf(rows Rows, sky, moon []question.TimelineFailure) []unreadPart {
	var out []unreadPart
	add := func(fs []question.TimelineFailure, of string) {
		for _, f := range fs {
			what := of + "events of the sky"
			switch f.Search {
			case astrolog.TimelineTransit.Switch():
				what = of + "transits to " + rows.Name(f.Numeral)
			case astrolog.TimelineReturn.Switch():
				what = rows.Name(f.Numeral) + "'s returns"
			}
			if !slices.ContainsFunc(out, func(p unreadPart) bool { return p.what == what }) {
				out = append(out, unreadPart{what, f.Err})
			}
		}
	}
	add(sky, "the ")
	add(moon, "the Moon's ")
	return out
}
