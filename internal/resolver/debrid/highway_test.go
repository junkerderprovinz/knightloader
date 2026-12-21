package debrid

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// The bodies follow JDownloader's HighWayCore.java and the live API, which
// answers a wrong login with code 1 and a missing session with code 2.

const (
	highwayTestUser = "knight-dl"
	highwayTestPass = "s3cret-pass"
)

func highwayAt(base string) *HighWay {
	h := NewHighWay(highwayTestUser, highwayTestPass)
	h.base = base
	return h
}

// highwayServer opens a cookie session for the test login and hands every
// call made in it to answer. Each call must carry the account's login as
// Basic authentication too.
func highwayServer(t *testing.T, logins *atomic.Int32, answer func(w http.ResponseWriter, r *http.Request)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if u, p, ok := r.BasicAuth(); !ok || u != highwayTestUser || p == "" {
			t.Errorf("%s carried no Basic login", r.URL.Path)
		}
		if r.URL.Path == "/apiV2.php" && r.URL.RawQuery == "login" {
			if logins != nil {
				logins.Add(1)
			}
			if r.Method != http.MethodPost || r.PostFormValue("user") != highwayTestUser || r.PostFormValue("pass") != highwayTestPass {
				_, _ = io.WriteString(w, `{"code":1,"error":"Username oder Passwort ungültig","loggedin":false}`)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "xf_session", Value: "sess-1", Path: "/"})
			_, _ = io.WriteString(w, `{"code":0,"loggedin":true}`)
			return
		}
		if c, err := r.Cookie("xf_session"); err != nil || c.Value != "sess-1" {
			_, _ = io.WriteString(w, `{"code":2,"error":"Nicht eingeloggt","loggedin":false}`)
			return
		}
		answer(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

const highwayAccountBody = `{"code":0,"premium":true,"user":{"type":"Premium","premium_bis":1801526400,
	"premium_traffic":96636764160,"premium_max":107374182400,"traffic_remain_today":5368709120,
	"free_traffic":1073741824,"remain_free_traffic":0,"max_chunks":4,"resume":1,"max_connection":10,
	"usenet":{"username":"u-knight","pass":"u-pass"},"usenet_connection":30},
	"hoster":[
	{"name":"rapidgator.net","active":1,"chunks":8,"downloads":5,"resume":1,"berechnung":100,"maxTrafficDaily":-1,"remainingTrafficDaily":-1},
	{"name":"WWW.Nitroflare.com","active":1,"chunks":4,"downloads":5,"resume":0,"berechnung":150,"maxTrafficDaily":-1,"remainingTrafficDaily":-1},
	{"name":"katfile.com","active":1,"chunks":2,"downloads":2,"resume":1,"berechnung":100,"maxTrafficDaily":10737418240,"remainingTrafficDaily":0},
	{"name":"filer.net","active":0,"chunks":2,"downloads":2,"resume":1,"berechnung":100,"maxTrafficDaily":-1,"remainingTrafficDaily":-1},
	{"name":"usenet","active":1,"chunks":1,"downloads":30,"resume":1,"berechnung":100,"maxTrafficDaily":-1,"remainingTrafficDaily":-1},
	{"name":"TV Recorder","active":1,"chunks":1,"downloads":1,"resume":1,"berechnung":100,"maxTrafficDaily":-1,"remainingTrafficDaily":-1}]}`

func TestHighWayUnlockLogsInOnceAndReturnsTheDownload(t *testing.T) {
	const link = "https://rapidgator.net/file/abc123/a.zip.html"
	var logins atomic.Int32
	srv := highwayServer(t, &logins, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/load.php" || q.Get("json") != "1" || q.Get("link") != link {
			t.Errorf("unexpected request: %s?%s", r.URL.Path, r.URL.RawQuery)
		}
		_, _ = io.WriteString(w, `{"code":0,"download":"https://dl12.high-way.me/dl/8a7b6c/a.zip","hash":"md5:0123456789abcdef0123456789abcdef"}`)
	})
	h := highwayAt(srv.URL)

	for range 2 {
		got, err := h.Unlock(context.Background(), link)
		if err != nil {
			t.Fatalf("Unlock: %v", err)
		}
		if got.URL != "https://dl12.high-way.me/dl/8a7b6c/a.zip" {
			t.Errorf("Unlock = %+v, want the download link", got)
		}
	}
	if n := logins.Load(); n != 1 {
		t.Errorf("logged in %d times for two unlocks, want once", n)
	}
}

