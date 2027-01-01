package app

// The wait queue: what is in it, in which order, and the master switch that
// decides whether anything leaves it at all.

import (
	"cmp"
	"errors"
	"fmt"
	"log"
	"maps"
	"slices"
	"sort"
	"sync"
	"time"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"github.com/junkerderprovinz/knightloader/internal/confirm"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/dedupe"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
	"github.com/junkerderprovinz/knightloader/internal/rules"
	"github.com/junkerderprovinz/knightloader/internal/schedule"
)

// StartResult is what a start actually did, so the interface can say why
// nothing moved: the queue was halted, the named tasks were held back or
// disabled, or the ids matched nothing.
type StartResult struct {
	// Started is how many tasks left the collector for the queue.
	Started int `json:"started"`
	// Skipped is how many named tasks the holding area keeps, for a link-filter
	// rule or a banned tracker. Only Restore releases them.
	Skipped int `json:"skipped"`
	// Disabled is how many were passed over because their own switch is off.
	// It is separate from Skipped because the cure differs: turn the switch
	// back on rather than Restore.
	Disabled int `json:"disabled"`
	// Released reports that this start lifted a halt the user had set by hand,
	// so the interface can flip the master switch without waiting for a poll.
	Released bool `json:"released"`
	// Blocked reports that a schedule window is pausing the queue: the tasks
	// are queued and wait for the window to end. It is a separate flag because
	// the interface says a different sentence for it.
	Blocked bool `json:"blocked"`
	// AskOffline and AskDupes are how many offline links and links already in
	// the list wait on a person's answer. When either is set nothing has moved,
	// and Others is how many links start whatever the answers are.
	AskOffline int `json:"askOffline"`
	AskDupes   int `json:"askDupes"`
	Others     int `json:"others"`
	// The links that stayed in the collector, and those taken out of the list,
	// as the answers or the settings said. A link that is both offline and a
	// duplicate counts as offline.
	OfflineLeft    int `json:"offlineLeft"`
	OfflineRemoved int `json:"offlineRemoved"`
	DupesLeft      int `json:"dupesLeft"`
	DupesRemoved   int `json:"dupesRemoved"`
}

// StartTasks moves collected tasks into the download queue and dispatches them.
// An empty id list starts every collected task, offline links and duplicates
// included.
//
// This is the entrance for automation (auto-confirm, a watch folder, a forced
// selection), and it never touches the master switch; otherwise a link arriving
// from the browser extension would restart a stopped queue.
// StartTasksByHand is the one that releases a halt.
func (a *App) StartTasks(ids []string) StartResult {
	return a.startTasks(ids, false, confirm.Config{OnDupes: confirm.Include, OnOffline: confirm.Include})
}

// StartTasksByHand is StartTasks for a start somebody pressed: it also releases
// a halt they set by hand, since pressing start on a queue they stopped asks
// for exactly that. A schedule window is never overridden, only reported.
//
// answer is their answer about the duplicates and the offline links among the
// start. A field set to confirm.Ask lets the setting decide and, where it says
// Ask, nothing moves and the result counts the links to ask about. An empty
// field follows the setting for a caller with nobody to ask.
func (a *App) StartTasksByHand(ids []string, answer confirm.Config) StartResult {
	return a.startTasks(ids, true, answer)
}

// StartTasksUnattended is StartTasks for a caller that has not weighed the
// duplicates and offline links itself, such as an agent's tool call: they go as
// the settings say, and their Ask leaves them in the collector.
func (a *App) StartTasksUnattended(ids []string) StartResult {
	return a.startTasks(ids, false, confirm.Config{})
}

// startPolicy settles what a start does with one kind of link. Only an answer
// of Ask can bring a question back, and only when the setting is Ask too.
// Every other start has nobody to put it to.
func startPolicy(answer, setting confirm.Policy) confirm.Policy {
	if answer == confirm.Ask {
		return confirm.Resolve(confirm.UseGlobal, setting, true)
	}
	return confirm.Resolve(answer, setting, false)
}

func (a *App) startTasks(ids []string, byHand bool, answer confirm.Config) StartResult {
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	all := len(ids) == 0
	// Settings has its own lock; reading it first keeps the critical section
	// about a.tasks.
	cfg := a.Settings.Get()
	addAtTop := cfg.AddAtTop
	policy := confirm.Config{
		OnDupes:   startPolicy(answer.OnDupes, confirm.Policy(cfg.DupesOnStart)),
		OnOffline: startPolicy(answer.OnOffline, confirm.Policy(cfg.OfflineOnStart)),
	}
	// The timetable's answer without the manual switch, which tells a halt the
	// user set from a configured window.
	scheduledPause := a.sched.Suspension().At(schedule.Compile(cfg.Schedule), time.Now(), schedule.State{Limit: cfg.SpeedLimit}).Paused
	var out StartResult
	a.mu.Lock()
	var toStart []*core.Task
	for id, t := range a.tasks {
		if t.Status != core.StatusCollected || !(all || want[id]) {
			continue
		}
		if t.Skipped {
			// Held back: counted so the answer can say so, never started.
			// Only Restore releases it.
			out.Skipped++
			continue
		}
		if t.VariantOff {
			// Out of view by the host's preset, not by anybody's switch, so
			// it is not counted as disabled either.
			continue
		}
		// The user's own switch holds for a start by id as well as for "start
		// everything".
		if !t.Enabled {
			out.Disabled++
			continue
		}
		toStart = append(toStart, t)
	}
	toStart, held := a.weighLocked(toStart, policy)
	if held.askOffline+held.askDupes > 0 {
		a.mu.Unlock()
		return StartResult{AskOffline: held.askOffline, AskDupes: held.askDupes, Others: len(toStart)}
	}
	// toStart was filled from a map, so equal stamps need a tiebreak that
	// does not change from one run to the next.
	sortByAge(toStart)
	now, placed := a.stamps.next(), false
	for _, t := range toStart {
		t.Status = core.StatusQueued
		t.QueuedAt = now
		placed = placed || t.Position != 0
		// A confirmed link has no countdown pending.
		t.ConfirmDue = time.Time{}
		// The reason goes with the error sentence, or the interface would
		// advise about a dead link while the task runs again.
		t.ClearFailure()
		t.Speed = 0
		a.queue = append(a.queue, t.ID)
	}
	out.Started = len(toStart)
	// A start by hand releases a halt the user set by hand; otherwise the tasks
	// would sit queued behind a.halted with nothing said. A schedule window is
	// never overridden, since it would have to be overridden again every night;
	// that case is reported through Blocked.
	if len(toStart) > 0 && a.halted {
		if byHand && a.manualHalt && !scheduledPause {
			a.manualHalt = false
			a.scriptHalt = false
			a.halted = false
			// As in SetHalted: a stop mark left armed would halt the queue
			// again at the next finished download.
			a.stopMark = ""
			out.Released = true
		} else {
			out.Blocked = true
		}
	}
	// AddAtTop: a batch leaving the collector plays next, using the same
	// renumbering as a manual "move to top". Without it a batch joins the back,
	// which takes a renumbering only where a move in the collector gave its
	// links a place among the waiting ones. Only the tasks that just changed
	// status are moved, never the raw ids, so an unknown id cannot renumber a
	// band.
	var moved []*core.Task
	if len(toStart) > 0 && (addAtTop || placed) {
		batch := make(map[string]bool, len(toStart))
		for _, t := range toStart {
			batch[t.ID] = true
		}
		where := MoveBottom
		if addAtTop {
			where = MoveTop
		}
		moved = a.renumberLocked(batch, where)
	}
	a.dispatchLocked()
	// Copied after dispatching: dispatch settles the tasks it refuses (a
	// filtered link, a taken destination), and an earlier copy would write
	// "queued" over the refusal.
	named := make(map[string]bool, len(toStart))
	copies := make([]taskCopy, 0, len(toStart)+len(moved))
	for _, t := range toStart {
		named[t.ID] = true
		copies = append(copies, a.copyLocked(t))
	}
	// The tasks the batch moved past changed position too.
	for _, t := range moved {
		if !named[t.ID] {
			copies = append(copies, a.copyLocked(t))
		}
	}
	// A link whose last shown row just left the collector takes its set-aside
	// rows along out of the list.
	started := map[string]bool{}
	for _, t := range toStart {
		if t.Variant != "" {
			started[t.URL] = true
		}
	}
	var stranded []string
	if len(started) > 0 {
		stranded = a.strandedVariantRowsLocked(started, nil)
	}
	a.mu.Unlock()
	a.publishTasks(copies)
	for _, id := range stranded {
		a.removeTask(id, EraseNothing)
	}
	out.OfflineLeft, out.DupesLeft = len(held.offlineLeft), len(held.dupesLeft)
	out.OfflineRemoved = len(a.RemoveTasks(held.offlineRemoved, EraseNothing))
	out.DupesRemoved = len(a.RemoveTasks(held.dupesRemoved, EraseNothing))
	if len(toStart) > 0 {
		// Links left the collector, which may be all a countdown was waiting
		// for.
		a.wakeAutoConfirm()
	}
	// The master switch moved, so every surface watching it (other browsers,
	// the extension, the phone) is told. Only on a change, to avoid redrawing
	// it on every start.
	if out.Released {
		a.broadcastQueue()
	}
	return out
}

