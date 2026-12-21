package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/captcha"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/protector"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/signinbrowser"
)

// siteAt sends every request to srv, or fails each with err.
type siteAt struct {
	srv *httptest.Server
	err error
}

func (s siteAt) RoundTrip(req *http.Request) (*http.Response, error) {
	if s.err != nil {
		return nil, s.err
	}
	r := req.Clone(req.Context())
	u, _ := url.Parse(s.srv.URL)
	r.URL.Scheme, r.URL.Host = u.Scheme, u.Host
	resp, err := http.DefaultTransport.RoundTrip(r)
	if resp != nil {
		resp.Request = req
	}
	return resp, err
}

func withProtector(a *App, rt http.RoundTripper) {
	a.protectorOnce.Do(func() {})
	a.protectors = &protector.Opener{
		NewClient: func() *http.Client { return &http.Client{Transport: rt} },
		Ask:       protectorAsker{a},
	}
}

const keeplinksPage = `<div class="co_form_title">Live Link</div>
<lable class="numlive nodisplay"><a href="https://example.com/files/part1.rar">x</a></label>
<lable class="numlive nodisplay"><a href="https://example.com/files/part2.rar">x</a></label>`

func TestAPastedProtectorPageBecomesItsLinks(t *testing.T) {
	a := newCrawlApp(t, false)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(keeplinksPage))
	}))
	t.Cleanup(srv.Close)
	withProtector(a, siteAt{srv: srv})

	page := "https://www.keeplinks.org/p16/5f1c2a3b4d5e6"
	if created := a.AddLinks([]string{page}, ""); len(created) != 0 {
		t.Fatalf("staged %d tasks at once, want the page opened in the background", len(created))
	}
	waitFor(t, "the links behind the page", func() bool { return len(a.Tasks()) == 2 })
	var got []string
	for _, task := range a.Tasks() {
		got = append(got, task.URL)
	}
	slices.Sort(got)
	if want := []string{"https://example.com/files/part1.rar", "https://example.com/files/part2.rar"}; !slices.Equal(got, want) {
		t.Errorf("staged %q, want %q", got, want)
	}
}

func TestABatchNamesTheProtectorPagesItOpensInTheBackground(t *testing.T) {
	a := newCrawlApp(t, false)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(keeplinksPage))
	}))
	t.Cleanup(srv.Close)
	withProtector(a, siteAt{srv: srv})

	page := "https://www.keeplinks.org/p16/5f1c2a3b4d5e6"
	batch, err := a.AddLinkBatch([]string{page}, "", OriginPaste, LinkBatchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(batch.Opening, []string{page}) || len(batch.Created) != 0 {
		t.Errorf("opening %q, created %d, want the page opening and nothing created yet", batch.Opening, len(batch.Created))
	}
	waitFor(t, "the links behind the page", func() bool { return len(a.Tasks()) == 2 })
}

func TestAProtectorPageThatNeedsABrowserWithoutOneIsListedAsNotAdded(t *testing.T) {
	a := newCrawlApp(t, false)
	j := &protectorJD{got: make(chan string, 1)}
	a.bmu.Lock()
	a.jd = j
	a.bmu.Unlock()
	withProtector(a, siteAt{err: httpx.ErrBrowserCheck})

	page := "https://filecrypt.cc/Container/ABCDEF1234.html"
	a.AddLinks([]string{page}, "")
	waitFor(t, "the page to be given up on", func() bool { return len(a.SkippedLinks()) == 1 })
	s := a.SkippedLinks()[0]
	if s.Kind != "protector" || s.Code != "protectorNoBrowser" || s.Params["host"] != "filecrypt.cc" {
		t.Errorf("skipped = %+v", s)
	}
	select {
	case got := <-j.got:
		t.Errorf("JD was given %q", got)
	default:
	}
}

// browsedProtector is withProtector with a sign-in browser in which the
// person brings every page up as shown, at the address it was asked for.
func browsedProtector(t *testing.T, a *App, rt http.RoundTripper, shown string) {
	t.Helper()
	browseQuickly(t)
	withProtector(a, rt)
	a.protectors.Browse = func(ctx context.Context, host, raw string, ready func(*url.URL, string) bool) (protector.Browsed, func(), error) {
		w := &fakeWindow{}
		w.show(raw + "\n" + shown)
		return a.browsePage(ctx, w, host, raw, ready)
	}
}

func TestAPageBehindABrowserCheckIsStagedFromTheSignInBrowser(t *testing.T) {
	a := newCrawlApp(t, false)
	browsedProtector(t, a, siteAt{err: httpx.ErrBrowserCheck}, keeplinksPage)

	a.AddLinks([]string{"https://www.keeplinks.org/p16/5f1c2a3b4d5e6"}, "")
	waitFor(t, "the links the browser showed", func() bool { return len(a.Tasks()) == 2 })
}

