package screen

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/settings"
	"github.com/cruiserxyz/sextile/internal/store"
)

// A start that cannot be made says why on the terminal, with no screen left up
// (decision 0136): the refusal's words, then the one thing to do. A settings
// file or a session refused is known before there is a screen; what Astrolog
// answers is known only once the screen is up, and the first failure closes it
// (Model.Refused). The exit status says the start was not made.

// cannotStart opens every refusal.
const cannotStart = "Sextile can't start: "

// SettingsRefusal is what a start says whose settings file cannot be used
// (err is what settings.Read returned).
func SettingsRefusal(err error) string {
	reason, remedy := settingsRefusalText(err)
	return cannotStart + reason + "\n" + remedy
}

// SessionRefusal is what a start says whose session could not be opened (err
// is what store.OpenScratch returned).
func SessionRefusal(err error) string {
	reason, remedy := sessionRefusalText(err)
	return cannotStart + reason + "\n" + remedy
}

// ChartsFolderRefusal is what a start says that cannot give the charts folder
// the setting word; with no word, that cannot use the folder it was given.
func ChartsFolderRefusal(word string, err error) string {
	if errors.Is(err, store.ErrFolderBusy) {
		return cannotStart + "Another Sextile window is open on this charts folder.\nClose it, then start Sextile again."
	}
	reason := "The charts folder cannot be used"
	if word != "" {
		reason = "The charts folder could not be set to " + word
	}
	return cannotStart + cleanControls(reason+oneCause(err)) + "\nFix that, then start Sextile again."
}

// astrologRefusal is what a start says that cannot use Astrolog: what
// Astrolog did, or else what could not be read; Astrolog's own line
// under it; and the two ways to an Astrolog that can be used.
func (m Model) astrologRefusal(what string, err error) string {
	var late *question.LateError
	var notRun *fs.PathError
	switch {
	case errors.As(err, &late):
		what = "Astrolog gave no answer within " + strconv.Itoa(late.Seconds) + " seconds"
	case question.AstrologStopped(err):
		what = "Astrolog stopped with an error"
	case errors.As(err, &notRun) && notRun.Op == "fork/exec":
		what = "Astrolog could not be started (" + notRun.Err.Error() + ")"
	}
	said := ""
	if w := warningTexts(err); len(w) > 0 {
		said = "\nAstrolog says “" + w[0] + "”."
	}
	return cannotStart + cleanControls(what) + "." + said + `
To fix it, either
  - run Sextile from its Docker image, which builds Astrolog for you, or
  - install Astrolog 8.00 yourself. This page says how:
    ` + referencePage(m.opt.Config.Version) + `#without-docker
Then start Sextile again.`
}

// refuse ends a start that cannot be made, with its words. Only the first
// refusal counts: what else fails as the screen closes is not said.
func (m Model) refuse(words string) (tea.Model, tea.Cmd) {
	was := m.st.Start()
	m.st, _ = state.Step(m.st, state.StartDone{Refusal: words})
	if was == state.Refused || m.st.Start() != state.Refused {
		return m, nil
	}
	return m.quit()
}

// Refused is the words of a start that was refused, for the terminal once the
// screen is closed; "" for any other start.
func (m Model) Refused() string { return m.st.Refusal() }

// sessionRefusalText is the reason and the remedy for each way the session can
// refuse to open, in the operator's words: which folder, that nothing was
// changed (only when that is so), then the one thing to do.
func sessionRefusalText(err error) (reason, remedy string) {
	reason, remedy = sessionRefusalWords(err)
	// A path shown here may carry a terminal control byte (an escape in an
	// environment variable names a folder too): none reaches the screen.
	return cleanControls(reason), cleanControls(remedy)
}

