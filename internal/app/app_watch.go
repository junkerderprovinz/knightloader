package app

// Drop folders and the jobs dropped into them. Nobody is at the collector for
// this intake, so every question it would ask has to be answered from the file
// itself.

import (
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/confirm"
	"github.com/junkerderprovinz/knightloader/internal/settings"
	"github.com/junkerderprovinz/knightloader/internal/watch"
)

// envWatchDirs names drop folders beyond the one in the settings, separated as
// the platform separates a path list.
//
// It is an environment variable rather than a setting because the settings
// form replaces the whole object on save, so a list no page renders would be
// wiped by the first unrelated save.
const envWatchDirs = "KL_WATCH_DIRS"

// watchFolders is the set of drop folders the configuration asks for, combined
// from the settings and the environment in one place.
func watchFolders(s settings.Settings) []watch.Folder {
	var out []watch.Folder
	seen := make(map[string]bool)
	add := func(dir string) {
		dir = strings.TrimSpace(dir)
		// A textual match only, so a repeated entry is not logged twice. The
		// watcher resolves two spellings of one directory itself.
		if dir == "" || seen[dir] {
			return
		}
		seen[dir] = true
		out = append(out, watch.Folder{Dir: dir})
	}
	add(s.WatchDir)
	for _, dir := range extraWatchDirs() {
		add(dir)
	}
	return out
}

func extraWatchDirs() []string { return filepath.SplitList(os.Getenv(envWatchDirs)) }

func watchedFolders(s settings.Settings) []string {
	var out []string
	for _, f := range watchFolders(s) {
		out = append(out, f.Dir)
	}
	return out
}

// CheckWatchFolders refuses next when it puts a watched folder, KL_WATCH_DIRS
// included, and a folder downloads are written to into each other (see
// settings.CheckWatchFolder).
func (a *App) CheckWatchFolders(next settings.Settings) error {
	return settings.CheckWatchFolder(a.DataDir, a.Settings.Get(), next, extraWatchDirs()...)
}

// CheckPickedFolder refuses a folder picked for single downloads when it
// overlaps a watched one.
func (a *App) CheckPickedFolder(dir string) error {
	return settings.CheckApartFromWatched(strings.TrimSpace(dir), watchedFolders(a.Settings.Get())...)
}

// applyWatchFolders makes the running watcher match the configuration. It runs
// on every settings change, so turning a folder on needs no restart.
//
// The watcher is reconciled rather than rebuilt, so an unrelated save does not
// restart every poller and lose what each knew about files still being copied.
func (a *App) applyWatchFolders(s settings.Settings) {
	folders := watchFolders(s)
	a.wmu.Lock()
	defer a.wmu.Unlock()
	overlaps := settings.WatchOverlaps(a.DataDir, s, watchedFolders(s)...)
	a.watchOverlaps.Store(&overlaps)

	w := a.watcher.Load()
	if len(folders) == 0 {
		if w != nil {
			a.watcher.Store(nil)
			_ = w.Close()
		}
		return
	}
	if w == nil {
		w, err := watch.New(watch.Options{Folders: folders, OnJob: a.onWatchIntake, Check: a.checkWatchJob})
		if err != nil {
			log.Printf("no drop folder could be watched (%v); intake is off", err)
			return
		}
		w.Start()
		a.watcher.Store(w)
		log.Printf("watching %s for dropped links", strings.Join(w.Dirs(), ", "))
		return
	}
	for _, err := range w.Apply(folders) {
		log.Printf("drop folder is not being watched: %v", err)
	}
	dirs := w.Dirs()
	if len(dirs) == 0 {
		// Every folder failed. Closing it means the next save builds a fresh
		// watcher.
		a.watcher.Store(nil)
		_ = w.Close()
		log.Print("no drop folder could be watched; intake is off")
		return
	}
	log.Printf("watching %s for dropped links", strings.Join(dirs, ", "))
}

// WatchOverlaps lists where a watched folder, KL_WATCH_DIRS included, overlaps
// a folder downloads are written to. It was looked up when the settings were
// applied, since a share that hangs must not hold up reading them.
func (a *App) WatchOverlaps() []settings.WatchOverlap {
	if o := a.watchOverlaps.Load(); o != nil && *o != nil {
		return *o
	}
	return []settings.WatchOverlap{}
}

// retryWatchFiles has every drop folder look again at the files it left lying,
// once something that can open them has been set up.
func (a *App) retryWatchFiles() {
	if w := a.watcher.Load(); w != nil {
		w.Retry()
	}
}

