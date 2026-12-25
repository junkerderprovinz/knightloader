package xfs_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs/xfstest"
)

var site = &xfs.Site{ID: "example", Name: "Example", Host: "example.net", OwnLogin: true, FreeConns: 1, PremiumConns: 4}

type handoff struct {
	url    string
	conns  int
	relink func(context.Context) (string, error)
}

type fakeEngine struct {
	got chan handoff
}

func (f *fakeEngine) Handover(_, url string, conns int, relink func(context.Context) (string, error)) {
	f.got <- handoff{url, conns, relink}
}

func (f *fakeEngine) HandoverOnce(_, url string, relink func(context.Context) (string, error)) {
	f.got <- handoff{url, 1, relink}
}
func (f *fakeEngine) Pause(string)        {}
func (f *fakeEngine) Resume(string)       {}
func (f *fakeEngine) Remove(string, bool) {}

// harness collects what the backend reports, the waits it sits out and the
// captchas it asks for.
type harness struct {
	mu       sync.Mutex
	updates  []core.Update
	waits    []time.Duration
	captchas []xfs.Captcha
	// asked is how long had been waited when each captcha was asked.
	asked  []time.Duration
	answer string
	user   string
	pass   string
}

func (h *harness) add(_ string, u core.Update) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.updates = append(h.updates, u)
}

func (h *harness) sleep(ctx context.Context, d time.Duration) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.waits = append(h.waits, d)
	return ctx.Err()
}

func (h *harness) waitedLocked() time.Duration {
	var sum time.Duration
	for _, d := range h.waits {
		sum += d
	}
	return sum
}

func (h *harness) waited() time.Duration {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.waitedLocked()
}

func (h *harness) solve(_ context.Context, _ string, c xfs.Captcha) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.captchas = append(h.captchas, c)
	h.asked = append(h.asked, h.waitedLocked())
	if h.answer == "" {
		return "", errors.New("skipped")
	}
	return h.answer, nil
}

func (h *harness) last() core.Update {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.updates) == 0 {
		return core.Update{}
	}
	return h.updates[len(h.updates)-1]
}

func newBackend(srv *xfstest.Server) (*xfs.Backend, *fakeEngine, *harness) {
	eng := &fakeEngine{got: make(chan handoff, 4)}
	h := &harness{answer: xfstest.Token}
	b := xfs.NewBackend(xfs.NewClient(site, srv.URL, srv.Client()), eng, h.add)
	b.Sleep = h.sleep
	b.Solve = h.solve
	b.Login = func() (string, string, bool) { return h.user, h.pass, h.user != "" }
	return b, eng, h
}

func awaitHandoff(t *testing.T, eng *fakeEngine) handoff {
	t.Helper()
	select {
	case h := <-eng.got:
		return h
	case <-time.After(10 * time.Second):
		t.Fatal("nothing was handed to the engine")
		return handoff{}
	}
}

func awaitFailure(t *testing.T, h *harness) core.Update {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if u := h.last(); u.Status == core.StatusError {
			return u
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the download never failed")
	return core.Update{}
}

func TestAFreeDownloadPressesTheFreeButtonAnswersTheSecondFormAndHandsTheLinkOn(t *testing.T) {
	srv := xfstest.New(t, site.Host, nil)
	link := srv.Add("k3m9x2p7q1ab", xfstest.File{Name: "Isle of Dogs.mkv", Body: make([]byte, 700<<10)})
	srv.Captcha(xfstest.Turnstile)
	srv.Countdown(30)
	b, eng, h := newBackend(srv)

	b.Download("t1", link, nil, 1)
	got := awaitHandoff(t, eng)

	if got.url != srv.URL+"/d/k3m9x2p7q1ab/Isle%20of%20Dogs.mkv" || got.conns != 1 {
		t.Errorf("handed on %+v, want the server's link for one connection", got)
	}
	posts := srv.Posts()
	if len(posts) != 2 {
		t.Fatalf("posts %v, want both forms", posts)
	}
	if first := posts[0]; first.Get("op") != "download1" || first.Get("method_free") != "Free Download" || first.Has("method_premium") {
		t.Errorf("the first form went in as %v, want it sent by its free button", first)
	}
	if second := posts[1]; second.Get("op") != "download2" || second.Get("cf-turnstile-response") != xfstest.Token || second.Get("adblock_detected") != "0" {
		t.Errorf("the second form went in as %v, want it with the captcha's answer", second)
	}
	if len(h.captchas) != 1 || h.captchas[0].Kind != xfs.Turnstile || h.captchas[0].SiteKey != xfstest.SiteKey || h.captchas[0].PageURL != srv.URL+"/k3m9x2p7q1ab" {
		t.Errorf("captchas asked %+v, want the second form's Turnstile check", h.captchas)
	}
	if w := h.waited(); w < 29*time.Second || w > 30*time.Second {
		t.Errorf("waited %s, want the countdown's half minute", w)
	}
	if h.updates[0].Name != "Isle of Dogs.mkv" || h.updates[0].Size != 700<<10 {
		t.Errorf("first update %+v, want the file named and sized", h.updates[0])
	}
}

func TestEveryKindOfCaptchaGoesInWhereItsWidgetOrFieldWould(t *testing.T) {
	for _, c := range []struct {
		kind   string
		want   xfs.CaptchaKind
		answer string
		field  string
	}{
		{xfstest.Recaptcha, xfs.Recaptcha, xfstest.Token, "g-recaptcha-response"},
		{xfstest.HCaptcha, xfs.HCaptcha, xfstest.Token, "h-captcha-response"},
		{xfstest.Image, xfs.Image, xfstest.Code, "code"},
		// The script's own digits are read off the page and asked of nobody.
		{xfstest.Plain, "", "", "code"},
	} {
		t.Run(c.kind, func(t *testing.T) {
			srv := xfstest.New(t, site.Host, nil)
			link := srv.Add("k3m9x2p7q1ab", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)})
			srv.Captcha(c.kind)
			b, eng, h := newBackend(srv)
			h.answer = c.answer

			b.Download("t1", link, nil, 1)
			awaitHandoff(t, eng)

			switch {
			case c.want == "" && len(h.captchas) > 0:
				t.Errorf("asked %+v for a captcha the page solves itself", h.captchas)
			case c.want != "" && (len(h.captchas) != 1 || h.captchas[0].Kind != c.want):
				t.Errorf("asked %+v, want one %s", h.captchas, c.want)
			}
			if c.want == xfs.Image && !bytes.Equal(h.captchas[0].Image, xfstest.Picture) {
				t.Errorf("the image captcha came with %q, want the server's picture", h.captchas[0].Image)
			}
			if posts := srv.Posts(); posts[1].Get(c.field) != xfstest.Code && posts[1].Get(c.field) != xfstest.Token {
				t.Errorf("the second form went in as %v, want the answer in %s", posts[1], c.field)
			}
		})
	}
}

