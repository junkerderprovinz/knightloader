package app

import (
	"slices"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver/jd"
	"github.com/junkerderprovinz/knightloader/internal/resolver/transferit"
)

func TestATransferItLinkGoesToTheOwnClientAheadOfJD(t *testing.T) {
	a := newCrawlApp(t, false)
	a.Registry.Register(jd.Resolver{})
	jd.SetKnownHosts([]string{transferit.Site})
	t.Cleanup(func() { jd.SetKnownHosts(nil) })

	const link = "https://transfer.it/t/5rX4PK41WDoB"
	if got := chainIDs(a, link); !slices.Equal(got[:2], []string{transferit.ResolverID, "jd"}) {
		t.Errorf("chain = %v, want our own client, then JD", got)
	}
	if got := hosterLink("http://www.transfer.it/t/5rX4PK41WDoB/"); got != link {
		t.Errorf("the history keeps the link as %s", got)
	}
	if _, ok := a.backendFor(transferit.ResolverID).(*hoster.Backend); !ok {
		t.Errorf("transfer.it tasks go to %T", a.backendFor(transferit.ResolverID))
	}
	if !a.HonoursCollisionPolicy(transferit.ResolverID) {
		t.Error("the file the engine writes for transfer.it skips the collision policy")
	}
	if !a.claims.pageOnly(transferit.Site) {
		t.Error("a plain GET would take transfer.it links")
	}
}
