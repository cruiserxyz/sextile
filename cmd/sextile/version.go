package main

import (
	"errors"
	"fmt"
	"io"
	"runtime/debug"

	"github.com/cruiserxyz/sextile/internal/question"
)

// version is set at build time with -ldflags "-X main.version=...".
var version string

// readBuildInfo is the toolchain's build record; a test swaps it.
var readBuildInfo = debug.ReadBuildInfo

// versionString is line 1 of --version's answer, after "sextile ": the -X
// value if non-empty; else the module version the toolchain recorded, unless
// it is "(devel)"; else "devel (<revision[:7]>)", the revision reading
// "<revision[:7]>+dirty" for a modified tree; else "devel".
func versionString(ldflag string, info *debug.BuildInfo, haveInfo bool) string {
	if ldflag != "" {
		return ldflag
	}
	if !haveInfo || info == nil {
		return "devel"
	}
	if v := info.Main.Version; v != "" && v != "(devel)" {
		return v
	}
	var rev string
	var dirty bool
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	if rev == "" {
		return "devel"
	}
	if len(rev) > 7 {
		rev = rev[:7]
	}
	if dirty {
		rev += "+dirty"
	}
	return "devel (" + rev + ")"
}

// runningVersion is the version this binary reports, as --version prints it.
func runningVersion() string {
	info, ok := readBuildInfo()
	return versionString(version, info, ok)
}

// astrologLine is line 2 of --version's answer. It only asks Astrolog for its
// version; the exit status of --version does not depend on the answer.
func astrologLine() string {
	v, path, err := question.AstrologVersion()
	switch {
	case err == nil:
		return fmt.Sprintf("astrolog %s (%s)", v, path)
	case errors.Is(err, question.ErrAstrologNotInstalled):
		return "astrolog: not found"
	default:
		return fmt.Sprintf("astrolog: %s did not report a version", path)
	}
}

// runVersion prints the two lines a bug report needs and returns the exit
// status, which is always 0.
func runVersion(w io.Writer) int {
	fmt.Fprintf(w, "sextile %s\n", runningVersion())
	fmt.Fprintln(w, astrologLine())
	return 0
}
