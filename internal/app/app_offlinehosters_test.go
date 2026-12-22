package app

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// offlineApp is an app whose shipped list names katfile.com, a hoster with
// an own login, as offline.
func offlineApp(t *testing.T) *App {
	t.Helper()
	prev := offlineHosters
	offlineHosters = map[string]bool{"katfile.com": true}
	t.Cleanup(func() { offlineHosters = prev })
	return newQueueApp(t)
}

func offered(a *App) map[string]bool {
	out := map[string]bool{}
	for _, h := range a.HosterHosts() {
		out[h.ID] = true
	}
	return out
}

func TestThePickerHidesAnOfflineHoster(t *testing.T) {
	a := offlineApp(t)
	got := offered(a)
	if got["katfile.com"] {
		t.Error("the picker offers a hoster whose site does not answer")
	}
	if !got["ddownload.com"] {
		t.Error("the picker lost a hoster that answers")
	}
}

func TestAnOfflineHosterThatAnswersAgainReappears(t *testing.T) {
	a := offlineApp(t)
	prev := hostOfflineReason
	hostOfflineReason = func(context.Context, string) string { return "" }
	t.Cleanup(func() { hostOfflineReason = prev })

	a.recheckOfflineHosters(context.Background())
	if !offered(a)["katfile.com"] {
		t.Error("a hoster that answers again is still hidden")
	}
}

func TestAnAbandonedHosterStaysHiddenThoughItsSiteAnswers(t *testing.T) {
	a := offlineApp(t)
	prevAbandoned, prevReason := abandonedHosters, hostOfflineReason
	abandonedHosters = map[string]bool{"katfile.com": true}
	hostOfflineReason = func(context.Context, string) string { return "" }
	t.Cleanup(func() { abandonedHosters, hostOfflineReason = prevAbandoned, prevReason })

	a.recheckOfflineHosters(context.Background())
	if offered(a)["katfile.com"] {
		t.Error("an abandoned hoster is back in the picker because its front page answers")
	}
}

func TestTheOfflineListTellsAbandonedHostersApart(t *testing.T) {
	offline, abandoned := parseOfflineHosters("gone.example\tno DNS entry\nquiet.example\tabandoned (every file link reports the file is gone)\n")
	if !offline["gone.example"] || !offline["quiet.example"] {
		t.Errorf("offline = %v, want both hosts", offline)
	}
	if abandoned["gone.example"] || !abandoned["quiet.example"] {
		t.Errorf("abandoned = %v, want quiet.example alone", abandoned)
	}
}

func TestAnOfflineHosterWhoseDomainIsParkedStaysHidden(t *testing.T) {
	a := offlineApp(t)
	fakeSites(t, map[string]http.HandlerFunc{
		"katfile.com": page(200, "<h1>This domain is for sale!</h1>"),
	})
	prev := hostOfflineReason
	hostOfflineReason = func(ctx context.Context, host string) string { return answers(ctx, "http://"+host) }
	t.Cleanup(func() { hostOfflineReason = prev })

	a.recheckOfflineHosters(context.Background())
	if offered(a)["katfile.com"] {
		t.Error("a hoster whose domain is now for sale is back in the picker")
	}
}

func TestAParkingOrForSalePageIsNotTheHoster(t *testing.T) {
	for _, c := range []struct {
		final string
		body  string
		want  bool
	}{
		{"https://www.hugedomains.com/domain_profile.cfm?d=example", "", true},
		{"https://example.org/", "<h1>This domain is for sale!</h1>", true},
		{"https://example.org/", `<script src="//www.parkingcrew.net/assets/park.js"></script>`, true},
		{"https://example.org/", "<h1>Upload your files</h1><p>Premium accounts for sale</p>", false},
		{"https://example.org/", `<title>Redirecting...</title><script>(async function(e,t){const o=new XMLHttpRequest;o.open("POST",e,!0),o.send(t)})("https://router.parklogic.com/",t).then()</script>`, true},
		{"https://example.org/", `<head><script async="" src="https://assets.abovedomains.com/javascript/forsale.min.js?d=example.org"></script></head>`, true},
		{"http://example.ws/", `<title>WEBSITE.WS - Your Internet Address For Life&trade;</title><frameset rows="100%,*"><frame src="https://www.website.ws/wc_landing.dhtml?domain=example.ws" /></frameset>`, true},
	} {
		final, _ := url.Parse(c.final)
		if got := parkedPage(final, []byte(c.body)); got != c.want {
			t.Errorf("parkedPage(%s, %q) = %v, want %v", c.final, c.body, got, c.want)
		}
	}
}

