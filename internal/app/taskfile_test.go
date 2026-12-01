package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/collide"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/extract/extracttest"
	"github.com/junkerderprovinz/knightloader/internal/resolver/debrid"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

// delegatedFileApp wires the "elsewhere" backend (see collision_policy_test.go)
// and returns the app, the backend and the download folder.
func delegatedFileApp(t *testing.T) (*App, *stubBackend, string) {
	t.Helper()
	a, dir := newRuleApp(t, func(s *settings.Settings, _ string) { s.MaxConcurrent, s.MaxPerHost = 4, 4 })
	stub := &stubBackend{got: make(chan string, 4)}
	a.bmu.Lock()
	a.debrid["elsewhere"] = stub
	a.bmu.Unlock()
	a.Registry.Register(elsewhereResolver{})
	return a, stub, dir
}

// queueTask puts a task in the wait queue and runs one dispatch pass.
func queueTask(a *App, task *core.Task) {
	a.mu.Lock()
	a.tasks[task.ID] = task
	a.queue = append(a.queue, task.ID)
	a.dispatchLocked()
	a.mu.Unlock()
}

// fileBytes writes n bytes of zeros, which is what the download library leaves
// of a transfer that died before its first byte: the whole length reserved.
func fileBytes(t *testing.T, path string, n int) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, n), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func fileExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// The library has forgotten the transfer after a restart, so the file it
// half-wrote is still under the task's name. Left there, the new attempt is
// written beside it as "set.part3 (1).rar" and the set is read from the wrong
// file.
func TestANewAttemptDeletesTheFileItsLastAttemptLeft(t *testing.T) {
	a, stub, dir := delegatedFileApp(t)
	partial := fileBytes(t, filepath.Join(dir, "set.part3.rar"), 2048)

	queueTask(a, &core.Task{
		ID: "1", URL: "https://elsewhere.example/set.part3.rar", Name: "set.part3.rar",
		Resolver: "elsewhere", Status: core.StatusQueued, Enabled: true, Size: 2048, File: partial,
	})
	collect(t, stub.got, 1)

	if fileExists(partial) {
		t.Error("the last attempt's file is still there, so the new one will be written beside it")
	}
	if got := liveTask(a, "1").File; got != "" {
		t.Errorf("the task still records %q; the new attempt reports its own file", got)
	}
}

// A path another task recorded is that task's file, however the two came to
// share a name.
func TestAFileAnotherTaskRecordedIsNotDeleted(t *testing.T) {
	a, stub, dir := delegatedFileApp(t)
	shared := fileBytes(t, filepath.Join(dir, "film.mkv"), 2048)
	a.mu.Lock()
	a.tasks["2"] = &core.Task{
		ID: "2", URL: "https://elsewhere.example/mirror/film.mkv", Name: "film.mkv",
		Status: core.StatusDone, Enabled: true, Size: 2048, File: shared,
	}
	a.mu.Unlock()

	queueTask(a, &core.Task{
		ID: "1", URL: "https://elsewhere.example/film.mkv", Name: "film.mkv",
		Resolver: "elsewhere", Status: core.StatusQueued, Enabled: true, Size: 2048, File: shared,
	})
	collect(t, stub.got, 1)

	if !fileExists(shared) {
		t.Error("a file another task recorded was deleted")
	}
}

// Skip turns a download down when somebody else's file has its name. The
// task's own leftover is not that, or a download interrupted once could never
// run again.
func TestSkipDoesNotRefuseATaskItsOwnLeftover(t *testing.T) {
	a, stub, dir := delegated(t, collide.Skip)
	own := filepath.Join(dir, "clash.bin")

	queueTask(a, &core.Task{
		ID: "d1", URL: "https://elsewhere.example/clash.bin", Name: "clash.bin", Resolver: "elsewhere",
		Status: core.StatusQueued, Enabled: true, Size: int64(len("already here")), File: own,
	})
	collect(t, stub.got, 1)

	if live := liveTask(a, "d1"); live.Status == core.StatusError {
		t.Fatalf("the task was refused over its own leftover: %s", live.Error)
	}
	if fileExists(own) {
		t.Error("the leftover is still there, so the new attempt will be written beside it")
	}
}

// A file at the recorded path that is not the size the task was writing is
// not its leftover, so Skip treats it like any other file in the way.
func TestSkipRefusesAFileAtTheRecordedPathOfAnotherSize(t *testing.T) {
	a, stub, dir := delegated(t, collide.Skip)
	theirs := filepath.Join(dir, "clash.bin")

	queueTask(a, &core.Task{
		ID: "d1", URL: "https://elsewhere.example/clash.bin", Name: "clash.bin", Resolver: "elsewhere",
		Status: core.StatusQueued, Enabled: true, Size: 2048, File: theirs,
	})

	expectNone(t, stub.got)
	if live := liveTask(a, "d1"); live.Status != core.StatusError || !strings.Contains(live.Error, "already exists") {
		t.Errorf("the task ended %q (%s), want it refused", live.Status, live.Error)
	}
	if got, err := os.ReadFile(theirs); err != nil || string(got) != "already here" {
		t.Errorf("clash.bin = %q, %v; it was never the task's", got, err)
	}
}

// The library reserves the whole length up front, so a file of any other size
// at the recorded path is not the one this task was writing.
func TestAFileOfAnotherSizeAtTheRecordedPathIsNotDeleted(t *testing.T) {
	a, stub, dir := delegatedFileApp(t)
	theirs := fileBytes(t, filepath.Join(dir, "film.mkv"), 100)

	queueTask(a, &core.Task{
		ID: "1", URL: "https://elsewhere.example/film.mkv", Name: "film.mkv",
		Resolver: "elsewhere", Status: core.StatusQueued, Enabled: true, Size: 2048, File: theirs,
	})
	collect(t, stub.got, 1)

	if !fileExists(theirs) {
		t.Error("a file that is not the size this task was writing was deleted")
	}
}

// The task keeps the name it resolved, which set detection keys on, and learns
// where its bytes really are, and both survive the next restart.
func TestTheFileABackendReportsIsRecordedAndSaved(t *testing.T) {
	a := newQueueApp(t)
	written := filepath.Join(t.TempDir(), "set.part3 (1).rar")
	a.mu.Lock()
	a.tasks["1"] = &core.Task{ID: "1", URL: "https://host.example/set.part3.rar", Name: "set.part3.rar", Status: core.StatusRunning, Enabled: true}
	a.active["1"] = true
	a.mu.Unlock()

	a.onUpdate("1", core.Update{Status: core.StatusRunning, Loaded: 10, File: written})

	live := liveTask(a, "1")
	if live.File != written || live.Name != "set.part3.rar" {
		t.Fatalf("the task reads name %q, file %q; want set.part3.rar and %q", live.Name, live.File, written)
	}
	all, err := a.Store.All()
	if err != nil {
		t.Fatal(err)
	}
	for _, saved := range all {
		if saved.ID == "1" && saved.File != written {
			t.Errorf("the stored task records %q, want %q", saved.File, written)
		}
	}
}

