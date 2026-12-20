package yetishare

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
)

// fake is a site that answers from saved pages, with the site's own address
// in them turned into the test server's.
type fake struct {
	t    *testing.T
	srv  *httptest.Server
	site *Site

	mu     sync.Mutex
	routes map[string]http.HandlerFunc
	posts  map[string]url.Values
}

func newFake(t *testing.T, site *Site) *fake {
	f := &fake{t: t, site: site, routes: map[string]http.HandlerFunc{}, posts: map[string]url.Values{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + r.URL.Path
		if r.Method == http.MethodPost {
			r.ParseForm()
			f.mu.Lock()
			f.posts[r.URL.Path] = r.PostForm
			f.mu.Unlock()
		}
		f.mu.Lock()
		h := f.routes[key]
		f.mu.Unlock()
		if h == nil {
			http.NotFound(w, r)
			return
		}
		h(w, r)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fake) client() *Client { return NewClient(f.site, f.srv.URL, http.DefaultClient) }

// page is the saved page name as the test server serves it.
func (f *fake) page(name string) string {
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		f.t.Fatal(err)
	}
	s := strings.ReplaceAll(string(b), "https://www."+f.site.Host, f.srv.URL)
	return strings.ReplaceAll(s, "https://"+f.site.Host, f.srv.URL)
}

func (f *fake) on(route string, h http.HandlerFunc) {
	f.mu.Lock()
	f.routes[route] = h
	f.mu.Unlock()
}

func (f *fake) serve(route, name string) {
	f.serveStatus(route, name, http.StatusOK)
}

func (f *fake) serveStatus(route, name string, status int) {
	body := f.page(name)
	f.on(route, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(status)
		w.Write([]byte(body))
	})
}

func (f *fake) html(route, body string) {
	f.on(route, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(body))
	})
}

func (f *fake) redirect(route, to string) {
	f.on(route, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, to, http.StatusFound) })
}

func (f *fake) posted(path string) url.Values {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.posts[path]
}

// run follows link to the download link the way a free download does,
// recording the countdowns it sat out and the captchas it was asked.
type run struct {
	waits    []time.Duration
	captchas []hoster.Captcha
	name     string
	size     int64
}

func (r *run) fetch(c *Client, link string) (string, error) {
	return c.fetch(context.Background(), c.NewSession(), link,
		func(ch hoster.Captcha) (string, error) {
			r.captchas = append(r.captchas, ch)
			return "the answer", nil
		},
		func(d time.Duration) error {
			r.waits = append(r.waits, d)
			return nil
		},
		func(p *Page) { r.name, r.size = p.Name, p.Size })
}

var devdrive = &Site{ID: "devdrive", Name: "Devdrive", Host: "devdrive.cloud"}

const fileStore = "https://fs1.example/files/abc/file.pdf?download_token=0123abcd"

func TestFreeDownloadSitsOutTheCountdownAndSendsTheCaptchaForm(t *testing.T) {
	f := newFake(t, devdrive)
	f.on("GET /e6be210460b2672a", func(w http.ResponseWriter, r *http.Request) {
		name := "countdown.html"
		if r.URL.Query().Get("pt") != "" {
			name = "captcha.html"
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(f.page(name)))
	})
	f.redirect("POST /e6be210460b2672a/Do_UK_Passport_Holders_Need_a_Visa_for_Kenya.pdf", fileStore)

	var r run
	direct, err := r.fetch(f.client(), "https://devdrive.cloud/e6be210460b2672a/Do_UK_Passport_Holders_Need_a_Visa_for_Kenya.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if direct != fileStore {
		t.Errorf("download link %q, want %q", direct, fileStore)
	}
	if r.name != "Do UK Passport Holders Need a Visa for Kenya.pdf" || r.size != 790*1024 {
		t.Errorf("file %q of %d bytes", r.name, r.size)
	}
	if len(r.waits) != 1 || r.waits[0] != 10*time.Second {
		t.Errorf("sat out %v, want the 10s countdown", r.waits)
	}
	if len(r.captchas) != 1 || r.captchas[0].Kind != hoster.Recaptcha || r.captchas[0].SiteKey != "devdrive-site-key" {
		t.Fatalf("asked %+v", r.captchas)
	}
	form := f.posted("/e6be210460b2672a/Do_UK_Passport_Holders_Need_a_Visa_for_Kenya.pdf")
	if form.Get("g-recaptcha-response") != "the answer" || form.Get("submitted") != "1" || form.Get("d") != "1" {
		t.Errorf("sent %v", form)
	}
}

