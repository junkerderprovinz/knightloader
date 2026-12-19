package app

import (
	"slices"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver/fourshared"
	"github.com/junkerderprovinz/knightloader/internal/resolver/jd"
)

func TestA4sharedLinkGoesToTheOwnClientAheadOfJDUnderEveryDomain(t *testing.T) {
	a := newCrawlApp(t, false)
	a.Registry.Register(jd.Resolver{})
	jd.SetKnownHosts([]string{fourshared.Site})
	t.Cleanup(func() { jd.SetKnownHosts(nil) })

	for _, link := range []string{
		"https://www.4shared.com/file/A9rxrrTt",
		"http://www.4shared.com/audio/A9rxrrTt/01Chahargah-Mastiye_Asheghan-T.htm",
		"https://www.4s.io/get/A9rxrrTt/x.htm",
	} {
		if got := chainIDs(a, link); !slices.Equal(got[:2], []string{fourshared.ResolverID, "jd"}) {
			t.Errorf("chain for %s = %v, want our own client, then JD", link, got)
		}
	}
	if got := chainIDs(a, "http://www.4shared.com/file/109571739/5be926a4/x.html"); slices.Contains(got, fourshared.ResolverID) {
		t.Errorf("an old numeric link went to our own client: %v", got)
	}
	if got := hosterLink("http://www.4shared.com/audio/A9rxrrTt/x.htm"); got != "https://www.4shared.com/file/A9rxrrTt" {
		t.Errorf("the history keeps the link as %s", got)
	}
	if _, ok := a.backendFor(fourshared.ResolverID).(*hoster.Backend); !ok {
		t.Errorf("4shared tasks go to %T", a.backendFor(fourshared.ResolverID))
	}
	for _, host := range []string{"www.4shared.com", "4s.io", "4shared-china.com"} {
		if !a.claims.pageOnly(host) {
			t.Errorf("a plain GET would take links of %s", host)
		}
	}
}
