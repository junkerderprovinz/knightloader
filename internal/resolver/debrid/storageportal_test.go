package debrid

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// The refusals are the ones the live API sends; the other bodies have the shape
// the open client reads.

const storageportalTestKey = "obb_0123456789abcdef0123456789abcdef"

func storageportalAt(t *testing.T, answer func(w http.ResponseWriter, r *http.Request)) *StoragePortal {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer "+storageportalTestKey {
			_, _ = io.WriteString(w, `{"success":false,"status":1,"msg":"Invalid API key"}`)
			return
		}
		answer(w, r)
	}))
	t.Cleanup(srv.Close)
	s := NewStoragePortal(storageportalTestKey)
	s.base = srv.URL
	s.maxPoll = time.Millisecond
	return s
}

func TestStoragePortalHostsTakesEveryDomainOfAWorkingHoster(t *testing.T) {
	s := storageportalAt(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/hosts/grouped" {
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"success":true,"data":{"supportedhosts":[
			{"domains":["rapidgator.net","rg.to"],"currently_working":true,"maxChunks":4,"maxDownloads":5,"resumable":true,"trafficleft":5368709120,"trafficmax_daily":10737418240},
			{"domains":["1fichier.com"],"currently_working":true,"maxChunks":2,"maxDownloads":5,"resumable":false},
			{"domains":["nitroflare.com"],"currently_working":false,"maxChunks":4,"maxDownloads":5,"resumable":true},
			{"domains":["katfile.com"],"currently_working":true,"maxChunks":4,"maxDownloads":5,"resumable":true,"trafficleft":0,"trafficmax_daily":1073741824}]}}`)
	})
	hosts, err := s.Hosts(context.Background())
	if err != nil {
		t.Fatalf("Hosts: %v", err)
	}
	if len(hosts) != 3 || !hosts["rapidgator.net"] || !hosts["rg.to"] || !hosts["1fichier.com"] {
		t.Errorf("Hosts = %v, want the working hosters with traffic left", hosts)
	}
	if s.HostLimit("rg.to") != 4 || s.HostLimit("1fichier.com") != 1 {
		t.Errorf("HostLimit = %d and %d, want 4 and 1", s.HostLimit("rg.to"), s.HostLimit("1fichier.com"))
	}
}

func TestStoragePortalUnlockPollsUntilTheFileIsReady(t *testing.T) {
	const link = "https://rapidgator.net/file/abc"
	var polls atomic.Int32
	s := storageportalAt(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/unrestrict":
			var body map[string]string
			if json.NewDecoder(r.Body).Decode(&body) != nil || body["url"] != link {
				t.Errorf("unrestrict body = %v, want the link as url", body)
			}
			_, _ = io.WriteString(w, `{"success":true,"data":{"linkId":"L42","download_ready":false,"remote_status":"downloading","poll_after_seconds":5}}`)
		case r.Method == http.MethodGet && r.URL.Path == "/link/L42":
			if polls.Add(1) < 2 {
				_, _ = io.WriteString(w, `{"success":true,"data":{"linkId":"L42","download_ready":false,"remote_status":"downloading","poll_after_seconds":5}}`)
				return
			}
			_, _ = io.WriteString(w, `{"success":true,"data":{"linkId":"L42","download_ready":true,"link":"https://cdn.storage-portal.com/d/L42/file.rar","maxchunks":4,"resumable":true,"reusedExisting":false}}`)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	})
	got, err := s.Unlock(context.Background(), link)
	if err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if got.URL != "https://cdn.storage-portal.com/d/L42/file.rar" || polls.Load() != 2 {
		t.Errorf("Unlock = %+v after %d polls, want the ready link after two", got, polls.Load())
	}
}

func TestStoragePortalReportsAFailedRemoteFetch(t *testing.T) {
	s := storageportalAt(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"success":true,"data":{"linkId":"L1","download_ready":false,"remote_status":"error","poll_after_seconds":5}}`)
	})
	if _, err := s.Unlock(context.Background(), "https://rapidgator.net/file/abc"); err == nil || !strings.Contains(err.Error(), "failed") {
		t.Errorf("err = %v, want the failed fetch reported", err)
	}
}

func TestStoragePortalRefusalsAreNamed(t *testing.T) {
	s := storageportalAt(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"success":false,"status":104,"msg":"File not available","retry_in_seconds":3600}`)
	})
	if _, err := s.Unlock(context.Background(), "https://rapidgator.net/file/abc"); err == nil || !strings.Contains(err.Error(), "offline") {
		t.Errorf("err = %v, want the file reported offline", err)
	}
	s.key = "obb_ffffffffffffffffffffffffffffffff"
	err := s.Authenticate(context.Background())
	if err == nil || !strings.Contains(err.Error(), "API key was refused") || strings.Contains(err.Error(), s.key) {
		t.Errorf("Authenticate = %v, want the key refused without showing it", err)
	}
}

func TestStoragePortalAccountReportsTheTraffic(t *testing.T) {
	s := storageportalAt(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"success":true,"data":{"accountType":"premium","trafficmax":107374182400,"trafficleft":32212254720,"trafficmax_daily":21474836480,"login_check_interval":600000}}`)
	})
	info, err := s.Account(context.Background())
	if err != nil {
		t.Fatalf("Account: %v", err)
	}
	if info.Tier != "premium" || info.Traffic.LimitBytes != 107374182400 || info.Traffic.UsedBytes != 75161927680 {
		t.Errorf("Account = %+v, want premium with 70 of 100 GiB used", info)
	}
}