func TestACaptchaTheSiteTurnsDownAsksAgain(t *testing.T) {
	f := newFake(t, devdrive)
	f.serve("GET /e6be210460b2672a", "captcha.html")
	f.serve("POST /e6be210460b2672a/Do_UK_Passport_Holders_Need_a_Visa_for_Kenya.pdf", "captcha.html")

	var r run
	_, err := r.fetch(f.client(), "https://devdrive.cloud/e6be210460b2672a")
	if !errors.Is(err, ErrCaptchaRefused) {
		t.Fatalf("got %v, want the refused captcha", err)
	}
}

func TestOlderThemeLinksOnWithItsCountdown(t *testing.T) {
	site := &Site{ID: "asdocs", Name: "ASDocs", Host: "asdocs.net"}
	f := newFake(t, site)
	f.on("GET /1slot", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("DownPageLink") == "true" && r.URL.Query().Get("pt") != "" {
			http.Redirect(w, r, fileStore, http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(f.page("countdown_pt.html")))
	})

	var r run
	direct, err := r.fetch(f.client(), "https://asdocs.net/1slot")
	if err != nil {
		t.Fatal(err)
	}
	if direct != fileStore {
		t.Errorf("download link %q", direct)
	}
	if r.name != "Te Juro Amor Em Silencio - Raiza Varella.mobi" || r.size != ParseSize("1.89", "MB") {
		t.Errorf("file %q of %d bytes", r.name, r.size)
	}
	if len(r.waits) != 1 || r.waits[0] != 366*time.Second {
		t.Errorf("sat out %v", r.waits)
	}
}

func TestAFileTheSiteNoLongerHasIsGone(t *testing.T) {
	site := &Site{ID: "megaup", Name: "MegaUp", Host: "megaup.net"}
	f := newFake(t, site)
	f.serveStatus("GET /Cdq", "gone.html", http.StatusNotFound)
	f.redirect("GET /Rm1", "/error.html?e=File+has+been+removed.")
	f.redirect("GET /Odd", "/error?e=Something+the+client+does+not+know")
	f.html("GET /error.html", "<html><body>error</body></html>")
	f.html("GET /error", "<html><body>error</body></html>")

	c := f.client()
	for _, link := range []string{"https://megaup.net/Cdq/BATIMDownardFall.rar", "https://megaup.net/Rm1", "https://megaup.net/Odd"} {
		if _, err := c.Open(context.Background(), c.NewSession(), link); !hoster.IsGone(err) {
			t.Errorf("%s: got %v, want gone", link, err)
		}
	}
}

func TestTheWaitBetweenFreeDownloadsIsSatOut(t *testing.T) {
	f := newFake(t, devdrive)
	f.redirect("GET /a1", "/error?e=You+must+wait+10+minutes+30+seconds+between+downloads.")
	f.redirect("GET /a2", "/error?e=You+have+reached+the+maximum+daily+download+limit.")
	f.html("GET /error", "<html><body>error</body></html>")

	c := f.client()
	for link, want := range map[string]time.Duration{"/a1": 10*time.Minute + 30*time.Second, "/a2": LimitWait} {
		_, err := c.Open(context.Background(), c.NewSession(), "https://devdrive.cloud"+link)
		var pause *ownlogin.PauseError
		if !errors.As(err, &pause) || pause.Wait != want {
			t.Errorf("%s: got %v, want a pause of %v", link, err, want)
		}
	}
}

func TestAFileForPremiumMembersIsRefused(t *testing.T) {
	f := newFake(t, devdrive)
	f.redirect("GET /big", "/error?e=You+must+register+for+a+premium+account+to+download+files+of+this+size.")
	f.html("GET /error", "<html><body>error</body></html>")

	c := f.client()
	_, err := c.Open(context.Background(), c.NewSession(), "https://devdrive.cloud/big")
	var refusal *hoster.Refusal
	if !errors.As(err, &refusal) || refusal.Reason != core.ReasonAuth {
		t.Fatalf("got %v, want a refusal for members", err)
	}
}

func TestVersionFiveLoadsTheFileDetailsForItsLink(t *testing.T) {
	f := newFake(t, devdrive)
	f.html("GET /Ab3", `<html><head><title>a.zip - Devdrive</title></head><body>
<script>$(function(){ showFileInformation(4711); });</script></body></html>`)
	f.on("POST /account/ajax/file_details", func(w http.ResponseWriter, r *http.Request) {
		html := `<div class="dl__name">a.zip</div><div class="dl__size">2 MB</div>
<button onclick="triggerFileDownload(4711, 'x'); return false;">Download</button>`
		json.NewEncoder(w).Encode(map[string]any{"html": html})
	})
	f.redirect("GET /account/direct_download/4711", fileStore)

	var r run
	direct, err := r.fetch(f.client(), "https://devdrive.cloud/Ab3")
	if err != nil {
		t.Fatal(err)
	}
	if direct != fileStore {
		t.Errorf("download link %q", direct)
	}
	if got := f.posted("/account/ajax/file_details"); got.Get("u") != "4711" {
		t.Errorf("asked for the details of %v", got)
	}
	if r.name != "a.zip" || r.size != 2<<20 {
		t.Errorf("file %q of %d bytes", r.name, r.size)
	}
}

