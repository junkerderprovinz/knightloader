package app

// Premium only. A free hoster client is the only way to premiumHost until a
// test gives it a login or an account.

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver/debrid"
	"github.com/junkerderprovinz/knightloader/internal/resolver/rapidgator"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

const premiumHost = "premium-only.example"

// The free client and the login stand in under Rapidgator's ids, which the
// download mode knows as free and premium.
const (
	premiumFreeID  = rapidgator.FreeResolverID
	premiumLoginID = rapidgator.ResolverID
)

// premiumApp is pinApp with a free hoster client for premiumHost beside the
// two debrid services, which claim only pinHost. mutate adjusts the settings
// before they are applied.
func premiumApp(t *testing.T, mutate func(*settings.Settings)) (*App, *pinBackend, map[string]*pinBackend) {
	t.Helper()
	a, bes := pinApp(t)
	free := &pinBackend{got: make(chan string, 4)}
	a.bmu.Lock()
	a.debrid[premiumFreeID] = free
	a.bmu.Unlock()
	a.Registry.Register(pinResolver{id: premiumFreeID, host: premiumHost, prio: 42})
	s := a.Settings.Get()
	mutate(&s)
	if _, err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	return a, free, bes
}

// addPremiumLogin gives premiumHost a confirmed login, ranked above the free
// client, and lets the held links know.
func addPremiumLogin(a *App) *pinBackend {
	login := &pinBackend{got: make(chan string, 4)}
	a.bmu.Lock()
	a.debrid[premiumLoginID] = login
	a.bmu.Unlock()
	a.Registry.Register(pinResolver{id: premiumLoginID, host: premiumHost, prio: 60})
	a.refreshPremiumHolds()
	return login
}

func premiumOnly(s *settings.Settings) { s.PremiumOnly = true }

// queueOnPremiumHost queues a link on premiumHost the way the collector
// leaves it: recorded on the free client, in free mode.
func queueOnPremiumHost(a *App, id, category, pin string) {
	a.mu.Lock()
	a.tasks[id] = &core.Task{
		ID: id, URL: "https://" + premiumHost + "/file/" + id, Name: id,
		Status: core.StatusQueued, Enabled: true, Resolver: premiumFreeID, Mode: core.ModeFree,
		Category: category, ResolverPin: pin,
	}
	a.queue = append(a.queue, id)
	a.mu.Unlock()
}

func taskState(a *App, id string) core.Task {
	a.mu.Lock()
	defer a.mu.Unlock()
	return *a.tasks[id]
}

func isActive(a *App, id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.active[id]
}

func wantHeldForPremium(t *testing.T, a *App, id string) {
	t.Helper()
	got := taskState(a, id)
	if got.Status != core.StatusQueued || got.Waiting != core.WaitingPremium {
		t.Errorf("status %q, waiting %q; want it queued and waiting %q", got.Status, got.Waiting, core.WaitingPremium)
	}
}

func TestPremiumOnlyHoldsALinkOnlyAFreeDownloadCouldFetch(t *testing.T) {
	a, free, _ := premiumApp(t, premiumOnly)
	queueOnPremiumHost(a, "f1", "", "")

	dispatchOnce(a)

	wantNothingHandled(t, free, "a link went out in free mode with premium only on")
	wantHeldForPremium(t, a, "f1")
	if got := taskState(a, "f1").Error; got != "" {
		t.Errorf("error = %q, want none: nothing has failed", got)
	}
}

// The control: without the switch the same link goes out in free mode.
func TestWithoutPremiumOnlyAFreeDownloadStarts(t *testing.T) {
	a, free, _ := premiumApp(t, func(*settings.Settings) {})
	queueOnPremiumHost(a, "f1", "", "")

	dispatchOnce(a)

	wantHandled(t, free, "f1")
}

// A confirmed login for the hoster is what the held link was waiting for.
func TestAHeldLinkStartsOnceItsHosterHasALogin(t *testing.T) {
	a, free, _ := premiumApp(t, premiumOnly)
	queueOnPremiumHost(a, "f1", "", "")
	dispatchOnce(a)
	wantNothingHandled(t, free, "a link went out in free mode with premium only on")

	login := addPremiumLogin(a)

	wantHandled(t, login, "f1")
	if got := taskState(a, "f1"); got.Mode != core.ModePremium || got.Waiting != core.WaitingNone {
		t.Errorf("mode %q, waiting %q; want it started in premium mode", got.Mode, got.Waiting)
	}
}

