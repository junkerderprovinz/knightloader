package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/GopeedLab/gopeed/pkg/download"
	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/collide"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/sealed"
)

// pausedBeforeRestart downloads part of a file from a fresh slowOrigin, pauses
// it and shuts the engine down. It returns the job, the file it was writing,
// how many requests the origin had answered by then, and the folders a new
// engine boots from. A picky origin hangs up on the library's browser agent
// from the first request on.
func pausedBeforeRestart(t *testing.T, picky bool) (o *slowOrigin, j Job, file string, asked int, dir, state string) {
	t.Helper()
	if raceEnabled {
		// See startSlow.
		t.Skip("gopeed v1.9.3 has internal data races in every real HTTP transfer; see startSlow")
	}
	o = newSlowOrigin(t, 16<<20)
	o.picky.Store(picky)
	dir, state = t.TempDir(), t.TempDir()
	j = Job{TaskID: "t1", URL: o.srv.URL + "/big.bin", Conns: 4}
	u := &updates{}
	e, err := Open(dir, state, u.add)
	if err != nil {
		t.Fatal(err)
	}
	e.Start(j)
	waitUntil(t, "the first megabyte", func() bool { return u.loaded() >= 1<<20 })
	e.Pause(j.TaskID)
	waitUntil(t, "the pause", func() bool { return u.last().Status == core.StatusPaused })
	file = u.last().File
	if u.loaded() >= int64(len(o.data)) {
		t.Fatal("the download finished before it was paused")
	}
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	return o, j, file, o.requests(), dir, state
}

func restarted(t *testing.T, dir, state string) (*Engine, *updates) {
	t.Helper()
	u := &updates{}
	e, err := Open(dir, state, u.add)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.Close() })
	return e, u
}

// A download paused before a restart carries on with the bytes it has: the
// engine booted on the same folders asks the server only for the rest.
func TestAPausedDownloadCarriesOnAfterARestart(t *testing.T) {
	t.Parallel()
	o, j, file, asked, dir, state := pausedBeforeRestart(t, false)
	e, u := restarted(t, dir, state)
	if !e.Resumes(j.TaskID, file) {
		t.Fatal("the restarted engine does not carry on with the paused download's file")
	}
	e.Start(j)
	waitUntil(t, "the download finishing", func() bool { return u.last().Status == core.StatusDone })

	o.mu.Lock()
	later := slices.Clone(o.ranges[asked:])
	o.mu.Unlock()
	if whole := fromTheStart(later); len(whole) > 0 {
		t.Errorf("after the restart the file was asked for from the start (Range %q)", whole)
	}
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, o.data) {
		t.Errorf("the finished file (%d bytes) is not what the origin served (%d bytes)", len(got), len(o.data))
	}
}

// A download still running when the engine shuts down carries on after the
// restart as a paused one does, and the app is not told it was paused, so it
// comes back as running.
func TestADownloadRunningAtShutdownCarriesOnAfterARestart(t *testing.T) {
	t.Parallel()
	if raceEnabled {
		t.Skip("gopeed v1.9.3 has internal data races in every real HTTP transfer; see startSlow")
	}
	o := newSlowOrigin(t, 16<<20)
	dir, state := t.TempDir(), t.TempDir()
	j := Job{TaskID: "t1", URL: o.srv.URL + "/big.bin", Conns: 4}
	u := &updates{}
	e, err := Open(dir, state, u.add)
	if err != nil {
		t.Fatal(err)
	}
	e.Start(j)
	waitUntil(t, "the first megabyte", func() bool { return u.loaded() >= 1<<20 })
	file := u.last().File
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	if u.loaded() >= int64(len(o.data)) {
		t.Fatal("the download finished before the shutdown")
	}
	if got := u.last().Status; got == core.StatusPaused {
		t.Error("the shutdown reported the download as paused")
	}
	asked := o.requests()

	e, u = restarted(t, dir, state)
	if !e.Resumes(j.TaskID, file) {
		t.Fatal("the restarted engine does not carry on with the download that was running")
	}
	e.Start(j)
	waitUntil(t, "the download finishing", func() bool { return u.last().Status == core.StatusDone })
	o.mu.Lock()
	later := slices.Clone(o.ranges[asked:])
	o.mu.Unlock()
	if whole := fromTheStart(later); len(whole) > 0 {
		t.Errorf("after the restart the file was asked for from the start (Range %q)", whole)
	}
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, o.data) {
		t.Errorf("the finished file (%d bytes) is not what the origin served (%d bytes)", len(got), len(o.data))
	}
}

