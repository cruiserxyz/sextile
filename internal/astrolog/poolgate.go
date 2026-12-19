package astrolog

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// The pool behind the door (sextile-control workbench/rebuild/ask-lanes.md;
// decisions 0023, 0120): a body call the pool rule admits (poolrule.go) is
// answered by a long-running instance when the running engine is the one the
// lane ran under (the same binary, the same settings, the same data folders);
// every other call is a spawn. An instance holds a door slot only while it answers.

// laneText is the lane's file (pool_lane_test.go keeps it current); the
// program reads its engine line and its same calls.
//
//go:embed testdata/pool-lane.txt
var laneText string

// poolAskTimeout is the longest an instance is given to answer: the lane's
// own limit (pool_test.go askTimeout, which its verdicts are held to; a test
// holds the two equal).
const poolAskTimeout = 10 * time.Second

// laneVerdicts is what the program reads from the lane file.
type laneVerdicts struct {
	binary, settings, data string          // the engine line's three digests
	same                   map[string]bool // the calls the lane found the same as a spawn, by laneKey
}

func parseLane(text string) laneVerdicts {
	v := laneVerdicts{same: map[string]bool{}}
	for _, l := range strings.Split(text, "\n") {
		f := strings.Fields(l)
		switch {
		case len(f) >= 2 && f[0] == "same":
			v.same[f[1]] = true
		case len(f) == 7 && f[0] == "engine" && f[1] == "binary" && f[3] == "settings" && f[5] == "data" && v.binary == "":
			v.binary, v.settings, v.data = f[2], f[4], f[6]
		}
	}
	return v
}

// engineParts digests the binary at bin and the data folders Astrolog reads:
// the one installed beside it and each one getenv's engineEnv names, every
// file by its bytes. With settingsDigest it makes
// the lane file's engine line (engineLine).
func engineParts(bin string, getenv func(string) string) (binary, data string, err error) {
	if bin, err = filepath.EvalSymlinks(bin); err != nil {
		return "", "", err
	}
	b, err := os.ReadFile(bin)
	if err != nil {
		return "", "", err
	}
	h := sha256.New()
	for _, v := range engineEnv {
		fmt.Fprintf(h, "%s=%s\n", v, getenv(v))
	}
	for _, d := range engineFolders(bin, getenv) {
		files, _ := filepath.Glob(filepath.Join(d, "*"))
		sort.Strings(files)
		fmt.Fprintf(h, "folder %s\n", d)
		for _, f := range files {
			fb, err := os.ReadFile(f)
			if err != nil {
				continue // a folder: Astrolog reads none
			}
			fmt.Fprintf(h, "%s %d\n", filepath.Base(f), len(fb))
			h.Write(fb)
		}
	}
	bs := sha256.Sum256(b)
	return hex.EncodeToString(bs[:])[:16], hex.EncodeToString(h.Sum(nil))[:16], nil
}

// Astrolog's names for the variables it finds its files by, as astrolog.h
// spells them: ENVIRONALL, ENVIRONVER, and the version's own variable, which
// io.cpp FileOpen builds as ENVIRONVER followed by szVerCore ("800" for 8.00).
const (
	envAll     = "ASTROLOG"
	envVer     = "ASTR"
	verCore    = "800"
	envVersion = envVer + verCore
)

// engineEnv is the environment Astrolog finds its files by, in the order
// FileOpen reads it (the version's own variable, ASTROLOG, ASTR), and the
// Swiss Ephemeris path.
var engineEnv = []string{envVersion, envAll, envVer, "SE_EPHE_PATH"}

// engineFolders are the folders Astrolog reads settings and data from, beside
// the program's own: the one installed beside it, and each one engineEnv names.
func engineFolders(bin string, getenv func(string) string) []string {
	folders := []string{filepath.Join(filepath.Dir(bin), "..", "share", "astrolog")}
	for _, v := range engineEnv {
		for _, d := range filepath.SplitList(getenv(v)) {
			if d != "" {
				folders = append(folders, d)
			}
		}
	}
	return folders
}

// settingsDigest digests an instance's settings file.
func settingsDigest(settings []byte) string {
	s := sha256.Sum256(settings)
	return hex.EncodeToString(s[:])[:16]
}

func engineLine(binary, settings, data string) string {
	return fmt.Sprintf("engine binary %s settings %s data %s", binary, settings, data)
}

// who is what an instance's answers depend on beyond the call: the binary a
// spawn would run and the environment Astrolog reads its files by. An
// instance answers only calls asked under the who it started under.
//
// files fingerprints every file the engine is read from, by size, time and
// file number: the binary, every file in its folders, and each place an
// astrolog.as may be read from. A binary replaced, an ephemeris changed or a
// settings file edited makes another who, whose engine is digested again; the
// old instances are not used.
type who struct {
	bin, home, env, files string
}

