package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/collide"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/extract"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

// The answers to a conflict, by the version that stays.
const (
	KeepExisting = "existing"
	KeepNew      = "new"
	KeepBoth     = "both"
)

// ErrNoConflict is an answer for a download that is not waiting on a file in
// its way.
var ErrNoConflict = errors.New("the download is not waiting for a decision about a file in its way")

// ErrConflictChanged is an answer about a file that has changed since it was
// shown, so the answer may not be about the file that is there now.
var ErrConflictChanged = errors.New("the file in the way has changed since it was shown")

// ErrUnknownAnswer is an answer other than KeepExisting, KeepNew or KeepBoth.
var ErrUnknownAnswer = errors.New("keep must be existing, new or both")

// collisionFor is the policy t's download runs under: the answer somebody gave
// about its file, or else its category's rule. CollisionFor resolves that
// rule, since ParsePolicy alone would turn an unset category rule into rename.
func collisionFor(t *core.Task, cfg settings.Settings) collide.Policy {
	if t.Collision != "" {
		return collide.ParsePolicy(t.Collision)
	}
	return collide.ParsePolicy(cfg.CollisionFor(t.Category))
}

// conflictTarget is where t's file lands in dir, under the name that would
// actually be written.
func conflictTarget(dir string, t *core.Task) string {
	return filepath.Join(dir, diskName(collide.SafeName(t.Name)))
}

// conflictAt describes the file at target, and reports false when there is
// none. A folder of that name does not count: it is no version of the download
// to keep or replace, and the download fails on it as under skip.
func conflictAt(target string, maxAttempts int) (core.Conflict, bool) {
	fi, err := os.Stat(target)
	if err != nil || !fi.Mode().IsRegular() {
		return core.Conflict{}, false
	}
	c := core.Conflict{Path: target, Size: fi.Size(), Modified: fi.ModTime().UTC()}
	if maxAttempts <= 0 {
		maxAttempts = collide.DefaultMaxAttempts
	}
	// The name collide.Rename would claim, counting from 2 as it does.
	dir, name := filepath.Split(target)
	for n := 2; n <= maxAttempts; n++ {
		candidate := collide.Counted(name, n)
		if _, err := os.Lstat(filepath.Join(dir, candidate)); errors.Is(err, fs.ErrNotExist) {
			c.BothName = candidate
			break
		}
	}
	return c, true
}

// askAgainLocked puts a download back in the queue when its backend met a
// file in its way under the policy to ask, which happens when only the server
// named the file. The next dispatch pass then finds the file and asks. It
// reports false, leaving the failure as it is, when no such file is there.
// Caller holds a.mu.
func (a *App) askAgainLocked(t *core.Task) bool {
	if collisionFor(t, a.Settings.Get()) != collide.Ask {
		return false
	}
	target := conflictTarget(a.dirFor(t), t)
	if _, ok := conflictAt(target, 0); !ok || a.ownFileLocked(t).at(target) {
		return false
	}
	t.Status = core.StatusQueued
	t.ClearFailure()
	t.Loaded, t.Speed = 0, 0
	t.Note = ""
	t.StalledSince = time.Time{}
	delete(a.active, t.ID)
	delete(a.started, t.ID)
	if !slices.Contains(a.queue, t.ID) {
		a.queue = append(a.queue, t.ID)
	}
	return true
}

// freeName is the name a task's file takes beside one called name that is in
// its way, under the policy to keep both, for a backend that names its files
// itself. It reports false under any other policy or with no name left.
func (a *App) freeName(taskID, name string) (string, bool) {
	cfg := a.Settings.Get()
	a.mu.Lock()
	t := a.tasks[taskID]
	if t == nil || collisionFor(t, cfg) != collide.Rename {
		a.mu.Unlock()
		return "", false
	}
	c := *t
	a.mu.Unlock()
	dir := a.dirFor(&c)
	name = diskName(collide.SafeName(name))
	max := cfg.CollisionMaxAttempts
	if max <= 0 {
		max = collide.DefaultMaxAttempts
	}
	for n := 2; n <= max; n++ {
		candidate := collide.Counted(name, n)
		if _, err := os.Lstat(filepath.Join(dir, candidate)); errors.Is(err, fs.ErrNotExist) {
			return candidate, true
		}
	}
	return "", false
}

// ResolveConflict answers a download waiting on a file in its way. Keeping
// the existing file finishes the download with that file and writes nothing,
// keeping the new one moves the file to the trash and starts the download, and
// keeping both writes the download under the next free numbered name.
func (a *App) ResolveConflict(id, keep string) error {
	if keep != KeepExisting && keep != KeepNew && keep != KeepBoth {
		return ErrUnknownAnswer
	}
	a.mu.Lock()
	t := a.tasks[id]
	if t == nil || t.Status != core.StatusQueued || t.Waiting != core.WaitingConflict || t.Conflict == nil {
		a.mu.Unlock()
		return ErrNoConflict
	}
	shown := *t.Conflict
	now, ok := conflictAt(shown.Path, a.Settings.Get().CollisionMaxAttempts)
	if !ok || now.Size != shown.Size || !now.Modified.Equal(shown.Modified) {
		a.mu.Unlock()
		return ErrConflictChanged
	}
	switch keep {
	case KeepExisting:
		// Finished the way a reclaimed download is, without extraction or
		// scripts, since nothing was fetched. File stays empty: the file was
		// there before the download, and removing the row with its files must
		// not take it.
		a.dequeueLocked(id)
		t.Status = core.StatusDone
		t.Size, t.Loaded, t.Speed = shown.Size, shown.Size, 0
		t.ClearFailure()
		t.Waiting, t.Conflict = core.WaitingNone, nil
		t.Retries, t.NextTry, t.MaxTries = 0, time.Time{}, 0
		t.ChangedAt = time.Now()
		a.forgetLinkLocked(t)
	case KeepNew:
		// Moved here rather than left to the overwrite policy, which only the
		// engine honours: yt-dlp names its own files.
		if err := extract.Trash(shown.Path, a.trashRootFor(t)); err != nil {
			a.mu.Unlock()
			return fmt.Errorf("could not move %s to the trash: %w", shown.Path, err)
		}
		t.Collision = string(collide.Overwrite)
	case KeepBoth:
		t.Collision = string(collide.Rename)
	}
	a.dispatchLocked()
	c := a.copyLocked(t)
	a.mu.Unlock()
	a.publish(&c)
	return nil
}
