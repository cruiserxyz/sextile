// Package preview shows the wheel picture in one of three ways (decision
// 0066). It knows nothing about astrology: the screen hands it the picture's
// bytes from an ask, and Astrolog makes the picture.
//
// The terminal way writes a private file in the run's temp folder and runs
// xdg-open on it inside $TERMINAL. Quit stops the terminal's process group and
// removes the file; a program xdg-open hands the picture to outside that group
// (one started by the desktop) is the user's own, and is left as it is. The browser way serves the picture at a
// local address and opens the Windows browser through cmd.exe; the address
// way serves it and opens nothing.
package preview

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	_ "github.com/cruiserxyz/sextile/internal/env"
)

// preferredAddress is a variable only so a test can point it at a free port;
// production never reassigns it.
var preferredAddress = "127.0.0.1:5307"

const (
	modeTerminalXD = "terminal-xdg"
	modeHTTP       = "http"
	// modeServe is the http preview for a machine with no browser to launch
	// (the Docker image): it serves the wheel and never starts a browser.
	modeServe      = "serve"
	previewModeEnv = "SEXTILE_PREVIEW_MODE"
	// previewAddrEnv, when set, is the exact address the preview listens on.
	previewAddrEnv = "SEXTILE_PREVIEW_ADDR"
	chartImageName = "sextile-chart.png"
)

var (
	previewMu    sync.RWMutex
	previewImage []byte
	// previewPNG says previewImage is a PNG, which the server then hosts as
	// /chart.png; any other image is the SVG it hosts as /chart.svg. It follows
	// the bytes, not a setting read here: the bytes are what the renderer was
	// asked for (wheel_format), and what is served can never disagree with
	// them.
	previewPNG     bool
	previewVersion uint64
	previewServer  *http.Server
	previewURL     string
	previewEnd     bool
	browserOpened  bool
	legacyDir      string
	legacyPath     string
	legacyOpened   bool
	legacyProcess  *exec.Cmd
	viewerClosed   bool
	// legacyDone is closed the moment the owned viewer's terminal exits, so
	// Show sees an exit at once rather than when the watching goroutine gets
	// the lock.
	legacyDone chan struct{}
	// legacyEnded is the end of the viewer the last launch started, which
	// Publish hands to the screen once; nil when no launch is to be watched.
	legacyEnded chan error
	// viewers are every terminal viewer this run started, live or closed. A
	// closed one's terminal is not reaped until quit (or a session's end), so
	// its process id, which is its group's, cannot be given to anyone else:
	// stop signals only groups that are this run's own.
	viewers []*viewer
)

// viewer is one terminal viewer: its process, and release, closed by stop
// once its group was signalled, after which its terminal is reaped.
type viewer struct {
	cmd     *exec.Cmd
	release chan struct{}
	// n is the launch's number (launches when it started)
	n int
	// lost is a terminal whose exit could not be watched: it may have been
	// reaped, so its group id is not this run's to signal. It is set before
	// the watcher takes the lock, so a stop that runs first sees it.
	lost atomic.Bool
}

// viewerStatusName is the file a viewer's shell writes xdg-open's exit
// status to, beside the picture; each launch has its own (launches counts
// them), so an earlier viewer's status is never read as a later one's.
const viewerStatusName = "viewer-status-"

var launches int

// ViewerFailed is a viewer that ended without showing the picture: xdg-open
// stopped with a status other than 0. Its text is the Log's plain why.
type ViewerFailed struct{ Status int }

func (e *ViewerFailed) Error() string {
	return "the viewer stopped with error " + strconv.Itoa(e.Status)
}

// pngSignature opens every PNG file.
var pngSignature = []byte("\x89PNG\r\n\x1a\n")

// ErrSessionEnded is returned by Show after Cleanup. Once Sextile has quit, a
// late wheel publication must not bring the server or the client chart back.
var ErrSessionEnded = errors.New("preview: the session has ended. No image is served")