func TestHighWayUnlockWaitsForTheCache(t *testing.T) {
	orig := highwayCachePollEvery
	highwayCachePollEvery = time.Millisecond
	t.Cleanup(func() { highwayCachePollEvery = orig })

	var polls atomic.Int32
	srv := highwayServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/load.php":
			_, _ = io.WriteString(w, `{"code":0,"cache":"/cache.php?id=77&json=1"}`)
		case "/cache.php":
			if polls.Add(1) < 3 {
				_, _ = io.WriteString(w, `{"code":0,"cacheStatus":"d","retry_in_seconds":0,"percentage_Complete":40,"for_jd":"Wird geladen"}`)
				return
			}
			_, _ = io.WriteString(w, `{"code":0,"cacheStatus":"s","download":"https://dl12.high-way.me/cache/77/a.zip"}`)
		default:
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
	})

	got, err := highwayAt(srv.URL).Unlock(context.Background(), "https://1fichier.com/?abc123")
	if err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if got.URL != "https://dl12.high-way.me/cache/77/a.zip" || polls.Load() != 3 {
		t.Errorf("Unlock = %+v after %d polls, want the cached file once it was there", got, polls.Load())
	}
}

func TestHighWayLogsInAgainWhenTheSessionIsGone(t *testing.T) {
	var logins, unlocks atomic.Int32
	srv := highwayServer(t, &logins, func(w http.ResponseWriter, r *http.Request) {
		if unlocks.Add(1) == 1 {
			_, _ = io.WriteString(w, `{"code":2,"error":"Login-Fehler. Bitte einloggen."}`)
			return
		}
		_, _ = io.WriteString(w, `{"code":0,"download":"https://dl12.high-way.me/dl/x"}`)
	})

	got, err := highwayAt(srv.URL).Unlock(context.Background(), "https://1fichier.com/?abc123")
	if err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if got.URL != "https://dl12.high-way.me/dl/x" || logins.Load() != 2 || unlocks.Load() != 2 {
		t.Errorf("Unlock = %+v after %d logins and %d unlocks, want one fresh login and one retry", got, logins.Load(), unlocks.Load())
	}
}

func TestHighWayUnlockErrorsSayWhatWentWrong(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"dead link", `{"code":9,"error":"Datei nicht gefunden"}`, "link is probably dead"},
		{"hoster down", `{"code":10,"error":"Hoster offline","retry_in_seconds":600}`, "cannot use this hoster right now"},
		{"password", `{"code":13,"error":"Passwort"}`, "needs a password"},
		{"account", `{"code":5,"error":"Traffic aufgebraucht"}`, "account cannot download right now (Traffic aufgebraucht)"},
		{"other code", `{"code":7,"error":"Wartung"}`, "refused with code 7 (Wartung)"},
		{"no link", `{"code":0}`, "no direct link returned"},
	}
	seen := map[string]string{}
	for _, c := range cases {
		srv := highwayServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, c.body)
		})
		_, err := highwayAt(srv.URL).Unlock(context.Background(), "https://1fichier.com/?abc123")
		if err == nil {
			t.Errorf("%s: Unlock succeeded", c.name)
			continue
		}
		msg := err.Error()
		if !strings.Contains(msg, c.want) {
			t.Errorf("%s: error = %q, want it to contain %q", c.name, msg, c.want)
		}
		if strings.Contains(msg, highwayTestPass) {
			t.Errorf("%s: the password leaked into %q", c.name, msg)
		}
		if other, dup := seen[msg]; dup {
			t.Errorf("%s reads the same as %s: %q", c.name, other, msg)
		}
		seen[msg] = c.name
	}
}

