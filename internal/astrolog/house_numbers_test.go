// All chart values in this file are constructed synthetic test inputs.
package astrolog

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// A failed first read of the house numbers is not kept for the
// process.
func TestHouseNumbersFailedReadIsNotKept(t *testing.T) {
	needAstrolog(t)
	if astrologBinaryPath == "" {
		t.Skip("astrolog is not on PATH")
	}
	reset := func() {
		houseNumbersMu.Lock()
		houseNumbersRead = nil
		houseNumbersMu.Unlock()
	}
	reset()
	t.Cleanup(reset)

	t.Setenv("PATH", t.TempDir()) // no astrolog: every read fails
	if _, ok := HouseSystemNumber("Whole"); ok {
		t.Fatal("a read without Astrolog found Whole")
	}
	t.Setenv("PATH", filepath.Dir(astrologBinaryPath))
	if n, ok := HouseSystemNumber("Whole"); !ok || n != 14 {
		t.Errorf("after Astrolog is back, HouseSystemNumber(Whole) = %d, %v; want 14, true", n, ok)
	}
	houseNumbersMu.Lock()
	kept := houseNumbersRead != nil
	houseNumbersMu.Unlock()
	if !kept {
		t.Error("a complete read was not kept")
	}
}

// One failed read among otherwise good ones keeps nothing: the next call reads
// again and finds the system the failed read missed.
func TestHouseNumbersOneFailedReadAmongGoodOnesIsNotKept(t *testing.T) {
	needAstrolog(t)
	if astrologBinaryPath == "" {
		t.Skip("astrolog is not on PATH")
	}
	reset := func() {
		houseNumbersMu.Lock()
		houseNumbersRead = nil
		houseNumbersMu.Unlock()
	}
	reset()
	t.Cleanup(reset)

	fakeBinary(t, t.TempDir(), "case \" $* \" in *\" -c 14 \"*) echo broken >&2; exit 1;; esac\nexec '"+astrologBinaryPath+"' \"$@\"")
	if n, ok := HouseSystemNumber("Placidus"); !ok || n != 0 {
		t.Fatalf("the good reads were lost: Placidus = %d, %v", n, ok)
	}
	houseNumbersMu.Lock()
	kept := houseNumbersRead != nil
	houseNumbersMu.Unlock()
	if kept {
		t.Fatal("a read with one failed system was kept")
	}
	binary = astrologBinaryPath
	if n, ok := HouseSystemNumber("Whole"); !ok || n != 14 {
		t.Errorf("the next call did not read again: Whole = %d, %v; want 14, true", n, ok)
	}
}

// astrologBinaryPath is where the test process found Astrolog at start.
var astrologBinaryPath = func() string { p, _ := exec.LookPath("astrolog"); return p }()
