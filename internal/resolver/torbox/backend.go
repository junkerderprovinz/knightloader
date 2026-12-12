package torbox

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
)

// Downloader is the byte-transfer backend TorBox hands the resolved CDN URL to.
type Downloader interface {
	// Handover starts the transfer of url. relink asks TorBox for a fresh url
	// to the same file, for what is left when this one stops working part way.
	Handover(taskID, url string, conns int, relink func(context.Context) (string, error))
	Pause(taskID string)
	Resume(taskID string)
	Remove(taskID string, deleteFiles bool)
}

// Backend unlocks a hoster link via TorBox, then delegates the actual download
// to the engine. It mirrors TorBox's own prepare phase into the task, then the
// engine's progress takes over once the CDN URL is ready.
type Backend struct {
	c   *Client
	eng Downloader

	onUpdate func(taskID string, u core.Update)

	*Handovers
}

// Handovers is every link one account's backend is unlocking or has handed to
// the engine, by task. It outlives the backend: a rewire builds a new backend
// for the account, and a pause or a removal still has to reach the transfers
// the old one handed on.
type Handovers struct {
	mu     sync.Mutex
	cancel map[string]context.CancelFunc
	link   map[string]string // original hoster link, for resume
	handed map[string]bool   // true once the engine owns the transfer
	jobID  map[string]int64  // TorBox web-download id, for cleanup on Remove
	// conns is the dispatcher's connection count for each task, kept for the
	// handover after the prepare phase and after a Resume.
	conns map[string]int
}

func NewHandovers() *Handovers {
	return &Handovers{
		cancel: map[string]context.CancelFunc{},
		link:   map[string]string{},
		handed: map[string]bool{},
		jobID:  map[string]int64{},
		conns:  map[string]int{},
	}
}

func NewBackend(c *Client, eng Downloader, h *Handovers, onUpdate func(taskID string, u core.Update)) *Backend {
	return &Backend{c: c, eng: eng, onUpdate: onUpdate, Handovers: h}
}

// Download starts a new attempt, with a new web download: one an earlier
// attempt left behind may be the one that failed.
func (b *Backend) Download(taskID, link string, _ map[string]string, conns int) {
	b.mu.Lock()
	b.link[taskID] = link
	b.handed[taskID] = false
	b.conns[taskID] = conns
	old := b.jobID[taskID]
	delete(b.jobID, taskID)
	b.mu.Unlock()
	if old != 0 {
		b.deleteJob(old)
	}
	b.start(taskID, link)
}

// start begins an unlock. Its cancel stays in b.cancel until the next start or
// a Remove replaces it: a run that deleted its own entry on the way out could
// delete the one a Resume had just put there, and the next Pause would not
// reach that unlock.
func (b *Backend) start(taskID, link string) {
	ctx, cancel := context.WithCancel(context.Background())
	b.mu.Lock()
	b.cancel[taskID] = cancel
	b.mu.Unlock()
	go b.run(ctx, taskID, link)
}

