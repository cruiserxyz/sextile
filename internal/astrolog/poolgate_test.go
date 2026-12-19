package astrolog

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Two body calls: a chart, quick; a five-year search, about a second.
var (
	quickCall = newBodyCall([]string{"-qb", "3", "14", "1990", "8:30", "0", "0", "4E54", "52N22", "-zi", "", ""}, newBand([]string{"-qb"}))
	// unruled has a switch the rule has no line for (-qa)
	unruled   = newBodyCall([]string{"-qa", "3", "14", "1990", "8:30", "0", "4E54", "52N22"}, newBand([]string{"-qa"}))
	slowCall  = newBodyCall([]string{"-qy", "2026", "-dY", "5"}, newBand([]string{"-dY", "5"}))
	spawnOnly = context.WithValue(context.Background(), spawnOnlyKey{}, true)
)

// usePool runs the test on a pool of its own reading lane, and a door of
// slots slots; both are put back, the pool closed, after it.
func usePool(t *testing.T, lane string, slots int) *pool {
	t.Helper()
	needAstrolog(t)
	oldPool, oldDoor := thePool, theDoor
	p := newPool(lane)
	thePool, theDoor = p, newDoor(slots)
	t.Cleanup(func() {
		p.close()
		thePool, theDoor = oldPool, oldDoor
	})
	return p
}

// laneOf is a lane file under the running engine; its same lines, which the
// pool no longer reads, are kept to show that they admit nothing.
func laneOf(t *testing.T, engine string, calls ...BodyCall) string {
	t.Helper()
	var b strings.Builder
	b.WriteString(engine + "\n")
	for _, c := range calls {
		b.WriteString("same " + laneKey(c.argv) + "\n")
	}
	return b.String()
}

// waitFor waits up to ten seconds for cond: the engine's digest reads the
// data folders, about a second and a half.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("not within ten seconds: %s", what)
}

func idleCount(p *pool) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.idle)
}

func digested(p *pool) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, d := range p.parts {
		if !d.done {
			return false
		}
	}
	return len(p.parts) > 0
}

// warm asks c until the pool holds an idle instance for it.
func warm(t *testing.T, p *pool, c BodyCall) {
	t.Helper()
	waitFor(t, "an idle instance", func() bool {
		if idleCount(p) > 0 {
			return true
		}
		if _, _, err := spawn(context.Background(), c); err != nil {
			t.Fatal(err)
		}
		return false
	})
}

// An admitted body call, once an instance is up, is answered by it, as a
// spawn answers it: the same text, the same command.
func TestAnAdmittedCallIsAnsweredByAnInstance(t *testing.T) {
	p := usePool(t, laneOf(t, laneEngine(t), quickCall), 4)
	want, wantCommand, err := spawn(spawnOnly, quickCall)
	if err != nil {
		t.Fatal(err)
	}
	warm(t, p, quickCall)
	idle := idleCount(p)
	before := stats(theDoor)
	got, command, err := spawn(context.Background(), quickCall)
	if err != nil {
		t.Fatal(err)
	}
	after := stats(theDoor)
	if after.PoolAnswered != before.PoolAnswered+1 || after.Spawned != before.Spawned {
		t.Fatalf("not answered by an instance: %+v", after)
	}
	if got != want || command != wantCommand {
		t.Errorf("the instance answers otherwise than a spawn: %.200s; command %q, spawn's %q", firstDifference(got, want), command, wantCommand)
	}
	if idleCount(p) < idle {
		t.Errorf("%d idle instances after the answer, %d before: the one that answered was not put back", idleCount(p), idle)
	}
}

// A call the rule does not admit is spawned, though the lane calls it same,
// and no instance is started for it.
func TestACallTheRuleDoesNotAdmitIsSpawned(t *testing.T) {
	p := usePool(t, laneOf(t, laneEngine(t), unruled), 4)
	for range 3 {
		if _, _, err := spawn(context.Background(), unruled); err != nil {
			t.Fatal(err)
		}
	}
	if s := stats(theDoor); s.PoolStarted != 0 || s.PoolAnswered != 0 || s.Spawned != 3 || len(p.parts) != 0 {
		t.Errorf("the pool was used for a call it does not admit: %+v", s)
	}
}

