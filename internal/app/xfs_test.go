package app

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/captcha"
	"github.com/junkerderprovinz/knightloader/internal/confirm"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hosterauth"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/ddownload"
	"github.com/junkerderprovinz/knightloader/internal/resolver/ddownload/ddltest"
	"github.com/junkerderprovinz/knightloader/internal/resolver/debrid"
	"github.com/junkerderprovinz/knightloader/internal/resolver/jd"
	"github.com/junkerderprovinz/knightloader/internal/resolver/katfile"
	"github.com/junkerderprovinz/knightloader/internal/resolver/sendnow"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs/xfstest"
	"github.com/junkerderprovinz/knightloader/internal/settings"
	"github.com/junkerderprovinz/knightloader/internal/sitelogin"
)

// useDdownload points the app's ddownload client at srv.
func useDdownload(a *App, srv *ddltest.Server) *xfs.Backend {
	return useXFS(a, ddownload.Site, srv.URL, srv.Client())
}

// useXFS points the app's client for site at the server at base.
func useXFS(a *App, site *xfs.Site, base string, hc *http.Client) *xfs.Backend {
	b := a.newXFSBackend(xfs.NewClient(site, base, hc), engineHandoff{a.Engine, a})
	a.bmu.Lock()
	if a.xfsBackends == nil {
		a.xfsBackends = map[string]*xfs.Backend{}
	}
	a.xfsBackends[site.ID] = b
	a.bmu.Unlock()
	a.Registry.Register(xfs.Resolver{Site: site, Client: b.Client(), Premium: b.Premium})
	return b
}

// answerTurnstile waits for the Turnstile check ddownload shows on pageURL to
// reach the captcha prompts, answers it there and returns it.
func answerTurnstile(t *testing.T, a *App, pageURL string) captcha.Challenge {
	t.Helper()
	var c captcha.Challenge
	waitFor(t, "the captcha reaching the prompts", func() bool {
		for _, ch := range a.CaptchaChallenges() {
			if w, ok := ch.Payload.(*captcha.WidgetPayload); ok && w.SiteURL == pageURL {
				c = ch
				return true
			}
		}
		return false
	})
	w := c.Payload.(*captcha.WidgetPayload)
	if c.Host != ddownload.Site.Host || c.Kind != captcha.KindWidget || w.Vendor != captcha.VendorTurnstile || w.SiteKey != ddltest.SiteKey {
		t.Errorf("the prompt got %+v with %+v, want ddownload's Turnstile check", c, w)
	}
	got, err := a.AnswerCaptcha(context.Background(), c.ID, ddltest.Token)
	if err != nil || !got.StillValid {
		t.Fatalf("answering the captcha = %+v, %v", got, err)
	}
	return c
}

