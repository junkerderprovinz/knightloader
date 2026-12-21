package turbobit

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver/turbobit/turbobittest"
)

type clock struct {
	mu    sync.Mutex
	slept []time.Duration
}

func (c *clock) sleep(_ context.Context, d time.Duration) error {
	c.mu.Lock()
	c.slept = append(c.slept, d)
	c.mu.Unlock()
	return nil
}

func (c *clock) total() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	var sum time.Duration
	for _, d := range c.slept {
		sum += d
	}
	return sum
}

func newFreeBackend(srv *turbobittest.Server, h Host) (*FreeBackend, *fakeEngine, *updates, *solver, *clock) {
	eng := &fakeEngine{got: make(chan handoff, 4)}
	ups := &updates{}
	sv := &solver{answer: turbobittest.Token}
	clk := &clock{}
	b := NewFreeBackend(hostAt(srv, h), NewClient(hostAt(srv, h), srv.Client()), eng, ups.add)
	b.Solve, b.Sleep = sv.solve, clk.sleep
	return b, eng, ups, sv, clk
}

func TestAFreeDownloadAnswersTheCaptchaSitsOutTheCountdownAndGoesOutOnOneConnection(t *testing.T) {
	srv := turbobittest.New(t)
	srv.Countdown(60)
	srv.Add(fileID, turbobittest.File{Name: "Holiday.Clip.mkv", Size: 2048})
	b, eng, ups, sv, clk := newFreeBackend(srv, Turbobit)

	b.Download("t1", "https://turbobit.net/"+fileID+"/Holiday.Clip.mkv.html", nil, 8)
	got := awaitHandoff(t, eng)

	if got.url != srv.FileURL(fileID, false) || got.conns != 1 {
		t.Errorf("handed on %s over %d connections, want the free link over one", got.url, got.conns)
	}
	asked := sv.asked()
	if len(asked) != 1 || asked[0].Kind != hoster.Turnstile || asked[0].SiteKey != turbobittest.SiteKey ||
		asked[0].PageURL != "https://turbobit.net/download/free/"+fileID {
		t.Errorf("captchas = %+v, want the free page's Turnstile", asked)
	}
	if d := clk.total(); d != 61*time.Second {
		t.Errorf("slept %v, want the 60 second countdown and the slack", d)
	}
	shown := false
	for _, u := range ups.list() {
		shown = shown || strings.Contains(u.Note, "Waiting for Turbobit:")
	}
	if !shown {
		t.Error("the countdown never showed on the task")
	}
}

func TestTheWaitBetweenFreeDownloadsIsSatOutBeforeTheCaptcha(t *testing.T) {
	srv := turbobittest.New(t)
	srv.Countdown(0)
	srv.Ban(2400)
	srv.Add(hitID, turbobittest.File{Name: "a.bin", Size: 64})
	b, eng, ups, sv, clk := newFreeBackend(srv, Hitfile)

	b.Download("t1", "https://hitfile.net/"+hitID, nil, 1)
	awaitHandoff(t, eng)
	if d := clk.total(); d < 40*time.Minute || len(sv.asked()) != 1 {
		t.Errorf("slept %v with %d captchas, want the 40 minutes sat out and one captcha after", d, len(sv.asked()))
	}
	shown := false
	for _, u := range ups.list() {
		shown = shown || strings.Contains(u.Note, "Hitfile makes this address wait between free downloads")
	}
	if !shown {
		t.Error("the wait never showed on the task")
	}
}

func TestAWaitLongerThanTheFreeClientSitsOutFailsWithARetryAfterIt(t *testing.T) {
	srv := turbobittest.New(t)
	srv.Ban(5 * 3600)
	srv.Add(fileID, turbobittest.File{Name: "a.bin", Size: 64})
	b, _, ups, _, _ := newFreeBackend(srv, Turbobit)

	b.Download("t1", "https://turbobit.net/"+fileID+".html", nil, 1)
	if u := awaitSettled(t, ups); u.Reason != core.ReasonLimit || u.Retry != 5*time.Hour {
		t.Errorf("settled as %+v, want a limit retried after the five hours", u)
	}
}

func TestAFreeDownloadThatCannotGoAheadFailsWithItsCause(t *testing.T) {
	for _, c := range []struct {
		name   string
		file   *turbobittest.File
		answer string
		driver string
		want   core.Reason
	}{
		{name: "gone", want: core.ReasonGone},
		{name: "premium only", file: &turbobittest.File{Name: "a.bin", PremiumOnly: true}, want: core.ReasonAuth},
		{name: "wrong answer", file: &turbobittest.File{Name: "a.bin"}, answer: "nope", want: core.ReasonCaptcha},
		{name: "unknown captcha", file: &turbobittest.File{Name: "a.bin"}, driver: "altcha", want: core.ReasonUnknown},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv := turbobittest.New(t)
			if c.file != nil {
				srv.Add(fileID, *c.file)
			}
			if c.driver != "" {
				srv.Driver(c.driver)
			}
			b, eng, ups, sv, _ := newFreeBackend(srv, Turbobit)
			if c.answer != "" {
				sv.answer = c.answer
			}

			b.Download("t1", "https://turbobit.net/"+fileID+".html", nil, 1)
			if u := awaitSettled(t, ups); u.Reason != c.want {
				t.Errorf("settled as %+v, want %q", u, c.want)
			}
			if len(eng.handoffs()) > 0 {
				t.Error("a failed download reached the engine")
			}
		})
	}
}

func TestTheFreeClientClaimsEveryFileLinkOfItsSite(t *testing.T) {
	r := FreeResolver{Host: Hitfile}
	if !r.Match("https://htfl.net/"+hitID) || r.Match("https://turbobit.net/"+fileID+".html") {
		t.Error("the free client claims the wrong links")
	}
	if r.Info().ID != "hitfile-free" || r.Info().Prio != 42 {
		t.Errorf("info = %+v, want hitfile-free at 42, below the debrid services", r.Info())
	}
}
