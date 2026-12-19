package ask

import (
	"testing"
	"testing/synctest"
)

// An answer is decided where its run ends, and handed in later, when the
// screen takes it. A Fence or a new Identity in between reaches it: for
// every policy, an answer fenced since lands with Current false for a
// writer and not at all for any other row; unfenced, it lands as decided.
func TestAnAnswerFencedBeforeItIsHandedInIsNotCurrent(t *testing.T) {
	policies := map[string]Policy{"hard": Hard, "polite": Polite, "every": Every}
	later := newAsk()
	fences := map[string]func(*Row[string, string, L]){
		"nothing": nil,
		"Fence":   func(r *Row[string, string, L]) { r.Fence() },
		"Identity": func(r *Row[string, string, L]) {
			r.Identity("y", later.run(true))
		},
	}
	for pn, p := range policies {
		for fn, fence := range fences {
			t.Run(pn+" "+fn, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					e, r := newRow(Config{Policy: p})
					var tickets []uint64
					e.Stamp(func(l L, _ Action, ticket uint64) L { tickets = append(tickets, ticket); return l })
					a := newAsk()
					r.Want("x", a.run(false))
					a.answer <- "x"
					synctest.Wait()
					ls := take(e)
					if len(ls) != 1 || !ls[0].Current || len(tickets) != 1 {
						t.Fatalf("decided %+v with tickets %v, want one current answer", ls, tickets)
					}
					if fence != nil {
						fence(r)
					}
					got, ok := e.HandIn(tickets[0], ls[0])
					switch {
					case fence == nil:
						if !ok || !got.Current || got.Value != "x" {
							t.Errorf("unfenced: handed in %+v, %v; want it as decided", got, ok)
						}
					case p == Every:
						if !ok || got.Current {
							t.Errorf("a writer's answer fenced since: handed in %+v, %v; want it landed, not current", got, ok)
						}
					case ok:
						t.Errorf("an answer fenced since: handed in %+v; want it dropped", got)
					}
					if _, again := e.HandIn(tickets[0], ls[0]); again {
						t.Errorf("a ticket handed in twice landed the second time")
					}
					e.Close()
					synctest.Wait()
				})
			})
		}
	}
}
