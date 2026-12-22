package app

import (
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver/transferit"
)

func TestATransferItLinkGoesToTheOwnClient(t *testing.T) {
	a := newCrawlApp(t, false)

	const link = "https://transfer.it/t/5rX4PK41WDoB"
	if got := chainIDs(a, link); len(got) == 0 || got[0] != transferit.ResolverID {
		t.Errorf("chain = %v, want our own client first", got)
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
