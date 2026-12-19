package ask

import (
	"testing"
	"testing/synctest"
)

// A want lands with the action in force when it was made, though another
// was minted before its answer came.
func TestAWantLandsWithItsAction(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e, r := newRow(Config{Policy: Hard})
		key := e.Mint("Next chart")
		a := newAsk()
		r.Want("Anna", a.run(false))
		e.Mint("Now moved")
		a.answer <- "frame"
		synctest.Wait()
		ls := take(e)
		if len(ls) != 1 || ls[0].Action != key {
			t.Fatalf("landed %+v, want one with %+v", ls, key)
		}
	})
}

// An answer drawn for a newer want of the same question lands with the newer
// want's action: the line goes under what showed it.
func TestAnAnswerForANewerWantTakesItsAction(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e, r := newRow(Config{Policy: Hard})
		e.Mint("Next chart")
		a := newAsk()
		r.Want("Anna", a.run(false))
		second := e.Mint("Click on Bodies")
		r.Want("Anna", a.run(false)) // the run in flight answers it
		a.answer <- "frame"
		synctest.Wait()
		if ls := take(e); len(ls) != 1 || ls[0].Action != second {
			t.Fatalf("landed %+v, want one with %+v", ls, second)
		}
	})
}

// A want made while an answer is handled (Act) belongs to that answer's
// action, not to the input minted since: a deferred ask.
func TestADeferredWantTakesTheAnswersAction(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e, r := newRow(Config{Policy: Every})
		step := e.Mint("Next chart")
		e.Mint("Now moved")
		e.Act(step) // the text of step's chart is handled: its report is asked
		a := newAsk()
		r.Want("report", a.run(false))
		a.answer <- "report"
		synctest.Wait()
		if ls := take(e); len(ls) != 1 || ls[0].Action != step {
			t.Fatalf("landed %+v, want one with %+v", ls, step)
		}
	})
}

// Two mints of one title are two actions; Stamp hands each answer its action.
func TestEveryMintIsANewActionAndStampCarriesIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e, r := newRow(Config{Policy: Every})
		var stamped []Action
		e.Stamp(func(l L, a Action, _ uint64) L { stamped = append(stamped, a); return l })
		one := e.Mint("Next chart")
		a := newAsk()
		r.Want("x", a.run(false))
		two := e.Mint("Next chart")
		if one.ID == two.ID || one.Title != two.Title {
			t.Fatalf("two presses minted %+v and %+v", one, two)
		}
		a.answer <- "x"
		synctest.Wait()
		take(e)
		if len(stamped) != 1 || stamped[0] != one {
			t.Errorf("stamped %+v, want the asking press's %+v", stamped, one)
		}
	})
}