// heldBack is what a start's policies kept from a start, by kind of link.
type heldBack struct {
	askOffline, askDupes         int
	offlineLeft, dupesLeft       []string
	offlineRemoved, dupesRemoved []string
}

// weighLocked applies a start's duplicate and offline policies to the tasks it
// would start, through confirm.Evaluate, so a link that is both is settled once
// under the stricter answer. It returns the tasks that start and what was held
// back. Caller holds a.mu.
func (a *App) weighLocked(tasks []*core.Task, policy confirm.Config) ([]*core.Task, heldBack) {
	var held heldBack
	if policy.OnDupes == confirm.Include && policy.OnOffline == confirm.Include {
		return tasks, held
	}
	byID := make(map[string]*core.Task, len(tasks))
	for _, t := range tasks {
		byID[t.ID] = t
	}
	var start []*core.Task
	for _, o := range confirm.Evaluate(a.confirmItemsLocked(tasks), policy).Outcomes {
		offline := slices.Contains(o.Reasons, confirm.ReasonOffline)
		switch o.Verdict {
		case confirm.Include:
			start = append(start, byID[o.ID])
		case confirm.Ask:
			if offline {
				held.askOffline++
			}
			if slices.Contains(o.Reasons, confirm.ReasonDuplicate) {
				held.askDupes++
			}
		case confirm.Exclude:
			if offline {
				held.offlineLeft = append(held.offlineLeft, o.ID)
			} else {
				held.dupesLeft = append(held.dupesLeft, o.ID)
			}
		case confirm.ExcludeAndRemove:
			if offline {
				held.offlineRemoved = append(held.offlineRemoved, o.ID)
			} else {
				held.dupesRemoved = append(held.dupesRemoved, o.ID)
			}
		}
	}
	return start, held
}

// RestartTasks re-runs tasks from scratch: backend state and resolver are
// cleared, and they re-enter the queue to be routed again. Named tasks are
// reset whatever their state, short of the link collector; one that is
// transferring is stopped first and one being unpacked has its unpacking
// called off. Empty ids means every errored task.
func (a *App) RestartTasks(ids []string) { a.RestartTasksIn(ids, nil) }

// RestartTasksIn is RestartTasks narrowed to failures with the given reasons, so
// dead links, spent allowances and a full disk need not be retried together.
//
// An empty reason list means every cause. core.ReasonUnknown ("") is a valid
// entry: unclassified failures are a group of their own. With both ids and
// reasons, the two intersect, so picking a cause never widens a selection.
//
// It returns the names of the finished files among ids that it left alone
// because they cannot be fetched again (see nzbGoneLocked).
func (a *App) RestartTasksIn(ids []string, reasons []core.Reason) (left []string) {
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	wantReason := map[core.Reason]bool{}
	for _, r := range reasons {
		wantReason[r] = true
	}
	byReason := len(wantReason) > 0
	all := len(ids) == 0
	a.mu.Lock()
	type reset struct {
		id string
		be backend
		// carry leaves the backend what it holds of the task (see
		// carriesOnLocked).
		carry bool
		// moved keeps the backend off the files of its record, which no
		// longer names the task's file (see App.movedFiles). The new attempt
		// drops the moved file as its own leftover.
		moved bool
		// taken does the same for a path another row records, which a file
		// deleted by hand freed for the next download of the name.
		taken bool
		// early marks a task restarted before its wait was over.
		early bool
	}
	var targets []reset
	var transferring []string
	var unpacks []ExtractJob
	for id, t := range a.tasks {
		gone := t.Status == core.StatusDone && !all && a.nzbGoneLocked(t)
		restartable := t.Status == core.StatusError || (t.Status != core.StatusCollected && !all && !gone)
		if byReason && !wantReason[t.Reason] {
			continue
		}
		if gone && want[id] {
			left = append(left, t.Name)
		}
		if restartable && (all || want[id]) {
			carry := t.Status == core.StatusError && a.carriesOnLocked(t)
			targets = append(targets, reset{id, a.backendFor(t.Resolver), carry, a.movedFiles[id], a.usedByOtherLocked(id, t.File), time.Now().Before(t.NextTry)})
			delete(a.movedFiles, id)
			if t.Status == core.StatusExtracting {
				unpacks = append(unpacks, a.cancelUnpackLocked(id)...)
			}
			if a.active[id] {
				transferring = append(transferring, id)
			}
			// Out of the queue until the backend has let go, so nothing starts
			// it in between; requeueRestartedLocked puts it back. A Start now
			// pressed for it still holds for the new attempt.
			a.queue = slices.DeleteFunc(a.queue, func(q string) bool { return q == id })
			t.Status = core.StatusQueued
			t.StalledSince = time.Time{}
			t.ClearFailure()
			if !carry {
				t.Loaded = 0
			}
			t.Speed = 0
			// The file is fetched again, and how its archive was last unpacked
			// says nothing about the new one.
			t.Unpack = core.UnpackNone
			// This is the retry the failure was waiting for.
			t.NextTry = time.Time{}
			// Routing is decided again as well. What may have changed since the
			// failure (a key entered, an account added, a debrid service back
			// from its cool-down) is a routing change, and keeping the failed
			// backend would fail the same way. An empty resolver goes through
			// resolverForTaskLocked's search; a pin still decides. A debrid
			// torrent that carries on has been routed already.
			if !carry {
				t.Resolver = ""
				t.Mode = core.ModeUnknown
				t.ServiceJob = nil
			}
			delete(a.active, id)
			delete(a.started, id) // dispatch will hand it to the backend fresh
			delete(a.fellBack, id)
		}
	}
	for _, id := range transferring {
		a.awaitStartLocked(id)
	}
	a.mu.Unlock()
	for _, j := range unpacks {
		a.Hub.Broadcast("extract", j)
	}

	// Clear any leftover backend state before re-queuing.
	for _, r := range targets {
		// Whoever restarts by hand wants the site asked again.
		if b, ok := r.be.(*xfs.Backend); ok && r.early {
			b.ForgetPause()
		}
		if !r.carry {
			r.be.Remove(r.id, !r.moved && !r.taken)
		}
	}

	a.mu.Lock()
	var live []*core.Task
	for _, r := range targets {
		if t := a.tasks[r.id]; t != nil {
			a.requeueRestartedLocked(r.id)
			// Settling took it out of the mirror set; live again, it must block
			// a second copy of its link.
			a.dupes.Add(linkEntry(t))
			live = append(live, t)
		}
	}
	a.dispatchLocked()
	// Copied after dispatching, as in startTasks.
	copies := a.copiesLocked(live)
	a.mu.Unlock()
	a.publishTasks(copies)
	slices.Sort(left)
	return left
}

