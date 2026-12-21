package app

import (
	"net/http"

	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
	"github.com/junkerderprovinz/knightloader/internal/resolver/yetishare"
)

// addYetiShare adds a hoster for every YetiShare site, each with its premium
// login and its free downloads. The caller holds bmu.
func (a *App) addYetiShare(eng ownlogin.Downloader, hc *http.Client) {
	for _, site := range yetishare.Sites {
		c := yetishare.NewClient(site, site.Origin(), hc)
		b := yetishare.NewBackend(c, eng, a.onUpdate)
		b.Checked, b.Saved = a.refreshPremiumHolds, a.keepOwnSession(site.Host)
		b.Solve = a.solveFor(site.Host)
		free := yetishare.NewFreeBackend(c, eng, a.onUpdate)
		a.own = append(a.own, &ownHoster{id: site.ID, site: site.Host, normalize: site.Normalize, be: b,
			res:  yetishare.Resolver{Backend: b},
			free: a.newOwnFree(site.FreeID(), site.Host, yetishare.FreeResolver{Site: site}, free.Free, free)})
	}
}
