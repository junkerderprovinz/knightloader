package app

// The hoster logins KnightLoader's own clients sign in with. hosterauth reads
// their state through its Own hook (ownLoginState), and the client ranks at the login's row of the priority
// card through its resolver's LoginHost (see dynamicPrio). Three kinds share
// that path: the hosters downloaded on a premium login only (ownHoster), the
// XFileSharing sites (app_xfs.go), and Pixeldrain, Gofile, ExtMatrix and Nexus
// Mods, whose login is an API key (keyLogins).

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hostalias"
	"github.com/junkerderprovinz/knightloader/internal/hosterauth"
	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/alfafile"
	"github.com/junkerderprovinz/knightloader/internal/resolver/archiveorg"
	"github.com/junkerderprovinz/knightloader/internal/resolver/filecat"
	"github.com/junkerderprovinz/knightloader/internal/resolver/filefactory"
	"github.com/junkerderprovinz/knightloader/internal/resolver/filer"
	"github.com/junkerderprovinz/knightloader/internal/resolver/gigapeta"
	"github.com/junkerderprovinz/knightloader/internal/resolver/icerbox"
	"github.com/junkerderprovinz/knightloader/internal/resolver/keep2share"
	"github.com/junkerderprovinz/knightloader/internal/resolver/nitroflare"
	"github.com/junkerderprovinz/knightloader/internal/resolver/rapidgator"
	"github.com/junkerderprovinz/knightloader/internal/resolver/turbobit"
	"github.com/junkerderprovinz/knightloader/internal/resolver/upstore"
	"github.com/junkerderprovinz/knightloader/internal/resolver/webshare"
	"github.com/junkerderprovinz/knightloader/internal/resolver/yetishare"
	"github.com/junkerderprovinz/knightloader/internal/sealed"
)

// ownBackend is the backend of a hoster KnightLoader signs in to itself.
type ownBackend interface {
	backend
	SetLogin(user, password string) bool
	Check(ctx context.Context) ownlogin.Status
	SignIn(ctx context.Context, code string) ownlogin.Status
	RestoreSession(token string)
	Status() ownlogin.Status
	Benched() bool
	Look(ctx context.Context)
}

// ownHoster is one hoster KnightLoader signs in to itself, on the user's own
// premium login: Rapidgator, a site of
// the Keep2Share family, Nitroflare, filer.net, Turbobit, Hitfile, GigaPeta,
// Upstore, Webshare, Alfafile, IcerBox or FileFactory. It downloads its links
// on the stored login and names every link of its host in the collector. Its
// login's row on the priority card stands for the resolver (see dynamicPrio).
type ownHoster struct {
	// id is the routing id of its resolver and backend.
	id string
	// site is the host its login is stored under, by its main domain.
	site      string
	normalize func(string) (string, bool)
	be        ownBackend
	// res names the links in the collector where it is a
	// resolver.Inspector.
	res resolver.Resolver
	// free downloads the hoster's links without a login, nil for a hoster
	// without free downloads.
	free *ownFree
	// folders opens the hoster's public folder links, nil where KnightLoader
	// does not read them.
	folders folderOpener
}

// folderOpener opens the folder links it matches without a login, whichever
// service then downloads the files.
type folderOpener interface {
	resolver.FolderLister
	Match(url string) bool
}

// folderOpenerFor is what opens u as a hoster's public folder, nil for any
// other link.
func (a *App) folderOpenerFor(u string) folderOpener {
	for _, h := range a.ownHosters(engineHandoff{a.Engine, a}) {
		if h.folders != nil && h.folders.Match(u) {
			return h.folders
		}
	}
	return nil
}

// ownFree is the free client of a hoster KnightLoader signs in to itself. It
// ranks below the debrid services, and its row on the priority card is its
// own.
type ownFree struct {
	id  string
	be  backend
	res resolver.Resolver
}

// newOwnFree makes the free client whose captchas are asked for site.
func (a *App) newOwnFree(id, site string, res resolver.Resolver, f *ownlogin.Free, be backend) *ownFree {
	f.Solve = a.solveFor(site)
	return &ownFree{id: id, be: be, res: res}
}