// goroutineIn reports whether some goroutine is blocked inside every one of
// frames, in the state the stack trace names in its header.
func goroutineIn(state string, frames ...string) bool {
	buf := make([]byte, 1<<20)
	n := runtime.Stack(buf, true)
	for n == len(buf) {
		buf = make([]byte, 2*len(buf))
		n = runtime.Stack(buf, true)
	}
	for _, g := range strings.Split(string(buf[:n]), "\n\n") {
		header, _, _ := strings.Cut(g, "\n")
		if !strings.Contains(header, "["+state) {
			continue
		}
		if !slices.ContainsFunc(frames, func(f string) bool { return !strings.Contains(g, f) }) {
			return true
		}
	}
	return false
}

// A transfer the library is still creating when the engine shuts down is
// kept for the next start like one already running, rather than started
// after the shutdown has paused the others.
func TestATransferCreatedAsTheEngineShutsDownCarriesOnAfterARestart(t *testing.T) {
	t.Parallel()
	if raceEnabled {
		t.Skip("gopeed v1.9.3 has internal data races in every real HTTP transfer; see startSlow")
	}
	o := newSlowOrigin(t, 16<<20)
	dir, state := t.TempDir(), t.TempDir()
	e, err := Open(dir, state, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Create saves the new task, and its record, before it starts the
	// transfer, so holding the records holds Create there.
	e.layouts.kept.mu.Lock()
	e.Start(Job{TaskID: "t1", URL: o.srv.URL + "/big.bin", Conns: 4})
	waitUntil(t, "Create saving the task", func() bool {
		return goroutineIn("sync.Mutex.Lock", "(*keptTransfers).note", "(*Downloader).doCreate")
	})
	closed := make(chan error)
	go func() { closed <- e.Close() }()
	waitUntil(t, "the shutdown waiting", func() bool {
		return goroutineIn("chan receive", "(*Engine).Close") || goroutineIn("select", "(*Engine).Close")
	})
	e.layouts.kept.mu.Unlock()
	if err := <-closed; err != nil {
		t.Fatal(err)
	}

	e, _ = restarted(t, dir, state)
	if e.restored["t1"] == "" {
		t.Error("the restarted engine has nothing to carry on for the transfer created during the shutdown")
	}
}

// A server that sends only the whole file after the restart is asked
// for all of it, and the file that comes out is that file rather than the new
// bytes written over the old ones at the wrong place.
func TestADownloadStartsOverCleanlyWhenTheServerStoppedSendingParts(t *testing.T) {
	t.Parallel()
	o, j, file, _, dir, state := pausedBeforeRestart(t, false)
	o.whole.Store(true)
	e, u := restarted(t, dir, state)
	e.Start(j)
	waitUntil(t, "the download finishing", func() bool { return u.last().Status == core.StatusDone })

	got, err := os.ReadFile(u.last().File)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, o.data) {
		t.Errorf("the finished file (%d bytes) is not what the origin served (%d bytes)", len(got), len(o.data))
	}
	if u.last().File != file {
		t.Errorf("the download landed in %s rather than in place of its old file %s", u.last().File, file)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*")); len(left) != 1 {
		t.Errorf("the folder holds %v; the old file should have made way", left)
	}
}

// A download carried on after a restart asks for the rest at once.
func TestADownloadCarriedOnAfterARestartAsksForTheRestAtOnce(t *testing.T) {
	t.Parallel()
	o, j, _, asked, dir, state := pausedBeforeRestart(t, false)
	e, _ := restarted(t, dir, state)
	began := time.Now()
	e.Start(j)
	// The first request after the restart is the probe.
	waitUntil(t, "a request for the rest", func() bool { return o.requests() > asked+1 })
	if took := time.Since(began); took > 3*time.Second {
		t.Errorf("the rest was asked for %v after the start", took.Round(time.Millisecond))
	}
}

// Removing a download after the restart, before it ever started again, takes
// its file and its record with it.
func TestRemovingAPausedDownloadAfterARestartDeletesItsFile(t *testing.T) {
	t.Parallel()
	_, j, file, _, dir, state := pausedBeforeRestart(t, false)
	e, _ := restarted(t, dir, state)
	e.Remove(j.TaskID, true)
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("the file of the removed download is still there (%v)", err)
	}
	if left, _ := os.ReadDir(state); len(left) != 0 {
		t.Errorf("the state folder still holds %d entries", len(left))
	}
	e.Close()
	again, _ := restarted(t, dir, state)
	if again.Resumes(j.TaskID, file) {
		t.Error("the removed download came back after the next restart")
	}
}

// fromTheStart reports the requests in ranges that asked for the file from its
// first byte, other than the one-byte probe.
func fromTheStart(ranges []string) []string {
	var whole []string
	for _, rg := range ranges {
		if rg == "" || strings.HasPrefix(rg, "bytes=0-") && rg != "bytes=0-0" {
			whole = append(whole, rg)
		}
	}
	return whole
}