// UndoWindow is how long a removed selection can still be brought back. It is
// reported to the client with the token, so the message never outlives the bin.
const UndoWindow = 30 * time.Second

// binned is one removed task plus whether it was still waiting for a slot,
// which Status cannot say once the task is gone; a queued row restored without
// its place in a.queue would wait forever.
type binned struct {
	task   core.Task
	queued bool
}

// bin is one removal, kept whole: after a partial undo the missing rows would
// look as if they had been removed on purpose. tasks and until are guarded by
// the app's mu.
type bin struct {
	app   *App
	tasks []binned
	// until is when the undo window closes. It is zero while the removal is
	// still going through the rows, before the window opens.
	until time.Time
}

// bins holds the removals that can still be taken back, keyed by the token the
// client was handed. An entry is written by RemoveTasksUndoable, read once by
// UndoRemove, and dropped by the clock or at shutdown, whichever comes first.
var bins sync.Map // token -> *bin

// RemoveTasksUndoable is RemoveTasks for a removal pressed by hand: it removes
// the same rows and keeps a copy for UndoWindow.
//
// Once files are erased there is no token. The bytes are gone, and an undo that only
// brought the row back would restart the transfer from zero.
//
// The bin lives in memory only. A restart is not an undo, and a deletion coming
// back after an update would be a nasty surprise.
func (a *App) RemoveTasksUndoable(ids []string, erase Erase) (removed []string, token string) {
	if erase != EraseNothing {
		removed = a.RemoveTasks(ids, erase)
		a.forgetDownloaded(removed, true)
		return removed, ""
	}
	// The set-aside rows RemoveTasks takes along go into the bin too, so an
	// undo brings back the whole link.
	aside := a.strandedBy(ids)
	// Copied before the removal takes the tasks out of a.tasks.
	a.mu.Lock()
	inQueue := make(map[string]bool, len(a.queue))
	for _, id := range a.queue {
		inQueue[id] = true
	}
	kept := make(map[string]binned, len(ids)+len(aside))
	for _, id := range slices.Concat(ids, aside) {
		if t := a.tasks[id]; t != nil {
			kept[id] = binned{task: *t, queued: inQueue[id]}
		}
	}
	b := &bin{app: a, tasks: slices.Collect(maps.Values(kept))}
	a.mu.Unlock()
	// Filed before the removal, so an imported row's download is not deleted
	// on the service while a long removal has yet to open the window.
	token = newID()
	bins.Store(token, b)

	removed = a.RemoveTasks(ids, EraseNothing)
	a.forgetDownloaded(removed, true)
	// Only what the removal really took, in case another caller removed a row
	// in between.
	a.mu.Lock()
	b.tasks = make([]binned, 0, len(removed)+len(aside))
	for _, id := range slices.Concat(removed, aside) {
		if e, ok := kept[id]; ok && a.tasks[id] == nil {
			b.tasks = append(b.tasks, e)
		}
	}
	b.until = time.Now().Add(UndoWindow)
	a.mu.Unlock()
	if len(removed) == 0 || len(b.tasks) == 0 {
		bins.Delete(token)
		return removed, ""
	}
	// Not a.spawn: this goroutine writes nothing Close waits for, and a spawn
	// refused during shutdown would leave the bin to never expire. Waiting on
	// a.ctx drops the bin at shutdown too.
	go func() {
		timer := time.NewTimer(UndoWindow)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-a.ctx.Done():
		}
		bins.Delete(token)
	}()
	return removed, token
}

