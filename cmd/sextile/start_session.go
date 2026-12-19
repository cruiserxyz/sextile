package main

import (
	"errors"
	"strings"

	"github.com/cruiserxyz/sextile/internal/store"
)

// openStart opens the session a start begins in (sextile-control
// workbench/sprints/sessions.md § 4): the one --session names, when given and
// it opens; else the one `last` names; with no `last`, scratch; a `last` that
// cannot be opened gives a new session. note is the one line the screen says
// about a session it did not open, "" when there is none. err is a start that
// could open no session at all: the cannot-start screen.
func openStart(named string) (h *store.SessionHandle, note string, err error) {
	dir := store.ChartsDir()
	if named != "" {
		id, why := sessionNamed(named)
		if why == "" {
			if h, err = openChosen(dir, id); err == nil {
				return h, "", nil
			}
			why = refusedWords(err)
		}
		note = "Session " + quote(named) + " " + why + "."
	}
	last, err := store.ReadLast()
	if err != nil {
		// a `last` that names no session is read as none, and said
		return withNote(store.OpenScratch(dir))(note, "The last session could not be read; scratch was opened.")
	}
	if last == "" || last == store.ScratchIdentity {
		h, err = store.OpenScratch(dir)
		return h, note, err
	}
	if h, err = openChosen(dir, last); err == nil {
		return h, note, nil
	}
	said := "The last session " + refusedWords(err) + "; a new session was opened."
	if name := lastName(last); name != "" {
		said = "Session " + quote(name) + " " + refusedWords(err) + "; a new session was opened."
	}
	return withNote(openNew(dir))(note, said)
}

// withNote joins the notes of a start that opened h.
func withNote(h *store.SessionHandle, err error) func(note, more string) (*store.SessionHandle, string, error) {
	return func(note, more string) (*store.SessionHandle, string, error) {
		if note != "" {
			more = note + " " + more
		}
		return h, more, err
	}
}

// sessionNamed is the identity of the session called name, case ignored, or
// why there is none.
func sessionNamed(name string) (id, why string) {
	clean, err := store.CleanName(name)
	if err != nil {
		return "", "is not a session name"
	}
	if strings.EqualFold(clean, "scratch") {
		return store.ScratchIdentity, ""
	}
	infos, err := store.ListSessions()
	if err != nil {
		return "", "could not be looked for"
	}
	for _, in := range infos {
		if !in.Unreadable && strings.EqualFold(strings.TrimSpace(in.Name), clean) {
			return in.Identity, ""
		}
	}
	return "", "was not found"
}

// lastName is the name of the session `last` names, "" for none.
func lastName(identity string) string {
	if infos, err := store.ListSessions(); err == nil {
		for _, in := range infos {
			if in.Identity == identity && in.Name != "" {
				return in.Name
			}
		}
	}
	return ""
}

// refusedWords is why a session did not open, after its name.
func refusedWords(err error) string {
	var oe *store.OpenError
	if errors.As(err, &oe) {
		switch oe.Kind {
		case store.OpenHeld:
			return "is open in another window"
		case store.OpenGone:
			return "is no longer there"
		}
	}
	return "could not be opened"
}

// quote is a name between curly quotes, its control characters as spaces.
func quote(name string) string {
	return "“" + strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, name) + "”"
}
