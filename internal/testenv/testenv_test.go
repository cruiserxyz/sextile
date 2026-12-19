package testenv

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// keepEnv has the harness put back, after the test, every variable Run sets:
// Run sets them for the whole process, and a later test's go command would
// otherwise run with HOME in a sandbox already removed, and make it again.
func keepEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"HOME", "XDG_DATA_HOME", "XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME",
		"SEXTILE_CHARTS_DIR", "SEXTILE_DEV_CHARTS_DIR", "SEXTILE_LAUNCH", "SEXTILE_CHARTS_HOST_PATH",
		"SEXTILE_BACKUP_HOST_PATH", "SEXTILE_CHARTS_READONLY", "SEXTILE_ORIGINALS_SET",
		"SEXTILE_ORIGINALS_CREATED", "SEXTILE_SESSIONS_HOST_PATH", RootEnv} {
		t.Setenv(k, os.Getenv(k))
	}
}

// Redirecting HOME and the XDG bases is not isolation on its own:
// ChartsDir gives SEXTILE_CHARTS_DIR the TOP precedence and consults
// SEXTILE_DEV_CHARTS_DIR before falling back to the XDG default. An operator
// with either exported — and ./test_charts, the gitignored dev library the
// repo's own .env names, is a real one holding real chart files — kept a test
// pointed at their data no matter what HOME said.
func TestRunIsolatesTheChartLibraryOverrides(t *testing.T) {
	keepEnv(t)
	for k, v := range map[string]string{
		"HOME":                   "/operator/home",
		"XDG_DATA_HOME":          "/operator/home/.local/share",
		"XDG_CONFIG_HOME":        "/operator/home/.config",
		"XDG_STATE_HOME":         "/operator/home/.local/state",
		"XDG_CACHE_HOME":         "/operator/home/.cache",
		"SEXTILE_CHARTS_DIR":     "/operator/real/client-charts",
		"SEXTILE_DEV_CHARTS_DIR": "/repo/test_charts",
		"SEXTILE_ATLAS_PATH":     "/operator/atlas/atlas.as",
	} {
		t.Setenv(k, v) // recorded so the harness restores it after this test
	}

	var inside map[string]string
	var sandbox string
	code := Run(func() int {
		inside = map[string]string{}
		for _, k := range []string{"HOME", "XDG_DATA_HOME", "XDG_CONFIG_HOME",
			"XDG_STATE_HOME", "XDG_CACHE_HOME", "SEXTILE_CHARTS_DIR", "SEXTILE_DEV_CHARTS_DIR",
			"SEXTILE_ATLAS_PATH"} {
			inside[k] = os.Getenv(k)
		}
		sandbox = os.Getenv("HOME")
		return 0
	})
	if code != 0 {
		t.Fatalf("Run returned %d", code)
	}

	if inside["SEXTILE_DEV_CHARTS_DIR"] != "" {
		t.Errorf("SEXTILE_DEV_CHARTS_DIR = %q inside the sandbox, want it cleared — "+
			"the dev tier is the repo's own ./test_charts, which is the operator's "+
			"local chart library", inside["SEXTILE_DEV_CHARTS_DIR"])
	}
	if got := inside["SEXTILE_CHARTS_DIR"]; got == "" || !strings.HasPrefix(got, sandbox) {
		t.Errorf("SEXTILE_CHARTS_DIR = %q, want a path inside the sandbox %q — "+
			"it is the TOP precedence tier, so leaving the operator's value "+
			"standing defeats every other redirect", got, sandbox)
	}
	for _, k := range []string{"XDG_DATA_HOME", "XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"} {
		if !strings.HasPrefix(inside[k], sandbox) {
			t.Errorf("%s = %q, want it under the sandbox %q", k, inside[k], sandbox)
		}
	}
	if sandbox == "/operator/home" || sandbox == "" {
		t.Errorf("HOME = %q; the sandbox was never applied", sandbox)
	}

	// The sandbox is removed when the tests it wrapped finish.
	if _, err := os.Stat(sandbox); !os.IsNotExist(err) {
		t.Errorf("sandbox %s survives Run: stat err = %v", sandbox, err)
	}
	// The atlas is deliberately NOT redirected: it is read-only reference data
	// the .as translation genuinely needs, and there is no copy in a sandbox.
	if got := inside["SEXTILE_ATLAS_PATH"]; got != "/operator/atlas/atlas.as" {
		t.Errorf("SEXTILE_ATLAS_PATH = %q inside the sandbox, want it passed through: "+
			"tests need the real atlas", got)
	}
	_ = filepath.Join // keep the import honest if the assertions above change
}

// The launcher's contract variables steer which folder's backups and session a
// run uses (SEXTILE_CHARTS_HOST_PATH, under SEXTILE_LAUNCH) and what path the
// operator is shown (SEXTILE_BACKUP_HOST_PATH). A test run from inside a
// launched shell must not inherit them, or a backup test would key on the
// operator's real charts folder.
func TestRunClearsTheLauncherContract(t *testing.T) {
	keepEnv(t)
	for k, v := range map[string]string{
		"SEXTILE_LAUNCH":           "docker sextile:0.1.2",
		"SEXTILE_CHARTS_HOST_PATH": "/operator/real/client-charts",
		"SEXTILE_BACKUP_HOST_PATH": "/operator/home/.local/share/sextile/backup",
	} {
		t.Setenv(k, v)
	}
	inside := map[string]string{}
	Run(func() int {
		for _, k := range []string{"SEXTILE_LAUNCH", "SEXTILE_CHARTS_HOST_PATH", "SEXTILE_BACKUP_HOST_PATH"} {
			inside[k] = os.Getenv(k)
		}
		return 0
	})
	for k, v := range inside {
		if v != "" {
			t.Errorf("%s = %q inside the sandbox, want it cleared", k, v)
		}
	}
}

