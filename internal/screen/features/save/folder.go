package save

import (
	"errors"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/yesno"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
	"github.com/cruiserxyz/sextile/internal/ui/keys"
)

// The screen half of the charts folder's door (store/originals.go): what the
// prompt asks before a write, the refusal at the protected position, and the
// folder row of Keybindings. The door itself decides: it refuses at
// protected, creates a missing folder only when told, and writes the journal.

// What a refusal says it would allow. The title form's "changes" comes with
// the rename's own question.
const refusalSaving = "saving"

// protectedRefusal is the refusal of a protected folder, as the prompt shows
// it under its own lines. In a run the launcher started read-only, the folder
// row cannot open the folder for this run, so the refusal says what a new
// start needs instead.
func protectedRefusal(what, dir string) string {
	r := store.ReadPosition(dir)
	switch {
	case r.ReadonlyEnv && r.Stored == store.PositionProtected:
		return "This charts folder is protected.\nNothing was written.\n" +
			"This run only reads it. To save here, press ?\nand run Protect the charts folder, then start Sextile again."
	case r.ReadonlyEnv:
		return "This charts folder is read-only for this run.\nNothing was written.\n" +
			"A new start is needed to save here."
	}
	return "This charts folder is protected.\nNothing was written.\n" +
		"To allow " + what + " here, press ? and run\nProtect the charts folder."
}

// The two questions before a write: their buttons Yes, Always, No; No lit,
// Esc is No; drawn over the prompt, whose keys they are.
var (
	firstWrite = yesno.Table(KindFirstWrite, keys.OwnerSaveChart, keys.VariantSaveAsk, true, questionButtons, 2, 2)
	newFolder  = yesno.Table(KindFolder, keys.OwnerSaveChart, keys.VariantSaveAsk, true, questionButtons, 2, 2)
)

var questionButtons = []dialog.Button{{Label: yesno.Yes, Key: "y"}, {Label: yesno.Always, Key: "a"}, {Label: yesno.No, Key: "n"}}

// firstWriteBody is the question before a new chart in a folder at ask,
// asked before every new chart until Always. The folder is whole on its own
// line.
func (p Prompt) firstWriteBody(door.Facts) []string {
	return []string{
		"Sextile asks before it writes a new chart in",
		p.dest,
		"Create " + slugFile(p.Typed()) + " there?",
	}
}

// folderBody is the question before the charts folder is created (decision
// 0077): the folder first.
func (p Prompt) folderBody(door.Facts) []string {
	return []string{
		p.dest,
		"This folder does not exist yet.",
		"Create it, and " + slugFile(p.Typed()) + " in it?",
	}
}

// confirm is Enter on a name that passed the checks of what was typed: the
// folder's position, and whether the folder is there, decide between a
// refusal, a question and the write. The folder is claimed first and its
// position read after, so the position decided on is the one no other window
// can change meanwhile. A folder that does not exist is claimed only once the
// astrologer agreed to make it: the claim writes its lock beside the folder's
// parent, which a No leaves as it was.
func (p Prompt) confirm(f door.Facts, inv uint64, t *door.Act) Prompt {
	dir := p.dest
	file := slugFile(p.Typed())
	askFolder := func() Prompt {
		p.refusal = ""
		t.Push(newFolder.Ask("", p.folderBody, func(f door.Facts, took string, t *door.Act) { p.answerFolder(f, inv, took, t) }))
		return p
	}
	if file != "" && !dirExists(dir) {
		switch store.ReadPosition(dir).Effective {
		case store.PositionProtected:
			p.refusal = protectedRefusal(refusalSaving, dir)
			return p
		case store.PositionAllow:
		default:
			return askFolder()
		}
	}
	r, refused := p.claim()
	switch {
	case refused:
		return p
	case file != "" && !dirExists(dir) && r.Effective == store.PositionAllow:
		// set by hand to mean no question: the folder is made without one
		return p.start(f, inv, store.MakeOnce, t)
	case file != "" && !dirExists(dir):
		return askFolder() // no longer allow once claimed
	case file != "" && r.Effective == store.PositionAsk:
		p.refusal = ""
		t.Push(firstWrite.Ask("", p.firstWriteBody, func(f door.Facts, took string, t *door.Act) { p.answerFirstWrite(f, inv, took, t) }))
		return p
	}
	return p.start(f, inv, store.MakeNone, t)
}

// claim takes the folder's writing lock and reads its position as it is now.
// refused: the prompt carries the refusal, of the lock or of a protected
// folder.
func (p *Prompt) claim() (store.PositionRead, bool) {
	if err := store.ClaimFolder(p.dest); err != nil {
		p.refusal = err.Error()
		return store.PositionRead{}, true
	}
	r := store.ReadPosition(p.dest)
	if r.Effective == store.PositionProtected {
		p.refusal = protectedRefusal(refusalSaving, p.dest)
		return r, true
	}
	return r, false
}