// ownFreeID reports whether id is the resolver id of an own hoster's free
// client. It reads the ids alone, so the app may ask holding its lock.
func ownFreeID(id string) bool {
	switch id {
	case rapidgator.FreeResolverID, filer.FreeResolverID, gigapeta.FreeResolverID, upstore.FreeResolverID, webshare.FreeResolverID,
		filefactory.FreeResolverID, filecat.FreeResolverID:
		return true
	}
	for _, h := range keep2share.Hosts {
		if id == h.ID+"-free" {
			return true
		}
	}
	for _, h := range turbobit.Hosts {
		if id == h.ID+"-free" {
			return true
		}
	}
	for _, s := range yetishare.Sites {
		if id == s.FreeID() {
			return true
		}
	}
	return false
}

// ownSites maps the resolver of every hoster downloaded on a premium login
// only to the site its login is stored under, and that of archive.org, which
// needs its login for some files.
var ownSites = func() map[string]string {
	m := map[string]string{
		rapidgator.ResolverID: rapidgator.Site, nitroflare.ResolverID: nitroflare.Site, filer.ResolverID: filer.Site,
		gigapeta.ResolverID: gigapeta.Site, upstore.ResolverID: upstore.Site,
		webshare.ResolverID: webshare.Site, alfafile.ResolverID: alfafile.Site,
		icerbox.ResolverID: icerbox.Site, filefactory.ResolverID: filefactory.Site,
		filecat.ResolverID: filecat.Site, archiveorg.ResolverID: archiveorg.Site,
	}
	for _, h := range keep2share.Hosts {
		m[h.ID] = h.Site
	}
	for _, h := range turbobit.Hosts {
		m[h.ID] = h.Site
	}
	for _, s := range yetishare.Sites {
		m[s.ID] = s.Host
	}
	return m
}()

// ownSite reports whether host belongs to a hoster downloaded on a premium
// login only.
func ownSite(host string) bool {
	host = hostalias.Canonical(host)
	for _, site := range ownSites {
		if site == host {
			return true
		}
	}
	return false
}

// keyLogins are the hosts whose stored login is an API key or token
// KnightLoader's own client sends along (see hosterSecret).
var keyLogins = map[string]bool{"pixeldrain.com": true, "gofile.io": true, "extmatrix.com": true, "nexusmods.com": true}

// ownLogin reports whether KnightLoader signs in to host with a client of its
// own.
func ownLogin(host string) bool {
	if s := xfsSiteFor(host); s != nil {
		return s.OwnLogin
	}
	return ownSite(host) || keyLogins[hostalias.Canonical(host)]
}

// ownLoginHosts lists every host ownLogin answers for, each by its main
// domain.
func ownLoginHosts() []string {
	seen := map[string]bool{}
	var out []string
	add := func(h string) {
		if h = hostalias.Canonical(h); h != "" && !seen[h] {
			seen[h] = true
			out = append(out, h)
		}
	}
	for _, site := range ownSites {
		add(site)
	}
	for h := range keyLogins {
		add(h)
	}
	for _, s := range xfsSites {
		if s.OwnLogin {
			add(s.Host)
		}
	}
	return out
}