// Pinned before Run, Go's own folders keep their values inside the sandbox, so
// a go command a test starts finds its build cache; Sextile's paths still move.
func TestPinnedGoFoldersSurviveRun(t *testing.T) {
	keepEnv(t)
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go on PATH")
	}
	for _, k := range append([]string{"HOME", "XDG_CACHE_HOME", "XDG_CONFIG_HOME", "GOENV", "GOPATH"}, goFolders...) {
		t.Setenv(k, os.Getenv(k))
	}
	goEnv := func(k string) string {
		b, err := exec.Command("go", "env", k).Output()
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(b))
	}
	// its own list, not goFolders: dropping a cache from goFolders must fail here
	caches := []string{"GOCACHE", "GOMODCACHE"}
	// unset, so only the pin can keep them (an exported value would ride
	// into the sandbox on its own and the test would see nothing)
	for _, k := range append([]string{"GOPATH", "GOENV"}, caches...) {
		os.Unsetenv(k) // GOPATH too: the module cache's default follows it; GOENV, so its sandbox default shows
	}
	want := map[string]string{}
	for _, k := range caches {
		want[k] = goEnv(k)
	}
	inside := map[string]string{}
	var home, settings, telemetry string
	PinGoFolders()
	Run(func() int {
		for _, k := range caches {
			inside[k] = goEnv(k)
		}
		home, settings, telemetry = os.Getenv("HOME"), goEnv("GOENV"), goEnv("GOTELEMETRY")
		return 0
	})
	for _, k := range caches {
		if inside[k] != want[k] {
			t.Errorf("inside the sandbox %s is %q, outside %q", k, inside[k], want[k])
		}
		if strings.HasPrefix(inside[k], home) {
			t.Errorf("%s %q is inside the sandbox HOME %q", k, inside[k], home)
		}
	}
	// the settings file stays in the sandbox: no saved setting reaches a
	// nested build
	if !strings.HasPrefix(settings, home) {
		t.Errorf("go's settings file %q is outside the sandbox HOME %q", settings, home)
	}
	// a telemetry child would write into the sandbox after Run removed it
	if telemetry != "off" {
		t.Errorf("go's telemetry inside the sandbox is %q, want off", telemetry)
	}
}

// Run alone starts no go command: a cache variable unset before it is unset
// inside it.
func TestRunAlonePinsNothing(t *testing.T) {
	keepEnv(t)
	for _, k := range goFolders {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	inside := map[string]bool{}
	Run(func() int {
		for _, k := range goFolders {
			_, inside[k] = os.LookupEnv(k)
		}
		return 0
	})
	for k, set := range inside {
		if set {
			t.Errorf("%s is set inside Run: Run pinned Go's folders itself", k)
		}
	}
}

// helperExitEnv makes TestHelperLeavesThroughExit the child below: it runs Run
// and leaves through os.Exit, so Run's own removal never happens.
const helperExitEnv = "TESTENV_HELPER_EXIT"

func TestHelperLeavesThroughExit(t *testing.T) {
	out := os.Getenv(helperExitEnv)
	if out == "" {
		t.Skip("run by TestAChildThatExitsLeavesNoFolder")
	}
	Run(func() int {
		home := os.Getenv("HOME")
		if fi, err := os.Stat(home); err != nil || !fi.IsDir() {
			home = "" // reported as no sandbox
		}
		if err := os.WriteFile(out, []byte(home), 0o600); err != nil {
			os.Exit(2)
		}
		os.Exit(3)
		return 0
	})
}

// A test binary run again by a test, and ended before Run removes its sandbox
// (killed, or os.Exit), leaves no folder once its parent's Run is done.
func TestAChildThatExitsLeavesNoFolder(t *testing.T) {
	keepEnv(t)
	if os.Getenv(helperExitEnv) != "" {
		t.Skip("parent only")
	}
	t.Setenv(RootEnv, "")
	said := filepath.Join(t.TempDir(), "child-home")
	var parent string
	Run(func() int {
		parent = os.Getenv("HOME")
		cmd := exec.Command(os.Args[0], "-test.run=^TestHelperLeavesThroughExit$", "-test.count=1")
		cmd.Env = append(os.Environ(), helperExitEnv+"="+said)
		if out, err := cmd.CombinedOutput(); err == nil {
			t.Errorf("the child did not leave through os.Exit:\n%s", out)
		}
		return 0
	})
	b, err := os.ReadFile(said)
	if err != nil {
		t.Fatal(err)
	}
	child := string(b)
	if child == "" || child == parent || !strings.HasPrefix(child, parent+string(filepath.Separator)) {
		t.Fatalf("the child's HOME %q is not a sandbox of its own inside its parent's %q", child, parent)
	}
	if _, err := os.Stat(child); !os.IsNotExist(err) {
		t.Errorf("the child's sandbox %s survives its parent's Run (stat err %v)", child, err)
	}
}