// An exempt call is spawned even when its argv is admitted and an instance
// is idle: it folds its warnings into its text, which a loop cannot.
func TestAnExemptCallIsSpawnedEvenWhenAdmitted(t *testing.T) {
	p := usePool(t, laneOf(t, laneEngine(t), quickCall), 4)
	warm(t, p, quickCall)
	before := stats(theDoor)
	if _, _, err := spawn(context.Background(), newExempt("test: a chart", quickCall.argv...)); err != nil {
		t.Fatal(err)
	}
	if after := stats(theDoor); after.PoolAnswered != before.PoolAnswered || after.Spawned != before.Spawned+1 {
		t.Errorf("an exempt call went to the pool: %+v", after)
	}
}

// Under another engine than the lane's, no instance is started.
func TestAnotherEngineStartsNoInstance(t *testing.T) {
	f := strings.Fields(laneEngine(t))
	f[2] = "0000000000000000" // another binary
	p := usePool(t, laneOf(t, strings.Join(f, " "), quickCall), 4)
	spawn(context.Background(), quickCall)
	waitFor(t, "the engine's digest", func() bool { return digested(p) })
	for range 3 {
		spawn(context.Background(), quickCall)
	}
	time.Sleep(100 * time.Millisecond)
	if s := stats(theDoor); s.PoolStarted != 0 || p.live != 0 {
		t.Errorf("an instance was started under another engine: %+v, live %d", s, p.live)
	}
}

// An instance whose settings are not the lane's is killed, and none is
// started again.
func TestOtherSettingsStartNoMoreInstances(t *testing.T) {
	f := strings.Fields(laneEngine(t))
	f[4] = "0000000000000000" // other settings
	p := usePool(t, laneOf(t, strings.Join(f, " "), quickCall), 4)
	waitFor(t, "the settings refused", func() bool {
		spawn(context.Background(), quickCall)
		p.mu.Lock()
		defer p.mu.Unlock()
		return len(p.refused) == 1 && p.live == 0
	})
	for range 3 {
		spawn(context.Background(), quickCall)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if s := stats(theDoor); s.PoolStarted != 0 || p.live != 0 {
		t.Errorf("instances with other settings were started: %+v, live %d", s, p.live)
	}
}

// An instance that fails is discarded and the call answered by a spawn, in
// the same slot.
func TestAFailedInstanceFallsBackToASpawn(t *testing.T) {
	p := usePool(t, laneOf(t, laneEngine(t), quickCall), 4)
	want, _, _ := spawn(spawnOnly, quickCall)
	warm(t, p, quickCall)
	p.mu.Lock()
	_ = p.idle[0].in.cmd.Process.Kill()
	p.mu.Unlock()
	before := stats(theDoor)
	got, _, err := spawn(context.Background(), quickCall)
	if err != nil {
		t.Fatal(err)
	}
	after := stats(theDoor)
	if got != want || after.PoolDiscarded != before.PoolDiscarded+1 || after.Spawned != before.Spawned+1 {
		t.Errorf("a failed instance did not fall back to one spawn: %+v; %.200s", after, firstDifference(got, want))
	}
}

// A call cancelled while an instance answers it ends there: the instance is
// discarded and no spawn follows.
func TestACancelledPooledCallIsNotSpawned(t *testing.T) {
	p := usePool(t, laneOf(t, laneEngine(t), slowCall), 4)
	warm(t, p, slowCall)
	before := stats(theDoor)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, _, err := spawn(ctx, slowCall)
		done <- err
	}()
	waitFor(t, "the instance answering", func() bool {
		theDoor.mu.Lock()
		defer theDoor.mu.Unlock()
		return theDoor.live == 1
	})
	cancel()
	if err := <-done; err == nil {
		t.Fatal("a cancelled call answered")
	}
	after := stats(theDoor)
	if after.Spawned != before.Spawned || after.PoolDiscarded != before.PoolDiscarded+1 || after.Cancelled != before.Cancelled+1 {
		t.Errorf("after the cancel: %+v (before %+v)", after, before)
	}
	p.starts.Wait() // instances being started hold later slots
	empty(t, theDoor)
}

