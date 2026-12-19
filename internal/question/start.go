package question

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"

	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// StartLimit is how long the start's questions to Astrolog may take together
// before the start is refused. They take about a quarter of a second on a full
// data folder, so a start past it is stuck.
const StartLimit = 30 * time.Second

// StartAsks are the questions Sextile asks Astrolog before its first chart,
// under one limit: past it each answers with an error that names the limit.
type StartAsks struct {
	limit time.Duration
	until time.Time
}

// AskAtStart starts the limit's clock.
func AskAtStart(limit time.Duration) StartAsks {
	return StartAsks{limit: limit, until: time.Now().Add(limit)}
}

// Ephemeris is ProbeEphemeris within the limit.
func (s StartAsks) Ephemeris() error {
	_, err := within(s, ProbeEphemeris)
	return err
}

// Aspects is AspectRegistry within the limit.
func (s StartAsks) Aspects() ([]aspect.RegistryAspect, error) { return within(s, AspectRegistry) }

// Objects is ObjectRegistry within the limit.
func (s StartAsks) Objects() ([]aspect.RegistryObject, error) { return within(s, ObjectRegistry) }

// LateError is the answer of a question the start's limit ended.
type LateError struct{ Seconds int }

func (e *LateError) Error() string { return fmt.Sprintf("no answer within %d seconds", e.Seconds) }

// AstrologStopped says the process behind err ended by itself without an
// answer: on a signal, or with a status that is not 0.
func AstrologStopped(err error) bool {
	return errors.Is(err, ErrAstrologCrashed) || errors.As(err, new(*exec.ExitError))
}

// within is ask's answer, or an error when there is none in time. The wait
// ends then even when ask does not return as its context ends.
func within[T any](s StartAsks, ask func(context.Context) (T, error)) (T, error) {
	type answer struct {
		v   T
		err error
	}
	ctx, cancel := context.WithDeadline(context.Background(), s.until)
	defer cancel()
	late := answer{err: &LateError{Seconds: int(s.limit.Seconds())}}
	done := make(chan answer, 1)
	go func() {
		v, err := ask(ctx)
		done <- answer{v, err}
	}()
	got := late
	select {
	case got = <-done:
		if got.err != nil && ctx.Err() != nil {
			got = late
		}
	case <-ctx.Done():
	}
	return got.v, got.err
}
