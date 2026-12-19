package settings

import (
	"fmt"
	"os"
	"strings"
)

// SetAll writes several settings at once, pairs of key and value as Set takes
// them: the same lock, one read of the file, each key edited in turn on the
// bytes, and the result checked as a whole before it is published once, by
// the one temporary file and rename of Set. Any key Sextile refuses, a value
// it cannot use, a form it does not change or a result it cannot read,
// writes none of them, and the file and its time stay as they were. The keys
// of a latitude and a longitude are written together this way: the file is
// only read as a whole.
func SetAll(pairs [][2]string) error {
	type step struct {
		path []string
		lit  string
	}
	steps := make([]step, 0, len(pairs))
	for _, kv := range pairs {
		path := strings.Split(kv[0], ".")
		if len(path) < 2 {
			return fmt.Errorf("%s is not a setting", kv[0])
		}
		k, ok := lookup(path)
		if !ok || !isBareName(path[len(path)-1]) {
			return fmt.Errorf("%s is not a setting", kv[0])
		}
		lit, err := encode(k, kv[1])
		if err != nil {
			return err
		}
		steps = append(steps, step{path, lit})
	}
	return publish(func(before []byte, _ Settings) ([]byte, bool, error) {
		next := before
		for _, s := range steps {
			var err error
			if next, err = change(next, s.path, s.lit); err != nil {
				return nil, false, err
			}
		}
		return next, false, nil
	})
}

// publish is the writer's one road: under the lock it reads the file, hands
// its bytes to edit (nil when there is none) with the settings they parse
// to, and publishes what edit
// returns by one temporary file of the file's mode, a second read and one
// rename, again from the start when an editor wrote meanwhile. A file
// Sextile cannot use is refused before edit runs; a result it cannot read is
// ErrForm. skip publishes nothing: the file and its time stay as they were.
// An error after the rename (the folder's sync) is returned with the file
// already changed.
func publish(edit func(before []byte, read Settings) (next []byte, skip bool, err error)) error {
	unlock, err := lock()
	if err != nil {
		return err
	}
	defer unlock()
	for range attempts {
		before, err := readOrNone(Path())
		if err != nil {
			return err
		}
		var read Settings
		if before != nil {
			if read, err = parse(Path(), before); err != nil {
				return err
			}
		}
		next, skip, err := edit(before, read)
		if err != nil || skip {
			return err
		}
		if _, err := parse(Path(), next); err != nil {
			return ErrForm
		}
		tmp, err := writeTemp(next, modeOf(Path()))
		if err != nil {
			return err
		}
		beforeRename()
		again, err := readOrNone(Path())
		if err == nil && sameFile(before, again) {
			if err = os.Rename(tmp, Path()); err == nil {
				return syncDir(Dir())
			}
		}
		os.Remove(tmp)
		if err != nil {
			return err
		}
		// an editor wrote meanwhile: its bytes are the new start
	}
	return ErrChanging
}
