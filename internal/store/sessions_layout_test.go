package store

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// randomIdentity is what step 5 will make for a session other than scratch.
func randomIdentity(t *testing.T) string {
	t.Helper()
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	return identityPrefix + hex.EncodeToString(b[:])
}

// Spec ground rule 2, and the order's proof: no name that 0.1.4's session-name
// rule (slugify, whose result is the file stem of <name>.yaml and of
// <name>.lock) can make equals a new identity, so no 0.1.4 file or lock can
// collide with a new folder or its lock.
func TestIdentityFormIsRefusedBy014SessionNameRule(t *testing.T) {
	ids := []string{ScratchIdentity, randomIdentity(t), randomIdentity(t)}
	names := []string{
		"scratch", "s", "s-scratch", "s_scratch", "S_SCRATCH", "s scratch", "s__scratch", "_scratch", "scratch_",
		"s_" + strings.Repeat("a", 32), "Ünï_côde", ".", "", "a.lock", "s_scratch.lock",
	}
	for _, id := range ids {
		names = append(names, id, strings.ToUpper(id), strings.ReplaceAll(id, "_", "-"), strings.ReplaceAll(id, "_", " "))
	}
	for _, id := range ids {
		if !validIdentity(id) {
			t.Fatalf("%q is not an identity", id)
		}
		for _, n := range names {
			stem := slugify(n)
			if stem == id || stem+".yaml" == id+".yaml" || stem+".lock" == id+sessionLockExt {
				t.Errorf("0.1.4 names %q as %q, which is the identity %q", n, stem, id)
			}
		}
	}
	// The reason, as a property of the rule: it never writes an underscore.
	for r := rune(0); r < 0x3000; r++ {
		if strings.ContainsRune(slugify("a"+string(r)+"b"), '_') {
			t.Fatalf("slugify lets %U become an underscore", r)
		}
	}
	// And the other way: a name made by 0.1.4's rule is never an identity.
	for _, n := range names {
		if validIdentity(slugify(n)) || validIdentity(slugify(n)+".yaml") {
			t.Errorf("a 0.1.4 name made from %q reads as an identity", n)
		}
	}
}