// ErrViewerClosed is returned by Show once the operator has closed the
// terminal viewer and has not asked (RequestOpen) to open it again: there is nothing left
// to refresh, and the caller stops following until RequestOpen.
var ErrViewerClosed = errors.New("preview: the wheel viewer was closed")

// listenPreview and launchBrowser are variables so tests can exercise Show
// without claiming a fixed machine port or opening a real browser.
var listenPreview = listenForPreview

// listenForPreview listens on exactly SEXTILE_PREVIEW_ADDR when it is set, and
// fails if that cannot be bound; unset, it keeps the loopback default and its
// fallback to a free loopback port.
func listenForPreview() (net.Listener, error) {
	if addr := os.Getenv(previewAddrEnv); addr != "" {
		return net.Listen("tcp", addr)
	}
	return listenLocal(preferredAddress)
}

var launchBrowser = func(url string) error {
	cmd, err := windowsBrowserCommand(url)
	if err != nil {
		return err
	}
	return cmd.Run()
}

// launchTerminalXDGBrowser starts the viewer on path; it runs under
// previewMu. Its end is watched: the terminal's exit is seen without reaping
// it (WNOWAIT), the status xdg-open left is read, and the end goes to
// legacyEnded.
var launchTerminalXDGBrowser = func(path string) error {
	launches++
	status := filepath.Join(filepath.Dir(path), viewerStatusName+strconv.Itoa(launches))
	cmd, err := terminalXDGBrowserCommand(path, status)
	if err != nil {
		return err
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGTERM}
	if err := cmd.Start(); err != nil {
		return err
	}
	v := &viewer{cmd: cmd, release: make(chan struct{}), n: launches}
	done, ended := make(chan struct{}), make(chan error, 1)
	legacyProcess, legacyDone, legacyEnded = cmd, done, ended
	viewers = append(viewers, v)
	go func() {
		v.lost.Store(!awaitExit(cmd.Process.Pid))
		close(done)
		ended <- viewerExited(v, status)
		close(ended)
		<-v.release
		_ = cmd.Wait()
	}()
	return nil
}

// awaitExit returns once process pid has exited, leaving it unreaped; false
// when the wait failed, and the process may be gone already.
func awaitExit(pid int) bool {
	var info unix.Siginfo
	for {
		err := unix.Waitid(unix.P_PID, pid, &info, unix.WEXITED|unix.WNOWAIT, nil)
		if !errors.Is(err, syscall.EINTR) {
			return err == nil
		}
	}
}

// viewerExited records that a terminal viewer this package launched has
// exited, and answers how it ended. xdg-open's status other than 0 is a
// viewer that never showed the picture: its folder goes at once, as after a
// launch that failed. Any other end is the operator closing it (operator,
// 2026-10-05: "when the wheel terminal instance is closed, it cannot be
// reopened"): the next Show launches a new one when asked (RequestOpen), and a
// follow refresh gets ErrViewerClosed. A process this package no longer owns
// (replaced, or stopped by Reset or Cleanup) changes nothing here.
func viewerExited(v *viewer, status string) error {
	previewMu.Lock()
	defer previewMu.Unlock()
	if !slices.Contains(viewers, v) {
		return nil
	}
	if legacyProcess == v.cmd {
		noteViewerExitLocked()
	}
	raw, err := os.ReadFile(status)
	_ = os.Remove(status) // read once; nothing reads it again
	if err != nil {
		return nil
	}
	code, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || code == 0 {
		return nil
	}
	// a viewer launched since (an open in the exit's window) keeps the
	// folder; one that cannot be removed is kept for stop to try again
	if v.n == launches && legacyDir != "" && filepath.Dir(status) == legacyDir {
		if os.RemoveAll(legacyDir) == nil {
			legacyDir, legacyPath = "", ""
		}
	}
	return &ViewerFailed{Status: code}
}

