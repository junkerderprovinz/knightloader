package xfs

import (
	"context"
	"errors"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/hoster"
)

// sitePause is the wait a site named only after a captcha was solved, or the
// time until the next look at a daily limit the file pages show. It is for
// the address, so every other free file would only hear the same.
type sitePause struct {
	mu    sync.Mutex
	until time.Time
	// shown is set while the file pages themselves show the daily limit, so
	// that looking at one costs no captcha.
	shown bool
	// looking holds the one download that looks whether the limit still
	// stands.
	looking chan struct{}
	// called ends the captchas open when the site names a wait.
	called context.Context
	call   context.CancelFunc
}

func newSitePause() *sitePause {
	p := &sitePause{looking: make(chan struct{}, 1)}
	p.called, p.call = context.WithCancel(context.Background())
	return p
}

// start keeps every captcha back until until.
func (p *sitePause) start(until time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.hold(until, false)
}

// limited puts every free download off until the next look at the daily limit.
func (p *sitePause) limited(now time.Time) *limitError {
	p.mu.Lock()
	defer p.mu.Unlock()
	known := p.shown
	if !known || !p.until.After(now) {
		p.hold(now.Add(lookAfter()), true)
	}
	return &limitError{wait: p.until.Sub(now), known: known}
}

func (p *sitePause) hold(until time.Time, shown bool) {
	p.until, p.shown = until, shown
	p.call()
	p.called, p.call = context.WithCancel(context.Background())
}

func (p *sitePause) forget() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.until, p.shown = time.Time{}, false
}

func (p *sitePause) limitShown() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.shown
}

// left is how much of the wait is still to go at now.
func (p *sitePause) left(now time.Time) time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	return max(p.until.Sub(now), 0)
}

// wait is the error of a download held back at now.
func (p *sitePause) wait(now time.Time) error {
	left := p.left(now)
	if p.limitShown() {
		return &limitError{wait: left, known: true}
	}
	return &WaitError{Wait: left}
}

// watch returns a context for a captcha, which ends once a wait starts.
func (p *sitePause) watch(ctx context.Context) (context.Context, context.CancelFunc) {
	p.mu.Lock()
	defer p.mu.Unlock()
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(p.called, cancel)
	return ctx, func() { stop(); cancel() }
}

// limitError puts a download off until the next look at the daily limit.
type limitError struct {
	wait time.Duration
	// known is set when another download already met the limit.
	known bool
}

func (e *limitError) Error() string {
	return "the daily limit for free downloads is used up, next look in " + hoster.Span(e.wait)
}

// lookAfter is the time to the next look at a daily limit, which varies so
// that the looks keep no beat.
func lookAfter() time.Duration { return 20*time.Minute + rand.N(10*time.Minute) }

// ForgetPause lets the next free download ask the site again, as after a
// change of address.
func (b *Backend) ForgetPause() { b.pause.forget() }

// Resume asks the site again, as the wait the download was paused in may no
// longer hold.
func (b *Backend) Resume(taskID string) {
	b.ForgetPause()
	b.Runs.Resume(taskID)
}

// openFree is open for a free download. While the file pages show the daily
// limit, one download at a time looks whether it still stands, and the others
// go on once it is gone.
func (b *Backend) openFree(ctx context.Context, taskID, link string) (*Page, error) {
	if b.pause.limitShown() {
		select {
		case b.pause.looking <- struct{}{}:
			defer func() { <-b.pause.looking }()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		if b.pause.left(b.Now()) > 0 {
			return nil, b.pause.wait(b.Now())
		}
	}
	p, err := b.open(ctx, taskID, b.client.NewSession(), link)
	var w *WaitError
	switch {
	case errors.As(err, &w) && w.Day:
		return nil, b.pause.limited(b.Now())
	case err == nil && b.pause.limitShown():
		b.pause.forget()
	}
	return p, err
}

// passFree is pass for a free download, which asks for no captcha while the
// site makes this address wait.
func (b *Backend) passFree(ctx context.Context, taskID string, p *Page, countdown func(time.Duration) error) (string, error) {
	if p.Captcha == nil {
		return b.pass(ctx, taskID, p, countdown)
	}
	asking, done := b.pause.watch(ctx)
	defer done()
	if b.pause.left(b.Now()) > 0 {
		return "", b.pause.wait(b.Now())
	}
	answer, err := b.pass(asking, taskID, p, countdown)
	if err != nil && asking.Err() != nil && ctx.Err() == nil {
		return "", b.pause.wait(b.Now())
	}
	return answer, err
}