// A server that hangs up on the library's browser agent is asked as
// KnightLoader again after the restart, as the first start settled on, both by
// the probe and by the library's own requests for the rest.
func TestAServerThatHangsUpOnTheBrowserAgentSendsTheRestAfterARestart(t *testing.T) {
	t.Parallel()
	o, j, file, asked, dir, state := pausedBeforeRestart(t, true)
	e, u := restarted(t, dir, state)
	e.Start(j)
	waitUntil(t, "the download settling", func() bool {
		s := u.last().Status
		return s == core.StatusDone || s == core.StatusError
	})
	if last := u.last(); last.Status != core.StatusDone {
		t.Fatalf("settled as %s (%s), want done", last.Status, last.Err)
	}

	o.mu.Lock()
	ranges := slices.Clone(o.ranges[asked:])
	agents := slices.Clone(o.agents[asked:])
	o.mu.Unlock()
	if whole := fromTheStart(ranges); len(whole) > 0 {
		t.Errorf("after the restart the file was asked for from the start (Range %q)", whole)
	}
	for i, a := range agents[1:] {
		if !strings.HasPrefix(a, "KnightLoader/") {
			t.Errorf("request %d after the restart went out as %q, which the server hangs up on", i+2, a)
		}
	}
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, o.data) {
		t.Errorf("the finished file (%d bytes) is not what the origin served (%d bytes)", len(got), len(o.data))
	}
}

// A probe that meets a passing failure learns nothing about the file, so the
// bytes and the record stay, and the next start carries on with them.
func TestAProbeThatFailsForNowKeepsTheBytesForTheNextStart(t *testing.T) {
	t.Parallel()
	for name, fail := range map[string]func(o *slowOrigin, j *Job){
		"HTTP 502": func(o *slowOrigin, _ *Job) { o.status.Store(http.StatusBadGateway) },
		// An expired link that answers with a page of its own.
		"a page in place of the file": func(o *slowOrigin, _ *Job) { o.status.Store(http.StatusOK) },
		"a refused connection": func(_ *slowOrigin, j *Job) {
			l, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			j.URL = "http://" + l.Addr().String() + "/big.bin"
			_ = l.Close()
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			o, j, file, _, dir, state := pausedBeforeRestart(t, false)
			e, u := restarted(t, dir, state)
			failing := j
			fail(o, &failing)
			e.Start(failing)
			waitUntil(t, "the start failing", func() bool { return u.last().Status == core.StatusError })

			if fi, err := os.Stat(file); err != nil || fi.Size() != int64(len(o.data)) {
				t.Fatalf("the paused download's file is gone (%v)", err)
			}
			if kept, _ := filepath.Glob(filepath.Join(state, "*.json")); len(kept) != 1 {
				t.Fatalf("the state folder holds %d records, want the paused download's", len(kept))
			}
			if !e.Resumes(j.TaskID, file) {
				t.Fatal("the download no longer carries on with its file")
			}

			o.status.Store(0)
			asked := o.requests()
			e.Start(j)
			waitUntil(t, "the download finishing", func() bool { return u.last().Status == core.StatusDone })
			o.mu.Lock()
			ranges := slices.Clone(o.ranges[asked:])
			o.mu.Unlock()
			if whole := fromTheStart(ranges); len(whole) > 0 {
				t.Errorf("the next start asked for the file from the start (Range %q)", whole)
			}
			got, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, o.data) {
				t.Errorf("the finished file (%d bytes) is not what the origin served (%d bytes)", len(got), len(o.data))
			}
		})
	}
}

// The library saves a paused task on a goroutine of its own, which can land
// after the task was removed. That save writes no record, or the removed
// download would come back as a paused task on every boot.
func TestAPauseSavedAfterItsDownloadWasRemovedLeavesNoRecord(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	s := &layoutStore{Storage: download.NewMemStorage(), want: map[string][]byte{}, kept: newKeptTransfers(state)}
	if _, err := s.kept.load(s.Storage); err != nil {
		t.Fatal(err)
	}
	var paused download.Task
	if err := json.Unmarshal([]byte(`{"id":"g1","protocol":"http","status":"pause","meta":{
		"req":{"url":"http://origin/big.bin","labels":{"knightloader.task":"t1"}},
		"res":{"size":16,"range":true,"files":[{"name":"big.bin","size":16}]},
		"opts":{"path":"/downloads"}}}`), &paused); err != nil {
		t.Fatal(err)
	}
	saveTask := func() {
		_ = s.Put(savedLayoutBucket, "g1", map[string]any{"connections": 4})
		_ = s.Put(savedTaskBucket, "g1", &paused)
	}
	records := func() []string {
		kept, _ := filepath.Glob(filepath.Join(state, "*.json"))
		return kept
	}

	saveTask()
	if len(records()) != 1 {
		t.Fatal("the pause wrote no record")
	}
	_ = s.Delete(savedTaskBucket, "g1")
	_ = s.Delete(savedLayoutBucket, "g1")
	if kept := records(); len(kept) != 0 {
		t.Fatalf("the remove left %v", kept)
	}
	saveTask()
	if kept := records(); len(kept) != 0 {
		t.Errorf("the late save of the removed download wrote %v", kept)
	}
}