// On one slot, the chart's text stops a search an instance is answering; the
// search, asked again, answers as a spawn does, and the processes never
// overlap.
func TestTheChartTextStopsAPooledSearch(t *testing.T) {
	if doorSlots() < 2 {
		t.Skip("one core: the pool holds one instance, and the stopped search needs a second")
	}
	p := usePool(t, laneOf(t, laneEngine(t), slowCall), 1)
	want, _, err := spawn(spawnOnly, slowCall)
	if err != nil {
		t.Fatal(err)
	}
	warm(t, p, slowCall)
	if idleCount(p) < 2 {
		w, _ := currentWho()
		p.mu.Lock()
		p.live++
		p.starts.Add(1)
		p.mu.Unlock()
		p.start(w, theDoor) // a second instance, for the stopped search to be asked of
	}
	if idleCount(p) < 2 {
		t.Fatalf("%d idle instances, want two", idleCount(p))
	}
	before := stats(theDoor)
	searching := make(chan string, 1)
	go func() {
		out, _, err := spawn(WithPriority(context.Background(), PriorityLater), slowCall)
		if err != nil {
			out = "error: " + err.Error()
		}
		searching <- out
	}()
	waitFor(t, "the instance answering", func() bool {
		theDoor.mu.Lock()
		defer theDoor.mu.Unlock()
		return theDoor.live == 1
	})
	if _, _, err := spawn(WithPriority(spawnOnly, PriorityText), newExempt("test: the chart text", "-qa", "1", "1", "2000", "12:00", "0", "0E", "0N", "-v")); err != nil {
		t.Fatal(err)
	}
	if got := <-searching; got != want {
		t.Errorf("the stopped search answers otherwise: %.200s", firstDifference(got, want))
	}
	after := stats(theDoor)
	// one spawn, the text's: the stopped search is asked again of the other
	// instance, never started as a process only to be stopped
	if after.Stopped != before.Stopped+1 || after.PoolDiscarded != before.PoolDiscarded+1 || after.Spawned != before.Spawned+1 || after.Peak != 1 {
		t.Errorf("after the stop: %+v (before %+v)", after, before)
	}
}

// An instance answers only calls asked in the environment it started in: after
// HOME changes, its answers are not used.
func TestAnInstanceAnswersOnlyInItsOwnEnvironment(t *testing.T) {
	p := usePool(t, laneOf(t, laneEngine(t), quickCall), 4)
	warm(t, p, quickCall)
	p.mu.Lock()
	oldDirs := []string{}
	for _, pi := range p.idle {
		oldDirs = append(oldDirs, pi.in.dir)
	}
	p.mu.Unlock()
	t.Setenv("HOME", t.TempDir())
	before := stats(theDoor)
	spawn(context.Background(), quickCall) // the new environment's digest starts
	waitFor(t, "the new environment's digest", func() bool { return digested(p) })
	if _, _, err := spawn(context.Background(), quickCall); err != nil {
		t.Fatal(err)
	}
	if after := stats(theDoor); after.PoolAnswered != before.PoolAnswered {
		t.Errorf("an instance started under another HOME answered: %+v", after)
	}
	for _, d := range oldDirs {
		if _, err := os.Stat(d); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("an instance of the old HOME was not retired: %s", d)
		}
	}
}

// Closing the pool ends its idle instances, folders and all, and starts none
// again.
func TestClosingThePoolLeavesNothing(t *testing.T) {
	p := usePool(t, laneOf(t, laneEngine(t), quickCall), 4)
	warm(t, p, quickCall)
	p.mu.Lock()
	dir := p.idle[0].in.dir
	p.mu.Unlock()
	p.close()
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the instance's folder is still there: %v", err)
	}
	spawn(context.Background(), quickCall)
	if p.live != 0 || idleCount(p) != 0 {
		t.Errorf("a closed pool holds instances: live %d", p.live)
	}
}

