package app

import (
	"context"
	"net/url"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/captcha"
	"github.com/junkerderprovinz/knightloader/internal/confirm"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver/ddownload"
	"github.com/junkerderprovinz/knightloader/internal/resolver/ddownload/ddltest"
	"github.com/junkerderprovinz/knightloader/internal/resolver/nitroflare"
	"github.com/junkerderprovinz/knightloader/internal/resolver/nitroflare/nftest"
	"github.com/junkerderprovinz/knightloader/internal/resolver/rapidgator"
	"github.com/junkerderprovinz/knightloader/internal/resolver/rapidgator/rgtest"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

func setPremiumOnly(t *testing.T, a *App, on bool) {
	t.Helper()
	s := a.Settings.Get()
	s.PremiumOnly = on
	if _, err := a.ApplySettings(s); err != nil {
		t.Error(err)
	}
}

func startLink(t *testing.T, a *App, link string) string {
	t.Helper()
	created := a.AddLinks([]string{link}, "")
	if len(created) != 1 {
		t.Fatalf("staged %+v, want one row", created)
	}
	a.ConfirmTasks([]string{created[0].ID}, confirm.Config{}, confirm.TriggerManual)
	return created[0].ID
}

func waitHeldForPremium(t *testing.T, a *App, id string) {
	t.Helper()
	waitFor(t, "the link being held for premium", func() bool {
		got := taskState(a, id)
		return got.Status == core.StatusQueued && got.Waiting == core.WaitingPremium && !isActive(a, id)
	})
}

// handRapidgator points the app's Rapidgator clients at srv and hands their
// links to got.
func handRapidgator(a *App, srv *rgtest.Server, got handedLinks) *rapidgator.Backend {
	b := rapidgator.NewBackend(rapidgator.NewClient(srv.URL, srv.Client()), got, a.onUpdate)
	b.Checked = a.refreshPremiumHolds
	fb := rapidgator.NewFreeBackend(rapidgator.NewClient(srv.URL, srv.Client()), got, a.onUpdate)
	useOwnHoster(a, &ownHoster{id: rapidgator.ResolverID, site: rapidgator.Site, normalize: rapidgator.Normalize,
		be: b, res: rapidgator.Resolver{Backend: b},
		free:    a.newOwnFree(rapidgator.FreeResolverID, rapidgator.Site, rapidgator.FreeResolver{}, fb.Free, fb),
		folders: rapidgator.Folders{Client: rapidgator.NewClient(srv.URL, srv.Client())}})
	return b
}

func TestALinkHeldForUsedUpTrafficStartsByItselfOnceTheTrafficIsBack(t *testing.T) {
	recheck := volumeRecheck
	volumeRecheck = 50 * time.Millisecond
	t.Cleanup(func() { volumeRecheck = recheck })
	srv := rgtest.New(t)
	account := rgtest.Account{Email: "john@example.com", Password: "hunter2", Premium: true, TrafficTotal: 1 << 40}
	srv.AddAccount(account)
	link := srv.Add(rgFile, rgtest.File{Name: "Isle of Dogs.mkv", Body: make([]byte, 1024)})
	a := newCrawlApp(t, false)
	setPremiumOnly(t, a, true)
	got := make(handedLinks, 1)
	b := handRapidgator(a, srv, got)
	if err := a.SetHosterLogin("rapidgator.net", account.Email, account.Password); err != nil {
		t.Fatal(err)
	}

	id := startLink(t, a, link)
	const looks = 8
	for n := 1; ; n++ {
		waitFor(t, "a look at the traffic", func() bool { return taskState(a, id).Retries == n })
		if n == looks {
			break
		}
		b.Bench(10 * time.Millisecond)
	}

	account.TrafficLeft = 1 << 40
	srv.AddAccount(account)
	srv.Expire()
	b.Bench(10 * time.Millisecond)

	select {
	case <-got:
	case <-time.After(10 * time.Second):
		t.Fatalf("the link never started, it is %s and waits for %q", taskState(a, id).Status, taskState(a, id).Waiting)
	}
	if asked := a.CaptchaChallenges(); len(asked) != 0 {
		t.Errorf("captchas %+v, want none", asked)
	}
}

// Nitroflare has no free client to fall back on.
func TestLinksOfAHosterWithoutFreeDownloadsWaitForTheTrafficOfItsLogin(t *testing.T) {
	recheck := volumeRecheck
	volumeRecheck = 50 * time.Millisecond
	t.Cleanup(func() { volumeRecheck = recheck })
	srv := nftest.New(t)
	account := nftest.Account{Email: "john@example.com", Password: "hunter2", TrafficMax: 100 << 30, Expires: time.Now().AddDate(0, 1, 0)}
	srv.AddAccount(account)
	link := srv.Add(nfFile, nftest.File{Name: "Isle of Dogs.mkv", Body: make([]byte, 1024)})
	a := newCrawlApp(t, false)
	got := make(handedLinks, 1)
	b := nitroflare.NewBackend(nitroflare.NewClient(srv.URL, srv.Client()), got, a.onUpdate)
	b.Checked = a.refreshPremiumHolds
	useOwnHoster(a, &ownHoster{id: nitroflare.ResolverID, site: nitroflare.Site, normalize: nitroflare.Normalize,
		be: b, res: nitroflare.Resolver{Backend: b}})
	if err := a.SetHosterLogin("nitroflare.com", account.Email, account.Password); err != nil {
		t.Fatal(err)
	}

	id := startLink(t, a, link)
	waitFor(t, "the link waiting for traffic", func() bool {
		got := taskState(a, id)
		return got.Status == core.StatusQueued && got.Waiting == core.WaitingQuota
	})

	account.TrafficLeft = 80 << 30
	srv.AddAccount(account)
	b.Bench(10 * time.Millisecond)

	select {
	case <-got:
	case <-time.After(10 * time.Second):
		t.Fatalf("the link never started, it is %s and waits for %q", taskState(a, id).Status, taskState(a, id).Waiting)
	}
}

// A free download at ddownload, whose page asks for a Turnstile.
func freeDdownload(t *testing.T) (*App, *ddltest.Server, string) {
	t.Helper()
	srv := ddltest.New(t)
	link := srv.Add("k3m9x2p7q1ab", ddltest.File{Name: "Isle of Dogs.mkv", Body: make([]byte, 4096)})
	return newCrawlApp(t, false), srv, link
}

func TestSwitchingFreeDownloadsOffTakesTheCaptchasThatWaitWithIt(t *testing.T) {
	a, srv, link := freeDdownload(t)
	b := useDdownload(a, srv)
	b.Sleep = func(ctx context.Context, _ time.Duration) error { return ctx.Err() }
	id := startLink(t, a, link)
	askedFor(t, a, ddownload.Site.Host)

	setPremiumOnly(t, a, true)

	waitHeldForPremium(t, a, id)
	waitFor(t, "the captcha leaving the prompts", func() bool { return len(a.CaptchaChallenges()) == 0 })

	setPremiumOnly(t, a, false)
	askedFor(t, a, ddownload.Site.Host)
}

func TestAFreeDownloadUnderWayAsksNoCaptchaOnceFreeDownloadsAreOff(t *testing.T) {
	a, srv, link := freeDdownload(t)
	// Longer than an answer keeps, so the wait comes before the captcha.
	srv.Countdown(200)
	b := useDdownload(a, srv)
	waiting, off := make(chan struct{}), make(chan struct{})
	begun := sync.OnceFunc(func() { close(waiting) })
	b.Sleep = func(ctx context.Context, _ time.Duration) error {
		begun()
		<-off
		return ctx.Err()
	}
	asked := make(chan captcha.Challenge, 8)
	solver := &fakeSolver{text: ddltest.Token, seen: asked}
	useSolvers(a, paid(solver))
	id := startLink(t, a, link)
	<-waiting

	setPremiumOnly(t, a, true)
	close(off)

	waitHeldForPremium(t, a, id)
	if n := solver.calls.Load(); n != 0 {
		t.Errorf("%d captchas were asked with free downloads off", n)
	}
	if got := srv.Posts(); slices.ContainsFunc(got, func(v url.Values) bool { return len(v["cf-turnstile-response"]) > 0 }) {
		t.Errorf("the form went in with a captcha: %v", got)
	}
}

// spentDdownload is an app with a ddownload login whose traffic is used up.
func spentDdownload(t *testing.T) *App {
	t.Helper()
	srv := ddltest.New(t)
	srv.AddAccount("fox", ddltest.Account{Password: "badger", Premium: true, Until: time.Now().AddDate(0, 1, 0)})
	a := newCrawlApp(t, false)
	b := useDdownload(a, srv)
	if err := a.SetHosterLogin("ddownload.com", "fox", "badger"); err != nil {
		t.Fatal(err)
	}
	answerTurnstile(t, a, srv.URL+"/login")
	waitFor(t, "the login being read as premium without traffic", func() bool {
		st, _ := b.LoginStatus()
		return st.Premium && !b.Premium()
	})
	return a
}

func TestADownloadWhoseLoginRanOutOfTrafficLooksAgainInAnHourOrGoesOnForFree(t *testing.T) {
	for _, tc := range []struct {
		name        string
		premiumOnly bool
		from, to    time.Duration
	}{
		{"free downloads off", true, 50 * time.Minute, volumeRecheck},
		{"free downloads on", false, 0, 5 * time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := spentDdownload(t)
			setPremiumOnly(t, a, tc.premiumOnly)
			runningOn(a, "d1", "ddownload.com", ddownload.Site.ID)
			a.mu.Lock()
			a.tasks["d1"].URL = "https://ddownload.com/k3m9x2p7q1ab"
			a.tasks["d1"].Mode = core.ModePremium
			a.mu.Unlock()

			a.onUpdate("d1", core.Update{Status: core.StatusError, Err: "ddownload: " + xfs.ErrTraffic.Error(), Reason: core.ReasonLimit})

			got := liveTask(a, "d1")
			if got.ErrorCode != core.CodeQuotaUsed || got.GaveUp {
				t.Errorf("failed with %q, gave up %v; want %q and another try", got.ErrorCode, got.GaveUp, core.CodeQuotaUsed)
			}
			if in := time.Until(got.NextTry); in < tc.from || in > tc.to {
				t.Errorf("next try in %s, want between %s and %s", in, tc.from, tc.to)
			}
		})
	}
}

func TestAFreeDownloadThatOnlyTheSpentLoginCouldFetchWaitsForItsTraffic(t *testing.T) {
	for reason, sentence := range map[core.Reason]string{
		core.ReasonCaptcha: "ddownload: " + xfs.ErrNoAnswer.Error(),
		core.ReasonAuth:    "ddownload: " + xfs.ErrPremiumOnly.Error(),
	} {
		t.Run(string(reason), func(t *testing.T) {
			a := spentDdownload(t)
			runningOn(a, "d1", "ddownload.com", ddownload.Site.ID)

			a.onUpdate("d1", core.Update{Status: core.StatusError, Err: sentence, Reason: reason})

			got := liveTask(a, "d1")
			if got.ErrorCode != core.CodeQuotaUsed || got.GaveUp || got.NextTry.IsZero() {
				t.Errorf("failed with %q, gave up %v, next try %v; want it waiting for the traffic", got.ErrorCode, got.GaveUp, got.NextTry)
			}
		})
	}
}