// dirExists reports whether dir is there to be written in. A folder that
// cannot be looked at counts as there: the door refuses what it must.
func dirExists(dir string) bool {
	_, err := os.Stat(dir)
	return !errors.Is(err, os.ErrNotExist)
}

// answerFirstWrite is the first-write question answered: Yes saves this once,
// Always saves and remembers the folder as add, No goes back to the name.
//
// The position is read again at the answer: a folder protected since the
// question opened gets the refusal and no Astrolog process, and Always writes
// add only over the ask the question was asked at, never over a newer word.
func (p Prompt) answerFirstWrite(f door.Facts, inv uint64, took string, t *door.Act) {
	if took == yesno.No {
		return
	}
	r := store.ReadPosition(p.dest)
	if r.Effective == store.PositionProtected {
		p.refusal = protectedRefusal(refusalSaving, p.dest)
		t.Replace(inv, p)
		return
	}
	if took == yesno.Always && r.Effective == store.PositionAsk {
		if err := store.SetPosition(p.dest, store.PositionAdd); err != nil {
			if errors.Is(err, store.ErrFolderBusy) {
				p.refusal = err.Error()
				t.Replace(inv, p)
				return
			}
			t.Say(door.GroupFolder, "whether Sextile may write here was not changed")
			return
		}
	}
	t.Replace(inv, p.start(f, inv, store.MakeNone, t))
}

// answerFolder is the question before the folder is created answered: No
// makes nothing and the name is back; Yes makes the folder and the chart;
// Always makes both and records the folder as add, so Sextile asks no more.
//
// The folder is claimed at the answer and what was agreed to is read again:
// a folder protected meanwhile gets the refusal, a folder that appeared
// meanwhile gets the door's own refusal, and Always records add only over the
// ask or add the question was asked at.
func (p Prompt) answerFolder(f door.Facts, inv uint64, took string, t *door.Act) {
	if took == yesno.No {
		return
	}
	r, refused := p.claim()
	switch {
	case refused:
		t.Replace(inv, p)
		return
	case dirExists(p.dest):
		p.refusal = store.ErrFolderAppeared.Error()
		t.Replace(inv, p)
		return
	}
	making := store.MakeOnce
	if took == yesno.Always && r.Effective != store.PositionAllow {
		making = store.MakeAlways
	}
	t.Replace(inv, p.start(f, inv, making, t))
}

// pressOriginals is the folder row of Keybindings: it protects the charts
// folder or opens it again, once.
func (c Config) pressOriginals(_ door.Facts, t *door.Act) {
	// the key bar names the folder before the line
	say := func(line string) {
		t.Say(door.GroupFolder, line)
		t.Notice("charts folder: " + line)
	}
	dir := c.dir()
	r := store.ReadPosition(dir)
	if r.Fault == "" && !(r.HasLine && r.Stored == store.PositionAllow) {
		// The press changes the line: the folder is claimed before its
		// position is read again, so the line changed is the current one.
		if err := store.ClaimFolder(dir); err != nil {
			say(folderWords(err.Error()))
			return
		}
		r = store.ReadPosition(dir)
	}
	name := store.PositionFileName()
	setTo := func(p store.Position, line string) {
		if err := store.SetPosition(dir, p); err != nil {
			if errors.Is(err, store.ErrFolderBusy) {
				say(folderWords(err.Error()))
				return
			}
			say("whether Sextile may write here was not changed")
			return
		}
		say(line)
	}
	switch {
	case r.Fault != "":
		say("protected, " + name + " " + r.Fault)
	case r.HasLine && r.Stored == store.PositionProtected:
		if r.ReadonlyEnv {
			setTo(store.PositionAsk, "asks first from the next start, writes nothing now")
			return
		}
		setTo(store.PositionAsk, "Sextile asks before each write")
	case r.HasLine && r.Stored == store.PositionAllow:
		say("no question before a write, set in " + name)
	default:
		setTo(store.PositionProtected, "protected, Sextile writes nothing here")
	}
}

// folderWords is a refusal of the store as a line of the folder row: lower
// case at its start, its sentences joined by commas and no closing full stop.
func folderWords(s string) string {
	parts := strings.Split(strings.TrimSuffix(s, "."), ". ")
	for i, p := range parts {
		if r, n := utf8.DecodeRuneInString(p); n > 0 {
			parts[i] = string(unicode.ToLower(r)) + p[n:]
		}
	}
	return strings.Join(parts, ", ")
}
