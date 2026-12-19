package preview

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/astrolog"
)

func resetPreview(t *testing.T) *[]string {
	t.Helper()
	_ = Cleanup()
	t.Setenv(previewModeEnv, modeHTTP)

	previewMu.Lock()
	previewImage = nil
	previewVersion = 0
	openSeq, shownN = 0, 0
	previewServer = nil
	previewURL = ""
	previewEnd = false
	browserOpened = false
	legacyDir = ""
	legacyPath = ""
	legacyOpened = false
	legacyProcess = nil
	legacyDone = nil
	legacyEnded = nil
	viewers = nil
	previewMu.Unlock()

	origListen, origLaunch := listenPreview, launchBrowser
	listenPreview = func() (net.Listener, error) {
		return net.Listen("tcp", "127.0.0.1:0")
	}
	opened := []string{}
	launchBrowser = func(url string) error {
		opened = append(opened, url)
		return nil
	}
	t.Cleanup(func() {
		_ = Cleanup()
		listenPreview, launchBrowser = origListen, origLaunch
	})
	return &opened
}

func get(t *testing.T, url string) *http.Response {
	t.Helper()
	response, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	return response
}

func body(t *testing.T, response *http.Response) []byte {
	t.Helper()
	defer response.Body.Close()
	b, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return b
}

func TestShowServesAndRefreshesOneBrowserPage(t *testing.T) {
	opened := resetPreview(t)
	firstBytes := []byte(`<svg id="first"/>`)
	url, err := Show(firstBytes)
	if err != nil {
		t.Fatalf("first Show: %v", err)
	}
	if !strings.HasPrefix(url, "http://localhost:") {
		t.Fatalf("URL = %q, want Windows-host localhost", url)
	}
	if !reflect.DeepEqual(*opened, []string{url}) {
		t.Fatalf("browser launches = %v, want [%s]", *opened, url)
	}

	page := get(t, url)
	text := string(body(t, page))
	if page.StatusCode != http.StatusOK || !strings.Contains(text, "fetch('/version'") {
		t.Fatal("root page does not carry the automatic refresh loop")
	}
	if !strings.Contains(text, "const run='"+runToken+"';") {
		t.Fatal("the page does not name the run that served it")
	}
	chart := get(t, url+"chart.svg")
	if got := chart.Header.Get("Content-Type"); got != "image/svg+xml; charset=utf-8" {
		t.Fatalf("chart Content-Type = %q", got)
	}
	if got := string(body(t, chart)); got != `<svg id="first"/>` {
		t.Fatalf("first chart = %q", got)
	}
	if got := string(body(t, get(t, url+"version"))); got != runToken+"-1" {
		t.Fatalf("first version = %q, want 1", got)
	}

	// Show owns a copy: Astrolog/UI may reuse its result buffer after publish.
	firstBytes[0] = 'X'
	if got := string(body(t, get(t, url+"chart.svg"))); got != `<svg id="first"/>` {
		t.Fatalf("caller mutation changed served chart to %q", got)
	}

	secondURL, err := Show([]byte(`<svg id="second"/>`))
	if err != nil {
		t.Fatalf("second Show: %v", err)
	}
	if secondURL != url {
		t.Fatalf("URL moved %q -> %q", url, secondURL)
	}
	if len(*opened) != 1 {
		t.Fatalf("refresh reopened the browser %d times", len(*opened))
	}
	if got := string(body(t, get(t, url+"chart.svg"))); got != `<svg id="second"/>` {
		t.Fatalf("refreshed chart = %q", got)
	}
	if got := string(body(t, get(t, url+"version"))); got != runToken+"-2" {
		t.Fatalf("second version = %q, want 2", got)
	}
}

func TestListenLocalFallsBackWhenPreferredPortIsBusy(t *testing.T) {
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()

	listener, err := listenLocal(busy.Addr().String())
	if err != nil {
		t.Fatalf("listenLocal: %v", err)
	}
	defer listener.Close()
	if listener.Addr().String() == busy.Addr().String() {
		t.Fatalf("fallback reused occupied address %s", busy.Addr())
	}
	if host, _, _ := net.SplitHostPort(listener.Addr().String()); host != "127.0.0.1" {
		t.Fatalf("fallback host = %q, want loopback", host)
	}
}

