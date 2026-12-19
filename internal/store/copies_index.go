package store

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// copies_index.go is the part of the index that names the chart files a session
// holds. `copies:` has one entry per chart file, with the pool file it was taken
// from (its name and checksum at that time); `revisions:` has one entry per
// earlier version kept in `.revisions/`.
//
//	copies:
//	  - file: c_<32 hex>.as
//	    origin: <the pool file's name>
//	    origin-sum: <sha256>
//	revisions:
//	  - id: r_<32 hex>
//	    of: c_<32 hex>.as
//	    sum: <sha256>
//	trash:
//	  - id: t_<32 hex>
//	    of: c_<32 hex>.as
//	    origin: <the pool file's name>
//	    origin-sum: <sha256>
//	    sum: <sha256>
//
// `trash:` has one entry per chart file moved to `.trash/`. The entry keeps the
// identity the file had (`of`), so the revisions of that copy still name it.

var (
	copyFilePattern = regexp.MustCompile(`^c_[0-9a-f]{32}\.as$`)
	revisionIDRe    = regexp.MustCompile(`^r_[0-9a-f]{32}$`)
	trashIDRe       = regexp.MustCompile(`^t_[0-9a-f]{32}$`)
	hexSumPattern   = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

const (
	revisionsDir = ".revisions"
	trashDir     = ".trash"
)

// CopyEntry is one chart file of the session and its origin.
type CopyEntry struct {
	File       string // the file's identity in the session folder: c_<hex>.as
	OriginFile string // the pool file's name
	OriginSum  string // the pool file's sha256 when the copy was taken, or last refreshed
}

// RevisionEntry is one earlier version of a copy, kept at `.revisions/<ID>`.
type RevisionEntry struct {
	ID  string // r_<hex>
	Of  string // the copy it was a version of
	Sum string // sha256 of its bytes
}

// TrashEntry is one chart file moved to the session's trash, at `.trash/<ID>`.
type TrashEntry struct {
	ID         string // t_<hex>
	Of         string // the identity the file had as a copy
	OriginFile string // the pool file it was taken from
	OriginSum  string // that pool file's sha256 when the copy was taken, or last refreshed
	Sum        string // sha256 of the file as it was moved
}

// validOriginName is a pool file name: one path component.
func validOriginName(n string) bool {
	return n != "" && n != "." && n != ".." && !strings.ContainsAny(n, "/\x00") && !strings.HasPrefix(n, ".")
}

// isTrashPath says whether rel is `.trash/<trash identity>`.
func isTrashPath(rel string) bool {
	id, ok := strings.CutPrefix(rel, trashDir+"/")
	return ok && trashIDRe.MatchString(id)
}

func writeCopies(b *strings.Builder, s Session) {
	if len(s.Copies) > 0 {
		b.WriteString("copies:\n")
		for _, c := range s.Copies {
			fmt.Fprintf(b, "  - file: %s\n    origin: %s\n    origin-sum: %s\n", c.File, yamlEscape(c.OriginFile), c.OriginSum)
		}
	}
	if len(s.Revisions) > 0 {
		b.WriteString("revisions:\n")
		for _, r := range s.Revisions {
			fmt.Fprintf(b, "  - id: %s\n    of: %s\n    sum: %s\n", r.ID, r.Of, r.Sum)
		}
	}
	if len(s.Trash) > 0 {
		b.WriteString("trash:\n")
		for _, t := range s.Trash {
			fmt.Fprintf(b, "  - id: %s\n    of: %s\n    origin: %s\n    origin-sum: %s\n    sum: %s\n", t.ID, t.Of, yamlEscape(t.OriginFile), t.OriginSum, t.Sum)
		}
	}
}

// parseCopies reads the three blocks. Anything that is not exactly what
// writeCopies writes is refused; parseIndex's byte-for-byte round trip is the
// last check.
func parseCopies(text string) ([]CopyEntry, []RevisionEntry, []TrashEntry, error) {
	var copies []CopyEntry
	var revs []RevisionEntry
	var trash []TrashEntry
	block := ""
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if key, ok := topLevelKey(line); ok && !strings.HasPrefix(line, "-") {
			block = ""
			if key == "copies" || key == "revisions" || key == "trash" {
				if line != key+":" {
					return nil, nil, nil, fmt.Errorf("%s is not the writer's", key)
				}
				block = key
			}
			continue
		}
		if line == "" && i == len(lines)-1 {
			continue
		}
		get := func(prefix string) (string, error) {
			if i >= len(lines) {
				return "", errors.New("a copy entry is cut short")
			}
			v, ok := strings.CutPrefix(lines[i], prefix)
			if !ok {
				return "", fmt.Errorf("a copy entry is not the writer's")
			}
			i++
			return v, nil
		}
		switch block {
		case "copies":
			f, err := get("  - file: ")
			if err != nil {
				return nil, nil, nil, err
			}
			o, err := get("    origin: ")
			if err != nil {
				return nil, nil, nil, err
			}
			sum, err := get("    origin-sum: ")
			if err != nil {
				return nil, nil, nil, err
			}
			i--
			origin := unquoteScalar(o)
			if !copyFilePattern.MatchString(f) || !validOriginName(origin) || yamlEscape(origin) != o || !hexSumPattern.MatchString(sum) {
				return nil, nil, nil, errors.New("a copy entry is not the writer's")
			}
			copies = append(copies, CopyEntry{File: f, OriginFile: origin, OriginSum: sum})
		case "revisions":
			id, err := get("  - id: ")
			if err != nil {
				return nil, nil, nil, err
			}
			of, err := get("    of: ")
			if err != nil {
				return nil, nil, nil, err
			}
			sum, err := get("    sum: ")
			if err != nil {
				return nil, nil, nil, err
			}
			i--
			if !revisionIDRe.MatchString(id) || !copyFilePattern.MatchString(of) || !hexSumPattern.MatchString(sum) {
				return nil, nil, nil, errors.New("a revision entry is not the writer's")
			}
			revs = append(revs, RevisionEntry{ID: id, Of: of, Sum: sum})
		case "trash":
			id, err := get("  - id: ")
			if err != nil {
				return nil, nil, nil, err
			}
			of, err := get("    of: ")
			if err != nil {
				return nil, nil, nil, err
			}
			o, err := get("    origin: ")
			if err != nil {
				return nil, nil, nil, err
			}
			osum, err := get("    origin-sum: ")
			if err != nil {
				return nil, nil, nil, err
			}
			sum, err := get("    sum: ")
			if err != nil {
				return nil, nil, nil, err
			}
			i--
			origin := unquoteScalar(o)
			if !trashIDRe.MatchString(id) || !copyFilePattern.MatchString(of) || !validOriginName(origin) || yamlEscape(origin) != o || !hexSumPattern.MatchString(osum) || !hexSumPattern.MatchString(sum) {
				return nil, nil, nil, errors.New("a trash entry is not the writer's")
			}
			trash = append(trash, TrashEntry{ID: id, Of: of, OriginFile: origin, OriginSum: osum, Sum: sum})
		}
	}
	seenFile, seenOrigin, seenRev := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, c := range copies {
		if seenFile[c.File] || seenOrigin[c.OriginFile] {
			return nil, nil, nil, errors.New("two copies share a file or an origin")
		}
		seenFile[c.File], seenOrigin[c.OriginFile] = true, true
	}
	seenTrash, trashed := map[string]bool{}, map[string]bool{}
	for _, t := range trash {
		if seenTrash[t.ID] || trashed[t.Of] || seenFile[t.Of] {
			return nil, nil, nil, errors.New("a trash entry is listed twice or names a chart that is still a copy")
		}
		seenTrash[t.ID], trashed[t.Of] = true, true
	}
	for _, r := range revs {
		if seenRev[r.ID] || !(seenFile[r.Of] || trashed[r.Of]) {
			return nil, nil, nil, errors.New("a revision has no copy or is listed twice")
		}
		seenRev[r.ID] = true
	}
	return copies, revs, trash, nil
}
