package store

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// sessions_layout.go says where the sessions are and what an identity is. 0.1.4
// kept named sessions there as plain files (<name>.yaml, its <name>.lock, a
// .trash folder); a session of this generation is a FOLDER of its own beside
// them, with a lock file beside the folder.
//
//	sessions/<name>.yaml  <name>.lock  .trash/     0.1.4: never opened here
//	sessions/s_scratch/   s_scratch.lock           scratch
//
// An identity starts with `s_`. The underscore is the whole point: the naming
// rule of 0.1.4 (slugify) makes names from letters, digits and hyphens only, so
// no 0.1.4 name, file or lock can equal an identity or its lock, and this code
// can tell the two apart from the name alone.

const (
	// identityPrefix opens every session identity.
	identityPrefix = "s_"
	// ScratchIdentity is scratch's folder: the one session that always exists.
	ScratchIdentity = identityPrefix + "scratch"

	sessionLockExt = ".lock"
	indexFile      = "index"
	stagingDir     = ".staging"
)

// identityPattern is the grammar of an identity: the prefix, then lower-case
// letters and digits. A random identity is the prefix and 32 hex digits.
var identityPattern = regexp.MustCompile(`^s_[0-9a-z]+$`)

// validIdentity reports whether name is an identity.
func validIdentity(name string) bool { return identityPattern.MatchString(name) }

// SessionsDir is the folder that holds the sessions:
// $XDG_DATA_HOME/sextile/sessions (fallback $HOME/.local/share/sextile/sessions).
// They are the operator's own work, so they are data, not state.
func SessionsDir() string {
	return filepath.Join(dataHome(), "sextile", sessionsDirName)
}

// SessionFolderDisplay is the session folder as the operator is told it: the
// host's path when the launcher ran this copy in Docker and said where the
// sessions are on the host, else the path itself.
func SessionFolderDisplay(chartsDir, identity string) string {
	if host, ok := sessionsHostPath(chartsDir); ok {
		return filepath.Join(host, identity)
	}
	return filepath.Join(SessionsDir(), identity)
}

// errRefusedPlace is a session folder inside the charts folder, or the charts
// folder inside a session folder.
var errRefusedPlace = errors.New("the charts folder and the sessions folder lie inside each other")

// realPath is p with every link resolved, as far as it exists, made absolute.
// It is fixed once at start: "inside" and "outside" are judged on these.
func realPath(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	// Resolve the longest existing prefix, so a folder that does not exist yet
	// is judged where it will be.
	rest := ""
	for cur := abs; ; cur = filepath.Dir(cur) {
		if real, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(real, rest), nil
		}
		if filepath.Dir(cur) == cur {
			return abs, nil
		}
		rest = filepath.Join(filepath.Base(cur), rest)
	}
}

// within reports whether child is parent or lies below it.
func within(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// checkPlaces refuses a sessions folder that lies in the charts folder, and a
// charts folder that lies in the sessions folder. Both are real paths.
func checkPlaces(chartsDir, sessionsDir string) error {
	pool, err := realPath(chartsDir)
	if err != nil {
		return fmt.Errorf("%w: %v", errRefusedPlace, err)
	}
	sess, err := realPath(sessionsDir)
	if err != nil {
		return fmt.Errorf("%w: %v", errRefusedPlace, err)
	}
	if within(pool, sess) || within(sess, pool) {
		return errRefusedPlace
	}
	return nil
}
