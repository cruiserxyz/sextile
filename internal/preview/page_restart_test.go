package preview

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// pageHost runs the served page's own script in node against base, with a
// stand-in for the image and the location: each change it makes is a line,
// "src <path>", "blank" or "reload".
const pageHost = `
const base = process.argv[2];
const script = require('fs').readFileSync(process.argv[3], 'utf8');
const say = (s) => process.stdout.write(s + '\n');
const chart = {
  set src(v) { say('src ' + v); },
  removeAttribute() { say('blank'); },
};
globalThis.document = { querySelector: () => chart };
globalThis.location = { reload() { say('reload'); process.exit(0); } };
const realFetch = globalThis.fetch;
globalThis.fetch = (path, opts) => realFetch(base + path, opts);
new Function(script)();
`

// A tab left open across a restart of Sextile at the same address follows
// the new run: it blanks the old run's picture, keeps asking, and loads the
// page again once the new run answers, so the new run's picture is shown
// only through the new run's own page.
func TestATabLeftOpenAcrossARestartLoadsTheNewRunsPage(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node on PATH")
	}
	resetPreview(t)
	t.Setenv(previewModeEnv, modeServe)

	// the first run serves its picture, and its page is open
	previewMu.Lock()
	previewImage, previewPNG, previewVersion = []byte("<svg/>"), false, 1
	previewMu.Unlock()
	// after the restart another run answers at the same address, with its
	// own token
	var restarted atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !restarted.Load() {
			servePreview(w, r)
			return
		}
		switch r.URL.Path {
		case "/version":
			_, _ = w.Write([]byte("0123456789abcdef-1"))
		case "/":
			_, _ = w.Write([]byte("the new run's page"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	page := new(strings.Builder)
	_, _ = bufioCopy(page, resp)
	start, end := strings.Index(page.String(), "<script>"), strings.Index(page.String(), "</script>")
	if start < 0 || end < start {
		t.Fatalf("no script in the page:\n%s", page)
	}
	dir := t.TempDir()
	host, script := filepath.Join(dir, "host.js"), filepath.Join(dir, "page.js")
	if err := os.WriteFile(host, []byte(pageHost), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(script, []byte(page.String()[start+len("<script>"):end]), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, host, srv.URL, script)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); _ = cmd.Wait() }()
	lines := make(chan string)
	go func() {
		sc := bufio.NewScanner(out)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	next := func(want string) {
		t.Helper()
		for {
			select {
			case l, ok := <-lines:
				if !ok {
					t.Fatalf("the page ended before %q", want)
				}
				if strings.HasPrefix(l, want) {
					return
				}
			case <-ctx.Done():
				t.Fatalf("the page never did %q", want)
			}
		}
	}
	next("src /chart.svg?v=" + runToken + "-1")

	// Sextile restarts at the same address: a new run, its first picture
	restarted.Store(true)
	next("blank")
	next("reload")
}

// bufioCopy reads a response's body into b and closes it.
func bufioCopy(b *strings.Builder, r *http.Response) (int64, error) {
	defer r.Body.Close()
	sc := bufio.NewScanner(r.Body)
	sc.Buffer(make([]byte, 1<<16), 1<<20)
	var n int64
	for sc.Scan() {
		n += int64(len(sc.Text()) + 1)
		b.WriteString(sc.Text() + "\n")
	}
	return n, sc.Err()
}
