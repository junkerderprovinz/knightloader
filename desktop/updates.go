package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/appimage"
	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/knightloader/internal/flatpak"
	"github.com/junkerderprovinz/knightloader/internal/fsretry"
	"github.com/junkerderprovinz/knightloader/internal/mediatools"
	"github.com/junkerderprovinz/knightloader/internal/schedtask"
	"github.com/junkerderprovinz/knightloader/internal/settings"
	"github.com/junkerderprovinz/knightloader/internal/update"
)

// The first check waits for the window to settle; one a day
// follows. An installed copy looks every followEvery for a version the
// scheduled task has put in place.
var (
	updateAPI   = "https://api.github.com"
	firstCheck  = time.Minute
	followEvery = 10 * time.Minute
)

const checkEvery = 24 * time.Hour

// updateReadyEvent carries the version that waits for the next start, so an
// open window can say so.
const updateReadyEvent = "updateReady"

// updateThroughTask runs Update now for the copy installed for all users
// through the installer's scheduled task and passes on how far it has come.
// Where signed-in users may not start the task, updateElevated asks Windows
// for an administrator instead. The tests stand in for all of these.
var (
	updateThroughTask = runUpdateTask
	updateElevated    = runElevatedUpdate
	startUpdateTask   = func() error { return schedtask.Run(updateTask()) }
	installedVersion  = func() string { return update.InstalledVersion(product) }
)

// How often Update now looks at the task's record, and how long the task has
// to start before Update now stops waiting for it.
var (
	taskPoll  = 250 * time.Millisecond
	taskGrace = 15 * time.Second
)

// requestLasts is how long the task honours Update now's request. One the
// task never saw is past by the next daily run.
const requestLasts = 10 * time.Minute

// progressFile, in the installation's folder under ProgramData, is where the
// run of Update now that may write to Program Files records how far it has
// come and how it ended.
const progressFile = "update-progress.json"

// The scheduled task starts the program with updateFlag, Update now with
// nowFlag after it.
const (
	updateFlag = "--update"
	nowFlag    = "--now"
)

// progressEvery spaces out the elevated run's records while it downloads.
const progressEvery = 200 * time.Millisecond

// The failures of Update now the Version card puts in the reader's words.
var (
	errUpdating           = &update.Error{Code: "busy", Msg: "an update is already under way"}
	errNothingNewer       = &update.Error{Code: "nothingNewer", Msg: "there is no newer release to install"}
	errUpdatesFromStore   = &update.Error{Code: "fromStore", Msg: "a Flatpak is updated through Flatpak, from Flathub or a newer bundle"}
	errUpdatesFromPackage = &update.Error{Code: "fromPackage", Msg: "this copy came with a Linux package, and its package manager installs the updates"}
	errTaskUnavailable    = &update.Error{Code: "taskUnavailable", Msg: "the update task could not be started"}
	errTaskEnded          = &update.Error{Code: "taskEnded", Msg: "the update task ended without installing a new version, see update.log in the app's folder under ProgramData"}
	errRefused            = &update.Error{Code: "refused", Msg: "permission to run it was refused"}
)

// updater keeps the desktop app current. It is the only caller of
// update.Updater in its process, and busy keeps the daily check and the
// Install button from running at the same time.
type updater struct {
	u     *update.Updater
	logf  func(format string, args ...any)
	ready atomic.Pointer[string]
	busy  atomic.Bool
	// progress is what the Updates card shows of an update it asked for.
	progressMu sync.Mutex
	progress   update.Progress
	// announce tells the window which version waits for the next start.
	announce func(version string)
	// restart ends the program and starts the version Update now put in place.
	restart func() bool
	// swapping is held while the program is being replaced, and by shutdown
	// for good, so the process never exits halfway through a swap.
	swapping sync.Mutex
}