// A record whose task is no longer in the list is let go at boot, with the
// file left where it is.
func TestATransferOfATaskNoLongerListedIsDroppedAtBoot(t *testing.T) {
	t.Parallel()
	_, j, file, _, dir, state := pausedBeforeRestart(t, false)
	e, _ := restarted(t, dir, state)
	e.PruneRestored(func(string) bool { return false })
	if e.Resumes(j.TaskID, file) || e.Holds(j.TaskID) {
		t.Error("the engine still holds the transfer of a task that is gone")
	}
	if left, _ := os.ReadDir(state); len(left) != 0 {
		t.Errorf("the state folder still holds %d entries", len(left))
	}
	if _, err := os.Stat(file); err != nil {
		t.Errorf("the file went with the transfer (%v)", err)
	}
}

// failedPartWay downloads part of a file from a fresh slowOrigin and then has
// the origin cut every connection and answer 403 to everything after, as a
// hoster does once the day's traffic is spent, until the engine reports the
// download failed: the library finishes it short, and asking for the missing
// part again fails too.
func failedPartWay(t *testing.T) (o *slowOrigin, e *Engine, u *updates, j Job, file, dir, state string) {
	t.Helper()
	o = newSlowOrigin(t, 16<<20)
	e, u, j, file, dir, state = failedPartWayOn(t, o)
	return o, e, u, j, file, dir, state
}

// failedPartWayOn is failedPartWay on an origin the test has set up first.
func failedPartWayOn(t *testing.T, o *slowOrigin) (e *Engine, u *updates, j Job, file, dir, state string) {
	t.Helper()
	if raceEnabled {
		t.Skip("gopeed v1.9.3 has internal data races in every real HTTP transfer; see startSlow")
	}
	dir, state = t.TempDir(), t.TempDir()
	j = Job{TaskID: "t1", URL: o.srv.URL + "/big.bin?link=1", Conns: 4}
	u = &updates{}
	e, err := Open(dir, state, u.add)
	if err != nil {
		t.Fatal(err)
	}
	e.Start(j)
	waitUntil(t, "the first megabyte", func() bool { return u.loaded() >= 1<<20 })
	o.status.Store(http.StatusForbidden)
	o.srv.CloseClientConnections()
	waitUntil(t, "the download failing", func() bool { return u.last().Status == core.StatusError })
	file = u.last().File
	if file == "" {
		t.Fatal("the failure named no file")
	}
	return e, u, j, file, dir, state
}

// settledSince reports whether a done or an error came after the first before
// updates, which is how a new start settles after an earlier failure.
func settledSince(u *updates, before int) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	for _, up := range u.list[before:] {
		if up.Status == core.StatusDone || up.Status == core.StatusError {
			return true
		}
	}
	return false
}

// carriedOnFrom starts j on a fresh link to the same file, as the next attempt
// of a hoster download does, and checks that only the rest was asked for and
// that the finished file is the origin's.
func carriedOnFrom(t *testing.T, o *slowOrigin, e *Engine, u *updates, j Job, file string) {
	t.Helper()
	o.status.Store(0)
	asked := o.requests()
	fresh := j
	fresh.URL = o.srv.URL + "/big.bin?link=2"
	before := u.count()
	e.Start(fresh)
	waitUntil(t, "the download settling", func() bool { return settledSince(u, before) })
	if last := u.last(); last.Status != core.StatusDone {
		t.Fatalf("settled as %s (%s), want done", last.Status, last.Err)
	}
	o.mu.Lock()
	ranges := slices.Clone(o.ranges[asked:])
	o.mu.Unlock()
	if whole := fromTheStart(ranges); len(whole) > 0 {
		t.Errorf("the next start asked for the file from the start (Range %q)", whole)
	}
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, o.data) {
		t.Errorf("the finished file (%d bytes) is not what the origin served (%d bytes)", len(got), len(o.data))
	}
}

// A download cut off part way, as by a spent daily traffic, keeps its bytes,
// and its next start fetches only the rest, from a fresh link.
func TestADownloadCutOffPartWayCarriesOnFromItsBytes(t *testing.T) {
	t.Parallel()
	o, e, u, j, file, _, state := failedPartWay(t)
	t.Cleanup(func() { e.Close() })
	if !e.Holds(j.TaskID) || !e.Resumes(j.TaskID, file) {
		t.Fatal("the engine does not carry on with the cut-off download's file")
	}
	if fi, err := os.Stat(file); err != nil || fi.Size() != int64(len(o.data)) {
		t.Fatalf("the cut-off download's file is gone (%v)", err)
	}
	carriedOnFrom(t, o, e, u, j, file)
	if e.Holds(j.TaskID) {
		t.Error("the finished download is still held for a next start")
	}
	if kept, _ := filepath.Glob(filepath.Join(state, "*.json")); len(kept) != 0 {
		t.Errorf("the state folder still holds %d records after the download finished", len(kept))
	}
}