// Removing a download together with its files has to reach the file after a
// restart too, when the library has forgotten the transfer.
func TestRemovingWithFilesDeletesTheFileTheTaskRecorded(t *testing.T) {
	a, _, dir := delegatedFileApp(t)
	mine := fileBytes(t, filepath.Join(dir, "film (1).mkv"), 2048)
	theirs := fileBytes(t, filepath.Join(dir, "film.mkv"), 2048)
	a.mu.Lock()
	a.tasks["1"] = &core.Task{
		ID: "1", URL: "https://elsewhere.example/film.mkv", Name: "film.mkv", Resolver: "elsewhere",
		Status: core.StatusDone, Enabled: true, Size: 2048, File: mine,
	}
	a.mu.Unlock()

	a.Remove("1", true)

	if fileExists(mine) {
		t.Error("the task's own file survived a removal with files")
	}
	if !fileExists(theirs) {
		t.Error("the file under the task's name was deleted, and it was never the task's")
	}
}

// sharedFileTasks records one file on two tasks under two spellings of its
// path and removes the first with its files.
func sharedFileTasks(t *testing.T, a *App, mine, theirs string) {
	t.Helper()
	a.mu.Lock()
	a.tasks["1"] = &core.Task{
		ID: "1", URL: "https://elsewhere.example/film.mkv", Name: "film.mkv", Resolver: "elsewhere",
		Status: core.StatusDone, Enabled: true, Size: 2048, File: mine,
	}
	a.tasks["2"] = &core.Task{
		ID: "2", URL: "https://elsewhere.example/mirror/film.mkv", Name: "film.mkv", Resolver: "elsewhere",
		Status: core.StatusDone, Enabled: true, Size: 2048, File: theirs,
	}
	a.mu.Unlock()
	a.Remove("1", true)
}

// A folder reached through a symlink, or a bind mount, holds the same file
// under another path. The other task's file is the same one and stays.
func TestRemovingWithFilesSparesTheFileAnotherTaskReachesThroughALink(t *testing.T) {
	a, _, dir := delegatedFileApp(t)
	real := filepath.Join(dir, "real")
	file := fileBytes(t, filepath.Join(real, "film.mkv"), 2048)
	link := filepath.Join(dir, "link")
	if err := os.Symlink(real, link); err != nil {
		// Windows lets a symlink be made only with a privilege, and a
		// junction, which is the same to Go, without one.
		if out, jerr := exec.Command("cmd", "/c", "mklink", "/J", link, real).CombinedOutput(); runtime.GOOS != "windows" || jerr != nil {
			t.Skipf("this system cannot make a link: %v %s", err, out)
		}
	}

	sharedFileTasks(t, a, filepath.Join(link, "film.mkv"), file)

	if !fileExists(file) {
		t.Error("the file another task recorded through the real folder was deleted")
	}
}

// On a disk that ignores case, two spellings of one path are one file.
func TestRemovingWithFilesSparesTheFileAnotherTaskSpellsDifferently(t *testing.T) {
	a, _, dir := delegatedFileApp(t)
	file := fileBytes(t, filepath.Join(dir, "Film.mkv"), 2048)
	other := filepath.Join(dir, "film.mkv")
	if !fileExists(other) {
		t.Skip("this disk tells case apart, so the two spellings are two files")
	}

	sharedFileTasks(t, a, other, file)

	if !fileExists(file) {
		t.Error("the file another task recorded under another spelling was deleted")
	}
}

// An unpacked volume another row still claims under another spelling stays
// when the archive settings delete what was unpacked.
func TestAVolumeAnotherRowSpellsDifferentlyIsNotDisposable(t *testing.T) {
	a, _, dir := delegatedFileApp(t)
	file := fileBytes(t, filepath.Join(dir, "Set.rar"), 2048)
	other := filepath.Join(dir, "set.rar")
	if !fileExists(other) {
		t.Skip("this disk tells case apart, so the two spellings are two files")
	}
	a.mu.Lock()
	for id, f := range map[string]string{"1": file, "2": other} {
		a.tasks[id] = &core.Task{ID: id, URL: "https://elsewhere.example/" + id + "/set.rar", Name: "set.rar",
			Status: core.StatusDone, Enabled: true, Size: 2048, File: f}
	}
	a.mu.Unlock()

	if got := a.disposable([]string{file}); len(got) != 0 {
		t.Errorf("a volume two rows claim is disposable: %v", got)
	}
}

// Two names that only differ in case are two files on a disk that tells case
// apart, and the removed task's own file goes.
func TestRemovingWithFilesDeletesItsFileBesideOneSpelledDifferently(t *testing.T) {
	a, _, dir := delegatedFileApp(t)
	mine := fileBytes(t, filepath.Join(dir, "film.mkv"), 2048)
	theirs := filepath.Join(dir, "Film.mkv")
	if fileExists(theirs) {
		t.Skip("this disk ignores case, so the two spellings are one file")
	}
	fileBytes(t, theirs, 2048)

	sharedFileTasks(t, a, mine, theirs)

	if fileExists(mine) {
		t.Error("the task's own file survived a removal with files")
	}
	if !fileExists(theirs) {
		t.Error("the other task's file was deleted")
	}
}

// A single archive written beside a file of its name is unpacked from where it
// was written.
func TestASingleArchiveIsUnpackedFromTheFileItsDownloadWrote(t *testing.T) {
	a, base := newRuleApp(t, func(s *settings.Settings, _ string) { s.Extract, s.VerifyChecksums = false, false })
	if err := os.WriteFile(filepath.Join(base, "release.zip"), []byte("not the download"), 0o644); err != nil {
		t.Fatal(err)
	}
	written := filepath.Join(base, "release (1).zip")
	writeZip(t, written, "inside.txt", "unpacked")
	stageDone(t, a, "1", "release.zip")
	editTask(a, "1", func(task *core.Task) { task.File = written })

	if err := a.StartExtraction([]string{"1"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the job settling", func() bool {
		j, ok := jobFor(a, "1")
		return ok && (j.Status == ExtractDone || j.Status == ExtractFailed)
	})
	if j, _ := jobFor(a, "1"); j.Status != ExtractDone {
		t.Fatalf("the job ended %q: %s", j.Status, j.Error)
	}
	if _, err := os.Stat(filepath.Join(base, "release (1)", "inside.txt")); err != nil {
		t.Errorf("the archive the download wrote was not unpacked: %v", err)
	}
}

