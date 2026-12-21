package app

// Operations on a whole selection, and the cleanup classes that work out the
// selection themselves. Each takes ids in and returns the ids it touched, so
// the client does not have to refetch everything to find out.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/cnl"
	"github.com/junkerderprovinz/knightloader/internal/container"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/extract"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

// SetEnabled enables or disables links. A disabled link keeps its place,
// progress and package; everything that starts downloads passes it over,
// "resume everything" included, which is what sets it apart from a pause.
// A finished torrent enabled again seeds on, if it owes that.
func (a *App) SetEnabled(ids []string, enabled bool) []string {
	touched := a.editAndDispatch(ids, func(t *core.Task) { t.Enabled = enabled })
	if enabled {
		a.resumeSeeding()
	}
	return touched
}

// SetForced marks links to be started ahead of the limits.
func (a *App) SetForced(ids []string, forced bool) []string {
	return a.editAndDispatch(ids, func(t *core.Task) { t.Forced = forced })
}

// SetCategory files links under the category an id names, or under none for
// an empty one. As with a package move, a folder that already has a file in it
// is kept by every link going there, and only the others follow the category.
func (a *App) SetCategory(ids []string, category string) []string {
	id := settings.CategoryID(category)
	a.mu.Lock()
	members := a.sharingLinksLocked(ids)
	a.keepFoldersLocked(members, func(t *core.Task) { t.Category = id })
	copies := make([]taskCopy, 0, len(members))
	for _, t := range members {
		t.Category = id
		copies = append(copies, a.copyLocked(t))
	}
	a.mu.Unlock()
	a.publishTasks(copies)
	return idsOf(members)
}

// PauseTasks pauses the running and waiting links among ids and leaves every
// other link as it is, so a whole package can be named without staged,
// finished or unpacking links changing state. Nothing is dispatched until all
// of them are out of the queue, or the slot the first one frees would go to
// the next one on the list.
func (a *App) PauseTasks(ids []string) []string {
	type pausing struct{ id, resolver string }
	a.mu.Lock()
	var stopped []pausing
	var touched []string
	var copies []taskCopy
	for _, id := range ids {
		t := a.tasks[id]
		if t == nil || (t.Status != core.StatusRunning && t.Status != core.StatusQueued) {
			continue
		}
		if a.active[id] {
			delete(a.active, id)
			stopped = append(stopped, pausing{id, t.Resolver})
		}
		a.dequeueLocked(id)
		t.Status = core.StatusPaused
		t.Speed = 0
		t.StalledSince = time.Time{}
		touched = append(touched, id)
		copies = append(copies, a.copyLocked(t))
	}
	if len(touched) > 0 {
		a.dispatchLocked()
	}
	a.mu.Unlock()
	a.publishTasks(copies)
	// As in stop: the state the app commanded is recorded first, and a later
	// event from the backend can still correct it.
	for _, p := range stopped {
		a.backendFor(p.resolver).Pause(p.id)
	}
	return touched
}

// ResumeTasks puts the paused links among ids back in the wait queue and
// leaves the rest alone.
func (a *App) ResumeTasks(ids []string) []string {
	a.mu.Lock()
	var resumed []*core.Task
	for _, id := range ids {
		t := a.tasks[id]
		if t == nil || t.Status != core.StatusPaused || a.active[id] {
			continue
		}
		t.Status = core.StatusQueued
		t.Speed = 0
		a.dequeueLocked(id)
		a.queue = append(a.queue, id)
		resumed = append(resumed, t)
	}
	if len(resumed) > 0 {
		a.dispatchLocked()
	}
	// Copied after dispatching, as in startTasks.
	copies := a.copiesLocked(resumed)
	a.mu.Unlock()
	a.publishTasks(copies)
	return idsOf(resumed)
}

// editAndDispatch is editAll for flags the dispatcher reads, followed by a
// dispatch pass so that switching a link back on starts it right away.
func (a *App) editAndDispatch(ids []string, edit func(*core.Task)) []string {
	touched := a.editAll(ids, edit)
	if len(touched) > 0 {
		a.mu.Lock()
		a.dispatchLocked()
		a.mu.Unlock()
	}
	return touched
}

// editAll applies edit to every named task under one lock and publishes the
// result. edit runs with a.mu held and must not block.
func (a *App) editAll(ids []string, edit func(*core.Task)) []string {
	a.mu.Lock()
	touched := make([]string, 0, len(ids))
	copies := make([]taskCopy, 0, len(ids))
	for _, id := range ids {
		t := a.tasks[id]
		if t == nil {
			continue
		}
		edit(t)
		touched = append(touched, id)
		copies = append(copies, a.copyLocked(t))
	}
	a.mu.Unlock()
	a.publishTasks(copies)
	return touched
}