// The bytes of a download cut off part way outlive a restart, as a pause's do.
func TestADownloadCutOffPartWayCarriesOnAfterARestart(t *testing.T) {
	t.Parallel()
	o, e, _, j, file, dir, state := failedPartWay(t)
	if kept, _ := filepath.Glob(filepath.Join(state, "*.json")); len(kept) != 1 {
		t.Fatalf("the state folder holds %d records, want the cut-off download's", len(kept))
	}
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	e, u := restarted(t, dir, state)
	if !e.Resumes(j.TaskID, file) {
		t.Fatal("the restarted engine does not carry on with the cut-off download's file")
	}
	carriedOnFrom(t, o, e, u, j, file)
}

// A fresh link from another server answers with a Last-Modified of its own,
// which says nothing about the file, so a cut-off download carries on from it.
func TestACutOffDownloadCarriesOnFromAFreshLinkWithADateOfItsOwn(t *testing.T) {
	t.Parallel()
	o := newSlowOrigin(t, 16<<20)
	o.dated.Store(true)
	e, u, j, file, _, _ := failedPartWayOn(t, o)
	t.Cleanup(func() { e.Close() })
	carriedOnFrom(t, o, e, u, j, file)
}

// A download carried on from a fresh link after a restart and cut off again
// there carries on once more from that link, whose server answers with a date
// of its own: the date the file was first answered with came from the first
// link.
func TestADownloadCarriedOnFromAFreshLinkCarriesOnFromItAgain(t *testing.T) {
	t.Parallel()
	o := newSlowOrigin(t, 32<<20)
	o.dated.Store(true)
	e, _, j, file, dir, state := failedPartWayOn(t, o)
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	e, u := restarted(t, dir, state)
	o.status.Store(0)
	fresh := j
	fresh.URL = o.srv.URL + "/big.bin?link=2"
	asked := o.requests()
	e.Start(fresh)
	// The probe and the transfer's first requests for the rest, then a second
	// of bytes from them before the cut.
	waitUntil(t, "the fresh link sending the rest", func() bool { return o.requests() >= asked+3 })
	time.Sleep(time.Second)
	o.status.Store(http.StatusForbidden)
	o.srv.CloseClientConnections()
	waitUntil(t, "the download failing again", func() bool { return u.last().Status == core.StatusError })
	carriedOnFrom(t, o, e, u, j, file)
}

// A cut-off download whose server then sends the file only whole starts over,
// and nothing of it is kept as a record.
func TestACutOffDownloadStartsOverWhenTheServerStoppedSendingParts(t *testing.T) {
	t.Parallel()
	o, e, u, j, file, _, state := failedPartWay(t)
	t.Cleanup(func() { e.Close() })
	o.status.Store(0)
	o.whole.Store(true)
	before := u.count()
	e.Start(j)
	waitUntil(t, "the download settling", func() bool { return settledSince(u, before) })
	if last := u.last(); last.Status != core.StatusDone {
		t.Fatalf("settled as %s (%s), want done", last.Status, last.Err)
	}
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, o.data) {
		t.Errorf("the finished file (%d bytes) is not what the origin served (%d bytes)", len(got), len(o.data))
	}
	if kept, _ := filepath.Glob(filepath.Join(state, "*.json")); len(kept) != 0 {
		t.Errorf("the state folder still holds %d records", len(kept))
	}
}

// A transfer the library reports failed, as when a write runs out of disk,
// keeps its bytes for the next start too, with a record for a restart.
func TestATransferThatFailsKeepsItsBytesForTheNextStart(t *testing.T) {
	t.Parallel()
	o := newSlowOrigin(t, 16<<20)
	j := Job{TaskID: "t1", URL: o.srv.URL + "/big.bin?link=1", Conns: 4}
	e, u, file := failedInTheLibrary(t, j)
	carriedOnFrom(t, o, e, u, j, file)
}

// A failed transfer carried on in the same process sends the headers of the
// start that carries it on alone: those of the attempt that failed belong to
// that attempt's link, and may sign somebody in there.
func TestAFailedTransferCarriesOnWithoutTheHeadersOfTheAttemptBefore(t *testing.T) {
	t.Parallel()
	o := newSlowOrigin(t, 16<<20)
	j := Job{TaskID: "t1", URL: o.srv.URL + "/big.bin?link=1", Conns: 4, Headers: map[string]string{"Cookie": "accountToken=EARLIER"}}
	e, u, file := failedInTheLibrary(t, j)
	asked := o.requests()
	j.Headers = nil
	carriedOnFrom(t, o, e, u, j, file)
	o.mu.Lock()
	defer o.mu.Unlock()
	for i, c := range o.cookies[asked:] {
		if strings.Contains(c, "EARLIER") {
			t.Fatalf("request %d of the next start went out with the earlier attempt's cookie %q", i+1, c)
		}
	}
}