// A download saved as "release (1).rar" and renamed back to its own name by
// hand: the file it recorded is gone, and the archive is where its name puts
// it, so that is what is unpacked.
func TestASingleArchiveRenamedBackByHandIsUnpackedUnderItsOwnName(t *testing.T) {
	for _, name := range []string{"release.rar", "release.zip"} {
		t.Run(name, func(t *testing.T) {
			a, base := newRuleApp(t, func(s *settings.Settings, _ string) { s.Extract, s.VerifyChecksums = false, false })
			own := filepath.Join(base, name)
			if filepath.Ext(name) == ".zip" {
				writeZip(t, own, "inside.txt", "unpacked")
			} else {
				vols := extracttest.RarSet(1<<20, extracttest.File{Name: "inside.txt", Body: []byte("unpacked")})
				if err := os.WriteFile(own, vols[0], 0o644); err != nil {
					t.Fatal(err)
				}
			}
			stageDone(t, a, "1", name)
			editTask(a, "1", func(task *core.Task) { task.File = filepath.Join(base, "release (1)"+filepath.Ext(name)) })

			if err := a.StartExtraction([]string{"1"}); err != nil {
				t.Fatal(err)
			}
			waitFor(t, "the job settling", func() bool {
				j, ok := jobFor(a, "1")
				return ok && (j.Status == ExtractDone || j.Status == ExtractFailed)
			})
			if j, _ := jobFor(a, "1"); j.Status != ExtractDone {
				t.Fatalf("the job ended %q: %s", j.Status, j.Error)
			}
			if got, err := os.ReadFile(filepath.Join(base, "release", "inside.txt")); err != nil || string(got) != "unpacked" {
				t.Errorf("inside.txt = %q, %v; the archive under its own name was not unpacked", got, err)
			}
		})
	}
}

// The reader finds every part after the first by name. A part whose download
// had to be written under another name would be read from whatever holds the
// name, and the failure would read as a damaged archive.
func TestAPartWrittenUnderAnotherNameStopsTheExtractionNamingBothFiles(t *testing.T) {
	a, base := newRuleApp(t, func(s *settings.Settings, _ string) { s.Extract, s.VerifyChecksums = false, false })
	paths := extracttest.WriteRarSet(t, base, "set", extracttest.RarSet(1024,
		extracttest.File{Name: "movie.bin", Body: bytes.Repeat([]byte("m"), 1500)},
	))
	written := filepath.Join(base, "set.part2 (1).rar")
	if err := os.Rename(paths[1], written); err != nil {
		t.Fatal(err)
	}
	theirs := []byte("somebody else's file")
	if err := os.WriteFile(paths[1], theirs, 0o644); err != nil {
		t.Fatal(err)
	}
	stageDone(t, a, "1", "set.part1.rar")
	stageDone(t, a, "2", "set.part2.rar")
	editTask(a, "2", func(task *core.Task) { task.File = written })

	if err := a.StartExtraction([]string{"1"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the job settling", func() bool {
		j, ok := jobFor(a, "1")
		return ok && (j.Status == ExtractDone || j.Status == ExtractFailed)
	})
	j, _ := jobFor(a, "1")
	if j.Status != ExtractFailed {
		t.Fatalf("the job ended %q, want it refused", j.Status)
	}
	if !strings.Contains(j.Error, paths[1]) || !strings.Contains(j.Error, written) {
		t.Errorf("the refusal reads %q, want both %s and %s named", j.Error, paths[1], written)
	}
	if fileExists(filepath.Join(base, "set")) {
		t.Error("something was unpacked from the wrong file")
	}
	if got, err := os.ReadFile(paths[1]); err != nil || !bytes.Equal(got, theirs) {
		t.Errorf("the file under the part's name was touched: %q, %v", got, err)
	}
}

// Once the part is moved to where the refusal said, the set unpacks, although
// the download still records the name it was saved under.
func TestAPartMovedToWhereTheArchiveLooksIsUnpacked(t *testing.T) {
	a, base := newRuleApp(t, func(s *settings.Settings, _ string) { s.Extract, s.VerifyChecksums = false, false })
	movie := bytes.Repeat([]byte("m"), 1500)
	paths := extracttest.WriteRarSet(t, base, "set", extracttest.RarSet(1024,
		extracttest.File{Name: "movie.bin", Body: movie},
	))
	stageDone(t, a, "1", filepath.Base(paths[0]))
	stageDone(t, a, "2", filepath.Base(paths[1]))
	editTask(a, "2", func(task *core.Task) { task.File = filepath.Join(base, "set.part2 (1).rar") })

	if err := a.StartExtraction([]string{"1"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the job settling", func() bool {
		j, ok := jobFor(a, "1")
		return ok && (j.Status == ExtractDone || j.Status == ExtractFailed)
	})
	if j, _ := jobFor(a, "1"); j.Status != ExtractDone {
		t.Fatalf("the job ended %q: %s", j.Status, j.Error)
	}
	if got, err := os.ReadFile(filepath.Join(base, "set", "movie.bin")); err != nil || !bytes.Equal(got, movie) {
		t.Errorf("movie.bin came out as %d bytes, %v; want %d", len(got), err, len(movie))
	}
}

// A part downloaded into another folder is not beside the first one, where
// the reader looks for it.
func TestAPartDownloadedIntoAnotherFolderStopsTheExtraction(t *testing.T) {
	a, base := newRuleApp(t, func(s *settings.Settings, _ string) { s.Extract, s.VerifyChecksums = false, false })
	paths := extracttest.WriteRarSet(t, base, "set", extracttest.RarSet(1024,
		extracttest.File{Name: "movie.bin", Body: bytes.Repeat([]byte("m"), 1500)},
	))
	elsewhere := filepath.Join(t.TempDir(), "set.part2.rar")
	if err := os.Rename(paths[1], elsewhere); err != nil {
		t.Fatal(err)
	}
	stageDone(t, a, "1", "set.part1.rar")
	stageDone(t, a, "2", "set.part2.rar")
	editTask(a, "2", func(task *core.Task) { task.File = elsewhere })

	if err := a.StartExtraction([]string{"1"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the job settling", func() bool {
		j, ok := jobFor(a, "1")
		return ok && (j.Status == ExtractDone || j.Status == ExtractFailed)
	})
	j, _ := jobFor(a, "1")
	if j.Status != ExtractFailed {
		t.Fatalf("the job ended %q, want it refused", j.Status)
	}
	if !strings.Contains(j.Error, filepath.Dir(elsewhere)) || !strings.Contains(j.Error, base) {
		t.Errorf("the refusal reads %q, want both folders named", j.Error)
	}
}