func (b *Backend) run(ctx context.Context, taskID, link string) {
	b.onUpdate(taskID, core.Update{Status: core.StatusRunning, Note: "unlocking via TorBox…"})
	// A resume goes on with the job a paused run left on the account, which
	// TorBox counts against the plan's active downloads.
	b.mu.Lock()
	id := b.jobID[taskID]
	b.mu.Unlock()
	if id == 0 {
		created, err := b.c.CreateWebDownload(ctx, link)
		if err != nil {
			b.fail(ctx, taskID, err)
			return
		}
		b.mu.Lock()
		_, live := b.link[taskID]
		if live {
			b.jobID[taskID] = created
		}
		b.mu.Unlock()
		if !live {
			// Removed while TorBox was creating the job, so Remove had no job
			// to delete.
			b.deleteJob(created)
			return
		}
		id = created
	}

	// Poll until TorBox has the file on its CDN, mirroring its own fetch phase.
	ticker := time.NewTicker(pollEvery)
	defer ticker.Stop()
	var ready *WebDownload
	misses := 0
	for ready == nil {
		wd, err := b.c.Get(ctx, id)
		switch {
		case err == nil:
			misses = 0
			if wd.DownloadPresent && len(wd.Files) > 0 {
				ready = wd
				continue
			}
			if state := strings.ToLower(wd.DownloadState); strings.Contains(state, "error") || strings.Contains(state, "fail") {
				b.fail(ctx, taskID, fmt.Errorf("TorBox reports the download as %s", wd.DownloadState))
				return
			}
			size := wd.Size
			b.onUpdate(taskID, core.Update{
				Status: core.StatusRunning,
				Name:   wd.Name,
				Size:   size,
				Loaded: int64(wd.Progress * float64(size)),
				Speed:  wd.DownloadSpeed,
			})
		case gone(err):
			// Deleted on the TorBox website: no later read will find it.
			b.fail(ctx, taskID, err)
			return
		default:
			if misses++; misses >= pollMisses {
				b.fail(ctx, taskID, err)
				return
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}

	f := ready.Files[0]
	direct, err := b.c.RequestDL(ctx, id, f.ID)
	if err != nil {
		b.fail(ctx, taskID, err)
		return
	}
	name := f.Name
	if name == "" {
		name = ready.Name
	}
	b.onUpdate(taskID, core.Update{Status: core.StatusRunning, Name: name, Size: f.Size})

	// Hand the direct CDN URL to the engine; its progress now drives the task.
	// Pause and Remove cancel under b.mu, so one that came after TorBox
	// answered is seen here and the link is not handed on.
	b.mu.Lock()
	if ctx.Err() != nil {
		b.mu.Unlock()
		return
	}
	b.handed[taskID] = true
	conns := b.conns[taskID]
	b.mu.Unlock()
	b.eng.Handover(taskID, direct, conns, func(ctx context.Context) (string, error) {
		return b.c.RequestDL(ctx, id, f.ID)
	})
}

// pollEvery paces the reads of a job TorBox is still fetching. Tests shorten
// it.
var pollEvery = 2 * time.Second

// pollMisses is how many failed reads of a job in a row end the unlock: a
// minute of them at pollEvery. Without a bound a job TorBox stopped answering
// for keeps the task running and spends the account's request budget.
const pollMisses = 30

// gone reports whether the job has disappeared from the TorBox account.
func gone(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Code == "ITEM_NOT_FOUND"
}

// fail reports err on the task, unless the run was cancelled: Pause and Remove
// cancel it and set the task's state themselves.
func (b *Backend) fail(ctx context.Context, taskID string, err error) {
	if ctx.Err() != nil {
		return
	}
	u := core.Update{Status: core.StatusError, Speed: 0, Err: "torbox: " + err.Error(), HostDown: SiteDisabled(err)}
	// Only an answer from TorBox is TorBox turning the link down.
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		u.Code, u.Params = core.CodeDebridRefused, map[string]string{"service": Torrents{}.Label()}
	}
	b.onUpdate(taskID, u)
}

func (b *Backend) Pause(taskID string) {
	b.mu.Lock()
	handed := b.handed[taskID]
	if cancel := b.cancel[taskID]; cancel != nil && !handed {
		cancel()
	}
	b.mu.Unlock()
	if handed {
		b.eng.Pause(taskID)
		return
	}
	b.onUpdate(taskID, core.Update{Status: core.StatusPaused, Speed: 0})
}

func (b *Backend) Resume(taskID string) {
	b.mu.Lock()
	handed := b.handed[taskID]
	link := b.link[taskID]
	b.mu.Unlock()
	if handed {
		b.eng.Resume(taskID)
		return
	}
	if link != "" {
		b.start(taskID, link)
	}
}

func (b *Backend) Remove(taskID string, deleteFiles bool) {
	b.mu.Lock()
	if c, ok := b.cancel[taskID]; ok {
		c()
	}
	handed := b.handed[taskID]
	job := b.jobID[taskID]
	delete(b.cancel, taskID)
	delete(b.link, taskID)
	delete(b.handed, taskID)
	delete(b.jobID, taskID)
	delete(b.conns, taskID)
	b.mu.Unlock()
	if handed {
		b.eng.Remove(taskID, deleteFiles)
	}
	if job != 0 {
		b.deleteJob(job)
	}
}

// deleteJob drops a web download from the TorBox account, best effort and off
// the caller's goroutine.
func (b *Backend) deleteJob(job int64) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = b.c.Delete(ctx, job)
	}()
}
