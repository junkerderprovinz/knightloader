package app

// Credentials and what they route: which accounts are configured, what they
// report when asked, and the resolver and backend table rebuilt whenever one
// changes.
//
// An account is a (service, account id) pair: the service is a catalogue
// entry (internal/accounts/catalogue.go), and the account id is "" for a
// service's default account or a chosen id for a further login. AccountStates
// lists configured accounts only; the catalogue is what offers new ones.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/bytesize"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hostalias"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/hosterauth"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/jre"
	"github.com/junkerderprovinz/knightloader/internal/mediatools"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/buzzheavier"
	"github.com/junkerderprovinz/knightloader/internal/resolver/debrid"
	"github.com/junkerderprovinz/knightloader/internal/resolver/dropbox"
	"github.com/junkerderprovinz/knightloader/internal/resolver/extmatrix"
	"github.com/junkerderprovinz/knightloader/internal/resolver/fourshared"
	"github.com/junkerderprovinz/knightloader/internal/resolver/filesfm"
	"github.com/junkerderprovinz/knightloader/internal/resolver/filemail"
	"github.com/junkerderprovinz/knightloader/internal/resolver/fuckingfast"
	"github.com/junkerderprovinz/knightloader/internal/resolver/gofile"
	"github.com/junkerderprovinz/knightloader/internal/resolver/googledrive"
	"github.com/junkerderprovinz/knightloader/internal/resolver/hostheaders"
	"github.com/junkerderprovinz/knightloader/internal/resolver/icloud"
	"github.com/junkerderprovinz/knightloader/internal/resolver/jd"
	"github.com/junkerderprovinz/knightloader/internal/resolver/jumploads"
	"github.com/junkerderprovinz/knightloader/internal/resolver/krakenfiles"
	"github.com/junkerderprovinz/knightloader/internal/resolver/kvs"
	"github.com/junkerderprovinz/knightloader/internal/resolver/mediafire"
	"github.com/junkerderprovinz/knightloader/internal/resolver/mega"
	"github.com/junkerderprovinz/knightloader/internal/resolver/mixdrop"
	"github.com/junkerderprovinz/knightloader/internal/resolver/nexusmods"
	"github.com/junkerderprovinz/knightloader/internal/resolver/moddb"
	"github.com/junkerderprovinz/knightloader/internal/resolver/onedrive"
	"github.com/junkerderprovinz/knightloader/internal/resolver/onefichier"
	"github.com/junkerderprovinz/knightloader/internal/resolver/pcloud"
	"github.com/junkerderprovinz/knightloader/internal/resolver/pixeldrain"
	"github.com/junkerderprovinz/knightloader/internal/resolver/remotefs"
	"github.com/junkerderprovinz/knightloader/internal/resolver/sendspace"
	"github.com/junkerderprovinz/knightloader/internal/resolver/streamtape"
	"github.com/junkerderprovinz/knightloader/internal/resolver/swisstransfer"
	"github.com/junkerderprovinz/knightloader/internal/resolver/torbox"
	"github.com/junkerderprovinz/knightloader/internal/resolver/transferit"
	"github.com/junkerderprovinz/knightloader/internal/resolver/transfernow"
	"github.com/junkerderprovinz/knightloader/internal/resolver/uploadhaven"
	"github.com/junkerderprovinz/knightloader/internal/resolver/vikingfile"
	"github.com/junkerderprovinz/knightloader/internal/resolver/wetransfer"
	"github.com/junkerderprovinz/knightloader/internal/resolver/workupload"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfsapp"
	"github.com/junkerderprovinz/knightloader/internal/resolver/yandexdisk"
	"github.com/junkerderprovinz/knightloader/internal/resolver/ytdlp"
	"github.com/junkerderprovinz/knightloader/internal/workdir"
)