// Deleting the archive after unpacking has to reach every volume of a rar
// set, not only a lone archive.
func TestAnUnpackedRarSetIsDeletedWhenTheSettingSaysSo(t *testing.T) {
	a, base := newRuleApp(t, func(s *settings.Settings, _ string) {
		s.Extract, s.VerifyChecksums = false, false
		s.ArchiveDisposal = "delete"
	})
	paths := extracttest.WriteRarSet(t, base, "set", extracttest.RarSet(1024,
		extracttest.File{Name: "movie.bin", Body: bytes.Repeat([]byte("m"), 2500)},
	))
	for i, p := range paths {
		stageDone(t, a, string(rune('1'+i)), filepath.Base(p))
	}

	if err := a.StartExtraction([]string{"1"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the job settling", func() bool {
		j, ok := jobFor(a, "1")
		return ok && (j.Status == ExtractDone || j.Status == ExtractFailed)
	})
	if j, _ := jobFor(a, "1"); j.Status != ExtractDone {
		t.Fatalf("the job ended %q: %s", j.Status, j.Error)
	}
	for _, p := range paths {
		if fileExists(p) {
			t.Errorf("%s is still there after the set was unpacked and the archive was to be deleted", filepath.Base(p))
		}
	}
}

// A rename rule moves the file the download wrote, not a file that merely has
// the name the download resolved.
func TestARenameRuleMovesTheFileTheDownloadWrote(t *testing.T) {
	a, dir := newRuleApp(t, func(*settings.Settings, string) {})
	theirs := filepath.Join(dir, "movie.mkv")
	if err := os.WriteFile(theirs, []byte("theirs"), 0o644); err != nil {
		t.Fatal(err)
	}
	mine := filepath.Join(dir, "movie (1).mkv")
	if err := os.WriteFile(mine, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	a.tasks["1"] = &core.Task{
		ID: "1", URL: "https://host.example/movie.mkv", Name: "movie.mkv", Filename: "Film.mkv",
		Status: core.StatusRunning, Enabled: true, File: mine,
	}
	a.active["1"] = true
	a.mu.Unlock()

	a.onUpdate("1", core.Update{Status: core.StatusDone})

	if got, err := os.ReadFile(filepath.Join(dir, "Film.mkv")); err != nil || string(got) != "mine" {
		t.Errorf("Film.mkv = %q, %v; want the download", got, err)
	}
	if got, err := os.ReadFile(theirs); err != nil || string(got) != "theirs" {
		t.Errorf("movie.mkv = %q, %v; it was never the download's", got, err)
	}
	if live := liveTask(a, "1"); live.File != filepath.Join(dir, "Film.mkv") {
		t.Errorf("the task records %q after the rename", live.File)
	}
}

// Moving a finished download out of the working folder moves the file it
// wrote, and the task follows it.
func TestDeliveryMovesTheFileTheDownloadWrote(t *testing.T) {
	work := t.TempDir()
	a, dest := newRuleApp(t, func(s *settings.Settings, _ string) { s.WorkDir = work })
	task := &core.Task{ID: "1", URL: "https://host.example/movie.mkv", Name: "movie.mkv", Status: core.StatusDone, Enabled: true}
	staged := a.workDirFor(task)
	task.File = filepath.Join(staged, "movie (1).mkv")
	if err := os.MkdirAll(staged, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(task.File, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	a.tasks["1"] = task
	a.mu.Unlock()

	a.deliverDownload("1")

	moved := filepath.Join(dest, "movie (1).mkv")
	if got, err := os.ReadFile(moved); err != nil || string(got) != "mine" {
		t.Fatalf("%s = %q, %v; want the download moved there", moved, got, err)
	}
	if live := liveTask(a, "1"); live.File != moved {
		t.Errorf("the task records %q, want %q", live.File, moved)
	}
}

// A download renamed back to its own name by hand in the working folder is
// moved from there, and the task follows it to where it landed.
func TestDeliveryMovesAFileRenamedBackByHand(t *testing.T) {
	work := t.TempDir()
	a, dest := newRuleApp(t, func(s *settings.Settings, _ string) { s.WorkDir = work })
	task := &core.Task{ID: "1", URL: "https://host.example/movie.mkv", Name: "movie.mkv", Status: core.StatusDone, Enabled: true}
	staged := a.workDirFor(task)
	task.File = filepath.Join(staged, "movie (1).mkv")
	renamed := filepath.Join(staged, "movie.mkv")
	if err := os.MkdirAll(staged, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(renamed, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	a.tasks["1"] = task
	a.mu.Unlock()

	a.deliverDownload("1")

	moved := filepath.Join(dest, "movie.mkv")
	if got, err := os.ReadFile(moved); err != nil || string(got) != "mine" {
		t.Fatalf("%s = %q, %v; want the download moved there", moved, got, err)
	}
	if live := liveTask(a, "1"); live.File != moved {
		t.Errorf("the task records %q, want %q", live.File, moved)
	}
}

// fakeDebrid unlocks every link to url, the way a debrid service hands back a
// direct link on its own server. With fresh set, every unlock after the first
// hands out fresh instead.
type fakeDebrid struct {
	url   string
	fresh string
	size  int64

	unlocks *atomic.Int32
}

func (fakeDebrid) ID() string    { return "fakedebrid" }
func (fakeDebrid) Label() string { return "Fake Debrid" }

func (fakeDebrid) Hosts(context.Context) (map[string]bool, error) {
	return map[string]bool{"hoster.example": true}, nil
}

func (f fakeDebrid) Unlock(context.Context, string) (debrid.Direct, error) {
	url := f.url
	if f.unlocks.Add(1) > 1 && f.fresh != "" {
		url = f.fresh
	}
	return debrid.Direct{URL: url, Name: "set.part3.rar", Size: f.size}, nil
}

// wireDebrid puts svc in the app the way rewireBackends does, handing its links
// to the engine through engineHandoff.
func wireDebrid(a *App, svc fakeDebrid) {
	a.bmu.Lock()
	a.debrid[svc.ID()] = debrid.NewBackend(svc, engineHandoff{a.Engine, a}, debrid.NewHandovers(), a.onUpdate)
	a.bmu.Unlock()
	a.Registry.Register(debrid.Resolver{ServiceID: svc.ID(), Prio: 90, Hosts: map[string]bool{"hoster.example": true}, Svc: svc})
}

// debridTask queues one task for the fake debrid service and waits for it to
// settle.
func debridTask(t *testing.T, a *App, task core.Task) core.Task {
	t.Helper()
	task.ID, task.URL, task.Resolver = "1", "https://hoster.example/file/abc", "fakedebrid"
	task.Status, task.Enabled = core.StatusQueued, true
	queueTask(a, &task)
	waitFor(t, "the download finishing", func() bool {
		s := liveTask(a, "1").Status
		return s == core.StatusDone || s == core.StatusError
	})
	return liveTask(a, "1")
}

// The whole path a debrid download takes after a restart: the leftover of the
// attempt before it goes, the engine writes the file under the task's own name,
// and the task records that file.
func TestARestartedDebridDownloadLandsUnderItsOwnName(t *testing.T) {
	if raceEnabled {
		// A real transfer through gopeed v1.9.3, which races on the task's
		// status when it starts; see internal/engine's settle.
		t.Skip("gopeed v1.9.3 races on a task's status when a real transfer starts")
	}
	a, dir := newRuleApp(t, func(s *settings.Settings, _ string) { s.MaxConcurrent, s.MaxPerHost = 4, 4 })
	body := bytes.Repeat([]byte("volume three "), 5000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "set.part3.rar", time.Time{}, bytes.NewReader(body))
	}))
	defer srv.Close()
	wireDebrid(a, fakeDebrid{url: srv.URL + "/set.part3.rar", size: int64(len(body)), unlocks: new(atomic.Int32)})

	canonical := fileBytes(t, filepath.Join(dir, "set.part3.rar"), len(body))
	live := debridTask(t, a, core.Task{Name: "set.part3.rar", Size: int64(len(body)), File: canonical})

	if live.Status != core.StatusDone {
		t.Fatalf("the download ended %q: %s", live.Status, live.Error)
	}
	if live.File != canonical {
		t.Errorf("the task records %q, want %q", live.File, canonical)
	}
	if got, err := os.ReadFile(canonical); err != nil || !bytes.Equal(got, body) {
		t.Errorf("%s holds %d bytes, %v; want the download", canonical, len(got), err)
	}
	if fileExists(filepath.Join(dir, "set.part3 (1).rar")) {
		t.Error("the download was written beside its own leftover")
	}
}

// A debrid download lands in the folder the list shows for it, here its
// category's, and not in the engine's own folder.
func TestADebridDownloadLandsInTheFolderTheListShows(t *testing.T) {
	if raceEnabled {
		t.Skip("gopeed v1.9.3 races on a task's status when a real transfer starts")
	}
	films := filepath.Join(t.TempDir(), "filme")
	a, _ := newRuleApp(t, func(s *settings.Settings, _ string) {
		s.MaxConcurrent, s.MaxPerHost = 4, 4
		s.Categories = []settings.Category{{ID: "filme", Dir: films}}
	})
	body := bytes.Repeat([]byte("a film "), 5000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "film.mkv", time.Time{}, bytes.NewReader(body))
	}))
	defer srv.Close()
	wireDebrid(a, fakeDebrid{url: srv.URL + "/film.mkv", size: int64(len(body)), unlocks: new(atomic.Int32)})

	live := debridTask(t, a, core.Task{Category: "filme"})

	if live.Status != core.StatusDone {
		t.Fatalf("the download ended %q: %s", live.Status, live.Error)
	}
	want := filepath.Join(films, "film.mkv")
	if live.File != want {
		t.Errorf("the download was written to %s, want %s in the category's folder", live.File, want)
	}
	if got, err := os.ReadFile(want); err != nil || !bytes.Equal(got, body) {
		t.Errorf("%s holds %d bytes, %v; want the download", want, len(got), err)
	}
}

