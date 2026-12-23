package xfs_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs/xfstest"
)

// pauses is a backend whose waits last until the test ends, with what each
// task was told and asked.
type pauses struct {
	*xfs.Backend
	mu    sync.Mutex
	notes map[string]string
	asked map[string]int
}

func newPauses(t *testing.T, srv *xfstest.Server, solve func(ctx context.Context, taskID string) (string, error)) *pauses {
	p := &pauses{notes: map[string]string{}, asked: map[string]int{}}
	p.Backend = xfs.NewBackend(xfs.NewClient(site, srv.URL, srv.Client()), &fakeEngine{got: make(chan handoff, 4)}, func(id string, u core.Update) {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.notes[id] = u.Note + u.Err
	})
	p.Sleep = func(ctx context.Context, _ time.Duration) error { <-ctx.Done(); return ctx.Err() }
	p.Solve = func(ctx context.Context, id string, _ xfs.Captcha) (string, error) {
		p.mu.Lock()
		p.asked[id]++
		p.mu.Unlock()
		return solve(ctx, id)
	}
	t.Cleanup(func() {
		p.Remove("t1", false)
		p.Remove("t2", false)
	})
	return p
}

func (p *pauses) await(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		p.mu.Lock()
		done := ok()
		p.mu.Unlock()
		if done {
			return
		}
	}
	t.Fatalf("never %s: notes %v, captchas %v", what, p.notes, p.asked)
}

func (p *pauses) awaitPause(t *testing.T, id string) {
	t.Helper()
	p.await(t, id+" waited", func() bool { return strings.HasPrefix(p.notes[id], "Waiting for Example: ") })
}

func pausingServer(t *testing.T) (srv *xfstest.Server, first, second string) {
	srv = xfstest.New(t, site.Host, nil)
	srv.Captcha(xfstest.Turnstile)
	srv.WaitAfterCaptcha(5400, 5400, 5400)
	return srv, srv.Add("k3m9x2p7q1ab", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)}),
		srv.Add("w8r4t6y2u5cd", xfstest.File{Name: "b.bin", Body: make([]byte, 1024)})
}

func answered(context.Context, string) (string, error) { return xfstest.Token, nil }

func TestAWaitToldAfterACaptchaIsSatOutBeforeAnyOtherFileAsksForOne(t *testing.T) {
	srv, first, second := pausingServer(t)
	p := newPauses(t, srv, answered)

	p.Download("t1", first, nil, 1)
	p.awaitPause(t, "t1")
	p.Download("t2", second, nil, 1)
	p.awaitPause(t, "t2")

	if p.asked["t1"] != 1 || p.asked["t2"] != 0 {
		t.Errorf("captchas asked %v, want the first file's alone", p.asked)
	}
}

func TestAWaitToldAfterACaptchaTakesBackTheOneOpenForAnotherFile(t *testing.T) {
	srv, first, second := pausingServer(t)
	p := newPauses(t, srv, func(ctx context.Context, id string) (string, error) {
		if id == "t2" {
			<-ctx.Done()
			return "", ctx.Err()
		}
		return xfstest.Token, nil
	})

	p.Download("t2", second, nil, 1)
	p.await(t, "t2 asked", func() bool { return p.asked["t2"] == 1 })
	p.Download("t1", first, nil, 1)
	p.awaitPause(t, "t2")
}

func TestADownloadResumedInAWaitAsksTheSiteAgain(t *testing.T) {
	srv, first, _ := pausingServer(t)
	p := newPauses(t, srv, answered)

	p.Download("t1", first, nil, 1)
	p.awaitPause(t, "t1")
	p.Pause("t1")
	p.Resume("t1")

	p.await(t, "t1 asked again", func() bool { return p.asked["t1"] == 2 })
}

func TestAWaitForgottenLetsTheNextFileAskForItsCaptcha(t *testing.T) {
	srv, first, second := pausingServer(t)
	p := newPauses(t, srv, answered)

	p.Download("t1", first, nil, 1)
	p.awaitPause(t, "t1")
	p.ForgetPause()
	p.Download("t2", second, nil, 1)

	p.await(t, "t2 asked", func() bool { return p.asked["t2"] == 1 })
}

func TestAfterTheWaitTheFileComesWithASecondCaptcha(t *testing.T) {
	srv, first, _ := pausingServer(t)
	b, eng, h := newBackend(srv)
	start := time.Now()
	b.Now = func() time.Time { return start.Add(h.waited()) }

	b.Download("t1", first, nil, 1)
	awaitHandoff(t, eng)

	if len(h.captchas) != 4 || h.waited() != 3*90*time.Minute {
		t.Errorf("%d captchas and %s waited, want one more captcha than the three waits of 90 minutes", len(h.captchas), h.waited())
	}
}