// rewireBackends rebuilds the resolver routing table and download backends
// from the stored credentials. It runs at startup and on every account change,
// so changes apply without a restart. Everything is built into locals and
// swapped in at the end, so a running download never sees a half-built table.
//
// There is one slot per account (resolver.SlotID), all accounts of a service
// at the same priority in routedAccounts' order, so the fallback chain tries a
// second key of a service before moving on to the next service.
func (a *App) rewireBackends() {
	// One pass at a time, so a slow pass that read the accounts earlier cannot
	// publish its older view over a later one.
	a.rewireMu.Lock()
	defer a.rewireMu.Unlock()
	eng := engineHandoff{a.Engine, a}
	a.spawn(a.syncJDSolvers)

	// The first routed TorBox key is used to ask which hosts TorBox supports.
	// The list is the same for every key, so it is fetched once.
	var torboxAccounts []routedAccount
	for _, acct := range a.routedAccounts("torbox") {
		// TorBox needs an API key; an account without one gets no slot.
		if acct.cred.APIKey != "" {
			torboxAccounts = append(torboxAccounts, acct)
		}
	}
	torboxKey := ""
	if len(torboxAccounts) > 0 {
		torboxKey = torboxAccounts[0].cred.APIKey
	}
	jdBase := os.Getenv("KL_JD")

	// hosterSet is every host a hoster backend claims, TorBox's streaming
	// sites included, since TorBox can fetch those too.
	var hosterSet map[string]bool
	// ytdlpExclude keeps yt-dlp off file hosters only. It starts from TorBox's
	// type:"hoster" entries, so yt-dlp keeps the streaming sites, and every
	// debrid service's hosts are added below.
	var ytdlpExclude map[string]bool
	// torboxFileHosts stays exactly TorBox's own file hosters; it decides what
	// the TorBox resolver claims while yt-dlp is running.
	var torboxFileHosts map[string]bool
	if torboxKey != "" || jdBase != "" {
		hosterSet = a.fetchTorboxHosters(torboxKey)
		ytdlpExclude = a.fetchTorboxHosterOnlyHosts(torboxKey)
		torboxFileHosts = a.fetchTorboxHosterOnlyHosts(torboxKey)
	}

	// Whether yt-dlp runs is known before the debrid services are wired, since
	// it decides which of their hosts they claim.
	ytbin, ytsource, ytdetail := mediatools.ResolveYtdlp(a.DataDir)
	yb := a.ytdlpBackend(ytbin)
	// yt-dlp finds an ffmpeg on PATH by itself and has to be told about the
	// one fetched into the data folder.
	ff := mediatools.ResolveFFmpeg(a.DataDir)
	var ffmpegAt, ffprobeAt string
	if ff.FFmpegSource == mediatools.SourceManaged {
		ffmpegAt = ff.FFmpeg
	}
	if ff.FFprobeSource == mediatools.SourceManaged {
		ffprobeAt = ff.FFprobe
	}
	yb.SetFFmpeg(ffmpegAt, ffprobeAt)
	yb.SetDeno(mediatools.DenoForYtdlp(a.DataDir))
	ytdlpRunning := yb.Available()
	// Streaming sites a debrid service also lists stay with yt-dlp while it
	// runs, as for TorBox: a debrid unlock gives a YouTube link no variant rows
	// and no title.
	mediaSites := knownMediaSites(hosterSet, torboxFileHosts)

	// One-shot debrid services: one unlock call yields a direct URL the engine
	// downloads. There is one setup per account, and accounts of one service
	// share its priority, so they sort together ahead of the next service.
	type debridSetup struct {
		svc     debrid.Service
		account string
		prio    int
	}
	var configured []debridSetup
	for _, s := range debridServices {
		for _, acct := range a.routedAccounts(s.id) {
			if svc := s.build(acct.cred); svc != nil {
				configured = append(configured, debridSetup{svc: svc, account: acct.account, prio: s.prio})
			}
		}
	}
	newDebrid := map[string]backend{}
	// Every slot wired in this pass, for the sweep at the end.
	wired := map[string]bool{}
	// claimed is every file hoster a wired account fetches, which the direct
	// download and the HTTP fallback leave to it (see hostClaims). TorBox's
	// list is fetched above without a key as well, and it names GitHub,
	// archive.org and Google's file servers, so it counts only with a TorBox
	// account.
	claimed := map[string]bool{}
	// Host lists are per service, not per account, and HostCache keeps one
	// set per service id.
	hostsByService := map[string]map[string]bool{}
	for _, d := range configured {
		serviceID := d.svc.ID()
		hosts, fetched := hostsByService[serviceID]
		if !fetched {
			hosts = debridRoutingHosts(a, d.svc)
			if ytdlpRunning {
				hosts = withoutHosts(hosts, mediaSites)
			}
			hostsByService[serviceID] = hosts
		}
		slot := resolver.SlotID(serviceID, d.account)
		var be backend = a.linkBackend(slot, d.svc, eng)
		ts, torrents := d.svc.(debrid.TorrentService)
		if torrents {
			be = a.torrentsVia(slot, ts, be, eng)
		}
		newDebrid[slot] = be
		wired[slot] = true
		// Svc lets the resolver also check whether a link is still available.
		a.Registry.Register(debrid.Resolver{ServiceID: serviceID, Account: d.account, Prio: d.prio, Hosts: hosts, Svc: d.svc, Torrents: torrents})
		for h := range hosts {
			if hosterSet == nil {
				hosterSet = map[string]bool{}
			}
			hosterSet[h] = true
			if ytdlpExclude == nil {
				ytdlpExclude = map[string]bool{}
			}
			ytdlpExclude[h] = true
			claimed[h] = true
		}
		log.Printf("%s%s debrid backend enabled (%d supported hosts)", d.svc.Label(), accountSuffix(d.account), len(hosts))
	}

	// The user's own servers: FTP, FTPS, SFTP and WebDAV. Registered
	// unconditionally, because public FTP and WebDAV need no login; the stored
	// credentials only decide which https:// hosts it claims and which login
	// each server gets. The logins are a plain map because Match runs with
	// the app's lock held and must not read the encrypted store.
	remoteDialer := remotefs.Dialer{KnownHostsFile: a.knownHostsPath()}
	remoteLogins := a.remotefsLogins()
	a.Registry.Register(remotefs.Resolver{Accounts: remoteLogins, Dialer: remoteDialer})
	a.remotefsBackend(eng).SetLogins(remoteLogins, remoteDialer)

	// MEGA's public links, which need no account.
	a.Registry.Register(mega.Resolver{Client: a.megaBackend().Client()})

	// Free 1fichier links, which need no account either.
	a.Registry.Register(onefichier.Resolver{Client: a.fichierBackend(eng).Client()})

	// The hosters KnightLoader signs in to itself, on the user's own premium
	// login, and their free clients. Without a login the premium resolver
	// claims nothing.
	for _, h := range a.ownHosters(eng) {
		a.Registry.Register(h.res)
		if h.free != nil {
			a.Registry.Register(h.free.res)
		}
	}
	a.syncOwnLogins("")

	// The XFileSharing hosters, on the user's login while it has premium and
	// for free otherwise.
	for _, site := range xfsSites {
		b := a.xfsBackend(site, eng)
		a.Registry.Register(xfs.Resolver{Site: site, Client: b.Client(), Premium: b.Premium})
	}

	// Pixeldrain, Gofile, Mediafire, Krakenfiles, Workupload, ExtMatrix,
	// VikingFile and ModDB, for free or with the key a stored Pixeldrain, Gofile or
	// ExtMatrix login holds, and the shares of Google Drive, Dropbox,
	// OneDrive, WeTransfer, SwissTransfer, transfer.it, Yandex Disk and
	// pCloud, and the videos of the Kernel Video Sharing sites.
	for _, h := range a.hosterClients(eng) {
		a.Registry.Register(h.res)
	}

	// Stored header profiles. Registered here rather than in app.go because
	// a.Accounts does not exist there yet. It builds its own client, which has
	// the same options as a.Probe.
	a.Registry.Register(hostheaders.Resolver{Profiles: hostheaders.NewStore(a.Accounts)})

	// Optional yt-dlp media backend for media pages. mediatools decides which
	// binary to use (see ResolveYtdlp).
	var newYtdlp backend
	if ytdlpRunning {
		newYtdlp = yb
		a.Registry.Register(ytdlp.Resolver{ExcludeHosts: ytdlpExclude, Leave: a.claims.hosters.Hoster})
		// The source explains why this binary was chosen over the others.
		log.Printf("yt-dlp backend enabled: %s (%s)", ytbin, ytsource)
		if ytdetail != "" {
			// A higher-precedence copy was passed over, usually because it no
			// longer starts.
			log.Printf("yt-dlp: %s", ytdetail)
		}
	}

	// Optional TorBox backend, one per account like the one-shot services.
	// newTorbox is the default account's, which backendFor's "torbox" case
	// returns; every account is also in newDebrid under its slot id.
	var newTorbox backend
	if len(torboxAccounts) > 0 {
		// With yt-dlp running, TorBox claims only its file hosters and leaves
		// streaming sites to yt-dlp. TorBox outranks yt-dlp and would otherwise
		// take YouTube links, which then get no variant rows and no title.
		torboxHosts := torboxRoutingHosts(hosterSet, torboxFileHosts, newYtdlp != nil)
		for h := range torboxFileHosts {
			claimed[h] = true
		}
		for _, acct := range torboxAccounts {
			c := torbox.NewClient(acct.cred.APIKey)
			slot := resolver.SlotID("torbox", acct.account)
			links := torbox.NewBackend(c, eng, a.torboxHandovers.of(slot, torbox.NewHandovers), a.onUpdate)
			be := a.torrentsVia(slot, torbox.NewTorrents(c), links, eng)
			newDebrid[slot] = be
			wired[slot] = true
			if acct.account == "" {
				newTorbox = be
			}
			a.Registry.Register(torbox.Resolver{Account: acct.account, Hosts: torboxHosts, Torrents: true})
			log.Printf("TorBox%s debrid backend enabled (%d supported hosts)", accountSuffix(acct.account), len(torboxHosts))
		}
	}

	// While yt-dlp runs, JD, the direct download and the HTTP fallback leave it
	// the video sites (see jd.SetMediaHosts and hostClaims).
	var media map[string]bool
	if newYtdlp != nil {
		media = mediaSites
	}
	jd.SetMediaHosts(media)
	a.claims.setMedia(media)
	a.claims.hosters.SetServices(claimed)
	a.claims.setClients(a.Registry.List())

	// Optional headless-JD backend: the lowest-priority catch-all for hoster
	// links nothing else claims.
	var newJD backend
	if jdBase != "" {
		jb := a.jdBackend(jdBase)
		if err := jb.Reachable(); err != nil {
			log.Printf("KL_JD set but JD unreachable (%v); skipping JD backend", err)
		} else {
			// JD with an unwritable download folder silently downloads nothing.
			// A failure is only logged, since a JD run by someone else may
			// refuse the change and is still useful for containers.
			if err := jb.SetDownloadFolder(a.defaultDir()); err != nil {
				log.Printf("could not set JD's download folder to %s (%v); JD downloads may fail", a.defaultDir(), err)
			}
			newJD = jb
			a.Registry.Register(jd.Resolver{})
			log.Printf("headless JD backend enabled: %s (downloads to %s)", jdBase, a.defaultDir())
		}
	}

	// Slots whose credential is gone or switched off stop claiming links. The
	// sweep walks what is registered, since a single deleted second account is
	// enough to remove a slot; isDebridService keeps it off the built-in ids.
	for _, id := range a.Registry.IDs() {
		service, _ := resolver.SplitSlot(id)
		if isDebridService(service) && !wired[id] {
			a.Registry.Unregister(id)
		}
	}
	if newJD == nil {
		a.Registry.Unregister("jd")
	}
	if newYtdlp == nil {
		a.Registry.Unregister("ytdlp")
	}

	a.bmu.Lock()
	a.debrid, a.ytdlp, a.torbox, a.jd = newDebrid, newYtdlp, newTorbox, newJD
	a.bmu.Unlock()
	a.rewireUsenet()

	// Starts the account-health ticker on the first call (New always calls
	// rewireBackends); later calls do nothing.
	a.healthState()

	// Stamped on success and failure alike (see hostRefreshAttempted).
	hostRefreshMu.Lock()
	hostRefreshAttempted[a] = time.Now()
	hostRefreshMu.Unlock()

	// A new account may be the way down a link held for premium only was
	// waiting for.
	a.refreshPremiumHolds()
}

// jdBackend returns the app's one JD backend for base. Only another address
// gets a new one.
func (a *App) jdBackend(base string) *jd.Backend {
	a.bmu.Lock()
	defer a.bmu.Unlock()
	if a.jdRuns == nil || a.jdRunsBase != base {
		jb := jd.NewBackend(base, a.onUpdate)
		jb.Dir = a.taskDir
		jb.FreeName = a.freeName
		a.jdRuns, a.jdRunsBase = jb, base
	}
	return a.jdRuns
}

// ytdlpBackend returns the app's one yt-dlp backend, set to start bin from
// now on.
func (a *App) ytdlpBackend(bin string) *ytdlp.Backend {
	a.bmu.Lock()
	defer a.bmu.Unlock()
	if a.ytdlpRuns == nil {
		yb := ytdlp.NewBackend(bin, a.dlDir, a.onUpdate)
		// yt-dlp meters itself, so it gets its share of the budget
		// (app_budget.go), read live so schedule windows apply.
		yb.RateLimit = a.budget.ytdlpLimit
		yb.Proxy = a.ytdlpProxy
		yb.Dir = a.taskDir
		// Read on every spawn so settings changes apply without a restart. The
		// instance defaults are combined with the task's own Variant (see
		// expandYtdlpVariants and variantOptions).
		yb.Options = func(taskID string) ytdlp.Options {
			return a.ytdlpOptionsForTask(taskID)
		}
		yb.Sessions = a.siteSession
		yb.SignIn = a.signInSession
		yb.MaySignIn = a.maySignIn
		yb.Headers = a.browserHeadersFor
		yb.InUse = a.usedByOther
		yb.Placing = func(taskID string) workdir.Options {
			a.mu.Lock()
			var c *core.Task
			if t := a.tasks[taskID]; t != nil {
				x := *t
				c = &x
			}
			a.mu.Unlock()
			return a.moveOptions(c, a.Settings.Get())
		}
		a.ytdlpRuns = yb
	}
	a.ytdlpRuns.SetBinary(bin)
	return a.ytdlpRuns
}