// ownHosters returns the app's hosters KnightLoader signs in to itself, made
// on first use. They live across rewires, which hand them the logins.
func (a *App) ownHosters(eng engineHandoff) []*ownHoster {
	a.bmu.Lock()
	defer a.bmu.Unlock()
	if a.own != nil {
		return a.own
	}
	hc := a.hosterHTTP()
	// A login a hoster has just answered for may open or close the way down a
	// link held for premium only was waiting for.
	rg := rapidgator.NewBackend(rapidgator.NewClient(rapidgator.DefaultSite, hc), eng, a.onUpdate)
	rg.Checked, rg.Saved = a.refreshPremiumHolds, a.keepOwnSession(rapidgator.Site)
	rgFree := rapidgator.NewFreeBackend(rapidgator.NewClient(rapidgator.DefaultSite, hc), eng, a.onUpdate)
	a.own = append(a.own, &ownHoster{id: rapidgator.ResolverID, site: rapidgator.Site,
		normalize: rapidgator.Normalize, be: rg, res: rapidgator.Resolver{Backend: rg},
		free:    a.newOwnFree(rapidgator.FreeResolverID, rapidgator.Site, rapidgator.FreeResolver{}, rgFree.Free, rgFree),
		folders: rapidgator.Folders{Client: rapidgator.NewClient(rapidgator.DefaultSite, hc), Pause: rapidgator.FolderPause}})
	for _, h := range keep2share.Hosts {
		b := keep2share.NewBackend(h, keep2share.NewClient(h.API, hc), eng, a.onUpdate)
		b.Checked, b.Saved = a.refreshPremiumHolds, a.keepOwnSession(h.Site)
		b.Solve = a.solveFor(h.Site)
		site := h.Site
		id := h.ID
		b.OnQuota = func(until time.Time) { a.holdOwnQuota(id, site, until) }
		b.SetAllowance(a.loadAllowance(site))
		b.OnAllowance = func(al keep2share.Allowance) { a.saveAllowance(site, al) }
		fb := keep2share.NewFreeBackend(h, keep2share.NewClient(h.API, hc), eng, a.onUpdate)
		a.own = append(a.own, &ownHoster{id: h.ID, site: h.Site, normalize: h.Normalize, be: b, res: keep2share.Resolver{Backend: b},
			free: a.newOwnFree(h.ID+"-free", h.Site, keep2share.FreeResolver{Host: h, Skip: b.QuotaHeld}, fb.Free, fb)})
	}
	nf := nitroflare.NewBackend(nitroflare.NewClient(nitroflare.DefaultSite, hc), eng, a.onUpdate)
	nf.Checked, nf.Saved = a.refreshPremiumHolds, a.keepOwnSession(nitroflare.Site)
	nf.Solve = a.solveFor(nitroflare.Site)
	a.own = append(a.own, &ownHoster{id: nitroflare.ResolverID, site: nitroflare.Site,
		normalize: nitroflare.Normalize, be: nf, res: nitroflare.Resolver{Backend: nf}})
	fn := filer.NewBackend(filer.NewClient(filer.DefaultSite, hc), eng, a.onUpdate)
	fn.Checked, fn.Saved = a.refreshPremiumHolds, a.keepOwnSession(filer.Site)
	fnFree := filer.NewFreeBackend(filer.NewClient(filer.DefaultSite, hc), eng, a.onUpdate)
	a.own = append(a.own, &ownHoster{id: filer.ResolverID, site: filer.Site,
		normalize: filer.Normalize, be: fn, res: filer.Resolver{Backend: fn},
		free: a.newOwnFree(filer.FreeResolverID, filer.Site, filer.FreeResolver{}, fnFree.Free, fnFree)})
	for _, h := range turbobit.Hosts {
		b := turbobit.NewBackend(h, turbobit.NewClient(h, hc), eng, a.onUpdate)
		b.Checked, b.Saved = a.refreshPremiumHolds, a.keepOwnSession(h.Site)
		b.Solve = a.solveFor(h.Site)
		fb := turbobit.NewFreeBackend(h, turbobit.NewClient(h, hc), eng, a.onUpdate)
		a.own = append(a.own, &ownHoster{id: h.ID, site: h.Site, normalize: h.Normalize, be: b, res: turbobit.Resolver{Backend: b},
			free: a.newOwnFree(h.ID+"-free", h.Site, turbobit.FreeResolver{Host: h}, fb.Free, fb)})
	}
	gp := gigapeta.NewBackend(gigapeta.NewClient(gigapeta.DefaultSite, hc), eng, a.onUpdate)
	gp.Checked, gp.Saved = a.refreshPremiumHolds, a.keepOwnSession(gigapeta.Site)
	gpFree := gigapeta.NewFreeBackend(gigapeta.NewClient(gigapeta.DefaultSite, hc), eng, a.onUpdate)
	a.own = append(a.own, &ownHoster{id: gigapeta.ResolverID, site: gigapeta.Site,
		normalize: gigapeta.Normalize, be: gp, res: gigapeta.Resolver{Backend: gp},
		free: a.newOwnFree(gigapeta.FreeResolverID, gigapeta.Site, gigapeta.FreeResolver{}, gpFree.Free, gpFree)})
	us := upstore.NewBackend(upstore.NewClient(upstore.DefaultSite, hc), eng, a.onUpdate)
	us.Checked, us.Saved = a.refreshPremiumHolds, a.keepOwnSession(upstore.Site)
	us.Solve = a.solveFor(upstore.Site)
	usFree := upstore.NewFreeBackend(upstore.NewClient(upstore.DefaultSite, hc), eng, a.onUpdate)
	a.own = append(a.own, &ownHoster{id: upstore.ResolverID, site: upstore.Site,
		normalize: upstore.Normalize, be: us, res: upstore.Resolver{Backend: us},
		free: a.newOwnFree(upstore.FreeResolverID, upstore.Site, upstore.FreeResolver{}, usFree.Free, usFree)})
	ws := webshare.NewBackend(webshare.NewClient(webshare.DefaultSite, hc), eng, a.onUpdate)
	ws.Checked, ws.Saved = a.refreshPremiumHolds, a.keepOwnSession(webshare.Site)
	wsFree := webshare.NewFreeBackend(webshare.NewClient(webshare.DefaultSite, hc), eng, a.onUpdate)
	a.own = append(a.own, &ownHoster{id: webshare.ResolverID, site: webshare.Site,
		normalize: webshare.Normalize, be: ws, res: webshare.Resolver{Backend: ws},
		free: a.newOwnFree(webshare.FreeResolverID, webshare.Site, webshare.FreeResolver{}, wsFree.Free, wsFree)})
	af := alfafile.NewBackend(alfafile.NewClient(alfafile.DefaultSite, hc), eng, a.onUpdate)
	af.Checked, af.Saved = a.refreshPremiumHolds, a.keepOwnSession(alfafile.Site)
	a.own = append(a.own, &ownHoster{id: alfafile.ResolverID, site: alfafile.Site,
		normalize: alfafile.Normalize, be: af, res: alfafile.Resolver{Backend: af}})
	ib := icerbox.NewBackend(icerbox.NewClient(icerbox.DefaultSite, hc), eng, a.onUpdate)
	ib.Checked, ib.Saved = a.refreshPremiumHolds, a.keepOwnSession(icerbox.Site)
	ib.Solve = a.solveFor(icerbox.Site)
	a.own = append(a.own, &ownHoster{id: icerbox.ResolverID, site: icerbox.Site,
		normalize: icerbox.Normalize, be: ib, res: icerbox.Resolver{Backend: ib}})
	ff := filefactory.NewBackend(filefactory.NewClient(filefactory.DefaultSite, filefactory.DefaultBackend, hc), eng, a.onUpdate)
	ff.Checked, ff.Saved = a.refreshPremiumHolds, a.keepOwnSession(filefactory.Site)
	ffFree := filefactory.NewFreeBackend(filefactory.NewClient(filefactory.DefaultSite, filefactory.DefaultBackend, hc), eng, a.onUpdate)
	a.own = append(a.own, &ownHoster{id: filefactory.ResolverID, site: filefactory.Site,
		normalize: filefactory.Normalize, be: ff, res: filefactory.Resolver{Backend: ff},
		free: a.newOwnFree(filefactory.FreeResolverID, filefactory.Site, filefactory.FreeResolver{}, ffFree.Free, ffFree)})
	fc := filecat.NewBackend(filecat.NewClient(filecat.DefaultSite, filecat.DefaultAPI, hc), eng, a.onUpdate)
	fc.Checked, fc.Saved = a.refreshPremiumHolds, a.keepOwnSession(filecat.Site)
	fcFree := filecat.NewFreeBackend(filecat.NewClient(filecat.DefaultSite, filecat.DefaultAPI, hc), eng, a.onUpdate)
	a.own = append(a.own, &ownHoster{id: filecat.ResolverID, site: filecat.Site,
		normalize: filecat.Normalize, be: fc, res: filecat.Resolver{Backend: fc},
		free: a.newOwnFree(filecat.FreeResolverID, filecat.Site, filecat.FreeResolver{}, fcFree.Free, fcFree)})
	ia := archiveorg.NewClient(archiveorg.DefaultSite, hc)
	ia.Login.Checked = a.refreshPremiumHolds
	a.own = append(a.own, &ownHoster{id: archiveorg.ResolverID, site: archiveorg.Site,
		normalize: archiveorg.Normalize, be: archiveorg.NewBackend(ia, eng, a.onUpdate), res: archiveorg.Resolver{Client: ia}})
	a.addYetiShare(eng, hc)
	return a.own
}

