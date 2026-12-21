package debrid

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// The refusals are the ones the live apiV2.php and load.php send without a
// session; the other bodies have the shape the open client reads.

const simplypremiumTestKey = "abcdefghijklmnopqrstuvwxyz012345"

// simplypremiumAt logs in on POST /apiV2.php?login with the test key and sets
// a session cookie, and hands every other call that carries it to answer.
func simplypremiumAt(t *testing.T, logins *atomic.Int32, answer func(w http.ResponseWriter, r *http.Request)) *SimplyPremium {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/apiV2.php" && r.URL.RawQuery == "login" {
			if r.Method != http.MethodPost {
				t.Errorf("login went out as %s, want a POST", r.Method)
			}
			logins.Add(1)
			if r.PostFormValue("apikey") != simplypremiumTestKey {
				_, _ = io.WriteString(w, `{"code":1,"error":"Username oder Passwort ungültig","loggedin":false}`)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "PHPSESSID", Value: "s" + strconv.Itoa(int(logins.Load())), Path: "/"})
			_, _ = io.WriteString(w, `{"code":0,"loggedin":true}`)
			return
		}
		if c, err := r.Cookie("PHPSESSID"); err != nil || c.Value == "" {
			_, _ = io.WriteString(w, `{"code":2,"loggerID":0,"error":"Please log in","retry_in_seconds":36000}`)
			return
		}
		answer(w, r)
	}))
	t.Cleanup(srv.Close)
	s := NewSimplyPremium(simplypremiumTestKey)
	s.site = srv.URL
	s.poll = time.Millisecond
	return s
}

const simplypremiumOverviewBody = `{"premium":true,
	"user":{"type":"Premium","resume":1,"premium_bis":%d,"premium_traffic":75000000000,"premium_max":100000000000,
		"traffic_remain_today":5000000000,"max_chunks":4,"max_connection":10,"free_traffic":0,"remain_free_traffic":0,
		"usenet":{"username":"u123","pass":"p456"},"usenet_connection":20},
	"hoster":[
		{"name":"rapidgator.net","active":1,"berechnung":100,"chunks":4,"downloads":5,"resume":1,"maxTrafficDaily":-1,"remainingTrafficDaily":-1},
		{"name":"1fichier.com","active":1,"berechnung":100,"chunks":2,"downloads":5,"resume":0,"maxTrafficDaily":-1,"remainingTrafficDaily":-1},
		{"name":"nitroflare.com","active":0,"berechnung":100,"chunks":4,"downloads":5,"resume":1,"maxTrafficDaily":-1,"remainingTrafficDaily":-1},
		{"name":"ddownload.com","active":1,"berechnung":100,"chunks":4,"downloads":5,"resume":1,"maxTrafficDaily":10000000000,"remainingTrafficDaily":0},
		{"name":"usenet","active":1,"berechnung":100,"chunks":1,"downloads":20,"resume":1,"maxTrafficDaily":-1,"remainingTrafficDaily":-1},
		{"name":"WebDav","active":1,"berechnung":100,"chunks":1,"downloads":1,"resume":1,"maxTrafficDaily":-1,"remainingTrafficDaily":-1}]}`

func TestSimplyPremiumHostsLogsInAndKeepsTheUsableHosts(t *testing.T) {
	var logins atomic.Int32
	until := time.Now().Add(30 * 24 * time.Hour).Unix()
	s := simplypremiumAt(t, &logins, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "hoster&user" {
			t.Errorf("unexpected request: %s?%s", r.URL.Path, r.URL.RawQuery)
		}
		_, _ = io.WriteString(w, strings.Replace(simplypremiumOverviewBody, "%d", strconv.FormatInt(until, 10), 1))
	})
	hosts, err := s.Hosts(context.Background())
	if err != nil {
		t.Fatalf("Hosts: %v", err)
	}
	if len(hosts) != 2 || !hosts["rapidgator.net"] || !hosts["1fichier.com"] {
		t.Errorf("Hosts = %v, want only the active hosts with traffic left", hosts)
	}
	if logins.Load() != 1 {
		t.Errorf("%d logins, want one", logins.Load())
	}
	if s.HostLimit("rapidgator.net") != 4 || s.HostLimit("1fichier.com") != 1 {
		t.Errorf("HostLimit = %d and %d, want 4 and 1 for the host that cannot resume",
			s.HostLimit("rapidgator.net"), s.HostLimit("1fichier.com"))
	}

	info, err := s.Account(context.Background())
	if err != nil {
		t.Fatalf("Account: %v", err)
	}
	if info.Tier != "premium" || info.ExpiresAt.Unix() != until ||
		info.Traffic.LimitBytes != 100000000000 || info.Traffic.UsedBytes != 25000000000 {
		t.Errorf("Account = %+v, want premium with a quarter of 100 GB used", info)
	}
}