func TestADownloadLinkWrittenIntoThePageIsTaken(t *testing.T) {
	site := &Site{ID: "ultimbox", Name: "UltimBox", Host: "ultimbox.org"}
	f := newFake(t, site)
	f.html("GET /x9", `<html><body><script>
setTimeout(function(){ openUrl('https://fs3.example/x9/a.bin?download_token=f00d'); }, 10);
</script></body></html>`)

	var r run
	direct, err := r.fetch(f.client(), "https://ultimbox.org/x9")
	if err != nil || direct != "https://fs3.example/x9/a.bin?download_token=f00d" {
		t.Fatalf("got %q, %v", direct, err)
	}
}

func TestMegaUpLinkIsPutTogetherAsItsScriptDoes(t *testing.T) {
	page := `<script>Create URL DeObfuscate_String_and_Create_Form_With_Mhoa_URL('abcdefghij', 'xyz123456', 'a.rar', '1 MB');
</script>`
	// d1 "abcdefghij": its first quarter "ab" and its third "fg", each
	// backwards, then "123" of d2 backwards.
	want := "https://download.megaup.net/?idurl=bagf321"
	if got := megaUpLink(page); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := megaUpLink(`<a class="btn btn-default" href="https://download.megaup.net/x">`); got != "https://download.megaup.net/x" {
		t.Errorf("got %q for the plain button", got)
	}
}

func TestSignInOnTheNewerVersion(t *testing.T) {
	site := &Site{ID: "fhscript", Name: "FHScript", Host: "fhscript.com"}
	f := newFake(t, site)
	f.serve("GET /account/login", "login_nova.html")
	f.on("POST /account/login", func(w http.ResponseWriter, r *http.Request) {
		if r.PostForm.Get("password") != "secret" {
			w.Write([]byte(`<div class="alert">Your username and password are invalid</div>`))
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "filehosting", Value: "s3ss10n", Path: "/"})
		http.Redirect(w, r, "/account", http.StatusFound)
	})
	f.on("GET /account", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("filehosting"); err != nil || c.Value != "s3ss10n" {
			http.Redirect(w, r, "/account/login", http.StatusFound)
			return
		}
		w.Write([]byte(f.page("account_nova.html")))
	})
	f.serve("GET /account/edit", "account_nova_premium.html")

	c := f.client()
	s, acct, err := c.SignIn(context.Background(), "user", "secret", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !acct.Premium || !acct.Expiry.Equal(time.Date(2031, 3, 14, 18, 30, 0, 0, time.UTC)) {
		t.Errorf("account %+v", acct)
	}
	form := f.posted("/account/login")
	if form.Get("username") != "user" || form.Get("submitme") != "1" || form.Get("_csrf_token") == "" {
		t.Errorf("sent %v", form)
	}
	if !strings.Contains(s.Cookies(), "filehosting=s3ss10n") {
		t.Errorf("session cookies %q", s.Cookies())
	}

	_, _, err = c.SignIn(context.Background(), "user", "wrong", nil)
	var refused *ownlogin.LoginError
	if !errors.As(err, &refused) {
		t.Errorf("got %v, want the login turned down", err)
	}
}

