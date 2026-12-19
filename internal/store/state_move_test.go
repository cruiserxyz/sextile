// All chart values in this file are constructed synthetic test inputs.
package store

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// stateSandbox gives one test its own XDG bases and a charts folder, and
// returns the charts folder.
func stateSandbox(t *testing.T) (charts string) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("SEXTILE_LAUNCH", "")
	t.Setenv("SEXTILE_CHARTS_HOST_PATH", "")
	t.Setenv("SEXTILE_BACKUP_HOST_PATH", "")
	charts = filepath.Join(root, "charts")
	if err := os.MkdirAll(charts, 0o755); err != nil {
		t.Fatal(err)
	}
	return charts
}

// FolderID is the full sha256 of the physical path: 64 lowercase hex, one ID
// for a folder reached through a link, and the launcher's host path only
// inside the launcher's contract.
func TestFolderIDIsTheFullDigestOfThePhysicalPath(t *testing.T) {
	charts := stateSandbox(t)
	t.Cleanup(OverrideContainerProbe(func() bool { return true }))
	id := FolderID(charts)
	if !validFolderID(id) {
		t.Fatalf("FolderID = %q, want 64 lowercase hex", id)
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(charts, alias); err != nil {
		t.Fatal(err)
	}
	if got := FolderID(alias); got != id {
		t.Errorf("the same folder through a link has ID %s, want %s", got, id)
	}
	if got := FolderID(t.TempDir()); got == id {
		t.Error("two folders share one ID")
	}

	host := "/data/operator/Clients"
	t.Setenv("SEXTILE_CHARTS_HOST_PATH", host)
	if got := FolderID(charts); got != id {
		t.Errorf("SEXTILE_CHARTS_HOST_PATH steered the ID without SEXTILE_LAUNCH")
	}
	t.Setenv("SEXTILE_LAUNCH", "docker sextile:test")
	if got, want := FolderID("/charts"), folderHash(host); got != want {
		t.Errorf("inside the launcher's contract FolderID = %s, want the host path's %s", got, want)
	}
	t.Setenv("SEXTILE_CHARTS_HOST_PATH", "relative/path")
	if got := FolderID(charts); got != id {
		t.Errorf("a relative SEXTILE_CHARTS_HOST_PATH was honoured")
	}
}

// Two folders holding a chart of the same name keep two backups, in two
// folders, outside both charts folders.
func TestTwoFoldersKeepTwoBackups(t *testing.T) {
	stateSandbox(t)
	a, b := t.TempDir(), t.TempDir()
	for _, dir := range []string{a, b} {
		seedChart(t, dir, "Client.as", retitleBefore+"; "+dir+"\n")
		if _, err := OriginalsDoor(dir).Replace("Client.as", []byte(retitleBefore+"; "+dir+"\n"), []byte(retitleFirst), stamp); err != nil {
			t.Fatalf("retitle in %s: %v", dir, err)
		}
	}
	if BackupDir(a) == BackupDir(b) {
		t.Fatalf("two folders share the backup folder %s", BackupDir(a))
	}
	for _, dir := range []string{a, b} {
		if got := readString(t, filepath.Join(BackupDir(dir), BackupName("Client.as", stamp))); got != retitleBefore+"; "+dir+"\n" {
			t.Errorf("%s's backup holds %q, want its own original", dir, got)
		}
		onlyEntries(t, dir, "Client.as")
	}
}

// A backup folder is named by the full 64-hex FolderID of the charts folder's
// physical path, and holds nothing but backups: no file anywhere under the
// data base names the charts folder in plain text.
func TestBackupFolderIsTheFullDigestAndHoldsOnlyBackups(t *testing.T) {
	stateSandbox(t)
	dir := t.TempDir()
	seedChart(t, dir, "Client.as", retitleBefore)
	if _, err := OriginalsDoor(dir).Replace("Client.as", []byte(retitleBefore), []byte(retitleFirst), stamp); err != nil {
		t.Fatal(err)
	}
	physical, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(physical))
	if got, want := filepath.Base(BackupDir(dir)), hex.EncodeToString(sum[:]); got != want {
		t.Errorf("backup folder = %s, want the full digest %s", got, want)
	}
	entries, err := os.ReadDir(BackupDir(dir))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if want := BackupName("Client.as", stamp); strings.Join(names, ",") != want {
		t.Errorf("the backup folder holds %q, want only %s", names, want)
	}
	filepath.Walk(os.Getenv("XDG_DATA_HOME"), func(p string, fi os.FileInfo, err error) error {
		if err == nil && fi.Mode().IsRegular() {
			if b, _ := os.ReadFile(p); strings.Contains(string(b), physical) {
				t.Errorf("%s names the charts folder in plain text", p)
			}
		}
		return nil
	})
}