// UndoRemove puts back what one removal took and reports which rows came back.
// An unknown or expired token restores nothing and is not an error; expiring is
// a token's normal end.
func (a *App) UndoRemove(token string) []string {
	a.mu.Lock()
	v, ok := bins.Load(token)
	b, _ := v.(*bin)
	// A browser may sit in front of several instances (routes_federation.go),
	// so a token issued by another instance is not found here. The window is
	// judged under a.mu, as the deletion of a finished Usenet job judges it
	// (see undoableUntilLocked), so the two never both go ahead.
	if !ok || b == nil || b.app != a || !time.Now().Before(b.until) {
		a.mu.Unlock()
		return nil
	}
	bins.Delete(token)

	var live []*core.Task
	for i := range b.tasks {
		e := b.tasks[i]
		// Never two rows for one id: a live download must not be replaced by
		// a copy of a removed one.
		if a.tasks[e.task.ID] != nil {
			continue
		}
		t := e.task
		enqueue := e.queued
		switch {
		case t.Status == core.StatusRunning:
			// The backend was told to forget the task, so it comes back as
			// waiting, as reviveOnBoot does after a restart.
			t.Status = core.StatusQueued
			enqueue = true
		case t.Status == core.StatusExtracting && !a.unpackingLocked(t.ID):
			// The download had finished, and fetching it again would delete
			// the archive. An extraction still under way settles the row
			// itself.
			t.Status = core.StatusDone
		case t.Status == core.StatusError && !t.NextTry.IsZero():
			// The retry's timer may have fired while the row was gone.
			a.retryAfter(t.ID, time.Until(t.NextTry), t.NextTry)
		}
		// Loaded is kept, as in reviveOnBoot: it describes a file, and a removal
		// that kept the files left the partial on disk. Speed described a
		// transfer, and there is none.
		t.Speed = 0
		// The removal deleted the job this instance had added on a debrid
		// service, so the torrent is added again. An imported one is still
		// there, waiting out the same window.
		if t.ServiceJob != nil && t.ServiceJob.Owned {
			t.ServiceJob = nil
		}
		a.tasks[t.ID] = &t
		// Filed again, but never over a link pasted since the removal, or the
		// mirror set would let a third copy past. A settled row is not filed,
		// as at boot.
		settled := t.Status == core.StatusDone || t.Status == core.StatusError
		if !settled && a.dupes.Check(dedupe.Entry{URL: dedupeURL(t.URL)}).Verdict != dedupe.Duplicate {
			a.dupes.Add(linkEntry(&t))
		}
		if enqueue {
			a.queue = append(a.queue, t.ID)
		}
		live = append(live, &t)
	}
	// Priority and position came back with the copies, so restore the order
	// rather than leaving restored rows at the end.
	a.sortQueueLocked()
	a.dispatchLocked()
	unkept := a.unkeepLocked()
	// Copied after dispatching, as in startTasks.
	copies := a.copiesLocked(live)
	a.mu.Unlock()
	a.publishTasks(unkept)
	ids := make([]string, len(live))
	for i, t := range live {
		ids[i] = t.ID
	}
	a.forgetDownloaded(ids, false)
	back := make([]string, 0, len(copies))
	for i := range copies {
		c := &copies[i]
		// A set-aside row came back with its link but is not a row anybody
		// sees, so it is not counted as one.
		if !c.VariantOff {
			back = append(back, c.ID)
		}
		a.publish(c)
	}
	return back
}

// undoableUntilLocked is when the last removal that could still bring the
// task back stops being undoable, zero when none can. A removal still going
// through its rows counts as opening its window now. Caller holds a.mu.
func (a *App) undoableUntilLocked(id string) time.Time {
	var until time.Time
	bins.Range(func(_, v any) bool {
		b, _ := v.(*bin)
		if b == nil || b.app != a {
			return true
		}
		end := b.until
		if end.IsZero() {
			end = time.Now().Add(UndoWindow)
		}
		if end.After(until) && slices.ContainsFunc(b.tasks, func(e binned) bool { return e.task.ID == id }) {
			until = end
		}
		return true
	})
	return until
}

// Selection names the tasks one queue action is about, so a verb over many
// rows is one request rather than one per row.
type Selection struct {
	// Ids are the tasks named outright.
	Ids []string `json:"ids,omitempty"`
	// Package is a whole package by name, including rows a list filter hides.
	// It is a pointer because "" is a real package (the ungrouped one).
	Package *string `json:"package,omitempty"`
	// All widens the selection to every task the verb can touch. It must be
	// asked for; an empty request is not read as "all".
	All bool `json:"all,omitempty"`
}

// pickLocked resolves a selection to live tasks, oldest first so that two calls
// naming the same set name it in the same order. keep drops the tasks a verb
// cannot act on; nil keeps everything. Caller holds a.mu.
func (a *App) pickLocked(sel Selection, keep func(*core.Task) bool) []*core.Task {
	seen := make(map[string]bool, len(sel.Ids))
	var out []*core.Task
	add := func(t *core.Task) {
		if t == nil || seen[t.ID] || (keep != nil && !keep(t)) {
			return
		}
		seen[t.ID] = true
		out = append(out, t)
	}
	if sel.All {
		for _, t := range a.tasks {
			add(t)
		}
	}
	for _, id := range sel.Ids {
		add(a.tasks[id])
	}
	if sel.Package != nil {
		for _, t := range a.tasks {
			if t.Package == *sel.Package {
				add(t)
			}
		}
	}
	sortByAge(out)
	return out
}

// idsOf is what every selection verb returns: the ids it actually touched.
func idsOf(in []*core.Task) []string {
	out := make([]string, 0, len(in))
	for _, t := range in {
		out = append(out, t.ID)
	}
	return out
}

// movable reports whether a task still has a place in the wait order. A
// one-step move must not spend itself on a finished or failed download.
func movable(t *core.Task) bool {
	return t.Status != core.StatusDone && t.Status != core.StatusError
}

// sortQueueLocked puts the wait queue in the order the user asked for: higher
// priority first, then the order of waitOrderLocked. Caller holds a.mu.
func (a *App) sortQueueLocked() {
	order := a.waitOrderLocked()
	sort.SliceStable(a.queue, func(i, j int) bool {
		x, y := a.tasks[a.queue[i]], a.tasks[a.queue[j]]
		if x == nil || y == nil {
			return y == nil && x != nil
		}
		// Forced outranks priority: it means "fetch this one first". Here it
		// only reorders; dispatchLocked is what starts it past the ordinary
		// limits, in the forced pool.
		if x.Forced != y.Forced {
			return x.Forced
		}
		if x.Priority != y.Priority {
			return x.Priority > y.Priority
		}
		return order(x, y) < 0
	})
}

// waitOrderLocked compares two tasks that left the collector: the manual
// position first, then the package that was started first, then the names.
// A package stays together at the place of its first link and goes by link
// names, as the download list shows it, since a site can hand over its links
// last one first. Caller holds a.mu.
func (a *App) waitOrderLocked() func(x, y *core.Task) int {
	// The list's Intl.Collator: numbers by their value, case and accents alike.
	names := collate.New(language.Und, collate.Loose, collate.Numeric)
	since := map[string]time.Time{}
	for _, t := range a.tasks {
		if t.Status == core.StatusCollected || !movable(t) {
			continue
		}
		at := t.QueuedAt
		if at.IsZero() {
			at = t.CreatedAt
		}
		if first, ok := since[listGroup(t)]; !ok || at.Before(first) {
			since[listGroup(t)] = at
		}
	}
	return func(x, y *core.Task) int {
		if d := cmp.Compare(x.Position, y.Position); d != 0 {
			return d
		}
		if d := since[listGroup(x)].Compare(since[listGroup(y)]); d != 0 {
			return d
		}
		if d := names.CompareString(listGroup(x), listGroup(y)); d != 0 {
			return d
		}
		if d := names.CompareString(x.Name, y.Name); d != 0 {
			return d
		}
		return x.CreatedAt.Compare(y.CreatedAt)
	}
}

