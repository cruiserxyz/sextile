package testenv

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// folderPrefix starts the name of every folder a test is given.
const folderPrefix = "sextile-t-"

// Dir is a folder of t's own, removed at its end: t.TempDir with a name of one
// fixed length. A path a screen draws decides where a border ends and how wide
// a box is; a name of varying length (os.MkdirTemp's, t.TempDir's) would draw
// the same screen differently from one run to the next.
func Dir(t testing.TB) string {
	t.Helper()
	dir, err := makeDir("")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Errorf("testenv: the test's folder stays: %v", err)
		}
	})
	return dir
}

// makeDir makes a folder with a random name of one fixed length in parent, the
// system's temporary folder when it is empty.
func makeDir(parent string) (string, error) {
	if parent == "" {
		parent = os.TempDir()
	}
	for range 10 {
		b := make([]byte, 4)
		if _, err := rand.Read(b); err != nil {
			return "", err
		}
		dir := filepath.Join(parent, folderPrefix+hex.EncodeToString(b))
		err := os.Mkdir(dir, 0o700)
		if err == nil {
			return dir, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
	}
	return "", errors.New("testenv: no free folder name")
}

// randomName finds the random part of a path under a test's folder in drawn
// text, whole or cut on either side: after the prefix, or before one of the
// folders a test puts in it.
var randomName = regexp.MustCompile(folderPrefix + `[0-9a-f]{1,8}|[0-9a-f]{1,8}/(?:config|data|state|home|charts|\.local|\.config|\.cache)\b`)

// Steady is drawn text with the random part of every test folder's name as
// zeros, one for each character: nothing else of the text changes.
func Steady(s string) string {
	return randomName.ReplaceAllStringFunc(s, func(m string) string {
		from, to := 0, strings.IndexByte(m, '/')
		if strings.HasPrefix(m, folderPrefix) {
			from, to = len(folderPrefix), len(m)
		}
		return m[:from] + strings.Repeat("0", to-from) + m[to:]
	})
}