// unlockRecorder is a debrid service that carries premiumHost and reports
// each link it is asked to unlock instead of unlocking it.
type unlockRecorder struct{ got chan string }

func (unlockRecorder) ID() string    { return "alldebrid" }
func (unlockRecorder) Label() string { return "AllDebrid" }
func (unlockRecorder) Hosts(context.Context) (map[string]bool, error) {
	return map[string]bool{premiumHost: true}, nil
}
func (u unlockRecorder) Unlock(_ context.Context, link string) (debrid.Direct, error) {
	u.got <- link
	return debrid.Direct{}, errors.New("a test unlocks nothing")
}

// Saving a debrid key rewires the backends, and the rewired table has the way
// down the held link was waiting for.
func TestAHeldLinkGoesToADebridAccountSavedForItsHoster(t *testing.T) {
	a, _, _ := premiumApp(t, premiumOnly)
	queueOnPremiumHost(a, "f1", "", "")
	dispatchOnce(a)
	wantHeldForPremium(t, a, "f1")

	rec := unlockRecorder{got: make(chan string, 4)}
	orig := debridServices
	t.Cleanup(func() { debridServices = orig })
	debridServices = slices.Clone(orig)
	for i := range debridServices {
		if debridServices[i].id == "alldebrid" {
			debridServices[i].build = func(accounts.Credential) debrid.Service { return rec }
		}
	}
	// A key in the environment would wire accounts this test did not add.
	for _, svc := range accounts.Catalogue {
		if svc.Env != "" {
			t.Setenv(svc.Env, "")
		}
	}
	if err := a.SetAccountCredential("alldebrid", "", accounts.Credential{APIKey: "key"}); err != nil {
		t.Fatal(err)
	}

	select {
	case link := <-rec.got:
		if !strings.HasSuffix(link, "/file/f1") {
			t.Errorf("the new account was asked to unlock %q, want the held link", link)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the held link never went to the account saved for its hoster")
	}
}

// A link a debrid service declined falls to the free client, where premium
// only holds it. A debrid service added for the host afterwards has never had
// the link, so the cut above the free client does not keep it out, while the
// one that declined is not handed it again when the new one declines too.
func TestAHeldLinkThatFellToTheFreeClientGoesToADebridServiceAddedLater(t *testing.T) {
	a, free, bes := premiumApp(t, premiumOnly)
	a.Registry.Register(pinResolver{id: "alldebrid", host: premiumHost, prio: 90})
	queueOnPremiumHost(a, "f1", "", "")
	dispatchOnce(a)
	wantHandled(t, bes["alldebrid"], "f1")

	a.onUpdate("f1", core.Update{Status: core.StatusError, Err: "not my business", Unsupported: true})

	wantNothingHandled(t, free, "a link went out in free mode with premium only on")
	wantHeldForPremium(t, a, "f1")

	a.Registry.Register(pinResolver{id: "torbox", host: premiumHost, prio: 95})
	a.refreshPremiumHolds()

	wantHandled(t, bes["torbox"], "f1")

	a.onUpdate("f1", core.Update{Status: core.StatusError, Err: "not mine either", Unsupported: true})

	wantNothingHandled(t, free, "a link went out in free mode with premium only on")
	if got := taskState(a, "f1"); got.Resolver != premiumFreeID || got.Waiting != core.WaitingPremium {
		t.Errorf("resolver %q, waiting %q; want it back on the free client, held", got.Resolver, got.Waiting)
	}
}

// An account that is only benched for now is still a way down, and the row
// says so rather than asking for an account that is already there.
func TestABenchedAccountIsNotAMissingOne(t *testing.T) {
	a, free, bes := premiumApp(t, premiumOnly)
	a.Registry.Register(pinResolver{id: "alldebrid", host: premiumHost, prio: 90})
	// The service's host list names the host, which keeps the plain HTTP
	// fallback off it.
	a.claims.hosters.SetServices(map[string]bool{premiumHost: true})
	a.acctHealthTracker().ReportFailure("alldebrid", "", accounts.HealthInvalid, "test", 0)
	queueOnPremiumHost(a, "f1", "", "")

	dispatchOnce(a)

	wantNothingHandled(t, free, "a link went out in free mode while its account was benched")
	wantNothingHandled(t, bes["alldebrid"], "a benched account was used")
	if got := taskState(a, "f1").Waiting; got != core.WaitingAccount {
		t.Errorf("waiting = %q, want %q", got, core.WaitingAccount)
	}
}

func TestADrawerMayAllowFreeDownloadsWherePremiumOnlyIsOn(t *testing.T) {
	allow := false
	a, free, _ := premiumApp(t, func(s *settings.Settings) {
		s.PremiumOnly = true
		s.Categories = []settings.Category{{ID: "anything", PremiumOnly: &allow}}
	})
	queueOnPremiumHost(a, "f1", "anything", "")

	dispatchOnce(a)

	wantHandled(t, free, "f1")
}

func TestADrawerMayHoldFreeDownloadsWherePremiumOnlyIsOff(t *testing.T) {
	hold := true
	a, free, _ := premiumApp(t, func(s *settings.Settings) {
		s.Categories = []settings.Category{{ID: "paid", PremiumOnly: &hold}}
	})
	queueOnPremiumHost(a, "f1", "paid", "")

	dispatchOnce(a)

	wantNothingHandled(t, free, "a link in a drawer that holds free downloads went out in free mode")
	if got := taskState(a, "f1").Waiting; got != core.WaitingPremium {
		t.Errorf("waiting = %q, want %q", got, core.WaitingPremium)
	}
}

// A pin chooses the service, not the mode: pinned to the free client, the link
// still waits for a login instead of failing or going out free.
func TestAPinnedLinkWaitsForPremiumToo(t *testing.T) {
	a, free, _ := premiumApp(t, premiumOnly)
	queueOnPremiumHost(a, "f1", "", premiumFreeID)

	dispatchOnce(a)

	wantNothingHandled(t, free, "a pinned link went out in free mode with premium only on")
	wantHeldForPremium(t, a, "f1")
}

// Switched on while a free download is paused, premium only keeps it from
// going on in free mode.
func TestAPausedFreeDownloadWaitsOncePremiumOnlyIsOn(t *testing.T) {
	a, free, _ := premiumApp(t, func(*settings.Settings) {})
	queueOnPremiumHost(a, "f1", "", "")
	dispatchOnce(a)
	wantHandled(t, free, "f1")
	a.Pause("f1")
	s := a.Settings.Get()
	s.PremiumOnly = true
	if _, err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}

	a.Resume("f1")

	if isActive(a, "f1") {
		t.Error("a paused free download went on in free mode with premium only on")
	}
	wantHeldForPremium(t, a, "f1")
}