// listGroup is what the download list sorts a link's group by: its package,
// or the link's own name for a link outside any.
func listGroup(t *core.Task) string {
	if t.Package != "" {
		return t.Package
	}
	return t.Name
}

// The seven priorities. Priority only orders the wait queue:
// no backend reads it, it buys no bandwidth, and the highest priority still
// waits for a free slot.
const (
	PriorityLowest  = -3
	PriorityLower   = -2
	PriorityLow     = -1
	PriorityDefault = 0
	PriorityHigh    = 1
	PriorityHigher  = 2
	PriorityHighest = 3
)

// PriorityChoice is one entry of the enum as the interface offers it: the value
// that goes on the task, and a stable id the browser translates. There is no
// label, since clients of one instance can use different languages.
type PriorityChoice struct {
	ID    string `json:"id"`
	Value int    `json:"value"`
}

// Priorities is the list the menu is built from, highest first.
func Priorities() []PriorityChoice {
	return []PriorityChoice{
		{ID: "highest", Value: PriorityHighest},
		{ID: "higher", Value: PriorityHigher},
		{ID: "high", Value: PriorityHigh},
		{ID: "default", Value: PriorityDefault},
		{ID: "low", Value: PriorityLow},
		{ID: "lower", Value: PriorityLower},
		{ID: "lowest", Value: PriorityLowest},
	}
}

// clampPriority keeps a value inside the enum rather than refusing it, since
// the queue can order any integer. The bound lives in internal/rules because a
// Packagizer rule writes the same field.
func clampPriority(p int) int {
	if p < rules.PriorityMin {
		return rules.PriorityMin
	}
	if p > rules.PriorityMax {
		return rules.PriorityMax
	}
	return p
}

// SetPriority is the id-taking form the per-task routes call. Everything new
// goes through SetPriorityIn, which can also be handed a whole package.
func (a *App) SetPriority(ids []string, priority int) {
	a.SetPriorityIn(Selection{Ids: ids}, priority)
}

// SetPriorityIn puts a selection at one of the seven priorities. It applies at
// once to everything not yet downloading; a running transfer is never
// interrupted for an ordering decision.
func (a *App) SetPriorityIn(sel Selection, priority int) []string {
	priority = clampPriority(priority)
	a.mu.Lock()
	chosen := a.pickLocked(sel, nil)
	// The tasks that change band. Their manual position described the old
	// band and must not carry over.
	arrived := map[string]bool{}
	for _, t := range chosen {
		if t.Priority != priority && movable(t) {
			arrived[t.ID] = true
		}
		t.Priority = priority
	}
	// They join the end of the new band in their existing order, leaving a
	// hand-ordered band intact.
	moved := a.renumberLocked(arrived, MoveBottom)
	copies := make([]taskCopy, 0, len(chosen)+len(moved))
	named := make(map[string]bool, len(chosen))
	for _, t := range chosen {
		named[t.ID] = true
		copies = append(copies, a.copyLocked(t)) // after the renumbering, so the position is current
	}
	// The tasks the arrivals pushed down changed position too.
	for _, t := range moved {
		if !named[t.ID] {
			copies = append(copies, a.copyLocked(t))
		}
	}
	a.dispatchLocked()
	a.mu.Unlock()
	a.publishTasks(copies)
	return idsOf(chosen)
}

// The four relative moves in the wait order. Anything finer is a drag-and-drop
// reorder, which arrives as one ordered list (ReorderBand) so two browsers
// cannot interleave steps.
const (
	MoveTop    = "top"
	MoveUp     = "up"
	MoveDown   = "down"
	MoveBottom = "bottom"
)

// MoveTasks is the id-taking form the per-task routes call.
func (a *App) MoveTasks(ids []string, where string) {
	a.MoveIn(Selection{Ids: ids}, where)
}

// MoveIn changes where a selection sits in the wait order.
//
// The move stays inside the selection's priority band: priority outranks
// position in the comparator, so crossing a band is the priority control's job.
//
// Positions are renumbered densely within each touched band, which is what
// makes a single step possible. The run is negative and ends at -1: unmoved
// tasks carry position zero, so links pasted later stay behind the ordered
// ones in arrival order, and the numbers cannot drift.
func (a *App) MoveIn(sel Selection, where string) []string {
	switch where {
	case MoveTop, MoveUp, MoveDown, MoveBottom:
	default:
		// Refused rather than defaulted, so a client typo does not move
		// anything.
		return nil
	}
	a.mu.Lock()
	chosen := a.pickLocked(sel, movable)
	if len(chosen) == 0 {
		a.mu.Unlock()
		return nil
	}
	want := make(map[string]bool, len(chosen))
	for _, t := range chosen {
		want[t.ID] = true
	}
	copies := a.copiesLocked(a.renumberLocked(want, where))
	a.dispatchLocked()
	a.mu.Unlock()
	a.publishTasks(copies)
	return idsOf(chosen)
}

// renumberLocked applies one rearrangement to every band that holds a wanted
// task and returns the tasks whose place changed. Manual moves and priority
// changes share it. Caller holds a.mu.
func (a *App) renumberLocked(want map[string]bool, where string) []*core.Task {
	if len(want) == 0 {
		return nil
	}
	var changed []*core.Task
	for _, band := range a.bandsLocked() {
		if !reorder(band, want, where) {
			continue
		}
		changed = append(changed, renumberBand(band)...)
	}
	return changed
}

// renumberBand writes dense positions for one band in the slice's current
// order and returns the tasks whose position changed. renumberLocked and
// ReorderBand share it. The run ends at -1 for the reason given at MoveIn.
// Caller holds a.mu.
func renumberBand(band []*core.Task) []*core.Task {
	var changed []*core.Task
	for i, t := range band {
		pos := i - len(band)
		if t.Position == pos {
			continue
		}
		t.Position = pos
		changed = append(changed, t)
	}
	return changed
}

// bandsLocked groups the movable tasks into the runs the manual position
// orders: one band per forced and priority pair, each in wait order. Between
// bands something outranks position, so positions only matter within one.
// Caller holds a.mu.
func (a *App) bandsLocked() [][]*core.Task {
	type key struct {
		forced   bool
		priority int
	}
	groups := map[key][]*core.Task{}
	for _, t := range a.tasks {
		if !movable(t) {
			continue
		}
		k := key{forced: t.Forced, priority: t.Priority}
		groups[k] = append(groups[k], t)
	}
	order := a.waitOrderLocked()
	out := make([][]*core.Task, 0, len(groups))
	for _, g := range groups {
		sort.SliceStable(g, func(i, j int) bool {
			x, y := g[i], g[j]
			if x.Position != y.Position {
				return x.Position < y.Position
			}
			// The collector shows its links in the order they came in.
			inX, inY := x.Status == core.StatusCollected, y.Status == core.StatusCollected
			if inX != inY {
				return inY
			}
			if inX {
				return x.CreatedAt.Before(y.CreatedAt)
			}
			return order(x, y) < 0
		})
		out = append(out, g)
	}
	return out
}

