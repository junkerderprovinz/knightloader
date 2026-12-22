package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/collide"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/extract"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

func waitingOn(a *App, id string) core.Task {
	a.mu.Lock()
	defer a.mu.Unlock()
	return *a.tasks[id]
}

func TestAskHoldsTheDownloadAndDescribesTheFileInItsWay(t *testing.T) {
	t.Parallel()
	a, stub, dir := delegated(t, collide.Ask)
	when := time.Date(2026, 12, 7, 21, 41, 0, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(dir, "clash.bin"), when, when); err != nil {
		t.Fatal(err)
	}

	dispatchOne(a, "c1", "https://elsewhere.example/clash.bin")
	expectNone(t, stub.got)

	got := waitingOn(a, "c1")
	if got.Status != core.StatusQueued || got.Waiting != core.WaitingConflict {
		t.Fatalf("status %q, waiting %q; want it queued and waiting on the conflict", got.Status, got.Waiting)
	}
	want := core.Conflict{Path: filepath.Join(dir, "clash.bin"), Size: int64(len("already here")), Modified: when, BothName: "clash (2).bin"}
	if got.Conflict == nil || *got.Conflict != want {
		t.Fatalf("conflict = %+v, want %+v", got.Conflict, want)
	}
}

func TestACategoryThatAsksOverridesTheInstanceRule(t *testing.T) {
	t.Parallel()
	a, stub, dir := delegated(t, collide.Rename)
	if _, err := a.ApplySettings(settings.Settings{
		MaxConcurrent: 4, MaxPerHost: 4, DownloadDir: dir,
		CollisionPolicy: string(collide.Rename),
		Categories:      []settings.Category{{ID: "filme", Name: "Filme", Collision: string(collide.Ask)}},
	}); err != nil {
		t.Fatal(err)
	}
	task := &core.Task{
		ID: "c2", URL: "https://elsewhere.example/clash.bin", Name: "clash.bin", Resolver: "elsewhere",
		Status: core.StatusQueued, Enabled: true, Category: "filme",
	}
	a.mu.Lock()
	a.tasks[task.ID] = task
	a.queue = append(a.queue, task.ID)
	a.dispatchLocked()
	a.mu.Unlock()
	expectNone(t, stub.got)

	if got := waitingOn(a, "c2"); got.Waiting != core.WaitingConflict {
		t.Fatalf("waiting %q, want the category's question asked", got.Waiting)
	}
}

func TestAskStartsADownloadWithNothingInItsWay(t *testing.T) {
	t.Parallel()
	a, stub, dir := delegated(t, collide.Ask)
	if err := os.Remove(filepath.Join(dir, "clash.bin")); err != nil {
		t.Fatal(err)
	}

	dispatchOne(a, "c3", "https://elsewhere.example/clash.bin")
	collect(t, stub.got, 1)
	if got := waitingOn(a, "c3"); got.Conflict != nil {
		t.Errorf("conflict = %+v for a download that started", got.Conflict)
	}
}

func TestKeepingTheExistingFileFinishesTheDownloadWithoutWriting(t *testing.T) {
	t.Parallel()
	a, stub, dir := delegated(t, collide.Ask)
	dispatchOne(a, "c4", "https://elsewhere.example/clash.bin")

	if err := a.ResolveConflict("c4", KeepExisting); err != nil {
		t.Fatal(err)
	}
	expectNone(t, stub.got)

	got := waitingOn(a, "c4")
	if got.Status != core.StatusDone || got.ErrorCode != "" || got.Error != "" {
		t.Fatalf("status %q, code %q, error %q; want it done, since keeping the file was a choice", got.Status, got.ErrorCode, got.Error)
	}
	if size := int64(len("already here")); got.Size != size || got.Loaded != size {
		t.Errorf("size %d, loaded %d; want both %d, the file that was kept", got.Size, got.Loaded, size)
	}
	if got.Waiting != core.WaitingNone || got.Conflict != nil {
		t.Errorf("waiting %q, conflict %+v; the question is answered", got.Waiting, got.Conflict)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "clash.bin")); err != nil || string(b) != "already here" {
		t.Errorf("the file that was kept reads %q, %v", b, err)
	}

	// The file was there before the download, so removing the row with its
	// files leaves it.
	a.Remove("c4", true)
	if _, err := os.Stat(filepath.Join(dir, "clash.bin")); err != nil {
		t.Errorf("removing the download took the kept file: %v", err)
	}
}