func TestALongCountdownIsMostlySatOutBeforeTheCaptchaIsAsked(t *testing.T) {
	srv := xfstest.New(t, site.Host, nil)
	link := srv.Add("k3m9x2p7q1ab", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)})
	srv.Captcha(xfstest.Recaptcha)
	srv.Countdown(300)
	b, eng, h := newBackend(srv)

	b.Download("t1", link, nil, 1)
	awaitHandoff(t, eng)

	if len(h.asked) != 1 || h.asked[0] < 190*time.Second {
		t.Errorf("the captcha was asked after %v of waiting, want most of the five minutes sat out first", h.asked)
	}
	if w := h.waited(); w < 299*time.Second || w > 300*time.Second {
		t.Errorf("waited %s in all, want the countdown's five minutes", w)
	}
}

func TestAWaitBetweenFreeDownloadsIsSatOutAndShownOnTheTask(t *testing.T) {
	srv := xfstest.New(t, site.Host, nil)
	link := srv.Add("k3m9x2p7q1ab", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)})
	srv.Wait(125)
	b, eng, h := newBackend(srv)

	b.Download("t1", link, nil, 1)
	awaitHandoff(t, eng)

	if w := h.waited(); w != 125*time.Second {
		t.Errorf("waited %s, want the 2 min 5 s the page asked for", w)
	}
	if !slices.ContainsFunc(h.updates, func(u core.Update) bool { return u.Note == "Waiting for Example: 3 min left" }) {
		t.Errorf("no update showed the wait: %+v", h.updates)
	}
}

func TestEveryFailureNamesTheSiteAndItsCause(t *testing.T) {
	for _, c := range []struct {
		name   string
		file   *xfstest.File
		answer string
		want   core.Reason
	}{
		{name: "deleted", want: core.ReasonGone},
		{name: "premium only", file: &xfstest.File{Name: "a.bin", PremiumOnly: true}, want: core.ReasonAuth},
		{name: "no password", file: &xfstest.File{Name: "a.bin", Password: "hunter2"}, want: core.ReasonAuth},
		{name: "captcha wrong", file: &xfstest.File{Name: "a.bin"}, answer: "nope", want: core.ReasonCaptcha},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv := xfstest.New(t, site.Host, nil)
			srv.Captcha(xfstest.Turnstile)
			link := "https://example.net/g0n3g0n3g0n3"
			if c.file != nil {
				link = srv.Add("k3m9x2p7q1ab", *c.file)
			}
			b, _, h := newBackend(srv)
			if c.answer != "" {
				h.answer = c.answer
			}

			b.Download("t1", link, nil, 1)
			u := awaitFailure(t, h)
			if u.Reason != c.want || !strings.HasPrefix(u.Err, "Example: ") {
				t.Errorf("failed with %q (%s), want %q named after the site", u.Reason, u.Err, c.want)
			}
		})
	}
}

func TestAnAdvertOnAPageThatStillHoldsTheFormIsNoDownloadLink(t *testing.T) {
	srv := xfstest.New(t, site.Host, nil)
	link := srv.Add("k3m9x2p7q1ab", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)})
	b, eng, _ := newBackend(srv)

	b.Download("t1", link, nil, 1)
	if got := awaitHandoff(t, eng); strings.Contains(got.url, "ads.example.net") {
		t.Errorf("handed on the advert %q", got.url)
	}
}

func TestAPremiumLoginSkipsTheFirstFormAndTheCaptcha(t *testing.T) {
	srv := xfstest.New(t, site.Host, nil)
	link := srv.Add("k3m9x2p7q1ab", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)})
	srv.Captcha(xfstest.Turnstile)
	srv.LoginCaptcha()
	until := time.Now().AddDate(0, 2, 0)
	srv.AddAccount("fox", xfstest.Account{Password: "badger", Premium: true, Until: until, TrafficMB: 51200})
	b, eng, h := newBackend(srv)
	h.user, h.pass = "fox", "badger"

	b.CheckLogin(context.Background(), true)
	if !b.Premium() {
		t.Fatal("a confirmed premium login does not read as premium")
	}
	if len(h.captchas) != 1 || h.captchas[0].PageURL != srv.URL+"/login.html" {
		t.Errorf("captchas %+v, want the sign-in's", h.captchas)
	}

	b.Download("t1", link, nil, 1)
	if got := awaitHandoff(t, eng); got.conns != 4 {
		t.Errorf("handed on for %d connections, want the premium's four", got.conns)
	}
	posts := srv.Posts()
	if len(posts) != 1 || posts[0].Get("op") != "download2" || posts[0].Has("cf-turnstile-response") {
		t.Errorf("posts %v, want the second form alone and without a captcha", posts)
	}
}

func TestAPremiumLoginWithNoTrafficLeftIsNotRoutedAsPremium(t *testing.T) {
	for _, mb := range []int{0, -512} {
		srv := xfstest.New(t, site.Host, nil)
		srv.AddAccount("fox", xfstest.Account{Password: "badger", Premium: true, Until: time.Now().AddDate(0, 2, 0), TrafficMB: mb})
		b, _, h := newBackend(srv)
		h.user, h.pass = "fox", "badger"

		b.CheckLogin(context.Background(), true)
		if b.Premium() {
			t.Errorf("%d MB left: the login reads as premium", mb)
		}
		if st, _ := b.LoginStatus(); !st.Premium || !st.TrafficKnown {
			t.Errorf("%d MB left: status %+v, want a premium plan with its traffic known", mb, st.Account)
		}
	}
}

