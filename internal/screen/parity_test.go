package screen

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/cruiserxyz/sextile/internal/testenv"
)

// The parity corpus: every frame a test's driver settles on, View(), in the
// order the test drew them, keyed by the test's name, stored in parityPath.
// The test's folders have names of one length (testenv.Dir), their random part
// held as zeros (parityFrame); all else is held as drawn. A changed byte
// fails the test that drew it, by name, so a change of how the screen is
// drawn that means to show the same thing is held to showing it byte for
// byte. SCREEN_PARITY_STORE=1 with a whole run (no -run, no shards) stores
// what it drew instead of comparing it.
//
// The frames hold what the machine they were stored on draws: its time zone,
// its Astrolog's folder and the data files that Astrolog has. On GitHub's
// runner (GITHUB_ACTIONS=true) SEXTILE_SCREEN_PICTURES=off leaves the
// comparison out; every other check of the tests runs. Anywhere else the
// setting is refused, so the comparison cannot be left out unseen.
const (
	parityPath     = "testdata/parity/frames.gz"
	envParityStore = "SCREEN_PARITY_STORE"
	envParityOff   = "SEXTILE_SCREEN_PICTURES"
)

var parity = struct {
	mu     sync.Mutex
	drawn  map[*testing.T][]string // this run of each test
	last   map[string][]string     // what a test's last run drew, to store
	stored map[string][]string
	loaded bool
	err    error
}{drawn: map[*testing.T][]string{}, last: map[string][]string{}}

// runFolder is the random number of the run's folder in a chart file's path,
// as the Log shows a call, whole or cut on its left.
var runFolder = regexp.MustCompile(`[0-9]{1,10}/sextile-[0-9a-f]{12}\.as`)

// sessionID is a session's own identity, made of the moment and chance, whole
// or cut on its right; the scratch session's is a word.
var sessionID = regexp.MustCompile(`\bs_01[0-9a-z]*`)

// copyID is the name of a session's own copy of a chart file, made by chance,
// whole or cut on its right.
var copyID = regexp.MustCompile(`\bc_[0-9a-f]{6,32}`)

// trashStamp is the end of a deleted session's folder in the trash: the last
// of its identity and the moment of the delete, as a line cut on its left
// shows it.
var trashStamp = regexp.MustCompile(`\b(?:s_01)?[0-9a-z]+-[0-9]{8}T[0-9]{6}Z`)

// parityFrame is a drawn frame with the random part of a folder's, a copy's
// or a session's name as zeros, one for each character: every other byte is as
// drawn.
func parityFrame(v string) string {
	v = trashStamp.ReplaceAllStringFunc(v, func(m string) string {
		const stamp = len("-20060102T150405Z")
		head := ""
		if strings.HasPrefix(m, "s_01") {
			head = "s_01"
		}
		return head + strings.Repeat("0", len(m)-len(head)-stamp) + "-00000000T000000Z"
	})
	v = copyID.ReplaceAllStringFunc(v, func(m string) string {
		return "c_" + strings.Repeat("0", len(m)-len("c_"))
	})
	v = sessionID.ReplaceAllStringFunc(v, func(m string) string {
		return "s_01" + strings.Repeat("0", len(m)-len("s_01"))
	})
	return runFolder.ReplaceAllStringFunc(testenv.Steady(v), func(m string) string {
		n := strings.IndexByte(m, '/')
		return strings.Repeat("0", n) + m[n:]
	})
}

// parityDraw adds the frame d settled on to its test's frames; the first one
// a test draws registers the comparison at its end.
func (d *driver) parityDraw() {
	t := d.t
	frame := parityFrame(d.m.View())
	parity.mu.Lock()
	defer parity.mu.Unlock()
	if _, ok := parity.drawn[t]; !ok {
		t.Cleanup(func() { parityCheck(t) })
	}
	parity.drawn[t] = append(parity.drawn[t], frame)
}