func TestADdownloadLinkGoesFreeBelowDebridAndOnAPremiumLoginAboveIt(t *testing.T) {
	srv := ddltest.New(t)
	a := newCrawlApp(t, false)
	b := useDdownload(a, srv)
	a.Registry.Register(jd.Resolver{})
	a.Registry.Register(debrid.Resolver{ServiceID: "zevera", Prio: 43, Hosts: map[string]bool{"ddownload.com": true}})
	jd.SetKnownHosts([]string{"ddownload.com"})
	t.Cleanup(func() { jd.SetKnownHosts(nil) })
	const link = "https://ddl.to/k3m9x2p7q1ab/a.bin"
	mode := func() core.DownloadMode {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.modeForLocked(&core.Task{URL: link}, ddownload.Site.ID)
	}

	if got := chainIDs(a, link); !slices.Equal(got[:3], []string{"zevera", ddownload.Site.ID, "jd"}) {
		t.Errorf("chain = %v, want the debrid service, then the ddownload client, then JD", got)
	}
	if mode() != core.ModeFree {
		t.Errorf("mode = %q without a login, want free", mode())
	}
	if !a.HonoursCollisionPolicy(ddownload.Site.ID) {
		t.Error("the collision policy does not reach a ddownload download")
	}

	srv.AddAccount("fox", ddltest.Account{Password: "badger", Premium: true, Until: time.Now().AddDate(1, 0, 0), TrafficMB: 150000})
	if err := a.SetHosterLogin("ddl.to", "fox", "badger"); err != nil {
		t.Fatal(err)
	}
	if c := answerTurnstile(t, a, srv.URL+"/login"); c.TaskID != "" {
		t.Errorf("the sign-in's captcha names task %q, want none", c.TaskID)
	}
	var row hosterauth.LoginState
	waitFor(t, "the login checked", func() bool {
		for _, l := range a.HosterLogins() {
			row = l
		}
		return row.Status == hosterauth.StatusActive
	})
	if row.Host != "ddl.to" || row.Tier != "premium" || row.Expiry == "" || row.TrafficMax != 200000e6 {
		t.Errorf("the login's row = %+v, want it premium with its expiry and traffic", row)
	}
	if !b.Premium() || mode() != core.ModePremium {
		t.Errorf("premium %v, mode %q; want the login used", b.Premium(), mode())
	}
	if got := chainIDs(a, link); got[0] != ddownload.Site.ID {
		t.Errorf("chain = %v, want the ddownload client on the premium login first", got)
	}
	if rows := a.ResolverPriority(""); !slices.ContainsFunc(rows, func(r resolver.Info) bool { return r.ID == "login:ddl.to" }) ||
		!slices.ContainsFunc(rows, func(r resolver.Info) bool { return r.ID == ddownload.Site.ID }) {
		t.Errorf("the priority card = %v, want rows for the login and the free client", rows)
	}

	// A hand-arranged order that puts the debrid service above the login
	// sends the link there.
	if _, err := a.SaveResolverOrder([]string{"zevera", "login:ddl.to", ddownload.Site.ID, "jd"}); err != nil {
		t.Fatal(err)
	}
	if got := chainIDs(a, link); !slices.Equal(got[:2], []string{"zevera", ddownload.Site.ID}) {
		t.Errorf("chain = %v, want the order's debrid service first", got)
	}

	if err := a.SetHosterLoginEnabled("ddl.to", false); err != nil {
		t.Fatal(err)
	}
	if b.Premium() || mode() != core.ModeFree {
		t.Error("a switched-off login is still used")
	}
}

// The priority card shows no row for a free hoster client, so a saved order
// never placed it on purpose: it either predates the client or holds the place
// the card kept for it. Either way JD's free mode, which shows nobody its
// captchas, must not get the link first.
func TestADdownloadLinkReachesItsOwnClientBeforeJDUnderASavedOrder(t *testing.T) {
	for _, tc := range []struct {
		name  string
		order []string
	}{
		{"an order saved before the client existed", []string{"zevera", "direct", "jd"}},
		{"an order that kept the client below JD", []string{"zevera", "direct", "jd", ddownload.Site.ID}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := ddltest.New(t)
			a := newCrawlApp(t, false)
			useDdownload(a, srv)
			a.Registry.Register(jd.Resolver{})
			a.Registry.Register(debrid.Resolver{ServiceID: "zevera", Prio: 43, Hosts: map[string]bool{"ddownload.com": true}})
			jd.SetKnownHosts([]string{"ddownload.com"})
			t.Cleanup(func() { jd.SetKnownHosts(nil) })
			if _, err := a.SaveResolverOrder(tc.order); err != nil {
				t.Fatal(err)
			}

			const link = "https://ddownload.com/k3m9x2p7q1ab"
			if got := chainIDs(a, link); !slices.Equal(got[:3], []string{"zevera", ddownload.Site.ID, "jd"}) {
				t.Errorf("chain = %v, want the debrid service, then the ddownload client, then JD", got)
			}
			rows := a.ResolverPriority("")
			own := slices.IndexFunc(rows, func(r resolver.Info) bool { return r.ID == ddownload.Site.ID })
			jdRow := slices.IndexFunc(rows, func(r resolver.Info) bool { return r.ID == "jd" })
			if own < 0 || own > jdRow {
				t.Errorf("the card's rows = %v, want the hidden ddownload row above JD, where a save keeps it", rows)
			}
		})
	}
}

