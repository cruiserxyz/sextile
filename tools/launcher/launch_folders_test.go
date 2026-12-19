package launcher

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// A charts folder inside the sessions folder, or the sessions folder inside it,
// is a FAIL: the container cannot see a nesting on the host.
func TestDoctorRefusesNestedChartsAndSessionsFolders(t *testing.T) {
	re := regexp.MustCompile(`(?m)^FAIL  state: .*cannot be used: .*(is inside the charts folder|is inside the sessions folder)`)
	t.Run("the sessions folder inside the charts folder", func(t *testing.T) {
		r := newRig(t)
		charts := r.mkdir("home/.local/share/sextile")
		r.writeConf("charts-dir=" + charts + "\n")
		mustWrite(t, filepath.Join(charts, "sessions", "anna.yaml"), "client data\n", 0o600)
		res := r.run("doctor", "--port", strconv.Itoa(freePort(t)))
		if res.code != 1 || !re.MatchString(res.stdout) {
			t.Fatalf("exit %d, want a FAIL on the state row:\n%s", res.code, res.stdout)
		}
	})
	t.Run("the charts folder inside the sessions folder", func(t *testing.T) {
		r := newRig(t)
		charts := r.mkdir("home/.local/share/sextile/sessions/charts")
		r.writeConf("charts-dir=" + charts + "\n")
		mustWrite(t, filepath.Join(charts, "..", "anna.yaml"), "client data\n", 0o600)
		res := r.run("doctor", "--port", strconv.Itoa(freePort(t)))
		if res.code != 1 || !re.MatchString(res.stdout) {
			t.Fatalf("exit %d, want a FAIL on the state row:\n%s", res.code, res.stdout)
		}
	})
	t.Run("apart is fine", func(t *testing.T) {
		r := newRig(t)
		r.writeConf("charts-dir=" + r.mkdir("kept") + "\n")
		r.mustSucceed(r.run("doctor", "--port", strconv.Itoa(freePort(t))))
	})
}

// The launcher refuses a charts folder and a sessions folder inside each other
// before it makes a single folder, in the same plain words the screen uses,
// and never prints a control byte of a path.
func TestLaunchRefusesNestedFoldersBeforeMakingAnything(t *testing.T) {
	for name, odd := range map[string]string{"plain": "data", "with an escape in the path": "da\x1b[31mta"} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			data := r.mkdir("x/" + odd)
			r.setenv("XDG_DATA_HOME", data)
			before := snapshot(t, r.home, r.xdg, r.work)
			// the charts folder is the data home: the sessions folder would lie inside it
			res := r.run("--charts-dir", data, "--no-open")
			if res.code != 2 {
				t.Fatalf("exit %d, want 2:\n%s", res.code, res.stderr)
			}
			if strings.ContainsAny(res.stderr, "\x1b\x7f") {
				t.Errorf("a control byte reached standard error: %q", res.stderr)
			}
			for _, want := range []string{"The session in ", "cannot be used: the sessions folder is inside the charts folder", "Your session was not changed.", "then start Sextile again."} {
				if !strings.Contains(res.stderr, want) {
					t.Errorf("the refusal lacks %q:\n%s", want, res.stderr)
				}
			}
			if d := diffSnapshots(before, snapshot(t, r.home, r.xdg, r.work)); len(d) != 0 {
				t.Errorf("a refused launch made %v", d)
			}
			for _, p := range []string{filepath.Join(data, "sextile"), r.defaultState(), r.defaultConfig()} {
				if _, err := os.Lstat(p); err == nil {
					t.Errorf("a refused launch made %s", p)
				}
			}
			r.noBuildOrRun()
		})
	}
}

// --no-docker: a relative XDG base is unset for the app, as the XDG rules say;
// the app would otherwise put its session wherever it was started.
func TestNoDockerUnsetsARelativeXDGBase(t *testing.T) {
	r := newRig(t)
	r.withGo()
	r.withAstrolog(false)
	r.setenv("XDG_DATA_HOME", "rel/data")
	r.setenv("XDG_STATE_HOME", "rel/state")
	r.setenv("XDG_CONFIG_HOME", "rel/config")
	res := r.run("--no-docker", "--charts-dir", r.mkdir("charts"), "--no-open")
	r.mustSucceed(res)
	env, _ := marker(t, res.stdout)
	for _, k := range []string{"XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CONFIG_HOME"} {
		if env[k] != "<unset>" {
			t.Errorf("%s = %q reached the app, want it unset", k, env[k])
		}
	}
}

// fakeStat answers `stat -f -c %t DIR` as a network file system would, for the
// folders named in FAKE_STAT_NET (a prefix), and is the real stat for the rest.
func (r *rig) withNetworkFolder(prefix, hexType string) {
	r.t.Helper()
	real, err := exec.LookPath("stat")
	if err != nil {
		r.t.Skip("no stat")
	}
	body := "#!/usr/bin/env bash\nif [ \"$1 $2 $3\" = '-f -c %t' ]; then\n  case \"$5\" in\n    " + prefix + "*) echo " + hexType + "; exit 0 ;;\n  esac\nfi\nexec " + real + " \"$@\"\n"
	mustWrite(r.t, filepath.Join(r.fakebin, "stat"), body, 0o755)
}

// A sessions folder that would be on a network file system is refused before
// any folder is made, in the screen's words, and nothing reaches Docker.
func TestLaunchRefusesANetworkFileSystemBeforeMakingAnything(t *testing.T) {
	for name, typ := range map[string]string{"NFS": "6969", "SMB": "517b", "CIFS": "ff534d42", "SMB2": "fe534d42", "9p": "1021997", "AFS": "5346414f", "Ceph": "c36400"} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.withNetworkFolder(r.home, typ)
			before := snapshot(t, r.home, r.xdg, r.work)
			res := r.run("--charts-dir", r.mkdir("charts"), "--no-open")
			if res.code != 2 {
				t.Fatalf("exit %d, want 2:\n%s", res.code, res.stderr)
			}
			for _, want := range []string{"The session in ", "network file system (" + name + ")", "Your session was not changed.", "then start Sextile again."} {
				if !strings.Contains(res.stderr, want) {
					t.Errorf("the refusal lacks %q:\n%s", want, res.stderr)
				}
			}
			if d := diffSnapshots(before, snapshot(t, r.home, r.xdg, r.work)); len(d) != 0 {
				t.Errorf("a refused launch made %v", d)
			}
			r.noBuildOrRun()
		})
	}
	t.Run("a local folder is not refused", func(t *testing.T) {
		r := newRig(t)
		r.withNetworkFolder("/nonexistent-prefix", "6969")
		r.mustSucceed(r.run("--charts-dir", r.mkdir("charts"), "--no-open"))
	})
}

// Docker has the terminal's input: a line typed to the launcher reaches the app.
// The launcher replaces itself with `docker run` (exec); a launcher that ran
// Docker in the background would hand it /dev/null and the app would read nothing.
func TestLaunchHandsTheTerminalsInputToDocker(t *testing.T) {
	r := newRig(t)
	got := filepath.Join(r.root, "stdin.txt")
	r.setenv("FAKE_DOCKER_RUN_STDIN", got)
	res := r.runIn("typed to the launcher\n", "--charts-dir", r.mkdir("charts"), "--no-open")
	r.mustSucceed(res)
	if b, err := os.ReadFile(got); err != nil || string(b) != "typed to the launcher" {
		t.Errorf("the app read %q (%v), want the line typed to the launcher", b, err)
	}
}
