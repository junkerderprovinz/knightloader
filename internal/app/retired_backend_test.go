package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
)

func TestADownloadOnTheRetiredBackendComesBackFailedWithItsReason(t *testing.T) {
	dir := t.TempDir()
	storeBefore(t, dir,
		core.Task{ID: "waiting", URL: "https://hoster.example/a", Name: "a.bin", Resolver: retiredBackend, Status: core.StatusQueued, Enabled: true, CreatedAt: time.Now()},
		core.Task{ID: "running", URL: "https://hoster.example/b", Name: "b.bin", Resolver: retiredBackend, Status: core.StatusRunning, Loaded: 40, Enabled: true, CreatedAt: time.Now()},
		core.Task{ID: "paused", URL: "https://hoster.example/c", Name: "c.bin", Resolver: retiredBackend, Status: core.StatusPaused, Enabled: true, CreatedAt: time.Now()},
		core.Task{ID: "failed", URL: "https://hoster.example/d", Name: "d.bin", Resolver: retiredBackend, Status: core.StatusError, ErrorCode: "jdCaptcha", Enabled: true, CreatedAt: time.Now()},
	)
	a, err := newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })

	for _, id := range []string{"waiting", "running", "paused", "failed"} {
		got := liveTask(a, id)
		if got.Status != core.StatusError || got.ErrorCode != core.CodeBackendRetired || got.Error == "" {
			t.Errorf("%s comes back as %s with code %q and %q, want failed with %q and a sentence", id, got.Status, got.ErrorCode, got.Error, core.CodeBackendRetired)
		}
		if got.Resolver != "" {
			t.Errorf("%s still names the retired backend %q, so a retry would not find a new one", id, got.Resolver)
		}
	}
	a.mu.Lock()
	queued := slices.ContainsFunc(a.queue, func(id string) bool { return id == "waiting" || id == "running" })
	a.mu.Unlock()
	if queued {
		t.Error("a download of the retired backend went back into the queue")
	}
}

func TestACollectedLinkOfTheRetiredBackendStaysCollectedForAnotherBackend(t *testing.T) {
	dir := t.TempDir()
	storeBefore(t, dir,
		core.Task{ID: "staged", URL: "https://hoster.example/a", Name: "a.bin", Resolver: retiredBackend, Status: core.StatusCollected, Enabled: true, CreatedAt: time.Now()},
	)
	a, err := newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })

	if got := liveTask(a, "staged"); got.Status != core.StatusCollected || got.Resolver != "" || got.ErrorCode != "" {
		t.Errorf("the collected link comes back as %s on %q with code %q, want it collected with no backend yet", got.Status, got.Resolver, got.ErrorCode)
	}
}

func TestAFinishedDownloadOfTheRetiredBackendStaysAsItWas(t *testing.T) {
	dir := t.TempDir()
	storeBefore(t, dir,
		core.Task{ID: "done", URL: "https://hoster.example/a", Name: "a.bin", Resolver: retiredBackend, Status: core.StatusDone, Enabled: true, CreatedAt: time.Now()},
	)
	a, err := newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })

	if got := liveTask(a, "done"); got.Status != core.StatusDone || got.ErrorCode != "" {
		t.Errorf("the finished download comes back as %s with code %q, want it left done", got.Status, got.ErrorCode)
	}
}

func TestTheRetiredBackendsFolderIsRemovedAndNothingBesideIt(t *testing.T) {
	dir := t.TempDir()
	left := filepath.Join(dir, retiredBackendDir, "cfg")
	if err := os.MkdirAll(left, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(left, "settings.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(dir, "jdk-notes.txt")
	if err := os.WriteFile(keep, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}

	removeRetiredBackendDir(dir)

	if _, err := os.Stat(filepath.Join(dir, retiredBackendDir)); !os.IsNotExist(err) {
		t.Errorf("the retired backend's folder is still there: %v", err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Errorf("a file beside the folder went too: %v", err)
	}
}

func TestADataFolderWithoutTheRetiredBackendsFolderIsLeftAlone(t *testing.T) {
	dir := t.TempDir()
	removeRetiredBackendDir(dir)
	if _, err := os.Stat(dir); err != nil {
		t.Errorf("the data folder itself is gone: %v", err)
	}
}
