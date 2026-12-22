package app

// A spent download volume comes back by itself, daily for Debrid-Link's
// per-hoster traffic. A link that met it waits for it, however often it meets
// it again.

import (
	"slices"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver/rapidgator"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

const rapidgatorSpent = "debridlink: debrid-link /downloader/add: the daily traffic limit for this hoster is used up"

// rapidgatorApp routes rapidgator.net through Debrid-Link, with the retry
// settings left at their defaults.
func rapidgatorApp(t *testing.T) (*App, chan string) {
	t.Helper()
	a := newQueueApp(t)
	s := settings.Defaults()
	s.MaxConcurrent, s.MaxPerHost = 4, 4
	s.DownloadDir = t.TempDir()
	s.Crawl = false
	s.DiskReserve, s.DiskLowSpace, s.DiskCriticalSpace = 0, 0, 0
	if _, err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	events := make(chan string, 32)
	a.bmu.Lock()
	a.debrid["debridlink"] = &routeSpy{name: "debridlink", events: events}
	a.bmu.Unlock()
	isolateResolvers(a, sitesResolver{id: "debridlink", prio: 50, sites: []string{"rapidgator.net"}})
	return a, events
}

// awaitEvents waits until every wanted backend call has come, in any order.
func awaitEvents(t *testing.T, events chan string, within time.Duration, want ...string) {
	t.Helper()
	missing := map[string]bool{}
	for _, w := range want {
		missing[w] = true
	}
	deadline := time.After(within)
	for len(missing) > 0 {
		select {
		case e := <-events:
			delete(missing, e)
		case <-deadline:
			t.Fatalf("backend calls %v never came", missing)
		}
	}
}

// runAgain puts a settled task back on its backend, as its retry would.
func runAgain(a *App, id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tasks[id].Status = core.StatusRunning
	a.active[id] = true
	a.started[id] = true
}

func TestALinkThatMetASpentHosterVolumeGoesBackToTheServiceOnceItIsBack(t *testing.T) {
	a, events := rapidgatorApp(t)
	withRapidgatorFree(a, events)
	old := volumeRecheck
	volumeRecheck = 300 * time.Millisecond
	t.Cleanup(func() { volumeRecheck = old })

	queueForSite(a, "r1", "rapidgator.net", "")
	dispatchNow(a)
	awaitEvents(t, events, 2*time.Second, "debridlink download r1")

	// More rounds than the default retry count, since the volume can still be
	// spent when it is looked at again.
	for round := 1; round <= 5; round++ {
		a.onUpdate("r1", core.Update{Status: core.StatusError, Err: rapidgatorSpent})
		awaitEvents(t, events, 2*time.Second, "debridlink remove r1", "rapidgator-free download r1")

		a.onUpdate("r1", core.Update{Status: core.StatusError, Err: "nobody answered the captcha", Reason: core.ReasonCaptcha})
		got := liveTask(a, "r1")
		if got.ErrorCode != core.CodeQuotaUsed || got.GaveUp || got.NextTry.IsZero() {
			t.Fatalf("round %d: code %q, gave up %v, next try %v; want a wait for the volume",
				round, got.ErrorCode, got.GaveUp, got.NextTry)
		}
		if wait := time.Until(got.NextTry); wait > volumeRecheck+time.Second {
			t.Fatalf("round %d: the retry waits %s, want it once the volume is looked at again", round, wait)
		}

		awaitEvents(t, events, 3*time.Second, "rapidgator-free remove r1", "debridlink download r1")
	}
}

// withRapidgatorFree puts KnightLoader's own free Rapidgator client behind
// Debrid-Link, where it ranks.
func withRapidgatorFree(a *App, events chan string) {
	isolateResolvers(a,
		sitesResolver{id: "debridlink", prio: 50, sites: []string{"rapidgator.net"}},
		sitesResolver{id: rapidgator.FreeResolverID, prio: 42, sites: []string{"rapidgator.net"}},
	)
	own := slices.Clone(a.ownHosters(engineHandoff{a.Engine, a}))
	for i, h := range own {
		if h.id == rapidgator.ResolverID {
			free := *h
			free.free = &ownFree{id: rapidgator.FreeResolverID, be: &routeSpy{name: rapidgator.FreeResolverID, events: events}}
			own[i] = &free
		}
	}
	a.bmu.Lock()
	a.own = own
	a.bmu.Unlock()
}

func TestACaptchaOnTheOwnFreeClientBehindASpentHosterVolumeWaitsForTheService(t *testing.T) {
	a, events := rapidgatorApp(t)
	withRapidgatorFree(a, events)
	old := volumeRecheck
	volumeRecheck = 300 * time.Millisecond
	t.Cleanup(func() { volumeRecheck = old })

	queueForSite(a, "r1", "rapidgator.net", "")
	dispatchNow(a)
	awaitEvents(t, events, 2*time.Second, "debridlink download r1")

	a.onUpdate("r1", core.Update{Status: core.StatusError, Err: rapidgatorSpent})
	awaitEvents(t, events, 2*time.Second, "debridlink remove r1", "rapidgator-free download r1")

	a.onUpdate("r1", core.Update{Status: core.StatusError, Err: "nobody answered the captcha", Reason: core.ReasonCaptcha})
	got := liveTask(a, "r1")
	if got.ErrorCode != core.CodeQuotaUsed || got.GaveUp || got.NextTry.IsZero() {
		t.Fatalf("code %q, gave up %v, next try %v; want a wait for Debrid-Link's volume", got.ErrorCode, got.GaveUp, got.NextTry)
	}
	if got.ErrorParams["service"] != "Debrid-Link" || got.ErrorParams["host"] != "rapidgator.net" || got.Note != "" {
		t.Fatalf("params %v, note %q; want Debrid-Link's spent volume for rapidgator.net and no captcha note", got.ErrorParams, got.Note)
	}

	awaitEvents(t, events, 3*time.Second, "rapidgator-free remove r1", "debridlink download r1")
}

func TestATaskPinnedToASpentHosterVolumeKeepsWaitingForIt(t *testing.T) {
	a, events := rapidgatorApp(t)
	queueForSite(a, "p1", "rapidgator.net", "debridlink")
	dispatchNow(a)
	awaitEvents(t, events, 2*time.Second, "debridlink download p1")

	for round := 1; round <= 5; round++ {
		a.onUpdate("p1", core.Update{Status: core.StatusError, Err: rapidgatorSpent})
		got := liveTask(a, "p1")
		if got.ErrorCode != core.CodeQuotaUsed || got.GaveUp || got.NextTry.IsZero() {
			t.Fatalf("round %d: code %q, gave up %v, next try %v; want a wait for the volume",
				round, got.ErrorCode, got.GaveUp, got.NextTry)
		}
		runAgain(a, "p1")
	}
}

// debridlinkServerDown is how a download from one of Debrid-Link's servers
// fails while their certificate has run out: the service is down for a while,
// its volume is not spent.
const debridlinkServerDown = `Get "https://dl119-4.debrid.link/dl/abc/file.part02.rar": tls: failed to verify certificate: x509: certificate has expired or is not yet valid`

func TestALinkWaitsOutADebridOutageRatherThanAskingForACaptcha(t *testing.T) {
	a, events := rapidgatorApp(t)
	withRapidgatorFree(a, events)

	queueForSite(a, "r1", "rapidgator.net", "")
	dispatchNow(a)
	awaitEvents(t, events, 2*time.Second, "debridlink download r1")

	a.onUpdate("r1", core.Update{Status: core.StatusError, Err: debridlinkServerDown})
	awaitEvents(t, events, 2*time.Second, "debridlink remove r1")
	dispatchNow(a)
	select {
	case e := <-events:
		t.Fatalf("%s while Debrid-Link is only down; want the link held for it", e)
	case <-time.After(300 * time.Millisecond):
	}
	if got := liveTask(a, "r1"); got.Status != core.StatusQueued {
		t.Fatalf("status %q; want the link queued until Debrid-Link is back", got.Status)
	}

	a.acctHealthTracker().ReportSuccess("debridlink", "")
	dispatchNow(a)
	awaitEvents(t, events, 2*time.Second, "debridlink download r1")
}