const singleLinksFolder = `<h2>Example Folder</h2><button onclick="openLink('a1b2c3', this);">Download</button>`

func TestAPageTheBrowserShowsButKnightLoaderCannotReadGoesToJD(t *testing.T) {
	a := newCrawlApp(t, false)
	j := &protectorJD{got: make(chan string, 1)}
	a.bmu.Lock()
	a.jd = j
	a.bmu.Unlock()
	browsedProtector(t, a, siteAt{err: httpx.ErrBrowserCheck}, singleLinksFolder)

	page := "https://filecrypt.cc/Container/ABCDEF1234.html"
	a.AddLinks([]string{page}, "")
	select {
	case got := <-j.got:
		if got != page {
			t.Errorf("JD was given %q, want the page", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("the page never reached JD, not added: %+v", a.SkippedLinks())
	}
	waitFor(t, "JD's links", func() bool { return len(a.Tasks()) == 1 })
}

func TestAPageTheBrowserShowsButKnightLoaderCannotReadIsListedWithoutJD(t *testing.T) {
	a := newCrawlApp(t, false)
	browsedProtector(t, a, siteAt{err: httpx.ErrBrowserCheck}, singleLinksFolder)

	a.AddLinks([]string{"https://filecrypt.cc/Container/ABCDEF1234.html"}, "")
	waitFor(t, "the page to be given up on", func() bool { return len(a.SkippedLinks()) == 1 })
	if s := a.SkippedLinks()[0]; s.Code != "protectorUnreadable" || strings.Contains(s.Reason, "JDownloader") {
		t.Errorf("skipped = %+v", s)
	}
}

// protectorJD opens a protector page the way JD's crawler does, into the
// links behind it.
type protectorJD struct {
	containerJD
	got chan string
}

func (j *protectorJD) AddContainer(_ context.Context, raw, _ string, _ time.Duration) ([]resolver.Result, error) {
	j.got <- raw
	return []resolver.Result{{DirectURL: "https://example.com/files/from-jd.rar", Name: "from-jd.rar"}}, nil
}

func TestAProtectorPageKnightLoaderCannotReachGoesToJD(t *testing.T) {
	a := newCrawlApp(t, false)
	j := &protectorJD{got: make(chan string, 1)}
	a.bmu.Lock()
	a.jd = j
	a.bmu.Unlock()
	withProtector(a, siteAt{err: errors.New("tls: failed to verify certificate: x509: certificate signed by unknown authority")})

	a.AddLinks([]string{"https://www.keeplinks.org/p16/5f1c2a3b4d5e6"}, "")
	select {
	case <-j.got:
	case <-time.After(5 * time.Second):
		t.Fatalf("the page never reached JD, not added: %+v", a.SkippedLinks())
	}
}

func TestAProtectorPageOnAnInnerAddressStaysOutOfJD(t *testing.T) {
	a := newCrawlApp(t, false)
	j := &protectorJD{got: make(chan string, 1)}
	a.bmu.Lock()
	a.jd = j
	a.bmu.Unlock()
	withProtector(a, siteAt{err: fmt.Errorf("%w (10.0.0.1)", httpx.ErrRefused)})

	a.AddLinks([]string{"https://www.keeplinks.org/p16/5f1c2a3b4d5e6"}, "")
	waitFor(t, "the refusal", func() bool { return len(a.SkippedLinks()) == 1 })
	select {
	case got := <-j.got:
		t.Errorf("JD was given %q", got)
	default:
	}
}

func TestAFolderPasswordIsAskedThroughTheCaptchaPrompt(t *testing.T) {
	a := newCrawlApp(t, false)
	got := make(chan string, 1)
	go func() {
		pw, err := protectorAsker{a}.Password(context.Background(), "filecrypt.cc", "Example Folder", true)
		if err != nil {
			t.Error(err)
		}
		got <- pw
	}()
	var c captcha.Challenge
	waitFor(t, "the password prompt", func() bool {
		list := a.RefreshCaptchas(context.Background())
		if len(list) == 1 {
			c = list[0]
		}
		return len(list) == 1
	})
	p, ok := c.Payload.(*captcha.PasswordPayload)
	if c.Kind != captcha.KindPassword || !ok || p.Folder != "Example Folder" || !p.Wrong || c.Host != "filecrypt.cc" {
		t.Fatalf("prompt = %+v", c)
	}
	a.AnswerCaptcha(c.ID, "secret")
	if pw := <-got; pw != "secret" {
		t.Errorf("password = %q", pw)
	}
}

// fakeWindow is a sign-in browser showing page, as "address\nhtml", once a
// person brought it up.
type fakeWindow struct {
	none   bool
	mu     sync.Mutex
	page   string
	file   string
	closed bool
}

func (w *fakeWindow) Available() bool { return !w.none }

func (w *fakeWindow) Evaluate(_ context.Context, siteID, expr string) (json.RawMessage, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if siteID != protectorSite || w.page == "" {
		return nil, signinbrowser.ErrNotOpen
	}
	if strings.HasPrefix(expr, "fetch(") {
		return json.Marshal(w.file)
	}
	return json.Marshal(w.page)
}

func (w *fakeWindow) OpenSite() string { return protectorSite }

func (w *fakeWindow) Close(context.Context) string {
	w.mu.Lock()
	w.closed = true
	w.mu.Unlock()
	return protectorSite
}

func (w *fakeWindow) show(page string) {
	w.mu.Lock()
	w.page = page
	w.mu.Unlock()
}

func browseQuickly(t *testing.T) {
	was := browseEvery
	browseEvery = 5 * time.Millisecond
	t.Cleanup(func() { browseEvery = was })
}

func browserPrompt(t *testing.T, a *App) captcha.Challenge {
	t.Helper()
	var c captcha.Challenge
	waitFor(t, "the browser prompt", func() bool {
		list := a.RefreshCaptchas(context.Background())
		if len(list) == 1 {
			c = list[0]
		}
		return len(list) == 1
	})
	return c
}

func TestAPageBehindABrowserCheckIsReadOnceThePersonBroughtItUp(t *testing.T) {
	browseQuickly(t)
	a := newCrawlApp(t, false)
	w := &fakeWindow{file: "DLCDATA"}
	const raw = "https://filecrypt.cc/Container/ABCDEF1234.html"
	type result struct {
		b    protector.Browsed
		done func()
		err  error
	}
	got := make(chan result, 1)
	go func() {
		b, done, err := a.browsePage(context.Background(), w, "Filecrypt", raw, func(_ *url.URL, html string) bool {
			return strings.Contains(html, "DownloadDLC")
		})
		got <- result{b, done, err}
	}()

	c := browserPrompt(t, a)
	p, ok := c.Payload.(*captcha.BrowserPayload)
	if c.Kind != captcha.KindBrowser || !ok || p.Site != protectorSite || p.URL != raw {
		t.Fatalf("prompt = %+v", c)
	}
	site, ok := a.signInSiteFor(protectorSite)
	if !ok || site.LoginURL != raw || site.Host != "filecrypt.cc" || !slices.Contains(site.Domains, "filecrypt.co") {
		t.Fatalf("site = %+v, %v", site, ok)
	}

	w.show(raw + "\n<p>Just a moment...</p>")
	time.Sleep(20 * time.Millisecond)
	w.show(raw + "\n<button onclick=\"DownloadDLC('abc')\">DLC</button>")
	r := <-got
	if r.err != nil {
		t.Fatal(r.err)
	}
	if r.b.URL.String() != raw || !strings.Contains(r.b.HTML, "DownloadDLC") {
		t.Fatalf("browsed = %+v", r.b)
	}
	file, err := r.b.Fetch(context.Background(), "https://filecrypt.cc/DLC/abc.dlc")
	if err != nil || string(file) != "DLCDATA" {
		t.Fatalf("fetched %q, %v", file, err)
	}
	r.done()
	waitFor(t, "the prompt to go", func() bool { return len(a.RefreshCaptchas(context.Background())) == 0 })
	if !w.closed {
		t.Error("the window stayed open")
	}
	if _, ok := a.signInSiteFor(protectorSite); ok {
		t.Error("the page is still offered to the sign-in browser")
	}
}

func TestSkippingTheBrowserPromptGivesUpOnThePage(t *testing.T) {
	browseQuickly(t)
	a := newCrawlApp(t, false)
	got := make(chan error, 1)
	go func() {
		_, _, err := a.browsePage(context.Background(), &fakeWindow{}, "Filecrypt", "https://filecrypt.cc/Container/ABCDEF1234.html",
			func(*url.URL, string) bool { return true })
		got <- err
	}()
	c := browserPrompt(t, a)
	a.AbortCaptcha(c.ID)
	if err := <-got; !errors.Is(err, protector.ErrCaptcha) {
		t.Errorf("err = %v", err)
	}
}

func TestWithoutASignInBrowserThePageFailsWithoutOne(t *testing.T) {
	a := newCrawlApp(t, false)
	_, _, err := a.browsePage(context.Background(), &fakeWindow{none: true}, "Filecrypt", "https://filecrypt.cc/Container/ABCDEF1234.html",
		func(*url.URL, string) bool { return true })
	if !errors.Is(err, protector.ErrNoBrowser) {
		t.Errorf("err = %v", err)
	}
}
