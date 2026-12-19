package screen

import (
	_ "embed"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/cruiserxyz/sextile/internal/store"
)

// The Status panel's two Details tabs, copied from the old screen (play
// c4607bad internal/ui/credits.go and session_panel.go): Credits, close to
// lazygit's Status, and Session, which names the session and the charts
// folder's position. Both only read: nothing here writes a file.

// wordmarkText is the lettering, shown exactly as it is. The file is supplied
// by hand; while it holds only whitespace the tab shows the plain name.
//
//go:embed wordmark.txt
var wordmarkText string

// wordmarkMaxRows and wordmarkMaxCols are the room the lettering has where
// Details opens below a panel.
const (
	wordmarkMaxRows = 8
	wordmarkMaxCols = 60
)

// repoURL is the one address of Sextile's repository the tab's links start
// from.
const repoURL = "https://github.com/cruiserxyz/sextile"

// supportURL is the address of the Support Sextile line. While it is empty the
// line is absent.
const supportURL = ""

// wordmarkRows are the lettering's rows with the blank rows around it cut off,
// or nil while the file is empty.
func wordmarkRows(text string) []string {
	rows := strings.Split(strings.TrimRight(strings.ReplaceAll(text, "\r\n", "\n"), " \t\r\n"), "\n")
	for len(rows) > 0 && strings.TrimSpace(rows[0]) == "" {
		rows = rows[1:]
	}
	if len(rows) == 0 {
		return nil
	}
	return rows
}

// copyrightLine is the Credits tab's line, `Copyright <year> <name>`, from the
// LICENSE's copyright line (`Copyright (c) <year> <name>`).
func copyrightLine(license string) string {
	return strings.TrimSpace(strings.Replace(license, "Copyright (c) ", "Copyright ", 1))
}

// exactRelease is a release version: digits, dot, digits, dot, digits, and
// nothing after.
var exactRelease = regexp.MustCompile(`^v?(\d+\.\d+\.\d+)$`)

// releaseRef is the git ref the pages of this build live at: the release tag
// when the version is exactly a release, else main. A build between releases
// ("v0.1.3-15-g1b28d0f") and one without git ("local") have no tag of their own.
func releaseRef(version string) (ref string, release bool) {
	if m := exactRelease.FindStringSubmatch(strings.TrimSpace(version)); m != nil {
		return "v" + m[1], true
	}
	return "main", false
}

// referencePage is the address of the reference page for this build.
func referencePage(version string) string {
	ref, _ := releaseRef(version)
	return repoURL + "/blob/" + ref + "/docs/REFERENCE.md"
}

// creditLinks are the tab's link lines, each a label and one address.
func creditLinks(version, support string) []string {
	ref, release := releaseRef(version)
	blob := repoURL + "/blob/" + ref
	notes := repoURL + "/releases"
	if release {
		notes = repoURL + "/releases/tag/" + ref
	}
	links := []string{
		"Keybindings: " + referencePage(version) + "#keys",
		"First steps: " + blob + "/README.md#your-first-chart",
		"Reference: " + referencePage(version),
		"Tell us: " + repoURL + "/issues",
		"Release notes: " + notes,
	}
	if support != "" {
		links = append(links, "Support Sextile: "+support)
	}
	return links
}

// creditsText is the Credits tab: the lettering (the plain name while the file
// is empty), the copyright line, the credits and the links.
func (m Model) creditsText() string {
	var b []string
	if rows := wordmarkRows(wordmarkText); rows != nil {
		b = append(b, rows...)
	} else {
		b = append(b, "Sextile")
	}
	b = append(b, "")
	if c := copyrightLine(m.opt.Config.Copyright); c != "" {
		b = append(b, c, "")
	}
	title := "Sextile"
	if m.opt.Config.Version != "" {
		title += " " + m.opt.Config.Version
	}
	b = append(b, title,
		"  The calculations are Astrolog 8.00's, by Walter D. Pullen,",
		"  with the Swiss Ephemeris by Astrodienst AG.",
		"  The screen follows lazygit, by Jesse Duffield.",
		"  Built with Bubble Tea, by Charm.",
		"  Sextile is MIT licensed. Astrolog keeps its own licence.",
		"")
	b = append(b, creditLinks(m.opt.Config.Version, supportURL)...)
	return strings.Join(b, "\n")
}