func TestHighWayHostsSkipsFeaturesSwitchedOffAndUsedUpHosts(t *testing.T) {
	srv := highwayServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/apiV2.php" || r.URL.RawQuery != "hoster&user" {
			t.Errorf("unexpected request: %s?%s", r.URL.Path, r.URL.RawQuery)
		}
		_, _ = io.WriteString(w, highwayAccountBody)
	})
	h := highwayAt(srv.URL)

	hosts, err := h.Hosts(context.Background())
	if err != nil {
		t.Fatalf("Hosts: %v", err)
	}
	if !hosts["rapidgator.net"] || !hosts["nitroflare.com"] || len(hosts) != 2 {
		t.Errorf("Hosts = %v, want rapidgator.net and nitroflare.com", hosts)
	}
	for host, want := range map[string]int{"rapidgator.net": 8, "nitroflare.com": 1, "1fichier.com": 0} {
		if got := h.HostLimit(host); got != want {
			t.Errorf("HostLimit(%s) = %d, want %d", host, got, want)
		}
	}
}

func TestHighWayAccountReadsPremiumAndItsTraffic(t *testing.T) {
	srv := highwayServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, highwayAccountBody)
	})

	info, err := highwayAt(srv.URL).Account(context.Background())
	if err != nil {
		t.Fatalf("Account: %v", err)
	}
	if info.Tier != "premium" || !info.ExpiresAt.Equal(time.Unix(1801526400, 0)) {
		t.Errorf("Account = %+v, want premium with its end", info)
	}
	if info.Traffic.LimitBytes != 107374182400 || info.Traffic.UsedBytes != 10737418240 {
		t.Errorf("Traffic = %+v, want 10 of 100 GiB used", info.Traffic)
	}
}

func TestHighWayAccountWithoutPremiumCountsTheFreeTraffic(t *testing.T) {
	srv := highwayServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"code":0,"premium":false,"user":{"premium_bis":0,"premium_traffic":0,"premium_max":0,
			"free_traffic":1073741824,"remain_free_traffic":536870912},"hoster":[]}`)
	})

	info, err := highwayAt(srv.URL).Account(context.Background())
	if err != nil {
		t.Fatalf("Account: %v", err)
	}
	if info.Tier != "free" || !info.ExpiresAt.IsZero() || info.Traffic.LimitBytes != 1<<30 || info.Traffic.UsedBytes != 1<<29 {
		t.Errorf("Account = %+v, want free with half its daily traffic used", info)
	}
}

func TestHighWayAuthenticateReportsARefusedLogin(t *testing.T) {
	srv := highwayServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("a call went out after a refused login: %s", r.URL.Path)
	})
	h := NewHighWay(highwayTestUser, "wrong-password")
	h.base = srv.URL

	err := h.Authenticate(context.Background())
	if err == nil || !strings.Contains(err.Error(), "username or password was refused") {
		t.Fatalf("Authenticate = %v, want the refused login", err)
	}
	if !strings.Contains(err.Error(), "high-way.me/pages/cred/") {
		t.Errorf("Authenticate = %v, want it to say where the login is", err)
	}
}

func TestHighWayAuthenticateWithoutALoginAsksForOne(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("a request went out without a login: %s", r.URL.Path)
	}))
	defer srv.Close()
	h := NewHighWay(highwayTestUser, "")
	h.base = srv.URL

	if err := h.Authenticate(context.Background()); err == nil || !strings.Contains(err.Error(), "username and a password are required") {
		t.Fatalf("Authenticate = %v, want it to ask for both", err)
	}
}