// noteViewerExitLocked applies a recorded exit of the owned viewer, if its
// Wait has returned. RequestOpen and Show call it first, so a Ctrl+X that
// lands between the exit and the Wait goroutine taking the lock still opens a
// new viewer.
func noteViewerExitLocked() {
	if legacyProcess == nil || legacyDone == nil {
		return
	}
	select {
	case <-legacyDone:
	default:
		return
	}
	legacyProcess = nil
	legacyDone = nil
	legacyEnded = nil
	legacyOpened = false
	viewerClosed = true
}

// terminalXDGBrowserCommand runs xdg-open on path in $TERMINAL, through a
// shell that writes xdg-open's exit status to status. Both paths reach the
// shell as arguments, never inside its script.
func terminalXDGBrowserCommand(path, status string) (*exec.Cmd, error) {
	term := os.Getenv("TERMINAL")
	if term == "" {
		return nil, fmt.Errorf("TERMINAL is not set (needed to host xdg-open)")
	}
	return exec.Command(term, "-e", "sh", "-c", `xdg-open "$1"; echo $? > "$2"`, "sh", path, status), nil
}

// findViewer says whether the terminal way's programs are there: $TERMINAL
// and xdg-open. The picture's file is written only once they are (0066).
var findViewer = func() error {
	term := os.Getenv("TERMINAL")
	if term == "" {
		return fmt.Errorf("TERMINAL is not set (needed to host xdg-open)")
	}
	for _, p := range []string{term, "xdg-open"} {
		if _, err := exec.LookPath(p); err != nil {
			return err
		}
	}
	return nil
}

// way is the setting's way to show the wheel ("terminal", "browser",
// "address"), set by UseWay; SEXTILE_PREVIEW_MODE, which the launcher sets,
// wins over it.
var way string

// wayModes are the setting's words for the three ways.
var wayModes = map[string]string{"terminal": modeTerminalXD, "browser": modeHTTP, "address": modeServe}

// UseWay sets the setting's way to show the wheel, read at each opening.
func UseWay(w string) {
	previewMu.Lock()
	defer previewMu.Unlock()
	way = w
}

// FromEnvironment is the way SEXTILE_PREVIEW_MODE sets, in the setting's
// words, and whether it sets one: the settings popup says the row's value
// comes from there.
func FromEnvironment() (string, bool) {
	mode := os.Getenv(previewModeEnv)
	for w, m := range wayModes {
		if m == mode {
			return w, true
		}
	}
	// a word that is none of the three is still the launcher's: the rows show
	// it, and the wheel says it cannot use it
	return mode, mode != ""
}

func selectedMode() (string, error) {
	mode := os.Getenv(previewModeEnv)
	if mode == "" {
		if m, ok := wayModes[way]; ok {
			return m, nil
		}
		return modeTerminalXD, nil
	}
	if m, ok := wayModes[mode]; ok {
		return m, nil // the launcher may name the way in the setting's words
	}
	switch mode {
	case modeTerminalXD, modeHTTP, modeServe:
		return mode, nil
	default:
		return "", fmt.Errorf("preview: %s=%q, want terminal-xdg, http or serve", previewModeEnv, mode)
	}
}

// RequestOpen is the operator asking to see the wheel (Ctrl+X). A viewer they
// closed is un-closed at once, so the next Show opens a new one; a live viewer
// is left as it is. A refresh that follows the wheel never asks, so a closed
// viewer stays closed until the operator opens it.
func RequestOpen() {
	previewMu.Lock()
	defer previewMu.Unlock()
	requestOpenLocked()
}

func requestOpenLocked() {
	noteViewerExitLocked()
	viewerClosed = false
}

// openSeq is the press the preview follows (Open), 0 for none; shownN the
// number of the last publish shown. A picture of another press, or one
// older than the last shown, is not shown.
var openSeq, shownN uint64

// runToken names this run on the page's version, so a browser tab left open
// on an earlier run's picture sees a new version.
var runToken = func() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}()

// ErrOlderPress is Publish's answer to a picture of a press the preview no
// longer follows: one on its way when the user pressed again.
var ErrOlderPress = errors.New("preview: a picture of an older press")