// ownHosterFor is the hoster whose resolver is id, nil for none.
func (a *App) ownHosterFor(id string) *ownHoster {
	a.bmu.RLock()
	defer a.bmu.RUnlock()
	for _, h := range a.own {
		if h.id == id {
			return h
		}
	}
	return nil
}

// ownHosterAt is the hoster whose login is stored under host, nil for none.
func (a *App) ownHosterAt(host string) *ownHoster {
	site := hostalias.Canonical(host)
	a.bmu.RLock()
	defer a.bmu.RUnlock()
	for _, h := range a.own {
		if h.site == site {
			return h
		}
	}
	return nil
}

// syncOwnLogins hands each hoster KnightLoader signs in to itself the
// switched-on login stored for it, or none, and has the hoster check one it
// has not seen yet. The check of the hoster at site held is the caller's.
func (a *App) syncOwnLogins(held string) {
	for _, h := range a.ownHosters(engineHandoff{a.Engine, a}) {
		var cred accounts.Credential
		for _, host := range a.Accounts.AccountIDs(hosterauth.Service) {
			if hostalias.Canonical(host) == h.site && a.accountEnabled(hosterauth.Service, host) {
				cred, _ = a.Accounts.GetCredential(hosterauth.Service, host)
				break
			}
		}
		if !h.be.SetLogin(cred.Username, cred.Password) {
			continue
		}
		if cred.Username != "" {
			a.resumeOwnSession(h, cred)
		}
		if h.site == held {
			continue
		}
		a.spawn(func() {
			if cred.Username != "" {
				h.be.Check(a.ctx)
			}
			a.refreshPremiumHolds()
		})
	}
}