// expiringBody reads like its Reader up to cut and fails from there, the way
// a link that expires mid-transfer stops sending.
type expiringBody struct {
	*bytes.Reader
	cut int64
}

func (b expiringBody) Read(p []byte) (int, error) {
	left := b.cut - (b.Size() - int64(b.Len()))
	if left <= 0 {
		return 0, errors.New("the link has expired")
	}
	return b.Reader.Read(p[:min(int64(len(p)), left)])
}

// A debrid link that stops answering part way through: the part it refused is
// fetched from a fresh unlock, and only then is the download done.
func TestADebridDownloadWhoseLinkExpiresIsFinishedFromAFreshUnlock(t *testing.T) {
	if raceEnabled {
		t.Skip("gopeed v1.9.3 races on a task's status when a real transfer starts")
	}
	a, dir := newRuleApp(t, func(s *settings.Settings, _ string) { s.MaxConcurrent, s.MaxPerHost = 4, 4 })
	body := make([]byte, 4<<20)
	for i := range body {
		body[i] = byte(i * 7)
	}
	half := len(body) / 2
	var refused atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var content io.ReadSeeker = bytes.NewReader(body)
		// The first link expires half way through the file: its answers stop
		// there, and a range that starts after it is refused. The library
		// reads ahead from the answer to its first request, so that answer
		// has to stop too, or on a fast line it carries the whole file.
		if r.URL.Path == "/old/set.part3.rar" {
			if rg, ok := strings.CutPrefix(r.Header.Get("Range"), "bytes="); ok {
				start, _, _ := strings.Cut(rg, "-")
				if n, _ := strconv.Atoi(start); n >= half {
					refused.Add(1)
					w.WriteHeader(http.StatusForbidden)
					return
				}
			}
			content = expiringBody{bytes.NewReader(body), int64(half)}
		}
		http.ServeContent(w, r, "set.part3.rar", time.Time{}, content)
	}))
	defer srv.Close()
	svc := fakeDebrid{url: srv.URL + "/old/set.part3.rar", fresh: srv.URL + "/fresh/set.part3.rar", size: int64(len(body)), unlocks: new(atomic.Int32)}
	wireDebrid(a, svc)

	// Two connections, so the hole can span both of their ranges.
	live := debridTask(t, a, core.Task{Name: "set.part3.rar", Size: int64(len(body)), Chunks: 2})

	if live.Status != core.StatusDone {
		t.Fatalf("the download ended %q: %s", live.Status, live.Error)
	}
	if refused.Load() == 0 {
		t.Fatal("no range was refused, so this proves nothing")
	}
	if got, err := os.ReadFile(filepath.Join(dir, "set.part3.rar")); err != nil || !bytes.Equal(got, body) {
		t.Errorf("the download holds %d bytes, %v; want the whole file", len(got), err)
	}
	if svc.unlocks.Load() < 2 {
		t.Error("the link was never unlocked again")
	}
}

