package store

import (
	"os"
	"slices"
	"strings"
	"time"
)

// SessionInfo is one row of the sessions list: what the index says, read
// without taking the session's lock. Unreadable is a session folder whose
// index cannot be read whole; it is listed, never left out.
type SessionInfo struct {
	Identity   string
	Name       string
	Left       time.Time
	Charts     int
	Unreadable bool
}

// ListSessions is every session folder of this generation in the sessions
// folder, the most recently left first; one never left (a version-1 index)
// after those, then by name and identity. 0.1.4's files, lock files and the
// trash are not sessions. Nothing is made or changed: a sessions folder that
// is not there is an empty list.
func ListSessions() ([]SessionInfo, error) {
	root, err := sessionsRootIfThere()
	if root == nil || err != nil {
		return nil, err
	}
	defer root.Close()
	d, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	entries, err := d.ReadDir(-1)
	d.Close()
	if err != nil {
		return nil, err
	}
	var list []SessionInfo
	for _, e := range entries {
		if !e.IsDir() || !validIdentity(e.Name()) {
			continue
		}
		info := SessionInfo{Identity: e.Name()}
		if s, err := readListedIndex(root, e.Name()); err != nil {
			info.Unreadable = true
		} else {
			info.Name, info.Left, info.Charts = ownName(info.Identity, s.Name), s.Left, len(s.Slots)
		}
		list = append(list, info)
	}
	slices.SortStableFunc(list, func(a, b SessionInfo) int {
		if a.Unreadable != b.Unreadable {
			if a.Unreadable {
				return 1
			}
			return -1
		}
		if c := b.Left.Compare(a.Left); c != 0 {
			return c
		}
		if c := strings.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		return strings.Compare(a.Identity, b.Identity)
	})
	return list, nil
}

// readListedIndex reads a session's index whole, as an open does: through the
// session folder, checked to be one, a plain file of its own, never a link.
func readListedIndex(root *os.Root, identity string) (Session, error) {
	st, err := root.Lstat(identity)
	if err != nil {
		return Session{}, err
	}
	sub, err := openSame(root, identity, st)
	if err != nil {
		return Session{}, err
	}
	defer sub.Close()
	b, err := sessFS{root: sub}.readRegular(indexFile)
	if err != nil {
		return Session{}, err
	}
	return parseIndex(b)
}