// fakeSites serves each named site from one httptest server: the icon client
// dials it for every name, and the Host header picks the handler.
func fakeSites(t *testing.T, sites map[string]http.HandlerFunc) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := strings.Cut(r.Host, ":")
		if h, ok := sites[host]; ok {
			h(w, r)
			return
		}
		http.Error(w, "no such site", http.StatusMisdirectedRequest)
	}))
	t.Cleanup(srv.Close)
	addr := srv.Listener.Addr().String()
	var d net.Dialer
	prevIcon, prevReach := iconClient, reachClient
	iconClient = &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return d.DialContext(ctx, network, addr)
		},
	}}
	reachClient = iconClient
	t.Cleanup(func() { iconClient, reachClient = prevIcon, prevReach })
}

func page(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

func redirect(to string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, to, http.StatusFound)
	}
}

// hosterFront stands for a real hoster's front page, long enough not to look
// empty.
const hosterFront = `<!doctype html><html><head><title>Upload your files</title></head>
<body><h1>Fast file hosting</h1><p>Share files up to 10 GB, premium accounts for faster downloads.</p></body></html>`

func TestOfflineReasonTellsAHosterFromWhatAnswersInItsPlace(t *testing.T) {
	fakeSites(t, map[string]http.HandlerFunc{
		"live.example":         page(200, hosterFront),
		"challenge.example":    page(403, `<!DOCTYPE html><html><head><title>Just a moment...</title></head><body><script src="/cdn-cgi/challenge-platform/h/b/orchestrate/chl_page/v1"></script></body></html>`),
		"underattack.example":  page(503, `<html><head><title>Just a moment...</title></head><body><div id="cf-chl-widget"></div></body></html>`),
		"incapsula.example":    page(200, `<html><head><META NAME="robots" CONTENT="noindex,nofollow"><script src="/_Incapsula_Resource?SWJIYLWA=5074a744"></script><body></body></html>`),
		"members.example":      page(401, ""),
		"rg.to":                redirect("http://rapidgator.net/"),
		"rapidgator.net":       page(200, hosterFront),
		"vidspeed.example":     redirect("http://vidspeeds.example/"),
		"vidspeeds.example":    page(200, hosterFront),
		"www-only.example":     redirect("http://www.www-only.example/"),
		"www.www-only.example": page(200, hosterFront),
		"moved.example":        redirect("http://unrelated.test/"),
		"unrelated.test":       page(200, hosterFront),
		"bounce.example":       page(200, `<html><head><script>location.replace("https://elsewhere.test" + location.pathname);</script></head><body></body></html>`),
		"forsale.example":      redirect("http://www.hugedomains.com/domain_profile.cfm?d=forsale.example"),
		"www.hugedomains.com":  page(200, hosterFront),
		"lander.example":       page(200, `<!DOCTYPE html><html><head><script>window.onload=function(){window.location.href="/lander"}</script></head></html>`),
		"ww.example":           redirect("http://ww17.ww.example/"),
		"ww17.ww.example":      page(200, hosterFront),
		"nginx.example":        page(200, `<!DOCTYPE html><html><head><title>Welcome to nginx!</title></head><body><h1>Welcome to nginx!</h1><p>If you see this page, the nginx web server is successfully installed.</p></body></html>`),
		"suspended.example":    page(200, `<html><head><title>Account Suspended</title></head><body><h1>This Account has been suspended.</h1><p>Contact your hosting provider for more information.</p></body></html>`),
		"expired.example":      page(200, `<html><head><title>expired.example</title></head><body><h1>This domain has expired.</h1><p>If you are the owner, renew it with your registrar to bring the site back.</p></body></html>`),
		"origin.example":       page(523, `<!DOCTYPE html><html><head><title>origin.example | 523: Origin is unreachable</title></head><body>Cloudflare</body></html>`),
		"badgateway.example":   page(502, `<html><head><title>502 Bad Gateway</title></head><body><center><h1>502 Bad Gateway</h1></center></body></html>`),
		"gone.example":         page(404, `<html><head><title>404 Not Found</title></head><body><center><h1>404 Not Found</h1></center><hr><center>nginx</center></body></html>`),
		"closed.example":       page(410, `<html><head><title>Fermeture définitive</title></head><body><p>C'est la fin d'une aventure.</p></body></html>`),
		"empty.example":        page(200, "  \n"),
		"stock404.example":     page(200, `<html><head><title>404 Not Found</title></head><body><center><h1>404 Not Found</h1></center><hr><center>nginx</center></body></html>`),
		"upload-4ever.com":     redirect("http://up-4ever.net/"),
		"up-4ever.net":         page(200, hosterFront),
		"pornfile.cz":          redirect("http://uloz.to/"),
		"uloz.to":              page(200, hosterFront),
		"parkingserver.example": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Server", "Parking/1.0")
			page(403, "The content of the page cannot be displayed\n<!--DMNDT_3-->")(w, r)
		},
		"ddosguard.example":      page(503, ddosGuardError),
		"ddosguardcheck.example": page(403, `<!DOCTYPE html><html><head><title>DDoS-Guard</title></head><body><h1>Checking your browser before accessing</h1><script src="/.well-known/ddos-guard/check?context=free_splash"></script></body></html>`),
		"cpanel.example":         page(200, `<html><head><META HTTP-EQUIV="Cache-control" CONTENT="no-cache"><META HTTP-EQUIV="refresh" CONTENT="0;URL=/cgi-sys/defaultwebpage.cgi"></head><body></body></html>`),
	})
	ctx := context.Background()
	for _, c := range []struct {
		host, want string
	}{
		{"live.example", ""},
		{"challenge.example", ""},
		{"underattack.example", ""},
		{"incapsula.example", ""},
		{"members.example", ""},
		{"rg.to", ""},
		{"vidspeed.example", ""},
		{"www-only.example", ""},
		{"moved.example", OfflineElsewhere + " (unrelated.test)"},
		{"bounce.example", OfflineElsewhere + " (elsewhere.test)"},
		{"forsale.example", OfflineParked + " (www.hugedomains.com)"},
		{"lander.example", OfflineParked},
		{"ww.example", OfflineParked + " (ww17.ww.example)"},
		{"nginx.example", OfflineHostingPage},
		{"suspended.example", OfflineHostingPage},
		{"expired.example", OfflineExpired},
		{"origin.example", OfflineServerDown + " (HTTP 523)"},
		{"badgateway.example", OfflineServerDown + " (HTTP 502)"},
		{"gone.example", OfflineGone + " (HTTP 404)"},
		{"closed.example", OfflineGone + " (HTTP 410)"},
		{"empty.example", OfflineEmpty},
		{"stock404.example", OfflineHostingPage},
		{"upload-4ever.com", ""},
		{"pornfile.cz", ""},
		{"parkingserver.example", OfflineParked},
		{"ddosguard.example", OfflineServerDown + " (HTTP 503)"},
		{"ddosguardcheck.example", ""},
		{"cpanel.example", OfflineHostingPage},
	} {
		if got := answers(ctx, "http://"+c.host); got != c.want {
			t.Errorf("%s = %q, want %q", c.host, got, c.want)
		}
	}
}

