package app

// Free space on the destination volume is checked before bytes move, not only
// after a write fails with core.ReasonDiskFull.
//
// There are two marks because the two actions cost different amounts. Below
// settings.DiskLowSpace nothing new starts. Below settings.DiskCriticalSpace
// running transfers are stopped and requeued, which throws away the progress
// of a transfer that cannot resume.
//
// Every check fails open: when internal/diskspace cannot tell, the guard has
// no opinion. Blocking on ignorance would stop a healthy machine with no
// visible reason.

import (
	"cmp"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/diskspace"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

// freeSpace is a variable so tests can simulate a full disk. Only tests write
// it, before the App under test runs.
var freeSpace = diskspace.Free

// diskCheckInterval is how often the watcher checks the volumes running
// transfers write into. Much longer and a fast line could fill the last
// gigabyte between ticks; much shorter gains nothing.
const diskCheckInterval = 15 * time.Second

// diskState is one App's disk-guard bookkeeping, kept in a package-level map
// keyed by *App.
type diskState struct {
	startOnce sync.Once

	mu sync.Mutex
	// critical holds the folders currently under the pause mark, so the log
	// line is written on the crossing rather than on every pass. Stopped tasks
	// are not tracked here: they sit in the wait queue, and the dispatcher's
	// own check keeps them there.
	critical map[string]bool
}

var (
	diskMu  sync.Mutex
	diskReg = map[*App]*diskState{}
)

// diskStateFor returns this App's disk bookkeeping, building it on first use.
func (a *App) diskStateFor() *diskState {
	diskMu.Lock()
	defer diskMu.Unlock()
	st, ok := diskReg[a]
	if !ok {
		st = &diskState{critical: map[string]bool{}}
		diskReg[a] = st
	}
	return st
}

// ensureDiskWatcher starts the watch loop once per App. It is called from
// dispatchLocked, like ensureStallWatcher, and is cheap after the first call.
func (a *App) ensureDiskWatcher() {
	st := a.diskStateFor()
	st.startOnce.Do(func() { a.spawn(a.diskWatchLoop) })
}

// diskWatchLoop runs until a.ctx is done.
func (a *App) diskWatchLoop() {
	tick := time.NewTicker(diskCheckInterval)
	defer tick.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-tick.C:
			a.diskPass()
			a.retryDiskWaits()
			a.retryFullUnpacks()
		}
	}
}

// unpackRetryGain is how much more room than the last try had an unpacking waits
// for. How large an archive unpacks is only known once it has, so one that never
// fits would otherwise be tried on every pass.
const unpackRetryGain = 1 << 30

// retryFullUnpacks queues the unpackings that failed on a full disk again once
// there is room for them: as much as the archive takes itself, beside what the
// settings keep free.
func (a *App) retryFullUnpacks() {
	cfg := a.Settings.Get()
	var started []taskCopy
	a.mu.Lock()
	for id, t := range a.tasks {
		if t == nil || t.Status != core.StatusDone || t.Unpack != core.UnpackFailed || t.ErrorCode != core.CodeDiskFull ||
			!strings.HasPrefix(t.Error, extractErrorPrefix) || a.relocating[id] || a.usenetHeldLocked(t) {
			continue
		}
		target, path := a.extractionDueLocked(t, cfg)
		if target != t {
			continue
		}
		if _, err := os.Stat(path); err != nil {
			continue
		}
		var size int64
		for _, part := range a.volumeSetLocked(t) {
			size += part.Size
		}
		into := cmp.Or(a.unpackPlanFor(t, cfg).Dest, filepath.Dir(path))
		free, ok := freeSpace(into)
		if !ok || free < uint64(size)+uint64(max(cfg.DiskReserve, cfg.DiskCriticalSpace, 0)) {
			continue
		}
		if last, failed := a.unpackLocked().fullAt[id]; failed && free < last+unpackRetryGain {
			continue
		}
		if a.enqueueExtractLocked(target, path) != nil {
			log.Printf("there is room again, so the archive is unpacked once more%s", taskTag(id))
			started = append(started, a.copyLocked(target))
		}
	}
	a.mu.Unlock()
	a.publishTasks(started)
}

// retryDiskWaits runs the dispatcher again while downloads wait for room.
// Freeing space produces no event of its own, so without it a queue held by
// the reserve stays held, its rows still saying they wait for disk, until
// some unrelated download ends or a link is added.
func (a *App) retryDiskWaits() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, t := range a.tasks {
		if t != nil && t.Status == core.StatusQueued && t.Waiting == core.WaitingDisk {
			a.dispatchLocked()
			return
		}
	}
}

// diskPass stops transfers writing into a volume that is under the pause mark.
// It is a watcher rather than part of dispatchLocked because a running download
// produces no event that reaches the dispatcher until it ends.
func (a *App) diskPass() {
	cfg := a.Settings.Get()
	if cfg.DiskCriticalSpace <= 0 {
		return
	}
	// Grouped by folder so downloads sharing one cost a single stat.
	byDir := map[string][]string{}
	a.mu.Lock()
	for id := range a.active {
		t := a.tasks[id]
		if t == nil {
			continue
		}
		for _, dir := range a.writesInto(t) {
			byDir[dir] = append(byDir[dir], id)
		}
	}
	a.mu.Unlock()

	st := a.diskStateFor()
	var stop []string
	for dir, ids := range byDir {
		free, ok := freeSpace(dir)
		if !ok {
			continue
		}
		if free >= uint64(cfg.DiskCriticalSpace) {
			st.clearCritical(dir)
			continue
		}
		if st.markCritical(dir) {
			log.Printf("only %d bytes left on %s; stopping %d transfer(s) writing into it", free, dir, len(ids))
		}
		stop = append(stop, ids...)
	}
	// Sorted so repeated passes act in the same order and the logs compare.
	slices.Sort(stop)
	for _, id := range slices.Compact(stop) {
		// StopBack rather than Pause: the task returns to the wait queue and
		// starts again by itself once space is freed.
		a.StopBack(id)
	}
}