// sessionsFolder is the folder that holds the sessions, as the operator knows it.
func sessionsFolder() string {
	return cleanControls(homeShort(filepath.Dir(store.SessionFolderDisplay(store.ChartsDir(), store.ScratchIdentity))))
}

// shown is a path as the screen shows it: home as `~`, control bytes gone.
func shown(path string) string { return cleanControls(homeShort(path)) }

// positionWords is the folder's position as the Log words it.
func (m Model) positionWords() string {
	r := m.sessionPos
	switch {
	case r.Fault != "":
		return "Sextile writes nothing in it. " + store.PositionFileName() + " " + r.Fault + "."
	case r.Effective == store.PositionProtected:
		if r.ReadonlyEnv {
			return "Sextile writes nothing in it. This run is read-only."
		}
		return "Sextile writes nothing in it."
	case r.Effective == store.PositionAllow:
		return "Sextile writes without asking. It is set by hand in " + store.PositionFileName() + "."
	}
	return "Sextile asks before each write."
}

// sessionDetails is the text of the Status panel's Session tab.
func (m Model) sessionDetails() string {
	b := append([]string{"Sessions in " + sessionsFolder()}, m.sessionLines()...)
	b = append(b, m.asideLines()...)
	if len(m.restore.said) > 0 {
		b = append(b, "", "When the session came back:")
		for _, l := range m.restore.said {
			b = append(b, "  "+cleanControls(l))
		}
	}
	b = append(b, "", "Charts folder: "+shown(store.ChartsDir()), "  "+m.positionWords())
	return strings.Join(b, "\n")
}

// refreshSessionPos reads the charts folder's position while the Status
// panel's Details is on screen, so a frame draws without touching the disk.
func (m Model) refreshSessionPos() Model {
	if m.focused() != PanelStatus || !m.detailsShown() {
		return m
	}
	m.sessionPos = store.ReadPosition(store.ChartsDir())
	m.sessionsListed, _ = store.ListSessions()
	return m
}

// sessionLines are the sessions as the list shows them, the open one first
// and marked, then the others as the list orders them; a list not read yet
// names the open one alone.
func (m Model) sessionLines() []string {
	open := ""
	if h := m.opt.Session; h != nil {
		open = h.Identity()
	}
	b := []string{"  ● " + cleanControls(m.sessionName()) + " (this window)"}
	for _, in := range m.sessionsListed {
		if in.Identity == open {
			continue
		}
		name := in.Name
		switch {
		case in.Unreadable:
			name = in.Identity + ", could not be read"
		case name == "" && in.Identity == store.ScratchIdentity:
			name = scratchName
		case name == "":
			name = "unnamed session"
		}
		b = append(b, "    "+cleanControls(name))
	}
	return b
}

// asideLines name the charts this session keeps set aside, each by its title
// and its file, so two of one name are told apart; none, no lines.
func (m Model) asideLines() []string {
	h := m.opt.Session
	if h == nil {
		return nil
	}
	aside := h.Session().Aside
	if len(aside) == 0 {
		return nil
	}
	b := []string{"", "Charts set aside, not shown:"}
	for _, a := range aside {
		line := "  " + cleanControls(a.Chart.Name)
		if f := a.Chart.Source.File; f != "" {
			if c, ok := h.CopyByFile(f); ok {
				f = c.OriginFile
			}
			line += " (" + cleanControls(f) + ")"
		}
		b = append(b, line)
	}
	return b
}