func newUpdater(logf func(format string, args ...any), announce func(version string)) *updater {
	up := &updater{
		logf:     logf,
		announce: announce,
	}
	up.u = &update.Updater{
		Repo:    update.Repo,
		Version: buildinfo.Version,
		Assets:  update.Assets,
		Keys:    update.ReleaseKeys,
		API:     updateAPI,
		// Long enough for the zip on a slow line, short enough that a
		// connection that stalls does not hold up every later check.
		Client:   &http.Client{Timeout: 30 * time.Minute},
		Logf:     logf,
		Progress: up.downloaded,
	}
	if image := appimage.Path(); image != "" {
		up.u.ForAppImage(image)
	}
	return up
}

// check asks the source the updates come from whether a newer release is out,
// so the Version card and Update now never disagree about it.
// It takes only what never changes after newUpdater, since an update may be
// writing the rest.
func (up *updater) check(ctx context.Context) update.Info {
	u := update.Updater{
		Repo:    up.u.Repo,
		Version: up.u.Version,
		API:     up.u.API,
		Client:  &http.Client{Timeout: 10 * time.Second},
	}
	return u.Info(ctx)
}

// leftTo says why this copy never replaces itself: Flatpak or a package manager
// owns its files. It is nil where the app updates itself.
func leftTo() error {
	switch {
	case flatpak.ID() != "":
		return errUpdatesFromStore
	case update.Packaged():
		return errUpdatesFromPackage
	}
	return nil
}

// run removes what the last update left and then checks for updates until ctx
// ends, whenever autoUpdate allows. A dev build never checks, since it has no
// version to compare, and a copy that somebody else installs leaves its files
// alone, see leftTo.
func (up *updater) run(ctx context.Context, autoUpdate func() bool) {
	if err := leftTo(); err != nil {
		up.logf("update: %v", err)
		return
	}
	up.u.Cleanup()
	if buildinfo.Version == "dev" {
		return
	}
	timer := time.NewTimer(firstCheck)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		if autoUpdate() {
			up.once(ctx)
		}
		timer.Reset(checkEvery)
	}
}

// follow is run for the installed copy, which cannot replace itself. It waits
// for the scheduled task to put a newer version in place and says once that it
// starts next time.
func (up *updater) follow(ctx context.Context) {
	// Update now in 2.9.4 and earlier left the installer it ran here.
	os.RemoveAll(filepath.Join(os.TempDir(), product+" update"))
	// The program an update replaced is in a folder only the task may change.
	if up.u.Leftover() {
		if err := startUpdateTask(); err != nil {
			up.logf("update: the task that removes the replaced program did not start: %v", err)
		}
	}
	tick := time.NewTicker(followEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if v := installedVersion(); update.Newer(v, buildinfo.Version) {
			// The task's own notice stays in the session it runs in, so
			// Explorer here would go on showing the old program's icon.
			if exe, err := os.Executable(); err == nil {
				update.IconChanged(exe)
			}
			up.waiting(v)
			return
		}
	}
}

func (up *updater) once(ctx context.Context) {
	if !up.busy.CompareAndSwap(false, true) {
		return
	}
	defer up.busy.Store(false)
	version, err := up.swap(ctx)
	switch {
	case err != nil:
		up.logf("update: %v", err)
	case version == "":
		up.logf("update: no newer release")
	}
	if !mediatools.SystemOnly() {
		up.updateUnrar(ctx)
	}
}

// swap downloads the newest release and puts it in place for the next start.
// It returns the version it put there, or "" when none is newer.
func (up *updater) swap(ctx context.Context) (string, error) {
	rel, err := up.u.Check(ctx)
	if err != nil || rel == nil {
		return "", err
	}
	up.nameDownload(rel.Version)
	download, err := up.u.Fetch(ctx, rel)
	if err != nil {
		return "", fmt.Errorf("not updating to %s: %w", rel.Version, err)
	}
	defer os.Remove(download)

	up.swapping.Lock()
	err = up.u.Swap(download, rel)
	up.swapping.Unlock()
	if err != nil {
		return "", fmt.Errorf("not updating to %s: %w", rel.Version, err)
	}
	up.logf("update: %s is in place and starts next time", rel.Version)
	up.waiting(rel.Version)
	return rel.Version, nil
}

