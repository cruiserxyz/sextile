package screen

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/cruiserxyz/sextile/internal/store"
)

// SessionWriteError is a session that could not be written at quit: the
// folder, and why.
type SessionWriteError struct {
	Path string
	Err  error
}

// Error is the one line standard error carries: the folder and the cause in
// the operating system's words, without the write path's own prefixes, so the
// line does not depend on which file of the write failed first.
func (e *SessionWriteError) Error() string {
	cause := e.Err
	var pe *fs.PathError
	if errors.As(e.Err, &pe) {
		cause = pe.Err
	} else {
		for next := errors.Unwrap(cause); next != nil; next = errors.Unwrap(cause) {
			cause = next
		}
	}
	return cleanControls(oneLine(fmt.Sprintf("couldn't save the session to %s: %v", e.Path, cause)))
}

// Unwrap is the store's error.
func (e *SessionWriteError) Unwrap() error { return e.Err }

// writeSessionAtQuit writes s through h, a failure kept as a SessionWriteError
// naming the session folder as the operator is told it.
func writeSessionAtQuit(h *store.SessionHandle, s store.Session) error {
	if err := h.Write(s); err != nil {
		return &SessionWriteError{Path: store.SessionFolderDisplay(store.ChartsDir(), h.Identity()), Err: err}
	}
	return nil
}
