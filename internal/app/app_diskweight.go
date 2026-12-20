package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver/ytdlp"
)

// doomed is what a removal with files deletes of one download.
type doomed struct {
	own leftover
	// transfer is what the download itself writes, work what yt-dlp leaves
	// beside its file.
	transfer, work []string
	unpacked       []core.UnpackOutput
	// finished is a download with all its bytes. loaded caps an unfinished
	// one's, since most backends claim the full size before the first byte
	// arrives.
	finished bool
	loaded   int64
}

// DiskWeight is how many files and bytes a removal of ids with their files
// would delete, taking them in that order as RemoveTasks does, with what
// unpacking wrote. Files already deleted by hand count for nothing, and so
// does what a download outside ids uses as well.
func (a *App) DiskWeight(ids []string) (files int, bytes int64) {
	a.mu.Lock()
	gone := map[string]bool{}
	users := a.fileUsersLocked()
	var all []doomed
	for _, id := range ids {
		if t := a.tasks[id]; t != nil && !gone[id] {
			gone[id] = true
			all = append(all, a.doomedLocked(t, gone, users))
		}
	}
	a.mu.Unlock()

	counted := map[string]bool{}
	weigh := func(paths []string) (n int, size int64) {
		for _, p := range paths {
			p = filepath.Clean(p)
			fi, err := os.Lstat(p)
			if err != nil || !fi.Mode().IsRegular() || counted[p] {
				continue
			}
			counted[p] = true
			n++
			size += fi.Size()
		}
		return n, size
	}
	var unpacked []core.UnpackOutput
	for _, d := range all {
		n, size := weigh(d.files())
		if !d.finished {
			size = min(size, d.loaded)
		}
		worked, left := weigh(d.work)
		files += n + worked
		bytes += size + left
		unpacked = append(unpacked, d.unpacked...)
	}
	n, size := outputWeight(unpacked)
	return files + n, bytes + size
}

// doomedLocked is what a removal deletes of t once the tasks in gone, t among
// them, are out of the list. Caller holds a.mu.
func (a *App) doomedLocked(t *core.Task, gone map[string]bool, users fileUsers) doomed {
	d := doomed{
		transfer: []string{a.usenetPartLocked(t), a.partFileLocked(t)},
		finished: t.Status == core.StatusDone || t.Status == core.StatusExtracting,
		loaded:   t.Loaded,
	}
	used := func(path string) bool { return users.ofFile(path, gone) }
	if t.File != "" && !used(t.File) {
		d.own = leftoverOf(t)
		d.own.sidecars = slices.DeleteFunc(sidecarsOf(t), used)
		d.transfer = append(d.transfer, a.torrentLeftoverLocked(t).files()...)
	}
	d.work = ytdlp.Leftovers(a.downloadFolders(t), slices.DeleteFunc(slices.Clone(t.WorkFiles), used))
	for _, o := range t.Unpacked {
		if !users.ofOutput(o.Path, gone) {
			d.unpacked = append(d.unpacked, o)
		}
	}
	return d
}

// files lists the download's own file with its sidecars and what its transfer
// wrote. A finished download's file counts only while it is still the one that
// was downloaded, as the removal leaves any other where it is.
func (d doomed) files() []string {
	if d.own.path == "" || d.finished && !d.own.intact() {
		return d.transfer
	}
	return slices.Concat([]string{d.own.path}, d.own.sidecars, d.transfer)
}

// outputWeight is how many files and bytes deleting outputs takes.
func outputWeight(outputs []core.UnpackOutput) (files int, bytes int64) {
	// Outer folders first, so what lies inside one that goes is counted once.
	slices.SortFunc(outputs, func(x, y core.UnpackOutput) int { return len(x.Path) - len(y.Path) })
	counted := map[string]bool{}
	for _, o := range outputs {
		if slices.ContainsFunc(foldersOf(o.Path), func(p string) bool { return counted[p] }) {
			continue
		}
		now, ok, why := spared(o)
		if !ok || why != "" {
			continue
		}
		counted[filepath.Clean(o.Path)] = true
		for _, size := range now.Files {
			files++
			bytes += size
		}
	}
	return files, bytes
}

// fileUsers finds the tasks that may use a path without comparing it to every
// task's, which takes seconds for a selection of thousands. named holds them
// by the name of each file they use, under by each folder a file of theirs
// lies in, both in lower case since a disk may ignore it.
type fileUsers struct {
	named, under map[string][]*core.Task
}

// fileUsersLocked indexes the list. Caller holds a.mu.
func (a *App) fileUsersLocked() fileUsers {
	u := fileUsers{named: map[string][]*core.Task{}, under: map[string][]*core.Task{}}
	for _, t := range a.tasks {
		written := slices.Concat(sidecarsOf(t), t.WorkFiles)
		landed := make([]string, 0, len(t.Unpacked)+1)
		for _, o := range t.Unpacked {
			landed = append(landed, o.Path)
		}
		if t.File != "" {
			written, landed = append(written, t.File), append(landed, t.File)
		}
		for _, p := range written {
			name := strings.ToLower(filepath.Base(p))
			u.named[name] = append(u.named[name], t)
		}
		for _, p := range landed {
			for _, d := range foldersOf(strings.ToLower(p)) {
				u.under[d] = append(u.under[d], t)
			}
		}
	}
	return u
}

// ofFile reports whether a task outside gone has path as its file, beside it
// or among what yt-dlp wrote for it.
func (u fileUsers) ofFile(path string, gone map[string]bool) bool {
	return slices.ContainsFunc(u.named[strings.ToLower(filepath.Base(path))], func(t *core.Task) bool {
		return !gone[t.ID] && (uses(t, path) ||
			slices.ContainsFunc(sidecarsOf(t), func(s string) bool { return mayBeOneFile(s, path) }))
	})
}

// ofOutput reports whether a task outside gone has its file or something it
// unpacked at path or inside it.
func (u fileUsers) ofOutput(path string, gone map[string]bool) bool {
	other := func(t *core.Task) bool { return !gone[t.ID] && usesOutput(t, path) }
	return slices.ContainsFunc(u.under[strings.ToLower(filepath.Clean(path))], other) ||
		slices.ContainsFunc(u.named[strings.ToLower(filepath.Base(path))], other)
}

// foldersOf is path and every folder above it.
func foldersOf(path string) []string {
	p := filepath.Clean(path)
	out := []string{p}
	for d := filepath.Dir(p); d != p; p, d = d, filepath.Dir(d) {
		out = append(out, d)
	}
	return out
}