func TestADdownloadFileIsNamedInTheCollectorAndDownloadedForFree(t *testing.T) {
	if raceEnabled {
		t.Skip("gopeed v1.9.3 races on a task's status when a real transfer starts")
	}
	srv := ddltest.New(t)
	a := newCrawlApp(t, false)
	useDdownload(a, srv)
	body := bytes.Repeat([]byte("fantastic mr fox "), 8192)
	body = body[:len(body)/1024*1024]
	link := srv.Add("k3m9x2p7q1ab", ddltest.File{Name: "Fantastic Mr Fox.mkv", Body: body})

	created := a.AddLinks([]string{link}, "")
	if len(created) != 1 || created[0].Resolver != ddownload.Site.ID {
		t.Fatalf("staged %+v, want one row for the ddownload client", created)
	}
	id := created[0].ID
	waitFor(t, "the page naming the file", func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		task := a.tasks[id]
		return task.Name == "Fantastic Mr Fox.mkv" && task.Size == int64(len(body)) && task.Online == core.AvailOnline
	})

	a.ConfirmTasks([]string{id}, confirm.Config{}, confirm.TriggerManual)
	if c := answerTurnstile(t, a, srv.URL+"/k3m9x2p7q1ab"); c.TaskID != id {
		t.Errorf("the captcha names task %q, want %q", c.TaskID, id)
	}
	var file string
	waitFor(t, "the download finishing", func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		task := a.tasks[id]
		if task.Status == core.StatusError {
			t.Fatalf("the download failed: %s", task.Error)
		}
		file = task.File
		return task.Status == core.StatusDone
	})
	got, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(got, body) {
		t.Errorf("%s does not hold the file (%v)", file, err)
	}
}

func TestADdownloadTurnstileNobodyAnswersFailsAsOneOnlyThePhoneAppShows(t *testing.T) {
	srv := ddltest.New(t)
	a := newCrawlApp(t, false)
	useDdownload(a, srv)
	a.captchaStateFor().asks.TTL = 200 * time.Millisecond
	link := srv.Add("k3m9x2p7q1ab", ddltest.File{Name: "a.bin", Body: make([]byte, 4096)})

	id := a.AddLinks([]string{link}, "")[0].ID
	a.ConfirmTasks([]string{id}, confirm.Config{}, confirm.TriggerManual)
	var got core.Task
	waitFor(t, "the download failing", func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		got = *a.tasks[id]
		return got.Status == core.StatusError
	})
	if got.Reason != core.ReasonCaptcha || got.ErrorCode != core.CodeCaptchaPhone {
		t.Errorf("failed as %q %q (%s), want a Turnstile only the phone app shows", got.Reason, got.ErrorCode, got.Error)
	}
}

func TestADdownloadWaitKeepsTheTaskRunningAndIsNoStall(t *testing.T) {
	srv := ddltest.New(t)
	a := newCrawlApp(t, false)
	if _, err := a.ApplySettings(settings.Settings{MaxConcurrent: 2, MaxPerHost: 1, DownloadDir: t.TempDir(), StallTimeout: settings.MinStallTimeout}); err != nil {
		t.Fatal(err)
	}
	useDdownload(a, srv)
	link := srv.Add("k3m9x2p7q1ab", ddltest.File{Name: "a.bin", Body: make([]byte, 4096)})

	created := a.AddLinks([]string{link}, "")
	id := created[0].ID
	// The fake serves a wait on the next page it is asked for, and the
	// collector reads the file page too, so the wait is set once it is done.
	waitFor(t, "the collector naming the file", func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.tasks[id].Name == "a.bin"
	})
	srv.Wait(5700)
	a.ConfirmTasks([]string{id}, confirm.Config{}, confirm.TriggerManual)
	t.Cleanup(func() { a.RemoveTasks([]string{id}, true) })
	waitFor(t, "the wait showing", func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		task := a.tasks[id]
		return task.Status == core.StatusRunning && strings.Contains(task.Note, "1 h 35 min")
	})

	a.stallPass(time.Now())
	a.stallPass(time.Now().Add(time.Hour))

	a.mu.Lock()
	defer a.mu.Unlock()
	task := a.tasks[id]
	if !task.StalledSince.IsZero() {
		t.Error("a task sitting out ddownload's wait was marked as stalled")
	}
	if task.Status != core.StatusRunning || task.Error != "" {
		t.Errorf("status %q, error %q; want it running without a failure", task.Status, task.Error)
	}
}