// The collector says what starting a link would do, and stops saying it once
// that has changed.
func TestTheCollectorMarksALinkPremiumOnlyWouldHold(t *testing.T) {
	a, _, _ := premiumApp(t, premiumOnly)

	staged := a.stage("https://"+premiumHost+"/file/c1", "", 0, intake{})
	if staged == nil {
		t.Fatal("the link was not collected")
	}
	if got := taskState(a, staged.ID); got.Status != core.StatusCollected || got.Waiting != core.WaitingPremium {
		t.Fatalf("status %q, waiting %q; want it collected and marked %q", got.Status, got.Waiting, core.WaitingPremium)
	}

	addPremiumLogin(a)

	waitFor(t, "the mark going once the hoster has a login", func() bool {
		return taskState(a, staged.ID).Waiting == core.WaitingNone
	})
}

// Switching premium only off takes the mark off the collected links it put
// there, although no link needs its chain walked any more.
func TestSwitchingPremiumOnlyOffClearsTheCollectorsMarks(t *testing.T) {
	a, _, _ := premiumApp(t, premiumOnly)
	staged := a.stage("https://"+premiumHost+"/file/c1", "", 0, intake{})
	if staged == nil {
		t.Fatal("the link was not collected")
	}

	s := a.Settings.Get()
	s.PremiumOnly = false
	if _, err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}

	if got := taskState(a, staged.ID).Waiting; got != core.WaitingNone {
		t.Errorf("waiting = %q with premium only off, want the mark gone", got)
	}
}
