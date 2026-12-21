package app

import (
	"slices"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/filehost"
	"github.com/junkerderprovinz/knightloader/internal/hosterauth"
	"github.com/junkerderprovinz/knightloader/internal/resolver/debrid"
	"github.com/junkerderprovinz/knightloader/internal/resolver/webshare"
	"github.com/junkerderprovinz/knightloader/internal/resolver/webshare/wstest"
	"github.com/junkerderprovinz/knightloader/internal/resolver/yandexdisk"
	"github.com/junkerderprovinz/knightloader/internal/resolver/yandexdisk/ydtest"
)

func TestAWebshareLinkGoesToTheFreeClientUntilAVIPLoginTakesIt(t *testing.T) {
	a := newCrawlApp(t, false)
	a.Registry.Register(debrid.Resolver{ServiceID: "alldebrid", Prio: 49, Hosts: map[string]bool{"webshare.cz": true}})
	srv := wstest.New(t)
	srv.SetAccount(wstest.Account{User: "john", VIPDays: 30})
	b := webshare.NewBackend(webshare.NewClient(srv.URL, srv.Client()), engineHandoff{a.Engine, a}, a.onUpdate)
	b.Checked = a.refreshPremiumHolds
	fb := webshare.NewFreeBackend(webshare.NewClient(srv.URL, srv.Client()), engineHandoff{a.Engine, a}, a.onUpdate)
	useOwnHoster(a, &ownHoster{id: webshare.ResolverID, site: webshare.Site, normalize: webshare.Normalize, be: b, res: webshare.Resolver{Backend: b},
		free: a.newOwnFree(webshare.FreeResolverID, webshare.Site, webshare.FreeResolver{}, fb.Free, fb)})
	link := srv.Add("k81dc2FO5u", wstest.File{Name: "holiday.mkv", Body: make([]byte, 300<<10)})

	if got := chainIDs(a, link); len(got) < 2 || !slices.Equal(got[:2], []string{"alldebrid", webshare.FreeResolverID}) {
		t.Errorf("chain without a login = %v, want the debrid service, then the free client", got)
	}
	created := a.AddLinks([]string{link}, "")
	if len(created) != 1 {
		t.Fatalf("staged %d rows, want one", len(created))
	}
	waitFor(t, "the API naming the file", func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		task := a.tasks[created[0].ID]
		return task.Name == "holiday.mkv" && task.Size == 300<<10 && task.Online == core.AvailOnline
	})

	if err := a.SetHosterLogin("webshare.cz", "john", wstest.Password); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "Webshare's word on the login", func() bool {
		row, ok := loginRow(a, "webshare.cz")
		return ok && row.Status == hosterauth.StatusActive && row.Tier == "premium"
	})
	if got := chainIDs(a, link); len(got) < 3 || got[0] != webshare.ResolverID || got[1] != "alldebrid" || got[2] != webshare.FreeResolverID {
		t.Errorf("chain = %v, want the login first, then the debrid service and the free client", got)
	}
	if !a.HonoursCollisionPolicy(webshare.ResolverID) || !a.HonoursCollisionPolicy(webshare.FreeResolverID) {
		t.Error("the file the engine writes for Webshare skips the collision policy")
	}
}

func TestAYandexDiskFolderOpensIntoItsFilesOnTheOwnClient(t *testing.T) {
	a := newCrawlApp(t, false)
	srv := ydtest.New(t)
	srv.AddFolder("RJJgoQNFJlWO9Q", "maps", map[string][]byte{
		"/north.png":     []byte("north"),
		"/old/south.png": []byte("south!"),
	})
	yd := yandexdisk.NewClient(srv.URL, srv.Client())
	a.bmu.Lock()
	a.hosters = map[string]hosterClient{
		yandexdisk.ResolverID: {yandexdisk.Resolver{Client: yd}, a.hosterBackend("Yandex Disk", yandexdisk.Site, yd, engineHandoff{a.Engine, a})},
	}
	a.bmu.Unlock()
	a.Registry.Register(yandexdisk.Resolver{Client: yd})

	const folder = "https://disk.yandex.com/d/RJJgoQNFJlWO9Q"
	if got := chainIDs(a, folder); len(got) == 0 || got[0] != yandexdisk.ResolverID {
		t.Errorf("chain = %v, want our own client first", got)
	}
	rows := staged(t, a, a.AddLinks([]string{folder}, ""), 2)
	names := []string{rows[0].Name, rows[1].Name}
	slices.Sort(names)
	if !slices.Equal(names, []string{"north.png", "south.png"}) {
		t.Errorf("rows are named %v, want one row per file in the folder", names)
	}
	if !a.HonoursCollisionPolicy(yandexdisk.ResolverID) {
		t.Error("the file the engine writes for Yandex Disk skips the collision policy")
	}
}

func TestTheNewHosterLoginsHaveTheirOwnClients(t *testing.T) {
	var curated filehost.List
	for _, host := range []string{"webshare.cz", "alfafile.net", "icerbox.com"} {
		if !ownLogin(host) {
			t.Errorf("a login for %s has no own client", host)
		}
		if !curated.Hoster(host) {
			t.Errorf("%s is missing from the login picker", host)
		}
	}
}

// A hoster whose own client cannot check links is not asked to check them.
func TestAnOwnHosterThatCannotCheckIsNotAskedToCheckItsLinks(t *testing.T) {
	own := []*ownHoster{{id: "plaintest", normalize: func(raw string) (string, bool) { return raw, true }, res: plainResolver{}}}
	if id, client := (&App{}).ownClientFor(own, "https://plain.example/f"); client != nil || id != "" {
		t.Errorf("the link went to %q", id)
	}
}
