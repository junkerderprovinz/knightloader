package app

// Mirrors: a second copy of a file the list already has, on another hoster.
//
// By default a mirror is dropped. With KeepMirrors it is staged as an ordinary
// task, disabled, labelled with the download it copies. With MirrorFailover the
// parked copy is enabled when that download dies and takes over its folder,
// package and priority. Failover has its own switch, off by default, because it
// starts a transfer from a hoster the user did not pick.
//
// A link whose size is not known yet at paste matches nothing under the
// default policy, so the copies of one file are compared again once a link
// check or a backend has sized them, and when the queue starts one. A copy
// found then is parked the same way, whatever KeepMirrors says: it is a row
// the user can already see, and dropping it would look like losing a link.

import (
	"cmp"
	"log"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/dedupe"
	"github.com/junkerderprovinz/knightloader/internal/fsretry"
	"github.com/junkerderprovinz/knightloader/internal/usenet/local"
)

// keepsAsSibling reports whether a match is one the user asked to keep. A
// duplicate (the same URL twice) is never kept, whatever the setting: it would
// be a second row for the same bytes on the same hoster.
func (a *App) keepsAsSibling(m dedupe.Match) bool {
	return m.Verdict == dedupe.Mirror && a.Settings.Get().KeepMirrors
}

// stageSibling stages a link the mirror set folded away as a second copy of the
// task it matched, and reports whether it did so the caller can record the link
// as skipped otherwise.
//
// The sibling is disabled, the one way a link is parked, so the queue does not
// fetch the same file twice. Enabling it by hand starts it like any other link.
func (a *App) stageSibling(t *core.Task, m dedupe.Match) bool {
	if !a.keepsAsSibling(m) {
		return false
	}
	t.MirrorOf = m.Of.ID
	t.Enabled = false
	a.putSibling(t)
	return true
}

// putSibling stages the sibling. It bypasses put, which refuses a link the
// mirror set already covers, and otherwise does the same steps in the same
// order. The mirror set entry matters most: without it a third paste of this URL
// would become another sibling instead of a duplicate.
func (a *App) putSibling(t *core.Task) {
	a.mu.Lock()
	if t.ID == "" {
		t.ID = a.freshIDLocked()
	}
	a.tasks[t.ID] = t
	a.dupes.Add(linkEntry(t))
	c := a.copyLocked(t)
	a.mu.Unlock()
	a.publish(&c)
}

// foldLateMirrorsLocked finds the copies of t's file in the list, t included,
// and parks those that have not started, all but the one that keeps the
// download. A copy that runs beside that one in its package is stopped and
// parked too (see standDownLocked). It returns the parked tasks for the caller
// to save and broadcast. starting is set when the dispatcher is about to start
// t, which then beats a copy that has not started. Caller holds a.mu.
//
// The mirror set cannot do this: it compares a link once, as it is added, and
// lets go of a finished download, which the list still shows.
func (a *App) foldLateMirrorsLocked(t *core.Task, starting bool) []*core.Task {
	if !a.carriesLocked(t) {
		return nil
	}
	m := dedupe.NewMatcher(a.dupes.Policy(), linkEntry(t))
	if m.Blind() {
		return nil
	}
	root := mirrorRoot(a.tasks, t.ID)
	copies := []*core.Task{t}
	dir := ""
	for _, o := range a.tasks {
		if o == t || !a.carriesLocked(o) || mirrorRoot(a.tasks, o.ID) == root {
			continue
		}
		// The mirror set lets go of a finished download so the file can be
		// added again on purpose, and another package is where that lands.
		if (finished(o) || finished(t)) && o.Package != t.Package {
			continue
		}
		e := linkEntry(o)
		if _, ok := m.Mirror(e); ok {
			copies = append(copies, o)
			continue
		}
		// A size read off a hoster page is rounded, the one a download reports
		// is exact. Taken for one file only where the two would land in one
		// folder, since there the second becomes "name (2)" anyway.
		if _, ok := m.Rounded(e); ok {
			if dir == "" {
				dir = a.dirFor(t)
			}
			if a.dirFor(o) == dir {
				copies = append(copies, o)
			}
		}
	}
	if len(copies) == 1 {
		return nil
	}
	rank := func(c *core.Task) int {
		switch {
		case finished(c):
			return 3
		case a.started[c.ID]:
			return 2
		case starting && c == t:
			return 1
		}
		return 0
	}
	// The copy furthest along keeps the download, and of two that run the one
	// with more bytes; among equals the earliest paste, as at paste time, with
	// the id breaking ties so the choice does not depend on map order.
	keep := slices.MaxFunc(copies, func(x, y *core.Task) int {
		if d := rank(x) - rank(y); d != 0 {
			return d
		}
		if rank(x) == 2 {
			if d := cmp.Compare(x.Loaded, y.Loaded); d != 0 {
				return d
			}
		}
		if c := y.CreatedAt.Compare(x.CreatedAt); c != 0 {
			return c
		}
		return strings.Compare(y.ID, x.ID)
	})
	var parked []*core.Task
	for _, c := range copies {
		if c == keep {
			continue
		}
		switch {
		case a.foldableLocked(c):
		case a.stoppableLocked(c, keep):
			a.standDownLocked(c)
		default:
			continue
		}
		c.MirrorOf = keep.ID
		c.Enabled = false
		parked = append(parked, c)
	}
	return parked
}