// The backup path the operator is told is absolute; inside the launcher's
// Docker contract it is the host's path to the same file.
func TestBackupDisplayPath(t *testing.T) {
	charts := stateSandbox(t)
	t.Cleanup(OverrideContainerProbe(func() bool { return true }))
	if got, want := ChartBackupDisplay(charts, "Client.as"), filepath.Join(BackupDir(charts), "Client.as"); got != want || !filepath.IsAbs(got) {
		t.Errorf("display = %q, want %q", got, want)
	}
	t.Setenv("SEXTILE_BACKUP_HOST_PATH", "/data/op/.local/share/sextile/backup")
	if got := ChartBackupDisplay(charts, "Client.as"); got != filepath.Join(BackupDir(charts), "Client.as") {
		t.Errorf("the host path was shown outside the launcher's contract: %q", got)
	}
	t.Setenv("SEXTILE_LAUNCH", "docker sextile:test")
	t.Setenv("SEXTILE_CHARTS_HOST_PATH", "/data/op/Clients")
	want := filepath.Join("/data/op/.local/share/sextile/backup", folderHash("/data/op/Clients"), "Client.as")
	if got := ChartBackupDisplay("/charts", "Client.as"); got != want {
		t.Errorf("Docker display = %q, want %q", got, want)
	}
}

// The launcher's host path names the charts folder only inside Docker, where
// the folder is /charts. A native or hand-run launch with a forged
// SEXTILE_LAUNCH and SEXTILE_CHARTS_HOST_PATH keeps its own physical identity,
// so folder B can never pass for folder A.
func TestForgedLauncherEnvDoesNotLendAnotherFoldersIdentity(t *testing.T) {
	stateSandbox(t)
	a, b := t.TempDir(), t.TempDir()
	own := FolderID(b)
	t.Cleanup(OverrideContainerProbe(func() bool { return false }))
	for _, launch := range []string{"no-docker x", "1", "docker sextile:test"} {
		t.Setenv("SEXTILE_LAUNCH", launch)
		t.Setenv("SEXTILE_CHARTS_HOST_PATH", a)
		t.Setenv("SEXTILE_BACKUP_HOST_PATH", "/elsewhere/backup")
		if got := FolderID(b); got != own {
			t.Errorf("SEXTILE_LAUNCH=%q: FolderID(B) = %s, want B's own %s", launch, got, own)
		}
		if got := ChartBackupDisplay(b, "Client.as"); got != filepath.Join(BackupDir(b), "Client.as") {
			t.Errorf("SEXTILE_LAUNCH=%q: display = %q, want the real path", launch, got)
		}
	}
}

// /charts is only the launcher's mount inside its container. A native run
// with --charts-dir /charts and a hand-set "docker ..." launch and host path
// keeps the native identity of /charts; inside a container the host path is
// used, as the launcher's Docker run needs.
func TestForgedDockerEnvAtChartsOutsideAContainer(t *testing.T) {
	stateSandbox(t)
	t.Setenv("SEXTILE_LAUNCH", "docker sextile:test")
	t.Setenv("SEXTILE_CHARTS_HOST_PATH", "/client/A")
	t.Setenv("SEXTILE_BACKUP_HOST_PATH", "/client/backup")
	native := folderHash("/charts")
	if _, err := os.Stat("/charts"); err == nil {
		t.Skip("this host has a real /charts; its physical path would differ")
	}

	t.Cleanup(OverrideContainerProbe(func() bool { return false }))
	if got := FolderID("/charts"); got != native {
		t.Errorf("outside a container FolderID(/charts) = %s, want the native %s (not /client/A's %s)", got, native, folderHash("/client/A"))
	}
	if got := ChartBackupDisplay("/charts", "Client.as"); got != filepath.Join(BackupDir("/charts"), "Client.as") {
		t.Errorf("outside a container the display used the host path: %q", got)
	}

	OverrideContainerProbe(func() bool { return true })
	if got, want := FolderID("/charts"), folderHash("/client/A"); got != want {
		t.Errorf("inside the container FolderID(/charts) = %s, want the host path's %s", got, want)
	}
	if got, want := ChartBackupDisplay("/charts", "Client.as"), filepath.Join("/client/backup", folderHash("/client/A"), "Client.as"); got != want {
		t.Errorf("inside the container display = %q, want %q", got, want)
	}
}
