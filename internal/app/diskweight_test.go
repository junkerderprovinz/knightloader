package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
)

// onDisk stages a finished download of size bytes whose file is at path.
func onDisk(t *testing.T, a *App, id, path string, size int) *core.Task {
	t.Helper()
	fileBytes(t, path, size)
	task := stageDone(t, a, id, filepath.Base(path))
	a.mu.Lock()
	task.Dir, task.File, task.Size, task.Loaded = filepath.Dir(path), path, int64(size), int64(size)
	a.mu.Unlock()
	return task
}

func TestARemovalWeighsTheFilesStillOnDisk(t *testing.T) {
	a, base := unpackedApp(t, t.TempDir(), nil)
	onDisk(t, a, "kept", filepath.Join(base, "kept.bin"), 300)
	onDisk(t, a, "deleted", filepath.Join(base, "deleted.bin"), 500)
	if err := os.Remove(filepath.Join(base, "deleted.bin")); err != nil {
		t.Fatal(err)
	}
	stageDone(t, a, "bare", "bare.bin")

	for _, c := range []struct {
		name  string
		ids   []string
		files int
		bytes int64
	}{
		{"a file that is there counts", []string{"kept"}, 1, 300},
		{"a file deleted by hand does not", []string{"deleted"}, 0, 0},
		{"a download that recorded no file does not", []string{"bare"}, 0, 0},
		{"a selection adds up what is there", []string{"kept", "deleted", "bare"}, 1, 300},
		{"an id named twice counts once", []string{"kept", "kept"}, 1, 300},
		{"an unknown id counts for nothing", []string{"nobody"}, 0, 0},
	} {
		if files, bytes := a.DiskWeight(c.ids); files != c.files || bytes != c.bytes {
			t.Errorf("%s: %v weighs %d files, %d bytes, want %d, %d", c.name, c.ids, files, bytes, c.files, c.bytes)
		}
	}
}

func TestAFileAnotherDownloadUsesWeighsOnlyOnceBothGo(t *testing.T) {
	a, base := unpackedApp(t, t.TempDir(), nil)
	shared := filepath.Join(base, "shared.bin")
	onDisk(t, a, "1", shared, 100)
	onDisk(t, a, "2", shared, 100)

	if files, _ := a.DiskWeight([]string{"1"}); files != 0 {
		t.Errorf("a file the other download has as well weighs %d files, want none: it stays", files)
	}
	if files, bytes := a.DiskWeight([]string{"1", "2"}); files != 1 || bytes != 100 {
		t.Errorf("both downloads of one file weigh %d files, %d bytes, want 1, 100", files, bytes)
	}
}

func TestAnUnfinishedDownloadWeighsWhatItWrote(t *testing.T) {
	a, base := unpackedApp(t, t.TempDir(), nil)
	task := onDisk(t, a, "1", filepath.Join(base, "half.bin"), 100)
	a.mu.Lock()
	task.Status, task.Size, task.Loaded = core.StatusPaused, 1000, 100
	task.WorkFiles = []string{fileBytes(t, filepath.Join(base, "half.bin.part"), 40)}
	a.mu.Unlock()

	if files, bytes := a.DiskWeight([]string{"1"}); files != 2 || bytes != 140 {
		t.Errorf("a paused download weighs %d files, %d bytes, want 2, 140", files, bytes)
	}
}

func TestATorrentWeighsItsOwnFilesInItsFolder(t *testing.T) {
	a, base := unpackedApp(t, t.TempDir(), nil)
	folder := filepath.Join(base, "Show")
	fileBytes(t, filepath.Join(folder, "one.mkv"), 100)
	fileBytes(t, filepath.Join(folder, "Subs", "one.srt"), 20)
	fileBytes(t, filepath.Join(folder, "mine.txt"), 5)
	task := stageDone(t, a, "1", "Show")
	a.mu.Lock()
	task.URL, task.Resolver = "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567", "torrent"
	task.Dir, task.File = base, folder
	task.MagnetFiles = []string{"one.mkv", "Subs/one.srt", "never-loaded.mkv"}
	a.mu.Unlock()

	if files, bytes := a.DiskWeight([]string{"1"}); files != 2 || bytes != 120 {
		t.Errorf("a torrent weighs %d files, %d bytes, want 2, 120", files, bytes)
	}
}

func TestWhatUnpackingWroteWeighsAlongWithTheArchive(t *testing.T) {
	a, base := unpackedApp(t, t.TempDir(), nil)
	archive := filepath.Join(base, "release.zip")
	downloadedZip(t, a, "1", archive, "one.txt")
	unpack(t, a, "1")

	if files, _ := a.DiskWeight([]string{"1"}); files != 2 {
		t.Errorf("an archive and its one unpacked file weigh %d files, want 2", files)
	}
	if err := os.Remove(archive); err != nil {
		t.Fatal(err)
	}
	if files, _ := a.DiskWeight([]string{"1"}); files != 1 {
		t.Errorf("with the archive deleted, %d files, want only the unpacked one", files)
	}
}

func TestACleanupCanBeUndone(t *testing.T) {
	a, base := unpackedApp(t, t.TempDir(), nil)
	path := filepath.Join(base, "film.bin")
	onDisk(t, a, "1", path, 100)
	ids, err := a.CleanupPreview(CleanupFinished)
	if err != nil {
		t.Fatal(err)
	}

	removed, token, err := a.Cleanup(CleanupFinished, false, CleanupDigest(ids))
	if err != nil || len(removed) != 1 || token == "" {
		t.Fatalf("the cleanup removed %v with the undo %q, %v, want one row and an undo", removed, token, err)
	}
	if back := a.UndoRemove(token); len(back) != 1 || len(a.Tasks()) != 1 {
		t.Errorf("the undo put back %v", back)
	}

	if _, token, err = a.Cleanup(CleanupFinished, true, CleanupDigest(ids)); err != nil || token != "" {
		t.Errorf("a cleanup with files offered the undo %q, %v, want none", token, err)
	}
	if fileExists(path) {
		t.Error("a cleanup with files left the file")
	}
}