// debridServices are the one-shot debrid services, in routing order. Every one
// ranks above resolver.Direct (40), since a service that lists a host by name
// knows more than Direct's guess from the URL's shape. The order among the
// first six is a preference, hence gaps of one; the smaller multihosters share
// 43 and keep this order among themselves.
//
// build returns nil for a credential the service cannot use, such as an empty
// key, so that account gets no slot.
var debridServices = []struct {
	id    string
	prio  int
	build func(accounts.Credential) debrid.Service
}{
	{"alldebrid", 49, byKey(func(k string) debrid.Service { return debrid.NewAllDebrid(k) })},
	{"realdebrid", 48, byKey(func(k string) debrid.Service { return debrid.NewRealDebrid(k) })},
	{"debridlink", 47, byKey(func(k string) debrid.Service { return debrid.NewDebridLink(k) })},
	{"premiumize", 46, byKey(func(k string) debrid.Service { return debrid.NewPremiumize(k) })},
	// Linksnappy logs in with the website's username and password.
	{"linksnappy", 45, byLogin(func(u, p string) debrid.Service {
		l := debrid.NewLinksnappy(u, p)
		l.Sessions = linksnappySessions
		return l
	})},
	{"offcloud", 44, byKey(func(k string) debrid.Service { return debrid.NewOffcloud(k) })},
	{"bestdebrid", 43, byKey(func(k string) debrid.Service { return debrid.NewBestDebrid(k) })},
	{"boxbit", 43, byLogin(func(u, p string) debrid.Service { return debrid.NewBoxbit(u, p) })},
	{"cocoleech", 43, byKey(func(k string) debrid.Service { return debrid.NewCocoLeech(k) })},
	{"comprarpremium", 43, byLogin(func(u, p string) debrid.Service { return debrid.NewComprarPremium(u, p) })},
	{"cooldebrid", 43, byKey(func(k string) debrid.Service { return debrid.NewCoolDebrid(k) })},
	{"dailyleech", 43, byLogin(func(u, p string) debrid.Service { return debrid.NewDailyLeech(u, p) })},
	{"debriditalia", 43, byLogin(func(u, p string) debrid.Service { return debrid.NewDebridItalia(u, p) })},
	{"deepbrid", 43, byKey(func(k string) debrid.Service { return debrid.NewDeepbrid(k) })},
	{"dropx", 43, byKey(func(k string) debrid.Service { return debrid.NewDropX(k) })},
	{"esoubory", 43, byLogin(func(u, p string) debrid.Service { return debrid.NewESoubory(u, p) })},
	{"fakirdebrid", 43, byKey(func(k string) debrid.Service { return debrid.NewFakirDebrid(k) })},
	{"gb7", 43, byLogin(func(u, p string) debrid.Service { return debrid.NewGb7(u, p) })},
	{"linksvip", 43, byLogin(func(u, p string) debrid.Service { return debrid.NewLinksVIP(u, p) })},
	{"get24", 43, byLogin(func(u, p string) debrid.Service { return debrid.NewGeT24(u, p) })},
	{"highway", 43, byLogin(func(u, p string) debrid.Service { return debrid.NewHighWay(u, p) })},
	{"megadebrid", 43, byLogin(func(u, p string) debrid.Service { return debrid.NewMegaDebrid(u, p) })},
	{"multiup", 43, byLogin(func(u, p string) debrid.Service { return debrid.NewMultiUp(u, p) })},
	{"mydebrid", 43, byLogin(func(u, p string) debrid.Service { return debrid.NewMyDebrid(u, p) })},
	{"neodebrid", 43, byLogin(func(u, p string) debrid.Service { return debrid.NewNeoDebrid(u, p) })},
	{"nopremium", 43, byLogin(func(u, p string) debrid.Service { return debrid.NewNoPremium(u, p) })},
	{"pliko", 43, byLogin(func(u, p string) debrid.Service { return debrid.NewPliko(u, p) })},
	{"opdeb", 43, byKey(func(k string) debrid.Service { return debrid.NewOpdeb(k) })},
	{"prembox", 43, byLogin(func(u, p string) debrid.Service { return debrid.NewPrembox(u, p) })},
	// The API user and key, and the customer ID and key, are stored as username
	// and password (accounts.Service.UserLabel).
	{"premiumto", 43, byLogin(func(u, p string) debrid.Service { return debrid.NewPremiumTo(u, p) })},
	{"proleech", 43, byLogin(func(u, p string) debrid.Service { return debrid.NewProLeech(u, p) })},
	{"rapidb", 43, byLogin(func(u, p string) debrid.Service { return debrid.NewRapidb(u, p) })},
	{"rapideo", 43, byLogin(func(u, p string) debrid.Service { return debrid.NewRapideo(u, p) })},
	{"rapids", 43, byLogin(func(u, p string) debrid.Service { return debrid.NewRapids(u, p) })},
	{"rpnet", 43, byLogin(func(u, p string) debrid.Service { return debrid.NewRPNet(u, p) })},
	{"tb7", 43, byLogin(func(u, p string) debrid.Service { return debrid.NewTb7(u, p) })},
	{"twojlimit", 43, byLogin(func(u, p string) debrid.Service { return debrid.NewTwojLimit(u, p) })},
	{"xt7", 43, byLogin(func(u, p string) debrid.Service { return debrid.NewXt7(u, p) })},
	{"zapisz", 43, byKey(func(k string) debrid.Service { return debrid.NewZapisz(k) })},
	{"simplypremium", 43, byKey(func(k string) debrid.Service { return debrid.NewSimplyPremium(k) })},
	{"storageportal", 43, byKey(func(k string) debrid.Service { return debrid.NewStoragePortal(k) })},
	{"uploadedpremiumlink", 43, byKey(func(k string) debrid.Service { return debrid.NewUploadedPremiumLink(k) })},
	{"zevera", 43, byKey(func(k string) debrid.Service { return debrid.NewZevera(k) })},
}

// byKey builds a service from an API key, or nil when there is none.
func byKey(build func(key string) debrid.Service) func(accounts.Credential) debrid.Service {
	return func(c accounts.Credential) debrid.Service {
		if c.APIKey == "" {
			return nil
		}
		return build(c.APIKey)
	}
}

// byLogin builds a service from both credential fields, or nil when one is
// missing.
func byLogin(build func(user, pass string) debrid.Service) func(accounts.Credential) debrid.Service {
	return func(c accounts.Credential) debrid.Service {
		if c.Username == "" || c.Password == "" {
			return nil
		}
		return build(c.Username, c.Password)
	}
}

// accountReader is a debrid client that can read an account's plan, expiry and
// traffic.
type accountReader interface {
	Account(context.Context) (debrid.AccountInfo, error)
}

// newDebridClient builds the client for a debrid service id, or nil for an
// unknown service or an unusable credential.
func newDebridClient(service string, c accounts.Credential) debrid.Service {
	for _, s := range debridServices {
		if s.id == service {
			return s.build(c)
		}
	}
	return nil
}

// mediaSiteDomains are streaming sites yt-dlp handles and some multihosters
// list as well. TorBox marks its own streaming entries, which knownMediaSites
// adds.
var mediaSiteDomains = []string{
	"youtube.com", "youtu.be", "m.youtube.com", "music.youtube.com",
	"soundcloud.com", "vimeo.com", "dailymotion.com", "twitch.tv",
	"bandcamp.com", "mixcloud.com",
}

// knownMediaSites is mediaSiteDomains plus the streaming sites TorBox lists:
// every host in its full list that is not one of its file hosters.
func knownMediaSites(torboxAll, torboxFileHosts map[string]bool) map[string]bool {
	out := map[string]bool{}
	for _, h := range mediaSiteDomains {
		out[h] = true
	}
	if len(torboxFileHosts) > 0 {
		for h := range torboxAll {
			if !torboxFileHosts[h] {
				out[h] = true
			}
		}
	}
	return out
}

// withoutHosts returns hosts minus drop, as a new set.
func withoutHosts(hosts, drop map[string]bool) map[string]bool {
	out := make(map[string]bool, len(hosts))
	for h := range hosts {
		if !drop[h] {
			out[h] = true
		}
	}
	return out
}

// torboxRoutingHosts returns the hosts the TorBox resolver claims: all of them
// without yt-dlp, only TorBox's file hosters with it. An empty fileOnly means
// the list could not be read, so it falls back to all rather than claiming
// nothing.
func torboxRoutingHosts(all, fileOnly map[string]bool, ytdlpRunning bool) map[string]bool {
	if !ytdlpRunning || len(fileOnly) == 0 {
		return all
	}
	return fileOnly
}

// credentialFor reads one account's secret. For the default account the
// catalogue's environment variable wins over the encrypted store, so a
// redeploy with a new value is never shadowed by a stale saved key. Whether
// the account is enabled is not considered here, so a disabled account still
// shows as configured.
func (a *App) credentialFor(svc accounts.Service, account string) accounts.Credential {
	if account == "" && svc.Env != "" {
		if v := os.Getenv(svc.Env); v != "" {
			return accounts.Credential{APIKey: v}
		}
	}
	cred, _ := a.Accounts.GetCredential(svc.ID, account)
	return cred
}

// routedCredential returns the default account's credential if it may route,
// or the zero credential when it is switched off or not configured.
func (a *App) routedCredential(service string) accounts.Credential {
	if !a.accountEnabled(service, "") {
		return accounts.Credential{}
	}
	svc, ok := accounts.Lookup(service)
	if !ok {
		return accounts.Credential{}
	}
	return a.credentialFor(svc, "")
}

// routedAccount is one account rewireBackends may build a backend for.
type routedAccount struct {
	account string
	cred    accounts.Credential
}

// routedAccounts lists every account of a service that may currently route,
// default first, then named accounts in AccountIDs' sorted order. Disabled
// accounts and accounts without a credential are left out. The order decides
// which key is tried first, so it must be stable across restarts.
func (a *App) routedAccounts(service string) []routedAccount {
	svc, ok := accounts.Lookup(service)
	if !ok {
		return nil
	}
	var out []routedAccount
	if cred := a.routedCredential(service); !cred.IsZero() {
		out = append(out, routedAccount{cred: cred})
	}
	for _, id := range a.Accounts.AccountIDs(service) {
		if !a.accountEnabled(service, id) {
			continue
		}
		if cred := a.credentialFor(svc, id); !cred.IsZero() {
			out = append(out, routedAccount{account: id, cred: cred})
		}
	}
	return out
}