// RemoveTasks removes a selection in one call, deleting downloaded files only
// when deleteFiles is set. A yt-dlp link that loses its last shown row loses
// its set-aside rows too (see strandedBy); they are not in the answer, which
// counts the rows somebody could see.
func (a *App) RemoveTasks(ids []string, deleteFiles bool) []string {
	aside := a.strandedBy(ids)
	removed := make([]string, 0, len(ids))
	wake := false
	for _, id := range ids {
		a.mu.Lock()
		_, known := a.tasks[id]
		a.mu.Unlock()
		if !known {
			continue
		}
		// removeTask also unfiles the mirror set, clears backend state and frees
		// a dispatch slot.
		if a.removeTask(id, deleteFiles) {
			wake = true
		}
		removed = append(removed, id)
	}
	// No countdown counts a set-aside row, so these need no wake.
	for _, id := range aside {
		a.removeTask(id, false)
	}
	if wake {
		a.wakeAutoConfirm()
	}
	return removed
}

// CleanupClass is one "clean up" entry: a rule that selects tasks for the user.
type CleanupClass string

const (
	// CleanupFinished is every completed download.
	CleanupFinished CleanupClass = "finished"
	// CleanupOffline is links the host says are gone.
	CleanupOffline CleanupClass = "offline"
	// CleanupDisabled is links that are switched off.
	CleanupDisabled CleanupClass = "disabled"
	// CleanupDuplicates is the same file staged more than once. The copy
	// furthest along is kept.
	CleanupDuplicates CleanupClass = "duplicates"
	// CleanupIncompleteArchives is every part of a multi-volume set that has a
	// dead part and so can never be unpacked.
	CleanupIncompleteArchives CleanupClass = "incompleteArchives"
)

// CleanupClasses lists the classes the menu is built from.
func CleanupClasses() []CleanupClass {
	return []CleanupClass{
		CleanupFinished, CleanupOffline, CleanupDisabled,
		CleanupDuplicates, CleanupIncompleteArchives,
	}
}

// CleanupPreview reports which tasks a cleanup class would remove, so the
// confirmation can name them.
func (a *App) CleanupPreview(class CleanupClass) ([]string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cleanupTargetsLocked(class)
}

// CleanupDigest is the checksum of a cleanup selection, which the preview hands
// out and the run is given back.
func CleanupDigest(ids []string) string {
	sorted := slices.Clone(ids)
	slices.Sort(sorted)
	sum := sha256.Sum256([]byte(strings.Join(sorted, "\n")))
	return hex.EncodeToString(sum[:])
}

// ErrCleanupChanged refuses a cleanup whose class no longer selects what its
// preview showed.
var ErrCleanupChanged = errors.New("the links in this class changed since the preview; look at the list again")

// Cleanup removes everything in a class, as long as the class still selects
// what the confirmed preview showed (digest), and returns what it removed with
// the undo token of RemoveTasksUndoable. A download that finished in between
// was never shown and is not taken along.
func (a *App) Cleanup(class CleanupClass, deleteFiles bool, digest string) (removed []string, token string, err error) {
	ids, err := a.CleanupPreview(class)
	if err != nil {
		return nil, "", err
	}
	if CleanupDigest(ids) != digest {
		return nil, "", ErrCleanupChanged
	}
	removed, token = a.RemoveTasksUndoable(ids, deleteFiles)
	return removed, token, nil
}

// cleanupTargetsLocked works out the selection for a class. Caller holds a.mu.
func (a *App) cleanupTargetsLocked(class CleanupClass) ([]string, error) {
	switch class {
	case CleanupFinished:
		return a.selectLocked(func(t *core.Task) bool { return t.Status == core.StatusDone }), nil
	case CleanupOffline:
		// Only a definite "gone"; a hoster refusing a probe must not make a
		// package disappear.
		return a.selectLocked(func(t *core.Task) bool { return t.Online == core.AvailOffline }), nil
	case CleanupDisabled:
		// A row a preset set aside is switched off too, but nobody sees it, and
		// removing it would leave nothing to bring back when the kind is ticked.
		return a.selectLocked(func(t *core.Task) bool { return !t.Enabled && !t.VariantOff }), nil
	case CleanupDuplicates:
		return a.duplicatesLocked(), nil
	case CleanupIncompleteArchives:
		return a.incompleteArchivesLocked(), nil
	}
	return nil, fmt.Errorf("%q is not a cleanup class; the app knows %s", class, joinClasses(CleanupClasses()))
}

// selectLocked returns every task keep accepts, in list order. Caller holds
// a.mu.
func (a *App) selectLocked(keep func(*core.Task) bool) []string {
	var out []*core.Task
	for _, t := range a.tasks {
		if keep(t) {
			out = append(out, t)
		}
	}
	sortByAge(out)
	ids := make([]string, 0, len(out))
	for _, t := range out {
		ids = append(ids, t.ID)
	}
	return ids
}

// duplicatesLocked returns every copy but the best of each duplicated
// download. The mirror set refuses duplicates at paste time, but a finished or
// failed download does not block a re-add. Caller holds a.mu.
func (a *App) duplicatesLocked() []string {
	groups := map[string][]*core.Task{}
	for _, t := range a.tasks {
		k := duplicateKey(t)
		groups[k] = append(groups[k], t)
	}
	var out []string
	for _, g := range groups {
		if len(g) < 2 {
			continue
		}
		sortByAge(g)
		// Keep the copy with the most bytes, or the oldest when none has
		// started.
		keep := 0
		for i, t := range g {
			if t.Loaded > g[keep].Loaded {
				keep = i
			}
		}
		for i, t := range g {
			if i != keep {
				out = append(out, t.ID)
			}
		}
	}
	sort.Strings(out)
	return out
}