// A failed transfer that was spread over further sources carries on from the
// link of the start that carries it on alone, as it does after a restart: the
// further sources were the attempt before's.
func TestAFailedTransferCarriesOnWithoutTheSourcesOfTheAttemptBefore(t *testing.T) {
	smallMultiSource(t)
	o := newSlowOrigin(t, 16<<20)
	hold := make(chan struct{})
	t.Cleanup(func() { close(hold) })
	other := newMirrorSource(t, o.data)
	other.hold = hold
	j := Job{TaskID: "t1", URL: o.srv.URL + "/big.bin?link=1", Conns: 4, Sources: offering(other.url())}
	e, u, file := failedInTheLibrary(t, j)
	if other.ranged.Load() < 3 {
		t.Fatal("the further source was never asked for part of the file, so this proves nothing")
	}
	asked := other.ranged.Load()
	j.Sources = nil
	carriedOnFrom(t, o, e, u, j, file)
	if n := other.ranged.Load() - asked; n > 0 {
		t.Errorf("the next start asked the earlier attempt's further source %d times", n)
	}
}

// failedInTheLibrary starts j and has the library report it failed part
// way, which the engine holds for the next start. It returns the file.
func failedInTheLibrary(t *testing.T, j Job) (e *Engine, u *updates, file string) {
	t.Helper()
	if raceEnabled {
		t.Skip("gopeed v1.9.3 has internal data races in every real HTTP transfer; see startSlow")
	}
	dir, state := t.TempDir(), t.TempDir()
	u = &updates{}
	e, err := Open(dir, state, u.add)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.Close() })
	e.Start(j)
	waitUntil(t, "the first megabyte", func() bool { return u.loaded() >= 1<<20 })
	// The library stops its connections and reports the write that failed.
	// A pause stands in for the stop; its own record is not what is checked.
	e.mu.Lock()
	gid := e.toGopeed[j.TaskID]
	e.mu.Unlock()
	e.Pause(j.TaskID)
	waitUntil(t, "the transfer stopping", func() bool { return u.last().Status == core.StatusPaused })
	task := e.d.GetTask(gid)
	task.Status = base.DownloadStatusError
	e.onEvent(&download.Event{Key: download.EventKeyError, Task: task, Err: errors.New("write big.bin: no space left on device")})

	last := u.last()
	if last.Status != core.StatusError || last.File == "" {
		t.Fatalf("reported %+v, want the failure with its file", last)
	}
	if !e.Holds(j.TaskID) || !e.Resumes(j.TaskID, last.File) {
		t.Fatal("the engine does not carry on with the failed transfer's file")
	}
	return e, u, last.File
}

func (u *updates) count() int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return len(u.list)
}

// A half file deleted by hand after the failure is not carried on: the next
// start begins afresh rather than failing on the missing file every time.
func TestACutOffDownloadWhoseFileWasDeletedStartsOver(t *testing.T) {
	t.Parallel()
	o, e, u, j, file, _, _ := failedPartWay(t)
	t.Cleanup(func() { e.Close() })
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if e.Resumes(j.TaskID, file) {
		t.Error("the engine says it carries on with a file that is gone")
	}
	o.status.Store(0)
	before := u.count()
	e.Start(j)
	waitUntil(t, "the download settling", func() bool { return settledSince(u, before) })
	if last := u.last(); last.Status != core.StatusDone {
		t.Fatalf("settled as %s (%s), want done", last.Status, last.Err)
	}
	got, err := os.ReadFile(u.last().File)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, o.data) {
		t.Errorf("the finished file (%d bytes) is not what the origin served (%d bytes)", len(got), len(o.data))
	}
}

// A half file replaced by hand is somebody's own file: the next start leaves
// it where it is and downloads beside it.
func TestACutOffDownloadLeavesAFileReplacedByHandAlone(t *testing.T) {
	t.Parallel()
	o, e, u, j, file, _, _ := failedPartWay(t)
	t.Cleanup(func() { e.Close() })
	own := []byte("a file somebody put here by hand")
	if err := os.WriteFile(file, own, 0o644); err != nil {
		t.Fatal(err)
	}
	o.status.Store(0)
	j.Collision = collide.Rename
	before := u.count()
	e.Start(j)
	waitUntil(t, "the download settling", func() bool { return settledSince(u, before) })
	if last := u.last(); last.Status != core.StatusDone {
		t.Fatalf("settled as %s (%s), want done", last.Status, last.Err)
	}
	if got, err := os.ReadFile(file); err != nil || !bytes.Equal(got, own) {
		t.Errorf("the file put there by hand is gone or changed (%v)", err)
	}
}