// Open is the user's press seq asking to see the wheel: it follows that press
// from now on, and a viewer the user closed is un-closed (RequestOpen).
func Open(seq uint64) {
	previewMu.Lock()
	defer previewMu.Unlock()
	openSeq = seq
	requestOpenLocked()
}

// Way is the way the wheel is shown in, in the setting's words: the
// launcher's (SEXTILE_PREVIEW_MODE), else the setting's (UseWay), else the
// terminal.
func Way() string {
	previewMu.Lock()
	defer previewMu.Unlock()
	if w, ok := FromEnvironment(); ok {
		return w
	}
	if _, ok := wayModes[way]; ok {
		return way
	}
	return "terminal"
}

// Publish shows img, the picture of press seq and publish n (rising with each
// publish asked), checked under the same lock that Close and Cleanup take: a
// picture of a press the preview does not follow, one older than the last
// shown, or one after the wheel was closed or the session ended, is never
// shown. It answers the address the picture is served at, "" for the
// terminal way, and for a picture a terminal viewer shows, that viewer's end,
// the same channel for every publish it shows: one value, nil when it was
// closed, a *ViewerFailed when it never showed the picture.
func Publish(seq, n uint64, img []byte) (string, <-chan error, error) {
	previewMu.Lock()
	defer previewMu.Unlock()
	if seq == 0 || seq != openSeq || n <= shownN {
		return "", nil, ErrOlderPress
	}
	shownN = n
	addr, err := showLocked(img)
	if mode, _ := selectedMode(); mode == modeTerminalXD {
		addr = ""
	}
	var ended <-chan error
	if mode, _ := selectedMode(); err == nil && mode == modeTerminalXD && legacyEnded != nil {
		ended = legacyEnded
	}
	return addr, ended, err
}

// Show publishes img at the session's stable browser URL. The first call
// starts the server and opens the Windows default browser; later calls update
// the in-memory image and return the same URL. The caller keeps ownership of
// img, so the bytes are copied before Show returns.
func Show(img []byte) (string, error) {
	previewMu.Lock()
	defer previewMu.Unlock()
	return showLocked(img)
}

func showLocked(img []byte) (string, error) {
	if previewEnd {
		return "", ErrSessionEnded
	}
	noteViewerExitLocked()
	if viewerClosed {
		return "", ErrViewerClosed
	}
	mode, err := selectedMode()
	if err != nil {
		return "", err
	}
	if mode != modeHTTP && mode != modeServe {
		return showTerminalLocked(img)
	}
	return showHTTPLocked(img, mode == modeServe)
}

func showHTTPLocked(img []byte, serveOnly bool) (string, error) {
	previewImage = append(previewImage[:0], img...)
	previewPNG = bytes.HasPrefix(img, pngSignature)
	previewVersion++

	if previewServer == nil {
		listener, err := listenPreview()
		if err != nil {
			return "", fmt.Errorf("preview: listen: %w", err)
		}
		port := listener.Addr().(*net.TCPAddr).Port
		previewURL = "http://localhost:" + strconv.Itoa(port) + "/"
		previewServer = &http.Server{Handler: http.HandlerFunc(servePreview)}
		server := previewServer
		go func() {
			_ = server.Serve(listener)
		}()
	}

	if serveOnly {
		return previewURL, nil
	}
	if !browserOpened {
		if err := launchBrowser(previewURL); err != nil {
			return previewURL, fmt.Errorf("preview: open Windows browser: %w", err)
		}
		browserOpened = true
	}
	return previewURL, nil
}