// A server that sends no Content-Length leaves the size unknown. After a
// restart the library has forgotten the transfer, and the bytes the download
// finished with are what show the file is still its own.
func TestRemovingWithFilesAfterARestartDeletesAFinishedDownloadOfUnknownSize(t *testing.T) {
	if raceEnabled {
		t.Skip("gopeed v1.9.3 has internal data races in every real HTTP transfer")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		for range 4 {
			_, _ = w.Write(bytes.Repeat([]byte("chunk "), 1000))
			w.(http.Flusher).Flush()
		}
	}))
	t.Cleanup(srv.Close)
	data, dir := t.TempDir(), t.TempDir()
	before, err := newApp(data)
	if err != nil {
		t.Fatal(err)
	}
	s := settings.Defaults()
	s.DownloadDir, s.Crawl, s.Extract, s.VerifyChecksums = dir, false, false, false
	if _, err := before.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	queueTask(before, &core.Task{ID: "1", URL: srv.URL + "/stream.txt", Name: "stream.txt",
		Status: core.StatusQueued, Enabled: true, CreatedAt: time.Now()})
	waitFor(t, "the download", func() bool { return liveTask(before, "1").Status == core.StatusDone })
	done := liveTask(before, "1")
	if done.Size != 0 || done.File == "" || !fileExists(done.File) {
		t.Fatalf("finished as size %d, file %q; want an unknown size and a file on disk", done.Size, done.File)
	}
	if err := before.Close(); err != nil {
		t.Fatal(err)
	}

	after, err := newApp(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { after.Close() })
	after.Remove("1", true)

	if fileExists(done.File) {
		t.Error("the finished file survived a removal with files")
	}
}

func TestAFinishedDownloadOfUnknownSizeSparesAFileOfAnotherLengthAtItsPath(t *testing.T) {
	a, _, dir := delegatedFileApp(t)
	theirs := fileBytes(t, filepath.Join(dir, "stream.txt"), 100)
	a.mu.Lock()
	a.tasks["1"] = &core.Task{
		ID: "1", URL: "https://elsewhere.example/stream.txt", Name: "stream.txt", Resolver: "elsewhere",
		Status: core.StatusDone, Enabled: true, Loaded: 2048, File: theirs,
	}
	a.mu.Unlock()

	a.Remove("1", true)

	if !fileExists(theirs) {
		t.Error("a file that is not the length this download finished with was deleted")
	}
}

// A download that finished with nothing in it, such as an empty yt-dlp
// description, leaves an empty file, and that file goes with it.
func TestRemovingWithFilesDeletesTheEmptyFileOfAnEmptyDownload(t *testing.T) {
	a, _, dir := delegatedFileApp(t)
	empty := fileBytes(t, filepath.Join(dir, "video.description"), 0)
	a.mu.Lock()
	a.tasks["1"] = &core.Task{
		ID: "1", URL: "https://elsewhere.example/video", Name: "video.description", Resolver: "elsewhere",
		Status: core.StatusDone, Enabled: true, File: empty,
	}
	a.mu.Unlock()

	a.Remove("1", true)

	if fileExists(empty) {
		t.Error("the empty file of a download that finished empty survived a removal with files")
	}
}

// Only a finished download owns an empty file, and never one another task
// writes.
func TestAnEmptyFileIsSparedUnlessItIsAFinishedDownloadsOwn(t *testing.T) {
	a, _, dir := delegatedFileApp(t)
	paused := fileBytes(t, filepath.Join(dir, "paused.bin"), 0)
	shared := fileBytes(t, filepath.Join(dir, "shared.bin"), 0)
	a.mu.Lock()
	a.tasks["1"] = &core.Task{
		ID: "1", URL: "https://elsewhere.example/paused.bin", Name: "paused.bin", Resolver: "elsewhere",
		Status: core.StatusPaused, Enabled: true, File: paused,
	}
	a.tasks["2"] = &core.Task{
		ID: "2", URL: "https://elsewhere.example/shared.bin", Name: "shared.bin", Resolver: "elsewhere",
		Status: core.StatusDone, Enabled: true, File: shared,
	}
	a.tasks["3"] = &core.Task{
		ID: "3", URL: "https://elsewhere.example/other", Name: "other", Resolver: "elsewhere",
		Status: core.StatusRunning, Enabled: true, WorkFiles: []string{shared},
	}
	a.mu.Unlock()

	a.Remove("1", true)
	a.Remove("2", true)

	if !fileExists(paused) {
		t.Error("an empty file was taken for the download of a task that never finished")
	}
	if !fileExists(shared) {
		t.Error("an empty file another task writes was deleted")
	}
}

// The .nfo yt-dlp's video row writes beside its file describes that file and
// goes with it. A thumbnail row of the same video shares the base name and
// must not take the video's .nfo when it is removed.
func TestRemovingAYtdlpVideoWithFilesTakesItsNFOAlong(t *testing.T) {
	a, dir := newRuleApp(t, func(*settings.Settings, string) {})
	video := fileBytes(t, filepath.Join(dir, "A Video.mkv"), 2048)
	thumb := fileBytes(t, filepath.Join(dir, "A Video.jpg"), 512)
	nfo := fileBytes(t, filepath.Join(dir, "A Video.nfo"), 300)
	a.mu.Lock()
	for _, task := range []*core.Task{
		{ID: "1", URL: "https://media.example/v", Name: "A Video.mkv", Resolver: "ytdlp", Status: core.StatusDone, Enabled: true, Size: 2048, File: video},
		{ID: "2", URL: "https://media.example/v", Name: "A Video.jpg", Resolver: "ytdlp", Variant: "thumbnail", Status: core.StatusDone, Enabled: true, Size: 512, File: thumb},
	} {
		a.tasks[task.ID] = task
	}
	a.mu.Unlock()

	a.Remove("2", true)
	if fileExists(thumb) {
		t.Error("the thumbnail survived a removal with files")
	}
	if !fileExists(nfo) {
		t.Fatal("removing the thumbnail row deleted the video's .nfo")
	}

	a.Remove("1", true)
	if fileExists(video) {
		t.Error("the video survived a removal with files")
	}
	if fileExists(nfo) {
		t.Error("the .nfo beside the video survived a removal with files")
	}
}

// The video and the audio row of one link both write "<title>.nfo". Removing
// one of them with its files leaves the .nfo to the other, and it goes with
// the last of them.
func TestTheNFOTwoYtdlpRowsShareGoesWithTheLastOfThem(t *testing.T) {
	a, dir := newRuleApp(t, func(*settings.Settings, string) {})
	video := fileBytes(t, filepath.Join(dir, "A Video.mkv"), 2048)
	audio := fileBytes(t, filepath.Join(dir, "A Video.opus"), 512)
	nfo := fileBytes(t, filepath.Join(dir, "A Video.nfo"), 300)
	a.mu.Lock()
	for _, task := range []*core.Task{
		{ID: "1", URL: "https://media.example/v", Name: "A Video.mkv", Resolver: "ytdlp", Status: core.StatusDone, Enabled: true, Size: 2048, File: video},
		{ID: "2", URL: "https://media.example/v", Name: "A Video.opus", Resolver: "ytdlp", Variant: "audio", Status: core.StatusDone, Enabled: true, Size: 512, File: audio},
	} {
		a.tasks[task.ID] = task
	}
	a.mu.Unlock()

	a.Remove("2", true)
	if fileExists(audio) {
		t.Error("the audio file survived a removal with files")
	}
	if !fileExists(nfo) {
		t.Fatal("removing the audio row deleted the .nfo the video row still has")
	}

	a.Remove("1", true)
	if fileExists(nfo) {
		t.Error("the .nfo survived the removal of the last row that had it")
	}
}