// loginPrint tells a kept session's login apart without storing the password
// a second time.
func loginPrint(user, password string) string {
	sum := sha256.Sum256([]byte(user + "\x00" + password))
	return hex.EncodeToString(sum[:])
}

// keepOwnSession is the Saved hook of the hoster at site, which keeps the
// session across a restart so the user need not enter a new code. It is
// sealed with a print of its login, so a changed password leaves it behind.
func (a *App) keepOwnSession(site string) func(user, password, token string) {
	return func(user, password, token string) {
		var cred accounts.Credential
		if token != "" {
			cred = accounts.Credential{Username: loginPrint(user, password), APIKey: token}
		}
		if err := a.Accounts.SetCredential(hosterSessionService, site, cred); err != nil {
			log.Printf("ownlogin: keeping the %s session: %v", site, err)
		}
	}
}

// resumeOwnSession hands h the session kept for its login cred, and forgets
// one kept for a login that has changed since.
func (a *App) resumeOwnSession(h *ownHoster, cred accounts.Credential) {
	kept, err := a.Accounts.GetCredential(hosterSessionService, h.site)
	if err != nil || kept.IsZero() {
		return
	}
	if kept.Username != loginPrint(cred.Username, cred.Password) {
		a.forgetOwnSession(h.site)
		return
	}
	h.be.RestoreSession(kept.APIKey)
}

// forgetOwnSession drops the session kept for the hoster at site.
func (a *App) forgetOwnSession(site string) { a.keepOwnSession(site)("", "", "") }

// ownLoginChanged hands the login stored under host to the client that signs
// in with it, after the login was saved, switched or removed.
func (a *App) ownLoginChanged(host string) {
	a.syncOwnLogins("")
	a.changedXFSLogin(host)
}

// ownLoginState answers hosterauth for the hosts KnightLoader signs in to
// itself with what the hoster said about the login.
func (a *App) ownLoginState(host string) (hosterauth.OwnState, bool) {
	if site := xfsSiteFor(host); site != nil && site.OwnLogin {
		return a.xfsLoginState(site), true
	}
	if keyLogins[hostalias.Canonical(host)] {
		return hosterauth.OwnState{Key: true}, true
	}
	if !ownSite(host) {
		return hosterauth.OwnState{}, false
	}
	a.bmu.RLock()
	own := a.own
	a.bmu.RUnlock()
	for _, h := range own {
		if h.site == hostalias.Canonical(host) {
			st := h.be.Status()
			return hosterauth.OwnState{
				Checked: st.Checked, Refused: st.Refused, Detail: st.Err, Captcha: st.Captcha, Code: string(st.Code),
				Activate: st.Activate, NewAddress: st.NewAddress, CodeMayHelp: st.CodeMayHelp,
				Premium: st.Premium, NoPlans: h.id == archiveorg.ResolverID,
				Expiry: st.Expiry, TrafficLeft: st.TrafficLeft, TrafficMax: st.TrafficMax,
				TrafficKnown: st.TrafficKnown, QuotaReset: st.QuotaReset,
			}, true
		}
	}
	return hosterauth.OwnState{}, true
}