func TestAPremiumDownloadAsksNoCaptchaOnceItsTrafficIsUsedUp(t *testing.T) {
	srv := xfstest.New(t, site.Host, nil)
	link := srv.Add("k3m9x2p7q1ab", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)})
	srv.Captcha(xfstest.Turnstile)
	account := xfstest.Account{Password: "badger", Premium: true, Until: time.Now().AddDate(0, 2, 0), TrafficMB: 51200}
	srv.AddAccount("fox", account)
	b, eng, h := newBackend(srv)
	h.user, h.pass = "fox", "badger"
	b.CheckLogin(context.Background(), true)
	b.Download("t1", link, nil, 1)
	handed := awaitHandoff(t, eng)

	account.TrafficMB = 0
	srv.AddAccount("fox", account)
	b.CheckLogin(context.Background(), true)
	if b.Premium() {
		t.Fatal("a login without traffic still reads as premium")
	}
	_, err := handed.relink(context.Background())

	if len(h.captchas) != 0 {
		t.Errorf("a new link asked for the captchas %+v (%v), want none", h.captchas, err)
	}
}

func TestAPremiumFormThatAsksForACaptchaToo(t *testing.T) {
	own := *site
	own.PremiumCaptcha = true
	srv := xfstest.New(t, site.Host, nil)
	link := srv.Add("k3m9x2p7q1ab", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)})
	srv.Captcha(xfstest.Recaptcha)
	srv.PremiumCaptcha()
	srv.AddAccount("fox", xfstest.Account{Password: "badger", Premium: true, Until: time.Now().AddDate(0, 2, 0), TrafficMB: 51200})
	eng := &fakeEngine{got: make(chan handoff, 1)}
	h := &harness{answer: xfstest.Token, user: "fox", pass: "badger"}
	b := xfs.NewBackend(xfs.NewClient(&own, srv.URL, srv.Client()), eng, h.add)
	b.Sleep, b.Solve = h.sleep, h.solve
	b.Login = func() (string, string, bool) { return h.user, h.pass, true }
	b.CheckLogin(context.Background(), true)

	b.Download("t1", link, nil, 1)
	awaitHandoff(t, eng)
	if !b.Premium() || len(h.captchas) != 1 || h.captchas[0].Kind != xfs.Recaptcha {
		t.Errorf("premium %v after captchas %+v, want the premium form's captcha answered", b.Premium(), h.captchas)
	}
}

// noLink is a page after the download form the client cannot read a link
// from.
var noLink = fstest.MapFS{"link.html": {Data: []byte(`<html><body><h2>Download File</h2><p>Your link is on its way</p></body></html>`)}}

func TestASignInPageTheClientCannotReadLeavesTheLoginWithoutPremium(t *testing.T) {
	srv := xfstest.New(t, site.Host, fstest.MapFS{"login.html": {Data: []byte(`<html><body>New sign-in coming soon</body></html>`)}})
	srv.AddAccount("fox", xfstest.Account{Password: "badger", Premium: true, Until: time.Now().AddDate(0, 2, 0)})
	b, _, h := newBackend(srv)
	h.user, h.pass = "fox", "badger"

	b.CheckLogin(context.Background(), true)
	if b.Premium() {
		t.Error("a sign-in page the client cannot read counted as premium")
	}
}

func TestAWrongPasswordStaysWithTheSiteClient(t *testing.T) {
	srv := xfstest.New(t, site.Host, nil)
	srv.AddAccount("fox", xfstest.Account{Password: "badger", Premium: true, Until: time.Now().AddDate(0, 2, 0)})
	b, _, h := newBackend(srv)
	h.user, h.pass = "fox", "weasel"

	b.CheckLogin(context.Background(), true)
	if st, _ := b.LoginStatus(); !st.Refused {
		t.Errorf("state %+v, want a refusal", st)
	}
}

func TestAPremiumDownloadTheClientCannotReadFails(t *testing.T) {
	srv := xfstest.New(t, site.Host, noLink)
	link := srv.Add("k3m9x2p7q1ab", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)})
	srv.AddAccount("fox", xfstest.Account{Password: "badger", Premium: true, Until: time.Now().AddDate(0, 2, 0), TrafficMB: 51200})
	b, _, h := newBackend(srv)
	h.user, h.pass = "fox", "badger"
	b.CheckLogin(context.Background(), true)

	b.Download("t1", link, nil, 1)
	if u := awaitFailure(t, h); u.Unsupported {
		t.Errorf("failed with %+v, want a plain failure", u)
	}
	if !b.Premium() {
		t.Error("one unreadable page took the login's premium away")
	}
}

func TestABrowserCheckOnTheFormHandsTheDownloadOnNamingTheSite(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusServiceUnavailable} {
		srv := xfstest.New(t, site.Host, nil)
		link := srv.Add("k3m9x2p7q1ab", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)})
		srv.Challenge(status)
		eng := &fakeEngine{got: make(chan handoff, 4)}
		h := &harness{}
		b := xfs.NewBackend(xfs.NewClient(site, srv.URL, httpx.New(httpx.Options{RefuseBrowserChecks: true})), eng, h.add)
		b.Sleep = h.sleep

		b.Download("t1", link, nil, 1)
		u := awaitFailure(t, h)
		if !u.Unsupported || u.BrowserCheck != "Example" {
			t.Errorf("status %d: failed with %+v, want the download handed on for the browser check", status, u)
		}
		if want := "Example asks for a browser check KnightLoader cannot pass"; u.Err != want {
			t.Errorf("status %d: error %q, want %q", status, u.Err, want)
		}
	}
}

func TestAFreeDownloadTheClientCannotReadLeavesTheLoginAlone(t *testing.T) {
	srv := xfstest.New(t, site.Host, noLink)
	link := srv.Add("k3m9x2p7q1ab", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)})
	b, _, h := newBackend(srv)

	b.Download("t1", link, nil, 1)
	if u := awaitFailure(t, h); u.Unsupported {
		t.Errorf("failed with %+v, want a plain failure", u)
	}
}

