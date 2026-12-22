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

// The host list is cut from the live /supportedHosts; the other bodies have the
// shape the open client reads.

const (
	premboxTestUser = "knight"
	premboxTestPass = "s3cret-pass"
)

// premboxAt answers each path with its body. Every path but /supportedHosts
// must be a form POST carrying the login.
func premboxAt(t *testing.T, routes map[string]func(r *http.Request) string) *Prembox {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/supportedHosts" {
			if r.Method != http.MethodPost || r.URL.RawQuery != "" {
				t.Errorf("%s %s?%s, want a POST with the login in the body", r.Method, r.URL.Path, r.URL.RawQuery)
			}
			if r.PostFormValue("login") != premboxTestUser || r.PostFormValue("pass") != premboxTestPass {
				_, _ = io.WriteString(w, `{"success":false,"error":"loginFailed"}`)
				return
			}
		}
		answer, ok := routes[r.URL.Path]
		if !ok {
			t.Errorf("unexpected request: %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, answer(r))
	}))
	t.Cleanup(srv.Close)
	p := NewPrembox(premboxTestUser, premboxTestPass)
	p.base = srv.URL
	return p
}

func premboxBody(body string) func(*http.Request) string {
	return func(*http.Request) string { return body }
}

func TestPremboxHostsKeepsTheSwitchedOnDirectHostsWithTheirChunks(t *testing.T) {
	p := premboxAt(t, map[string]func(*http.Request) string{
		"/supportedHosts": premboxBody(`{"success":true,"data":[
			{"host":"1fichier.com","maxChunks":3,"resumable":true,"maxDownloads":7,"tmpTurnedOff":"1","serverOnly":"0"},
			{"host":"alfafile.net","maxChunks":1,"resumable":false,"maxDownloads":7,"tmpTurnedOff":"1","serverOnly":"0"},
			{"host":"katfile.com","maxChunks":3,"resumable":true,"maxDownloads":7,"tmpTurnedOff":"0","serverOnly":"0"},
			{"host":"cloudonly.example","maxChunks":3,"resumable":true,"maxDownloads":7,"tmpTurnedOff":"1","serverOnly":"1"}]}`),
	})
	hosts, err := p.Hosts(context.Background())
	if err != nil {
		t.Fatalf("Hosts: %v", err)
	}
	if !hosts["1fichier.com"] || !hosts["alfafile.net"] {
		t.Errorf("Hosts = %v, want the switched-on hosts", hosts)
	}
	if hosts["katfile.com"] || hosts["cloudonly.example"] {
		t.Errorf("Hosts = %v, want neither the switched-off nor the server-only host", hosts)
	}
	if got := p.HostLimit("1fichier.com"); got != 3 {
		t.Errorf("HostLimit(1fichier.com) = %d, want 3", got)
	}
	if got := p.HostLimit("alfafile.net"); got != 1 {
		t.Errorf("HostLimit(alfafile.net) = %d, want 1 for a host that cannot resume", got)
	}
}

func TestPremboxUnlockAsksForADirectDownload(t *testing.T) {
	const link = "https://1fichier.com/?abc123"
	p := premboxAt(t, map[string]func(*http.Request) string{
		"/downloadLink": func(r *http.Request) string {
			if r.PostFormValue("url") != link || r.PostFormValue("directDownload") != "1" {
				t.Errorf("url %q directDownload %q, want the link in direct mode", r.PostFormValue("url"), r.PostFormValue("directDownload"))
			}
			return `{"success":true,"data":{"downloadLink":"https://s3.prembox.com/dl/abc/file.rar"}}`
		},
	})
	got, err := p.Unlock(context.Background(), link)
	if err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if got.URL != "https://s3.prembox.com/dl/abc/file.rar" {
		t.Errorf("URL = %q", got.URL)
	}
}

func TestPremboxRefusalsCarryPremboxsReason(t *testing.T) {
	p := premboxAt(t, map[string]func(*http.Request) string{
		"/downloadLink": premboxBody(`{"success":false,"error":"invalidUrl","errorDescr":["Maximum supported file size in direct download mode is 5 GB"]}`),
	})
	_, err := p.Unlock(context.Background(), "https://1fichier.com/?abc123")
	if err == nil || !strings.Contains(err.Error(), "does not take this link") || !strings.Contains(err.Error(), "5 GB") {
		t.Errorf("err = %v, want the kind of refusal and Prembox's description", err)
	}

	p.pass = "wrong"
	if err := p.Authenticate(context.Background()); err == nil || !strings.Contains(err.Error(), "login was refused") {
		t.Errorf("Authenticate = %v, want the login refused", err)
	}
}

func TestPremboxAccountRunsUntilTheLaterPoolEnds(t *testing.T) {
	later := time.Now().Add(40 * 24 * time.Hour).Unix()
	sooner := time.Now().Add(24 * time.Hour).Unix()
	p := premboxAt(t, map[string]func(*http.Request) string{
		"/login": premboxBody(`{"success":true,"data":{"accountType":"premium","traffic":{
			"standard":{"left":10737418240,"expireTstamp":` + strconv.FormatInt(later, 10) + `},
			"daily":{"left":0,"expireTstamp":"` + strconv.FormatInt(sooner, 10) + `"}}}}`),
	})
	info, err := p.Account(context.Background())
	if err != nil {
		t.Fatalf("Account: %v", err)
	}
	if info.Tier != "premium" || info.ExpiresAt.Unix() != later {
		t.Errorf("Account = %+v, want premium until the standard pool ends", info)
	}
}

func TestPremboxAccountWithLapsedPoolsIsFree(t *testing.T) {
	p := premboxAt(t, map[string]func(*http.Request) string{
		"/login": premboxBody(`{"success":true,"data":{"accountType":"premium","traffic":{
			"standard":{"left":0,"expireTstamp":1600000000},"daily":{"left":0,"expireTstamp":0}}}}`),
	})
	info, err := p.Account(context.Background())
	if err != nil {
		t.Fatalf("Account: %v", err)
	}
	if info.Tier != "free" {
		t.Errorf("Tier = %q, want free once every pool has ended", info.Tier)
	}
}
