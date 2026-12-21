package app

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

// nativeClient is a client of KnightLoader's own for native.example, which
// answers what is behind its links from a fixed table.
type nativeClient struct {
	infos map[string]resolver.LinkInfo

	mu    sync.Mutex
	asked []string
}

func (*nativeClient) Info() resolver.Info { return resolver.Info{ID: "nativetest", Prio: 42} }

func (*nativeClient) Match(raw string) bool { return strings.Contains(raw, "native.example") }

func (*nativeClient) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	return resolver.Result{DirectURL: req.URL, Name: req.URL}, nil
}

func (*nativeClient) Domains() []string { return []string{"native.example"} }

func (c *nativeClient) Inspect(_ context.Context, urls []string) []resolver.LinkInfo {
	c.mu.Lock()
	c.asked = append(c.asked, urls...)
	c.mu.Unlock()
	out := make([]resolver.LinkInfo, len(urls))
	for i, u := range urls {
		out[i] = c.infos[u]
	}
	return out
}

// checkingService is a debrid service that takes native.example and
// batch.example links and checks them from a fixed table.
type checkingService struct {
	verdicts map[string]core.Availability

	mu    sync.Mutex
	asked []string
}

func (*checkingService) Info() resolver.Info { return resolver.Info{ID: "servicetest", Prio: 45} }

func (*checkingService) Match(raw string) bool {
	return strings.Contains(raw, "native.example") || strings.Contains(raw, "batch.example")
}

func (*checkingService) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	return resolver.Result{DirectURL: req.URL, Name: req.URL}, nil
}

func (s *checkingService) Check(_ context.Context, urls []string) ([]core.Availability, error) {
	s.mu.Lock()
	s.asked = append(s.asked, urls...)
	s.mu.Unlock()
	out := make([]core.Availability, len(urls))
	for i, u := range urls {
		out[i] = s.verdicts[u]
	}
	return out, nil
}

func collectedHosterLink(t *testing.T, a *App, url string, mode core.DownloadMode) string {
	t.Helper()
	return putTask(t, a, core.Task{URL: url, Name: url, Status: core.StatusCollected, Enabled: true, Mode: mode}).ID
}

// A link a debrid service would fetch is still checked by the hoster's own
// client, which asks the hoster itself and spends no service quota.
func TestTheOwnClientChecksALinkADebridServiceWouldFetch(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const link = "https://native.example/f/gone"
	native := &nativeClient{infos: map[string]resolver.LinkInfo{link: {Availability: core.AvailOffline}}}
	svc := &checkingService{verdicts: map[string]core.Availability{link: core.AvailOnline}}
	a.Registry.Register(native)
	a.Registry.Register(svc)
	id := collectedHosterLink(t, a, link, core.ModePremium)

	a.RecheckTasks([]string{id})

	if live := snapshot(t, a, id); live.Resolver != "servicetest" || live.Online != core.AvailOffline {
		t.Errorf("routed to %q and read %q, want the service's link read offline as its own client says", live.Resolver, live.Online)
	}
	if len(svc.asked) != 0 {
		t.Errorf("the service was asked about %v as well", svc.asked)
	}
}

// With no own client for the hoster, the debrid service that takes the link
// says whether it is there.
func TestADebridServiceChecksALinkNoOwnClientTakes(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const link = "https://batch.example/file/abc"
	svc := &checkingService{verdicts: map[string]core.Availability{link: core.AvailOffline}}
	a.Registry.Register(svc)
	id := collectedHosterLink(t, a, link, core.ModePremium)

	a.RecheckTasks([]string{id})

	live := snapshot(t, a, id)
	if live.Resolver != "servicetest" {
		t.Fatalf("routed to %q, want servicetest", live.Resolver)
	}
	if live.Online != core.AvailOffline || !strings.Contains(live.Error, "servicetest") {
		t.Errorf("read %q (%q), want offline on the service's word", live.Online, live.Error)
	}
	if !slices.Equal(svc.asked, []string{link}) {
		t.Errorf("the service was asked about %v, want the link", svc.asked)
	}
}

// With neither the hoster's own client nor a debrid service to ask, a link
// reads neither online nor offline.
func TestALinkNobodyCanCheckReadsUncheckable(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	id := collectedHosterLink(t, a, "https://unknown-hoster.example/file/abc", core.ModeFree)

	a.RecheckTasks([]string{id})

	if live := snapshot(t, a, id); live.Online != core.AvailUncheckable {
		t.Errorf("read %q, want uncheckable", live.Online)
	}
}