// probing starts j on a fresh link and returns once the start is checking
// that link, held there until the returned func lets it go on.
func probing(t *testing.T, o *slowOrigin, e *Engine, j Job) (Job, func()) {
	t.Helper()
	o.status.Store(0)
	gate := make(chan struct{})
	o.mu.Lock()
	o.gate = gate
	asked := len(o.ranges)
	o.mu.Unlock()
	fresh := j
	fresh.URL = o.srv.URL + "/big.bin?link=2"
	e.Start(fresh)
	waitUntil(t, "the probe of the fresh link", func() bool {
		o.mu.Lock()
		defer o.mu.Unlock()
		return slices.Contains(o.ranges[asked:], "bytes=0-0")
	})
	return fresh, func() {
		o.mu.Lock()
		o.gate = nil
		o.mu.Unlock()
		close(gate)
	}
}

// mendRunning reports whether the task's mend has a run under way.
func mendRunning(e *Engine, taskID string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	m := e.mends[taskID]
	return m != nil && m.cancel != nil
}

// A pause while the next start checks the fresh link holds the download: it
// does not go on and finish.
func TestAPauseWhileACutOffDownloadChecksItsLinkHoldsIt(t *testing.T) {
	t.Parallel()
	o, e, u, j, file, _, _ := failedPartWay(t)
	t.Cleanup(func() { e.Close() })
	_, release := probing(t, o, e, j)
	before := u.count()
	e.Pause(j.TaskID)
	release()
	time.Sleep(time.Second)
	if mendRunning(e, j.TaskID) || settledSince(u, before) {
		t.Fatalf("the paused download went on (last %+v)", u.last())
	}
	if !e.Holds(j.TaskID) {
		t.Fatal("the paused download let go of its bytes")
	}
	e.Resume(j.TaskID)
	waitUntil(t, "the download settling", func() bool { return settledSince(u, before) })
	if last := u.last(); last.Status != core.StatusDone {
		t.Fatalf("settled as %s (%s), want done", last.Status, last.Err)
	}
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, o.data) {
		t.Errorf("the finished file (%d bytes) is not what the origin served (%d bytes)", len(got), len(o.data))
	}
}

// A pause and a resume while the next start checks the fresh link carry the
// download on once, not in two runs writing the same file.
func TestAPauseAndResumeWhileACutOffDownloadChecksItsLinkRunsItOnce(t *testing.T) {
	t.Parallel()
	o, e, u, j, file, _, _ := failedPartWay(t)
	t.Cleanup(func() { e.Close() })
	_, release := probing(t, o, e, j)
	before := u.count()
	e.Pause(j.TaskID)
	e.Resume(j.TaskID)
	release()
	waitUntil(t, "the download settling", func() bool { return settledSince(u, before) })
	time.Sleep(time.Second)
	u.mu.Lock()
	var done int
	for _, up := range u.list[before:] {
		if up.Status == core.StatusDone {
			done++
		}
	}
	u.mu.Unlock()
	if done != 1 {
		t.Errorf("the download finished %d times, want once", done)
	}
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, o.data) {
		t.Errorf("the finished file (%d bytes) is not what the origin served (%d bytes)", len(got), len(o.data))
	}
}

// A mend that fails because the file on the server is not the one the
// download began with keeps nothing for the next start.
func TestAMendThatFindsTheFileChangedKeepsNothing(t *testing.T) {
	t.Parallel()
	o, e, u, j, _, _, state := failedPartWay(t)
	t.Cleanup(func() { e.Close() })
	o.status.Store(0)
	o.total.Store(int64(len(o.data)) + 1)
	before := u.count()
	e.mu.Lock()
	m := e.mends[j.TaskID]
	m.failed = false
	e.runMendLocked(j.TaskID, m)
	e.mu.Unlock()
	waitUntil(t, "the mend settling", func() bool { return settledSince(u, before) })
	if last := u.last(); last.Status != core.StatusError {
		t.Fatalf("settled as %s, want the failure", last.Status)
	}
	if e.Holds(j.TaskID) {
		t.Error("the engine holds the bytes of a file that changed on the server")
	}
	if kept, _ := filepath.Glob(filepath.Join(state, "*.json")); len(kept) != 0 {
		t.Errorf("the state folder still holds %d records", len(kept))
	}
}