// ddosGuardError is the page DDoS-Guard shows when the server behind it does
// not answer.
const ddosGuardError = `<!DOCTYPE html><html><head><title>DDoS-Guard</title><meta charset="utf-8"><link rel="stylesheet" href="/.well-known/ddos-guard/wrongip.css"></head><body data-ddg-l10n="true"><div class="container"><div class="top"><h1 id="ddg-l10n-title">503 Service Unavailable</h1><p id="ddg-l10n-description">Server could not complete your request. Might be a good idea to check back later</p></div></div><script src="/.well-known/ddos-guard/wrongip.js"></script></body></html>`

func TestASiteThatTookOverAHostersDomainIsNotTheHoster(t *testing.T) {
	fakeSites(t, map[string]http.HandlerFunc{
		"farewell.example": page(200, `<html><head><title>Zippyshare.com - [now defunct] Free File Hosting</title></head><body><h1>Hello weary wanderer,</h1><p>Here lies Zippyshare [2006 - 2023], once upon a time a fairly big file hosting site blessed with a loyal and loving community.</p><h1>Farewell.</h1></body></html>`),
		"casino.example":   page(200, "<html><head><title>\n        Casino utan svensk licens 2026 | Bästa online casinon    </title></head><body><h1><b>Bästa casino utan svensk licens 2026 &#8211; Detaljerade sektioner</b></h1></body></html>"),
		"kazino.example":   page(200, `<html><head><title>Ауф Казино (Ауф Casino) - официальный сайт</title></head><body><h1>Ауф казино</h1></body></html>`),
		"torrents.example": page(200, `<html><head><title>Kickass Torrents | Uptime & Unblocked Torrents</title></head><body><h1>ONE PLACE TO <b>DROP</b> AND SHARE<br>A <b>MIX</b> OF YOUR <b>FILES</b></h1><script>_cpo.src='/cdn-cgi/challenge-platform/scripts/jsd/main.js'</script></body></html>`),
		"movies.example":   page(200, `<html><head><title>Upload your files</title></head><body><h1>Casino Royale (2006).mkv</h1><p>Kickass Torrents mirrors and casino banners are not allowed here.</p></body></html>`),
	})
	ctx := context.Background()
	for _, c := range []struct {
		host, want string
	}{
		{"farewell.example", OfflineClosed},
		{"casino.example", OfflineOtherSite + " (casino ads)"},
		{"kazino.example", OfflineOtherSite + " (casino ads)"},
		{"torrents.example", OfflineOtherSite + " (torrent mirror list)"},
		{"movies.example", ""},
	} {
		if got := answers(ctx, "http://"+c.host); got != c.want {
			t.Errorf("%s = %q, want %q", c.host, got, c.want)
		}
	}
}