// stoppableLocked reports whether c is a transfer the fold may stop because
// keep runs beside it: both under way, in one package, where c would land as
// "name (2)". A forced copy and a copy that was released stay. Caller holds
// a.mu.
func (a *App) stoppableLocked(c, keep *core.Task) bool {
	if c.Forced || c.MirrorOf != "" || c.Package != keep.Package {
		return false
	}
	return a.active[c.ID] && a.started[c.ID] && a.active[keep.ID] && a.started[keep.ID]
}

// standDownLocked takes a running copy off its transfer, so it waits like a
// copy that never started. Off a.mu the backend lets go of it before its files
// are deleted, and a path another task recorded stays. Caller holds a.mu.
func (a *App) standDownLocked(c *core.Task) {
	id := c.ID
	be := a.backendFor(c.Resolver)
	own := a.ownFileLocked(c)
	part, usenetPart := a.partFileLocked(c), a.usenetPartLocked(c)
	backendFiles := !a.movedFiles[id] && !a.usedByOtherLocked(id, c.File)
	delete(a.movedFiles, id)
	delete(a.active, id)
	delete(a.started, id)
	delete(a.fellBack, id)
	c.Status = core.StatusQueued
	c.Speed, c.Loaded = 0, 0
	c.StalledSince = time.Time{}
	// A path left on the parked row would count as shared and keep the file
	// from going with the copy that keeps it.
	c.File = ""
	a.spawn(func() {
		a.mu.Lock()
		a.awaitStartLocked(id)
		a.mu.Unlock()
		be.Remove(id, backendFiles)
		own.drop(id)
		if part != "" {
			if err := fsretry.Remove(part); err != nil && !os.IsNotExist(err) {
				log.Printf("could not delete %s: %v%s", part, err, taskTag(id))
			}
		}
		if usenetPart != "" {
			local.RemovePart(usenetPart)
		}
		// The slot is free once the backend has let go.
		a.mu.Lock()
		a.dispatchLocked()
		a.mu.Unlock()
	})
}

func finished(t *core.Task) bool {
	return t.Status == core.StatusDone || t.Status == core.StatusExtracting
}

// foldableLocked reports whether t can still be parked without stopping a
// transfer or overruling somebody: enabled, never started, neither held nor
// forced, and not a copy that was released. A yt-dlp row is left out, since
// its name and size describe a pick rather than a file on a hoster. Caller
// holds a.mu.
func (a *App) foldableLocked(t *core.Task) bool {
	if !t.Enabled || t.Skipped || t.Forced || t.MirrorOf != "" || t.Variant != "" || a.started[t.ID] {
		return false
	}
	return t.Status == core.StatusCollected || t.Status == core.StatusQueued
}

// carriesLocked reports whether o has brought its file or still will: finished,
// on its way, or waiting enabled in the collector or the queue. A failure with
// no retry left brings nothing, and neither does a link found offline or a
// parked or held row. Caller holds a.mu.
func (a *App) carriesLocked(o *core.Task) bool {
	if o.Skipped || o.Variant != "" {
		return false
	}
	switch o.Status {
	case core.StatusDone, core.StatusExtracting:
		return true
	case core.StatusError:
		return o.Enabled && !o.NextTry.IsZero()
	}
	return o.Enabled && o.Online != core.AvailOffline
}

// mirrorCanHelp reports whether a second hoster could plausibly get past a
// failure. Like addressMayHelp it only vetoes, so an unclassified reason
// answers yes.
//
// A full disk is the same disk for every hoster, and a cancelled run is this
// side standing the task down, often at shutdown. The backend-specific causes
// (core.ReasonBotCheck and its neighbours) are not vetoed, unlike in
// addressMayHelp and retryCannotHelp: they are facts about a site, not the file,
// and another site is exactly what a mirror offers.
func mirrorCanHelp(r core.Reason) bool {
	switch r {
	case core.ReasonDiskFull, core.ReasonCancelled:
		return false
	}
	return true
}

// mirrorRoot returns the id every copy of one file is filed under: the download
// the first sibling was staged against.
//
// It walks the chain because the mirror set may match a third copy against a
// sibling rather than the original. The walk is bounded since MirrorOf is a
// persisted column, and a cycle from a foreign store would otherwise hang the
// dispatcher with a.mu held.
func mirrorRoot(tasks map[string]*core.Task, id string) string {
	for i := 0; i < 20; i++ {
		cur := tasks[id]
		if cur == nil || cur.MirrorOf == "" {
			return id
		}
		id = cur.MirrorOf
	}
	return id
}

