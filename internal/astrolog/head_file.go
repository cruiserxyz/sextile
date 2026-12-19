package astrolog

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// Sextile's own .as file (sextile-control workbench/sprints/the-large-log.md
// § 4): every call loads CallHead from one file, `-i <file>`, instead of
// carrying its words inline, so the command a user copies from the large Log
// is short enough to read and still runs exactly what the screen ran. The
// file is named by its content and never changed once written: a line that
// names it names those words for good. It lives in the run's private folder,
// swept at a later start once the run has ended. A host whose astrolog.as
// forbids -i (`-0i`) keeps the head inline: still exact, only longer.

// HeadFilePrefix and headFileSuffix frame the file's name around the first 12
// hex digits of its content's SHA-256.
const (
	HeadFilePrefix = "sextile-"
	headFileSuffix = ".as"
)

// headFileName is the name of the file holding content.
func headFileName(content []byte) string {
	sum := sha256.Sum256(content)
	return HeadFilePrefix + hex.EncodeToString(sum[:])[:12] + headFileSuffix
}

// HeadFileName is the name of the file that holds CallHead: what a call that
// loads it names, wherever the file is.
func HeadFileName() (string, error) {
	b, err := asFile(CallHead()[len(pagerOff):])
	if err != nil {
		return "", err
	}
	return headFileName(b), nil
}

// forbidden holds each place (the binary and the environment Astrolog runs
// with: a test points it at another data folder) whose astrolog.as was found
// to forbid -i: its calls carry the head inline for the rest of the run.
var forbidden = struct {
	sync.Mutex
	by map[string]bool
}{by: map[string]bool{}}

// headPlaceKey is where a refusal is kept: the binary and the environment.
func headPlaceKey(ctx context.Context) string {
	return binary + "\x00" + strings.Join(astrologEnv(ctx), "\x00")
}

// maxHeadPath is the longest path the file may have. Astrolog 8.00 builds
// each place it looks for a -i file in a 255-byte buffer (io.cpp FileOpen):
// its own folder, a -Yi folder (at most 80 bytes as astrolog.as sets one) or
// an environment folder, then the name. 120 bytes leave the name room after
// any of those; with the binary's own path it must also stay under 250.
// Past either the head stays inline.
const maxHeadPath = 120

// headPathFits says path leaves Astrolog's buffer room after the folders it
// may put before it.
func headPathFits(path string) bool {
	if len(path) > maxHeadPath || len(binary)+len(path) > 250 {
		return false
	}
	for _, kv := range astrologEnv(context.Background()) {
		if k, v, _ := strings.Cut(kv, "="); k != "PATH" && k != "HOME" && len(v)+1+len(path) > 250 {
			return false
		}
	}
	return true
}

// callHead is the head a call made under ctx starts with: `-YQ 0 -i` and
// Sextile's own file, or CallHead inline where the file cannot be written,
// its path is too long, or the host forbids -i. The file is checked on every
// call and written again when it is gone or holds anything else.
func callHead(ctx context.Context) []string {
	// The place is read before the lock is taken: reading it may fail.
	key := headPlaceKey(ctx)
	forbidden.Lock()
	refused := forbidden.by[key]
	forbidden.Unlock()
	if refused {
		return CallHead()
	}
	content, err := asFile(CallHead()[len(pagerOff):])
	if err != nil {
		return CallHead()
	}
	base, err := PrivateTempBase()
	if err != nil {
		return CallHead()
	}
	path := filepath.Join(base, headFileName(content))
	if !headPathFits(path) || writeHeadFile(path, content) != nil {
		return CallHead()
	}
	return append(slices.Clone(pagerOff), "-i", path)
}

// headFailed says a call that loaded the file failed for the file alone, so
// the caller runs it once again: the host's astrolog.as forbids -i (`-0i`:
// "The switch -i is not allowed now.", exit 1), which also keeps every later
// call of ctx's place inline; or the file was gone when Astrolog opened it
// ("File '<path>' not found.", exit 1), which the next call writes again.
func headFailed(ctx context.Context, argv []string, err error, out ...[]byte) bool {
	if err == nil || len(argv) < 4 || argv[2] != "-i" || !strings.HasPrefix(filepath.Base(argv[3]), HeadFilePrefix) {
		return false
	}
	said := func(line string) bool {
		return slices.ContainsFunc(out, func(b []byte) bool {
			return slices.ContainsFunc(bytes.Split(b, []byte("\n")), func(l []byte) bool {
				return string(bytes.TrimRight(l, "\r ")) == line
			})
		})
	}
	switch {
	case said(headForbidden):
		key := headPlaceKey(ctx)
		forbidden.Lock()
		forbidden.by[key] = true
		forbidden.Unlock()
		return true
	case said("Astrolog: File '" + argv[3] + "' not found."):
		return true
	}
	return false
}

// headForbidden is what Astrolog says when -i is not allowed.
const headForbidden = "Astrolog: The switch -i is not allowed now."

// astrologEnv is what of the environment decides which Astrolog runs and
// which astrolog.as it reads: the ctx's, else the process's.
func astrologEnv(ctx context.Context) []string {
	env, ok := ctx.Value(spawnEnvKey{}).([]string)
	if !ok {
		env = os.Environ()
	}
	var out []string
	for _, kv := range env {
		for _, k := range []string{"PATH=", "ASTROLOG=", "ASTR=", "ASTR800=", "HOME="} {
			if strings.HasPrefix(kv, k) {
				out = append(out, kv)
			}
		}
	}
	return out
}

// writeHeadFile makes the file at path hold content: a regular file holding
// it is left as it is; anything else there (nothing, other bytes, a link) is
// replaced. It is written under another name and moved into place, so no
// call ever reads it half written.
func writeHeadFile(path string, content []byte) error {
	if fi, err := os.Lstat(path); err == nil && fi.Mode().IsRegular() && fi.Size() == int64(len(content)) {
		if b, err := os.ReadFile(path); err == nil && bytes.Equal(b, content) {
			return nil
		}
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".head-")
	if err != nil {
		return err
	}
	_, err = f.Write(content)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}

// pagerOff starts every call, the file's included: Astrolog never pages,
// whatever the host's astrolog.as says, before it reads anything else (C1).
// The file holds the rest of CallHead.
var pagerOff = []string{"-YQ", "0"}