// reorder rearranges one band in place and reports whether the band held any of
// the wanted tasks.
//
// A one-step move is a block move: a selected run slides past the unselected
// task beside it. Swapping each selected task with its neighbour would make
// adjacent selected rows swap with each other and cancel out.
func reorder(band []*core.Task, want map[string]bool, where string) bool {
	hit := false
	for _, t := range band {
		if want[t.ID] {
			hit = true
			break
		}
	}
	if !hit {
		return false
	}
	switch where {
	case MoveTop, MoveBottom:
		picked := make([]*core.Task, 0, len(band))
		rest := make([]*core.Task, 0, len(band))
		for _, t := range band {
			if want[t.ID] {
				picked = append(picked, t)
			} else {
				rest = append(rest, t)
			}
		}
		// Each half keeps its order, so a selection arrives as it was shown.
		if where == MoveTop {
			copy(band, append(picked, rest...))
		} else {
			copy(band, append(rest, picked...))
		}
	case MoveUp:
		for i := 1; i < len(band); i++ {
			if want[band[i].ID] && !want[band[i-1].ID] {
				band[i-1], band[i] = band[i], band[i-1]
			}
		}
	case MoveDown:
		for i := len(band) - 2; i >= 0; i-- {
			if want[band[i].ID] && !want[band[i+1].ID] {
				band[i], band[i+1] = band[i+1], band[i]
			}
		}
	}
	return true
}

// ReorderBand applies the exact order a drag arrived with to tasks in one
// priority band, as one list in one pass under the lock, so two browsers'
// drags cannot interleave.
//
// ids may be a subset of the band: those tasks take that order within the
// slots they already occupy, and every other task stays put. A band spans the
// collector and the download list, while each screen shows only part of it,
// so a drag inside one list names only some of the band.
//
// Refused with a reason: an unknown id, one listed twice, one that is not
// movable, and ids from more than one band.
func (a *App) ReorderBand(ids []string) ([]string, error) {
	// The route refuses an empty list too, but tasks[0] below needs this.
	if len(ids) == 0 {
		return nil, errors.New("this needs at least one task id")
	}
	a.mu.Lock()
	seen := make(map[string]bool, len(ids))
	tasks := make([]*core.Task, 0, len(ids))
	for _, id := range ids {
		if seen[id] {
			a.mu.Unlock()
			return nil, fmt.Errorf("id %q is listed twice", id)
		}
		seen[id] = true
		t := a.tasks[id]
		if t == nil {
			a.mu.Unlock()
			return nil, fmt.Errorf("no such task: %s", id)
		}
		if !movable(t) {
			a.mu.Unlock()
			return nil, fmt.Errorf("task %s is not in the wait queue", id)
		}
		tasks = append(tasks, t)
	}

	// All in one band: the pairing bandsLocked groups by.
	first := tasks[0]
	for _, t := range tasks[1:] {
		if t.Priority != first.Priority || t.Forced != first.Forced {
			a.mu.Unlock()
			return nil, errors.New("ids span more than one band")
		}
	}

	var band []*core.Task
	for _, b := range a.bandsLocked() {
		if b[0].Forced == first.Forced && b[0].Priority == first.Priority {
			band = b
			break
		}
	}
	// The caller's order, placed into the slots those tasks already hold:
	// unnamed tasks never move.
	ordered := make([]*core.Task, 0, len(band))
	next := 0
	for _, t := range band {
		if seen[t.ID] {
			ordered = append(ordered, tasks[next])
			next++
			continue
		}
		ordered = append(ordered, t)
	}
	if next != len(tasks) {
		// Should not happen after the checks above, but renumbering a band that
		// lost a task would corrupt its positions.
		a.mu.Unlock()
		return nil, fmt.Errorf("only %d of %d ids belong to this band", next, len(tasks))
	}

	copies := a.copiesLocked(renumberBand(ordered))
	a.dispatchLocked()
	a.mu.Unlock()
	a.publishTasks(copies)
	return idsOf(tasks), nil
}

// QueueState is the master switch and the stop mark, as the UI sees them.
type QueueState struct {
	Halted   bool   `json:"halted"`
	StopMark string `json:"stopMark,omitempty"`
	// Running is how many downloads are actually in flight, which is what makes
	// "halted" legible: halted with three running means three still finishing.
	Running int `json:"running"`
	// Quiet is whether the second set of limits is in force (app_quiet.go),
	// whether by the switch, a timetable window or a stream.
	// ScheduleState.State.Quiet says whether the timetable did it, and Playback
	// whether a stream holds it.
	Quiet bool `json:"quiet"`
	// Playback says a media server's stream holds quiet mode, so switching it
	// off by hand waives that stream until it ends (app_playback.go).
	Playback bool `json:"playback"`
	// Limit is the global speed limit in force in bytes per second, 0 for
	// none: the settings page's figure, or what a limit window or quiet mode
	// put in its place. The volume cap's throttle is left out, since it has
	// its own push ("volume") and would change this without a broadcast.
	Limit int64 `json:"limit"`
	// UploadLimit is the torrents' upload cap in force in bytes per second, 0
	// for none, which the speed graphs mark beside the download limit.
	UploadLimit int64 `json:"uploadLimit"`
}

// Queue reports the master switch.
func (a *App) Queue() QueueState {
	cfg := a.Settings.Get()
	a.mu.Lock()
	defer a.mu.Unlock()
	upload := cfg.Torrent.UploadLimit
	if a.quiet.on() {
		upload = cfg.UploadUnderQuiet()
	}
	return QueueState{
		Halted:      a.halted,
		StopMark:    a.stopMark,
		Running:     len(a.active),
		Quiet:       a.quiet.on(),
		Playback:    a.quiet.byPlayback(),
		Limit:       a.limitInForceLocked(),
		UploadLimit: upload,
	}
}

// announceRunningLocked sends the queue state when the number of transfers in
// flight has changed since it was last sent, since the Stop button in every
// open window is enabled by it. Caller holds a.mu.
func (a *App) announceRunningLocked() {
	if len(a.active) == a.runningSent {
		return
	}
	a.runningSent = len(a.active)
	// Queue takes a.mu, which the caller holds.
	a.spawn(a.broadcastQueue)
}

// broadcastQueue sends the queue state to every open window. The state is read
// and sent under one lock, so an older state cannot go out after a newer one
// and leave a window's switches wrong until the next change.
func (a *App) broadcastQueue() {
	a.queueSendMu.Lock()
	defer a.queueSendMu.Unlock()
	a.Hub.Broadcast("queue", a.Queue())
}

// limitInForceLocked is the limit applyBudget shares out before the volume
// cap folds in. Until the runner's first pass nothing has been put in force,
// and the configured limit is what applies. Caller holds a.mu.
func (a *App) limitInForceLocked() int64 {
	if a.limitInForce < 0 {
		return a.Settings.Get().SpeedLimit
	}
	return a.limitInForce
}