func parityCheck(t *testing.T) {
	name := t.Name()
	parity.mu.Lock()
	defer parity.mu.Unlock()
	got := parity.drawn[t]
	delete(parity.drawn, t)
	parity.last[name] = got
	if os.Getenv(envParityOff) != "" && os.Getenv("GITHUB_ACTIONS") != "true" {
		t.Errorf("parity: %s=%q is for GitHub's runner only", envParityOff, os.Getenv(envParityOff))
		return
	}
	if t.Failed() || os.Getenv(envParityStore) == "1" || os.Getenv(envParityOff) == "off" {
		return
	}
	if !parity.loaded {
		parity.stored, parity.err = readParity(parityPath)
		parity.loaded = true
	}
	if parity.err != nil {
		t.Errorf("parity: %v", parity.err)
		return
	}
	want, ok := parity.stored[name]
	if !ok {
		t.Errorf("parity: no frames stored for %s (%s=1 with a whole run stores them)", name, envParityStore)
		return
	}
	for i := 0; i < max(len(want), len(got)); i++ {
		switch {
		case i >= len(want):
			t.Errorf("parity: %s drew %d frames, %d are stored", name, len(got), len(want))
			return
		case i >= len(got):
			t.Errorf("parity: %s drew %d frames, %d are stored", name, len(got), len(want))
			return
		case want[i] != got[i]:
			t.Errorf("parity: %s draws another frame %d: %s", name, i+1, lineDifference(want[i], got[i]))
			return
		}
	}
}

func lineDifference(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := 0; i < max(len(w), len(g)); i++ {
		var wl, gl string
		if i < len(w) {
			wl = w[i]
		}
		if i < len(g) {
			gl = g[i]
		}
		if wl != gl {
			return fmt.Sprintf("line %d:\n  stored: %q\n  drawn:  %q", i+1, wl, gl)
		}
	}
	return "the frames differ"
}

// The corpus file: each frame a "### <bytes> <name>" line, then its bytes and
// a newline, in the order the tests drew them.
func readParity(path string) (map[string][]string, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string][]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", path, err)
	}
	b, err := io.ReadAll(zr)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", path, err)
	}
	out := map[string][]string{}
	for s := string(b); s != ""; {
		head, rest, ok := strings.Cut(s, "\n")
		var n int
		var name string
		if !ok || !strings.HasPrefix(head, "### ") {
			return nil, fmt.Errorf("%s: a frame without its head", path)
		}
		if size, nm, ok := strings.Cut(head[4:], " "); ok {
			if _, err := fmt.Sscanf(size, "%d", &n); err != nil || n < 0 || n+1 > len(rest) {
				return nil, fmt.Errorf("%s: a frame head %q", path, head)
			}
			name = nm
		}
		out[name] = append(out[name], rest[:n])
		s = rest[n+1:]
	}
	return out, nil
}

// parityUndrawn is the stored tests a whole run did not draw: renamed or gone,
// their frames hold nothing.
func parityUndrawn() []string {
	parity.mu.Lock()
	defer parity.mu.Unlock()
	if !parity.loaded || parity.err != nil {
		return nil
	}
	var out []string
	for n := range parity.stored {
		if _, ok := parity.last[n]; !ok {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

// parityStore writes every frame the run drew, when asked, after the run.
func parityStore() error {
	if os.Getenv(envParityStore) != "1" {
		return nil
	}
	parity.mu.Lock()
	defer parity.mu.Unlock()
	names := make([]string, 0, len(parity.last))
	for n := range parity.last {
		names = append(names, n)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, n := range names {
		for _, f := range parity.last[n] {
			fmt.Fprintf(&b, "### %d %s\n%s\n", len(f), n, f)
		}
	}
	var buf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return err
	}
	zw.Write([]byte(b.String()))
	if err := zw.Close(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(parityPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(parityPath, buf.Bytes(), 0o644)
}
