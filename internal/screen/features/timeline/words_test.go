package timeline

import (
	"slices"
	"testing"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/question"
)

// The large Log's words are one line per kind of search the rows on screen
// come from: the sky first, then each chart's transits, then its returns; a
// kind whose rows are all under a closed day has no line, and opening the
// day brings it.
func TestTheWordsAreOneLinePerKindOnScreen(t *testing.T) {
	of := func(r question.TimelineRow, src astrolog.TimelineSource, numeral int) question.TimelineRow {
		r.Search, r.Numeral = src, numeral
		return r
	}
	sky := of(row(utc(19, 9, 0), question.TimelineKindAspect, "Thu 11/19/2026 10:00am     Sun (Sco) Squ [Aqu] Mars"), astrolog.TimelineSky, 0)
	ret := of(row(utc(20, 11, 0), question.TimelineKindAspect, "Fri 11/20/2026 12:00pm     Sun (Sco) Con [Sco] Sun"), astrolog.TimelineReturn, 2)
	tr1 := of(row(utc(20, 12, 0), question.TimelineKindAspect, "Fri 11/20/2026  1:00pm     Mars (Aqu) Opp [Leo] Venus"), astrolog.TimelineTransit, 1)
	tr2 := of(row(utc(20, 13, 0), question.TimelineKindAspect, "Fri 11/20/2026  2:00pm     Mars (Aqu) Squ [Tau] Moon"), astrolog.TimelineTransit, 2)
	// the Moon's transit to chart 3 is only on the 19th, a closed day
	m19 := of(row(utc(19, 5, 0), question.TimelineKindAspect, "Thu 11/19/2026  6:00am    Moon (Leo) Tri [Sag] Jupiter"), astrolog.TimelineTransit, 3)
	m20 := of(row(utc(20, 1, 46), question.TimelineKindAspect, "Fri 11/20/2026  2:46am    Moon (Vir) Sex [Can] Jupiter"), astrolog.TimelineSky, 0)
	l := &lists{sky: []question.TimelineRow{ret, tr2, sky, tr1}, moon: []question.TimelineRow{m19, m20}}
	s := novSitting(t)
	_, rows := landed(t, l.config(), s)
	name := func(n int) string { return map[int]string{1: "Anna", 2: "Bea", 3: "Cleo"}[n] }

	got := Words(facts(s, rows), rows, name)
	want := []string{"The sky, November 2026", "Transits to Anna, November 2026", "Transits to Bea, November 2026", "Bea's returns, November 2026"}
	if !slices.Equal(got, want) {
		t.Errorf("the 19th closed: %q, want %q", got, want)
	}

	b := &tab{s: s, rows: rows}
	b.row = indexOf2(b.shown(), "11/19/2026")
	b.press(t, keyOf("enter"))
	got = Words(b.facts(), b.rows, name)
	if !slices.Contains(got, "Transits to Cleo, November 2026") {
		t.Errorf("the 19th opened: %q, want Cleo's transits listed", got)
	}
}