func currentWho() (who, bool) {
	// stdbuf finds Astrolog by PATH from the instance's folder, Go from
	// Sextile's: a relative entry could name another program to each
	if !pathIsAbsolute(os.Getenv("PATH")) {
		return who{}, false
	}
	bin, err := exec.LookPath(binary)
	if err != nil {
		return who{}, false
	}
	real, err := filepath.EvalSymlinks(bin)
	if err != nil {
		return who{}, false
	}
	// a spawn runs in the root folder and reads an astrolog.as there; an
	// instance runs in its own folder and does not: nothing is pooled
	if _, err := os.Stat(string(filepath.Separator) + "astrolog.as"); err == nil {
		return who{}, false
	}
	var env strings.Builder
	for _, v := range engineEnv {
		fmt.Fprintf(&env, "%s=%s\x00", v, os.Getenv(v))
	}
	h := sha256.New()
	stamp := func(p string) {
		fi, err := os.Stat(p)
		if err != nil {
			fmt.Fprintf(h, "%s -\n", p)
			return
		}
		var ino uint64
		if st, ok := fi.Sys().(*syscall.Stat_t); ok {
			ino = st.Ino
		}
		fmt.Fprintf(h, "%s %d %d %d\n", p, fi.Size(), fi.ModTime().UnixNano(), ino)
	}
	stamp(real)
	stamp(filepath.Join(filepath.Dir(real), "astrolog.as"))
	for _, d := range engineFolders(real, os.Getenv) {
		stamp(filepath.Join(d, "astrolog.as"))
		files, _ := filepath.Glob(filepath.Join(d, "*"))
		sort.Strings(files)
		for _, f := range files {
			stamp(f)
		}
	}
	return who{bin: bin, home: os.Getenv("HOME"), env: env.String(), files: hex.EncodeToString(h.Sum(nil))}, true
}

// pathIsAbsolute says whether every entry of a PATH value is an absolute
// folder. An empty entry is the working folder, so it is relative too.
func pathIsAbsolute(path string) bool {
	for _, d := range filepath.SplitList(path) {
		if !filepath.IsAbs(d) {
			return false
		}
	}
	return true
}

type poolInstance struct {
	in *instance
	w  who
}

// pool holds the idle instances and decides which call may go to one. It
// starts instances itself, in the background, each in a later slot.
type pool struct {
	mu      sync.Mutex
	lane    laneVerdicts
	idle    []*poolInstance
	live    int                   // instances started, starting or answering
	parts   map[who]*engineDigest // nil entry: not asked yet
	refused map[who]bool          // its settings are not the lane's: start no more
	closed  bool
	ctx     context.Context // ends at close: a start still queued at the door gives up
	cancel  context.CancelFunc
	starts  sync.WaitGroup         // instances being started
	all     map[*poolInstance]bool // every instance alive, idle or answering
}

type engineDigest struct {
	done         bool
	binary, data string
	err          error
}

// takes says whether the pool may take a call: the rule admits it and,
// until the lane also asks generated calls (sextile-control
// engine/decisions/0125), the lane found it the same as a spawn.
func (p *pool) takes(argv []string) bool {
	if ok, _ := poolAdmitsCall(argv); !ok {
		return false
	}
	return p.lane.same[laneKey(argv)]
}