func TestSimplyPremiumUnlockWaitsForTheCache(t *testing.T) {
	const link = "https://rapidgator.net/file/abc"
	var polls atomic.Int32
	s := simplypremiumAt(t, &atomic.Int32{}, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/load.php":
			if r.URL.Query().Get("link") != link || r.URL.Query().Get("json") != "1" {
				t.Errorf("load.php?%s, want json=1 and the link", r.URL.RawQuery)
			}
			_, _ = io.WriteString(w, `{"code":0,"cache":"/cache.php?id=77"}`)
		case "/cache.php":
			if polls.Add(1) < 3 {
				_, _ = io.WriteString(w, `{"code":0,"cacheStatus":"d","retry_in_seconds":30,"for_jd":"Wird geladen","percentage_Complete":40}`)
				return
			}
			_, _ = io.WriteString(w, `{"code":0,"cacheStatus":"i","download":"https://dl3.simply-premium.com/f/77/file.rar","hash":"md5:0123456789abcdef0123456789abcdef"}`)
		default:
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
	})
	got, err := s.Unlock(context.Background(), link)
	if err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if got.URL != "https://dl3.simply-premium.com/f/77/file.rar" || polls.Load() != 3 {
		t.Errorf("Unlock = %+v after %d polls, want the cached file's link after three", got, polls.Load())
	}
}

func TestSimplyPremiumLogsInAgainWhenTheSessionLapses(t *testing.T) {
	var logins atomic.Int32
	s := simplypremiumAt(t, &logins, func(w http.ResponseWriter, r *http.Request) {
		if c, _ := r.Cookie("PHPSESSID"); c.Value == "s1" {
			_, _ = io.WriteString(w, `{"code":2,"error":"Nicht eingeloggt","loggedin":false}`)
			return
		}
		_, _ = io.WriteString(w, `{"code":0,"download":"https://dl3.simply-premium.com/f/1/file.rar"}`)
	})
	got, err := s.Unlock(context.Background(), "https://rapidgator.net/file/abc")
	if err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if logins.Load() != 2 || got.URL == "" {
		t.Errorf("%d logins and %+v, want a second login and the link", logins.Load(), got)
	}
}

func TestSimplyPremiumRefusalsAreNamed(t *testing.T) {
	s := simplypremiumAt(t, &atomic.Int32{}, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"code":9,"error":"Datei nicht gefunden","retry_in_seconds":180}`)
	})
	_, err := s.Unlock(context.Background(), "https://rapidgator.net/file/abc")
	if err == nil || !strings.Contains(err.Error(), "probably dead") {
		t.Errorf("err = %v, want the file reported gone", err)
	}

	s.key = "wrongwrongwrongwrongwrongwrong00"
	if err := s.Authenticate(context.Background()); err == nil || !strings.Contains(err.Error(), "API key was refused") {
		t.Errorf("Authenticate = %v, want the key refused", err)
	}
}

func TestSimplyPremiumFreeAccountReportsTheDailyAllowance(t *testing.T) {
	s := simplypremiumAt(t, &atomic.Int32{}, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"premium":false,"user":{"type":"Free","resume":0,"premium_bis":0,"premium_traffic":0,
			"traffic_remain_today":0,"free_traffic":2000000000,"remain_free_traffic":500000000},"hoster":[]}`)
	})
	info, err := s.Account(context.Background())
	if err != nil {
		t.Fatalf("Account: %v", err)
	}
	if info.Tier != "free" || info.Traffic.LimitBytes != 2000000000 || info.Traffic.UsedBytes != 1500000000 {
		t.Errorf("Account = %+v, want free with 1.5 of 2 GB used", info)
	}
}