// Closing the pool while an instance answers kills it and its folder too.
func TestClosingThePoolEndsAnAnsweringInstance(t *testing.T) {
	p := usePool(t, laneOf(t, laneEngine(t), slowCall), 4)
	warm(t, p, slowCall)
	p.mu.Lock()
	in := p.idle[0].in // take hands out the first idle instance
	p.mu.Unlock()
	done := make(chan struct{})
	go func() {
		spawn(context.Background(), slowCall)
		close(done)
	}()
	waitFor(t, "the instance answering", func() bool {
		theDoor.mu.Lock()
		defer theDoor.mu.Unlock()
		return theDoor.live == 1
	})
	before := stats(theDoor)
	p.close()
	if _, err := os.Stat(in.dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the answering instance's folder is still there: %v", err)
	}
	// ended by close itself, well before the search (about a second) would
	// have answered and its caller handed it back
	ended := false
	for end := time.Now().Add(300 * time.Millisecond); !ended && time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		ended = processEnded(in.cmd.Process.Pid)
	}
	if !ended {
		t.Error("the answering instance's process outlived close")
	}
	<-done
	if after := stats(theDoor); after.Spawned != before.Spawned {
		t.Errorf("a process was started after close: %+v", after)
	}
}

// processEnded says whether pid has exited (gone, or a zombie not yet reaped).
func processEnded(pid int) bool {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return true
	}
	f := strings.Fields(string(b[strings.LastIndexByte(string(b), ')')+1:]))
	return len(f) > 0 && (f[0] == "Z" || f[0] == "X")
}

// Closing the pool never waits on a start still queued at the door.
func TestClosingThePoolNeverWaitsOnAQueuedStart(t *testing.T) {
	p := usePool(t, laneOf(t, laneEngine(t), quickCall), 1)
	spawn(context.Background(), quickCall) // the engine's digest starts
	waitFor(t, "the engine's digest", func() bool { return digested(p) })
	holder, err := theDoor.enter(context.Background(), PriorityFocused, true) // the one slot, held
	if err != nil {
		t.Fatal(err)
	}
	defer holder.leave(0, false)
	w, _ := currentWho()
	p.take(pooled{argv: quickCall.argv, w: w}) // a start, queued behind the holder
	closed := make(chan struct{})
	go func() { p.close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("close waits on a start queued at the door")
	}
}