func showTerminalLocked(img []byte) (string, error) {
	if !legacyOpened {
		if err := findViewer(); err != nil {
			return "", fmt.Errorf("preview: no viewer: %w", err)
		}
	}
	if legacyPath == "" {
		base, err := astrolog.PrivateTempBase()
		if err != nil {
			return "", fmt.Errorf("preview: image directory: %w", err)
		}
		dir, err := os.MkdirTemp(base, "sextile-preview-")
		if err != nil {
			return "", fmt.Errorf("preview: image directory: %w", err)
		}
		legacyDir = dir
		legacyPath = filepath.Join(dir, chartImageName)
	}
	if err := writePreservingInode(legacyPath, img); err != nil {
		return legacyPath, fmt.Errorf("preview: write image: %w", err)
	}
	if !legacyOpened {
		if err := launchTerminalXDGBrowser(legacyPath); err != nil {
			// No viewer holds the picture: it does not stay on disk.
			_ = os.RemoveAll(legacyDir)
			legacyDir, legacyPath = "", ""
			return "", fmt.Errorf("preview: launch %s: %w", modeTerminalXD, err)
		}
		legacyOpened = true
	}
	return legacyPath, nil
}

// Close stops the HTTP server and drops the chart bytes, because the operator
// pressed Ctrl+X on a wheel that is already open. Unlike Cleanup the session
// goes on: a Show that was already on its way finds the viewer closed
// (ErrViewerClosed) instead of starting the server again, and the next
// RequestOpen lets Show start it on the same address. With no server running
// (the xdg backends, or nothing shown yet) it does nothing.
func Close() error {
	previewMu.Lock()
	openSeq = 0
	server := previewServer
	if server == nil {
		previewMu.Unlock()
		return nil
	}
	previewServer = nil
	previewImage = nil
	previewPNG = false
	previewURL = ""
	viewerClosed = true
	previewMu.Unlock()

	if err := server.Close(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("preview: close server: %w", err)
	}
	return nil
}

// Cleanup ends the preview for the program: what Reset does, and no picture
// is shown after it. Safe to call when the preview was never opened or has
// already been cleaned up.
func Cleanup() error { return stop(true) }

// Reset ends what a screen showed: the server stops, the terminal viewer and
// the picture's file go, and no press is followed, so a publish on its way
// shows nothing. The next screen may open the wheel again.
func Reset() error { return stop(false) }

// stop is Cleanup when end is set, else Reset.
func stop(end bool) error {
	previewMu.Lock()
	previewEnd = previewEnd || end
	// the next screen numbers its presses and publishes from the start
	openSeq, shownN = 0, 0
	server := previewServer
	previewServer = nil
	previewImage = nil
	previewPNG = false
	previewURL = ""
	dir := legacyDir
	legacyDir = ""
	legacyPath = ""
	legacyOpened = false
	stopped := viewers
	viewers = nil
	legacyProcess = nil
	legacyDone = nil
	legacyEnded = nil
	viewerClosed = false
	previewMu.Unlock()

	// every step runs whatever an earlier one answered: the viewers are
	// stopped first, so a picture that cannot be removed is at least no
	// longer shown; the run's end removes the run's folder, this one in it
	var stopErr error
	keep := func(err error) {
		if stopErr == nil {
			stopErr = err
		}
	}
	for _, v := range stopped {
		// a terminal not yet reaped holds its group id for this run; one whose
		// exit could not be watched may have been reaped, and is not signalled
		if !v.lost.Load() {
			if err := syscall.Kill(-v.cmd.Process.Pid, syscall.SIGTERM); err != nil && !errors.Is(err, syscall.ESRCH) {
				keep(fmt.Errorf("preview: stop terminal viewer: %w", err))
			}
		}
		close(v.release)
	}
	if server != nil {
		if err := server.Close(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			keep(fmt.Errorf("preview: close server: %w", err))
		}
	}
	if dir != "" {
		if err := os.RemoveAll(dir); err != nil {
			keep(fmt.Errorf("preview: remove image directory: %w", err))
		}
	}
	return stopErr
}

func writePreservingInode(dst string, data []byte) error {
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.WriteAt(data, 0); err != nil {
		return err
	}
	return f.Truncate(int64(len(data)))
}

func listenLocal(address string) (net.Listener, error) {
	listener, err := net.Listen("tcp", address)
	if err == nil {
		return listener, nil
	}
	return net.Listen("tcp", "127.0.0.1:0")
}

