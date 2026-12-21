package debrid

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// testdata/linksvip-host-support.html is cut from the live page. The home pages
// are made up around the two lines the client reads, since a logged-in page
// needs an account; the login refusal is the live one.

const (
	linksvipTestUser = "knight"
	linksvipTestPass = "s3cret-pass"
)

func linksvipHome(badge, expiry string) string {
	return `<html><body><ul class="nav"><li><a href="/login/logout.php">Thoát</a></li></ul>` +
		`<span class="badge" style="background:#f0ad4e">` + badge + `</span>` +
		`<p>Hạn dùng <span style="color:red">` + expiry + `</span></p></body></html>`
}

// linksvipAt logs in on POST /login/ with a session cookie and hands every
// other request that carries it to answer. A request without it gets the
// guest's home page.
func linksvipAt(t *testing.T, logins *atomic.Int32, answer func(w http.ResponseWriter, r *http.Request)) *LinksVIP {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/login/" {
			logins.Add(1)
			if r.Method != http.MethodPost || r.Header.Get("X-Requested-With") != "XMLHttpRequest" {
				t.Errorf("login as %s without the XHR header", r.Method)
			}
			if r.PostFormValue("u") != linksvipTestUser || r.PostFormValue("p") != linksvipTestPass {
				_, _ = io.WriteString(w, `{"status":"0","message":"Sai tên đăng nhập hoặc mật khẩu"}`)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "PHPSESSID", Value: "live", Path: "/"})
			_, _ = io.WriteString(w, `{"status":"1","message":"OK"}`)
			return
		}
		if _, err := r.Cookie("PHPSESSID"); err != nil {
			if r.URL.Path == "/GetLinkFs" {
				_, _ = io.WriteString(w, `{"trangthai":1,"filename":"","size":"","linkvip":"","proxy":null}`)
				return
			}
			_, _ = io.WriteString(w, `<html><a href="/login/">Đăng nhập</a></html>`)
			return
		}
		answer(w, r)
	}))
	t.Cleanup(srv.Close)
	l := NewLinksVIP(linksvipTestUser, linksvipTestPass)
	l.base = srv.URL
	return l
}

func linksvipSupportPage(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("testdata/linksvip-host-support.html")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestLinksVIPHostsReadsThePremiumColumnAndDropsDownOrSpentHosts(t *testing.T) {
	page := linksvipSupportPage(t)
	var logins atomic.Int32
	l := linksvipAt(t, &logins, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			_, _ = io.WriteString(w, linksvipHome("Premium", "16/01/2027 09:30 PM"))
		case "/host-support.html":
			_, _ = io.WriteString(w, `<a href="/login/logout.php">Thoát</a>`+page)
		default:
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
	})
	hosts, err := l.Hosts(context.Background())
	if err != nil {
		t.Fatalf("Hosts: %v", err)
	}
	for _, want := range []string{"4shared.com", "rapidgator.net", "rg.to", "fshare.vn"} {
		if !hosts[want] {
			t.Errorf("Hosts is missing %q: %v", want, hosts)
		}
	}
	// Fileaxa is down and Alfafile's daily traffic is spent.
	if hosts["fileaxa.com"] || hosts["alfafile.net"] {
		t.Errorf("Hosts = %v, want neither the down nor the spent host", hosts)
	}
	if logins.Load() != 1 {
		t.Errorf("%d logins, want one", logins.Load())
	}
}

func TestLinksVIPFreeAccountGetsTheLimitedHostsOnly(t *testing.T) {
	hosts := linksvipHosts(linksvipSupportPage(t), "free")
	if len(hosts) != 1 || !hosts["fshare.vn"] {
		t.Errorf("hosts = %v, want only Fshare, which free accounts may use a few times a day", hosts)
	}
}

func TestLinksVIPUnlockLogsInAgainWhenTheLinkComesBackEmpty(t *testing.T) {
	const link = "https://www.fshare.vn/file/ABCDEF"
	var logins, asks atomic.Int32
	l := linksvipAt(t, &logins, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/GetLinkFs" || r.PostFormValue("link") != link {
			t.Errorf("got %s with link %q", r.URL.Path, r.PostFormValue("link"))
		}
		if asks.Add(1) == 1 {
			_, _ = io.WriteString(w, `{"trangthai":1,"filename":"","size":"","linkvip":"","proxy":null}`)
			return
		}
		_, _ = io.WriteString(w, `{"trangthai":2,"filename":"movie.mkv","size":"1.5 GB","linkvip":"https://sv3.linksvip.net/dl/abc/movie.mkv","proxy":null}`)
	})
	got, err := l.Unlock(context.Background(), link)
	if err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if got.URL != "https://sv3.linksvip.net/dl/abc/movie.mkv" || got.Name != "movie.mkv" || got.Size != 1610612736 {
		t.Errorf("Unlock = %+v", got)
	}
	if logins.Load() != 2 {
		t.Errorf("%d logins, want a second one after the empty answer", logins.Load())
	}
}

func TestLinksVIPWrongLoginIsRefused(t *testing.T) {
	l := linksvipAt(t, &atomic.Int32{}, func(http.ResponseWriter, *http.Request) {})
	l.pass = "wrong"
	err := l.Authenticate(context.Background())
	if err == nil || !strings.Contains(err.Error(), "login was refused") || strings.Contains(err.Error(), "wrong") {
		t.Errorf("Authenticate = %v, want the login refused without the password", err)
	}
}

func TestLinksVIPAccountReadsThePlanAndItsEnd(t *testing.T) {
	l := linksvipAt(t, &atomic.Int32{}, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, linksvipHome("VIP", "16/01/2027 09:30 PM"))
	})
	info, err := l.Account(context.Background())
	if err != nil {
		t.Fatalf("Account: %v", err)
	}
	want := time.Date(2027, 1, 16, 14, 30, 0, 0, time.UTC)
	if info.Tier != "vip" || !info.ExpiresAt.Equal(want) || !info.Traffic.Unlimited {
		t.Errorf("Account = %+v, want vip until %v", info, want)
	}
}