// isDebridService reports whether a catalogue id belongs to accounts.GroupDebrid,
// the services that own resolver slots. It reads the catalogue so new services
// need no second list.
func isDebridService(service string) bool {
	svc, ok := accounts.Lookup(service)
	return ok && svc.Group == accounts.GroupDebrid
}

// accountSuffix names a non-default account in a log line and returns "" for
// the default account.
func accountSuffix(account string) string {
	if account == "" {
		return ""
	}
	return "/" + account
}

// debridRoutingHosts is replaced in tests so the wiring can be exercised
// without calling a real debrid API.
var debridRoutingHosts = (*App).fetchDebridHosts

// fetchDebridHosts returns a service's supported hosts through its HostCache:
// fresh on success, the last good set on a failure, never nil. A nil set would
// make the resolver claim nothing until the next restart.
func (a *App) fetchDebridHosts(svc debrid.Service) map[string]bool {
	cache := a.hostCacheFor(svc.ID(), svc.Hosts)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := cache.Refresh(ctx); err != nil {
		log.Printf("%s host list unavailable (%v); keeping the last good list (%d hosts)", svc.Label(), err, len(cache.Hosts()))
	}
	return cache.Hosts()
}

// torboxHosterDomains folds a Hosters() response into a set of lower-case
// domains without "www.". With hosterOnly it keeps only type:"hoster" entries
// and skips the "stream" ones (YouTube, Twitch and the like).
func torboxHosterDomains(hs []torbox.Hoster, hosterOnly bool) map[string]bool {
	set := map[string]bool{}
	add := func(d string) {
		d = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(d, "www.")))
		if d != "" {
			set[d] = true
		}
	}
	for _, h := range hs {
		if hosterOnly && h.Type != "hoster" {
			continue
		}
		add(h.Domain)
		for _, d := range h.Domains {
			add(d)
		}
	}
	return set
}