// A file changed in a folder Astrolog reads makes another environment: the
// instance started before it does not answer.
func TestAChangedDataFileRetiresTheInstance(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ASTROLOG", dir)
	p := usePool(t, laneOf(t, laneEngine(t), quickCall), 4)
	warm(t, p, quickCall)
	if err := os.WriteFile(filepath.Join(dir, "added.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := stats(theDoor)
	for range 3 {
		if _, _, err := spawn(context.Background(), quickCall); err != nil {
			t.Fatal(err)
		}
	}
	if after := stats(theDoor); after.PoolAnswered != before.PoolAnswered {
		t.Errorf("an instance started before the data changed answered: %+v", after)
	}
}

// The program's limit for an answer is the one the lane's verdicts are held
// to, and the program reads the engine line of the lane file it embeds.
func TestThePoolIsHeldToTheLane(t *testing.T) {
	if poolAskTimeout != askTimeout {
		t.Errorf("the program waits %v for an answer, the lane %v", poolAskTimeout, askTimeout)
	}
	v := parseLane(laneText)
	if v.binary == "" || v.settings == "" || v.data == "" {
		t.Errorf("the embedded lane file reads as engine %q %q %q", v.binary, v.settings, v.data)
	}
}

// A base whose aspects have a gap starts no instance, and none is started
// again: the dump would put the set back without the gap. Its settings
// digest is no different (the dump writes only the count), so the pool's
// start must find it.
func TestABaseWithAnAspectGapStartsNoInstance(t *testing.T) {
	needAstrolog(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "astrolog.as"), []byte("@AD800\n-YQ 0\n-RA 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ASTROLOG", dir)
	bin, err := exec.LookPath(binary)
	if err != nil {
		t.Fatal(err)
	}
	if bin, err = filepath.EvalSymlinks(bin); err != nil {
		t.Fatal(err)
	}
	b, data, err := engineParts(bin, os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	// the base's own settings digest, so the lane's settings gate lets it
	// through and only the aspect probe can refuse it
	p := usePool(t, laneOf(t, engineLine(b, baseSettingsDigest(t, bin), data), quickCall), 4)
	waitFor(t, "the base refused", func() bool {
		spawn(context.Background(), quickCall)
		p.mu.Lock()
		defer p.mu.Unlock()
		return len(p.refused) == 1 && p.live == 0
	})
	for range 3 {
		spawn(context.Background(), quickCall)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if s := stats(theDoor); s.PoolStarted != 0 || p.live != 0 {
		t.Errorf("instances on a base with an aspect gap were started: %+v, live %d", s, p.live)
	}
}

// baseSettingsDigest is the settings digest an instance on the base the
// environment names writes, as startInstance writes it.
func baseSettingsDigest(t *testing.T, bin string) string {
	t.Helper()
	dir := t.TempDir()
	dump := exec.Command(bin, "-od", "d.as", "-n")
	dump.Dir = dir
	if out, err := dump.CombinedOutput(); err != nil {
		t.Fatalf("the settings dump: %v\n%s", err, out)
	}
	reset, err := resetFile()
	if err != nil {
		t.Fatal(err)
	}
	s, err := settingsFile(filepath.Join(dir, "d.as"), reset)
	if err != nil {
		t.Fatal(err)
	}
	return settingsDigest(s)
}

// An aspect probe that fails proves nothing about the base: the start is
// dropped, the environment is not refused, and a later call starts an
// instance. A stand-in Astrolog fails its first probe and is Astrolog after.
func TestAProbeThatFailsOnceRefusesNothing(t *testing.T) {
	needAstrolog(t)
	real, err := exec.LookPath(binary)
	if err != nil {
		t.Fatal(err)
	}
	if real, err = filepath.EvalSymlinks(real); err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	if err := os.WriteFile(filepath.Join(base, "astrolog.as"), []byte("@AD800\n-YQ 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ASTROLOG", base)
	bin := filepath.Join(t.TempDir(), "astrolog")
	failed := filepath.Join(t.TempDir(), "failed")
	stub := "#!/bin/sh\ncase \" $* \" in *\" -qm \"*) if [ ! -e " + failed + " ]; then : > " + failed + "; exit 1; fi;; esac\nexec " + real + " \"$@\"\n"
	if err := os.WriteFile(bin, []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	old := binary
	binary = bin
	t.Cleanup(func() { binary = old })
	b, data, err := engineParts(bin, os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	p := usePool(t, laneOf(t, engineLine(b, baseSettingsDigest(t, bin), data), quickCall), 4)
	waitFor(t, "an instance started after the failed probe", func() bool {
		spawn(context.Background(), quickCall)
		return stats(theDoor).PoolStarted > 0
	})
	if _, err := os.Stat(failed); err != nil {
		t.Fatalf("the probe never failed: %v", err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.refused) != 0 {
		t.Errorf("a probe that failed once refused the environment: %v", p.refused)
	}
}

// A base that sets what loopResets puts back otherwise (the dump does not
// hold it) starts no instance: the start's probe answers unlike a spawn. An
// object required (-RO) is not among them: the call head puts it back
// (objectBand), for an instance as for a spawn.
func TestABaseTheResetWouldOverrideStartsNoInstance(t *testing.T) {
	needAstrolog(t)
	for name, base := range map[string]string{
		"the aspect summary off": "_a0\n",
		"a harmonic":             "-x 2\n",
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "astrolog.as"), []byte("@AD800\n-YQ 0\n"+base), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("ASTROLOG", dir)
			bin, err := exec.LookPath(binary)
			if err != nil {
				t.Fatal(err)
			}
			if bin, err = filepath.EvalSymlinks(bin); err != nil {
				t.Fatal(err)
			}
			b, data, err := engineParts(bin, os.Getenv)
			if err != nil {
				t.Fatal(err)
			}
			p := usePool(t, laneOf(t, engineLine(b, baseSettingsDigest(t, bin), data), quickCall), 4)
			waitFor(t, "the base refused", func() bool {
				spawn(context.Background(), quickCall)
				p.mu.Lock()
				defer p.mu.Unlock()
				return len(p.refused) == 1 && p.live == 0
			})
			if s := stats(theDoor); s.PoolStarted != 0 {
				t.Errorf("an instance was started on the base: %+v", s)
			}
		})
	}
}
