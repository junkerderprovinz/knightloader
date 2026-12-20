package app

import (
	"slices"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/browsercheck"
	"github.com/junkerderprovinz/knightloader/internal/hostalias"
	"github.com/junkerderprovinz/knightloader/internal/resolver/kvs"
	"github.com/junkerderprovinz/knightloader/internal/resolver/moddb"
	"github.com/junkerderprovinz/knightloader/internal/resolver/yetishare"
)

func TestEverySiteBehindABrowserCheckMayShowInTheHostersWindow(t *testing.T) {
	var hosts []string
	for _, s := range xfsSites {
		if s.Browser {
			hosts = append(hosts, hostalias.Names(s.Host)...)
		}
	}
	for _, s := range yetishare.Sites {
		if s.Browser {
			hosts = append(hosts, hostalias.Names(s.Host)...)
		}
	}
	for _, s := range kvs.Sites {
		if s.Browser {
			hosts = append(hosts, s.Domains...)
		}
	}
	hosts = append(hosts, moddb.Host)
	hosts = append(hosts, "buzzheavier.com", "bzzhr.co", "bzzhr.to", "fuckingfast.co")
	domains := browserCheckDomains()
	for _, h := range hosts {
		if !slices.Contains(domains, h) {
			t.Errorf("%s is missing from the hosters' window", h)
		}
	}
	if slices.Contains(domains, "pixeldrain.com") {
		t.Error("a hoster without a browser check may show in the window")
	}
}

func TestTheHosterClientsGoThroughTheBrowserCheck(t *testing.T) {
	a := newCrawlApp(t, false)
	if _, ok := a.hosterHTTP().Transport.(*browsercheck.Transport); !ok {
		t.Error("a hoster client goes past the browser check")
	}
	if a.hosterHTTP().Transport != a.hosterHTTP().Transport {
		t.Error("two hoster clients drive the window each on their own")
	}
}

func TestAModDBFileLinkGoesToItsOwnClient(t *testing.T) {
	a := newCrawlApp(t, false)
	if got := chainIDs(a, "https://www.moddb.com/mods/brutal-doom/downloads/brutal-doom-v21-beta"); !slices.Contains(got, moddb.ResolverID) {
		t.Errorf("chain = %v, want ModDB's client in it", got)
	}
	if !a.claims.pageOnly("www.moddb.com") {
		t.Error("a plain GET would save ModDB's file page")
	}
}
