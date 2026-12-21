package app

import (
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver/pcloud"
)

func TestAPCloudLinkGoesToTheOwnClientUnderEveryDomain(t *testing.T) {
	a := newCrawlApp(t, false)

	for _, link := range []string{
		"https://u.pcloud.link/publink/show?code=XZR9gLXZWREwfp3svoRW1WNKY0H5bFxaufkk",
		"https://e.pcloud.link/publink/show?code=XZR9gLXZWREwfp3svoRW1WNKY0H5bFxaufkk",
		"https://my.pcloud.com/#page=publink&code=XZR9gLXZWREwfp3svoRW1WNKY0H5bFxaufkk",
	} {
		if got := chainIDs(a, link); len(got) == 0 || got[0] != pcloud.ResolverID {
			t.Errorf("chain for %s = %v, want our own client first", link, got)
		}
	}
	if got := hosterLink("http://my.pcloud.com/publink/show?code=XZR9gLXZWREwfp3svoRW1WNKY0H5bFxaufkk"); got != "https://u.pcloud.link/publink/show?code=XZR9gLXZWREwfp3svoRW1WNKY0H5bFxaufkk" {
		t.Errorf("the history keeps the link as %s", got)
	}
	if _, ok := a.backendFor(pcloud.ResolverID).(*hoster.Backend); !ok {
		t.Errorf("pCloud tasks go to %T", a.backendFor(pcloud.ResolverID))
	}
	if !a.HonoursCollisionPolicy(pcloud.ResolverID) {
		t.Error("the file the engine writes for pCloud skips the collision policy")
	}
	for _, host := range []string{"pcloud.com", "u.pcloud.link", "e.pcloud.link"} {
		if !a.claims.pageOnly(host) {
			t.Errorf("a plain GET would take links of %s", host)
		}
	}
}
