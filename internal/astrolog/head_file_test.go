package astrolog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// fileWords reads an Astrolog settings file back as the words it gives, by
// its own reading, not asFile's writing: the header line is left out, each
// line is split at spaces, and a word in double quotes is the text inside.
func fileWords(b []byte) ([]string, error) {
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	if len(lines) == 0 || lines[0] != "@AS800" {
		return nil, fmt.Errorf("the file does not start with its header: %.80q", b)
	}
	var words []string
	for _, l := range lines[1:] {
		for _, w := range strings.Fields(l) {
			if len(w) >= 2 && w[0] == '"' && w[len(w)-1] == '"' {
				w = w[1 : len(w)-1]
			}
			words = append(words, w)
		}
	}
	return words, nil
}

var headQuestion = []string{"-qa", "3", "14", "1990", "8:30", "0", "4E54", "52N22", "-v", "-a"}

// Every call starts -YQ 0, then -i and one file holding the rest of
// CallHead's words, read back by fileWords, named by the hash of its bytes.
func TestEveryCallLoadsTheHeadFromItsOwnFile(t *testing.T) {
	needAstrolog(t)
	_, command, err := spawn(context.Background(), newExempt("test: the head file", headQuestion...))
	if err != nil {
		t.Fatal(err)
	}
	name, err := HeadFileName()
	if err != nil {
		t.Fatal(err)
	}
	at := strings.Index(command, " -YQ 0 -i ")
	if at < 0 || strings.Contains(command[:at], " -") {
		t.Fatalf("the call ran %q, not -YQ 0 -i first", command)
	}
	if !regexp.MustCompile(`^sextile-[0-9a-f]{12}\.as$`).MatchString(name) {
		t.Errorf("the head file is named %q, not sextile- and 12 hex", name)
	}
	path, _, _ := strings.Cut(command[at+len(" -YQ 0 -i "):], " -qa ")
	if filepath.Base(path) != name {
		t.Fatalf("the call loaded %q, want a file named %s", path, name)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if words, err := fileWords(got); err != nil || !slices.Equal(words, CallHead()[2:]) {
		t.Errorf("the head file gives\n%q\nwant CallHead's words after -YQ 0\n%q", words, CallHead()[2:])
	}
	if sum := sha256.Sum256(got); "sextile-"+hex.EncodeToString(sum[:])[:12]+".as" != name {
		t.Errorf("the file %s is not named by the hash of its bytes", name)
	}
}

// What a call answers with the file is what it answers with CallHead inline,
// under a host astrolog.as that sets what the head resets: sidereal (`-s`)
// and an object every aspect must involve (`-RO 11`), whose reset is the
// head's last two words.
func TestTheHeadFileAnswersAsTheInlineHead(t *testing.T) {
	needAstrolog(t)
	ctx := withDataDir(context.Background(), linkedDataDir(t, "-s\n-RO 11"))
	viaFile, command, err := spawn(ctx, newExempt("test: the head file", headQuestion...))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(command, HeadFilePrefix) {
		t.Fatalf("the call did not load the file: %q", command)
	}
	run := func(argv []string) string {
		cmd := astrologCommand(ctx, nil, argv...)
		cmd.Dir = string(filepath.Separator)
		cmd.Env = ctx.Value(spawnEnvKey{}).([]string)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	head := CallHead()
	if inline := run(append(slices.Clone(head), headQuestion...)); viaFile != inline {
		t.Errorf("with the file:\n%s\ninline:\n%s", viaFile, inline)
	}
	if bare := run(headQuestion); bare == viaFile {
		t.Errorf("the host's -s and -RO change nothing without the head: the comparison proves nothing")
	}
	if !slices.Equal(head[len(head)-2:], []string{"-RO", "-1"}) {
		t.Fatalf("the head no longer ends -RO -1: %q", head[len(head)-2:])
	}
	if noRO := run(append(slices.Clone(head[:len(head)-2]), headQuestion...)); noRO == viaFile {
		t.Errorf("the host's -RO 11 changes nothing without the head's -RO -1: the comparison cannot see it lost")
	}
}

// A host astrolog.as that forbids -i (`-0i`) refuses the first call, which
// loaded the file; the call is run again with the head inline and answers,
// and every later call of that host carries it inline.
func TestAHostThatForbidsTheFileKeepsTheHeadInline(t *testing.T) {
	needAstrolog(t)
	ctx := withDataDir(context.Background(), linkedDataDir(t, "-0i"))
	if head := callHead(ctx); !slices.Contains(head, "-i") {
		t.Fatalf("before any call the head is %.120q, not the file: the refusal would not be met", head)
	}
	out, command, err := spawn(ctx, newExempt("test: the head under -0i", headQuestion...))
	if err != nil || !strings.Contains(out, "Sun") {
		t.Fatalf("under -0i the call answered %q, %v", out, err)
	}
	if strings.Contains(command, HeadFilePrefix) {
		t.Errorf("under -0i the call names the file: %q", command)
	}
	if head := callHead(ctx); slices.Contains(head, "-i") {
		t.Errorf("after the refusal the head is %.120q, not inline", head)
	}
	if head := callHead(context.Background()); !slices.Contains(head, "-i") {
		t.Errorf("another host's calls lost the file too: %.120q", head)
	}
}

// A call whose file was gone when Astrolog opened it is run once again
// through the door, and loads the file written again.
func TestACallWhoseHeadFileWentIsRunAgain(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "failed-once")
	_, argvLog := fakeBinary(t, t.TempDir(), `if [ ! -e '`+marker+`' ]; then : > '`+marker+`'; echo "Astrolog: File '$4' not found." >&2; exit 1; fi
[ -f "$4" ] || { echo "no head file at $4" >&2; exit 1; }
echo answered`)
	out, _, err := spawn(context.Background(), newExempt("test: a head file gone", "-Hc"))
	if err != nil || strings.TrimSpace(out) != "answered" {
		t.Fatalf("the call answered %q, %v", out, err)
	}
	runs := rawArgvRecords(t, argvLog)
	if len(runs) != 2 || runs[1][2] != "-i" {
		t.Fatalf("the call ran %d times: %q", len(runs), runs)
	}
	if head := callHead(context.Background()); !slices.Contains(head, "-i") {
		t.Errorf("a gone file kept the head inline: %.120q", head)
	}
}

// A file at the head's name that holds anything else, or is a link, is
// replaced before a call loads it; one removed is written again.
func TestTheHeadFileIsWrittenAgainWhenItIsNotTheHead(t *testing.T) {
	ctx := context.Background()
	head := callHead(ctx)
	if len(head) != 4 {
		t.Fatalf("the head is inline")
	}
	path := head[3]
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "other.as")
	if err := os.WriteFile(other, []byte("@AS800\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, spoil := range map[string]func() error{
		"removed":   func() error { return os.Remove(path) },
		"truncated": func() error { return os.WriteFile(path, []byte("@AS800\n"), 0o600) },
		"same size": func() error { return os.WriteFile(path, append([]byte("@AS801"), want[6:]...), 0o600) },
		"a link":    func() error { _ = os.Remove(path); return os.Symlink(other, path) },
		"a link to the head's bytes": func() error {
			if err := os.WriteFile(other, want, 0o600); err != nil {
				return err
			}
			_ = os.Remove(path)
			return os.Symlink(other, path)
		},
	} {
		if err := spoil(); err != nil {
			t.Fatal(err)
		}
		if again := callHead(ctx); !slices.Equal(again, head) {
			t.Fatalf("%s: the head is %.120q", name, again)
		}
		fi, err := os.Lstat(path)
		if err != nil || !fi.Mode().IsRegular() {
			t.Fatalf("%s: the file is not a regular file again: %v", name, err)
		}
		if got, _ := os.ReadFile(path); !slices.Equal(got, want) {
			t.Errorf("%s: the file holds %.80q", name, got)
		}
	}
}

// A head file whose path would leave Astrolog's 255-byte name buffer less
// than a -Yi folder's 80 bytes and a separator keeps the head inline, whole;
// a short one loads the file.
func TestATooLongPathKeepsTheHeadInline(t *testing.T) {
	for _, tc := range []struct {
		pathLen int
		file    bool
	}{{100, true}, {175, false}} {
		root := t.TempDir()
		// the file's path is the cache folder, "/sextile/tmp/run-N/" and
		// "sextile-<12 hex>.as": about 50 bytes
		deep := root + "/" + strings.Repeat("d", max(1, tc.pathLen-40-len(root)-1))
		if err := os.MkdirAll(deep, 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("XDG_CACHE_HOME", deep)
		head := callHead(context.Background())
		if tc.file {
			if len(head) != 4 || len(head[3]) > 120 {
				t.Errorf("a %d-byte path: the head is %.120q", len(head[len(head)-1]), head)
			}
			continue
		}
		if !slices.Equal(head, CallHead()) {
			t.Errorf("under a %d-byte cache folder the head is %.120q, not CallHead inline", len(deep), head)
		}
	}
}

// Only Astrolog's own lines count as a refusal or a missing file: a line that
// quotes the refusal inside another (a folder named so) does not keep the
// place inline.
func TestOnlyAstrologsOwnLinesRefuseTheFile(t *testing.T) {
	ctx := withDataDir(context.Background(), t.TempDir())
	path := "/x/" + headForbidden + "/sextile-0123456789ab.as"
	argv := []string{"-YQ", "0", "-i", path}
	if !headFailed(ctx, argv, errors.New("exit status 1"), []byte("Astrolog: File '"+path+"' not found.\n")) {
		t.Error("the file not found is not a head failure")
	}
	if head := callHead(ctx); !slices.Contains(head, "-i") {
		t.Errorf("a not-found line quoting the refusal kept the place inline: %.120q", head)
	}
	if headFailed(ctx, argv, errors.New("exit status 1"), []byte("note: "+headForbidden+"\n")) {
		t.Error("a line holding the refusal among other words counts as the refusal")
	}
	if !headFailed(ctx, argv, errors.New("exit status 1"), []byte("\n"+headForbidden+"\n")) {
		t.Error("the refusal on its own line is not a head failure")
	}
}

// Every call leaves Sextile's private cache folders under HOME, each its
// own user's alone: ".cache", ".cache/sextile" and ".cache/sextile/tmp"
// (the head file's run folder is in the last). The judge's decided lines for
// those three folders rest on this.
func TestACallLeavesThePrivateCacheFolders(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", "")
	if head := callHead(context.Background()); !slices.Contains(head, "-i") {
		t.Fatalf("the head is inline: %.120q", head)
	}
	for _, p := range []string{".cache", ".cache/sextile", ".cache/sextile/tmp"} {
		fi, err := os.Lstat(filepath.Join(home, p))
		if err != nil || !fi.IsDir() || fi.Mode().Perm() != 0o700 {
			t.Errorf("%s: %v, %v; want a folder, drwx------", p, fi, err)
		}
	}
}

// A call whose context panics while its place is read leaves the place's
// lock free: the next call, and a failed call's check, go on.
func TestAPanicReadingThePlaceLeavesTheLockFree(t *testing.T) {
	for name, call := range map[string]func(context.Context){
		"callHead": func(ctx context.Context) { callHead(ctx) },
		"headFailed": func(ctx context.Context) {
			headFailed(ctx, []string{"-YQ", "0", "-i", "/x/" + HeadFilePrefix + "0.as"}, errors.New("exit 1"), []byte(headForbidden))
		},
	} {
		func() {
			defer func() { _ = recover() }()
			call(panicky{context.Background()})
		}()
		done := make(chan struct{})
		go func() {
			callHead(context.Background())
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: after a panic reading the place, the next call waits on its lock", name)
		}
	}
}