// markCritical records that dir is under the pause mark and reports whether
// this is the crossing rather than a repeat.
func (st *diskState) markCritical(dir string) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.critical[dir] {
		return false
	}
	st.critical[dir] = true
	return true
}

// clearCritical removes the mark from a recovered volume, so the next crossing
// is logged again.
func (st *diskState) clearCritical(dir string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	delete(st.critical, dir)
}

// spaceCheck is one dispatch pass's view of the destination volumes. It is
// rebuilt every pass because free space changes, and it caches per folder
// because many tasks share one. The stat runs under a.mu, like the collision
// check's os.Stat, so an unresponsive network mount can block the dispatcher.
type spaceCheck struct {
	cfg settings.Settings
	// free is what each folder's volume reported; known says whether it
	// reported at all, which a zero byte count cannot express.
	free  map[string]uint64
	known map[string]bool
	// promised is what is already committed to each volume: the downloads this
	// pass started and, unless fileTakesItsRoomAtOnce, what the running ones
	// still have to fetch.
	promised map[string]int64
	// volumes is the volume of each folder, see volumeAt.
	volumes map[string]string
}

// fileTakesItsRoomAtOnce reports whether giving a file its full size takes the
// room for it. NTFS does; elsewhere the file is sparse and takes room only as
// bytes arrive, so the volume still counts the rest of it as free.
const fileTakesItsRoomAtOnce = runtime.GOOS == "windows"

// newSpaceCheck builds the per-pass view.
func newSpaceCheck(cfg settings.Settings) *spaceCheck {
	return &spaceCheck{
		cfg:      cfg,
		free:     map[string]uint64{},
		known:    map[string]bool{},
		promised: map[string]int64{},
		volumes:  map[string]string{},
	}
}

// off reports that neither the reserve nor the floor is configured.
func (s *spaceCheck) off() bool {
	return s.cfg.DiskReserve <= 0 && s.cfg.DiskLowSpace <= 0
}

// freeAt is the volume's answer for dir, read at most once per pass.
func (s *spaceCheck) freeAt(dir string) (uint64, bool) {
	if known, seen := s.known[dir]; seen {
		return s.free[dir], known
	}
	got, ok := freeSpace(dir)
	s.free[dir] = got
	s.known[dir] = ok
	return got, ok
}

// volumeAt names the volume dir is on, looked up once per pass. A folder whose
// volume is unknown stands for itself.
func (s *spaceCheck) volumeAt(dir string) string {
	if v, seen := s.volumes[dir]; seen {
		return v
	}
	v, ok := diskspace.Volume(dir)
	if !ok {
		v = dir
	}
	s.volumes[dir] = v
	return v
}

// writesInto is the folder t ends up in and, where one is set, the working
// folder it arrives in, which may be on another volume.
func (a *App) writesInto(t *core.Task) []string {
	dirs := []string{a.dirFor(t)}
	if work := a.stagedDirFor(t); work != "" {
		dirs = append(dirs, work)
	}
	return dirs
}

// admit is admitTo for every folder t writes into.
func (s *spaceCheck) admit(dirs []string, t *core.Task) core.Waiting {
	for _, dir := range dirs {
		if w := s.admitTo(dir, t); w != core.WaitingNone {
			return w
		}
	}
	return core.WaitingNone
}

// admitTo returns why t may not start yet, or core.WaitingNone. A task without a
// known size skips the per-file arithmetic but still respects the floor; the
// backend reports a real size soon after starting, and the pause mark catches
// it if it does not fit.
func (s *spaceCheck) admitTo(dir string, t *core.Task) core.Waiting {
	if s.off() {
		return core.WaitingNone
	}
	need := remainingBytes(t)
	// With only a reserve configured and no size to measure, no stat could
	// change the answer.
	if s.cfg.DiskLowSpace <= 0 && need <= 0 {
		return core.WaitingNone
	}
	free, ok := s.freeAt(dir)
	if !ok {
		return core.WaitingNone
	}
	// Saturate at zero; free is unsigned.
	if p := uint64(s.promised[s.volumeAt(dir)]); p >= free {
		free = 0
	} else {
		free -= p
	}
	if s.cfg.DiskLowSpace > 0 && free < uint64(s.cfg.DiskLowSpace) {
		return core.WaitingDisk
	}
	if need <= 0 {
		return core.WaitingNone
	}
	if s.cfg.DiskReserve <= 0 {
		return core.WaitingNone
	}
	if free < uint64(need)+uint64(s.cfg.DiskReserve) {
		return core.WaitingDisk
	}
	return core.WaitingNone
}

// commit books what t still has to fetch against the volumes it writes into,
// once for each, so the next task sees what is left.
func (s *spaceCheck) commit(dirs []string, t *core.Task) {
	if s.off() {
		return
	}
	need := remainingBytes(t)
	booked := map[string]bool{}
	for _, dir := range dirs {
		if v := s.volumeAt(dir); !booked[v] {
			booked[v] = true
			s.promised[v] += need
		}
	}
}

// remainingBytes is what t still has to fetch, or 0 when its size is unknown.
// Loaded bytes already occupy the volume, and the clamp covers a backend that
// reports more than the announced size.
func remainingBytes(t *core.Task) int64 {
	if t == nil || t.Size <= 0 {
		return 0
	}
	if t.Loaded >= t.Size {
		return 0
	}
	return t.Size - t.Loaded
}