// fetchTorboxHosters is fetchDebridHosts for TorBox's client: every hoster's
// domains through the same keep-last-good cache.
func (a *App) fetchTorboxHosters(key string) map[string]bool {
	cache := a.hostCacheFor("torbox", func(ctx context.Context) (map[string]bool, error) {
		hs, err := torbox.NewClient(key).Hosters(ctx)
		if err != nil {
			return nil, err
		}
		return torboxHosterDomains(hs, false), nil
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := cache.Refresh(ctx); err != nil {
		log.Printf("TorBox hoster list unavailable (%v); keeping the last good list (%d hosts)", err, len(cache.Hosts()))
	}
	return cache.Hosts()
}

// fetchTorboxHosterOnlyHosts is fetchTorboxHosters limited to type:"hoster"
// entries. yt-dlp must be kept off only these, not off the streaming sites it
// exists to serve. It is a separate fetch and cache entry because HostCache
// stores one set per id, and the TorBox list is small.
func (a *App) fetchTorboxHosterOnlyHosts(key string) map[string]bool {
	cache := a.hostCacheFor("torbox-hoster-only", func(ctx context.Context) (map[string]bool, error) {
		hs, err := torbox.NewClient(key).Hosters(ctx)
		if err != nil {
			return nil, err
		}
		return torboxHosterDomains(hs, true), nil
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := cache.Refresh(ctx); err != nil {
		log.Printf("TorBox hoster-only list unavailable (%v); keeping the last good list (%d hosts)", err, len(cache.Hosts()))
	}
	return cache.Hosts()
}

// remotefsBackend returns the app's one remote-server backend. A rewire swaps
// only its logins, because a new backend would know none of the transfers the
// old one runs.
func (a *App) remotefsBackend(eng remotefs.Downloader) *remotefs.Backend {
	a.bmu.Lock()
	defer a.bmu.Unlock()
	if a.remotefs == nil {
		b := remotefs.NewBackend(nil, remotefs.Dialer{}, eng, a.dlDir, a.onUpdate)
		b.Dir = a.taskDir
		// These bytes bypass the metering proxy, so the backend reads the
		// limit in force itself.
		b.RateLimit = a.Throttle.Limit
		a.remotefs = b
	}
	return a.remotefs
}

// megaBackend returns the app's one MEGA backend, made on first use.
func (a *App) megaBackend() *mega.Backend {
	a.bmu.Lock()
	defer a.bmu.Unlock()
	if a.mega == nil {
		api := httpx.New(httpx.Options{Class: httpx.ClassHosters})
		transfer := httpx.New(httpx.Options{Class: httpx.ClassHosters, Timeout: httpx.NoTimeout})
		b := mega.NewBackend(mega.NewClient(mega.DefaultAPI, api), transfer, a.dlDir, a.onUpdate)
		b.Dir = a.taskDir
		b.RateLimit = a.Throttle.Limit
		a.mega = b
	}
	return a.mega
}

// fichierBackend returns the app's one 1fichier backend, made on first use.
func (a *App) fichierBackend(eng onefichier.Downloader) *onefichier.Backend {
	a.bmu.Lock()
	defer a.bmu.Unlock()
	if a.fichier == nil {
		c := onefichier.NewClient(onefichier.DefaultSite, httpx.New(httpx.Options{Class: httpx.ClassHosters, RefuseBrowserChecks: true}))
		b := onefichier.NewBackend(c, eng, a.onUpdate)
		b.Password = a.downloadPassword
		a.fichier = b
	}
	return a.fichier
}

// hosterClient is one of KnightLoader's own hoster clients: the resolver that
// claims its links and the backend that downloads them, sharing one client.
// A resolver that opens folders is a resolver.FolderLister as well.
type hosterClient struct {
	res interface {
		resolver.Resolver
		resolver.Inspector
	}
	be *hoster.Backend
}

// hosterClients returns the app's clients for Pixeldrain, Gofile, Mediafire,
// Krakenfiles, Workupload, Jumploads, ExtMatrix, VikingFile, Mixdrop,
// Streamtape, Sendspace, 4shared, Google Drive, Dropbox, OneDrive,
// WeTransfer, SwissTransfer, transfer.it, Yandex Disk, pCloud, iCloud Drive
// and the video sites built on Kernel Video Sharing, made on first use.
func (a *App) hosterClients(eng hoster.Downloader) map[string]hosterClient {
	a.bmu.Lock()
	defer a.bmu.Unlock()
	if a.hosters == nil {
		hc := a.hosterHTTP()
		pd := pixeldrain.NewClient(pixeldrain.DefaultAPI, hc)
		pd.Key = func() string { return a.hosterSecret("pixeldrain.com") }
		gf := gofile.NewClient(gofile.DefaultAPI, gofile.DefaultSite, hc)
		gf.Token = func() string { return a.hosterSecret("gofile.io") }
		mf := mediafire.NewClient(mediafire.DefaultSite, hc)
		kf := krakenfiles.NewClient(krakenfiles.DefaultSite, hc)
		wu := workupload.NewClient(workupload.DefaultSite, hc)
		em := extmatrix.NewClient(extmatrix.DefaultSite, extmatrix.DefaultAPI, hc)
		em.Key = func() string { return a.hosterSecret("extmatrix.com") }
		vf := vikingfile.NewClient(vikingfile.DefaultSite, hc)
		jl := jumploads.NewClient(jumploads.DefaultSite, hc)
		mdb := moddb.NewClient(moddb.DefaultSite, hc)
		md := mixdrop.NewClient(mixdrop.DefaultSite, hc)
		stp := streamtape.NewClient(streamtape.DefaultSite, hc)
		ss := sendspace.NewClient(sendspace.DefaultSite, hc)
		fs := fourshared.NewClient(fourshared.DefaultSite, hc)
		ff := filesfm.NewClient(filesfm.DefaultSite, filesfm.DefaultAPI, hc)
		nm := nexusmods.NewClient(nexusmods.DefaultAPI, hc)
		nm.Key = func() string { return a.hosterSecret(nexusmods.Site) }
		bh := buzzheavier.NewClient(buzzheavier.DefaultSite, hc)
		fast := fuckingfast.NewClient(fuckingfast.DefaultSite, hc)
		uh := uploadhaven.NewClient(uploadhaven.DefaultSite, hc)
		gd := googledrive.NewClient(googledrive.DefaultSites, hc)
		db := dropbox.NewClient(dropbox.DefaultSite, hc)
		od := onedrive.NewClient("", hc)
		wt := wetransfer.NewClient(wetransfer.DefaultSite, hc)
		st := swisstransfer.NewClient(swisstransfer.DefaultSite, hc)
		ti := transferit.NewClient(transferit.DefaultAPI, hc)
		tn := transfernow.NewClient(transfernow.DefaultSite, hc)
		fm := filemail.NewClient(filemail.DefaultAPI, hc)
		yd := yandexdisk.NewClient(yandexdisk.DefaultAPI, hc)
		pc := pcloud.NewClient(pcloud.DefaultAPI, pcloud.DefaultEUAPI, hc)
		ic := icloud.NewClient(icloud.DefaultAPI, hc)
		kv := kvs.NewClient(kvs.Sites, hc)
		a.hosters = map[string]hosterClient{
			pixeldrain.ResolverID:    {pixeldrain.Resolver{Client: pd}, a.hosterBackend("Pixeldrain", "pixeldrain.com", pd, eng)},
			gofile.ResolverID:        {gofile.Resolver{Client: gf}, a.hosterBackend("Gofile", "gofile.io", gf, eng)},
			mediafire.ResolverID:     {mediafire.Resolver{Client: mf}, a.hosterBackend("Mediafire", "mediafire.com", mf, eng)},
			krakenfiles.ResolverID:   {krakenfiles.Resolver{Client: kf}, a.hosterBackend("Krakenfiles", "krakenfiles.com", kf, eng)},
			workupload.ResolverID:    {workupload.Resolver{Client: wu}, a.hosterBackend("Workupload", "workupload.com", wu, eng)},
			extmatrix.ResolverID:     {extmatrix.Resolver{Client: em}, a.hosterBackend("ExtMatrix", "extmatrix.com", em, eng)},
			vikingfile.ResolverID:    {vikingfile.Resolver{Client: vf}, a.hosterBackend("VikingFile", "vikingfile.com", vf, eng)},
			jumploads.ResolverID:     {jumploads.Resolver{Client: jl}, a.hosterBackend("Jumploads", "jumploads.com", jl, eng)},
			moddb.ResolverID:         {moddb.Resolver{Client: mdb}, a.hosterBackend("ModDB", moddb.Host, mdb, eng)},
			mixdrop.ResolverID:       {mixdrop.Resolver{Client: md}, a.hosterBackend("Mixdrop", "mixdrop.ag", md, eng)},
			streamtape.ResolverID:    {streamtape.Resolver{Client: stp}, a.hosterBackend("Streamtape", "streamtape.com", stp, eng)},
			sendspace.ResolverID:     {sendspace.Resolver{Client: ss}, a.hosterBackend("Sendspace", "sendspace.com", ss, eng)},
			fourshared.ResolverID:    {fourshared.Resolver{Client: fs}, a.hosterBackend("4shared", fourshared.Site, fs, eng)},
			filesfm.ResolverID:       {filesfm.Resolver{Client: ff}, a.hosterBackend("Files.fm", "files.fm", ff, eng)},
			nexusmods.ResolverID:     {nexusmods.Resolver{Client: nm}, a.hosterBackend("Nexus Mods", nexusmods.Site, nm, eng)},
			buzzheavier.ResolverID:   {buzzheavier.Resolver{Client: bh}, a.hosterBackend("BuzzHeavier", buzzheavier.Site, bh, eng)},
			fuckingfast.ResolverID:   {fuckingfast.Resolver{Client: fast}, a.hosterBackend("FuckingFast", fuckingfast.Site, fast, eng)},
			uploadhaven.ResolverID:   {uploadhaven.Resolver{Client: uh}, a.hosterBackend("UploadHaven", uploadhaven.Site, uh, eng)},
			googledrive.ResolverID:   {googledrive.Resolver{Client: gd}, a.hosterBackend("Google Drive", "drive.google.com", gd, eng)},
			dropbox.ResolverID:       {dropbox.Resolver{Client: db}, a.hosterBackend("Dropbox", "dropbox.com", db, eng)},
			onedrive.ResolverID:      {onedrive.Resolver{Client: od}, a.hosterBackend("OneDrive", "onedrive.live.com", od, eng)},
			wetransfer.ResolverID:    {wetransfer.Resolver{Client: wt}, a.hosterBackend("WeTransfer", "wetransfer.com", wt, eng)},
			swisstransfer.ResolverID: {swisstransfer.Resolver{Client: st}, a.hosterBackend("SwissTransfer", "swisstransfer.com", st, eng)},
			transferit.ResolverID:    {transferit.Resolver{Client: ti}, a.hosterBackend("transfer.it", transferit.Site, ti, eng)},
			transfernow.ResolverID:   {transfernow.Resolver{Client: tn}, a.hosterBackend("TransferNow", "transfernow.net", tn, eng)},
			filemail.ResolverID:      {filemail.Resolver{Client: fm}, a.hosterBackend("Filemail", "filemail.com", fm, eng)},
			yandexdisk.ResolverID:    {yandexdisk.Resolver{Client: yd}, a.hosterBackend("Yandex Disk", yandexdisk.Site, yd, eng)},
			pcloud.ResolverID:        {pcloud.Resolver{Client: pc}, a.hosterBackend("pCloud", pcloud.Site, pc, eng)},
			icloud.ResolverID:        {icloud.Resolver{Client: ic}, a.hosterBackend("iCloud Drive", icloud.Site, ic, eng)},
			kvs.ResolverID:           {kvs.Resolver{Client: kv}, a.hosterBackend("Kernel Video Sharing", "kvs-demo.com", kv, eng)},
		}
		for _, s := range xfsapp.Sites {
			c := xfsapp.NewClient(s, s.Origin(), hc)
			a.hosters[s.ID] = hosterClient{xfsapp.Resolver{Client: c}, a.hosterBackend(s.Name, s.Host, c, eng)}
		}
	}
	return a.hosters
}

// hosterClientIDs are the resolver ids of hosterClients.
var hosterClientIDs = map[string]bool{
	pixeldrain.ResolverID: true, gofile.ResolverID: true, mediafire.ResolverID: true,
	krakenfiles.ResolverID: true, workupload.ResolverID: true, jumploads.ResolverID: true, extmatrix.ResolverID: true, vikingfile.ResolverID: true,
	mixdrop.ResolverID: true, streamtape.ResolverID: true, sendspace.ResolverID: true, filesfm.ResolverID: true, nexusmods.ResolverID: true,
	buzzheavier.ResolverID: true, fuckingfast.ResolverID: true, uploadhaven.ResolverID: true,
	googledrive.ResolverID: true, dropbox.ResolverID: true, onedrive.ResolverID: true,
	wetransfer.ResolverID: true, swisstransfer.ResolverID: true, yandexdisk.ResolverID: true, icloud.ResolverID: true,
	pcloud.ResolverID: true, transferit.ResolverID: true, fourshared.ResolverID: true,
	transfernow.ResolverID: true,
	moddb.ResolverID: true, filemail.ResolverID: true,
	kvs.ResolverID: true,
}

func init() {
	for _, s := range xfsapp.Sites {
		hosterClientIDs[s.ID] = true
	}
}

// hosterClientID reports whether id is the resolver id of one of hosterClients.
func hosterClientID(id string) bool { return hosterClientIDs[id] }

// hosterBackend downloads for the hoster at host, whose captchas go the way
// every own client's do.
func (a *App) hosterBackend(name, host string, u hoster.Unlocker, eng hoster.Downloader) *hoster.Backend {
	b := hoster.NewBackend(name, u, eng, a.onUpdate)
	b.Password = a.downloadPassword
	b.Solve = a.solveFor(host)
	return b
}

// hosterSecret is the password of the switched-on hoster login stored for
// host or one of its other domains, "" for none. Pixeldrain and Gofile take
// an API key there, as JDownloader does.
func (a *App) hosterSecret(host string) string {
	store := hosterauth.NewStore(a.Accounts)
	for _, h := range store.Hosts() {
		if hostalias.Canonical(h) != host || !a.accountEnabled(hosterauth.Service, h) {
			continue
		}
		if cred, err := store.Get(h); err == nil && cred.Password != "" {
			return cred.Password
		}
	}
	return ""
}

// downloadPassword is the password a task's hoster page asks for, "" for
// none.
func (a *App) downloadPassword(taskID string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if t := a.tasks[taskID]; t != nil {
		return t.DownloadPassword
	}
	return ""
}

// remotefsLogins returns the host-to-login snapshot for the remote-server
// resolver and backend. Accounts of the "remotefs" service are keyed by host
// name, lower-cased here since host names are case-insensitive. Disabled
// accounts are skipped, which also stops their https:// links being claimed.
func (a *App) remotefsLogins() remotefs.Logins {
	out := remotefs.Logins{}
	svc := "remotefs"
	for _, host := range a.Accounts.AccountIDs(svc) {
		if !a.accountEnabled(svc, host) {
			continue
		}
		cred, err := a.Accounts.GetCredential(svc, host)
		if err != nil || cred.IsZero() {
			continue
		}
		out[strings.ToLower(strings.TrimSpace(host))] = remotefs.Login{
			Username: cred.Username,
			Password: cred.Password,
		}
	}
	return out
}

// knownHostsPath is where accepted SSH host keys are kept, beside
// accounts.json. It is not ~/.ssh/known_hosts: the container user has no
// useful home, and the app should not edit a person's ssh configuration.
func (a *App) knownHostsPath() string {
	return filepath.Join(filepath.Dir(a.dlDir), "known_hosts")
}

// Routing host lists are cached in host_cache.json beside accounts.json. They
// are public information, so the file is plain JSON.

// hostCacheEntry is one service's last good routing host set, as stored.
type hostCacheEntry struct {
	Hosts     []string  `json:"hosts"`
	FetchedAt time.Time `json:"fetchedAt"`
}

// hostCacheMu serialises read-modify-writes of host_cache.json.
var hostCacheMu sync.Mutex

// hostCachePath is derived from dlDir, since accounts.Store keeps its own
// directory private.
func (a *App) hostCachePath() string {
	return filepath.Join(filepath.Dir(a.dlDir), "host_cache.json")
}

func (a *App) loadHostCacheFileLocked() map[string]hostCacheEntry {
	m := map[string]hostCacheEntry{}
	if b, err := os.ReadFile(a.hostCachePath()); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

func (a *App) saveHostCacheFileLocked(m map[string]hostCacheEntry) {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(a.hostCachePath(), b, 0o600)
}

// loadHostCacheEntry is a HostCache Load hook: the last successfully fetched
// set, or ok=false for a service that never succeeded (see
// resolver.HostCache.Load).
func (a *App) loadHostCacheEntry(serviceID string) (map[string]bool, time.Time, bool) {
	hostCacheMu.Lock()
	e, ok := a.loadHostCacheFileLocked()[serviceID]
	hostCacheMu.Unlock()
	if !ok || len(e.Hosts) == 0 {
		return nil, time.Time{}, false
	}
	set := make(map[string]bool, len(e.Hosts))
	for _, h := range e.Hosts {
		set[h] = true
	}
	return set, e.FetchedAt, true
}

// saveHostCacheEntry is a HostCache Save hook, called only after a successful
// fetch.
func (a *App) saveHostCacheEntry(serviceID string, hosts map[string]bool, fetchedAt time.Time) {
	list := make([]string, 0, len(hosts))
	for h := range hosts {
		list = append(list, h)
	}
	sort.Strings(list)
	hostCacheMu.Lock()
	m := a.loadHostCacheFileLocked()
	m[serviceID] = hostCacheEntry{Hosts: list, FetchedAt: fetchedAt}
	a.saveHostCacheFileLocked(m)
	hostCacheMu.Unlock()
}

// hostCacheFor builds a HostCache backed by serviceID's entry in
// host_cache.json. It is rebuilt on every rewire; Load reseeds it from disk,
// which is what keeps the last good list across rewires.
func (a *App) hostCacheFor(serviceID string, fetch func(context.Context) (map[string]bool, error)) *resolver.HostCache {
	return &resolver.HostCache{
		Fetch: fetch,
		Load:  func() (map[string]bool, time.Time, bool) { return a.loadHostCacheEntry(serviceID) },
		Save:  func(hosts map[string]bool, at time.Time) { a.saveHostCacheEntry(serviceID, hosts, at) },
	}
}

// hostRefreshInterval is how often the routing host lists refresh on their
// own, besides every account change. Supported hosts change over weeks, and
// polling paid APIs often earns rate limits.
const hostRefreshInterval = 6 * time.Hour

// hostRefreshAttempted is when rewireBackends last ran, for any reason, keyed
// by *App. HostCache.FetchedAt only moves on success, so gating on it would
// retry a failing service every minute.
var (
	hostRefreshMu        sync.Mutex
	hostRefreshAttempted = map[*App]time.Time{}
)

// refreshHostListsIfDue reruns rewireBackends once hostRefreshInterval has
// passed since the last attempt. It is called from sweep on the upkeep ticker
// and costs one map read when not due.
func (a *App) refreshHostListsIfDue() {
	hostRefreshMu.Lock()
	last, ok := hostRefreshAttempted[a]
	hostRefreshMu.Unlock()
	if ok && time.Since(last) < hostRefreshInterval {
		return
	}
	a.rewireBackends()
}

// Enabled and Label are not secrets, and accounts.Store only seals
// credentials, so they live in account_meta.json beside accounts.json. The
// file is small and read whole, never on a hot path.

// acctMeta is one account's non-secret metadata.
type acctMeta struct {
	// Enabled counts as true when the account has no entry at all (see
	// accountEnabled), so accounts that never had metadata keep routing.
	Enabled bool   `json:"enabled"`
	Label   string `json:"label,omitempty"`
}

// acctMetaMu serialises read-modify-writes of account_meta.json.
var acctMetaMu sync.Mutex

// acctMetaPath is derived from dlDir, since accounts.Store keeps its own
// directory private.
func (a *App) acctMetaPath() string {
	return filepath.Join(filepath.Dir(a.dlDir), "account_meta.json")
}

func (a *App) loadAcctMetaLocked() map[string]acctMeta {
	m := map[string]acctMeta{}
	if b, err := os.ReadFile(a.acctMetaPath()); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

func (a *App) saveAcctMetaLocked(m map[string]acctMeta) {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(a.acctMetaPath(), b, 0o600)
}

// metaKey mirrors accounts.Store's key shape (service, or service+NUL+account)
// so both files address a pair the same way. It is also AccountState.ID.
func metaKey(service, account string) string {
	if account == "" {
		return service
	}
	return service + "\x00" + account
}

// accountEnabled reports whether one account is switched on, true when nothing
// was ever recorded.
func (a *App) accountEnabled(service, account string) bool {
	acctMetaMu.Lock()
	defer acctMetaMu.Unlock()
	meta, ok := a.loadAcctMetaLocked()[metaKey(service, account)]
	if !ok {
		return true
	}
	return meta.Enabled
}

// accountLabel returns the display label set for one account, or "".
func (a *App) accountLabel(service, account string) string {
	acctMetaMu.Lock()
	defer acctMetaMu.Unlock()
	return a.loadAcctMetaLocked()[metaKey(service, account)].Label
}

// SetAccountEnabled stores whether one account routes and rewires the backends
// so it applies at once. It works for environment-supplied credentials too.
func (a *App) SetAccountEnabled(service, account string, enabled bool) {
	a.setAccountEnabledQuiet(service, account, enabled)
	a.rewireBackends()
}

// setAccountEnabledQuiet stores the switch without rewiring, for a caller
// that writes several accounts and rewires once at the end.
func (a *App) setAccountEnabledQuiet(service, account string, enabled bool) {
	acctMetaMu.Lock()
	defer acctMetaMu.Unlock()
	m := a.loadAcctMetaLocked()
	key := metaKey(service, account)
	meta := m[key]
	meta.Enabled = enabled
	m[key] = meta
	a.saveAcctMetaLocked(m)
}

// SetAccountLabel stores one account's display label. It never rewires, so a
// rename cannot interrupt routing.
func (a *App) SetAccountLabel(service, account, label string) {
	acctMetaMu.Lock()
	defer acctMetaMu.Unlock()
	m := a.loadAcctMetaLocked()
	key := metaKey(service, account)
	meta, ok := m[key]
	if !ok {
		meta.Enabled = true
	}
	meta.Label = label
	m[key] = meta
	a.saveAcctMetaLocked(m)
}

// deleteAccountMeta removes an account's metadata when its credential is
// cleared, so an old state does not resurface if the id is reused.
func (a *App) deleteAccountMeta(service, account string) {
	acctMetaMu.Lock()
	defer acctMetaMu.Unlock()
	m := a.loadAcctMetaLocked()
	delete(m, metaKey(service, account))
	a.saveAcctMetaLocked(m)
}

// Tier, traffic and expiry come from a background ticker and are only ever
// read from its cache. refreshOneAccountHealth is the single place that asks
// the services, so a page load never waits on a slow debrid API.

// TrafficState is one account's traffic allowance as last read (see
// debrid.TrafficInfo and torbox.TrafficInfo). Readers check Unlimited first:
// Used and Limit are zero then, and 0 of 0 would render as "out of traffic".
type TrafficState struct {
	Used      int64 `json:"used"`
	Limit     int64 `json:"limit"`
	Unlimited bool  `json:"unlimited"`
	// UsedPercent is the spent share, 0-100, for services that report a
	// fraction rather than bytes (Premiumize, Debrid-Link). It is only
	// meaningful with PercentKnown, since 0 is a real reading.
	UsedPercent float64 `json:"usedPercent,omitempty"`
	// PercentKnown says whether the service reported UsedPercent at all.
	PercentKnown bool `json:"percentKnown,omitempty"`
	// ResetsAt is RFC3339, or "" when the service does not say when traffic
	// resets (only Debrid-Link does).
	ResetsAt string `json:"resetsAt,omitempty"`
}

// AccountHealth is the ticker's cached reading for one account. A missing
// entry is reported as tier "unknown", never as a zero value, so an unchecked
// account is not shown as free.
type AccountHealth struct {
	Tier    string       `json:"tier"`
	Traffic TrafficState `json:"traffic"`
	// Expiry is RFC3339, or "" when nothing expires or nothing was read yet.
	Expiry    string    `json:"expiry,omitempty"`
	FetchedAt time.Time `json:"fetchedAt"`
}

// accountHealthByApp holds each App's health cache. It is keyed by pointer so
// test Apps never share a cache, and accountHealthLoop removes its entry on
// exit so a reused address starts clean.
var (
	accountHealthMu    sync.Mutex
	accountHealthByApp = map[*App]*accountHealthState{}
)

// accountHealthState is one App's health cache and the guard that starts its
// ticker once, however often rewireBackends runs.
type accountHealthState struct {
	startOnce sync.Once

	mu   sync.RWMutex
	rows map[string]AccountHealth // keyed by metaKey(service, account)
}

// healthState returns this App's health cache, creating it and starting its
// ticker on the first call.
func (a *App) healthState() *accountHealthState {
	accountHealthMu.Lock()
	st, ok := accountHealthByApp[a]
	if !ok {
		st = &accountHealthState{rows: map[string]AccountHealth{}}
		accountHealthByApp[a] = st
	}
	accountHealthMu.Unlock()
	st.startOnce.Do(func() { a.spawn(a.accountHealthLoop) })
	return st
}

// tierUnknown is the tier of an account nothing has read yet, as opposed to a
// plan name a provider chose.
const tierUnknown = "unknown"

// accountHealth reads the cache, answering tier "unknown" for an account no
// sweep has read yet.
func (a *App) accountHealth(service, account string) AccountHealth {
	st := a.healthState()
	st.mu.RLock()
	defer st.mu.RUnlock()
	if h, ok := st.rows[metaKey(service, account)]; ok {
		return h
	}
	return AccountHealth{Tier: tierUnknown}
}

// fillHealth copies the cached reading onto a row. accountRow and TestAccount
// both use it, so every row for an account carries the same answer.
func (a *App) fillHealth(st *AccountState) {
	h := a.accountHealth(st.Service, st.Account)
	st.Tier = h.Tier
	st.Traffic = h.Traffic
	st.Expiry = h.Expiry
	st.TrafficLeft = fmtTrafficLeft(h.Traffic)
	// A successful reading is a check too, so the row should not say "not
	// checked" beside its numbers. An existing Detail, such as an error from
	// TestAccount's live check, is kept.
	if h.Tier != "" && h.Tier != tierUnknown && st.Detail == "" {
		st.OK, st.Detail = true, "credential accepted"
	}
}

// fmtTrafficLeft formats the TrafficLeft column, which the page prints
// verbatim: digits, a unit or "∞", never a sentence. "" means not fetched yet.
func fmtTrafficLeft(t TrafficState) string {
	if t.Unlimited {
		return "∞"
	}
	if t.Limit > 0 {
		remaining := t.Limit - t.Used
		if remaining < 0 {
			remaining = 0
		}
		return bytesize.Text(remaining)
	}
	// Services that meter in percent show what is left, rounded down so 99.6%
	// spent reads "0 %".
	if t.PercentKnown {
		left := 100 - t.UsedPercent
		if left < 0 {
			left = 0
		}
		return fmt.Sprintf("%d %%", int(left))
	}
	return ""
}

// accountHealthInterval is how often the ticker rereads every enabled
// account. Tier and expiry change over days, traffic over hours.
var accountHealthInterval = 15 * time.Minute

// accountHealthTimeout bounds one service's call, so one unreachable service
// cannot stall the sweep for the others.
const accountHealthTimeout = 15 * time.Second

// StartAccountHealthNow runs one sweep right away. Without it the accounts
// page shows no tier or traffic until the first tick, fifteen minutes after
// start. It is called from main rather than New, because tests build Apps with
// New and a sweep is a real API call.
func (a *App) StartAccountHealthNow() {
	a.spawn(a.refreshAccountHealth)
}

// accountHealthLoop is the ticker. It does no work before the first tick, so
// the Apps tests build never call a real debrid API in the background.
func (a *App) accountHealthLoop() {
	defer func() {
		accountHealthMu.Lock()
		delete(accountHealthByApp, a)
		accountHealthMu.Unlock()
	}()
	tick := time.NewTicker(accountHealthInterval)
	defer tick.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-tick.C:
			a.refreshAccountHealth()
		}
	}
}

// refreshAccountHealth is one sweep over every service's default and named
// accounts, one after another; it runs off every request path.
func (a *App) refreshAccountHealth() {
	st := a.healthState()
	for _, svc := range accounts.Catalogue {
		a.refreshOneAccountHealth(st, svc, "")
		for _, id := range a.Accounts.AccountIDs(svc.ID) {
			a.refreshOneAccountHealth(st, svc, id)
		}
	}
}

// refreshOneAccountHealth reads one account's tier, traffic and expiry into
// the cache. It is the only writer of accountHealthState.rows. Disabled or
// unconfigured accounts are skipped, but their last reading is kept.
func (a *App) refreshOneAccountHealth(st *accountHealthState, svc accounts.Service, account string) {
	if !a.accountEnabled(svc.ID, account) {
		return
	}
	cred := a.credentialFor(svc, account)
	if cred.IsZero() {
		return
	}
	ctx, cancel := context.WithTimeout(a.ctx, accountHealthTimeout)
	defer cancel()
	health, ok, err := accountInfoFetcher(ctx, svc.ID, cred)
	if !ok {
		return // the service offers no health reading
	}
	if err != nil {
		// The last good reading stays; one failed request says nothing about
		// the account.
		log.Printf("%s account health unavailable (%v); keeping the last reading", svc.Label, err)
		return
	}
	st.mu.Lock()
	prev, had := st.rows[metaKey(svc.ID, account)]
	st.rows[metaKey(svc.ID, account)] = health
	st.mu.Unlock()
	// Both readings, so the trigger fires on the crossing rather than on the
	// state (see fireAccountExpiry). Outside st.mu, since subscribers run on
	// this goroutine.
	a.fireAccountExpiry(svc.ID, account, prev, had, health)
}

// accountInfoFetcher is replaced in a test that proves page reads never make
// a live call.
var accountInfoFetcher = fetchAccountInfoLive

// fetchAccountInfoLive asks a service for an account's tier, traffic and
// expiry. ok is false for services that offer no such reading, which the
// caller treats as nothing to update rather than an error.
func fetchAccountInfoLive(ctx context.Context, service string, cred accounts.Credential) (health AccountHealth, ok bool, err error) {
	switch service {
	case "torbox":
		info, err := torbox.NewClient(cred.APIKey).Account(ctx)
		if err != nil {
			return AccountHealth{}, true, err
		}
		return AccountHealth{
			Tier:      info.Tier,
			Traffic:   TrafficState{Used: info.Traffic.UsedBytes, Limit: info.Traffic.LimitBytes, Unlimited: info.Traffic.Unlimited},
			Expiry:    formatExpiry(info.ExpiresAt),
			FetchedAt: time.Now(),
		}, true, nil
	default:
		// A service without an account endpoint, such as Offcloud, has nothing
		// to read here; Refresh still confirms its key through checkCredential.
		r, reads := newDebridClient(service, cred).(accountReader)
		if !reads {
			return AccountHealth{}, false, nil
		}
		info, err := r.Account(ctx)
		if err != nil {
			return AccountHealth{}, true, err
		}
		return healthFromDebrid(info), true, nil
	}
}

// healthFromDebrid converts a debrid.AccountInfo into the cache's shape.
func healthFromDebrid(info debrid.AccountInfo) AccountHealth {
	return AccountHealth{
		Tier: info.Tier,
		Traffic: TrafficState{
			Used:         info.Traffic.UsedBytes,
			Limit:        info.Traffic.LimitBytes,
			Unlimited:    info.Traffic.Unlimited,
			UsedPercent:  info.Traffic.UsedPercent,
			PercentKnown: info.Traffic.PercentKnown,
			ResetsAt:     formatExpiry(info.Traffic.ResetsAt),
		},
		Expiry:    formatExpiry(info.ExpiresAt),
		FetchedAt: time.Now(),
	}
}

// formatExpiry returns t as RFC3339, or "" for the zero time. The browser
// formats it in the reader's locale.
func formatExpiry(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// AccountState is one row of the accounts page: one configured account, never
// its secret.
type AccountState struct {
	// ID is what the client sends back to act on the row (see metaKey).
	ID      string `json:"id"`
	Service string `json:"service"` // catalogue id: accounts.Lookup(Service)
	Account string `json:"account"` // "" for a service's default account
	// Label is the chosen label, else the account id, else "" for an unnamed
	// default account. The service's own name is a separate column.
	Label   string `json:"label"`
	Enabled bool   `json:"enabled"`

	Configured bool `json:"configured"`
	// FromEnv and EnvVar explain why a credential is read-only on the page.
	FromEnv bool   `json:"fromEnv"`
	EnvVar  string `json:"envVar,omitempty"`

	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
	Hosts  int    `json:"hosts"` // supported hosters the service reports, once tested
	// HostsFetchedAt is when the routing host list was last fetched
	// successfully, RFC3339 or "". Hosts is the count from the last manual
	// check; this can be older if the service has failed since.
	HostsFetchedAt string `json:"hostsFetchedAt,omitempty"`

	// Tier, Traffic, Expiry and TrafficLeft are the ticker's cached reading
	// (see fillHealth), never fetched for this request.
	//
	// Tier defaults to "unknown", never "free", so an unchecked account is not
	// shown as free.
	Tier string `json:"tier"`
	// Traffic's zero value means no data, not 0% used.
	Traffic TrafficState `json:"traffic"`
	// Expiry and TrafficLeft are empty until fetched. Expiry is RFC3339;
	// TrafficLeft is preformatted for a plain-text column (see fmtTrafficLeft).
	Expiry      string `json:"expiry,omitempty"`
	TrafficLeft string `json:"trafficLeft,omitempty"`

	// Paused is every bench running on the account (see accountPauses).
	Paused []AccountPause `json:"paused,omitempty"`
}

// AccountStates lists every configured account, stored or from the
// environment. Services without a configured account have no row.
func (a *App) AccountStates() []AccountState {
	var out []AccountState
	for _, svc := range accounts.Catalogue {
		if row, ok := a.accountRow(svc, ""); ok {
			out = append(out, row)
		}
		for _, id := range a.Accounts.AccountIDs(svc.ID) {
			if row, ok := a.accountRow(svc, id); ok {
				out = append(out, row)
			}
		}
	}
	return out
}

// accountRow builds the row for (svc, account), or false when nothing is
// configured there. The environment is checked first for the default account,
// as credentialFor does.
func (a *App) accountRow(svc accounts.Service, account string) (AccountState, bool) {
	st := AccountState{
		ID: metaKey(svc.ID, account), Service: svc.ID, Account: account,
		Label: account, Enabled: a.accountEnabled(svc.ID, account),
	}
	if lbl := a.accountLabel(svc.ID, account); lbl != "" {
		st.Label = lbl
	}
	if account == "" && svc.Env != "" {
		if v := os.Getenv(svc.Env); v != "" {
			st.Configured, st.FromEnv, st.EnvVar = true, true, svc.Env
		}
	}
	if !st.Configured {
		cred, err := a.Accounts.GetCredential(svc.ID, account)
		if err != nil || cred.IsZero() {
			return st, false
		}
		st.Configured = true
	}
	a.fillHealth(&st)
	st.HostsFetchedAt = a.hostsFetchedAtField(svc.ID)
	st.Paused = a.accountPauses(svc.ID, account)
	return st, true
}

// hostsFetchedAtField returns when serviceID's routing host list was last
// fetched, RFC3339 or "". It is a local read.
func (a *App) hostsFetchedAtField(serviceID string) string {
	_, at, ok := a.loadHostCacheEntry(serviceID)
	if !ok {
		return ""
	}
	return formatExpiry(at)
}

// SetAccountCredential stores, or with a zero Credential clears, one account's
// secret and rewires the backends at once. Clearing also drops the account's
// metadata.
func (a *App) SetAccountCredential(service, account string, cred accounts.Credential) error {
	if err := a.Accounts.SetCredential(service, account, cred); err != nil {
		return err
	}
	if cred.IsZero() {
		a.deleteAccountMeta(service, account)
	}
	// A new credential starts without the old one's health verdict.
	a.acctHealthTracker().Reset(service, account)
	a.rewireBackends()
	return nil
}

// errCheckedOnDownload answers a check of a login to the user's own server.
// The account names the host but not whether it speaks FTP, SFTP or WebDAV,
// so only a download from it can tell whether the login works.
var errCheckedOnDownload = errors.New("accounts: a login to your own server is checked when a download from it starts")

// checkCredential asks a service whether cred works, storing nothing. It backs
// both VerifyCredential and TestAccount. A captcha solver is asked for its
// balance, which costs nothing, and unlocks no hosts.
func checkCredential(ctx context.Context, service string, cred accounts.Credential) (ok bool, hosts int, err error) {
	if s, known := accounts.Lookup(service); known && s.Group == accounts.GroupRemoteServer {
		return false, 0, errCheckedOnDownload
	}
	if s := captchaSolverFor(service, cred); s != nil {
		if _, err := s.Balance(ctx); err != nil {
			return false, 0, err
		}
		return true, 0, nil
	}
	switch service {
	case "torbox":
		list, err := torbox.NewClient(cred.APIKey).Hosters(ctx)
		if err != nil {
			return false, 0, err
		}
		set := map[string]bool{}
		for _, h := range list {
			for _, d := range h.Domains {
				set[d] = true
			}
		}
		return true, len(set), nil
	default:
		svc := newDebridClient(service, cred)
		if svc == nil {
			if _, known := accounts.Lookup(service); known {
				return false, 0, errors.New("accounts: the credential for " + service + " is incomplete")
			}
			return false, 0, errors.New("accounts: unknown service " + service)
		}
		// Some host lists answer without an account, so the credential is proved
		// first: by the service's login, or else by its account details.
		switch proof := svc.(type) {
		case interface{ Authenticate(context.Context) error }:
			if err := proof.Authenticate(ctx); err != nil {
				return false, 0, err
			}
		case accountReader:
			if _, err := proof.Account(ctx); err != nil {
				return false, 0, err
			}
		}
		hosts, err := svc.Hosts(ctx)
		if err != nil {
			return false, 0, err
		}
		return true, len(hosts), nil
	}
}

// VerifyCredential checks a credential before it is saved, so a typo shows up
// in the dialog. The caller decides whether a failure blocks saving.
func (a *App) VerifyCredential(service string, cred accounts.Credential) (ok bool, hosts int, detail string) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	ok, hosts, err := checkCredential(ctx, service, cred)
	if err != nil {
		return false, 0, err.Error()
	}
	return true, hosts, "credential accepted"
}

// TestAccount rechecks a stored account against its service: the per-row
// Refresh. It changes no routing and does not touch the ticker's cache, but
// feeds the result into the account health tracker.
func (a *App) TestAccount(service, account string) AccountState {
	svc, known := accounts.Lookup(service)
	st := AccountState{
		ID: metaKey(service, account), Service: service, Account: account,
		Label: account, Enabled: a.accountEnabled(service, account),
	}
	if lbl := a.accountLabel(service, account); lbl != "" {
		st.Label = lbl
	}
	a.fillHealth(&st)
	st.HostsFetchedAt = a.hostsFetchedAtField(service)
	if !known {
		st.Detail = "unknown service"
		return st
	}
	cred := a.credentialFor(svc, account)
	if cred.IsZero() {
		st.Detail = "no credential stored"
		return st
	}
	st.Configured = true
	if account == "" && svc.Env != "" && os.Getenv(svc.Env) != "" {
		st.FromEnv, st.EnvVar = true, svc.Env
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	ok, hosts, err := probeCredential(ctx, service, cred)
	if errors.Is(err, errCheckedOnDownload) {
		st.Detail = err.Error()
		return st
	}
	if err != nil {
		st.Detail = err.Error()
		a.reportAccountFailure(service, account, classify(failure{err: err, text: err.Error()}), err.Error())
		return st
	}
	a.reportAccountSuccess(service, account)
	// A person asked for this check, so it is also the way to try a benched
	// account at once: a volume bench, a hoster's included, ends with it.
	a.mu.Lock()
	a.liftSiteBenchesLocked(service)
	a.dispatchLocked()
	a.mu.Unlock()
	st.OK, st.Hosts, st.Detail = ok, hosts, "credential accepted"
	st.Paused = a.accountPauses(service, account)
	return st
}

// AccountPause is one bench of an account as the accounts page shows it: why
// routing passes the account over, for which hoster and until when.
type AccountPause struct {
	// Volume is a used-up download volume. Otherwise the service failed, or
	// switched the hoster off, and Detail says how.
	Volume bool `json:"volume,omitempty"`
	// Host is the hoster the bench covers, "" for every hoster.
	Host string `json:"host,omitempty"`
	// Until is RFC3339.
	Until  string `json:"until"`
	Detail string `json:"detail,omitempty"`
}

// accountPauses lists the benches running on an account: the account's own,
// and the service's for single hosters, which every account of it shares.
func (a *App) accountPauses(service, account string) []AccountPause {
	now := time.Now()
	var out []AccountPause
	if rec := a.acctHealthTracker().Get(service, account); rec.State == accounts.HealthTempDisabled && rec.BenchedUntil.After(now) {
		out = append(out, AccountPause{Volume: rec.Volume, Until: rec.BenchedUntil.UTC().Format(time.RFC3339), Detail: rec.Detail})
	}
	a.mu.Lock()
	for k, ban := range a.siteBench {
		if k.service == service && ban.until.After(now) {
			out = append(out, AccountPause{Volume: ban.volume, Host: k.site, Until: ban.until.UTC().Format(time.RFC3339)})
		}
	}
	a.mu.Unlock()
	slices.SortFunc(out, func(x, y AccountPause) int { return strings.Compare(x.Host, y.Host) })
	return out
}

// JDStatus is what the interface shows for the headless-JD sidecar. JD is not
// an account: KL_JD is a URL, not a secret.
type JDStatus struct {
	Configured bool `json:"configured"`
	Reachable  bool `json:"reachable"`
	// Version is JDownloader's revision number (see jd.Client.Version), 0 when
	// not reachable.
	Version int64  `json:"version,omitempty"`
	Detail  string `json:"detail,omitempty"`
	// Setup is one of the JDSetup values while the desktop build's own JD is
	// not configured, "" when nothing is known. SetupDone and SetupTotal count
	// the Java runtime's download meanwhile.
	Setup      string `json:"setup,omitempty"`
	SetupDone  int64  `json:"setupDone,omitempty"`
	SetupTotal int64  `json:"setupTotal,omitempty"`
	// Runtime is the Java runtime the desktop build fetched for JD, nil where
	// JD runs on a Java of its own.
	Runtime *jre.Record `json:"runtime,omitempty"`
	// RuntimeUpdate is the newer Java runtime the weekly question found and
	// JD does not run on yet (see App.autoUpdateJava).
	RuntimeUpdate string `json:"runtimeUpdate,omitempty"`
	// UpdateWaits is whether the automatic question found an update JD has
	// not installed yet (see App.autoUpdateJD).
	UpdateWaits bool `json:"updateWaits,omitempty"`
}

// UseJD points everything that talks to JDownloader at base and wires the
// backend for it. It is for a JD that answered only after New, such as the
// desktop app's own, which starts in the background.
func (a *App) UseJD(base string) {
	_ = os.Setenv("KL_JD", base)
	a.clearJDSetup()
	a.rewireBackends()
}

// JDStatus asks the sidecar live, so an unreachable JD shows up at once. It
// uses a fresh jd.Client because the backend interface has no Version method.
func (a *App) JDStatus() JDStatus {
	var st JDStatus
	st.Runtime, _ = jre.Load(a.DataDir)
	st.RuntimeUpdate = a.javaUpdateWaits()
	base := os.Getenv("KL_JD")
	if base == "" {
		a.jdSetupStatus(&st)
		return st
	}
	st.Configured = true
	c := jd.NewClient(base)
	if err := c.Ping(); err != nil {
		st.Detail = err.Error()
		return st
	}
	st.Reachable = true
	st.UpdateWaits = a.jdUpdateWaits.Load()
	v, err := c.Version()
	if err != nil {
		st.Detail = err.Error()
		return st
	}
	st.Version = v
	return st
}

// linkBackend builds the backend that unlocks svc's hoster links for the
// account in slot and hands them to eng. It carries on with the links the
// slot's previous backend handed on.
func (a *App) linkBackend(slot string, svc debrid.Service, eng debrid.Downloader) *debrid.Backend {
	return debrid.NewBackend(svc, eng, a.debridHandovers.of(slot, debrid.NewHandovers), a.onUpdate)
}

// perSlot keeps one *T for every account slot, made on first use, so the
// backend a rewire builds for a slot shares it with the one it replaces. Its
// zero value is ready to use.
type perSlot[T any] struct {
	mu     sync.Mutex
	bySlot map[string]*T
}

func (p *perSlot[T]) of(slot string, fresh func() *T) *T {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.bySlot == nil {
		p.bySlot = map[string]*T{}
	}
	v := p.bySlot[slot]
	if v == nil {
		v = fresh()
		p.bySlot[slot] = v
	}
	return v
}