func TestKeepingTheNewDownloadTrashesTheFileAndStarts(t *testing.T) {
	t.Parallel()
	a, stub, dir := delegated(t, collide.Ask)
	dispatchOne(a, "c5", "https://elsewhere.example/clash.bin")

	if err := a.ResolveConflict("c5", KeepNew); err != nil {
		t.Fatal(err)
	}
	collect(t, stub.got, 1)

	if _, err := os.Stat(filepath.Join(dir, "clash.bin")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the replaced file is still there: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, extract.TrashName, "clash.bin")); err != nil || string(b) != "already here" {
		t.Errorf("the replaced file in the trash reads %q, %v", b, err)
	}
	if got := waitingOn(a, "c5"); got.Collision != string(collide.Overwrite) {
		t.Errorf("collision = %q, want the engine told to overwrite", got.Collision)
	}
}

func TestKeepingBothStartsTheDownloadUnderANumberedName(t *testing.T) {
	t.Parallel()
	a, stub, dir := delegated(t, collide.Ask)
	dispatchOne(a, "c6", "https://elsewhere.example/clash.bin")

	if err := a.ResolveConflict("c6", KeepBoth); err != nil {
		t.Fatal(err)
	}
	collect(t, stub.got, 1)

	if _, err := os.Stat(filepath.Join(dir, "clash.bin")); err != nil {
		t.Errorf("the existing file is gone: %v", err)
	}
	a.mu.Lock()
	job := a.engineJobLocked(a.tasks["c6"], a.Settings.Get(), "https://elsewhere.example/clash.bin", nil, 1)
	a.mu.Unlock()
	if job.Collision != collide.Rename {
		t.Errorf("the engine would run under %q, want rename", job.Collision)
	}
}

func TestAnAnswerNeedsAWaitingDownloadAndAKnownChoice(t *testing.T) {
	t.Parallel()
	a, _, dir := delegated(t, collide.Ask)
	dispatchOne(a, "c7", "https://elsewhere.example/clash.bin")

	if err := a.ResolveConflict("c7", "neither"); !errors.Is(err, ErrUnknownAnswer) {
		t.Errorf("an unknown answer gave %v", err)
	}
	if err := a.ResolveConflict("nobody", KeepBoth); !errors.Is(err, ErrNoConflict) {
		t.Errorf("an answer for no task gave %v", err)
	}
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(dir, "clash.bin"), later, later); err != nil {
		t.Fatal(err)
	}
	if err := a.ResolveConflict("c7", KeepNew); !errors.Is(err, ErrConflictChanged) {
		t.Errorf("an answer about a file that changed since gave %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "clash.bin")); err != nil {
		t.Errorf("the changed file was removed: %v", err)
	}
}

func TestABackendThatMeetsTheFileUnderAskSendsTheDownloadBackToAsk(t *testing.T) {
	t.Parallel()
	a, stub, dir := delegated(t, collide.Ask)
	// No name yet, as for a link whose server names the file.
	url := "https://elsewhere.example/clash.bin"
	task := &core.Task{ID: "c8", URL: url, Name: url, Resolver: "elsewhere", Status: core.StatusQueued, Enabled: true}
	a.mu.Lock()
	a.tasks[task.ID] = task
	a.queue = append(a.queue, task.ID)
	a.dispatchLocked()
	a.mu.Unlock()
	collect(t, stub.got, 1)

	a.onUpdate("c8", core.Update{
		Status: core.StatusError,
		Name:   "clash.bin",
		Err:    "collide: " + filepath.Join(dir, "clash.bin") + ": " + collide.ErrNeedsDecision.Error(),
		Code:   core.CodeFileExists,
		Params: map[string]string{"file": "clash.bin"},
	})

	got := waitingOn(a, "c8")
	if got.Status != core.StatusQueued || got.Waiting != core.WaitingConflict || got.Conflict == nil {
		t.Fatalf("status %q, waiting %q, conflict %+v; want it back in the queue asking", got.Status, got.Waiting, got.Conflict)
	}
	if got.ErrorCode != "" {
		t.Errorf("error code %q stayed on a download that only waits", got.ErrorCode)
	}
}

// A backend that names its own files, such as TorBox, is told the numbered name
// to write once the answer was to keep both.
func TestKeepingBothGivesABackendThatNamesItsFilesTheNextFreeName(t *testing.T) {
	t.Parallel()
	a, stub, dir := delegated(t, collide.Ask)
	if err := os.WriteFile(filepath.Join(dir, "clash (2).bin"), []byte("also here"), 0o644); err != nil {
		t.Fatal(err)
	}
	dispatchOne(a, "c9", "https://elsewhere.example/clash.bin")
	if name, ok := a.freeName("c9", "clash.bin"); ok {
		t.Errorf("freeName = %q before any answer, want nothing renamed", name)
	}

	if err := a.ResolveConflict("c9", KeepBoth); err != nil {
		t.Fatal(err)
	}
	collect(t, stub.got, 1)

	if name, ok := a.freeName("c9", "clash.bin"); !ok || name != "clash (3).bin" {
		t.Errorf("freeName = %q, %v; want clash (3).bin", name, ok)
	}
}
