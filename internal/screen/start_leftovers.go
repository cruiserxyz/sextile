package screen

import (
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"strconv"

	"github.com/charmbracelet/x/ansi"

	"github.com/cruiserxyz/sextile/internal/store"
)

// reportLeftovers is what the start says about the charts folder, once: the
// staging files a crash left there, in the Log; in the large Log, a position
// file that cannot be trusted, which protects the folder.
func (m Model) reportLeftovers() Model {
	if r := store.ReadPosition(store.ChartsDir()); r.Fault != "" {
		m = m.sayBehind("Sextile writes nothing in the charts folder: " + cleanControls(store.PositionFileName()+" "+r.Fault) + ".")
	}
	names, err := store.LeftoverTemps(store.ChartsDir())
	if err != nil || len(names) == 0 {
		return m
	}
	line := "a crash left " + names[0]
	if len(names) > 1 || ansi.StringWidth(line) > logLineCells {
		line = "a crash left " + strconv.Itoa(len(names)) + " .sextile-tmp files"
		if len(names) == 1 {
			line = "a crash left 1 file ending in .sextile-tmp"
		}
	}
	return m.say(door.GroupFolder, line)
}

// logLineCells is the width a Log line may take.
const logLineCells = 76