// duplicateKey identifies a download: by file name and size, which matches the
// same file on two hosters, else by URL, else by id so it groups with nothing.
//
// What a yt-dlp row fetches is part of both keys. The rows of one link share
// its URL and its name, and the rows whose size is not known yet would
// otherwise all read as copies of one file, so confirming the link would hold
// back all but one of them, and a second pick of a video sent to download
// would be held back as a copy of the first.
func duplicateKey(t *core.Task) string {
	fetches := rowKey(t)
	if t.Name != "" && t.Name != t.URL && t.Size > 0 {
		return fmt.Sprintf("file\x00%s\x00%s\x00%d", fetches, strings.ToLower(t.Name), t.Size)
	}
	if t.URL != "" {
		return "url\x00" + fetches + "\x00" + strings.ToLower(t.URL)
	}
	return "id\x00" + t.ID
}

// incompleteArchivesLocked returns every task of a multi-volume set with a dead
// part (failed or offline). Sets whose parts are merely still running are left
// alone. Caller holds a.mu.
func (a *App) incompleteArchivesLocked() []string {
	sets := map[string][]*core.Task{}
	for _, t := range a.tasks {
		key, isVolume := extract.SetKey(t.Name)
		if !isVolume {
			continue
		}
		// Two releases with the same part names in different folders are two
		// sets.
		k := a.dirFor(t) + "\x00" + key
		sets[k] = append(sets[k], t)
	}
	var out []string
	for _, g := range sets {
		broken := false
		for _, t := range g {
			if t.Status == core.StatusError || t.Online == core.AvailOffline {
				broken = true
				break
			}
		}
		if !broken {
			continue
		}
		for _, t := range g {
			out = append(out, t.ID)
		}
	}
	sort.Strings(out)
	return out
}

// sortByAge sorts a selection in list order, so a preview and the removal that
// follows agree.
func sortByAge(in []*core.Task) {
	sort.Slice(in, func(i, j int) bool {
		if !in[i].CreatedAt.Equal(in[j].CreatedAt) {
			return in[i].CreatedAt.Before(in[j].CreatedAt)
		}
		return in[i].ID < in[j].ID
	})
}

// joinClasses lists the known classes for an error message.
func joinClasses(in []CleanupClass) string {
	out := make([]string, 0, len(in))
	for _, c := range in {
		out = append(out, string(c))
	}
	return strings.Join(out, ", ")
}

// AddDLCLinks stages what a DLC opened into, each link with the file name
// and size the DLC records, in the package it names unless pkg names one.
func (a *App) AddDLCLinks(c container.Contents, pkg string, origin core.Origin) []*core.Task {
	if pkg == "" {
		pkg = c.Package
	}
	links := make([]resolver.Result, 0, len(c.Files))
	for _, f := range c.Files {
		links = append(links, resolver.Result{DirectURL: f.URL, Name: f.Name, Size: f.Size})
	}
	return a.AddResolvedLinksFrom(links, pkg, origin)
}

// AddContainerCnL implements the Click'n'Load listener's ContainerAdder. The
// "crypted" field is a DLC, which a build with the DLC key opens here. Any
// page may post one, and opening it costs a request to a service, so one is
// opened at a time and cnl.ErrBusy turns the others away.
func (a *App) AddContainerCnL(data []byte, pkg string) error {
	if len(data) == 0 {
		return errors.New("no crypted content")
	}
	if err := container.ValidateDLC(data); err != nil {
		return err
	}
	if !container.CanOpenDLC() {
		return container.ErrNoDLCKey
	}
	if !a.cnlContainer.CompareAndSwap(false, true) {
		return cnl.ErrBusy
	}
	a.spawn(func() {
		defer a.cnlContainer.Store(false)
		links, err := container.OpenDLC(a.ctx, data)
		if err != nil {
			if a.ctx.Err() == nil {
				log.Printf("addcrypted (v1): %v", err)
				a.recordSkippedReason("Click'n'Load (addcrypted v1)", "container", err.Error())
			}
			return
		}
		links = slices.DeleteFunc(links, isMagnet)
		created := a.AddLinksFrom(links, pkg, OriginCnL)
		log.Printf("addcrypted (v1): %d links, %d staged", len(links), len(created))
	})
	return nil
}

// isMagnet reports whether link is a magnet, which a container posted through
// Click'n'Load may not bring in: a torrent would go on to share what it
// fetched, as the listener says of a plain submission.
func isMagnet(link string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(link)), "magnet:")
}

// UIState and SetUIState store opaque interface state between reloads, such as
// column widths and folded packages, so a new column needs no schema change.
func (a *App) UIState(key string) (string, error) { return a.Store.UIState(key) }

func (a *App) SetUIState(key, value string) error { return a.Store.SetUIState(key, value) }