// MirrorRoots maps every kept copy to the task its group is filed under, so a
// reader can count the copies of one file as one file.
func MirrorRoots(tasks []*core.Task) map[string]string {
	byID := make(map[string]*core.Task, len(tasks))
	for _, t := range tasks {
		byID[t.ID] = t
	}
	out := map[string]string{}
	for _, t := range tasks {
		if t.MirrorOf != "" {
			out[t.ID] = mirrorRoot(byID, t.ID)
		}
	}
	return out
}

// HandedOver returns the failed tasks whose file another copy has taken on: an
// enabled mirror in the same group that is on its way or finished. Once every
// such copy has failed too, nothing is left to carry the file and no failure
// is handed over.
func HandedOver(tasks []*core.Task) map[string]bool {
	byID := make(map[string]*core.Task, len(tasks))
	for _, t := range tasks {
		byID[t.ID] = t
	}
	carriers := map[string][]string{}
	for _, c := range tasks {
		if c.MirrorOf == "" || !c.Enabled || c.Skipped || c.Status == core.StatusCollected {
			continue
		}
		if c.Status == core.StatusError && c.NextTry.IsZero() {
			continue
		}
		root := mirrorRoot(byID, c.ID)
		carriers[root] = append(carriers[root], c.ID)
	}
	out := map[string]bool{}
	for _, t := range tasks {
		if t.Status != core.StatusError {
			continue
		}
		for _, id := range carriers[mirrorRoot(byID, t.ID)] {
			if id != t.ID {
				out[t.ID] = true
			}
		}
	}
	return out
}

// parkedMirrorLocked picks the next copy of a dead task's file, or nil when the
// group has none left. Caller holds a.mu.
//
// A candidate is disabled and waiting in the collector or the queue. A copy
// somebody enabled is on its way already, and a skipped one was rejected.
// Oldest first is paste order; the id breaks ties so the choice does not depend
// on map order.
func (a *App) parkedMirrorLocked(dead *core.Task) *core.Task {
	root := mirrorRoot(a.tasks, dead.ID)
	var best *core.Task
	for id, c := range a.tasks {
		if id == dead.ID || c.MirrorOf == "" || c.Enabled || c.Skipped {
			continue
		}
		if c.Status != core.StatusCollected && c.Status != core.StatusQueued {
			continue
		}
		if mirrorRoot(a.tasks, id) != root {
			continue
		}
		switch {
		case best == nil, c.CreatedAt.Before(best.CreatedAt):
			best = c
		case c.CreatedAt.Equal(best.CreatedAt) && c.ID < best.ID:
			best = c
		}
	}
	return best
}

// handOverToMirrorLocked enables the parked copy of a task that has just died
// and gives it that task's job. It returns the enabled sibling for the caller
// to save and broadcast, and the retry delay still to arm, which is zero after a
// handover so two transfers of one file never race. Caller holds a.mu.
//
// A handover happens when the retries are spent, or at once when the host says
// the file is gone (ReasonGone), in which case the retry already armed is taken
// back. A sibling that took over stays enabled and is never picked again, so N
// copies allow at most N-1 handovers. The original stays in StatusError with
// its reason and retry count, so the list still shows that the first hoster
// failed. The sibling starts with a full retry budget, since it is a different
// host.
func (a *App) handOverToMirrorLocked(dead *core.Task, retryIn time.Duration) (*taskCopy, time.Duration) {
	// Kept copies are what the switch is offered for. A copy parked late with
	// them switched off stays parked.
	if s := a.Settings.Get(); !s.KeepMirrors || !s.MirrorFailover || !mirrorCanHelp(dead.Reason) {
		return nil, retryIn
	}
	if retryIn > 0 && dead.Reason != core.ReasonGone {
		return nil, retryIn
	}
	m := a.parkedMirrorLocked(dead)
	if m == nil {
		return nil, retryIn
	}
	if retryIn > 0 {
		dead.Retries--
		dead.NextTry = time.Time{}
	}
	// Folder, package and priority belong to the file rather than the link, and
	// a rule or hand edit on the original row never reached the parked copy.
	m.Dir, m.Package, m.Priority = dead.Dir, dead.Package, dead.Priority
	m.Enabled = true
	m.Status = core.StatusQueued
	// A task on its way to a backend must not carry a verdict from before it
	// ran, as in startTasks.
	m.ClearFailure()
	m.Speed = 0
	// A sibling already in the wait queue would otherwise be in it twice and be
	// started twice.
	a.dequeueLocked(m.ID)
	a.queue = append(a.queue, m.ID)
	a.dispatchLocked()
	// Copied after the dispatch, which may settle a refusal onto the task.
	c := a.copyLocked(m)
	return &c, 0
}