// ownQuota is one host waiting for its own daily download allowance.
type ownQuota struct {
	until    time.Time
	resolver string
	// waited is set at close when the playing queue's downloads wait on this
	// hold, which ResumeRunning counts as running.
	waited bool
}

// quotaHoldsFile is where the waits for a daily allowance outlive the process
// that armed them, so a download keeps waiting across a restart until the
// reset.
const quotaHoldsFile = "quota-holds.json"

// quotaHoldRecord is one hold as it is written to disk.
type quotaHoldRecord struct {
	Site     string    `json:"site"`
	Resolver string    `json:"resolver"`
	Until    time.Time `json:"until"`
	Waited   bool      `json:"waited,omitempty"`
}

// saveQuotaHoldsLocked writes the holds so a restart in the middle of a wait
// keeps the host out of routing until the reset. Caller holds a.mu.
func (a *App) saveQuotaHoldsLocked() {
	if a.DataDir == "" {
		return
	}
	recs := make([]quotaHoldRecord, 0, len(a.quotaHold))
	for site, h := range a.quotaHold {
		recs = append(recs, quotaHoldRecord{Site: site, Resolver: h.resolver, Until: h.until, Waited: h.waited})
	}
	sort.Slice(recs, func(i, j int) bool { return recs[i].Site < recs[j].Site })
	data, err := json.MarshalIndent(recs, "", "  ")
	if err != nil {
		log.Printf("could not write the daily allowance holds: %v", err)
		return
	}
	if err := sealed.Replace(filepath.Join(a.DataDir, quotaHoldsFile), data, 0o600); err != nil {
		log.Printf("could not write the daily allowance holds: %v", err)
	}
}

// readQuotaHolds returns the holds a previous process left.
func (a *App) readQuotaHolds() []quotaHoldRecord {
	if a.DataDir == "" {
		return nil
	}
	data, err := sealed.ReadFile(filepath.Join(a.DataDir, quotaHoldsFile))
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("could not read the daily allowance holds: %v", err)
		}
		return nil
	}
	var recs []quotaHoldRecord
	if err := json.Unmarshal(data, &recs); err != nil {
		log.Printf("could not read the daily allowance holds: %v", err)
		return nil
	}
	return recs
}

// restoreQuotaHolds puts back the holds a previous process left and arms
// their release. A hold whose reset passed while the app was down is released at
// once. Only the held host waits: whether the queue runs is the resume
// policy's call, and a halt it set is lifted by the user alone. It runs once
// the task list is whole.
func (a *App) restoreQuotaHolds(recs []quotaHoldRecord) {
	a.mu.Lock()
	waited := false
	for _, r := range recs {
		waited = waited || r.Waited
		if r.Site == "" || r.Until.IsZero() {
			continue
		}
		a.quotaHold[r.Site] = ownQuota{until: r.Until, resolver: r.Resolver}
		a.armQuotaReleaseLocked(r.Site, r.Until)
	}
	// The marks count for this start only. Left on disk, they would bring
	// back a queue the user halts before a crash.
	if waited {
		a.saveQuotaHoldsLocked()
	}
	a.mu.Unlock()
	for _, r := range recs {
		if r.Site != "" && r.Until.After(time.Now()) {
			log.Printf("%s has no daily traffic left until %s; its downloads wait", r.Resolver, r.Until.Format(time.RFC3339))
		}
	}
}

// markQuotaWaits marks the holds that queued downloads wait on while the
// queue plays, so the next start under ResumeRunning brings it back playing.
// The file is written only when there is something to mark.
func (a *App) markQuotaWaits() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.manualHalt {
		return
	}
	marked := false
	for _, t := range a.tasks {
		if t.Status != core.StatusQueued || !t.Enabled {
			continue
		}
		site := siteOf(t.URL)
		h, ok := a.quotaHold[site]
		if !ok || h.waited || !time.Now().Before(h.until) {
			continue
		}
		h.waited = true
		a.quotaHold[site] = h
		marked = true
	}
	if marked {
		a.saveQuotaHoldsLocked()
	}
}