func TestAKatFileLoginIsSignedInByKnightLoaderAndRanksItsLinksAboveDebrid(t *testing.T) {
	srv := xfstest.New(t, katfile.Site.Host, nil)
	srv.LoginCaptcha()
	srv.AddAccount("fox", xfstest.Account{Password: "badger", Premium: true, Until: time.Now().AddDate(1, 0, 0), TrafficMB: 51200})
	a := newCrawlApp(t, false)
	b := useXFS(a, katfile.Site, srv.URL, srv.Client())
	a.Registry.Register(jd.Resolver{})
	a.Registry.Register(debrid.Resolver{ServiceID: "zevera", Prio: 43, Hosts: map[string]bool{"katfile.com": true}})
	jd.SetKnownHosts([]string{"katfile.com"})
	t.Cleanup(func() { jd.SetKnownHosts(nil) })
	const link = "https://katfile.cloud/073x8xif2bc5/a.rar.html"

	if !ownLogin("katfile.online") {
		t.Error("a KatFile login would go to JDownloader")
	}
	if got := chainIDs(a, link); !slices.Equal(got[:3], []string{"zevera", katfile.Site.ID, "jd"}) {
		t.Errorf("chain = %v, want the debrid service, then the KatFile client, then JD", got)
	}

	if err := a.SetHosterLogin("katfile.com", "fox", "badger"); err != nil {
		t.Fatal(err)
	}
	var c captcha.Challenge
	waitFor(t, "the sign-in's captcha reaching the prompts", func() bool {
		for _, ch := range a.CaptchaChallenges() {
			if w, ok := ch.Payload.(*captcha.WidgetPayload); ok && w.SiteURL == srv.URL+"/login.html" {
				c = ch
				return true
			}
		}
		return false
	})
	if w := c.Payload.(*captcha.WidgetPayload); c.Host != "katfile.com" || w.Vendor != captcha.VendorTurnstile || w.SiteKey != xfstest.SiteKey {
		t.Errorf("the prompt got %+v with %+v, want KatFile's Turnstile check", c, w)
	}
	if _, err := a.AnswerCaptcha(context.Background(), c.ID, xfstest.Token); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the login checked", b.Premium)
	if got := chainIDs(a, link); got[0] != katfile.Site.ID {
		t.Errorf("chain = %v, want the KatFile client on the premium login first", got)
	}
}

func TestSendNowGoesFreeBetweenDebridAndJDAndLeavesItsLoginToJD(t *testing.T) {
	srv := xfstest.New(t, sendnow.Site.Host, nil)
	a := newCrawlApp(t, false)
	useXFS(a, sendnow.Site, srv.URL, srv.Client())
	a.Registry.Register(jd.Resolver{})
	a.Registry.Register(debrid.Resolver{ServiceID: "zevera", Prio: 43, Hosts: map[string]bool{"send.now": true}})
	jd.SetKnownHosts([]string{"send.now"})
	t.Cleanup(func() { jd.SetKnownHosts(nil) })
	const link = "https://send.cm/nuazfxwh18g4"

	if ownLogin("send.cm") {
		t.Error("a Send.now login would be kept from JDownloader")
	}
	if got := chainIDs(a, link); !slices.Equal(got[:3], []string{"zevera", sendnow.Site.ID, "jd"}) {
		t.Errorf("chain = %v, want the debrid service, then the Send.now client, then JD", got)
	}
	jd.SetHostActive("send.now", true)
	t.Cleanup(func() { jd.SetHostActive("send.now", false) })
	if got := chainIDs(a, link); got[0] != "jd" {
		t.Errorf("chain = %v, want JD with the login first", got)
	}
}