func windowsBrowserCommand(url string) (*exec.Cmd, error) {
	cmdExe, err := exec.LookPath("cmd.exe")
	if err != nil {
		return nil, fmt.Errorf("cmd.exe not found in WSL PATH: %w", err)
	}
	// start treats its first quoted argument as a window title, hence the empty
	// string before the URL.
	return exec.Command(cmdExe, "/d", "/c", "start", "", url), nil
}

// allowedHost reports whether a request's Host is exactly localhost,
// 127.0.0.1 or [::1], each optionally followed by :<digits>. Anything else is
// a foreign name (a DNS-rebinding page) or malformed, and an empty Host too.
func allowedHost(host string) bool {
	return allowedHostRe.MatchString(host)
}

var allowedHostRe = regexp.MustCompile(`^(?i:localhost|127\.0\.0\.1|\[::1\])(:[0-9]+)?$`)

func servePreview(w http.ResponseWriter, r *http.Request) {
	if !allowedHost(r.Host) {
		w.WriteHeader(http.StatusMisdirectedRequest)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	switch r.URL.Path {
	case "/":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src 'self'")
		previewMu.RLock()
		ext := chartExtension(previewPNG)
		previewMu.RUnlock()
		_, _ = w.Write([]byte(strings.NewReplacer("{{ext}}", ext, "{{run}}", runToken).Replace(previewPage)))
	case "/version":
		previewMu.RLock()
		version := previewVersion
		previewMu.RUnlock()
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		// The run's token goes with the number: a tab left open on another
		// run's picture never takes this run's first picture for its own.
		_, _ = fmt.Fprintf(w, "%s-%d", runToken, version)
	case "/chart.svg", "/chart.png":
		previewMu.RLock()
		img := append([]byte(nil), previewImage...)
		png := previewPNG
		previewMu.RUnlock()
		// Only the format being hosted answers; the other path is not there.
		if len(img) == 0 || r.URL.Path != "/chart."+chartExtension(png) {
			http.NotFound(w, r)
			return
		}
		if png {
			w.Header().Set("Content-Type", "image/png")
		} else {
			w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(img)))
		if r.Method == http.MethodGet {
			_, _ = w.Write(img)
		}
	default:
		http.NotFound(w, r)
	}
}

// chartExtension is the file extension the hosted chart goes by.
func chartExtension(png bool) string {
	if png {
		return "png"
	}
	return "svg"
}

const previewPage = `<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Sextile wheel</title>
<style>
html,body{width:100%;height:100%;margin:0;overflow:hidden;background:#111;color:#ddd}
body{font:14px system-ui,sans-serif}
img{display:block;width:100vw;height:100vh;object-fit:contain}
</style>
<img id="chart" alt="Sextile chart">
<script>
const chart=document.querySelector('#chart');
// The run that served this page: a version of another run is another
// client's picture, never taken for a refresh of this one.
const run='{{run}}';
let shown='';
// A format change while this tab is open (wheel_format) leaves it asking for the
// other file: load the page again, which asks for the right one.
chart.onerror=()=>setTimeout(()=>location.reload(),1000);
// A picture no longer served is not kept on screen: Sextile closed the wheel
// or ended.
function blank(){chart.removeAttribute('src');shown='';}
async function refresh(){
  try{
    const response=await fetch('/version',{cache:'no-store'});
    if(!response.ok){blank();}else{
      const next=(await response.text()).trim();
      if(!next.startsWith(run+'-')){
        // Another run serves this address now: its picture is shown only
        // through its own page, so the page is loaded again once it answers.
        blank();
        if((await fetch('/',{cache:'no-store'})).ok){location.reload();return;}
      }else if(next!==shown){
        chart.src='/chart.{{ext}}?v='+encodeURIComponent(next);
        shown=next;
      }
    }
  }catch(_){blank();}
  setTimeout(refresh,250);
}
refresh();
</script>
</html>
`
