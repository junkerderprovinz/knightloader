package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/parleyport/kit/sealedkey"
)

// waitingGate is a gate that opens with "right" and pauses only briefly.
func waitingGate(t *testing.T) (*StartGate, *httptest.Server) {
	t.Helper()
	g := NewStartGate(func(secret string) error {
		if secret != "right" {
			return sealedkey.ErrWrong
		}
		return nil
	})
	g.tries.first = time.Millisecond
	srv := httptest.NewServer(g)
	t.Cleanup(srv.Close)
	return g, srv
}

func pageAt(t *testing.T, url string) (int, string) {
	t.Helper()
	code, _, body := sendJSON(t, http.DefaultClient, http.MethodGet, url, nil)
	return code, string(body)
}

func TestALockedStartOpensWithThePasswordAndHandsOverToTheApp(t *testing.T) {
	g, srv := waitingGate(t)
	if code, body := pageAt(t, srv.URL+"/api/health"); code != http.StatusOK || strings.Contains(body, `"ok"`) {
		t.Errorf("health while locked = %d %s, want a healthy container that does not say ok", code, body)
	}
	var options struct{ WaitsFor string }
	if _, body := pageAt(t, srv.URL+"/api/signin/v1/options"); json.Unmarshal([]byte(body), &options) != nil || options.WaitsFor != "key" {
		t.Errorf("the sign-in's options = %s", body)
	}
	if code, refusal, _ := sendJSON(t, http.DefaultClient, http.MethodGet, srv.URL+"/api/tasks", nil); code != http.StatusLocked || refusal != "startLocked" {
		t.Errorf("the list while locked = %d %s", code, refusal)
	}
	if code, body := pageAt(t, srv.URL+"/downloads"); code != http.StatusOK || !strings.Contains(body, `name="secret"`) {
		t.Errorf("the page while locked = %d %s", code, body)
	}

	secret := srv.URL + "/api/start-secret"
	if code, refusal, _ := sendJSON(t, http.DefaultClient, http.MethodPost, secret, map[string]string{"for": "key", "secret": "wrong"}); code != http.StatusForbidden || refusal != "startSecret" {
		t.Errorf("a wrong password = %d %s", code, refusal)
	}
	if code, _, _ := sendJSON(t, http.DefaultClient, http.MethodPost, secret, map[string]string{"for": "targets", "secret": "right"}); code != http.StatusConflict {
		t.Errorf("a secret for something else = %d", code)
	}
	select {
	case <-g.Unlocked():
		t.Fatal("the gate opened without the password")
	default:
	}
	if code, _, body := sendJSON(t, http.DefaultClient, http.MethodPost, secret, map[string]string{"for": "key", "secret": "right"}); code != http.StatusOK {
		t.Fatalf("the right password = %d %s", code, body)
	}
	<-g.Unlocked()
	if _, body := pageAt(t, srv.URL+"/"); !strings.Contains(body, "starting") || strings.Contains(body, `name="secret"`) {
		t.Errorf("the page while the app starts = %s", body)
	}

	g.Through(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("the app")) }))
	if _, body := pageAt(t, srv.URL+"/api/tasks"); body != "the app" {
		t.Errorf("after the handover = %s", body)
	}
}

func TestTheUnlockPageWorksWithoutAScript(t *testing.T) {
	g, srv := waitingGate(t)
	post := func(secret, origin string) (int, string) {
		req, err := http.NewRequest(http.MethodPost, srv.URL+"/downloads", strings.NewReader(url.Values{"secret": {secret}}.Encode()))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", origin)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := readAll(resp)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, string(body)
	}
	if code, _ := post("right", "https://elsewhere.example"); code != http.StatusForbidden {
		t.Errorf("a form on another site = %d", code)
	}
	if code, body := post("<b>wrong", srv.URL); code != http.StatusForbidden || !strings.Contains(body, `role="alert"`) || strings.Contains(body, "<b>") {
		t.Errorf("a wrong password = %d %s", code, body)
	}
	if code, body := post("right", srv.URL); code != http.StatusOK || !strings.Contains(body, "starting") {
		t.Errorf("the right password = %d %s", code, body)
	}
	<-g.Unlocked()
}

func TestAWrongPasswordHoldsTheNextOneBackLongerEachTime(t *testing.T) {
	g := &guesses{first: 20 * time.Millisecond}
	wrong := func() (bool, error) { return false, nil }
	from := time.Now()
	for range 3 {
		if fits, err := g.try(wrong); fits || err != nil {
			t.Fatal(fits, err)
		}
	}
	if took := time.Since(from); took < 140*time.Millisecond {
		t.Errorf("three wrong passwords took %s, want 20, 40 and 80 ms", took)
	}
	if fits, _ := g.try(func() (bool, error) { return true, nil }); !fits || g.wrong != 0 {
		t.Error("the right password does not end the wait")
	}
}

func TestOnlySoManyPasswordsStandInLine(t *testing.T) {
	g, hold := &guesses{}, make(chan struct{})
	var wg sync.WaitGroup
	for range maxGuesses {
		wg.Go(func() {
			if _, err := g.try(func() (bool, error) { <-hold; return true, nil }); err != nil {
				t.Error(err)
			}
		})
	}
	for g.line.Load() < maxGuesses {
		time.Sleep(time.Millisecond)
	}
	if _, err := g.try(nil); !errors.Is(err, errGuessesFull) {
		t.Errorf("one more answers %v", err)
	}
	close(hold)
	wg.Wait()
}
