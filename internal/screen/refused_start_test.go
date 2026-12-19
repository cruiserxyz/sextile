package screen

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/internal/testenv"
)

// A start whose Astrolog cannot be used closes the screen, whichever of its
// reads failed, and says the first failure and how to mend it; the session it
// held is as it was.
func TestAStartWithoutAstrologClosesTheScreenAndSaysWhy(t *testing.T) {
	broken := errors.New("exit status 1\nand more")
	for _, c := range []struct {
		name, says string
		msg        tea.Msg
	}{
		{"not found", "Astrolog was not found.", probedMsg{err: broken}},
		{"its planet files", "Astrolog's files for the planets could not be checked.", ephemerisMsg{err: broken}},
		{"its atlas", "atlas.as, Astrolog's city list, could not be read.", atlasMsg{err: broken}},
		{"its bodies", "Astrolog's list of bodies could not be read.", objectsMsg{err: broken}},
		{"its aspects", "Astrolog's list of aspects could not be read.", aspectsMsg{err: broken}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := sessionSandbox(t)
			m := New(offline(Options{Session: open(t)}))
			before := folder(t, dir)
			next, cmd := m.Update(c.msg)
			if m = next.(Model); !m.isQuitting() || cmd == nil || m.st.Start() != state.Refused {
				t.Fatalf("the screen stays: quitting %v, start %v", m.isQuitting(), m.st.Start())
			}
			next, _ = m.Update(atlasMsg{err: errors.New("later")})
			m = untilQuit(t, next.(Model), cmd)
			said := m.Refused()
			if !strings.HasPrefix(said, "Sextile can't start: "+c.says+"\nTo fix it, either\n") || !strings.HasSuffix(said, "\nThen start Sextile again.") {
				t.Errorf("said\n%s\nwant it to begin with %q", said, c.says)
			}
			if err := m.WriteErr(); err != nil {
				t.Errorf("the session's write: %v", err)
			}
			if after := folder(t, dir); after != before {
				t.Errorf("the session changed:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
	if got := New(offline(Options{})).Refused(); got != "" {
		t.Errorf("a start that was made says %q", got)
	}
}

// What a stand-in for Astrolog does wrong is said in one plain sentence, with
// Astrolog's own first line under it when it wrote one.
func TestARefusedStartSaysWhatAstrologDid(t *testing.T) {
	for _, c := range []struct{ name, script, says string }{
		{"it fails without a word", "#!/bin/sh\nexit 1\n", "Astrolog stopped with an error.\nTo fix it"},
		{"it fails with a word", "#!/bin/sh\necho 'no such: file: here' >&2\nexit 1\n", "Astrolog stopped with an error.\nAstrolog says “no such: file: here”.\nTo fix it"},
		{"it dies", "#!/bin/sh\nkill -SEGV $$\n", "Astrolog stopped with an error.\nTo fix it"},
		{"it is no program", "\x7fELF", "Astrolog could not be started (exec format error).\nTo fix it"},
		{"it answers nothing", "#!/bin/sh\nexit 0\n", "Astrolog's files for the planets could not be checked.\nTo fix it"},
		{"it never answers", "#!/bin/sh\nexec sleep 20\n", "Astrolog gave no answer within 1 seconds.\nTo fix it"},
	} {
		t.Run(c.name, func(t *testing.T) {
			sessionSandbox(t)
			dir := testenv.Dir(t)
			if err := os.WriteFile(filepath.Join(dir, "astrolog"), []byte(c.script), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", dir+":/usr/bin:/bin")
			err := question.AskAtStart(time.Second).Ephemeris()
			if err == nil {
				t.Fatal("the stand-in answered")
			}
			next, _ := New(offline(Options{})).Update(ephemerisMsg{err: err})
			said := next.(Model).Refused()
			if !strings.HasPrefix(said, cannotStart+c.says) {
				t.Errorf("said\n%s\nwant it to begin with %q (the error: %v)", said, c.says, err)
			}
			plainRefusal(t, said)
		})
	}
}

// No line of any refused start holds a chain of causes ("x: y: z"), whatever
// the error under it says of the calls it came through.
func TestNoRefusedStartPrintsAChainOfCauses(t *testing.T) {
	denied := &fs.PathError{Op: "open", Path: "/srv/anna/.local", Err: syscall.EACCES}
	causes := []error{
		errors.New("plain"),
		denied,
		fmt.Errorf("store: folder: %w", denied),
		fmt.Errorf("astrolog: availability: object registry: astrolog exec: %w", &exec.ExitError{}),
		fmt.Errorf("the folders lie inside each other: %v", "the sessions folder is inside the charts folder"),
		fmt.Errorf("astrolog: canceled: %w", context.Canceled),
	}
	said := []string{}
	for _, err := range causes {
		said = append(said, SettingsRefusal(err), SessionRefusal(err), ChartsFolderRefusal("open", err), ChartsFolderRefusal("", err))
		for kind := store.OpenPlace; kind <= store.OpenGone; kind++ {
			said = append(said, SessionRefusal(&store.OpenError{Kind: kind, Folder: "/srv/anna/s_scratch", Err: err}),
				SessionRefusal(&store.OpenError{Kind: kind, Folder: "/srv/anna/s_scratch", Err: &store.LockError{Kind: store.LockOpen, Path: "/srv/anna/s_scratch.lock", Err: err}}))
		}
		for _, msg := range []tea.Msg{probedMsg{err: err}, ephemerisMsg{err: err}, atlasMsg{err: err}, objectsMsg{err: err}, aspectsMsg{err: err}} {
			next, _ := New(offline(Options{})).Update(msg)
			said = append(said, next.(Model).Refused())
		}
	}
	for _, s := range said {
		plainRefusal(t, s)
	}
	if got := SessionRefusal(&store.OpenError{Kind: store.OpenPlace, Folder: "/s", Err: fmt.Errorf("store: folder: %w", denied)}); !strings.Contains(got, "The session in /s cannot be used: permission denied (/srv/anna/.local).") {
		t.Errorf("the cause is lost:\n%s", got)
	}
}

// plainRefusal says every line of a refused start is plain: after its opening
// words at most one colon joins two clauses, and no word of the code is in it.
// What Astrolog itself says is its own.
func plainRefusal(t *testing.T, said string) {
	t.Helper()
	if !strings.HasPrefix(said, cannotStart) {
		t.Errorf("a refused start opens with %q", said)
	}
	for _, line := range strings.Split(strings.TrimPrefix(said, cannotStart), "\n") {
		if strings.HasPrefix(line, "Astrolog says “") {
			continue
		}
		if strings.Count(line, ": ") > 1 {
			t.Errorf("a chain of causes: %q", line)
		}
		for _, code := range []string{"exit status", "astrolog:", "store:", "exec:", "registry", "binary", "REFERENCE, "} {
			if strings.Contains(line, code) {
				t.Errorf("%q says %q", line, code)
			}
		}
	}
}
