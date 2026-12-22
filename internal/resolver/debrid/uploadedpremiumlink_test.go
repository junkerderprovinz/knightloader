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

// The refusals are the ones the live API sends; the other bodies have the shape
// the open client reads.

const uplTestKey = "abcdefghijklmnopqrstuvwx"

func uplAt(t *testing.T, answer func(w http.ResponseWriter, r *http.Request)) *UploadedPremiumLink {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodPost || r.URL.RawQuery != "" {
			t.Errorf("%s %s?%s, want a POST with the key in the body", r.Method, r.URL.Path, r.URL.RawQuery)
		}
		if r.PostFormValue("api_key") != uplTestKey {
			_, _ = io.WriteString(w, `{"success":false,"data":{"message":"api_key not found!","status":400,"category_error":"AUTH_BAD_APIKEY"}}`)
			return
		}
		answer(w, r)
	}))
	t.Cleanup(srv.Close)
	u := NewUploadedPremiumLink(uplTestKey)
	u.base = srv.URL
	u.maxPoll = time.Millisecond
	return u
}

func uplUserBody(expire int64) string {
	return `{"success":true,"data":{"username":"knight","type":"Premium","expire_date_timestamp":` + strconv.FormatInt(expire, 10) + `,
		"daily_links_generated":3,"daily_links_limit":100,"traffic_left":"80 GB",
		"daily_traffic_limit":53687091200,"daily_traffic_used":10737418240,
		"hosters":[
			{"primary_domain":"rapidgator.net","alternatives_domain":["rg.to"],"status":"online","type":"premium",
				"daily_quota_total":21474836480,"daily_quota_left":21474836480,"weekly_quota_total":107374182400,"weekly_quota_left":107374182400,
				"daily_links_limit":50,"daily_links_used":2,"percentage_used":0,"weekly_percentage_used":0},
			{"primary_domain":"1fichier.com","alternatives_domain":[],"status":"online","type":"free",
				"daily_quota_total":5368709120,"daily_quota_left":5368709120,"weekly_quota_total":21474836480,"weekly_quota_left":21474836480,
				"daily_links_limit":20,"daily_links_used":0,"percentage_used":0,"weekly_percentage_used":0},
			{"primary_domain":"nitroflare.com","alternatives_domain":[],"status":"offline","type":"premium",
				"daily_quota_total":1,"daily_quota_left":1,"weekly_quota_total":1,"weekly_quota_left":1,
				"daily_links_limit":50,"daily_links_used":0,"percentage_used":0,"weekly_percentage_used":0},
			{"primary_domain":"katfile.com","alternatives_domain":[],"status":"online","type":"premium",
				"daily_quota_total":1073741824,"daily_quota_left":0,"weekly_quota_total":5368709120,"weekly_quota_left":4294967296,
				"daily_links_limit":50,"daily_links_used":10,"percentage_used":100,"weekly_percentage_used":20}]}}`
}

func TestUploadedPremiumLinkHostsTakesTheUsableHostersWithTheirAliases(t *testing.T) {
	u := uplAt(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, uplUserBody(time.Now().Add(24*time.Hour).Unix()))
	})
	hosts, err := u.Hosts(context.Background())
	if err != nil {
		t.Fatalf("Hosts: %v", err)
	}
	if len(hosts) != 3 || !hosts["rapidgator.net"] || !hosts["rg.to"] || !hosts["1fichier.com"] {
		t.Errorf("Hosts = %v, want the online hosters with quota left", hosts)
	}
}

func TestUploadedPremiumLinkFreeAccountGetsTheFreeHostersOnly(t *testing.T) {
	u := uplAt(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, uplUserBody(0))
	})
	hosts, err := u.Hosts(context.Background())
	if err != nil {
		t.Fatalf("Hosts: %v", err)
	}
	if len(hosts) != 1 || !hosts["1fichier.com"] {
		t.Errorf("Hosts = %v, want only the free hoster", hosts)
	}
	info, err := u.Account(context.Background())
	if err != nil || info.Tier != "free" {
		t.Errorf("Account = %+v, %v, want free", info, err)
	}
}

func TestUploadedPremiumLinkUnlockWaitsForADelayedLink(t *testing.T) {
	const link = "https://rapidgator.net/file/abc"
	var checks atomic.Int32
	u := uplAt(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/generate_link_by_api":
			if r.PostFormValue("link") != link {
				t.Errorf("link = %q", r.PostFormValue("link"))
			}
			_, _ = io.WriteString(w, `{"success":true,"data":{"delayed":"9137"}}`)
		case "/check_delayed_link":
			if r.PostFormValue("id") != "9137" {
				t.Errorf("id = %q, want the delayed id", r.PostFormValue("id"))
			}
			if checks.Add(1) < 2 {
				_, _ = io.WriteString(w, `{"success":true,"data":{"status":1,"time_left":40,"time_left_str":"40 seconds"}}`)
				return
			}
			_, _ = io.WriteString(w, `{"success":true,"data":{"status":2,"link":"https://dl.uploadedpremiumlink.net/f/9137/file.rar"}}`)
		default:
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
	})
	got, err := u.Unlock(context.Background(), link)
	if err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if got.URL != "https://dl.uploadedpremiumlink.net/f/9137/file.rar" || checks.Load() != 2 {
		t.Errorf("Unlock = %+v after %d checks, want the link after two", got, checks.Load())
	}
}

func TestUploadedPremiumLinkUnlockReadsAnImmediateLink(t *testing.T) {
	u := uplAt(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"success":true,"data":{"link":"https://dl.uploadedpremiumlink.net/f/1/file.rar","resumable":true,"maxchunks":4}}`)
	})
	got, err := u.Unlock(context.Background(), "https://rapidgator.net/file/abc")
	if err != nil || got.URL != "https://dl.uploadedpremiumlink.net/f/1/file.rar" {
		t.Errorf("Unlock = %+v, %v", got, err)
	}
}

func TestUploadedPremiumLinkRefusalsAreNamed(t *testing.T) {
	u := uplAt(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"success":false,"data":{"message":"File not found","status":404,"category_error":"FILE_NOT_FOUND"}}`)
	})
	if _, err := u.Unlock(context.Background(), "https://rapidgator.net/file/abc"); err == nil || !strings.Contains(err.Error(), "probably dead") {
		t.Errorf("err = %v, want the file reported gone", err)
	}
	u.key = "zzzzzzzzzzzzzzzzzzzzzzzz"
	err := u.Authenticate(context.Background())
	if err == nil || !strings.Contains(err.Error(), "API key was refused") || strings.Contains(err.Error(), u.key) {
		t.Errorf("Authenticate = %v, want the key refused without showing it", err)
	}
}

func TestUploadedPremiumLinkAccountReportsTheDailyTraffic(t *testing.T) {
	until := time.Now().Add(10 * 24 * time.Hour).Unix()
	u := uplAt(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, uplUserBody(until))
	})
	info, err := u.Account(context.Background())
	if err != nil {
		t.Fatalf("Account: %v", err)
	}
	if info.Tier != "premium" || info.ExpiresAt.Unix() != until ||
		info.Traffic.LimitBytes != 53687091200 || info.Traffic.UsedBytes != 10737418240 {
		t.Errorf("Account = %+v, want premium with 10 of 50 GiB used today", info)
	}
}
