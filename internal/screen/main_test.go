package screen

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/testenv"
)

// Isolation is the default for this whole test binary, not something each test
// remembers: the screen writes the session, the charts folder, its backups and
// the settings, and a test that forgets its sandbox must cost a stray temp
// file rather than the operator's data. testenv's own tests hold it against
// hostile inherited variables.
func TestMain(m *testing.M) {
	CheckRooted = true
	state.PanicOnInvalid = true
	os.Exit(testenv.Run(func() int {
		code := m.Run()
		if err := parityStore(); err != nil {
			fmt.Fprintln(os.Stderr, "parity:", err)
			return 1
		}
		if left := parityUndrawn(); code == 0 && wholeRun() && len(left) > 0 {
			fmt.Fprintf(os.Stderr, "parity: frames are stored for tests this run did not draw: %q\n", left)
			return 1
		}
		return code
	}))
}

// wholeRun says this run was asked for every test of the package.
func wholeRun() bool {
	for _, f := range []string{"test.run", "test.skip", "test.list"} {
		if v := flag.Lookup(f); v != nil && v.Value.String() != "" {
			return false
		}
	}
	return !testing.Short()
}

// Every folder and file the screen can write to resolves inside the binary's
// sandbox when a test sets nothing itself.
func TestEveryPlaceTheScreenWritesIsInTheSandbox(t *testing.T) {
	root := os.Getenv(testenv.RootEnv)
	if root == "" {
		t.Fatal("no sandbox: TestMain did not run testenv.Run")
	}
	charts := store.ChartsDir()
	for name, p := range map[string]string{
		"the charts folder":  charts,
		"the sessions":       store.SessionsDir(),
		"the preferences":    store.PreferencesPath(),
		"the position file":  store.PositionFile(),
		"the backups":        store.BackupDir(charts),
		"the journal":        store.JournalPath(charts),
		"the settings' home": filepath.Dir(store.PreferencesPath()),
	} {
		if rel, err := filepath.Rel(root, p); err != nil || rel == "." || strings.HasPrefix(rel, "..") {
			t.Errorf("%s resolves to %s, outside the sandbox %s", name, p, root)
		}
	}
}