// yt-dlp names each file of a download once, as it writes it, and a restart
// forgets the backend's list. A paused download removed with its files after
// a restart still takes its stream with the .part, .ytdl and fragments, and
// leaves the info file to the audio row of the same link, which wrote it too.
func TestAYtdlpDownloadRemovedWithFilesAfterARestartTakesWhatItWrote(t *testing.T) {
	data, dir := t.TempDir(), t.TempDir()
	info := fileBytes(t, filepath.Join(dir, "A Video.info.json"), 64)
	streams := map[string]string{
		"video": filepath.Join(dir, "A Video.f137.mp4"),
		"audio": filepath.Join(dir, "A Video.f251.webm"),
	}
	left := map[string][]string{}
	for id, stream := range streams {
		for _, suffix := range []string{".part", ".ytdl", ".part-Frag3"} {
			left[id] = append(left[id], fileBytes(t, stream+suffix, 64))
		}
	}

	a, err := newApp(data)
	if err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	for _, task := range []*core.Task{
		{ID: "video", URL: "https://media.example/v", Name: "A Video", Dir: dir, Resolver: "ytdlp", Status: core.StatusPaused, Enabled: true, CreatedAt: time.Now()},
		{ID: "audio", URL: "https://media.example/v", Name: "A Video", Dir: dir, Resolver: "ytdlp", Variant: "audio", Status: core.StatusPaused, Enabled: true, CreatedAt: time.Now()},
	} {
		a.tasks[task.ID] = task
	}
	a.mu.Unlock()
	for id, stream := range streams {
		a.onUpdate(id, core.Update{Status: core.StatusRunning, WorkFile: info})
		a.onUpdate(id, core.Update{Status: core.StatusRunning, Name: filepath.Base(stream), WorkFile: stream})
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}

	b, err := newApp(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })
	b.Remove("video", true)
	for _, f := range left["video"] {
		if fileExists(f) {
			t.Errorf("%s survived the removal with files after a restart", filepath.Base(f))
		}
	}
	for _, f := range append(left["audio"], info) {
		if !fileExists(f) {
			t.Errorf("removing the video row deleted %s, which the audio row still has", filepath.Base(f))
		}
	}

	b.Remove("audio", true)
	for _, f := range append(left["audio"], info) {
		if fileExists(f) {
			t.Errorf("%s survived the removal of the last row that had it", filepath.Base(f))
		}
	}
}

// A subtitle row of several languages keeps every file it wrote across a
// restart, and a removal with files takes all of them but the one another
// row has as well.
func TestASubtitleRowRemovedWithFilesTakesEveryLanguageItWrote(t *testing.T) {
	data, dir := t.TempDir(), t.TempDir()
	en := fileBytes(t, filepath.Join(dir, "A Video.en.srt"), 40)
	de := fileBytes(t, filepath.Join(dir, "A Video.de.srt"), 50)
	fr := fileBytes(t, filepath.Join(dir, "A Video.fr.srt"), 60)

	a, err := newApp(data)
	if err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	for _, task := range []*core.Task{
		{ID: "subs", URL: "https://media.example/v", Name: "A Video", Dir: dir, Resolver: "ytdlp", Variant: "subtitle", Status: core.StatusRunning, Enabled: true, CreatedAt: time.Now()},
		{ID: "other", URL: "https://media.example/w", Name: "A Video.en", Resolver: "ytdlp", Variant: "subtitle", Status: core.StatusDone, Enabled: true, Size: 40, File: en, CreatedAt: time.Now()},
	} {
		a.tasks[task.ID] = task
		// Only the subtitle row is saved by the update below, and the other
		// row has to be in the store for the restart to know it.
		if err := a.Store.Save(task); err != nil {
			t.Fatal(err)
		}
	}
	a.mu.Unlock()
	a.onUpdate("subs", core.Update{Status: core.StatusDone, Name: "A Video.fr", File: fr, Size: 60, Loaded: 60, OtherFiles: []string{en, de}})
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}

	b, err := newApp(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })
	b.Remove("subs", true)
	for _, f := range []string{de, fr} {
		if fileExists(f) {
			t.Errorf("%s survived the removal with files", filepath.Base(f))
		}
	}
	if !fileExists(en) {
		t.Error("removing the subtitle row deleted the file another row has")
	}
}

// lockedLog collects the standard logger's lines for a test, which other
// goroutines may log to at the same time.
type lockedLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *lockedLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// A thumbnail, subtitle or description row shows the extension of its kind
// next to its name, so a file under that name and extension is under the
// task's own name and gets no note in the log.
func TestASidecarRowSavedUnderTheNameItShowsGetsNoNote(t *testing.T) {
	logged := &lockedLog{}
	prev := log.Writer()
	log.SetOutput(logged)
	t.Cleanup(func() { log.SetOutput(prev) })
	dir := t.TempDir()
	a := &App{}
	a.recordFileLocked(&core.Task{ID: "thumb", URL: "https://media.example/v", Name: "A Video", Ext: "jpg"}, filepath.Join(dir, "A Video.jpg"))
	a.recordFileLocked(&core.Task{ID: "other", URL: "https://media.example/w", Name: "B Video", Ext: "jpg"}, filepath.Join(dir, "B Video (1).jpg"))

	if strings.Contains(logged.String(), "(task thumb)") {
		t.Errorf("a row saved under the name it shows was logged as saved under another:\n%s", logged)
	}
	if !strings.Contains(logged.String(), "(task other)") {
		t.Errorf("a row saved under another name than it shows was not logged:\n%s", logged)
	}
}

// libraryBackend deletes a removed download's file where it wrote it, as the
// download library does: by its own record, whatever the app moved since.
type libraryBackend struct{ wrote map[string]string }

func (libraryBackend) Download(string, string, map[string]string, int) {}
func (libraryBackend) Pause(string)                                    {}
func (libraryBackend) Resume(string)                                   {}
func (b libraryBackend) Remove(id string, deleteFiles bool) {
	if deleteFiles {
		_ = os.Remove(b.wrote[id])
	}
}