// A mend still under way when it is paused or the engine shuts down keeps the
// transfer for after a restart, as a failed one does: the library calls the
// transfer finished, so nothing else writes its record.
func TestAMendStoppedBeforeARestartCarriesOnAfterIt(t *testing.T) {
	t.Parallel()
	for name, stop := range map[string]func(e *Engine, u *updates, taskID string){
		"a pause": func(e *Engine, u *updates, taskID string) {
			e.Pause(taskID)
			waitUntil(t, "the mend stopping", func() bool { return !mendRunning(e, taskID) })
		},
		"a shutdown": func(*Engine, *updates, string) {},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if raceEnabled {
				t.Skip("gopeed v1.9.3 has internal data races in every real HTTP transfer; see startSlow")
			}
			o := newSlowOrigin(t, 16<<20)
			dir, state := t.TempDir(), t.TempDir()
			relinking := make(chan struct{}, 1)
			j := Job{TaskID: "t1", URL: o.srv.URL + "/big.bin?link=1", Conns: 4, Relink: func(ctx context.Context) (string, error) {
				select {
				case relinking <- struct{}{}:
				default:
				}
				<-ctx.Done()
				return "", ctx.Err()
			}}
			u := &updates{}
			e, err := Open(dir, state, u.add)
			if err != nil {
				t.Fatal(err)
			}
			e.Start(j)
			waitUntil(t, "the first megabyte", func() bool { return u.loaded() >= 1<<20 })
			o.status.Store(http.StatusForbidden)
			o.srv.CloseClientConnections()
			select {
			case <-relinking:
			case <-time.After(30 * time.Second):
				t.Fatal("the mend never asked for a fresh link")
			}
			file := u.last().File
			stop(e, u, j.TaskID)
			if err := e.Close(); err != nil {
				t.Fatal(err)
			}

			e, u = restarted(t, dir, state)
			if !e.Resumes(j.TaskID, file) {
				t.Fatal("the restarted engine does not carry on with the mended download's file")
			}
			j.Relink = nil
			carriedOnFrom(t, o, e, u, j, file)
		})
	}
}

func TestARecordTheKeyDoesNotOpenIsKept(t *testing.T) {
	key, err := appkey.Generate()
	if err != nil {
		t.Fatal(err)
	}
	other, err := appkey.Generate()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sealed.Use(nil, false) })
	sealed.Use(key, true)
	state := t.TempDir()
	record := filepath.Join(state, "g1.json")
	if err := sealed.WriteFile(record, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	sealed.Use(other, true)
	if e, err := Open(t.TempDir(), state, (&updates{}).add); !errors.Is(err, appkey.ErrWrongKey) {
		if err == nil {
			e.Close()
		}
		t.Errorf("Open = %v, want ErrWrongKey", err)
	}
	if _, err := os.Stat(record); err != nil {
		t.Errorf("the record is gone: %v", err)
	}
}

// A half file deleted while its download is paused is not carried on either:
// the library would make an empty one of the full size, fetch only what it had
// not counted yet, and call a file with holes in it done.
func TestAPausedDownloadWhoseFileWasDeletedStartsOver(t *testing.T) {
	t.Parallel()
	if raceEnabled {
		t.Skip("gopeed v1.9.3 has internal data races in every real HTTP transfer; see startSlow")
	}
	o := newSlowOrigin(t, 16<<20)
	u := &updates{}
	e, err := Open(t.TempDir(), t.TempDir(), u.add)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.Close() })
	j := Job{TaskID: "t1", URL: o.srv.URL + "/big.bin", Conns: 4}
	e.Start(j)
	waitUntil(t, "the first megabyte", func() bool { return u.loaded() >= 1<<20 })
	e.Pause(j.TaskID)
	waitUntil(t, "the pause", func() bool { return u.last().Status == core.StatusPaused })
	if err := os.Remove(u.last().File); err != nil {
		t.Fatal(err)
	}
	before := u.count()
	e.Resume(j.TaskID)
	waitUntil(t, "the download settling", func() bool { return settledSince(u, before) })
	if last := u.last(); last.Status != core.StatusDone {
		t.Fatalf("settled as %s (%s), want done", last.Status, last.Err)
	}
	got, err := os.ReadFile(u.last().File)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, o.data) {
		t.Errorf("the finished file (%d bytes) is not what the origin served (%d bytes)", len(got), len(o.data))
	}
}

// The library counts what it has every half second, so a download paused before
// that has bytes it reports none of.
func TestADownloadPausedBeforeItsFirstCountStartsOverWithoutItsFile(t *testing.T) {
	t.Parallel()
	if raceEnabled {
		t.Skip("gopeed v1.9.3 has internal data races in every real HTTP transfer; see startSlow")
	}
	o := newSlowOrigin(t, 4<<20)
	u := &updates{}
	dir := t.TempDir()
	e, err := New(dir, u.add)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.Close() })
	file := filepath.Join(dir, "f.bin")
	e.Start(Job{TaskID: "t1", URL: o.srv.URL + "/f.bin", Conns: 4, Dir: dir})
	waitUntil(t, "the file", func() bool { return wholeFile(file, 4<<20) })
	e.Pause("t1")
	waitUntil(t, "the pause", func() bool { return u.last().Status == core.StatusPaused })
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	before := u.count()
	e.Resume("t1")
	waitUntil(t, "the download settling", func() bool { return settledSince(u, before) })
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, o.data) {
		t.Error("the finished file is not what the origin served")
	}
}
