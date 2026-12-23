package xfs

import (
	"context"
	"sync"
	"time"
)

// sitePause is the wait a site named only after a captcha was solved. It is
// for the address, so every other free file would spend a captcha to hear it.
type sitePause struct {
	mu    sync.Mutex
	until time.Time
	// called ends the captchas open when the site names a wait.
	called context.Context
	call   context.CancelFunc
}

func newSitePause() *sitePause {
	p := &sitePause{}
	p.called, p.call = context.WithCancel(context.Background())
	return p
}

// start keeps every captcha back until until.
func (p *sitePause) start(until time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.until = until
	p.call()
	p.called, p.call = context.WithCancel(context.Background())
}

func (p *sitePause) forget() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.until = time.Time{}
}

// left is how much of the wait is still to go at now.
func (p *sitePause) left(now time.Time) time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	return max(p.until.Sub(now), 0)
}

// watch returns a context for a captcha, which ends once a wait starts.
func (p *sitePause) watch(ctx context.Context) (context.Context, context.CancelFunc) {
	p.mu.Lock()
	defer p.mu.Unlock()
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(p.called, cancel)
	return ctx, func() { stop(); cancel() }
}

// ForgetPause lets the next free download ask the site again, as after a
// change of address.
func (b *Backend) ForgetPause() { b.pause.forget() }

// Resume asks the site again, as the wait the download was paused in may no
// longer hold.
func (b *Backend) Resume(taskID string) {
	b.ForgetPause()
	b.Runs.Resume(taskID)
}

// passFree is pass for a free download, which asks for no captcha while the
// site makes this address wait.
func (b *Backend) passFree(ctx context.Context, taskID string, p *Page, countdown func(time.Duration) error) (string, error) {
	if p.Captcha == nil {
		return b.pass(ctx, taskID, p, countdown)
	}
	asking, done := b.pause.watch(ctx)
	defer done()
	if left := b.pause.left(b.Now()); left > 0 {
		return "", &WaitError{Wait: left}
	}
	answer, err := b.pass(asking, taskID, p, countdown)
	if err != nil && asking.Err() != nil && ctx.Err() == nil {
		return "", &WaitError{Wait: b.pause.left(b.Now())}
	}
	return answer, err
}
