//go:build !linux && !darwin

package store

import "os"

// exchange_other.go: no atomic exchange on this system. A session is refused at
// the start here (probeExchange, ErrNoAtomicSwap), so nothing is written.

func exchangeNames(*os.Root, string, string) error { return errNoExchange }

func renameNoReplaceIn(*os.Root, string, string) error { return errNoExchange }