// browserJar is what the sign-in browser reads of site once the cookies
// were set for its host.
func browserJar(t *testing.T, site sitelogin.Site, host, cookies string) string {
	t.Helper()
	list, err := http.ParseCookie(cookies)
	if err != nil {
		t.Fatal(err)
	}
	var held []sitelogin.BrowserCookie
	for _, c := range list {
		held = append(held, sitelogin.BrowserCookie{Domain: host, HostOnly: true, Path: "/", Secure: true, Session: true, Name: c.Name, Value: c.Value})
	}
	return sitelogin.JarFromCookies(site, held, time.Now())
}

func TestAKatFileLoginThatWantsASecondFactorCanStillBeSignedInOnTheSitesOwnPage(t *testing.T) {
	srv := xfstest.New(t, katfile.Site.Host, nil)
	srv.AddAccount("fox", xfstest.Account{Password: "badger", Premium: true, Until: time.Now().AddDate(1, 0, 0), TrafficMB: 51200, TwoFactor: true})
	a := newCrawlApp(t, false)
	b := useXFS(a, katfile.Site, srv.URL, srv.Client())

	if err := a.SetHosterLogin("katfile.com", "fox", "badger"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the row asking for the code", func() bool {
		row, ok := loginRow(a, "katfile.com")
		return ok && row.Status == hosterauth.StatusRejected && row.AskCode && row.Code == "ownCodeNeeded"
	})
	if row, _ := loginRow(a, "katfile.com"); row.SignInSite != katfile.Site.ID {
		t.Errorf("the row offers the sign-in browser for %q, want %q", row.SignInSite, katfile.Site.ID)
	}

	site, ok := a.signInSiteFor(katfile.Site.ID)
	if !ok || site.LoginURL != "https://katfile.com/login.html" || !site.Owns("katfile.cloud") {
		t.Fatalf("the sign-in browser's site = %+v, %v; want KatFile's sign-in page on all its domains", site, ok)
	}
	got := a.signInBrowserSession(site, browserJar(t, site, "katfile.com", srv.SignedIn("fox")))

	if st, ok := got.(SiteLoginState); !ok || st.State != sitelogin.SignedIn {
		t.Errorf("the window was told %+v, want it signed in", got)
	}
	if !b.Premium() {
		t.Error("the session from the site's own page does not read as the premium login")
	}
	if row, _ := loginRow(a, "katfile.com"); row.Status != hosterauth.StatusActive || row.Tier != "premium" {
		t.Errorf("row = %+v, want the active premium login", row)
	}
	if n := srv.SignIns(); n != 1 {
		t.Errorf("signed in %d times with the password, want only the try that met the code form", n)
	}
}

func TestADdownloadCodeFromTheLoginWindowSignsTheLoginIn(t *testing.T) {
	srv := ddltest.New(t)
	srv.AddAccount("fox", ddltest.Account{Password: "badger", Premium: true, Until: time.Now().AddDate(1, 0, 0), TrafficMB: 150000, TwoFactor: true})
	a := newCrawlApp(t, false)
	b := useDdownload(a, srv)
	ctx := context.Background()

	if err := a.SetHosterLogin("ddownload.com", "fox", "badger"); err != nil {
		t.Fatal(err)
	}
	answerTurnstile(t, a, srv.URL+"/login")
	waitFor(t, "the row asking for the code", func() bool {
		row, ok := loginRow(a, "ddownload.com")
		return ok && row.AskCode && row.Code == "ownCodeNeeded"
	})

	row, err := a.SaveHosterLogin(ctx, "ddownload.com", "fox", accounts.Redacted, "135790")
	if err != nil {
		t.Fatal(err)
	}
	if !row.AskCode || row.Code != "ownCodeWrong" {
		t.Errorf("row = %+v, want the wrong code asked for again", row)
	}
	row, err = a.SaveHosterLogin(ctx, "ddownload.com", "fox", accounts.Redacted, ddltest.SecondFactor)
	if err != nil {
		t.Fatal(err)
	}
	if row.Status != hosterauth.StatusActive || row.Tier != "premium" || row.AskCode {
		t.Errorf("row = %+v, want the active premium login", row)
	}
	if !b.Premium() {
		t.Error("the code did not sign the login in")
	}
	if n, codes := srv.SignIns(), srv.Codes(); n != 1 || codes != 2 {
		t.Errorf("sent the password %d times and a code %d times, want the password once and both codes into its form", n, codes)
	}
}

