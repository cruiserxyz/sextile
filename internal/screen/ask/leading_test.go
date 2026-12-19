package ask

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

// landed is want that goes on after a difference: every run the test started
// is still answered, so no subtest ends with a run blocked in its bubble.
func landed(t *testing.T, e *Engine[L], expect ...got) {
	t.Helper()
	if g := gots(take(e)); !slices.Equal(g, expect) {
		t.Errorf("landed %+v, want %+v", g, expect)
	}
}

// Under the text row's policy (text: Polite, leading) a leading answer is a
// finished run of an older want, newer than the row's floor: a failed run of
// an older want, and any answer of a want below the floor, never land as
// leading: they are the leading answers the statechart refuses, and the row
// never sends them. The program's row is text's twin (internal/screen/text.go).
func TestTheTextRowLandsOnlyAFinishedNewerAnswerAsLeading(t *testing.T) {
	t.Run("a failed run of an older want", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			e, r := newRow(text)
			a1, a2 := newAsk(), newAsk()
			r.Want("12:00", a1.run(true))
			synctest.Wait()
			r.Want("12:01", a2.run(true))
			a1.answer <- "fail"
			synctest.Wait()
			landed(t, e)
			time.Sleep(time.Second)
			a2.answer <- "a minute past"
			synctest.Wait()
			landed(t, e, got{Want: 2, Question: "12:01", Value: "a minute past", Current: true})
		})
	})
	t.Run("a finished run of a want below the floor of an identity", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			e, r := newRow(text)
			a1, a2, a3 := newAsk(), newAsk(), newAsk()
			r.Want("Amsterdam 12:00", a1.run(false)) // a run that answers though cancelled
			synctest.Wait()
			r.Identity("Berlin 12:00", a2.run(false))
			synctest.Wait()
			r.Want("Berlin 12:01", a3.run(true))
			a1.answer <- "Amsterdam's chart"
			synctest.Wait()
			landed(t, e)
			a2.answer <- "Berlin's chart"
			synctest.Wait()
			landed(t, e, got{Want: 2, Question: "Berlin 12:00", Value: "Berlin's chart", Leading: true})
			time.Sleep(time.Second)
			a3.answer <- "a minute past"
			synctest.Wait()
			landed(t, e, got{Want: 3, Question: "Berlin 12:01", Value: "a minute past", Current: true})
		})
	})
	t.Run("a finished run of a want below the floor of a fence", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			e, r := newRow(text)
			a1, a2 := newAsk(), newAsk()
			r.Want("12:00", a1.run(false))
			synctest.Wait()
			r.Fence()
			r.Want("12:01", a2.run(true))
			a1.answer <- "noon"
			synctest.Wait()
			landed(t, e)
			time.Sleep(time.Second)
			a2.answer <- "a minute past"
			synctest.Wait()
			landed(t, e, got{Want: 2, Question: "12:01", Value: "a minute past", Current: true})
		})
	})
}