// WatchFolderMissing reports whether the drop folder dir was not there the last
// time its poller looked, without looking again (see watch.Watcher.Missing).
func (a *App) WatchFolderMissing(dir string) bool {
	w := a.watcher.Load()
	return w != nil && w.Missing(dir)
}

// onWatchIntake receives one job on the folder's polling goroutine and hands it
// off, so the poll is not blocked while the links resolve.
func (a *App) onWatchIntake(j watch.Job) {
	a.spawn(func() {
		a.stageWatchJob(j)
		// A crawl cut short by a shutdown says nothing about the file, so it
		// stays parked and is taken again on the next start.
		if j.File != nil && a.ctx.Err() == nil {
			j.File.Done()
		}
	})
}

// stageWatchJob carries out one dropped job: stage the links, write on what the
// file asked for, and only then start anything, so a folder override cannot
// arrive after a download has chosen where to write.
func (a *App) stageWatchJob(j watch.Job) {
	if j.File != nil {
		a.stageWatchFile(j.File, j.Package)
		return
	}
	staged := idsOf(a.addLinksWithPasswords(j.URLs, j.Package, j.Passwords, OriginWatch, LinkBatchOptions{}))
	if len(staged) == 0 {
		return
	}
	// What the file asks for applies to every row a yt-dlp link became.
	ids := a.withVariantFamilies(staged)
	a.applyWatchJobOptions(staged, ids, j)

	if j.Disabled {
		// Parked: added and kept, and never passed to ConfirmTasks or
		// StartTasks.
		a.SetEnabled(ids, false)
		return
	}
	if j.Forced {
		a.SetForced(ids, true)
	}
	// A forced link bypasses the confirm policy, since the file asked for it
	// explicitly. With AutoConfirm on, the batch waits out the countdown like
	// any other; the file's own AutoStart confirms at once only when it is off.
	switch {
	case j.Forced:
		a.StartTasks(ids)
	case a.Settings.Get().AutoConfirm:
		a.autoConfirm(ids)
	case j.AutoStart:
		a.ConfirmTasks(ids, confirm.Config{}, confirm.TriggerWatch)
	}
}

// applyWatchJobOptions writes what the job said onto the tasks it created: ids
// is every row, staged the one row per link that staging handed back. It runs
// after staging so the file's values override the Packagizer: the file is a
// request for these links, a rule a standing default.
func (a *App) applyWatchJobOptions(staged, ids []string, j watch.Job) {
	var (
		opts TaskOptions
		set  bool
	)
	switch {
	case j.Dir == "":
	case strings.HasPrefix(filepath.ToSlash(j.Dir), "//") && !a.InsideDownloadFolders(j.Dir):
		// Looking at a folder on another machine signs in there with the
		// Windows account.
		log.Printf("dropped job: the folder %q is on another machine and not among the download folders, so the usual folder is used", j.Dir)
	case a.CheckPickedFolder(j.Dir) != nil:
		log.Printf("dropped job: the folder %q and a watched one overlap, so the usual folder is used", j.Dir)
	default:
		dir := j.Dir
		opts.Dir, set = &dir, true
	}
	if j.Comment != "" {
		comment := j.Comment
		opts.Comment, set = &comment, true
	}
	if j.Chunks > 0 {
		chunks := j.Chunks
		opts.Chunks, set = &chunks, true
	}
	if j.Priority != nil {
		// Copied so no task shares the parsed job's pointer.
		priority := *j.Priority
		opts.Priority, set = &priority, true
	}
	if j.Extract != nil {
		extract := *j.Extract
		opts.AutoExtract, set = TriBool{Set: true, Value: &extract}, true
	}
	if set {
		if err := a.SetTaskOptions(ids, opts); err != nil {
			log.Printf("dropped job: %v", err)
		}
	}

	// SetTaskOptions rejects the whole request over one bad field, so a bad file
	// name gets its own call and cannot cost the folder and priority. It only
	// applies to a single-link job, and there to the staged row alone; one name
	// on twenty tasks would point them all at one file, and so would one name
	// on every row of a yt-dlp link.
	if j.Filename != "" && len(staged) == 1 {
		filename := a.keepVolumeOf(staged[0], strings.TrimSpace(j.Filename))
		if err := a.SetTaskOptions(staged, TaskOptions{Filename: &filename}); err != nil {
			log.Printf("dropped job: %v", err)
		}
	}
}
