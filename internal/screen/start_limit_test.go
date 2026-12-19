package screen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/testenv"
)

const silentAstrologEnv = "SEXTILE_TEST_SILENT_ASTROLOG"

// An Astrolog that starts and never answers is asked for each thing the start
// needs, and refuses the start, which says so. Run in a process of its own:
// the answers are kept for a process, and another test may have them already.
func TestAStartWithASilentAstrologSaysSo(t *testing.T) {
	if os.Getenv(silentAstrologEnv) == "" {
		dir := testenv.Dir(t)
		stand := "#!/bin/sh\nexec sleep 60\n"
		if err := os.WriteFile(filepath.Join(dir, "astrolog"), []byte(stand), 0o700); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.v")
		cmd.Env = append(os.Environ(), silentAstrologEnv+"=1", "PATH="+dir+":"+os.Getenv("PATH"))
		out, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(out), "asked 3") {
			t.Fatalf("%v\n%s", err, out)
		}
		return
	}
	m := sized(New(Options{}), [2]int{120, 40})
	asked := 0
	began := time.Now()
	var run func(tea.Cmd)
	run = func(c tea.Cmd) {
		if c == nil {
			return
		}
		switch msg := c().(type) {
		case tea.BatchMsg:
			for _, b := range msg {
				run(b)
			}
		case ephemerisMsg, aspectsMsg, objectsMsg:
			asked++
			next, _ := m.Update(msg)
			m = next.(Model)
		}
	}
	for _, c := range m.startCmdsWithin(time.Second) {
		run(c)
	}
	if took := time.Since(began); took > 20*time.Second {
		t.Errorf("the start waited %s", took)
	}
	if said := m.Refused(); !strings.HasPrefix(said, cannotStart) || !strings.Contains(said, "no answer within 1 seconds") {
		t.Errorf("the refused start says %q", said)
	}
	t.Log("asked", asked)
}
