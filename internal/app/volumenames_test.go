package app

import (
	"bytes"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/extract/extracttest"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

func TestVolumeInLink(t *testing.T) {
	for link, want := range map[string]string{
		"https://hoster.example/file/abc/film.part1.rar.html/tag/forum.example": "film.part1.rar",
		"https://hoster.example/file/abc/film.part2.rar?site=forum.example":     "film.part2.rar",
		"https://hoster.example/file/abc/film.7z.002":                           "film.7z.002",
		"https://hoster.example/file/abc/x.html/tag/forum.example":              "",
		"https://hoster.example/file/abc/film.rar":                              "",
		"film.part1.rar": "",
	} {
		if got := volumeInLink(link); got != want {
			t.Errorf("volumeInLink(%q) = %q, want %q", link, got, want)
		}
	}
}

// A container that cut a long title names every part of the set alike.
func TestPartsWithTheSameCutNameKeepTheirNumbers(t *testing.T) {
	a := newQueueApp(t)
	const cut = "A Long Title (1080p)_a.long.ti.rar"
	tasks := a.stageResolvedLinks([]resolver.Result{
		{DirectURL: "https://unsupported.example/file/1/a.long.title.part1.rar.html/tag/x", Name: cut, Size: 42},
		{DirectURL: "https://unsupported.example/file/2/a.long.title.part2.rar?site=x", Name: cut, Size: 7},
	}, intake{pkg: "a pack", origin: OriginContainer})
	if len(tasks) != 2 {
		t.Fatalf("staging made %d tasks, want 2", len(tasks))
	}
	for i, want := range []string{"A Long Title (1080p)_a.long.ti.part1.rar", "A Long Title (1080p)_a.long.ti.part2.rar"} {
		// The row can show the hoster's name; the file is written under this one.
		if tasks[i].Filename != want {
			t.Errorf("part %d is written as %q, want %q", i+1, tasks[i].Filename, want)
		}
	}
}

// A dropped job names its file itself, on a way in of its own.
func TestAJobsCutNameKeepsThePartNumber(t *testing.T) {
	a := newQueueApp(t)
	a.mu.Lock()
	a.tasks["1"] = &core.Task{ID: "1", URL: "https://hoster.example/file/1/film.part2.rar"}
	a.mu.Unlock()
	for name, want := range map[string]string{"Film.rar": "Film.part2.rar", "Film.mkv": "Film.mkv"} {
		if got := a.keepVolumeOf("1", name); got != want {
			t.Errorf("%q became %q, want %q", name, got, want)
		}
	}
	if got := a.keepVolumeOf("gone", "Film.rar"); got != "Film.rar" {
		t.Errorf("a name without a task became %q", got)
	}
}

func TestAStoredPartGetsItsNumberBackUnlessItHasBytes(t *testing.T) {
	const link = "https://hoster.example/file/1/film.part2.rar"
	waiting := &core.Task{URL: link, Name: "Film.rar", Filename: "Film.rar", Status: core.StatusQueued}
	if !restoreVolumeName(waiting) || waiting.Name != "Film.part2.rar" || waiting.Filename != "Film.part2.rar" {
		t.Errorf("the waiting part is %q, written as %q", waiting.Name, waiting.Filename)
	}
	failed := &core.Task{URL: link, Name: "Film.rar", Status: core.StatusError}
	if !restoreVolumeName(failed) || failed.Name != "Film.part2.rar" {
		t.Errorf("the failed part without bytes is %q", failed.Name)
	}
	for _, kept := range []*core.Task{
		{URL: link, Name: "Film.rar", Status: core.StatusDone},
		{URL: link, Name: "Film.rar", Status: core.StatusError, Loaded: 10},
		{URL: link, Name: "Film.rar", Status: core.StatusPaused, Loaded: 10},
		{URL: link, Name: link, Status: core.StatusQueued},
	} {
		if name := kept.Name; restoreVolumeName(kept) || kept.Name != name {
			t.Errorf("a %s row with %d bytes went from %q to %q", kept.Status, kept.Loaded, name, kept.Name)
		}
	}
}

func TestAStoredPartParkedAsACopyOfAnotherIsQueuedAgain(t *testing.T) {
	const link = "https://hoster.example/file/1/film.part2.rar"
	parked := &core.Task{URL: link, Name: "Film.rar", Status: core.StatusQueued, MirrorOf: "1"}
	if !restoreVolumeName(parked) || !parked.Enabled || parked.MirrorOf != "" {
		t.Errorf("%s is enabled %v as a copy of %q", parked.Name, parked.Enabled, parked.MirrorOf)
	}
	copied := &core.Task{URL: link, Name: "Film.part2.rar", Status: core.StatusQueued, MirrorOf: "1"}
	if restoreVolumeName(copied) || copied.Enabled || copied.MirrorOf != "1" {
		t.Errorf("a real copy is enabled %v as a copy of %q", copied.Enabled, copied.MirrorOf)
	}
}

// An archive that failed on a full disk unpacks by itself once there is room,
// and not before.
func TestAnUnpackingThatRanOutOfRoomIsTriedAgain(t *testing.T) {
	vol := installVolume(t, 10*gib, true)
	a, base := newRuleApp(t, func(s *settings.Settings, _ string) {
		s.Extract, s.VerifyChecksums = true, false
		s.ArchiveDisposal = "delete"
		s.DiskReserve, s.DiskLowSpace, s.DiskCriticalSpace = gib, 0, 0
	})
	paths := extracttest.WriteRarSet(t, base, "set", extracttest.RarSet(1024,
		extracttest.File{Name: "movie.bin", Body: bytes.Repeat([]byte("m"), 1500)},
	))
	stageDone(t, a, "1", filepath.Base(paths[0]))
	stageDone(t, a, "2", filepath.Base(paths[1]))
	full := func(size int64) {
		editTask(a, "1", func(task *core.Task) {
			task.Size, task.Unpack = size, core.UnpackFailed
			task.SetError(extractErrorPrefix+syscall.ENOSPC.Error(), core.CodeDiskFull, nil)
		})
	}
	tried := func() bool { _, ok := jobFor(a, "1"); return ok }

	full(20 * gib)
	a.retryFullUnpacks()
	if tried() {
		t.Fatal("an archive larger than the room was tried")
	}

	full(gib)
	a.mu.Lock()
	a.unpackLocked().fullAt["1"] = 10 * gib
	a.mu.Unlock()
	a.retryFullUnpacks()
	if tried() {
		t.Fatal("it was tried again with no more room than when it failed")
	}

	vol.set(12*gib, true)
	a.retryFullUnpacks()
	waitFor(t, "the job settling", func() bool {
		j, ok := jobFor(a, "1")
		return ok && (j.Status == ExtractDone || j.Status == ExtractFailed)
	})
	if j, _ := jobFor(a, "1"); j.Status != ExtractDone {
		t.Fatalf("the job ended %q: %s", j.Status, j.Error)
	}
	for _, p := range paths {
		if fileExists(p) {
			t.Errorf("%s is still there after unpacking", filepath.Base(p))
		}
	}
}

// runOutOfRoom unpacks an archive with before bytes free at its start, which
// fails on a full disk and leaves after bytes free.
func runOutOfRoom(t *testing.T, before, after uint64) (*App, *fakeVolume) {
	t.Helper()
	vol := installVolume(t, before, true)
	a, base := newRuleApp(t, func(s *settings.Settings, _ string) {
		s.Extract, s.VerifyChecksums = true, false
		s.DiskReserve, s.DiskLowSpace, s.DiskCriticalSpace = gib, 0, 0
	})
	paths := extracttest.WriteRarSet(t, base, "set", extracttest.RarSet(1<<20,
		extracttest.File{Name: "movie.bin", Body: bytes.Repeat([]byte("m"), 1500)},
	))
	stageDone(t, a, "1", filepath.Base(paths[0]))
	a.mu.Lock()
	target, path := a.extractCandidateLocked(a.tasks["1"])
	id := a.enqueueExtractLocked(target, path).ID
	a.mu.Unlock()
	waitFor(t, "the job settling", func() bool {
		j, _ := jobFor(a, "1")
		return j.Status == ExtractDone || j.Status == ExtractFailed
	})
	// The archive is too small to fill anything, so its job fails by hand.
	a.mu.Lock()
	a.unpackLocked().jobs[id].Status = ExtractRunning
	opts := a.extractOptionsFor(a.tasks["1"], a.Settings.Get())
	a.mu.Unlock()
	vol.set(after, true)
	a.settleExtraction(id, opts, nil, nil, errUnpackNoRoom)
	return a, vol
}

func TestAFullDiskWhileUnpackingIsRemembered(t *testing.T) {
	a, _ := runOutOfRoom(t, 100*mib, 3*gib)
	a.mu.Lock()
	defer a.mu.Unlock()
	at, known := a.unpackLocked().fullAt["1"]
	if code := a.tasks["1"].ErrorCode; !known || at != 3*gib || code != core.CodeDiskFull {
		t.Errorf("remembered %d (%v) with code %q, want %d and %q", at, known, code, 3*gib, core.CodeDiskFull)
	}
}

// Btrfs and ZFS report the room of deleted files a little later.
func TestRoomThatComesBackLateStartsNoUnpacking(t *testing.T) {
	a, vol := runOutOfRoom(t, 12*gib, gib)
	vol.set(12*gib, true)
	a.retryFullUnpacks()
	if n := len(a.ExtractJobs()); n != 1 {
		t.Fatalf("there are %d jobs with no more room than the first had", n)
	}
	vol.set(13*gib, true)
	a.retryFullUnpacks()
	if n := len(a.ExtractJobs()); n != 2 {
		t.Errorf("there are %d jobs with 1 GiB more, want a second one", n)
	}
}