// Refused places: the sessions folder inside the charts folder and the charts
// folder inside the sessions folder, judged on real paths.
func TestOpenRefusesNestedChartsAndSessionsFolders(t *testing.T) {
	for _, tc := range []string{"sessions inside the charts folder", "charts folder inside the sessions folder", "the same folder", "through a link"} {
		t.Run(tc, func(t *testing.T) {
			sessionSandbox(t)
			sessions := SessionsDir()
			charts := ""
			switch tc {
			case "sessions inside the charts folder":
				charts = filepath.Dir(filepath.Dir(sessions)) // data/
			case "charts folder inside the sessions folder":
				charts = filepath.Join(sessions, "charts")
			case "the same folder":
				charts = sessions
			case "through a link":
				if err := os.MkdirAll(sessions, 0o700); err != nil {
					t.Fatal(err)
				}
				charts = filepath.Join(t.TempDir(), "pool")
				if err := os.Symlink(sessions, charts); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("SEXTILE_CHARTS_DIR", charts)
			h, err := OpenScratch(charts)
			if h != nil {
				t.Fatal("a refused place opened")
			}
			if oe, ok := err.(*OpenError); !ok || oe.Kind != OpenPlace {
				t.Fatalf("err = %v, want OpenPlace", err)
			}
			if _, err := os.Lstat(filepath.Join(sessions, ScratchIdentity)); !os.IsNotExist(err) {
				t.Errorf("a refused place made a session folder (stat err %v)", err)
			}
		})
	}
}

// 0.1.4's files are never read, written, moved or removed: a seeded tree of
// them, byte, mode and time for each, is the same after scratch is opened,
// written, recovered and closed. The tree holds every kind 0.1.4 keeps,
// including a named session called scratch with its lock.
func TestSessionStoreNeverTouches014Files(t *testing.T) {
	sessionSandbox(t)
	state := filepath.Join(os.Getenv("XDG_STATE_HOME"), "sextile")
	data := filepath.Join(os.Getenv("XDG_DATA_HOME"), "sextile")
	seeded := map[string]string{
		filepath.Join(data, "sessions", "anna.yaml"):                             "version: 4\n# anna\n",
		filepath.Join(data, "sessions", "anna.lock"):                             "4242\n",
		filepath.Join(data, "sessions", "scratch.yaml"):                          "version: 4\n# a named session called scratch\n",
		filepath.Join(data, "sessions", "scratch.lock"):                          "4242\n",
		filepath.Join(data, "sessions", ".trash", "ben-20261101T000000Z.yaml"):   "version: 4\n# trashed\n",
		filepath.Join(data, "session", "session.yaml"):                           "version: 3\n# pre-0.1.2\n",
		filepath.Join(state, "session", "session.yaml"):                          "version: 4\n# 0.1.4 scratch\n",
		filepath.Join(state, "session", "session.yaml.refused-20261101T000000Z"): "version: 9\n",
		filepath.Join(state, "session", "sextile.lock"):                          "4242\n",
		filepath.Join(state, "last-session", strings.Repeat("a", 64)):            "anna.yaml\n",
	}
	for p, body := range seeded {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o640); err != nil {
			t.Fatal(err)
		}
		old := mustTime(t, "2026-01-02T03:04:05Z")
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	snap := func() map[string]string {
		out := map[string]string{}
		for p := range seeded {
			fi, err := os.Lstat(p)
			if err != nil {
				out[p] = "gone: " + err.Error()
				continue
			}
			b, _ := os.ReadFile(p)
			out[p] = string(b) + "|" + fi.Mode().String() + "|" + fi.ModTime().String()
		}
		return out
	}
	before := snap()
	w := watchTouches(t, seeded)

	h, err := OpenScratch(ChartsDir())
	if err != nil {
		t.Fatal(err)
	}
	s := listSession()
	if err := h.Write(s); err != nil {
		t.Fatal(err)
	}
	h.Close()
	h, err = OpenScratch(ChartsDir())
	if err != nil {
		t.Fatal(err)
	}
	h.Close()
	// Every operation on sessions as wholes, the shared trash included.
	n, err := NewSession(ChartsDir())
	if err != nil {
		t.Fatal(err)
	}
	newID := n.Identity()
	if err := n.Write(s); err != nil {
		t.Fatal(err)
	}
	if err := n.Rename("anna"); err != nil { // 0.1.4's anna.yaml and anna.lock are no session of ours
		t.Fatal(err)
	}
	if err := n.Rename("Ben"); err != nil {
		t.Fatal(err)
	}
	n.Close()
	if err := RenameSession(ChartsDir(), newID, "anna"); err != nil {
		t.Fatal(err)
	}
	if err := WriteLast(newID); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadLast(); err != nil {
		t.Fatal(err)
	}
	if n, err = OpenExisting(ChartsDir(), newID); err != nil {
		t.Fatal(err)
	}
	n.Close()
	if _, err := ListSessions(); err != nil {
		t.Fatal(err)
	}
	if _, err := DeleteSession(newID); err != nil {
		t.Fatal(err)
	}

	// Not read, not opened, not changed: the file system itself says so.
	if touched := w.touched(); len(touched) != 0 {
		t.Errorf("0.1.4's files were touched (opened, read, written, renamed or removed): %v", touched)
	}
	after := snap()
	for p, b := range before {
		if after[p] != b {
			t.Errorf("%s changed:\nbefore %q\nafter  %q", p, b, after[p])
		}
	}
	// And nothing new appeared beside them except the sessions' folders and
	// locks and `last`.
	entries, err := os.ReadDir(filepath.Join(data, "sessions"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if _, old := seeded[filepath.Join(data, "sessions", e.Name())]; old || e.Name() == ".trash" {
			continue
		}
		switch e.Name() {
		case ScratchIdentity, ScratchIdentity + sessionLockExt, newID + sessionLockExt, lastFile, namesLockFile:
		default:
			t.Errorf("an unexpected new entry %q", e.Name())
		}
	}
	for _, d := range []string{filepath.Join(state, "session"), filepath.Join(state, "last-session")} {
		es, _ := os.ReadDir(d)
		for _, e := range es {
			if _, ok := seeded[filepath.Join(d, e.Name())]; !ok {
				t.Errorf("a new entry %s in the 0.1.4 state folder", filepath.Join(d, e.Name()))
			}
		}
	}
}