// SetHalted stops or resumes handing queued tasks to a backend. Halting leaves
// what is already downloading alone, because killing a transfer mid-file throws
// away work the user did not ask to lose.
func (a *App) SetHalted(halted bool) {
	a.mu.Lock()
	// Recorded as the manual switch too, which the schedule evaluates against,
	// so a stop by hand survives the end of a window. The runner is not woken,
	// so a release inside a pause window holds until the next boundary.
	a.manualHalt = halted
	a.scriptHalt = false
	a.halted = halted
	// The switch is the newer word on the whole queue, so a link still
	// waiting on "Start now" waits for it too.
	clear(a.startNow)
	if !halted {
		// A stop mark left armed would halt the queue again at the next
		// finished download.
		a.stopMark = ""
	}
	// Dispatched even when halting, so every waiting row is told why it waits.
	// dispatchLocked starts nothing while halted.
	a.dispatchLocked()
	a.mu.Unlock()
	a.broadcastQueue()
}

// SetStopMark arms the queue to halt once this task finishes. An empty id
// disarms it.
func (a *App) SetStopMark(id string) {
	a.mu.Lock()
	if id == "" || a.tasks[id] != nil {
		a.stopMark = id
	}
	a.mu.Unlock()
	a.broadcastQueue()
}

// StopAll is the hard stop. SetHalted lets running transfers finish; this
// stops them where they are. The order of the steps matters:
//
//   - the halt is written first, under the lock the snapshot is taken under,
//     or each stopped task's freed slot would be refilled at once;
//   - the ids are copied out, since StopBack takes a.mu and completion events
//     write a.active from backend goroutines;
//   - the backends are told last, outside the lock, since stopping a debrid
//     task goes over the network.
//
// It returns the ids it stopped.
func (a *App) StopAll() []string {
	a.mu.Lock()
	a.manualHalt = true
	a.scriptHalt = false
	a.halted = true
	clear(a.startNow)
	ids := make([]string, 0, len(a.active))
	for id := range a.active {
		ids = append(ids, id)
	}
	a.mu.Unlock()
	// Sorted so the answer is stable.
	sort.Strings(ids)
	for _, id := range ids {
		// StopBack rather than Pause, so the task returns to the wait queue and
		// play resumes it.
		a.StopBack(id)
	}
	a.broadcastQueue()
	return ids
}

// StopCost is what the hard stop would cost, worked out before it is paid.
type StopCost struct {
	// Running is how many transfers would be stopped.
	Running int `json:"running"`
	// Losing names the transfers that cannot resume where they stopped, so the
	// dialog can point at the rows.
	Losing []string `json:"losing"`
	// Bytes is what those transfers have already written and would fetch again:
	// loaded bytes, not the announced size.
	Bytes int64 `json:"bytes"`
	// Unknown is how many transfers have not been asked whether they resume.
	// They are kept out of Losing so the dialog never overstates the loss.
	Unknown int `json:"unknown"`
	// UnknownBytes is what those have written: a possible loss, not a certain
	// one.
	UnknownBytes int64 `json:"unknownBytes"`
}

// StopCost reports what a hard stop right now would throw away. A transfer
// that resumes costs nothing, one that cannot counts in Bytes, and one nobody
// has asked counts apart.
func (a *App) StopCost() StopCost {
	a.mu.Lock()
	defer a.mu.Unlock()
	cost := StopCost{Losing: []string{}}
	for id := range a.active {
		t := a.tasks[id]
		if t == nil {
			continue
		}
		cost.Running++
		switch {
		case t.Resumable == nil:
			cost.Unknown++
			cost.UnknownBytes += t.Loaded
		case !*t.Resumable:
			cost.Losing = append(cost.Losing, id)
			cost.Bytes += t.Loaded
		}
	}
	sort.Strings(cost.Losing)
	return cost
}

// ForceDownload starts a selection now: it goes to the front of the wait order,
// past every priority, and a disabled link in it is enabled. Forced is
// not an eighth priority; a forced link must never wait behind a high-priority
// package.
//
// On a stopped queue the selection starts all the same and nothing else does:
// the master switch is a decision about
// the whole box and stays where it is (see App.startNow). Staged links go
// through StartTasks, where the collector's rules apply. How the flag counts
// against the limits once the download runs is said where dispatchLocked
// counts the slots.
func (a *App) ForceDownload(sel Selection) []string {
	a.mu.Lock()
	chosen := a.pickLocked(sel, movable)
	ids := idsOf(chosen)
	var staged []string
	for _, t := range chosen {
		// Before StartTasks, which leaves a disabled link in the collector.
		t.Enabled = true
		if t.Status == core.StatusCollected {
			staged = append(staged, t.ID)
		}
	}
	a.mu.Unlock()

	if len(staged) > 0 {
		// Never with an empty list, which StartTasks reads as everything in the
		// collector.
		a.StartTasks(staged)
	}

	a.mu.Lock()
	var forced []*core.Task
	for _, id := range ids {
		t := a.tasks[id]
		if t == nil {
			continue // removed while the collector pass ran
		}
		t.Forced = true
		if t.Status == core.StatusPaused {
			// Requeued rather than resumed: only the dispatcher knows whether the
			// backend has seen the task, and a Resume to one that has not starts
			// nothing.
			t.Status = core.StatusQueued
			t.Speed = 0
			a.dequeueLocked(id)
			a.queue = append(a.queue, id)
		}
		if t.Status == core.StatusQueued {
			a.startNow[id] = true
		}
		forced = append(forced, t)
	}
	a.dispatchLocked()
	// Copied after dispatching, as in startTasks.
	copies := a.copiesLocked(forced)
	a.mu.Unlock()
	a.publishTasks(copies)
	return ids
}

// SetEnabledIn is the bulk switch for disabled links: a selection, a whole
// package, or every link that is currently off. Only links the switch would
// change are touched, so a large list is not rewritten and rebroadcast.
func (a *App) SetEnabledIn(sel Selection, enabled bool) []string {
	a.mu.Lock()
	ids := idsOf(a.pickLocked(sel, func(t *core.Task) bool { return t.Enabled != enabled }))
	a.mu.Unlock()
	// SetEnabled writes the flag and then dispatches.
	return a.SetEnabled(ids, enabled)
}

// QueueCounters is what the list says about itself: how much work is left, how
// fast it is going and when it would be finished.
type QueueCounters struct {
	// Files is every file still owed, disabled links included.
	Files int `json:"files"`
	// Disabled is how many of those are disabled, so the interface can
	// explain why the file count and byte total differ.
	Disabled int `json:"disabled"`
	Running  int `json:"running"`
	// Remaining is the bytes still to fetch, excluding disabled links, which
	// will not be fetched. A file of unknown size contributes nothing.
	Remaining int64 `json:"remaining"`
	// Speed is what the same set is moving at, so a link disabled while
	// running does not shorten the ETA.
	Speed int64 `json:"speed"`
	// ETA is seconds, and nil when nothing is moving or nothing is left; zero
	// would read as "done in a moment".
	ETA *int64 `json:"eta"`
	// Captchas is how many challenges GET /api/captcha would list. Each one
	// holds a download up, and a view of several instances reads the number
	// here rather than downloading every picture to count them.
	Captchas int `json:"captchas"`
}