func TestSignInOnTheOlderVersionAnswersItsCaptcha(t *testing.T) {
	site := &Site{ID: "sbupload", Name: "SBUpload", Host: "sbupload.com"}
	f := newFake(t, site)
	f.serve("GET /login.html", "login_old.html")
	f.on("POST /login.html", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "filehosting", Value: "old", Path: "/"})
		http.Redirect(w, r, "/account_home.html", http.StatusFound)
	})
	f.serve("GET /account_home.html", "account_old.html")
	f.serve("GET /account_edit.html", "account_old.html")

	var asked []hoster.Captcha
	_, acct, err := f.client().SignIn(context.Background(), "user", "secret", func(c hoster.Captcha) (string, error) {
		asked = append(asked, c)
		return "token", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !acct.Premium || !acct.Expiry.Equal(time.Date(2030, 9, 5, 12, 0, 0, 0, time.UTC)) {
		t.Errorf("account %+v", acct)
	}
	if len(asked) != 1 || asked[0].SiteKey != "6LdJQQsTAAAAAFjCxkrtCGJcwlP_HT8MmOdEko9D" {
		t.Errorf("asked %+v", asked)
	}
	form := f.posted("/login.html")
	if form.Get("password") != "secret" || form.Get("g-recaptcha-response") != "token" {
		t.Errorf("sent %v", form)
	}
}

func TestAnEndedSessionReadsAsSignedOut(t *testing.T) {
	f := newFake(t, devdrive)
	f.redirect("GET /account/edit", "/account/login")
	f.serve("GET /account/login", "login.html")

	c := f.client()
	if _, err := c.Account(context.Background(), c.Resume("filehosting=gone")); !errors.Is(err, errSignedOut) {
		t.Fatalf("got %v", err)
	}
}

func TestReadAccount(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, body string
		premium    bool
		expiry     time.Time
	}{
		{"an admin plan is no premium", `<div class="fm-plan-name">Admin</div> Reverts To Free Account: Never`, false, time.Time{}},
		{"a paid plan that has run out", `>Account Type:</td><td>Paid User</td> Reverts To Free Account:</td><td>01/02/2025 10:00:00</td>`, false, time.Date(2025, 2, 1, 10, 0, 0, 0, time.UTC)},
		{"a month written first", `<div class="fm-plan-name">Premium</div> Reverts To Free Account: 12/25/2030 08:00:00`, true, time.Date(2030, 12, 25, 8, 0, 0, 0, time.UTC)},
		{"a free account", `>Account Type:</td><td>Free User</td>`, false, time.Time{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := ReadAccount(tc.body, now)
			if a.Premium != tc.premium || !a.Expiry.Equal(tc.expiry) {
				t.Errorf("got %+v", a)
			}
		})
	}
}

func TestNormalize(t *testing.T) {
	loaded := &Site{Host: "loadedfiles.net"}
	udrop := &Site{Host: "udrop.com", WWW: true}
	mundo := &Site{Host: "mundofile.com", PlainHTTP: true}
	for _, tc := range []struct {
		site     *Site
		raw, out string
	}{
		{loaded, "https://loadedfiles.org/Ab3x/file.zip", "https://loadedfiles.net/Ab3x"},
		{loaded, "https://www.loadedfiles.net/Ab3x~i", "https://loadedfiles.net/Ab3x"},
		{loaded, "https://loadedfiles.net/account/login", ""},
		{loaded, "https://loadedfiles.net/folder/12/name", ""},
		{loaded, "https://loadedfiles.net/", ""},
		{loaded, "https://example.com/Ab3x", ""},
		{udrop, "https://udrop.com/Kx7/a.mkv", "https://www.udrop.com/Kx7"},
		{mundo, "https://mundofile.com/9zz", "http://mundofile.com/9zz"},
	} {
		got, ok := tc.site.Normalize(tc.raw)
		if got != tc.out || ok != (tc.out != "") {
			t.Errorf("%s: got %q %v, want %q", tc.raw, got, ok, tc.out)
		}
	}
}

func TestEverySiteHasItsOwnIDAndHost(t *testing.T) {
	ids, hosts := map[string]bool{}, map[string]bool{}
	for _, s := range Sites {
		if s.ID == "" || s.Name == "" || ids[s.ID] || hosts[s.Host] {
			t.Errorf("site %+v repeats or lacks an id, name or host", s)
		}
		ids[s.ID], hosts[s.Host] = true, true
	}
}

// MegaDB shows a file page only to a visit that comes from one of the
// domains its owner approved, the site's own among them.
func TestAFilePageThatWantsTheSiteAsRefererIsReadFromIt(t *testing.T) {
	site := &Site{ID: "megadb", Name: "MegaDB", Host: "megadb.net", OwnReferer: true}
	f := newFake(t, site)
	f.on("GET /4zmj6tph752g", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case !strings.HasPrefix(r.Referer(), f.srv.URL+"/"):
			http.Redirect(w, r, "/error?e=Referrer+not+allowed.+The+domain++does+not+have+approval+to+link+to+this+file.", http.StatusFound)
		case r.URL.Query().Get("pt") != "":
			http.Redirect(w, r, fileStore, http.StatusFound)
		default:
			w.Write([]byte(f.page("megadb.html")))
		}
	})

	var r run
	direct, err := r.fetch(f.client(), "https://megadb.net/4zmj6tph752g")
	if err != nil {
		t.Fatal(err)
	}
	if direct != fileStore {
		t.Errorf("download link %q", direct)
	}
	if r.name != "ABRISS-SteamRIP.com.rar" || r.size != ParseSize("1.80", "GB") {
		t.Errorf("file %q of %d bytes", r.name, r.size)
	}
	if len(r.waits) != 1 || r.waits[0] != 10*time.Second {
		t.Errorf("sat out %v, want the 10s countdown", r.waits)
	}
}
