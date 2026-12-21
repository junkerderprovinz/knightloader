package debrid

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The bodies have the shape the open client reads, and the refusal is the one
// the live API sends for a wrong key.

const opdebTestKey = "abcdefghij0123456789abcdefghij01234"

func opdebAt(t *testing.T, routes map[string]string) *Opdeb {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("%s %s, want a GET", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("key") != opdebTestKey {
			_, _ = io.WriteString(w, `{"message":"AUTH_KEY_BAD"}`)
			return
		}
		body, ok := routes[r.URL.Path]
		if !ok {
			t.Errorf("unexpected request: %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	o := NewOpdeb(opdebTestKey)
	o.base = srv.URL
	return o
}

func TestOpdebHostsLeavesOutTheHostsThatAreDown(t *testing.T) {
	o := opdebAt(t, map[string]string{
		"/hosters": `{"hosters":[
			{"name":"rapidgator.net","status":"up","free_max_links_limit_per_day":0,"premium_maxlinks_limit_per_day":50,"maxbandwidth":"50 GB"},
			{"name":"nitroflare.com","status":"down","downsincedate":"2026-12-01"},
			{"name":"www.1fichier.com","status":"up"}]}`,
	})
	hosts, err := o.Hosts(context.Background())
	if err != nil {
		t.Fatalf("Hosts: %v", err)
	}
	if !hosts["rapidgator.net"] || !hosts["1fichier.com"] || hosts["nitroflare.com"] {
		t.Errorf("Hosts = %v, want the two hosts that are up", hosts)
	}
}

func TestOpdebUnlockSendsTheLinkAndReadsTheGeneratedOne(t *testing.T) {
	const link = "https://rapidgator.net/file/abc"
	var sent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent = r.URL.Query().Get("link")
		_, _ = io.WriteString(w, `{"generator":[{"link":"https://dl.opdeb.com/x/file.rar"}]}`)
	}))
	defer srv.Close()
	o := NewOpdeb(opdebTestKey)
	o.base = srv.URL
	got, err := o.Unlock(context.Background(), link)
	if err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if sent != link || got.URL != "https://dl.opdeb.com/x/file.rar" {
		t.Errorf("sent %q and got %+v, want the link out and the generated one back", sent, got)
	}
}

func TestOpdebRefusalsSayWhatWentWrong(t *testing.T) {
	cases := map[string]string{
		"AUTH_KEY_BAD":  "API key was refused",
		"GEN_LIMIT":     "daily limit",
		"VPN_DETECTION": "VPN",
		"SOMETHING_NEW": "SOMETHING_NEW",
	}
	for word, want := range cases {
		o := opdebAt(t, map[string]string{"/generator": `{"message":"` + word + `"}`})
		_, err := o.Unlock(context.Background(), "https://rapidgator.net/file/abc")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want it to mention %q", word, err, want)
		}
	}
}

func TestOpdebWrongKeyFailsAuthenticateWithoutShowingTheKey(t *testing.T) {
	o := opdebAt(t, nil)
	o.key = "not-the-key"
	err := o.Authenticate(context.Background())
	if err == nil || !strings.Contains(err.Error(), "refused") {
		t.Fatalf("Authenticate = %v, want the key refused", err)
	}
	if strings.Contains(err.Error(), o.key) {
		t.Errorf("the error %q shows the key", err)
	}
}

func TestOpdebAccountIsPremiumUntilThePlanExpires(t *testing.T) {
	until := time.Now().Add(30 * 24 * time.Hour).Unix()
	o := opdebAt(t, map[string]string{
		"/account": `{"account":[{"username":"knight","plan_name":"Premium 30 days","plan_expire":` +
			strconv.FormatInt(until, 10) + `,"account_create":1700000000,"ip_linked":"203.0.113.7"}]}`,
	})
	info, err := o.Account(context.Background())
	if err != nil {
		t.Fatalf("Account: %v", err)
	}
	if info.Tier != "premium" || info.ExpiresAt.Unix() != until || !info.Traffic.Unlimited {
		t.Errorf("Account = %+v, want premium until the plan's end", info)
	}

	o = opdebAt(t, map[string]string{"/account": `{"account":[{"username":"knight","plan_expire":1600000000}]}`})
	info, err = o.Account(context.Background())
	if err != nil {
		t.Fatalf("Account: %v", err)
	}
	if info.Tier != "free" {
		t.Errorf("Tier = %q for a lapsed plan, want free", info.Tier)
	}
}