// armQuotaReleaseLocked releases site's hold once due has passed, replacing
// a release armed earlier for the same site. The release runs as tracked
// work, so one that comes due while the app closes is refused or waited for.
// Caller holds a.mu.
func (a *App) armQuotaReleaseLocked(site string, due time.Time) {
	if t := a.quotaTimer[site]; t != nil {
		t.Stop()
	}
	a.quotaTimer[site] = time.AfterFunc(time.Until(due)+time.Second, func() {
		if !a.track() {
			return
		}
		defer a.wg.Done()
		a.releaseOwnQuota(site, due)
	})
}

// stopQuotaReleases stops every armed release, so a reset that falls after
// Close writes nothing.
func (a *App) stopQuotaReleases() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for site, t := range a.quotaTimer {
		t.Stop()
		delete(a.quotaTimer, site)
	}
}

// quotaBlocksLocked reports whether resolverID must not fetch url because
// that host's daily allowance is spent. The host's own client and its free
// client wait. A debrid service is left alone, and every
// other host keeps downloading. Caller holds a.mu.
func (a *App) quotaBlocksLocked(resolverID, url string) bool {
	h, ok := a.quotaHold[siteOf(url)]
	if !ok || !time.Now().Before(h.until) {
		return false
	}
	return resolverID == h.resolver || resolverID == h.resolver+"-free"
}

// loginRestsLocked reports whether t's own hoster login is open to it but
// benched until its traffic is looked at again. Caller holds a.mu.
func (a *App) loginRestsLocked(t *core.Task) bool {
	h := a.ownHosterAt(hostOf(t.URL))
	return h != nil && h.be.Benched() && (t.ResolverPin == "" || pinMatches(t.ResolverPin, h.id))
}

// accountWaitLocked is why a link whose backends are all unusable waits:
// WaitingQuota while its host waits for the daily allowance, so the row reads
// as short of traffic rather than as an account problem, and WaitingAccount
// otherwise. Caller holds a.mu.
func (a *App) accountWaitLocked(url string) core.Waiting {
	if h, ok := a.quotaHold[siteOf(url)]; ok && time.Now().Before(h.until) {
		return core.WaitingQuota
	}
	return core.WaitingAccount
}

// holdOwnQuota makes resolverID's host wait until until, or lets it run when
// until is zero. Links already on the free client, or sitting on a captcha
// or a limit error, go back to the queue so they start on the premium login
// once the allowance returns.
func (a *App) holdOwnQuota(resolverID, site string, until time.Time) {
	site = hostalias.Canonical(site)
	a.mu.Lock()
	cur, ok := a.quotaHold[site]
	holding := ok && time.Now().Before(cur.until)
	if until.After(time.Now()) {
		if holding && cur.resolver == resolverID && cur.until.Sub(until).Abs() < time.Minute {
			a.mu.Unlock()
			return
		}
		a.quotaHold[site] = ownQuota{until: until, resolver: resolverID}
		a.armQuotaReleaseLocked(site, until)
		a.saveQuotaHoldsLocked()
		running, failed := a.quotaTaskIDsLocked(site)
		a.mu.Unlock()
		log.Printf("%s has no daily traffic left until %s; its downloads wait and other hosts continue", resolverID, until.Format(time.RFC3339))
		for _, id := range running {
			a.stop(id, true)
		}
		a.mu.Lock()
		for _, id := range running {
			if t := a.tasks[id]; t != nil && t.Status == core.StatusQueued {
				t.Resolver = ""
				t.Mode = core.ModeUnknown
			}
		}
		a.mu.Unlock()
		if len(failed) > 0 {
			a.RestartTasks(failed)
		} else if len(running) == 0 {
			a.mu.Lock()
			a.dispatchLocked()
			a.mu.Unlock()
		}
		return
	}
	if !holding {
		// The first reading that shows traffic puts back downloads a captcha
		// or a spent allowance stopped before this process started. Later
		// readings leave them alone.
		if a.quotaResumed[site] {
			a.mu.Unlock()
			return
		}
		// The account can be read while the boot is still loading the list.
		// Leave this for the pass that runs once the list is whole.
		if !a.listLoaded {
			a.mu.Unlock()
			return
		}
		a.quotaResumed[site] = true
		freeRunning := a.quotaFreeRunningLocked(site)
		failed := a.quotaFailedLocked(site)
		a.mu.Unlock()
		if len(freeRunning) == 0 && len(failed) == 0 {
			return
		}
		log.Printf("%s has daily traffic; resuming downloads that stopped for the quota", resolverID)
		for _, id := range freeRunning {
			a.stop(id, true)
		}
		a.mu.Lock()
		for _, id := range freeRunning {
			if t := a.tasks[id]; t != nil && t.Status == core.StatusQueued {
				t.Resolver = ""
				t.Mode = core.ModeUnknown
			}
		}
		a.mu.Unlock()
		if len(failed) > 0 {
			a.RestartTasks(failed)
		} else if len(freeRunning) > 0 {
			a.mu.Lock()
			a.dispatchLocked()
			a.mu.Unlock()
		}
		return
	}
	a.quotaResumed[site] = true
	delete(a.quotaHold, site)
	a.saveQuotaHoldsLocked()
	failed := a.quotaFailedLocked(site)
	a.mu.Unlock()
	log.Printf("%s has daily traffic again", resolverID)
	if len(failed) > 0 {
		a.RestartTasks(failed)
		return
	}
	a.mu.Lock()
	a.dispatchLocked()
	a.mu.Unlock()
}