func TestTheLinkCheckReadsNameSizeAndStateFromTheFilePage(t *testing.T) {
	xfs.InspectPause = 0
	srv := xfstest.New(t, site.Host, nil)
	srv.GoneStatus = 404
	live := srv.Add("k3m9x2p7q1ab", xfstest.File{Name: "Fantastic Mr Fox.mkv", Body: make([]byte, 3<<20)})
	locked := srv.Add("pr3m1umonly0", xfstest.File{Name: "Rushmore.mkv", Body: make([]byte, 2<<10), PremiumOnly: true})
	r := xfs.Resolver{Site: site, Client: xfs.NewClient(site, srv.URL, srv.Client())}

	got := r.Inspect(context.Background(), []string{live, "https://www.example.net/g0n3g0n3g0n3", locked, "https://rapidgator.net/file/abc"})

	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "Fantastic Mr Fox.mkv", Size: 3 << 20},
		{Availability: core.AvailOffline},
		{Availability: core.AvailOnline, Name: "Rushmore.mkv", Size: 2 << 10},
		{},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v\nwant      %+v", got, want)
	}
}

func TestSizesAreReadInTheBinaryUnitsTheSiteWritesAndBareFiguresInBytes(t *testing.T) {
	for in, want := range map[string]int64{
		"442.40 MB": 463890022,
		"700.00 KB": 700 << 10,
		"1.5 GB":    3 << 29,
		"1,020 MB":  1020 << 20,
		"512 B":     512,
		"101213890": 101213890,
	} {
		figure, unit, _ := strings.Cut(in, " ")
		if got := xfs.ParseSize(figure, unit); got != want {
			t.Errorf("ParseSize(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestTheScriptsAccountPageNamesThePlanItsEndAndTheTrafficLeft(t *testing.T) {
	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name string
		page string
		want xfs.Account
	}{
		{
			name: "premium",
			page: `<tr><td>Premium account expire:</td><td><b>12 January 2027</b></td></tr><tr><td>Traffic available today:</td><td><b>50 GB</b></td></tr>`,
			want: xfs.Account{Premium: true, Expires: time.Date(2027, 1, 12, 23, 59, 59, 0, time.UTC), TrafficLeft: 50 << 30, TrafficMax: 50 << 30, TrafficKnown: true},
		},
		{
			name: "premium to the second",
			page: `<span class="profile-ud-label">Premium account expire:</span> <span class="profile-ud-value">2027-02-07 19:58:15</span>`,
			want: xfs.Account{Premium: true, Expires: time.Date(2027, 2, 7, 19, 58, 15, 0, time.UTC)},
		},
		{
			name: "run out",
			page: `<TD>Premium account expire</TD><TD><b>1 October 2026</b></TD>`,
			want: xfs.Account{Expires: time.Date(2026, 10, 1, 23, 59, 59, 0, time.UTC)},
		},
		{
			name: "free",
			page: `<tr><td>Account type:</td><td><b>Free</b></td></tr><tr><td>Traffic available today:</td><td><b>Unlimited</b></td></tr>`,
		},
	} {
		if got := xfs.ReadAccount(c.page, now); got != c.want {
			t.Errorf("%s: ReadAccount = %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestLinksOfTheSitesDomainsAreWrittenTheSameWay(t *testing.T) {
	for in, want := range map[string]string{
		"https://example.net/k3m9x2p7q1ab":               "https://example.net/k3m9x2p7q1ab",
		"http://www.example.net/K3M9X2P7Q1AB/a.rar.html": "https://example.net/k3m9x2p7q1ab",
		"https://example.net/k3m9x2p7q1ab.html":          "https://example.net/k3m9x2p7q1ab",
		"https://example.net/?op=login":                  "",
		"https://example.net/k3m9x2p7q1abc":              "",
		"https://example.org/k3m9x2p7q1ab":               "",
	} {
		got, ok := site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestASiteOnPlainHTTPIsReadAndSignedInThereWhileItsLinksStayTheSame(t *testing.T) {
	plain := &xfs.Site{Host: "example.net", Origin: "http://www.example.net", LoginPath: "/login.html"}
	if got := plain.Home(); got != "http://www.example.net" {
		t.Errorf("Home = %q, want the origin", got)
	}
	if got := plain.SignInPage(); got != "http://www.example.net/login.html" {
		t.Errorf("SignInPage = %q, want it on the origin", got)
	}
	if got, _ := plain.Normalize("http://www.example.net/k3m9x2p7q1ab"); got != "https://example.net/k3m9x2p7q1ab" {
		t.Errorf("Normalize = %q, want the link as every site writes it", got)
	}
	if got := site.Home(); got != "https://example.net" {
		t.Errorf("Home = %q, want the host over HTTPS", got)
	}
}

func TestASignInThatAsksForASecondFactorWaitsForTheCode(t *testing.T) {
	srv := xfstest.New(t, site.Host, nil)
	srv.AddAccount("fox", xfstest.Account{Password: "badger", Premium: true, Until: time.Now().AddDate(0, 2, 0), TwoFactor: true})
	b, _, h := newBackend(srv)
	h.user, h.pass = "fox", "badger"

	b.CheckLogin(context.Background(), true)
	b.CheckLogin(context.Background(), true)

	if st, _ := b.LoginStatus(); st.Code != ownlogin.CodeNeeded || st.SignInHere || b.Premium() {
		t.Errorf("state %+v, want the login waiting for the code", st)
	}
	if n := srv.SignIns(); n != 1 {
		t.Errorf("signed in %d times, want once: the password alone gets no further, and some sites mail a code for every try", n)
	}
}

func TestTheCodeGoesIntoTheFormThePasswordBroughtUp(t *testing.T) {
	srv := xfstest.New(t, site.Host, nil)
	link := srv.Add("k3m9x2p7q1ab", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)})
	srv.AddAccount("fox", xfstest.Account{Password: "badger", Premium: true, Until: time.Now().AddDate(0, 2, 0), TrafficMB: 51200, TwoFactor: true})
	b, eng, h := newBackend(srv)
	h.user, h.pass = "fox", "badger"
	var saved xfs.Kept
	b.SaveSession = func(k xfs.Kept) { saved = k }
	b.CheckLogin(context.Background(), true)

	b.SignInCode(context.Background(), xfstest.SecondFactor)

	if st, _ := b.LoginStatus(); st.Code != "" || !b.Premium() {
		t.Fatalf("state %+v, want the premium login the code signed in", st)
	}
	if n, codes := srv.SignIns(), srv.Codes(); n != 1 || codes != 1 {
		t.Errorf("sent the password %d times and the code %d times, want each once", n, codes)
	}
	if saved.Cookies == "" || saved.OwnPage {
		t.Errorf("kept %+v, want the session the code opened", saved)
	}
	b.Download("t1", link, nil, 1)
	if got := awaitHandoff(t, eng); got.conns != 4 {
		t.Errorf("handed on for %d connections, want the premium's four", got.conns)
	}
}

func TestAWrongCodeAsksAgainAndTheNextGoesIntoTheSameSession(t *testing.T) {
	srv := xfstest.New(t, site.Host, nil)
	srv.AddAccount("fox", xfstest.Account{Password: "badger", Premium: true, Until: time.Now().AddDate(0, 2, 0), TrafficMB: 51200, TwoFactor: true})
	b, _, h := newBackend(srv)
	h.user, h.pass = "fox", "badger"
	b.CheckLogin(context.Background(), true)

	b.SignInCode(context.Background(), "135790")
	if st, _ := b.LoginStatus(); st.Code != ownlogin.CodeWrong || b.Premium() {
		t.Fatalf("state %+v, want the code turned down", st)
	}
	b.CheckLogin(context.Background(), true)
	if st, _ := b.LoginStatus(); st.Code != ownlogin.CodeWrong {
		t.Errorf("a check turned the wrong code into %+v", st)
	}
	b.SignInCode(context.Background(), xfstest.SecondFactor)

	if !b.Premium() {
		t.Error("the right code did not sign the login in")
	}
	if n := srv.SignIns(); n != 1 {
		t.Errorf("sent the password %d times, want once for both codes", n)
	}
}

func TestACodeWithNoFormInHandGoesInRightAfterThePassword(t *testing.T) {
	srv := xfstest.New(t, site.Host, nil)
	srv.AddAccount("fox", xfstest.Account{Password: "badger", Premium: true, Until: time.Now().AddDate(0, 2, 0), TrafficMB: 51200, TwoFactor: true})
	b, _, h := newBackend(srv)
	h.user, h.pass = "fox", "badger"

	b.SignInCode(context.Background(), xfstest.SecondFactor)

	if !b.Premium() {
		t.Error("the code did not sign the login in")
	}
	if n, codes := srv.SignIns(), srv.Codes(); n != 1 || codes != 1 {
		t.Errorf("sent the password %d times and the code %d times, want each once", n, codes)
	}
}

func TestACodeFormWithACaptchaWaitsForASignInOnTheSitesOwnPage(t *testing.T) {
	srv := xfstest.New(t, site.Host, nil)
	srv.AddAccount("fox", xfstest.Account{Password: "badger", Premium: true, Until: time.Now().AddDate(0, 2, 0), TwoFactor: true, CodeCaptcha: true})
	b, _, h := newBackend(srv)
	h.user, h.pass = "fox", "badger"

	b.CheckLogin(context.Background(), true)

	if st, _ := b.LoginStatus(); !st.SignInHere || st.Code != "" || b.Premium() {
		t.Errorf("state %+v, want the login waiting for a sign-in on the site's page", st)
	}
}

func TestAnAccountNotActivatedYetSaysSo(t *testing.T) {
	srv := xfstest.New(t, site.Host, nil)
	srv.AddAccount("fox", xfstest.Account{Password: "badger", Premium: true, Until: time.Now().AddDate(0, 2, 0), Inactive: true})
	b, _, h := newBackend(srv)
	h.user, h.pass = "fox", "badger"

	b.CheckLogin(context.Background(), true)

	if st, _ := b.LoginStatus(); !st.Activate || !st.Refused || b.Premium() {
		t.Errorf("state %+v, want an account waiting for its activation", st)
	}
}

func TestASessionFromTheSitesOwnSignInDownloadsOnThePremiumLogin(t *testing.T) {
	srv := xfstest.New(t, site.Host, nil)
	link := srv.Add("k3m9x2p7q1ab", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)})
	srv.AddAccount("fox", xfstest.Account{Password: "badger", Premium: true, Until: time.Now().AddDate(0, 2, 0), TrafficMB: 51200, TwoFactor: true})
	b, eng, h := newBackend(srv)
	h.user, h.pass = "fox", "badger"
	var saved xfs.Kept
	b.SaveSession = func(k xfs.Kept) { saved = k }

	cookies := srv.SignedIn("fox")
	b.UseSession(context.Background(), cookies)

	if st, _ := b.LoginStatus(); st.SignInHere || !b.Premium() {
		t.Fatalf("state %+v, want the premium login the session belongs to", st)
	}
	if saved != (xfs.Kept{Cookies: cookies, OwnPage: true}) {
		t.Errorf("kept %+v, want the session's cookies %q marked as from the site's page", saved, cookies)
	}
	b.Download("t1", link, nil, 1)
	if got := awaitHandoff(t, eng); got.conns != 4 {
		t.Errorf("handed on for %d connections, want the premium's four", got.conns)
	}
	if n := srv.SignIns(); n != 0 {
		t.Errorf("signed in %d times with the password, want none", n)
	}
}

func TestAnEndedSessionFromTheSitesOwnSignInAsksForANewOneRatherThanThePassword(t *testing.T) {
	srv := xfstest.New(t, site.Host, nil)
	srv.AddAccount("fox", xfstest.Account{Password: "badger", Premium: true, Until: time.Now().AddDate(0, 2, 0), TrafficMB: 51200})
	b, _, h := newBackend(srv)
	h.user, h.pass = "fox", "badger"
	b.UseSession(context.Background(), srv.SignedIn("fox"))

	srv.EndSessions()
	b.CheckLogin(context.Background(), true)

	if st, _ := b.LoginStatus(); !st.SignInHere || b.Premium() {
		t.Errorf("state %+v, want the login asking for a new sign-in on the site's page", st)
	}
	if n := srv.SignIns(); n != 0 {
		t.Errorf("signed in %d times with the password, want none", n)
	}
}

// keptStore keeps what a backend saves of its session, as the app's sealed
// store does across a restart.
type keptStore struct {
	mu   sync.Mutex
	kept xfs.Kept
}

func (k *keptStore) use(b *xfs.Backend) {
	b.LoadSession = func() xfs.Kept {
		k.mu.Lock()
		defer k.mu.Unlock()
		return k.kept
	}
	b.SaveSession = func(kept xfs.Kept) {
		k.mu.Lock()
		defer k.mu.Unlock()
		k.kept = kept
	}
}

func TestAfterARestartAnEndedSessionFromTheSitesOwnPageAsksForASignInWithoutThePassword(t *testing.T) {
	for _, when := range []string{"noticed after the restart", "noticed before the restart"} {
		t.Run(when, func(t *testing.T) {
			srv := xfstest.New(t, site.Host, nil)
			srv.AddAccount("fox", xfstest.Account{Password: "badger", Premium: true, Until: time.Now().AddDate(0, 2, 0), TrafficMB: 51200, TwoFactor: true})
			store := &keptStore{}
			before, _, h := newBackend(srv)
			h.user, h.pass = "fox", "badger"
			store.use(before)
			before.UseSession(context.Background(), srv.SignedIn("fox"))
			srv.EndSessions()
			if when == "noticed before the restart" {
				before.CheckLogin(context.Background(), false)
			}

			after, _, h2 := newBackend(srv)
			h2.user, h2.pass = "fox", "badger"
			store.use(after)
			after.CheckLogin(context.Background(), true)

			if st, _ := after.LoginStatus(); !st.SignInHere || after.Premium() {
				t.Errorf("state after the restart %+v, want the login asking for a sign-in on the site's page", st)
			}
			if n := srv.SignIns(); n != 0 {
				t.Errorf("the password went to the site %d times, want never: some sites mail a code for every try", n)
			}
		})
	}
}

func TestARedirectToAnotherDomainOfTheSiteIsReadAsItsPage(t *testing.T) {
	moved := &xfs.Site{ID: "katfile", Name: "Katfile", Host: "katfile.com", FreeConns: 1}
	files := xfstest.New(t, moved.Host, nil)
	link := files.Add("k3m9x2p7q1ab", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host == "katfile.com" {
			http.Redirect(w, r, "http://katfile.cloud"+r.URL.Path, http.StatusMovedPermanently)
			return
		}
		files.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	hc := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
	}}}

	c := xfs.NewClient(moved, "http://katfile.com", hc)
	p, err := c.Open(context.Background(), c.NewSession(), link)
	if err != nil {
		t.Fatal(err)
	}
	if p.Direct != "" {
		t.Fatalf("took the move to %s for the download link", p.Direct)
	}
	if !strings.HasPrefix(p.URL, "http://katfile.cloud/") {
		t.Errorf("page URL %q, want the page the site moved to", p.URL)
	}
}

func TestTheForumCodeOfAFilePageNamesAndSizesTheFile(t *testing.T) {
	for page, want := range map[string]struct {
		name string
		size int64
	}{
		`<textarea>[URL=https://example.net/k3m9x2p7q1ab/a.apk.html]Trophies-0.2.9.apk -  3116960970[/URL]</textarea>`: {"Trophies-0.2.9.apk", 3116960970},
		`<textarea>[URL=https://example.net/k3m9x2p7q1ab/b.zip.html]New Holland - T4 - 14.1 MB[/URL]</textarea>`:       {"New Holland - T4", 14784922},
		`<textarea>[URL=https://example.net/k3m9x2p7q1ab.html]Fox 2019 - 700 Kb[/URL]</textarea>`:                      {"Fox 2019", 700 << 10},
	} {
		name := xfs.ForumName.FindStringSubmatch(page)
		size := xfs.ForumSize.FindStringSubmatch(page)
		if name == nil || size == nil || name[1] != want.name || xfs.ParseSize(size[1], size[2]) != want.size {
			t.Errorf("%s: read %q and %q, want %q of %d bytes", page, name, size, want.name, want.size)
		}
	}
}

// A site whose script builds the second form from an element of its own and
// reads the link from a JSON answer, as DataNodes does.
func TestARewrittenPageAndAMultipartFormWithAHeaderTakeTheDownloadOn(t *testing.T) {
	var got struct {
		contentType, header string
		fields              map[string][]string
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			fmt.Fprint(w, `<h2>Download File fox.rar</h2><x-step code="k3m9x2p7q1ab" rand="r4nd"></x-step>`)
			return
		}
		got.contentType, got.header = r.Header.Get("Content-Type"), r.Header.Get("X-Step")
		if err := r.ParseMultipartForm(1 << 20); err == nil {
			got.fields = r.MultipartForm.Value
		}
		fmt.Fprint(w, `{"url":"https%3A%2F%2Fdl.example.net%2Ffox.rar"}`)
	}))
	defer srv.Close()
	step := regexp.MustCompile(`<x-step code="(\w+)" rand="(\w+)"></x-step>`)
	answer := regexp.MustCompile(`^\{"url":"([^"]+)"\}$`)
	scripted := &xfs.Site{ID: "scripted", Name: "Scripted", Host: "example.net", FreeConns: 1,
		Rewrite: func(page string) string {
			if m := answer.FindStringSubmatch(page); m != nil {
				link, _ := url.QueryUnescape(m[1])
				return `<a href="` + link + `">` + link + `</a>`
			}
			return step.ReplaceAllString(page, `<form method="POST"><input type="hidden" name="op" value="download2"><input type="hidden" name="id" value="$1"><input type="hidden" name="rand" value="$2"></form>`)
		},
		Adjust: func(f *xfs.Form, _ string) {
			f.Multipart = true
			f.Header = http.Header{"X-Step": {"1"}}
		},
		Patterns: xfs.Patterns{Link: []*regexp.Regexp{regexp.MustCompile(`href="(https://dl\.example\.net/[^"]+)"`)}},
	}
	c := xfs.NewClient(scripted, srv.URL, srv.Client())
	ctx := context.Background()

	p, err := c.Open(ctx, c.NewSession(), "https://example.net/k3m9x2p7q1ab")
	if err == nil {
		p, err = p.Send(ctx, xfs.Input{})
	}
	if err != nil || p.Direct != "https://dl.example.net/fox.rar" {
		t.Fatalf("the download ended in %+v, %v", p, err)
	}
	if !strings.HasPrefix(got.contentType, "multipart/form-data;") || got.header != "1" ||
		got.fields["op"][0] != "download2" || got.fields["id"][0] != "k3m9x2p7q1ab" || got.fields["rand"][0] != "r4nd" {
		t.Errorf("the form went in as %q with header %q and fields %v", got.contentType, got.header, got.fields)
	}
}

