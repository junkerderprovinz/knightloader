package app

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

// A name the caller asked for is the file name from the start, so the engine
// job is built with it. Renaming after the download is too late for a watcher
// that files the finished file first, and the hoster's shorter name for the
// same link must not be what lands on disk.
func TestARequestedNameGoesOnTheJob(t *testing.T) {
	a := newQueueApp(t)
	task := &core.Task{
		ID:       "received",
		URL:      "https://k2s.cc/file/0123456789abc/short.mp4.html/tag/forum",
		Name:     "Long received name.mp4",
		Filename: "Long received name.mp4",
		Status:   core.StatusRunning,
		Enabled:  true,
		Resolver: "keep2share",
	}
	a.mu.Lock()
	a.tasks[task.ID] = task
	a.active[task.ID] = true
	a.mu.Unlock()

	// What the hoster's backend reports when it unlocks the link.
	a.onUpdate(task.ID, core.Update{Status: core.StatusRunning, Name: "short.mp4", Size: 10})

	live := liveTask(a, task.ID)
	a.mu.Lock()
	job := a.engineJobLocked(&live, a.Settings.Get(), "https://cdn.example/x", nil, 1)
	a.mu.Unlock()
	if job.Name != "Long received name.mp4" {
		t.Errorf("the job writes under %q, want the requested name", job.Name)
	}
}

// Without a requested name the job keeps no name of its own, as before this
// change: the direct link names the file. A backend that reports a name while
// unlocking, as a debrid does, must not pin the engine to it.
func TestAPlainLinkLeavesTheNameToTheDirectLink(t *testing.T) {
	a := newQueueApp(t)
	task := &core.Task{
		ID:       "plain",
		URL:      "https://hoster.example/file/abc",
		Name:     "https://hoster.example/file/abc",
		Status:   core.StatusRunning,
		Enabled:  true,
		Resolver: "fakedebrid",
	}
	a.mu.Lock()
	a.tasks[task.ID] = task
	a.active[task.ID] = true
	a.mu.Unlock()

	a.onUpdate(task.ID, core.Update{Status: core.StatusRunning, Name: "set.part3.rar", Size: 10})

	live := liveTask(a, task.ID)
	a.mu.Lock()
	job := a.engineJobLocked(&live, a.Settings.Get(), "https://cdn.example/film.mkv", nil, 1)
	a.mu.Unlock()
	if job.Name != "" {
		t.Errorf("the job is pinned to %q, want the direct link's own name", job.Name)
	}
}

// A name a container or a watched list brought is stored as the file name
// while the link is staged, so it survives the hoster's shorter answer and
// the engine writes it from the start.
func TestAResolvedNameIsStoredAsTheFileName(t *testing.T) {
	a := newQueueApp(t)
	tasks := a.stageResolvedLinks([]resolver.Result{{
		DirectURL: "https://unsupported.example/file/Long.Name.mp4",
		Name:      "Long.Name.mp4",
		Size:      42,
	}}, intake{pkg: "a pack", origin: OriginContainer})
	if len(tasks) != 1 {
		t.Fatalf("staging made %d tasks, want 1", len(tasks))
	}
	if got := tasks[0].Filename; got != "Long.Name.mp4" {
		t.Errorf("the staged file name is %q, want the name the link brought", got)
	}
}

// The engine now writes the requested name from the start, so a finished
// download is often already where the rename would put it. That is not an
// error, even when the row's name was replaced by the hoster's on the way.
func TestAFinishedDownloadAlreadyUnderTheRequestedNameNeedsNoRename(t *testing.T) {
	a := newQueueApp(t)
	dir := a.defaultDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "Long received name.mp4")
	if err := os.WriteFile(file, []byte("payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	task := &core.Task{
		ID:       "already",
		URL:      "https://hoster.example/file/abc",
		Name:     "short.mp4",
		Filename: "Long received name.mp4",
		File:     file,
		Status:   core.StatusDone,
		Enabled:  true,
	}
	a.mu.Lock()
	a.tasks[task.ID] = task
	err := a.renameFinishedLocked(task)
	a.mu.Unlock()
	if err != nil {
		t.Errorf("renaming a file already under its name failed: %v", err)
	}
	if task.File != file {
		t.Errorf("the task records %q, want the file left where it is", task.File)
	}
}

// The whole path of a Keep2Share-shaped download: the backend reports a
// shorter name of its own, the direct link has another one, and the file still
// lands under the name the caller asked for. No rename is left for a watcher
// to beat.
func TestARequestedNameIsWhatTheEngineWrites(t *testing.T) {
	if raceEnabled {
		t.Skip("gopeed v1.9.3 races on a task's status when a real transfer starts")
	}
	a, dir := newRuleApp(t, func(s *settings.Settings, _ string) { s.MaxConcurrent, s.MaxPerHost = 4, 4 })
	body := bytes.Repeat([]byte("a long download "), 4096)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "short.mp4", time.Time{}, bytes.NewReader(body))
	}))
	defer srv.Close()
	wireDebrid(a, fakeDebrid{url: srv.URL + "/short.mp4", size: int64(len(body)), unlocks: new(atomic.Int32)})

	live := debridTask(t, a, core.Task{Name: "Long received name.mp4", Filename: "Long received name.mp4", Size: int64(len(body))})
	if live.Status != core.StatusDone {
		t.Fatalf("the download ended %q: %s", live.Status, live.Error)
	}
	want := filepath.Join(dir, "Long received name.mp4")
	if live.File != want {
		t.Errorf("the download was written to %s, want %s", live.File, want)
	}
	if got, err := os.ReadFile(want); err != nil || !bytes.Equal(got, body) {
		t.Errorf("%s holds %d bytes, %v; want the download", want, len(got), err)
	}
}