func sessionRefusalWords(err error) (reason, remedy string) {
	var oe *store.OpenError
	if !errors.As(err, &oe) {
		// Nothing is known of what was touched, so nothing is promised.
		return "Couldn't open the session" + oneCause(err), "Fix that, then start Sextile again."
	}
	// The sentence is shown only when it is true: a start that made or changed
	// something in the session folders before it stopped does not claim it.
	unchanged := " Your session was not changed."
	if oe.Changed {
		unchanged = ""
	}
	switch oe.Kind {
	case store.OpenHeld:
		return "Another Sextile window holds the session in " + oe.Folder + "." + unchanged, "Close that window, then start Sextile again."
	case store.OpenCannotLock:
		return "The file system of " + oe.Folder + " cannot lock files, so Sextile writes nothing there." + unchanged, "Put the sessions folder on a local disk, then start Sextile again."
	case store.OpenNetwork:
		return "The folder " + oe.Folder + " is on a network file system, so Sextile keeps no session there." + unchanged, "Put the sessions folder on a local disk, then start Sextile again."
	case store.OpenCannotSync:
		return "The file system of " + oe.Folder + " cannot save a folder safely, so Sextile writes nothing there." + unchanged, "Put the sessions folder on a local disk, then start Sextile again."
	case store.OpenLock:
		var lerr *store.LockError
		if errors.As(err, &lerr) && lerr.Kind == store.LockUnsafe {
			// The folder as the host knows it, not the container's path.
			return "Couldn't use " + oe.Folder + ".lock: it is not a plain file of its own." + unchanged, "Move or remove that file, then start Sextile again."
		}
		return "Couldn't lock the session in " + oe.Folder + oneCause(oe.Err) + unchanged, "Fix that, then start Sextile again."
	case store.OpenPlace:
		return "The session in " + oe.Folder + " cannot be used" + oneCause(oe.Err) + unchanged, "Fix that, then start Sextile again."
	case store.OpenUnfinished:
		return "An unfinished change in the session in " + oe.Folder + " cannot be settled." + unchanged, "Move that folder somewhere safe, then start Sextile again. It starts a new session."
	}
	return "The session in " + oe.Folder + " cannot be read whole." + unchanged, "Move that folder somewhere safe, then start Sextile again. It starts a new session."
}

// settingsRefusalText is the reason and the remedy for a settings file
// Sextile cannot use, in decision 0078's words: the line as the file writes
// it and the fault, or the line the file cannot be read from, or a newer
// Sextile's file; each says the file was not changed.
func settingsRefusalText(err error) (reason, remedy string) {
	const unchanged = " Your settings file was not changed."
	const correct = "Correct that line, then start Sextile again."
	var fe *settings.FileError
	if !errors.As(err, &fe) {
		return cleanControls("Sextile could not read or write " + settings.Path() + oneCause(err)), "Fix that, then start Sextile again."
	}
	switch fe.Fault {
	case settings.Unreadable:
		reason, remedy = fe.Path+" cannot be read from line "+strconv.Itoa(fe.Line)+" on."+unchanged, correct
	case settings.Newer:
		reason, remedy = fe.Path+" was written by a newer Sextile."+unchanged, "Start that Sextile, or move the file somewhere safe and start again with the built-in settings."
	default:
		reason, remedy = "Line "+strconv.Itoa(fe.Line)+" of "+fe.Path+" says "+fe.Text+", and "+fe.Why+"."+unchanged, correct
	}
	return cleanControls(reason), cleanControls(remedy)
}

// cleanControls is s with every control character (the escape, the line
// breaks, the tab, DEL and the C1 range) shown as a question mark: a path is
// text the operator reads, never something the terminal acts on.
func cleanControls(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return '?'
		}
		return r
	}, s)
}

// oneCause is ": <cause>." on one line, or just "." when there is no cause.
// The cause is the last of the chain an error carries: what the calls on the
// way were doing is not the reader's. A path the system refused follows it.
func oneCause(err error) string {
	if err == nil {
		return "."
	}
	var at *fs.PathError
	if errors.As(err, &at) {
		where := ""
		if filepath.IsAbs(at.Path) {
			where = " (" + oneLine(at.Path) + ")"
		}
		return ": " + at.Err.Error() + where + "."
	}
	text := oneLine(err.Error())
	if i := strings.LastIndex(text, ": "); i >= 0 {
		text = text[i+2:]
	}
	return ": " + closeLine(text, ".")
}