// laneKey names a call, CallHead not included, in the lane file.
func laneKey(argv []string) string {
	h := sha256.New()
	for _, a := range argv {
		h.Write([]byte(strconv.Quote(a)))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func newPool(text string) *pool {
	ctx, cancel := context.WithCancel(context.Background())
	return &pool{ctx: ctx, cancel: cancel, lane: parseLane(text), parts: map[who]*engineDigest{}, refused: map[who]bool{}, all: map[*poolInstance]bool{}}
}

var thePool = newPool(laneText)

// spawnOnlyKey on a context sends every call under it to a spawn (tests that
// compare the pool with a spawn).
type spawnOnlyKey struct{}

// pooled is a call the pool may answer: an admitted body call, asked in the
// process's own environment.
type pooled struct {
	argv []string
	w    who
}

func poolable(ctx context.Context, p *pool, c spawnCall) (pooled, bool) {
	bc, ok := c.(BodyCall)
	if !ok || ctx.Value(spawnEnvKey{}) != nil || ctx.Value(spawnOnlyKey{}) != nil || checkBand(bc) != nil {
		return pooled{}, false
	}
	if !p.takes(bc.argv) {
		return pooled{}, false
	}
	w, ok := currentWho() // the files' fingerprint: only for an admitted call
	if !ok {
		return pooled{}, false
	}
	return pooled{argv: bc.argv, w: w}, true
}

// take returns an idle instance that may answer p, or nil: then the call is a
// spawn. On the way it starts what a later call will need: the engine's
// digest, then an instance.
func (p *pool) take(c pooled) *poolInstance {
	var retired []*poolInstance
	defer func() {
		// after the lock is given back (deferred calls run last first); in
		// the caller's goroutine, so none outlives a close that follows
		for _, pi := range retired {
			pi.in.kill()
		}
	}()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || p.refused[c.w] {
		return nil
	}
	d := p.parts[c.w]
	if d == nil {
		d = &engineDigest{}
		p.parts[c.w] = d
		go p.digest(c.w, d)
		return nil
	}
	if !d.done || d.err != nil || d.binary != p.lane.binary || d.data != p.lane.data {
		return nil
	}
	var found *poolInstance
	kept := p.idle[:0]
	for _, pi := range p.idle {
		switch {
		case pi.w != c.w:
			// another environment's: retired, its slot in the count freed
			p.live--
			delete(p.all, pi)
			retired = append(retired, pi)
		case found == nil:
			found = pi
		default:
			kept = append(kept, pi)
		}
	}
	p.idle = kept
	if found != nil {
		return found
	}
	if p.live < doorSlots() {
		p.live++
		p.starts.Add(1)
		go p.start(c.w, theDoor)
	}
	return nil
}

func (p *pool) digest(w who, d *engineDigest) {
	env := map[string]string{}
	for _, kv := range strings.Split(strings.TrimSuffix(w.env, "\x00"), "\x00") {
		if k, v, ok := strings.Cut(kv, "="); ok {
			env[k] = v
		}
	}
	b, data, err := engineParts(w.bin, func(k string) string { return env[k] })
	p.mu.Lock()
	defer p.mu.Unlock()
	d.binary, d.data, d.err, d.done = b, data, err, true
}

// start starts one instance in a later slot at the door: it is work, and the
// chart's text may stop it (the start is then dropped). An instance whose
// settings are not the lane's is killed, and none is started again for w.
func (p *pool) start(w who, d *door) {
	defer p.starts.Done()
	ctx, stop := context.WithCancel(p.ctx)
	defer stop()
	sl, err := d.enter(WithPriority(ctx, PriorityLater), PriorityLater, false)
	if err != nil {
		p.dropStart()
		return
	}
	stopping := sl.stopping()
	ended := make(chan struct{})
	go func() {
		select {
		case <-stopping:
			stop()
		case <-ended:
		}
	}()
	in, err := startInstance(ctx, poolAskTimeout)
	close(ended)
	sl.leave(0, false)
	if err != nil {
		if errors.Is(err, errBaseAspects) || errors.Is(err, errBaseUnlike) {
			p.mu.Lock()
			p.refused[w] = true
			p.mu.Unlock()
		}
		p.dropStart()
		return
	}
	s, err := os.ReadFile(in.settings)
	now, ok := currentWho()
	if err != nil || !ok || now != w || settingsDigest(s) != p.lane.settings {
		in.kill()
		p.mu.Lock()
		if err == nil && ok && now == w {
			p.refused[w] = true
		}
		p.mu.Unlock()
		p.dropStart()
		return
	}
	d.note(func(s *DoorStats) { s.PoolStarted++ })
	pi := &poolInstance{in: in, w: w}
	p.mu.Lock()
	p.all[pi] = true
	p.mu.Unlock()
	p.put(pi)
}

func (p *pool) dropStart() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.live--
}

// put returns an instance that answered to the idle ones.
func (p *pool) put(pi *poolInstance) {
	p.mu.Lock()
	if !p.closed && !pi.in.dead {
		p.idle = append(p.idle, pi)
		p.mu.Unlock()
		return
	}
	p.live--
	delete(p.all, pi)
	p.mu.Unlock()
	pi.in.kill()
}

func (p *pool) isClosed() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.closed
}

// errPoolClosed: the program closed the pool while an instance answered;
// no process is started in its place.
var errPoolClosed = errors.New("astrolog pool: closed while answering")

// discard kills an instance that failed, was stopped or was cancelled.
func (p *pool) discard(pi *poolInstance, d *door) {
	pi.in.kill()
	p.mu.Lock()
	p.live--
	delete(p.all, pi)
	p.mu.Unlock()
	d.note(func(s *DoorStats) { s.PoolDiscarded++ })
}

// ClosePool ends every instance and starts none again, once the starts in
// flight have ended (a start takes about 50 ms). An instance still answering
// is killed with its folder; its caller sees the answer fail. The program calls it before it
// exits, so no instance's folder is left behind.
func ClosePool() {
	thePool.close()
}

func (p *pool) close() {
	p.mu.Lock()
	p.closed = true
	p.mu.Unlock()
	p.cancel()
	p.starts.Wait()
	p.mu.Lock()
	idle := p.idle
	p.idle = nil
	p.live -= len(idle)
	var busy []*poolInstance
	for pi := range p.all {
		if !slices.Contains(idle, pi) {
			busy = append(busy, pi)
		}
	}
	for _, pi := range idle {
		delete(p.all, pi)
	}
	p.mu.Unlock()
	for _, pi := range idle {
		pi.in.kill()
	}
	for _, pi := range busy {
		// its asker holds it: only the process and the folder are ended
		// here; the asker's discard closes the rest
		if pi.in.cmd != nil && pi.in.cmd.Process != nil {
			_ = pi.in.cmd.Process.Kill()
		}
		_ = os.RemoveAll(pi.in.dir)
	}
}