// waiting records that version starts next time and tells the window. A card
// still showing an earlier failure offers Restart instead, while one that is
// downloading settles when its own run ends.
func (up *updater) waiting(version string) {
	up.ready.Store(&version)
	up.progressMu.Lock()
	if up.progress.State != update.Downloading {
		up.progress = update.Progress{State: update.Ready, Version: version}
	}
	up.progressMu.Unlock()
	up.announce(version)
}

// install is the Version card's Update now: it fetches the newest release in
// the background, reports how far it has come through progress, puts it in
// place as the daily check does and restarts into it. The copy installed for
// all users cannot write to its folder, so the installer's scheduled task does
// that part.
func (up *updater) install(ctx context.Context, installed bool) error {
	if err := leftTo(); err != nil {
		up.logf("update: %v", err)
		return err
	}
	if !up.busy.CompareAndSwap(false, true) {
		up.logf("update: %v", errUpdating)
		return errUpdating
	}
	up.setProgress(update.Progress{State: update.Downloading})
	go func() {
		defer up.busy.Store(false)
		ctx, cancel := context.WithTimeout(ctx, time.Hour)
		defer cancel()
		done, err := up.installNow(ctx, installed)
		if err != nil {
			up.logf("update: %v", err)
			up.setProgress(update.Progress{State: update.Failed, Error: err.Error(), Code: update.Code(err)})
			return
		}
		up.setProgress(done)
		if up.restart != nil {
			up.restart()
		}
	}()
	return nil
}

func (up *updater) installNow(ctx context.Context, installed bool) (update.Progress, error) {
	// A version already waiting needs only a restart.
	if v := up.readyVersion(); v != "" {
		return update.Progress{State: update.Ready, Version: v}, nil
	}
	if !installed {
		v, err := up.swap(ctx)
		if err == nil && v == "" {
			err = errNothingNewer
		}
		return update.Progress{State: update.Ready, Version: v}, err
	}

	// The daily run of the task may have been first, and Update now would then
	// start from the new program and find nothing newer than itself.
	if p, ok := up.installedNewer(); ok {
		return p, nil
	}
	progress := func(p update.Progress) {
		if p.State == update.Downloading {
			up.setProgress(p)
		}
	}
	err := updateThroughTask(ctx, progress)
	if errors.Is(err, errTaskUnavailable) {
		up.logf("update: %v, so Windows asks for an administrator", err)
		err = updateElevated(ctx, progress)
	}
	if p, ok := up.installedNewer(); ok {
		return p, nil
	}
	if err == nil {
		err = errNothingNewer
	}
	return update.Progress{}, err
}

// installedNewer reports a newer version in place of the copy installed for
// all users as ready for a restart.
func (up *updater) installedNewer() (update.Progress, bool) {
	v := installedVersion()
	if !update.Newer(v, up.u.Version) {
		return update.Progress{}, false
	}
	up.logf("update: %s is in place and starts next time", v)
	up.waiting(v)
	return update.Progress{State: update.Ready, Version: v}, true
}

// updateNow is the run of Update now that may write to Program Files, in the
// scheduled task or as an administrator: it puts the newest release in place
// of the copy installed for all users, whatever the switch says, and keeps the
// record at path telling the window how far it has come.
func (up *updater) updateNow(ctx context.Context, path string) error {
	var last time.Time
	up.setProgress(update.Progress{State: update.Downloading})
	writeProgress(path, up.currentProgress())
	up.u.Progress = func(done, total int64) {
		up.downloaded(done, total)
		if time.Since(last) >= progressEvery {
			last = time.Now()
			writeProgress(path, up.currentProgress())
		}
	}
	v, err := up.swap(ctx)
	if err == nil && v == "" {
		err = errNothingNewer
	}
	if err != nil {
		up.logf("update: %v", err)
		writeProgress(path, update.Progress{State: update.Failed, Error: err.Error(), Code: update.Code(err)})
		return err
	}
	// The new version is in place, and the window finds it there once this
	// run ends well, so a record that cannot be written fails nothing.
	if err := writeProgress(path, update.Progress{State: update.Ready, Version: v}); err != nil {
		up.logf("update: recording that %s is in place: %v", v, err)
	}
	return nil
}

