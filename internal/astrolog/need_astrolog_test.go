package astrolog

import (
	"os/exec"
	"testing"
)

// needAstrolog skips a test that runs the real binary when none is on PATH.
// The gate's astrolog row fails without one, so the skip never hides there.
func needAstrolog(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("astrolog"); err != nil {
		t.Skip("astrolog not on PATH")
	}
}