func TestAnXFSAccountNotActivatedYetSaysSoOnItsRow(t *testing.T) {
	srv := xfstest.New(t, katfile.Site.Host, nil)
	srv.AddAccount("fox", xfstest.Account{Password: "badger", Premium: true, Until: time.Now().AddDate(1, 0, 0), Inactive: true})
	a := newCrawlApp(t, false)
	useXFS(a, katfile.Site, srv.URL, srv.Client())

	row, err := a.SaveHosterLogin(context.Background(), "katfile.com", "fox", "badger", "")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the row asking for the activation", func() bool {
		row, _ = loginRow(a, "katfile.com")
		return row.Status == hosterauth.StatusRejected && row.Code == "ownActivate"
	})
	if row.HandedOver || row.AskCode {
		t.Errorf("row = %+v, want the login kept and no code asked for", row)
	}
}

func TestOnlyASiteKnightLoaderSignsInToItselfOpensInTheSignInBrowser(t *testing.T) {
	a := newCrawlApp(t, false)
	if _, ok := a.signInSiteFor(sendnow.Site.ID); ok {
		t.Error("Send.now, whose login stays with JDownloader, opens in the sign-in browser")
	}
	if _, ok := a.signInSiteFor("patreon"); !ok {
		t.Error("Patreon no longer opens in the sign-in browser")
	}
}

func TestAKatFileSessionFromTheSitesOwnPageThatEndedAcrossARestartAsksForASignInWithoutThePassword(t *testing.T) {
	srv := xfstest.New(t, katfile.Site.Host, nil)
	srv.AddAccount("fox", xfstest.Account{Password: "badger", Premium: true, Until: time.Now().AddDate(1, 0, 0), TrafficMB: 51200, TwoFactor: true})
	a := newCrawlApp(t, false)
	useXFS(a, katfile.Site, srv.URL, srv.Client())
	if err := hosterauth.NewStore(a.Accounts).Set("katfile.com", accounts.Credential{Username: "fox", Password: "badger"}); err != nil {
		t.Fatal(err)
	}
	site, _ := a.signInSiteFor(katfile.Site.ID)
	a.signInBrowserSession(site, browserJar(t, site, "katfile.com", srv.SignedIn("fox")))

	srv.EndSessions()
	// A fresh client knows only what the sealed store kept, as after a restart.
	b := useXFS(a, katfile.Site, srv.URL, srv.Client())
	b.CheckLogin(context.Background(), true)

	if st, _ := b.LoginStatus(); !st.SignInHere {
		t.Errorf("state after the restart %+v, want the login asking for a sign-in on KatFile's page", st)
	}
	if n := srv.SignIns(); n != 0 {
		t.Errorf("the password went to KatFile %d times, want never", n)
	}
}

func TestTheFirstLookAtTheXFSLoginsWaitsForTheBinaryToStartIt(t *testing.T) {
	dir := t.TempDir()
	st, err := accounts.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	// With no login stored, the first look forgets this session.
	if err := st.SetCredential(hosterSessionService, katfile.Site.Host, accounts.Credential{Username: sitePageMark, APIKey: "xfss=kept"}); err != nil {
		t.Fatal(err)
	}
	kept := func(a *App) bool {
		cred, _ := a.Accounts.GetCredential(hosterSessionService, katfile.Site.Host)
		return !cred.IsZero()
	}

	a, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	// Close waits for whatever the app left running.
	a.Close()
	if !kept(a) {
		t.Fatal("New looked at KatFile's login and forgot the session kept for it")
	}

	a, err = New(dir)
	if err != nil {
		t.Fatal(err)
	}
	a.StartXFSLogins()
	a.Close()
	if kept(a) {
		t.Error("the look StartXFSLogins starts kept the session of a login that is gone")
	}
}

