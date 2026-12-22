package app

import (
	"slices"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver/debrid"
	"github.com/junkerderprovinz/knightloader/internal/resolver/nexusmods"
	"github.com/junkerderprovinz/knightloader/internal/resolver/nexusmods/nmtest"
)

func TestANexusModsKeyTakesItsLinksAsAPremiumDownload(t *testing.T) {
	a := newCrawlApp(t, false)
	a.Registry.Register(debrid.Resolver{ServiceID: "alldebrid", Prio: 49, Hosts: map[string]bool{nexusmods.Site: true}})
	const link = "https://www.nexusmods.com/skyrimspecialedition/mods/266?tab=files&file_id=1000172397"

	if got := chainIDs(a, link); slices.Contains(got, nexusmods.ResolverID) {
		t.Errorf("chain without a key = %v, want no Nexus Mods client in it", got)
	}

	if err := a.SetHosterLogin(nexusmods.Site, "reader", nmtest.Key); err != nil {
		t.Fatal(err)
	}
	if !ownLogin(nexusmods.Site) {
		t.Error("the key has no own client to go to")
	}
	if got := chainIDs(a, link); len(got) < 2 || !slices.Equal(got[:2], []string{nexusmods.ResolverID, "alldebrid"}) {
		t.Errorf("chain = %v, want our own client on the key first, then the debrid service", got)
	}
	a.mu.Lock()
	mode := a.modeForLocked(&core.Task{URL: link}, nexusmods.ResolverID)
	a.mu.Unlock()
	if mode != core.ModePremium {
		t.Errorf("mode = %q, want premium", mode)
	}
}