// novaPage is a file page whose script posts the captcha's answer to /ddl
// the moment it is solved, as Novafile's and FileFox's do. Its widget is an
// hCaptcha drawn with reCAPTCHA's class.
const novaPage = `<div class="name">fox.epub</div>
<form action="/k3m9x2p7q1ab" method="post" name="F1">
<input type="hidden" name="op" value="download2"><input type="hidden" name="id" value="k3m9x2p7q1ab">
<input type="hidden" name="rand" value="r4nd">
<div class="g-recaptcha" data-callback="imNotARobot" data-sitekey="10000000-ffff-ffff-ffff-000000000001"></div>
<input type="hidden" name="down_direct" value="1">
</form>
<p>Please wait <span id="count" class="alert-success-invert">90</span> seconds</p>
<script>
function imNotARobot() {
   $.post( "/ddl", { op:"captcha1", "file_id": "4529464", rand: "r4nd", "g-recaptcha-response": $("textarea[name='g-recaptcha-response']").val() } );
}
</script>`

func TestACaptchaThePagePostsOnItsOwnGoesThereBeforeTheCountdown(t *testing.T) {
	var (
		mu      sync.Mutex
		checked url.Values
		h       *harness
		waited  time.Duration
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodGet:
			fmt.Fprint(w, novaPage)
		case r.URL.Path == "/ddl":
			_ = r.ParseForm()
			checked, waited = r.PostForm, h.waited()
			if checked.Get("g-recaptcha-response") != xfstest.Token {
				fmt.Fprint(w, "ERROR: Wrong captcha")
			}
		case checked == nil:
			fmt.Fprint(w, novaPage+`<div class="err">Wrong captcha</div>`)
		default:
			http.Redirect(w, r, "https://s12.example.org/d/fox.epub", http.StatusFound)
		}
	}))
	defer srv.Close()
	nova := &xfs.Site{ID: "nova", Name: "Nova", Host: "example.net", FreeConns: 1, CaptchaPost: "/ddl",
		Patterns: xfs.Patterns{Countdown: []*regexp.Regexp{regexp.MustCompile(`id="count"[^>]*>(\d+)<`)}}}
	eng := &fakeEngine{got: make(chan handoff, 4)}
	h = &harness{answer: xfstest.Token}
	b := xfs.NewBackend(xfs.NewClient(nova, srv.URL, srv.Client()), eng, h.add)
	b.Sleep, b.Solve = h.sleep, h.solve

	b.Download("t1", "https://example.net/k3m9x2p7q1ab", nil, 1)
	got := awaitHandoff(t, eng)

	if got.url != "https://s12.example.org/d/fox.epub" {
		t.Errorf("handed on %q, want the link the form answered with", got.url)
	}
	if len(h.captchas) != 1 || h.captchas[0].Kind != xfs.HCaptcha || h.captchas[0].SiteKey != "10000000-ffff-ffff-ffff-000000000001" {
		t.Errorf("captchas asked %+v, want the hCaptcha behind reCAPTCHA's class", h.captchas)
	}
	mu.Lock()
	defer mu.Unlock()
	if checked.Get("op") != "captcha1" || checked.Get("file_id") != "4529464" || checked.Get("rand") != "r4nd" {
		t.Errorf("the answer went to /ddl as %v, want the fields the script posts", checked)
	}
	if waited != 0 || h.waited() != 90*time.Second {
		t.Errorf("waited %s before the answer went in and %s in all, want the whole countdown after it", waited, h.waited())
	}
}

