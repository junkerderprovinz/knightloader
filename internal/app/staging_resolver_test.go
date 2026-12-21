package app

// The backend chosen while a link is collected has to be the one dispatch would
// choose. Registry.For walks the list the registry sorted at Register time by
// the static Info().Prio, while dispatch asks rankedChain, which re-ranks per
// URL and lifts a client on the user's login to its login row, past Direct's
// 40.
//
// The collected answer sticks: resolverForTaskLocked returns t.Resolver whenever
// the recorded backend is routable, and "direct" always is, since it has no
// account to be locked out of. A hoster link whose path ends in a filename is
// then sent as a plain anonymous GET and its row shows no mode, because
// modeForLocked answers ModeUnknown for "direct".

import (
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// loginClient is a hoster's own client that ranks low by its static number
// and downloads on the login stored for login, "" for none.
type loginClient struct {
	fakeResolver
	login string
}

func (c loginClient) LoginHost() string { return c.login }

func TestCollectingPicksTheBackendDispatchWouldPick(t *testing.T) {
	a := newQueueApp(t)
	const host = "staging-resolver-test.example"
	const url = "https://" + host + "/pack/File.rar"
	a.Registry.Register(loginClient{fakeResolver{id: "stagingclient", prio: 10, host: host}, host})

	// Both resolvers have to bid, or "the login wins" would be true because
	// nothing else claimed the link. Direct only claims a path that ends like
	// a filename, so a URL without one would pass either way.
	if !(resolver.Direct{}).Match(url) {
		t.Fatal("fixture broken: resolver.Direct does not claim a .rar path")
	}

	collecting := a.stagingResolverFor(url, "")
	if collecting == nil {
		t.Fatal("stagingResolverFor returned nil for a URL two resolvers claim")
	}

	a.mu.Lock()
	dispatching := a.resolverForTaskLocked(&core.Task{URL: url})
	a.mu.Unlock()
	if dispatching == nil {
		t.Fatal("resolverForTaskLocked returned nil for a URL two resolvers claim")
	}

	if collecting.Info().ID != dispatching.Info().ID {
		t.Fatalf(
			"collecting chose %q, dispatch would choose %q; a staged link keeps the collected answer "+
				"(resolverForTaskLocked returns t.Resolver whenever it is routable, and %q always is), "+
				"so the ranked chain never corrects it",
			collecting.Info().ID, dispatching.Info().ID, collecting.Info().ID,
		)
	}
	if collecting.Info().ID != "stagingclient" {
		t.Fatalf("both agreed on %q, want %q: the login lifts the client to its row over Direct's 40",
			collecting.Info().ID, "stagingclient")
	}
}

// The other half, which keeps the rule narrow: a client without a login earns
// no lift, so a plain file URL is still an ordinary GET.
func TestCollectingLeavesAHostWithoutALoginWithDirect(t *testing.T) {
	a := newQueueApp(t)
	const host = "staging-resolver-unknown.example"
	a.Registry.Register(loginClient{fakeResolver{id: "stagingclient", prio: 10, host: host}, ""})

	const url = "https://" + host + "/movie.mp4"
	got := a.stagingResolverFor(url, "")
	if got == nil || got.Info().ID != "direct" {
		id := "<nil>"
		if got != nil {
			id = got.Info().ID
		}
		t.Fatalf("stagingResolverFor = %q, want %q for a host without a login", id, "direct")
	}
}
