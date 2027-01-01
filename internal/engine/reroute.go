package engine

import (
	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/junkerderprovinz/knightloader/internal/proxycfg"
)

// Reroute moves the task's HTTP transfer onto route r, keeping what it has
// written. A running transfer reconnects over r at once, any other goes over
// it when it next runs. It reports false when the engine holds no HTTP
// transfer of the task, or holds one that is being paused or reconnected.
func (e *Engine) Reroute(taskID string, r proxycfg.Route) bool {
	e.mu.Lock()
	if j, ok := e.parked[taskID]; ok {
		j.Route = r
		e.parked[taskID] = j
		e.mu.Unlock()
		return true
	}
	if m := e.mends[taskID]; m != nil {
		e.mu.Unlock()
		e.rerouteMend(taskID, m, r)
		return true
	}
	gid := e.toGopeed[taskID]
	j := e.jobs[taskID]
	busy := gid == "" || e.closed || e.reconnecting[gid] != nil || e.pausing[gid] > 0
	e.mu.Unlock()
	if busy {
		return false
	}
	t := e.d.GetTask(gid)
	if t == nil {
		return false
	}
	j.Route, j.URL = r, t.Meta.Req.URL
	proxy := e.proxyFor(e.ctx, j)
	// The job takes the route along with the transfer, since a reconnect that
	// finds its file gone starts over from the job.
	patch := func(gid string) error {
		if err := e.d.Patch(gid, &base.Request{Proxy: proxy}, nil); err != nil {
			return err
		}
		e.mu.Lock()
		defer e.mu.Unlock()
		if j, ok := e.jobs[taskID]; ok {
			j.Route = r
			e.jobs[taskID] = j
		}
		return nil
	}
	if t.Status == base.DownloadStatusRunning {
		return e.reconnect(taskID, patch)
	}
	return patch(gid) == nil
}

// rerouteMend moves m onto r. A run under way holds a client for its old
// route, so it is stopped and another carries on with what is still missing.
func (e *Engine) rerouteMend(taskID string, m *mend, r proxycfg.Route) {
	e.mu.Lock()
	defer e.mu.Unlock()
	m.job.Route = r
	if j, ok := e.jobs[taskID]; ok {
		j.Route = r
		e.jobs[taskID] = j
	}
	if m.cancel == nil {
		return
	}
	m.cancel()
	m.cancel = nil
	m.moving = true
	ended := m.ended
	e.mu.Unlock()
	<-ended
	e.mu.Lock()
	// A pause or a resume meanwhile has decided about the run already.
	if m.moving && m.cancel == nil && e.mends[taskID] == m && !e.closed {
		e.runMendLocked(taskID, m)
	}
	m.moving = false
}