func TestAnAnswerThePagesOwnCheckTurnsDownIsAskedAgain(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			fmt.Fprint(w, novaPage)
			return
		}
		fmt.Fprint(w, "ERROR: Wrong captcha")
	}))
	defer srv.Close()
	nova := &xfs.Site{ID: "nova", Name: "Nova", Host: "example.net", FreeConns: 1, CaptchaPost: "/ddl"}
	h := &harness{answer: "wrong"}
	b := xfs.NewBackend(xfs.NewClient(nova, srv.URL, srv.Client()), &fakeEngine{got: make(chan handoff, 4)}, h.add)
	b.Sleep, b.Solve = h.sleep, h.solve

	b.Download("t1", "https://example.net/k3m9x2p7q1ab", nil, 1)
	u := awaitFailure(t, h)

	if u.Reason != core.ReasonCaptcha || len(h.captchas) != 3 {
		t.Errorf("failed with %+v after %d captchas, want a captcha failure after three", u, len(h.captchas))
	}
}

// A site whose script checks a visitor now and then before the page: it sets
// a cookie, works one out from it and reloads.
func TestAScriptCheckInFrontOfAPageIsPassedAndThePageReadAgain(t *testing.T) {
	var reads int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reads++
		if ck, err := r.Cookie("pass"); err != nil || ck.Value != "41" {
			http.SetCookie(w, &http.Cookie{Name: "seed", Value: "40", Path: "/"})
			fmt.Fprint(w, `<script>setTimeout(function(){window.location.reload()}, 1 * 1000);</script>`)
			return
		}
		fmt.Fprint(w, `<h2>Download File fox.rar</h2><form method="POST"><input type="hidden" name="op" value="download2"><input type="hidden" name="id" value="k3m9x2p7q1ab"></form>`)
	}))
	defer srv.Close()
	var waited time.Duration
	checked := &xfs.Site{ID: "checked", Name: "Checked", Host: "example.net", FreeConns: 1,
		Challenge: func(page string, cookies map[string]string) (map[string]string, time.Duration, bool) {
			if !strings.Contains(page, "window.location.reload") {
				return nil, 0, false
			}
			waited += time.Second
			seed, _ := strconv.Atoi(cookies["seed"])
			return map[string]string{"pass": strconv.Itoa(seed + 1)}, time.Millisecond, true
		},
	}
	c := xfs.NewClient(checked, srv.URL, srv.Client())

	p, err := c.Open(context.Background(), c.NewSession(), "https://example.net/k3m9x2p7q1ab")

	if err != nil || p.Name != "fox.rar" {
		t.Fatalf("Open = %+v, %v; want the file page behind the check", p, err)
	}
	if reads != 2 || waited != time.Second {
		t.Errorf("read the page %d times and passed %s of checks, want twice and one", reads, waited)
	}
}