func TestEveryXFSHosterIsSignedInByKnightLoaderUnderEachOfItsDomains(t *testing.T) {
	for host, id := range map[string]string{
		"isra.cloud":       "isracloud",
		"dailyuploads.net": "dailyuploads",
		"dailyuploads.vip": "dailyuploads",
		"file.al":          "fileal",
		"rapidrar.com":     "rapidrar",
		"filestore.me":     "filestoreme",
		"filextras.com":    "filextras",
		"usersdrive.com":   "usersdrive",
		"ubiqfile.com":     "ubiqfile",
		"filedot.to":       "filedot",
		"www.filedot.sc":   "filedot",
		"hexload.com":      "hexload",
		"hexupload.net":    "hexload",
		"uploady.io":       "uploady",
		"uploady.to":       "uploady",
		"datavaults.co":    "datavaults",
		"ex-load.com":      "exload",
		"fileq.net":        "fileq",
		"up-4ever.net":     "up4ever",
		"upload-4ever.com": "up4ever",
		"fastbit.cc":       "fastbit",
		"fastfile.cc":      "fastfile",
		"modsbase.com":     "modsbase",
		"uploadfiles.eu":   "modsbase",
		"sharemods.com":    "sharemods",
		"elitefile.net":    "elitefile",
		"elfile.net":       "elitefile",
		"hot4share.com":    "hot4share",
		"upload42.com":     "upload42",

		"datanodes.to":   "datanodes",
		"apkadmin.com":   "apkadmin",
		"cosmobox.org":   "cosmobox",
		"filezz.cloud":   "filezz",
		"brupload.net":   "brupload",
		"dosya.co":       "dosya",
		"fileserve.com":  "fileserve",
		"sakurafile.com": "sakurafile",
		"xubster.com":    "xubster",
		"btafile.com":    "btafile",
		"downup.me":      "downup",
		"downup.space":   "downup",
		"dwp.la":         "downup",
		"silkfile.com":   "silkfile",
		"silkfiles.com":  "silkfile",
		"florenfile.com": "florenfile",
		"lafile.com":     "florenfile",
		"daofile.com":    "daofile",
		"dsht.link":      "daofile",

		"down.fast-down.com": "fastdown",
		"downloadwella.com":  "downloadwella",
		"dupload.net":        "dupload",
		"wetafiles.com":      "wetafiles",
	} {
		site := xfsSiteFor(host)
		if site == nil || site.ID != id {
			t.Errorf("xfsSiteFor(%q) = %+v, want the %s client", host, site, id)
			continue
		}
		if !ownLogin(host) {
			t.Errorf("a %s login would go to JDownloader", host)
		}
	}
	for _, host := range []string{"filestore.to", "dailyuploads.cc", "rapidrar.xyz", "isracloud.com", "uploadydl.com", "prefiles.com", "easybytez.org", "filejoker.net", "wupfile.com", "megadb.net", "devuploads.com", "myfiles.onl"} {
		if site := xfsSiteFor(host); site != nil {
			t.Errorf("xfsSiteFor(%q) = %s, want none", host, site.ID)
		}
	}
}

func TestXFSHostersWhoseLoginStaysWithJDownloaderAreStillDownloadedFree(t *testing.T) {
	for host, id := range map[string]string{
		"filefox.cc": "filefox",
		"hotlink.cc": "hotlink",
	} {
		site := xfsSiteFor(host)
		if site == nil || site.ID != id {
			t.Errorf("xfsSiteFor(%q) = %+v, want the %s client", host, site, id)
			continue
		}
		if ownLogin(host) {
			t.Errorf("a %s login would be kept from JDownloader", host)
		}
	}
}
