package astrolog

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sync"

	"github.com/cruiserxyz/sextile/internal/astrologstyle"
)

// ErrExpressionsOff is the answer to a call that carries one of Sextile's
// hooks when the host's astrolog.as turns Astrolog's expressions off for it:
// the hook rejected every event or did not run at all, so the answer is not
// the one asked. A pair's call sends `_~0` before its hook, so only a
// lock (`-0~`) refuses it; the Moon's calls send no `_~0`, so `=~0` or `-~0`
// refuses them too.
var ErrExpressionsOff = errors.New("astrolog: Astrolog's settings file turns its expressions off")

// hookNeed is what a call's hook needs of the host's expressions.
type hookNeed int

const (
	// needOnAsIs: the hook runs only with expressions on as the host leaves
	// them (the Moon's event filter, which sends no `_~0`).
	needOnAsIs hookNeed = iota + 1
	// needSwitchable: the call sends `_~0` before its hook (the pair's aspect
	// filter), so only a lock stops it.
	needSwitchable
)

// refuseSuspect is a reader's answer to output its hook should have shaped
// and did not (suspicion says how): a month without a Moon event, a Moon
// row the filter should have dropped, a pair row with a body outside its
// sets. The probe is asked only then: on a host whose hooks work, only an
// answer the readers cannot vouch for asks it. Whatever it answers, the output is refused: ErrExpressionsOff when the
// host's settings leave the hook no expressions, suspicion itself otherwise.
func refuseSuspect(ctx context.Context, n hookNeed, suspicion error) error {
	err := expressionsAllow(ctx, n)
	switch {
	case errors.Is(err, ErrExpressionsOff):
		return fmt.Errorf("%w (%v)", ErrExpressionsOff, suspicion)
	case err != nil:
		// the probe's own failure (a warning, a missing file) is kept too
		return fmt.Errorf("%w (%w)", suspicion, err)
	}
	return suspicion
}

// flagEventHook is the day search's event hook, which moonEventFilter sets.
const flagEventHook = "-~d"

// exprState is what the host's settings leave of Astrolog's expressions.
type exprState int

const (
	exprOn exprState = iota
	// exprSwitchedOff: off (`=~0`, `-~0`), and `_~0` turns them back on.
	exprSwitchedOff
	// exprLocked: off for good (`-0~`).
	exprLocked
)

// allows is whether a call with need n may run in state s.
func (s exprState) allows(n hookNeed) bool {
	switch n {
	case needOnAsIs:
		return s == exprOn
	case needSwitchable:
		return s != exprLocked
	}
	return true
}

// exprStates holds the probe's answer per environment Astrolog reads its
// settings in (currentWho). A failed probe is not kept. The lock is held
// across a probe, so two first calls ask it once.
var exprStates = struct {
	sync.Mutex
	by map[who]exprState
}{by: map[who]exprState{}}

// Engine names the program, the settings file and the data an answer was read
// with. The zero Engine is one that cannot be named.
type Engine struct{ who who }

// EngineNow is the Engine a call asked now is answered by.
func EngineNow() Engine {
	w, _ := currentWho()
	return Engine{w}
}

// expressionsAllow answers whether a hook with need n runs in the
// environment a spawn runs in now: nil, ErrExpressionsOff, or the probe's
// failure. An environment currentWho cannot name (an astrolog.as in the root
// folder, or a call's own environment) is probed on every such question.
func expressionsAllow(ctx context.Context, n hookNeed) error {
	w, named := currentWho()
	// a call given its own environment is not the one currentWho names
	if ctx.Value(spawnEnvKey{}) != nil {
		named = false
	}
	exprStates.Lock()
	defer exprStates.Unlock()
	s, seen := exprStates.by[w]
	if !named || !seen {
		var err error
		if s, err = probeExpressions(ctx); err != nil {
			return err
		}
		if named {
			exprStates.by[w] = s
		}
	}
	if !s.allows(n) {
		return ErrExpressionsOff
	}
	return nil
}

// probeMonth is the month search the probe asks under a filter that keeps
// every event (`1`) and one that keeps none (`0`), drawing fixed bodies and
// aspects so the host's own choice of them cannot empty it. Measured on
// Astrolog 8.00 (113 events): on, 113 and 0; switched off, 113 and 113, and
// 113 and 0 with `_~0` before them; locked, 0 and 0; locked and switched
// off, 113 and 113, and 0 and 0 with `_~0`.
var probeMonth = []string{"-qa", "10", "1", "2026", "12:00", "0", "0E", "0N", "-qm", "10", "2026", "-dm"}

// probeEventLine is one event of the search, in either date order the
// settings file may choose: month first ` 10/ 1/2026`, day first ` 1-10-2026`.
var probeEventLine = regexp.MustCompile(`(?m)^\w{3} +\d{1,2}[-/] ?\d{1,2}[-/]\d{4}`)

func probeExpressions(ctx context.Context) (exprState, error) {
	fixed := [][]string{emitShowList(flagMainShow, probeBodies), emitShowList(flagAspectShow, voidAspects)}
	count := func(parts ...[]string) (int, error) {
		band := newBand(append(append([][]string(nil), fixed...), parts...)...)
		c := newBodyCall(append(append([]string(nil), probeMonth...), band.tokens...), band)
		out, _, err := spawn(ctx, c)
		if err != nil {
			return 0, fmt.Errorf("astrolog: the expression probe: %w", err)
		}
		return len(probeEventLine.FindAllString(astrologstyle.StripSGR(out), -1)), nil
	}
	keepAll, err := count([]string{flagEventHook, "1"})
	if err != nil {
		return 0, err
	}
	if keepAll == 0 {
		// Every event rejected: locked, unless the month itself is empty.
		plain, err := count()
		if err != nil {
			return 0, err
		}
		if plain == 0 {
			return 0, errors.New("astrolog: the expression probe: the month search found no events")
		}
		return exprLocked, nil
	}
	keepNone, err := count([]string{flagEventHook, "0"})
	if err != nil {
		return 0, err
	}
	if keepNone == 0 {
		return exprOn, nil
	}
	// Off: `_~0` must bring the filters back, both ways. A lock beside the
	// switch leaves `_~0` keeping nothing.
	onAll, err := count([]string{flagExpressionsOn, flagEventHook, "1"})
	if err != nil {
		return 0, err
	}
	onNone, err := count([]string{flagExpressionsOn, flagEventHook, "0"})
	if err != nil {
		return 0, err
	}
	if onAll > 0 && onNone == 0 {
		return exprSwitchedOff, nil
	}
	return exprLocked, nil
}

// probeBodies are the bodies the probe's search draws: the Sun to Pluto.
var probeBodies = []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