func linkPage(body string) fstest.MapFS {
	return fstest.MapFS{"link.html": {Data: []byte("<html><head><title>Download {{.Name}}</title></head><body>" + body + "</body></html>")}}
}

func TestTheDownloadLinkIsFoundWhateverThePathInFrontOfTheFilesName(t *testing.T) {
	const own = `<a href="https://example.net/{{.ID}}/{{.Name}}">Share</a> `
	for _, c := range []struct{ name, file, page, want string }{
		{"a path of the site's own", "a.bin", own + `<a href="https://s7.example.net/get/x-4_1/a.bin">Download</a>`, "https://s7.example.net/get/x-4_1/a.bin"},
		{"a query after the name", "a.bin", own + `<a href='https://cdn.example.org/dl2/9/a.bin?k=1&amp;e=2'>Download</a>`, "https://cdn.example.org/dl2/9/a.bin?k=1&e=2"},
		{"an encoded name", "Mr Fox.mkv", own + `<a href="https://cdn.example.org/x/y/Mr%20Fox.mkv">Download</a>`, "https://cdn.example.org/x/y/Mr%20Fox.mkv"},
		{"underscores for spaces", "Mr Fox.mkv", own + `<a href="https://cdn.example.org/x/y/Mr_Fox.mkv">Download</a>`, "https://cdn.example.org/x/y/Mr_Fox.mkv"},
		{"an apostrophe in the usual link", "Fox's.mkv", `<a href="https://cdn.example.org/d/k4t2/Fox's.mkv">Download</a>`, "https://cdn.example.org/d/k4t2/Fox's.mkv"},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv := xfstest.New(t, site.Host, linkPage(c.page))
			link := srv.Add("k3m9x2p7q1ab", xfstest.File{Name: c.file, Body: make([]byte, 1024)})
			b, eng, _ := newBackend(srv)

			b.Download("t1", link, nil, 1)
			if got := awaitHandoff(t, eng); got.url != c.want {
				t.Errorf("handed on %q, want %q", got.url, c.want)
			}
		})
	}
}