// renamedBesideAnother finishes download "renamed" as nocd and renames it to
// Report.pdf, after which download "other" finishes under the freed name. It
// returns the folder.
func renamedBesideAnother(t *testing.T) (*App, string) {
	t.Helper()
	a, dir := newRuleApp(t, func(s *settings.Settings, _ string) { s.Extract, s.VerifyChecksums = false, false })
	freed := filepath.Join(dir, "nocd")
	a.bmu.Lock()
	a.debrid["elsewhere"] = libraryBackend{wrote: map[string]string{"renamed": freed, "other": freed}}
	a.bmu.Unlock()
	a.Registry.Register(elsewhereResolver{})

	fileBytes(t, freed, 4)
	putTask(t, a, core.Task{ID: "renamed", URL: "https://elsewhere.example/nocd", Name: "nocd", Resolver: "elsewhere",
		Status: core.StatusDone, Enabled: true, Size: 4, File: freed})
	name := "Report.pdf"
	if err := a.SetTaskOptions([]string{"renamed"}, TaskOptions{Name: &name}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(freed, []byte("the other download"), 0o644); err != nil {
		t.Fatal(err)
	}
	putTask(t, a, core.Task{ID: "other", URL: "https://elsewhere.example/mirror/nocd", Name: "nocd", Resolver: "elsewhere",
		Status: core.StatusDone, Enabled: true, Size: int64(len("the other download")), File: freed})
	return a, dir
}

func TestRemovingARenamedDownloadWithItsFilesSparesTheFileNowAtItsOldName(t *testing.T) {
	a, dir := renamedBesideAnother(t)

	a.Remove("renamed", true)

	if got, err := os.ReadFile(filepath.Join(dir, "nocd")); err != nil || string(got) != "the other download" {
		t.Errorf("the other download's file reads %q, %v", got, err)
	}
	if fileExists(filepath.Join(dir, "Report.pdf")) {
		t.Error("the removed download's own file is still there")
	}
}

func TestRestartingARenamedDownloadSparesTheFileNowAtItsOldName(t *testing.T) {
	a, dir := renamedBesideAnother(t)

	a.RestartTasks([]string{"renamed"})

	if got, err := os.ReadFile(filepath.Join(dir, "nocd")); err != nil || string(got) != "the other download" {
		t.Errorf("the other download's file reads %q, %v", got, err)
	}
}

// removeAudioAt records a finished yt-dlp audio row told to download into
// folder, whose file yt-dlp's music template put at rel below it, and removes
// the row with its files. It returns the file's path.
func removeAudioAt(t *testing.T, a *App, folder, rel string) string {
	t.Helper()
	file := fileBytes(t, filepath.Join(folder, rel), 512)
	putTask(t, a, core.Task{ID: "audio", URL: "https://media.example/license", Name: "NA-LICENSE", Dir: folder,
		Resolver: "ytdlp", Variant: "audio", Status: core.StatusDone, Enabled: true, Size: 512, File: file})
	a.Remove("audio", true)
	if fileExists(file) {
		t.Fatal("the file survived a removal with files")
	}
	return file
}

func TestADeletedDownloadTakesTheEmptyFoldersItsNameMadeWithIt(t *testing.T) {
	a, dir := newRuleApp(t, func(*settings.Settings, string) {})

	removeAudioAt(t, a, dir, filepath.Join("NA", "LICENSE", "NA-LICENSE.unknown_video"))

	if fileExists(filepath.Join(dir, "NA")) {
		t.Error("the folders the download's name made are still there, empty")
	}
	if !fileExists(dir) {
		t.Error("the download folder itself was removed")
	}
}

func TestADeletedDownloadLeavesTheFirstFolderThatStillHoldsAFile(t *testing.T) {
	a, dir := newRuleApp(t, func(*settings.Settings, string) {})
	hidden := fileBytes(t, filepath.Join(dir, "Artist", ".directory"), 16)

	removeAudioAt(t, a, dir, filepath.Join("Artist", "Album", "Track.opus"))

	if fileExists(filepath.Join(dir, "Artist", "Album")) {
		t.Error("the emptied album folder is still there")
	}
	if !fileExists(hidden) {
		t.Error("the folder that still held a hidden file was removed with it")
	}
}

func TestADeletedDownloadKeepsTheFolderItWasToldToUseAndTheFoldersAboveIt(t *testing.T) {
	a, dir := newRuleApp(t, func(*settings.Settings, string) {})
	show := filepath.Join(dir, "Show")

	removeAudioAt(t, a, show, filepath.Join("NA", "NA-LICENSE.unknown_video"))

	if fileExists(filepath.Join(show, "NA")) {
		t.Error("the emptied folder below the task's own folder is still there")
	}
	if !fileExists(show) {
		t.Error("the task's own folder was removed because it was empty")
	}
	if !fileExists(dir) {
		t.Error("the folder above the task's own folder was removed")
	}
}

func TestADeletedDownloadLeavesAFolderItReachedThroughALink(t *testing.T) {
	a, dir := newRuleApp(t, func(*settings.Settings, string) {})
	real := filepath.Join(t.TempDir(), "NA")
	if err := os.MkdirAll(filepath.Join(real, "LICENSE"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "NA")
	if err := os.Symlink(real, link); err != nil {
		if out, jerr := exec.Command("cmd", "/c", "mklink", "/J", link, real).CombinedOutput(); runtime.GOOS != "windows" || jerr != nil {
			t.Skipf("this system cannot make a link: %v %s", err, out)
		}
	}

	removeAudioAt(t, a, dir, filepath.Join("NA", "LICENSE", "NA-LICENSE.unknown_video"))

	if !fileExists(filepath.Join(real, "LICENSE")) {
		t.Error("an emptied folder behind a link was removed")
	}
	if !fileExists(link) {
		t.Error("the link was removed")
	}
}

func TestADeletedDownloadOutsideItsOwnFolderTakesNoFolderWithIt(t *testing.T) {
	a, dir := newRuleApp(t, func(*settings.Settings, string) {})
	elsewhere := t.TempDir()
	file := fileBytes(t, filepath.Join(elsewhere, "NA", "NA-LICENSE.unknown_video"), 512)
	putTask(t, a, core.Task{ID: "audio", URL: "https://media.example/license", Name: "NA-LICENSE", Dir: dir,
		Resolver: "ytdlp", Variant: "audio", Status: core.StatusDone, Enabled: true, Size: 512, File: file})

	a.Remove("audio", true)

	if fileExists(file) {
		t.Fatal("the file survived a removal with files")
	}
	if !fileExists(filepath.Join(elsewhere, "NA")) {
		t.Error("a folder outside the folder the task was told to use was removed")
	}
}
