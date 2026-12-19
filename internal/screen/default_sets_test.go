package screen

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cruiserxyz/sextile/internal/testenv"
)

// The default object sets are the binary's, so a run reads them once and
// keeps them: a second Timeline search asks Astrolog nothing for them. (Decision
// 0126.)
func TestTheDefaultSetsAreReadOncePerRun(t *testing.T) {
	real, err := exec.LookPath("astrolog")
	if err != nil {
		t.Skip("no astrolog on PATH")
	}
	dir := testenv.Dir(t)
	count := filepath.Join(dir, "calls")
	wrapper := "#!/bin/sh\necho \"$*\" >> " + count + "\nexec " + real + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "astrolog"), []byte(wrapper), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	defaultSetsMu.Lock()
	defaultSetsRead = false
	defaultSetsMu.Unlock()
	for range 2 {
		if _, err := defaultSets(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	data, _ := os.ReadFile(count)
	reads := 0
	for _, l := range strings.Split(string(data), "\n") {
		if strings.HasSuffix(l, "-HO") {
			reads++
		}
	}
	if reads != 3 {
		t.Errorf("%s: two searches asked %d object lists, want the 3 of one read:\n%s", "default-sets", reads, data)
	}
}