func TestACaptchaWhosePageHoldsNoLinkIsNotAskedAgainAndSaysWhatThePageSays(t *testing.T) {
	var out bytes.Buffer
	log.SetOutput(&out)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	srv := xfstest.New(t, site.Host, linkPage(`<div class="dp-note is-err"><b>Too many</b> downloads from your country</div>`+
		`<a href="https://example.net/{{.ID}}/{{.Name}}">Share</a> <a href="https://s7.example.net/go/s3cr3t0token/part">Go</a>`))
	srv.Captcha(xfstest.HCaptcha)
	link := srv.Add("k3m9x2p7q1ab", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)})
	b, _, h := newBackend(srv)

	b.Download("t1", link, nil, 1)
	u := awaitFailure(t, h)
	if !u.Final || len(h.captchas) != 1 {
		t.Errorf("failed with %+v after %d captchas, want one captcha and no other try", u, len(h.captchas))
	}
	if want := `Example: the page after the captcha held no download link and says "Too many downloads from your country"`; u.Err != want {
		t.Errorf("error %q, want %q", u.Err, want)
	}
	got := strings.TrimSpace(out.String())
	want := `example: no download link after the captcha for file k3m9x2p7q1ab: status 200, text/html; charset=utf-8, title "Download a.bin", ` +
		`no form, links to example.net/..., s7.example.net/go/..., says "Too many downloads from your country"`
	if !strings.HasSuffix(got, want) {
		t.Errorf("logged %q, want it to end in %q", got, want)
	}
}

func TestThePagesErrorEndsWhereItsMarkupDoes(t *testing.T) {
	srv := xfstest.New(t, site.Host, linkPage(`<b class="err">Skipped countdown</b><br><b>Premium plans</b>`))
	srv.Captcha(xfstest.HCaptcha)
	link := srv.Add("k3m9x2p7q1ab", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)})
	b, _, h := newBackend(srv)

	b.Download("t1", link, nil, 1)
	if u := awaitFailure(t, h); !strings.HasSuffix(u.Err, `and says "Skipped countdown"`) {
		t.Errorf("error %q, want the page's error alone", u.Err)
	}
}

func TestAPageWithoutALinkIsReadAgainLaterWhenNobodySolvedACaptchaForIt(t *testing.T) {
	srv := xfstest.New(t, site.Host, noLink)
	link := srv.Add("k3m9x2p7q1ab", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)})
	b, _, h := newBackend(srv)

	b.Download("t1", link, nil, 1)
	if u := awaitFailure(t, h); u.Final {
		t.Errorf("failed with %+v, want a failure that is tried again", u)
	}
}