// releaseOwnQuota lets the host run when the reset this hold was armed for
// arrives, and leaves a newer hold in place.
func (a *App) releaseOwnQuota(site string, due time.Time) {
	a.mu.Lock()
	cur, ok := a.quotaHold[site]
	if !ok || !cur.until.Equal(due) {
		a.mu.Unlock()
		return
	}
	delete(a.quotaHold, site)
	a.saveQuotaHoldsLocked()
	failed := a.quotaFailedLocked(site)
	a.mu.Unlock()
	log.Printf("%s daily traffic is due; its downloads continue", cur.resolver)
	if len(failed) > 0 {
		a.RestartTasks(failed)
		return
	}
	a.mu.Lock()
	a.dispatchLocked()
	a.mu.Unlock()
}

// quotaTaskIDsLocked lists this site's running downloads and the ones a
// captcha or a spent allowance already stopped. Caller holds a.mu.
func (a *App) quotaTaskIDsLocked(site string) (running, failed []string) {
	for id, t := range a.tasks {
		if t == nil || siteOf(t.URL) != site {
			continue
		}
		if a.active[id] || t.Status == core.StatusRunning {
			running = append(running, id)
		}
		if t.Status == core.StatusError && (t.Reason == core.ReasonCaptcha || t.Reason == core.ReasonLimit) {
			failed = append(failed, id)
		}
	}
	return running, failed
}

func (a *App) quotaFailedLocked(site string) []string {
	_, failed := a.quotaTaskIDsLocked(site)
	return failed
}

// resumeHeldQuotas puts back downloads a captcha or a spent allowance stopped,
// for every Keep2Share login this process has already read as having traffic.
// It runs once the task list is loaded; an account check that finished earlier
// found no tasks to put back.
func (a *App) resumeHeldQuotas() {
	a.bmu.RLock()
	own := append([]*ownHoster(nil), a.own...)
	a.bmu.RUnlock()
	for _, h := range own {
		kb, ok := h.be.(*keep2share.Backend)
		if !ok || kb.QuotaHeld() {
			continue
		}
		st := kb.Status()
		if st.Checked && st.Premium && st.TrafficKnown && st.TrafficLeft > 0 {
			a.holdOwnQuota(h.id, h.site, time.Time{})
		}
	}
}

// quotaFreeRunningLocked lists this site's downloads that are on the free
// client, which is what asks for a captcha. Caller holds a.mu.
func (a *App) quotaFreeRunningLocked(site string) []string {
	var ids []string
	for id, t := range a.tasks {
		if t == nil || siteOf(t.URL) != site {
			continue
		}
		if !(a.active[id] || t.Status == core.StatusRunning) {
			continue
		}
		if strings.HasSuffix(t.Resolver, "-free") || t.Reason == core.ReasonCaptcha {
			ids = append(ids, id)
		}
	}
	return ids
}
