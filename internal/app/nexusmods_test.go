package app

import (
	"slices"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver/debrid"
	"github.com/junkerderprovinz/knightloader/internal/resolver/jd"
	"github.com/junkerderprovinz/knightloader/internal/resolver/nexusmods"
	"github.com/junkerderprovinz/knightloader/internal/resolver/nexusmods/nmtest"
)

func TestANexusModsKeyTakesItsLinksAsAPremiumDownloadThatStaysWithKnightLoader(t *testing.T) {
	a := newCrawlApp(t, false)
	a.Registry.Register(jd.Resolver{})
	a.Registry.Register(debrid.Resolver{ServiceID: "alldebrid", Prio: 49, Hosts: map[string]bool{nexusmods.Site: true}})
	jd.SetKnownHosts([]string{nexusmods.Site})
	t.Cleanup(func() { jd.SetKnownHosts(nil) })
	const link = "https://www.nexusmods.com/skyrimspecialedition/mods/266?tab=files&file_id=1000172397"

	if got := chainIDs(a, link); slices.Contains(got, nexusmods.ResolverID) {
		t.Errorf("chain without a key = %v, want no Nexus Mods client in it", got)
	}

	if err := a.SetHosterLogin(nexusmods.Site, "reader", nmtest.Key); err != nil {
		t.Fatal(err)
	}
	if !ownLogin(nexusmods.Site) || jd.HostActive(nexusmods.Site) {
		t.Error("the key would go to JDownloader")
	}
	if got := chainIDs(a, link); !slices.Equal(got[:3], []string{nexusmods.ResolverID, "alldebrid", "jd"}) {
		t.Errorf("chain = %v, want our own client on the key first, then the debrid service, then JD", got)
	}
	a.mu.Lock()
	mode := a.modeForLocked(&core.Task{URL: link}, nexusmods.ResolverID)
	a.mu.Unlock()
	if mode != core.ModePremium {
		t.Errorf("mode = %q, want premium", mode)
	}
}