// followTask passes on the download that the record at path shows for a task
// started at started, until the record says how the run ended. A task that
// ends without a last word, or never starts, gives errTaskEnded.
func followTask(ctx context.Context, path string, started time.Time, progress func(update.Progress), running func() bool) error {
	for {
		p, ok := recordSince(path, started)
		switch {
		case ok && p.State == update.Ready:
			return nil
		case ok && p.State == update.Failed:
			return &update.Error{Code: p.Code, Msg: p.Error}
		case ok && p.State == update.Downloading:
			progress(p)
		}
		// A task that ended halfway leaves its download behind in the record.
		if !running() && time.Since(started) >= taskGrace {
			// The task may have written its last word as it ended.
			if p, ok := recordSince(path, started); ok && (p.State == update.Ready || p.State == update.Failed) {
				continue
			}
			return errTaskEnded
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(taskPoll):
		}
	}
}

// recordSince reads the record at path unless an earlier run left it.
func recordSince(path string, started time.Time) (update.Progress, bool) {
	info, err := os.Stat(path)
	if err != nil || info.ModTime().Before(started) {
		return update.Progress{}, false
	}
	p, err := readProgress(path)
	return p, err == nil
}

// requested reports whether the switch file holds an Update now the task has
// not answered in record yet, recent enough to have come from a click in the
// window.
func requested(switchFile, record string, now time.Time) bool {
	at := settings.UpdateRequested(switchFile)
	if at.IsZero() || now.Sub(at) > requestLasts || at.Sub(now) > time.Minute {
		return false
	}
	if info, err := os.Stat(record); err == nil && !at.After(info.ModTime()) {
		return false
	}
	return true
}

// writeProgress replaces the record at path in one step, so the window never
// reads half of it. The tests watch it.
var writeProgress = func(path string, p update.Progress) error {
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return fsretry.Replace(path, data, 0o644)
}

func readProgress(path string) (update.Progress, error) {
	var p update.Progress
	data, err := os.ReadFile(path)
	if err != nil {
		return p, err
	}
	return p, json.Unmarshal(data, &p)
}

func (up *updater) setProgress(p update.Progress) {
	up.progressMu.Lock()
	up.progress = p
	up.progressMu.Unlock()
}

// downloaded counts the bytes of a download the card asked for. The daily
// check's own downloads leave the card alone.
func (up *updater) downloaded(done, total int64) {
	up.progressMu.Lock()
	defer up.progressMu.Unlock()
	if up.progress.State == update.Downloading {
		up.progress.Done, up.progress.Total = done, total
	}
}

// nameDownload puts the version in a download the card asked for.
func (up *updater) nameDownload(version string) {
	up.progressMu.Lock()
	defer up.progressMu.Unlock()
	if up.progress.State == update.Downloading {
		up.progress.Version = version
	}
}

// currentProgress is what GET /api/system/update-install answers.
func (up *updater) currentProgress() update.Progress {
	up.progressMu.Lock()
	defer up.progressMu.Unlock()
	return up.progress
}

// readyVersion is the version waiting for the next start, or "".
func (up *updater) readyVersion() string {
	if v := up.ready.Load(); v != nil {
		return *v
	}
	return ""
}

// stop takes the swap lock and keeps it, so a swap under way finishes and none
// starts while the program exits.
func (up *updater) stop() {
	up.swapping.Lock()
}