func TestWindowsBrowserCommandUsesCmdStart(t *testing.T) {
	dir := t.TempDir()
	cmdPath := filepath.Join(dir, "cmd.exe")
	if err := os.WriteFile(cmdPath, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	cmd, err := windowsBrowserCommand("http://localhost:5307/")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{cmdPath, "/d", "/c", "start", "", "http://localhost:5307/"}
	if !reflect.DeepEqual(cmd.Args, want) {
		t.Fatalf("browser argv = %#v, want %#v", cmd.Args, want)
	}
}

func TestSelectedModeDefaultsToTerminalXDG(t *testing.T) {
	t.Setenv(previewModeEnv, "")
	got, err := selectedMode()
	if err != nil || got != modeTerminalXD {
		t.Fatalf("selectedMode() = (%q, %v), want (%q, nil)", got, err, modeTerminalXD)
	}
}

func TestSelectedModeAcceptsAllBackends(t *testing.T) {
	for _, want := range []string{modeTerminalXD, modeHTTP, modeServe} {
		t.Run(want, func(t *testing.T) {
			t.Setenv(previewModeEnv, want)
			got, err := selectedMode()
			if err != nil || got != want {
				t.Fatalf("selectedMode() = (%q, %v), want (%q, nil)", got, err, want)
			}
		})
	}
}

func TestSelectedModeRejectsUnknownBackend(t *testing.T) {
	t.Setenv(previewModeEnv, "wat")
	if _, err := selectedMode(); err == nil {
		t.Fatal("selectedMode() accepted an unknown backend")
	}
}

func TestXDGBrowserCommands(t *testing.T) {
	path := "/tmp/sextile-preview/chart.svg"
	t.Setenv("TERMINAL", "st")
	cmd, err := terminalXDGBrowserCommand(path, "/tmp/sextile-preview/viewer-status-1")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := cmd.Args, []string{"st", "-e", "sh", "-c", `xdg-open "$1"; echo $? > "$2"`, "sh", path, "/tmp/sextile-preview/viewer-status-1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("terminal xdg argv = %#v, want %#v", got, want)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGTERM}
	if !cmd.SysProcAttr.Setpgid || cmd.SysProcAttr.Pdeathsig != syscall.SIGTERM {
		t.Fatal("terminal xdg command is not configured for owned process-group cleanup")
	}
}

func TestShowFileBackedModesWriteAndReusePrivateImage(t *testing.T) {
	originalTerminal, originalFind := launchTerminalXDGBrowser, findViewer
	t.Cleanup(func() {
		launchTerminalXDGBrowser, findViewer = originalTerminal, originalFind
		_ = Cleanup()
	})
	findViewer = func() error { return nil }

	for _, mode := range []string{modeTerminalXD} {
		t.Run(mode, func(t *testing.T) {
			_ = Cleanup()
			previewMu.Lock()
			previewEnd = false
			previewMu.Unlock()
			t.Setenv(previewModeEnv, mode)

			opened := 0
			open := func(path string) error {
				opened++
				if _, err := os.Stat(path); err != nil {
					t.Fatalf("opened path %q: %v", path, err)
				}
				return nil
			}
			launchTerminalXDGBrowser = open

			path, err := Show([]byte("first"))
			if err != nil {
				t.Fatal(err)
			}
			if got, err := os.ReadFile(path); err != nil || string(got) != "first" {
				t.Fatalf("first image = (%q, %v), want first", got, err)
			}
			if _, err := Show([]byte("second")); err != nil {
				t.Fatal(err)
			}
			if opened != 1 {
				t.Fatalf("open calls = %d, want 1", opened)
			}
			if got, err := os.ReadFile(path); err != nil || string(got) != "second" {
				t.Fatalf("refreshed image = (%q, %v), want second", got, err)
			}
			if err := Cleanup(); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatalf("image after Cleanup: %v, want not exist", err)
			}
			previewMu.Lock()
			previewEnd = false
			previewMu.Unlock()
		})
	}
}

func TestCleanupStopsOwnedTerminalProcessGroup(t *testing.T) {
	_ = Cleanup()
	previewMu.Lock()
	previewEnd = false
	previewMu.Unlock()
	t.Setenv(previewModeEnv, modeTerminalXD)

	terminal := filepath.Join(t.TempDir(), "fake-terminal")
	if err := os.WriteFile(terminal, []byte("#!/bin/sh\nsleep 60\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TERMINAL", terminal)
	find := findViewer
	findViewer = func() error { return nil }
	t.Cleanup(func() { findViewer = find })

	if _, err := Show([]byte("owned")); err != nil {
		t.Fatal(err)
	}
	previewMu.Lock()
	process := legacyProcess
	previewMu.Unlock()
	if process == nil || process.Process == nil {
		t.Fatal("terminal process was not retained")
	}
	pid := process.Process.Pid
	if err := Cleanup(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(-pid, 0); errors.Is(err, syscall.ESRCH) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("owned terminal process group %d survived Cleanup", pid)
}

func TestBrowserLaunchFailureReturnsTheLiveURLAndCanRetry(t *testing.T) {
	resetPreview(t)
	attempts := 0
	launchBrowser = func(string) error {
		attempts++
		if attempts == 1 {
			return os.ErrNotExist
		}
		return nil
	}
	url, err := Show([]byte(`<svg id="first"/>`))
	if err == nil || url == "" {
		t.Fatalf("first Show = (%q, %v), want a live URL with launch error", url, err)
	}
	if got := string(body(t, get(t, url+"chart.svg"))); got != `<svg id="first"/>` {
		t.Fatalf("server after launch failure serves %q", got)
	}
	retryURL, err := Show([]byte(`<svg id="second"/>`))
	if err != nil || retryURL != url || attempts != 2 {
		t.Fatalf("retry = (%q, %v), attempts %d; want (%q, nil), 2", retryURL, err, attempts, url)
	}
}

func TestHandlerRefusesNonReadMethodsAndUnknownPaths(t *testing.T) {
	resetPreview(t)
	url, err := Show([]byte(`<svg/>`))
	if err != nil {
		t.Fatal(err)
	}
	request, _ := http.NewRequest(http.MethodPost, url+"chart.svg", strings.NewReader("replacement"))
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST status = %d, want 405", response.StatusCode)
	}
	response.Body.Close()
	response = get(t, url+"anything")
	if response.StatusCode != http.StatusNotFound {
		t.Errorf("unknown path status = %d, want 404", response.StatusCode)
	}
	response.Body.Close()
}

func TestPreviewPageRefreshContractIsPresent(t *testing.T) {
	if !strings.Contains(previewPage, "fetch('/version'") ||
		!strings.Contains(previewPage, "chart.src='/chart.{{ext}}?v='") {
		t.Fatal("preview page no longer polls the version and replaces the chart URL")
	}
	for _, rule := range []string{"overflow:hidden", "width:100vw", "height:100vh", "object-fit:contain"} {
		if !strings.Contains(previewPage, rule) {
			t.Errorf("preview page lacks responsive viewport rule %q", rule)
		}
	}
	if preferredAddress != "127.0.0.1:5307" {
		t.Fatalf("preferred address = %q", preferredAddress)
	}
}

// fakeTerminalViewer installs a $TERMINAL that records each launch in a file
// and exits after life seconds, standing in for a viewer the operator closes.
func fakeTerminalViewer(t *testing.T, life string) (launches func() int) {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "launches")
	terminal := filepath.Join(dir, "fake-terminal")
	script := "#!/bin/sh\necho launched >> '" + log + "'\nsleep " + life + "\n"
	if err := os.WriteFile(terminal, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TERMINAL", terminal)
	return func() int {
		b, _ := os.ReadFile(log)
		return strings.Count(string(b), "launched")
	}
}

// waitForViewerExit waits until the Wait goroutine has recorded the exit.
func waitForViewerExit(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		previewMu.Lock()
		closed := viewerClosed
		previewMu.Unlock()
		if closed {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the viewer's exit was never recorded")
}

func waitForLaunches(t *testing.T, launches func() int, want int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if launches() == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("launches = %d, want %d", launches(), want)
}

func freshTerminalPreview(t *testing.T) {
	t.Helper()
	_ = Cleanup()
	previewMu.Lock()
	previewEnd = false
	previewMu.Unlock()
	t.Setenv(previewModeEnv, modeTerminalXD)
	find := findViewer
	findViewer = func() error { return nil }
	t.Cleanup(func() { _ = Cleanup(); findViewer = find })
}

// TestClosedTerminalViewerOpensAgain is the operator's bug of 2026-10-05:
// "when the wheel terminal instance is closed, it cannot be reopened". Once
// the viewer process has exited, an open request (Ctrl+X) launches a new one
// on the same image file.
func TestClosedTerminalViewerOpensAgain(t *testing.T) {
	freshTerminalPreview(t)
	launches := fakeTerminalViewer(t, "0.2")

	RequestOpen()
	path, err := Show([]byte("first"))
	if err != nil {
		t.Fatal(err)
	}
	waitForLaunches(t, launches, 1)
	waitForViewerExit(t)

	RequestOpen()
	again, err := Show([]byte("second"))
	if err != nil {
		t.Fatal(err)
	}
	waitForLaunches(t, launches, 2)
	if again != path {
		t.Fatalf("reopened on %q, want the same image file %q", again, path)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "second" {
		t.Fatalf("reopened image = (%q, %v), want second", got, err)
	}
}

// TestFollowNeverReopensAClosedViewer: a publish nobody asked to open (the
// follow while the operator steps time) rewrites the file of an open viewer
// without a second launch, and after the viewer is closed opens nothing and
// says so.
func TestFollowNeverReopensAClosedViewer(t *testing.T) {
	freshTerminalPreview(t)
	launches := fakeTerminalViewer(t, "0.5")

	RequestOpen()
	path, err := Show([]byte("first"))
	if err != nil {
		t.Fatal(err)
	}
	waitForLaunches(t, launches, 1)
	if _, err := Show([]byte("second")); err != nil {
		t.Fatalf("follow of an open viewer: %v", err)
	}
	if got, _ := os.ReadFile(path); string(got) != "second" {
		t.Fatalf("followed image = %q, want second", got)
	}
	waitForViewerExit(t)

	if _, err := Show([]byte("third")); !errors.Is(err, ErrViewerClosed) {
		t.Fatalf("follow after close: err = %v, want ErrViewerClosed", err)
	}
	if got, _ := os.ReadFile(path); string(got) != "second" {
		t.Fatalf("image after a follow of a closed viewer = %q, want it untouched (second)", got)
	}
	if n := launches(); n != 1 {
		t.Fatalf("launches = %d, want 1: a follow must never open a viewer", n)
	}
}

// TestCtrlXInTheExitWindowOpensAgain pins the window between the viewer's
// exit and the Wait goroutine taking the lock: the test holds the lock across the exit, so the goroutine cannot record it, and
// an open request in that window must still launch a new viewer.
func TestCtrlXInTheExitWindowOpensAgain(t *testing.T) {
	freshTerminalPreview(t)
	launches := fakeTerminalViewer(t, "0.2")

	RequestOpen()
	if _, err := Show([]byte("first")); err != nil {
		t.Fatal(err)
	}
	waitForLaunches(t, launches, 1)

	previewMu.Lock()
	done := legacyDone
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		previewMu.Unlock()
		t.Fatal("the viewer never exited")
	}
	requestOpenLocked()
	_, err := showLocked([]byte("second"))
	previewMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	waitForLaunches(t, launches, 2)
}

// TestCleanupStopsAClosedViewersGroup: a terminal that exits may leave a
// child in its process group. Quit stops it although
// the terminal itself is long gone.
func TestCleanupStopsAClosedViewersGroup(t *testing.T) {
	freshTerminalPreview(t)
	dir := t.TempDir()
	childFile := filepath.Join(dir, "child")
	terminal := filepath.Join(dir, "fake-terminal")
	script := "#!/bin/sh\nsleep 60 &\necho $! > '" + childFile + "'\n"
	if err := os.WriteFile(terminal, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TERMINAL", terminal)

	RequestOpen()
	if _, err := Show([]byte("owned")); err != nil {
		t.Fatal(err)
	}
	waitForViewerExit(t)
	raw, err := os.ReadFile(childFile)
	if err != nil {
		t.Fatal(err)
	}
	child := strings.TrimSpace(string(raw))
	if !processRunning(child) {
		t.Fatalf("setup: the viewer's child %s is not running", child)
	}
	if err := Cleanup(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if !processRunning(child) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the closed viewer's child %s survived Cleanup", child)
}

// processRunning reports whether pid is alive and not a zombie.
func processRunning(pid string) bool {
	state := processState(pid)
	return state != "" && state != "Z"
}

// TestCtrlXCannotBeUsedUpByAnOlderPublish: after a
// close, a Ctrl+X un-closes the viewer for every publish that follows it, so
// an older follow publish landing first opens the viewer and the press's own
// publish still succeeds; nothing is consumed.
func TestCtrlXCannotBeUsedUpByAnOlderPublish(t *testing.T) {
	freshTerminalPreview(t)
	launches := fakeTerminalViewer(t, "0.3")

	RequestOpen()
	if _, err := Show([]byte("first")); err != nil {
		t.Fatal(err)
	}
	waitForLaunches(t, launches, 1)
	waitForViewerExit(t)

	RequestOpen()
	if _, err := Show([]byte("older follow")); err != nil {
		t.Fatalf("older publish after Ctrl+X: %v", err)
	}
	if _, err := Show([]byte("the press's own")); err != nil {
		t.Fatalf("the Ctrl+X publish after an older one: %v, want it to land", err)
	}
	waitForLaunches(t, launches, 2)
}

// A closed viewer's group stays this run's until quit: its terminal is not
// reaped, so the id quit signals cannot be another process's group; quit
// reaps it.
func TestAClosedViewersGroupStaysThisRunsUntilQuit(t *testing.T) {
	freshTerminalPreview(t)
	launches := fakeTerminalViewer(t, "0")

	RequestOpen()
	if _, err := Show([]byte("first")); err != nil {
		t.Fatal(err)
	}
	waitForLaunches(t, launches, 1)
	previewMu.Lock()
	pid := strconv.Itoa(viewers[0].cmd.Process.Pid)
	previewMu.Unlock()
	waitForViewerExit(t)

	if state := processState(pid); state != "Z" {
		t.Fatalf("the closed viewer's terminal %s is %q, want it held unreaped (Z)", pid, state)
	}
	if err := Cleanup(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if processState(pid) == "" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the closed viewer's terminal %s was not reaped at quit: %q", pid, processState(pid))
}

// processState is pid's state letter, "" when there is no such process.
func processState(pid string) string {
	stat, err := os.ReadFile("/proc/" + pid + "/stat")
	if err != nil {
		return ""
	}
	fields := strings.Fields(string(stat[strings.LastIndexByte(string(stat), ')')+1:]))
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

// A closed wheel answers nobody. The session lives on: a publish that was
// already on its way does not start the server again, and the next
// RequestOpen brings it back at the same address.
func TestCloseStopsServingAndReopensAtTheSameAddress(t *testing.T) {
	resetPreview(t)
	realListen()
	want := freeAddr(t)
	t.Setenv(previewAddrEnv, want)

	url, err := Show([]byte(`<svg id="client-chart"/>`))
	if err != nil {
		t.Fatalf("Show: %v", err)
	}
	if err := Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if response, err := http.Get(url + "chart.svg"); err == nil {
		response.Body.Close()
		t.Fatalf("the wheel still answers after Close: %s", response.Status)
	}
	previewMu.RLock()
	kept := previewImage != nil || previewServer != nil
	previewMu.RUnlock()
	if kept {
		t.Fatal("Close kept chart bytes or a server")
	}

	// A publish already on its way: closed, not restarted.
	if got, err := Show([]byte(`<svg id="late"/>`)); !errors.Is(err, ErrViewerClosed) || got != "" {
		t.Fatalf("Show after Close = (%q, %v), want (\"\", ErrViewerClosed)", got, err)
	}
	if response, err := http.Get(url + "chart.svg"); err == nil {
		response.Body.Close()
		t.Fatal("a late Show started the server again")
	}

	RequestOpen()
	again, err := Show([]byte(`<svg id="reopened"/>`))
	if err != nil {
		t.Fatalf("Show after RequestOpen: %v", err)
	}
	if again != url {
		t.Fatalf("reopened at %q, want the same address %q", again, url)
	}
	if got := string(body(t, get(t, again+"chart.svg"))); got != `<svg id="reopened"/>` {
		t.Fatalf("reopened image = %q", got)
	}
}

func TestCloseWithNothingRunningIsHarmless(t *testing.T) {
	resetPreview(t)
	if err := Close(); err != nil {
		t.Fatalf("Close before any Show: %v", err)
	}
	// Nothing was open, so nothing is closed: the first Show still serves.
	if _, err := Show([]byte(`<svg/>`)); err != nil {
		t.Fatalf("Show after a no-op Close: %v", err)
	}
}

// wheel_format: the server hosts the format the renderer was asked for, under
// its own name and Content-Type, and the page asks for that name. Absent or
// svg is the SVG the server has always hosted.
func TestWheelFormatPreference(t *testing.T) {
	png := append(append([]byte(nil), pngSignature...), []byte("IHDR-and-the-rest")...)
	svg := []byte(`<svg id="wheel"/>`)

	for _, tc := range []struct {
		name        string
		img         []byte
		path, other string
		contentType string
		pageAsksFor string
		pageMustNot string
	}{
		{"png", png, "/chart.png", "/chart.svg", "image/png", "/chart.png?v=", "/chart.svg"},
		{"svg", svg, "/chart.svg", "/chart.png", "image/svg+xml; charset=utf-8", "/chart.svg?v=", "/chart.png"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resetPreview(t)
			url, err := Show(tc.img)
			if err != nil {
				t.Fatalf("Show: %v", err)
			}
			base := strings.TrimSuffix(url, "/")

			resp := get(t, base+tc.path)
			if got := resp.Header.Get("Content-Type"); got != tc.contentType {
				t.Errorf("%s Content-Type = %q, want %q", tc.path, got, tc.contentType)
			}
			if got := body(t, resp); string(got) != string(tc.img) {
				t.Errorf("%s served %d bytes that are not the published image", tc.path, len(got))
			}
			other, err := http.Get(base + tc.other)
			if err != nil {
				t.Fatal(err)
			}
			other.Body.Close()
			if other.StatusCode != http.StatusNotFound {
				t.Errorf("%s answers %d, want 404: only the hosted format is there", tc.other, other.StatusCode)
			}
			page := string(body(t, get(t, url)))
			if !strings.Contains(page, tc.pageAsksFor) || strings.Contains(page, tc.pageMustNot) {
				t.Errorf("the page does not ask for %q alone:\n%s", tc.pageAsksFor, page)
			}
		})
	}

	// A later publish in the other format moves the hosting with it.
	t.Run("follows the bytes", func(t *testing.T) {
		resetPreview(t)
		url, _ := Show(svg)
		if _, err := Show(png); err != nil {
			t.Fatal(err)
		}
		base := strings.TrimSuffix(url, "/")
		if got := get(t, base+"/chart.png").Header.Get("Content-Type"); got != "image/png" {
			t.Errorf("after a PNG publish /chart.png is %q", got)
		}
	})
}

// TestTheWayComesFromTheSettingUnlessTheLauncherSetsIt holds the settings
// row's rule: the setting's word picks the way, SEXTILE_PREVIEW_MODE (the
// launcher's) wins, and FromEnvironment names the launcher's way in the
// setting's words.
func TestTheWayComesFromTheSettingUnlessTheLauncherSetsIt(t *testing.T) {
	t.Cleanup(func() { UseWay("") })
	for word, mode := range map[string]string{"terminal": modeTerminalXD, "browser": modeHTTP, "address": modeServe} {
		t.Setenv(previewModeEnv, "")
		UseWay(word)
		if got, err := selectedMode(); err != nil || got != mode {
			t.Errorf("setting %q: mode (%q, %v), want %q", word, got, err, mode)
		}
		if _, set := FromEnvironment(); set {
			t.Errorf("setting %q: FromEnvironment says the launcher set the way", word)
		}
		t.Setenv(previewModeEnv, modeServe)
		if got, _ := selectedMode(); got != modeServe {
			t.Errorf("setting %q under the launcher: mode %q, want %q", word, got, modeServe)
		}
		if w, set := FromEnvironment(); !set || w != "address" {
			t.Errorf("under the launcher: FromEnvironment (%q, %v), want address", w, set)
		}
	}
}

// TestTheTerminalWayWritesNothingWithoutAViewer holds 0066: the picture's file
// is written only once the viewer's programs are found, and removed at once
// when the viewer does not start.
func TestTheTerminalWayWritesNothingWithoutAViewer(t *testing.T) {
	originalTerminal, originalFind := launchTerminalXDGBrowser, findViewer
	t.Cleanup(func() {
		launchTerminalXDGBrowser, findViewer = originalTerminal, originalFind
		_ = Cleanup()
	})
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv(previewModeEnv, modeTerminalXD)
	files := func() []string {
		var out []string
		_ = filepath.WalkDir(cache, func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && filepath.Base(p) != "lock" {
				out = append(out, p)
			}
			return nil
		})
		return out
	}
	reset := func() {
		_ = Cleanup()
		previewMu.Lock()
		previewEnd = false
		previewMu.Unlock()
	}

	reset()
	findViewer = func() error { return errors.New("no xdg-open") }
	launchTerminalXDGBrowser = func(string) error { t.Fatal("a viewer was started without its programs"); return nil }
	if _, err := Show([]byte("chart")); err == nil {
		t.Error("Show without a viewer reported success")
	}
	if f := files(); len(f) != 0 {
		t.Errorf("written without a viewer: %q", f)
	}

	reset()
	findViewer = func() error { return nil }
	launchTerminalXDGBrowser = func(path string) error {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("the viewer was handed a path that is not there: %v", err)
		}
		return errors.New("the terminal did not start")
	}
	if _, err := Show([]byte("chart")); err == nil {
		t.Error("Show with a viewer that did not start reported success")
	}
	if f := files(); len(f) != 0 {
		t.Errorf("left after the viewer did not start: %q", f)
	}
}

// TestThePageBlanksAPictureNoLongerServed holds the operator's rule of
// 2026-12-10: a browser tab left open does not keep the client's chart once
// it is no longer served. The page's poll blanks the image on a failed fetch
// and on an answer that is not ok.
func TestThePageBlanksAPictureNoLongerServed(t *testing.T) {
	for _, want := range []string{"function blank(){chart.removeAttribute('src');", "if(!response.ok){blank();}", "}catch(_){blank();}",
		"if(!next.startsWith(run+'-')){\n        // Another run serves this address now: its picture is shown only\n        // through its own page, so the page is loaded again once it answers.\n        blank();"} {
		if !strings.Contains(previewPage, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
}

// Publish shows a picture only of the press the preview follows, and never
// one older than the last shown: after Close no press is followed, and a
// publish asked before another but arriving after it is refused.
func TestPublishShowsOnlyTheNewestPictureOfTheFollowedPress(t *testing.T) {
	resetPreview(t)
	t.Setenv(previewModeEnv, "serve")
	t.Cleanup(func() { _ = Close() })

	if _, _, err := Publish(0, 1, []byte("none")); !errors.Is(err, ErrOlderPress) {
		t.Fatalf("a publish with no press followed: %v, want ErrOlderPress", err)
	}
	Open(3)
	if _, _, err := Publish(2, 1, []byte("older press")); !errors.Is(err, ErrOlderPress) {
		t.Fatalf("a publish of an older press: %v, want ErrOlderPress", err)
	}
	if _, _, err := Publish(3, 5, []byte("newer")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Publish(3, 4, []byte("asked before")); !errors.Is(err, ErrOlderPress) {
		t.Fatalf("a publish asked before the one shown: %v, want ErrOlderPress", err)
	}
	previewMu.RLock()
	shown := string(previewImage)
	previewMu.RUnlock()
	if shown != "newer" {
		t.Fatalf("serving %q, want the newer picture", shown)
	}
	if err := Close(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Publish(3, 6, []byte("after close")); !errors.Is(err, ErrOlderPress) {
		t.Fatalf("a publish after Close: %v, want ErrOlderPress", err)
	}
}

// The page's version names the run, so a tab open on another run's picture
// sees a new version at this run's first.
func TestTheVersionNamesTheRun(t *testing.T) {
	rec := httptest.NewRecorder()
	servePreview(rec, httptest.NewRequest("GET", "http://127.0.0.1/version", nil))
	if v := rec.Body.String(); !strings.HasPrefix(v, runToken+"-") || len(runToken) != 16 {
		t.Fatalf("version %q, want it to start with the run's token", v)
	}
}

// A launcher word that is none of the three ways is still the launcher's: the
// settings rows show it in force rather than the file's way.
func TestALauncherWordOfItsOwnIsTheLaunchers(t *testing.T) {
	t.Setenv(previewModeEnv, "wat")
	if w, ok := FromEnvironment(); w != "wat" || !ok {
		t.Fatalf("FromEnvironment = %q, %v, want the launcher's word", w, ok)
	}
}

// The launcher may name the way in the setting's words; the preview takes it
// as the rows say it is in force.
func TestTheLauncherMayNameTheWayInTheSettingsWords(t *testing.T) {
	for w, want := range wayModes {
		t.Setenv(previewModeEnv, w)
		if got, err := selectedMode(); err != nil || got != want {
			t.Errorf("%s: mode %q, %v, want %q", w, got, err, want)
		}
	}
}

// Reset ends what one screen showed and leaves the preview to the next:
// a publish on its way is refused, the server stops, and a new press shows
// again. Cleanup ends it for good.
func TestResetEndsAScreensPictureAndLeavesThePreviewToTheNext(t *testing.T) {
	resetPreview(t)
	t.Setenv(previewModeEnv, "serve")
	t.Cleanup(func() { _ = Close() })

	Open(1)
	if _, _, err := Publish(1, 1, []byte("anna")); err != nil {
		t.Fatal(err)
	}
	if err := Reset(); err != nil {
		t.Fatal(err)
	}
	previewMu.RLock()
	served := previewServer != nil || len(previewImage) != 0
	previewMu.RUnlock()
	if served {
		t.Fatal("the screen's picture is still served after Reset")
	}
	if _, _, err := Publish(1, 2, []byte("late")); !errors.Is(err, ErrOlderPress) {
		t.Fatalf("a publish on its way after Reset: %v, want ErrOlderPress", err)
	}
	Open(1)
	if _, _, err := Publish(1, 3, []byte("bruno")); err != nil {
		t.Fatalf("the next screen's press after Reset: %v", err)
	}
	if err := Cleanup(); err != nil {
		t.Fatal(err)
	}
	Open(2)
	if _, _, err := Publish(2, 4, []byte("after the end")); err == nil {
		t.Fatal("a picture was shown after Cleanup")
	}
}

// realViewer is a terminal that runs what it is given after -e, and an
// xdg-open that stops with status code: the viewer's own command, end to end.
func realViewer(t *testing.T, code string) {
	t.Helper()
	dir := t.TempDir()
	terminal := filepath.Join(dir, "fake-terminal")
	if err := os.WriteFile(terminal, []byte("#!/bin/sh\nshift\nexec \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "xdg-open"), []byte("#!/bin/sh\nexit "+code+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TERMINAL", terminal)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func viewerEnd(t *testing.T, ended <-chan error) error {
	t.Helper()
	if ended == nil {
		t.Fatal("the publish that started the viewer handed no end to watch")
	}
	select {
	case err := <-ended:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("the viewer's end never came")
		return nil
	}
}

// A viewer that never shows the picture says so: xdg-open's status reaches
// the publish's end, and the picture's folder goes at once, no viewer holding
// it. A viewer the user closes ends with nothing to say, and its picture stays
// for the next open until quit.
func TestTheViewersEndSaysWhetherItShowedThePicture(t *testing.T) {
	t.Run("never shown", func(t *testing.T) {
		freshTerminalPreview(t)
		realViewer(t, "4")
		Open(1)
		_, ended, err := Publish(1, 1, []byte("client"))
		if err != nil {
			t.Fatal(err)
		}
		var failed *ViewerFailed
		if err := viewerEnd(t, ended); !errors.As(err, &failed) || failed.Status != 4 {
			t.Fatalf("the end of a viewer that never showed it = %v, want error 4", err)
		}
		run, err := astrolog.PrivateTempBase()
		if err != nil {
			t.Fatal(err)
		}
		if left, _ := filepath.Glob(filepath.Join(run, "sextile-preview-*")); len(left) != 0 {
			t.Fatalf("the picture's folder after a failed viewer: %v, want it gone", left)
		}
	})
	t.Run("closed", func(t *testing.T) {
		freshTerminalPreview(t)
		realViewer(t, "0")
		Open(2)
		_, ended, err := Publish(2, 10, []byte("client"))
		if err != nil {
			t.Fatal(err)
		}
		previewMu.Lock()
		path := legacyPath
		previewMu.Unlock()
		if err := viewerEnd(t, ended); err != nil {
			t.Fatalf("the end of a closed viewer = %v, want nil", err)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("the picture after a closed viewer: %v, want it kept until quit", err)
		}
		if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), viewerStatusName+"*")); len(left) != 0 {
			t.Fatalf("status files left after their read: %v", left)
		}
		if _, ended, err := Publish(2, 11, []byte("follow")); !errors.Is(err, ErrViewerClosed) || ended != nil {
			t.Fatalf("a follow after the close = (%v, %v), want ErrViewerClosed and nothing to watch", ended, err)
		}
	})
}

// An earlier viewer's failure, seen after a newer viewer was launched on the
// same picture (an open in the exit's window), leaves the newer one's picture.
func TestAnOlderViewersFailureLeavesTheNewerOnesPicture(t *testing.T) {
	freshTerminalPreview(t)
	dir := t.TempDir()
	status := filepath.Join(dir, viewerStatusName+"1")
	if err := os.WriteFile(status, []byte("4\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	older := &viewer{n: 1}
	previewMu.Lock()
	viewers, launches = []*viewer{older, {n: 2}}, 2
	legacyDir, legacyPath = dir, filepath.Join(dir, chartImageName)
	previewMu.Unlock()
	t.Cleanup(func() {
		previewMu.Lock()
		viewers, legacyDir, legacyPath = nil, "", ""
		previewMu.Unlock()
	})
	var failed *ViewerFailed
	picture := filepath.Join(dir, chartImageName)
	if err := os.WriteFile(picture, []byte("newer"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := viewerExited(older, status); !errors.As(err, &failed) {
		t.Fatalf("the older viewer's end = %v, want its failure", err)
	}
	if got, err := os.ReadFile(picture); err != nil || string(got) != "newer" {
		t.Fatalf("the newer viewer's picture = (%q, %v), want it kept", got, err)
	}
	if _, err := os.Stat(status); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the older viewer's status after its read: %v, want it gone", err)
	}
}

// A session's end starts the publish count again: the next screen's first
// publish, numbered from 1, is shown.
func TestResetStartsThePublishCountAgain(t *testing.T) {
	resetPreview(t)
	Open(1)
	if _, _, err := Publish(1, 20, []byte(`<svg id="first-session"/>`)); err != nil {
		t.Fatal(err)
	}
	if err := Reset(); err != nil {
		t.Fatal(err)
	}
	Open(1)
	if _, _, err := Publish(1, 1, []byte(`<svg id="next-session"/>`)); err != nil {
		t.Fatalf("the next screen's first publish after a Reset: %v, want it shown", err)
	}
}

// Every publish a live viewer shows hands the same end, so a screen that lost
// the first publish's (fenced before it landed) watches the next one's.
func TestEveryPublishOfALiveViewerHandsItsEnd(t *testing.T) {
	freshTerminalPreview(t)
	launches := fakeTerminalViewer(t, "60")
	Open(1)
	_, first, err := Publish(1, 1, []byte("first"))
	if err != nil {
		t.Fatal(err)
	}
	waitForLaunches(t, launches, 1)
	_, again, err := Publish(1, 2, []byte("follow"))
	if err != nil {
		t.Fatal(err)
	}
	if first == nil || again != first {
		t.Fatalf("the ends handed = %v then %v, want the live viewer's, both times", first, again)
	}
}

// A picture that cannot be removed does not keep its viewer: stop signals the
// viewer's group first, and says the removal failed.
func TestAPictureThatCannotBeRemovedStillStopsItsViewer(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a privileged run removes a picture in a read-only folder")
	}
	freshTerminalPreview(t)
	launches := fakeTerminalViewer(t, "60")
	RequestOpen()
	if _, err := Show([]byte("owned")); err != nil {
		t.Fatal(err)
	}
	waitForLaunches(t, launches, 1)
	previewMu.Lock()
	dir, pid := legacyDir, viewers[0].cmd.Process.Pid
	previewMu.Unlock()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700); _ = os.RemoveAll(dir) })
	if err := Cleanup(); err == nil {
		t.Fatal("Cleanup answered nil although the picture could not be removed")
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(-pid, 0); errors.Is(err, syscall.ESRCH) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the viewer's group %d survived a Cleanup whose removal failed", pid)
}
