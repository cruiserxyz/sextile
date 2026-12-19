// Package testenv isolates a test binary from the operator's own files.
//
// Sextile resolves every file it owns — the chart library, preferences, the
// session — from HOME and the XDG base directories. A test that reaches one of
// those paths without having redirected them operates on the operator's real
// data. Before an earlier change that was not a hazard but a fact: `go test ./...`
// overwrote a real session, because pressing "q" in an internal/ui test
// runs the whole quit path including the session's write, and only the tests
// that remembered a per-test sandbox were safe.
//
// Run makes isolation the DEFAULT for a whole test binary instead of something
// each test must remember. Per-test sandboxes still work and still win —
// t.Setenv overrides what Run set, so nothing existing changes meaning. What
// changes is the cost of forgetting one: a stray file in a temp directory
// rather than the operator's data.
//
// It is imported only from _test.go files.
package testenv

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// Run executes a package's tests with HOME and the XDG base directories
// pointed at a fresh temp directory, removed when they finish. Use it as the
// whole body of TestMain:
//
//	func TestMain(m *testing.M) { os.Exit(testenv.Run(m.Run)) }
//
// The directories are not created: Sextile's own readers must still handle an
// absent chart library and an absent preferences file, which is the state a
// first launch is in, and creating them here would hide that.
//
// Run starts no program. A package whose tests start a go command calls
// PinGoFolders first.
//
// A test binary started by a test (a helper the store's crash tests kill, a
// judge child that fails on purpose) runs Run again: its sandbox is made inside
// the parent's, named by RootEnv, so it goes with the parent's even when the
// child is killed or leaves through os.Exit before its own removal runs.
func Run(run func() int) int {
	parent := os.Getenv(RootEnv)
	if fi, err := os.Stat(parent); parent == "" || err != nil || !fi.IsDir() {
		parent = ""
	}
	dir, err := makeDir(parent)
	if err != nil {
		fmt.Fprintf(os.Stderr, "testenv: cannot isolate this test binary: %v\n", err)
		return 1
	}
	defer os.RemoveAll(dir)

	// Every variable Sextile's path resolution consults, plus the XDG bases it
	// does not read today: an unset one falls back to $HOME, which is already
	// redirected, but naming them keeps a future path from resolving out of
	// the sandbox without this file being touched.
	//
	// The two SEXTILE_*_CHARTS_DIR tiers are not optional. ChartsDir
	// gives SEXTILE_CHARTS_DIR the TOP precedence and consults
	// SEXTILE_DEV_CHARTS_DIR before the XDG default, so redirecting HOME alone
	// isolates nothing for an operator who exports either — and ./test_charts,
	// the dev library this repo's own .env names, is a real chart directory on
	// the operator's disk. The live tier is pointed inside the sandbox (that is
	// where an earlier change says isolation belongs) and the dev tier is cleared, which
	// an earlier change explicitly allows.
	//
	// SEXTILE_ATLAS_PATH is deliberately NOT redirected: it is read-only
	// reference data the chart-file translation genuinely needs, and no copy of it
	// exists inside a sandbox. Tests that want it missing set it themselves.
	for k, v := range map[string]string{
		"HOME":                   dir,
		"XDG_DATA_HOME":          filepath.Join(dir, ".local", "share"),
		"XDG_CONFIG_HOME":        filepath.Join(dir, ".config"),
		"XDG_STATE_HOME":         filepath.Join(dir, ".local", "state"),
		"XDG_CACHE_HOME":         filepath.Join(dir, ".cache"),
		"SEXTILE_CHARTS_DIR":     filepath.Join(dir, ".local", "share", "sextile", "charts"),
		"SEXTILE_DEV_CHARTS_DIR": "",
		// The launcher's contract: with SEXTILE_LAUNCH set, the host path
		// decides which folder's backups and session a run uses. A test
		// started from a launched shell must not key on the operator's own
		// charts folder.
		"SEXTILE_LAUNCH":           "",
		"SEXTILE_CHARTS_HOST_PATH": "",
		"SEXTILE_BACKUP_HOST_PATH": "",
		// The launcher's read-only run protects every charts folder; a test
		// started from such a shell must not inherit it.
		"SEXTILE_CHARTS_READONLY": "",
		// The launcher's word for the charts folder, recorded at start.
		"SEXTILE_ORIGINALS_SET":      "",
		"SEXTILE_ORIGINALS_CREATED":  "",
		"SEXTILE_SESSIONS_HOST_PATH": "",
		RootEnv:                      dir,
	} {
		if err := os.Setenv(k, v); err != nil {
			fmt.Fprintf(os.Stderr, "testenv: cannot set %s: %v\n", k, err)
			return 1
		}
	}
	if goPinned {
		// A go command's telemetry child writes its counters into the
		// sandbox after the command ends, and would make the folder again
		// once Run has removed it. Off, it starts no child.
		mode := filepath.Join(dir, ".config", "go", "telemetry", "mode")
		err := os.MkdirAll(filepath.Dir(mode), 0o700)
		if err == nil {
			err = os.WriteFile(mode, []byte("off"), 0o600)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "testenv: cannot turn go's telemetry off in the sandbox: %v\n", err)
			return 1
		}
	}
	return run()
}

// RootEnv names the sandbox of the test binary that started this one; Run
// sets it to its own.
const RootEnv = "SEXTILE_TESTENV_ROOT"

// goFolders are the variables naming Go's two caches: the build cache and the
// module cache. Both are keyed by content, so a test's go command adds to
// them and never changes what another build reads. Go's settings file and its
// path stay in the sandbox: a saved setting (GOFLAGS, an overlay) would
// otherwise reach every nested build.
var goFolders = []string{"GOCACHE", "GOMODCACHE"}

// goPinned is set by PinGoFolders: this binary's tests start go commands.
var goPinned bool

// PinGoFolders sets each of goFolders to the value go resolves for it now,
// from the real HOME, so a go command a test starts (a nested go test, the
// judge's build of the program) finds the build cache instead of an empty one
// under the sandbox. Call it before Run, which moves HOME, and only from a
// package whose tests start a go command: it runs `go env` once.
//
//	func TestMain(m *testing.M) { testenv.PinGoFolders(); os.Exit(testenv.Run(m.Run)) }
//
// It is a speed-up only: without a working go command nothing is pinned, and a
// test that starts one builds in the sandbox, slowly.
func PinGoFolders() {
	goPinned = true
	if _, err := exec.LookPath("go"); err != nil {
		return
	}
	out, err := exec.Command("go", append([]string{"env", "-json"}, goFolders...)...).Output()
	if err != nil {
		return
	}
	var vals map[string]string
	if json.Unmarshal(out, &vals) != nil {
		return
	}
	for _, k := range goFolders {
		if v := vals[k]; v != "" {
			os.Setenv(k, v)
		}
	}
}
