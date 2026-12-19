// Package store is the state plane of the system.
// Passive storage only. Perimeter packages (ingest, ui) read and write here;
// active packages never touch it.
package store

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	preferencesFile = "preferences.yaml"
	sessionsDirName = "sessions"
)

// PreferencesPath returns the user-editable preferences file path.
// XDG-standard: $XDG_CONFIG_HOME/sextile/preferences.yaml
// Fallback:     $HOME/.config/sextile/preferences.yaml
func PreferencesPath() string {
	return filepath.Join(configHome(), "sextile", preferencesFile)
}

// dataHome is the XDG data base: $XDG_DATA_HOME, else $HOME/.local/share. A
// relative $XDG_DATA_HOME is unset, as the XDG rules say: it would put the
// folder wherever the program was started.
func dataHome() string {
	if base := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(base) {
		return base
	}
	return filepath.Join(os.Getenv("HOME"), ".local", "share")
}

// configHome is the XDG config base: $XDG_CONFIG_HOME, else $HOME/.config.
func configHome() string {
	if base := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(base) {
		return base
	}
	return filepath.Join(os.Getenv("HOME"), ".config")
}

// sessionsHostPath is the host side of SessionsDir, passed by the launcher as
// SEXTILE_SESSIONS_HOST_PATH. It is only shown, never written to.
func sessionsHostPath(chartsDir string) (string, bool) {
	if _, ok := chartsHostPath(chartsDir); !ok {
		return "", false
	}
	return launcherHostPath(chartsDir, "SEXTILE_SESSIONS_HOST_PATH")
}

// BackupBase is the folder that holds every charts folder's backups:
// $XDG_DATA_HOME/sextile/backup (fallback $HOME/.local/share/sextile/backup).
func BackupBase() string {
	return filepath.Join(dataHome(), "sextile", chartBackupSub)
}

// dockerChartsDir is where the launcher mounts the charts folder in Docker.
const dockerChartsDir = "/charts"

// launcherHostPath returns the value of name when, and only when, this copy
// runs in the launcher's Docker container: SEXTILE_LAUNCH starts with
// "docker ", the charts folder is exactly /charts, the mount the launcher
// makes, and the process is inside a container (inContainer), so a native run
// handed --charts-dir /charts and a hand-set launch value cannot qualify. Then, and only then, the app cannot see the host path itself. Any
// other launch -- native, hand-run, or a hand-set SEXTILE_LAUNCH on another
// folder -- ignores the variable and uses the folder's own physical path, so a
// forged value cannot make one folder pass for another.
func launcherHostPath(chartsDir, name string) (string, bool) {
	if !strings.HasPrefix(os.Getenv("SEXTILE_LAUNCH"), "docker ") || filepath.Clean(chartsDir) != dockerChartsDir || !inContainer() {
		return "", false
	}
	v := os.Getenv(name)
	if v == "" || !filepath.IsAbs(v) {
		return "", false
	}
	return filepath.Clean(v), true
}

// chartsHostPath is the launcher's `pwd -P` of the charts folder on the host,
// passed as SEXTILE_CHARTS_HOST_PATH (inside Docker the folder is /charts).
func chartsHostPath(chartsDir string) (string, bool) {
	return launcherHostPath(chartsDir, "SEXTILE_CHARTS_HOST_PATH")
}

// backupHostPath is the host side of BackupBase, passed by the launcher as
// SEXTILE_BACKUP_HOST_PATH. It is only shown, never written to.
func backupHostPath(chartsDir string) (string, bool) {
	if _, ok := chartsHostPath(chartsDir); !ok {
		return "", false
	}
	return launcherHostPath(chartsDir, "SEXTILE_BACKUP_HOST_PATH")
}

func splitKV(line string) (string, string, bool) {
	idx := strings.Index(line, ":")
	if idx < 0 {
		return "", "", false
	}
	key := strings.TrimSpace(line[:idx])
	val := unquoteScalar(strings.TrimSpace(line[idx+1:]))
	return key, val, true
}

// unquoteScalar reverses yamlEscape: a double-quoted scalar is decoded with
// strconv.Unquote (so embedded \" and \\ restore to " and \), a single-quoted
// scalar has its matched quotes stripped, and a bare scalar is returned as-is.
// The earlier naive strings.Trim(val, `"'`) corrupted any value carrying an
// escaped quote or backslash; this matches yamlEscape, which quotes via
// strconv.Quote.
func unquoteScalar(v string) string {
	if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
		if uq, err := strconv.Unquote(v); err == nil {
			return uq
		}
	}
	if len(v) >= 2 && v[0] == '\'' && v[len(v)-1] == '\'' {
		return v[1 : len(v)-1]
	}
	return v
}

// topLevelKey reports the key of a line that opens a top-level block: it
// starts in column zero, is neither blank nor a comment, and carries a colon.
//
// The key is returned unTRIMMED on purpose: the readers start a block only on
// the exact prefix, so `location :` is no `location:` block.
func topLevelKey(line string) (string, bool) {
	line = strings.TrimRight(line, "\r\n")
	if line == "" || line[0] == ' ' || line[0] == '\t' || line[0] == '#' {
		return "", false
	}
	idx := strings.Index(line, ":")
	if idx < 0 {
		return "", false
	}
	return line[:idx], true
}

// yamlEscape wraps a value in double-quotes when it contains a colon, leading
// whitespace, or other YAML-significant characters; otherwise returns it bare.
// Sextile's stored values are city names + IANA tz strings — the colon test
// catches "America/New_York" → no, "12:34" → yes. Conservative.
//
// A control character forces quoting too, and a NEWLINE is the reason. These
// readers are line-based, so a value carrying one would be written as two
// physical lines and read back truncated at the first — a chart label of
// "Alice\nBob" becomes "Alice", silently, in a file about a client. Quoting
// sends it through strconv.Quote, which unquoteScalar reverses exactly.
func yamlEscape(v string) string {
	if v == "" {
		return `""`
	}
	if strings.ContainsAny(v, ":#\"'") || strings.HasPrefix(v, " ") || strings.HasSuffix(v, " ") {
		return strconv.Quote(v)
	}
	if strings.ContainsFunc(v, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return strconv.Quote(v)
	}
	return v
}