func TestTheCheckWaitsForAProxyToGiveUpOnItsServer(t *testing.T) {
	// Cloudflare answers 522 only after about 20 seconds without a word from
	// the server behind it.
	const proxyGivesUp = 20 * time.Second
	if reachTimeout <= proxyGivesUp {
		t.Errorf("reachTimeout = %v, want more than %v", reachTimeout, proxyGivesUp)
	}
	if c := reachClient.Timeout; c != 0 && c <= proxyGivesUp {
		t.Errorf("the client gives up after %v, want more than %v", c, proxyGivesUp)
	}
	if h := reachClient.Transport.(*http.Transport).ResponseHeaderTimeout; h != 0 && h <= proxyGivesUp {
		t.Errorf("the transport waits %v for an answer, want more than %v", h, proxyGivesUp)
	}
}

func TestOfflineReasonNamesWhyASiteIsOffline(t *testing.T) {
	allowLocalIcons(t)
	live := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer live.Close()
	forSale := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<title>Buy this domain</title>"))
	}))
	defer forSale.Close()
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()

	ctx := context.Background()
	if got := answers(ctx, gone.URL, live.URL); got != "" {
		t.Errorf("a site that answers, even with a 403, counts as offline: %q", got)
	}
	if got := answers(ctx, forSale.URL); !strings.HasPrefix(got, OfflineParked) {
		t.Errorf("a page that sells the domain = %q, want %q", got, OfflineParked)
	}
	if got := answers(ctx, gone.URL); got != OfflineNoAnswer {
		t.Errorf("a site that refuses every connection = %q, want %q", got, OfflineNoAnswer)
	}
	if got := OfflineReason(ctx, "no-such-host.invalid"); got != OfflineNoDNS {
		t.Errorf("a name without an address = %q, want %q", got, OfflineNoDNS)
	}
}