// Counters computes the figures under the list.
//
// Finished and failed downloads are excluded, as are links still in the
// collector, which would make the ETA move on every paste. A disabled link
// counts as a file but not in the bytes or the ETA.
func (a *App) Counters() QueueCounters {
	c := QueueCounters{Captchas: len(a.captchaStateFor().store.List())}
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, t := range a.tasks {
		switch t.Status {
		case core.StatusDone, core.StatusError, core.StatusCollected:
			continue
		}
		c.Files++
		if t.Status == core.StatusRunning {
			c.Running++
		}
		if !t.Enabled {
			c.Disabled++
			continue
		}
		c.Speed += t.Speed
		if t.Size > t.Loaded {
			c.Remaining += t.Size - t.Loaded
		}
	}
	if c.Speed > 0 && c.Remaining > 0 {
		eta := c.Remaining / c.Speed
		c.ETA = &eta
	}
	return c
}

// dequeueLocked removes id from the wait queue, and with it a press of "Start
// now" the link was waiting on: paused, resumed or removed, it waits for the
// queue like any other. Caller holds a.mu.
func (a *App) dequeueLocked(id string) {
	delete(a.startNow, id)
	for i, q := range a.queue {
		if q == id {
			a.queue = append(a.queue[:i], a.queue[i+1:]...)
			return
		}
	}
}

// scheduleBase is what the queue does when no window applies: the halt the user
// set by hand and the configured speed limit. It is read on every pass, so a
// stop made during a pause window survives the window's end.
func (a *App) scheduleBase() schedule.State {
	a.mu.Lock()
	paused := a.manualHalt
	// Remembered so applySchedule can spot a stale answer.
	a.scheduleBaseHalt = paused
	// Quiet mode is a base like the halt, remembered for the same reason.
	quiet := a.quiet.manual
	a.quiet.baseSeen = quiet
	a.mu.Unlock()
	return schedule.State{Paused: paused, Limit: a.Settings.Get().SpeedLimit, Quiet: quiet}
}

// applySchedule puts the timetable's answer into effect. It runs on the
// runner's goroutine and only when the answer changed, so the slow work is
// handed off.
//
// It writes the halt flag and never the stop mark, the user's own "finish this,
// then stop", which a window ending must not throw away.
func (a *App) applySchedule(st schedule.State) {
	// Settings has its own lock; read it before taking a.mu.
	cfg := a.Settings.Get()
	a.mu.Lock()
	// The runner reads the base, releases the lock and evaluates before calling
	// this, so a change in that gap (StopAll setting the halt) would be
	// overwritten by a stale answer and its freed slot handed out
	// (TestStopAllHaltsBeforeItFreesASlot). Only an answer the timetable left
	// equal to the base is corrected; a window that says pause or run still
	// wins.
	paused := st.Paused
	if paused == a.scheduleBaseHalt && a.manualHalt != a.scheduleBaseHalt {
		paused = a.manualHalt
	}
	a.halted = paused
	// The same correction for a quiet press landing in the gap (see
	// app_quiet.go for why a window wins).
	quiet := st.Quiet
	if quiet == a.quiet.baseSeen && a.quiet.manual != a.quiet.baseSeen {
		quiet = a.quiet.manual
	}
	wasQuiet := a.quiet.on()
	a.quiet.inForce = quiet
	quietChanged := a.quiet.on() != wasQuiet
	// Set in the same critical section as the flag and before the dispatch:
	// quiet mode is one decision about slots (cfgInForceLocked) and speed, and
	// a dispatch between the two would see half of it. a.limitInForce is what
	// applyBudget shares out, so the quiet limit has to be written here. A
	// stream holding the mode counts as much as a window does.
	limit := speedInForce(cfg, st.Limit, a.quiet.on())
	a.limitInForce = limit
	// Always dispatched, so rows held by a pause window are told why, including
	// at boot, where this is the first dispatch.
	a.dispatchLocked()
	a.mu.Unlock()
	// applyBudget shares the limit in force between the meters
	// (app_budget.go), which is why it was recorded above first.
	a.applyBudget()
	if quietChanged {
		if err := a.pushTorrentConfig(); err != nil {
			log.Printf("quiet mode's upload limit not applied: %v", err)
		}
	}
	a.broadcastQueue()
}

// ScheduleState is the timetable, what it says right now, and when that changes.
type ScheduleState struct {
	Entries []schedule.Entry `json:"entries"`
	State   schedule.State   `json:"state"`
	// Next is when the answer changes or a confirm row starts the collector,
	// so a UI can say "throttled until 06:00"; nil when nothing ever happens,
	// as with an empty timetable.
	Next *time.Time `json:"next"`
	// Suspended says the timetable is set aside (SuspendSchedule), and
	// SuspendedUntil when it applies again by itself; nil while it waits to be
	// lifted by hand.
	Suspended      bool       `json:"suspended"`
	SuspendedUntil *time.Time `json:"suspendedUntil,omitempty"`
}

// nextConfirm is the first moment after now at which a confirm row fires
// with the suspension leaving the timetable in force.
func nextConfirm(s schedule.Schedule, sp schedule.Suspension, now time.Time) (time.Time, bool) {
	for t := now; ; {
		c, ok := s.NextConfirm(t)
		if !ok {
			return time.Time{}, false
		}
		if !sp.Covers(c) {
			return c, true
		}
		if sp.Until.IsZero() {
			return time.Time{}, false
		}
		t = c
	}
}

// ScheduleState reports the timetable and the state it currently implies. The
// few rows are recompiled for the read rather than shared with the runner's
// goroutine.
func (a *App) ScheduleState() ScheduleState {
	entries := a.Settings.Get().Schedule
	s := schedule.Compile(entries)
	base := a.scheduleBase()
	now := time.Now()
	sp := a.sched.Suspension()
	out := ScheduleState{Entries: entries, State: sp.At(s, now, base)}
	if n, ok := sp.Next(s, now, base); ok {
		out.Next = &n
	}
	// Starting the collector changes the queue as much as a window edge does,
	// so a timetable of confirm rows alone still has a next change to show.
	if c, ok := nextConfirm(s, sp, now); ok && (out.Next == nil || c.Before(*out.Next)) {
		out.Next = &c
	}
	if sp.Covers(now) {
		out.Suspended = true
		if !sp.Until.IsZero() {
			until := sp.Until
			out.SuspendedUntil = &until
		}
	}
	if out.Entries == nil {
		out.Entries = []schedule.Entry{}
	}
	return out
}
